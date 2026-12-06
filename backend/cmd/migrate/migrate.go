// Package main implements the migrate CLI for Cloud SQL schema migrations, idempotent account
// import from the monolith store.json, and shop-scoped demo resets (execution-plan P17).
//
// Responsibility:
//   - up: apply embedded SQL migrations via internal/db.Migrate as galla_migrator.
//   - import-store: idempotent upsert of shops, users, shop_members and devices with identical
//     IDs from a monolith store.json object (no business records copied). Supports --dry-run.
//   - demo-reset: delete all business rows, chunks, sessions and GCS media/transcript/analysis
//     objects of one explicitly confirmed shop, leaving accounts, devices and other shops intact.
//
// It never calls any LLM, never copies business records during import-store, and never logs
// passwords, emails, transcript text, customer names or amounts.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"voice-book-keeper/backend/internal/db"
	"voice-book-keeper/backend/internal/gcs"
	"voice-book-keeper/backend/internal/store"
)

// ImportCounts reports how many account rows an import-store run found or upserted.
type ImportCounts struct {
	Shops       int
	Users       int
	ShopMembers int
	Devices     int
}

// Cloud SQL creates the IAM logins. Grant only the corresponding schema role after it exists.
func grantCloudSQLRoles(ctx context.Context, pool db.Beginner, project string) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	roles := []struct{ role, account string }{
		{"galla_gateway", "galla-gw"},
		{"galla_analysis", "galla-analysis"},
		{"galla_record", "galla-record"},
		{"galla_dlq", "galla-dlq"},
	}
	for _, entry := range roles {
		login := pgx.Identifier{entry.account + "@" + project + ".iam"}.Sanitize()
		grant := "GRANT " + pgx.Identifier{entry.role}.Sanitize() + " TO " + login + " WITH INHERIT TRUE"
		if _, err := tx.Exec(ctx, grant); err != nil {
			return fmt.Errorf("migrate up: grant %s: %w", entry.role, err)
		}
	}
	return tx.Commit(ctx)
}

// ResetCounts reports how many rows and storage objects a demo-reset removed.
type ResetCounts struct {
	DBRows  int64
	Objects int
}

// ObjectCleaner lists and deletes objects under a shop's GCS prefixes.
type ObjectCleaner interface {
	ListPrefix(ctx context.Context, prefix string) ([]string, error)
	Delete(ctx context.Context, object string) error
}

// ParseStoreJSON decodes a monolith store.json payload into a MemStore with initialized maps.
func ParseStoreJSON(data []byte) (*store.MemStore, error) {
	m := store.New()
	if err := json.Unmarshal(data, m); err != nil {
		return nil, fmt.Errorf("migrate: parse store.json: %w", err)
	}
	if m.Shops == nil {
		m.Shops = map[string]*store.Shop{}
	}
	if m.Users == nil {
		m.Users = map[string]*store.User{}
	}
	if m.Devices == nil {
		m.Devices = map[string]*store.Device{}
	}
	return m, nil
}

// PreparedImport is the validated, deterministic set of account rows extracted from store.json.
type PreparedImport struct {
	Shops   []*store.Shop
	Users   []preparedUser
	Members []preparedMember
	Devices []*store.Device
}

type preparedUser struct {
	ID              string
	Email           string
	IdentitySubject *string
	Provider        string
	DisplayName     string
	PassHash        *string
}

type preparedMember struct {
	ShopID string
	UserID string
	Role   string
}

// PrepareImport validates m and produces the exact shops, users, shop_members and devices to
// upsert (preserving IDs, copying zero business records).
func PrepareImport(m *store.MemStore) (PreparedImport, ImportCounts, error) {
	if m == nil {
		return PreparedImport{}, ImportCounts{}, errors.New("migrate: nil store")
	}
	var out PreparedImport

	shopIDs := make([]string, 0, len(m.Shops))
	for id := range m.Shops {
		shopIDs = append(shopIDs, id)
	}
	sort.Strings(shopIDs)
	for _, id := range shopIDs {
		s := m.Shops[id]
		if s == nil {
			continue
		}
		if s.ID == "" {
			s.ID = id
		}
		if strings.TrimSpace(s.Name) == "" {
			return out, ImportCounts{}, fmt.Errorf("migrate: shop %q has empty name", s.ID)
		}
		out.Shops = append(out.Shops, s)
	}

	userIDs := make([]string, 0, len(m.Users))
	for id := range m.Users {
		userIDs = append(userIDs, id)
	}
	sort.Strings(userIDs)
	for _, id := range userIDs {
		u := m.Users[id]
		if u == nil {
			continue
		}
		if u.ID == "" {
			u.ID = id
		}
		if strings.TrimSpace(u.Email) == "" {
			return out, ImportCounts{}, fmt.Errorf("migrate: user %q has empty email", u.ID)
		}
		pu, err := classifyUser(u, m.Shops[u.ShopID])
		if err != nil {
			return out, ImportCounts{}, err
		}
		out.Users = append(out.Users, pu)

		if u.ShopID != "" {
			if m.Shops[u.ShopID] == nil {
				return out, ImportCounts{}, fmt.Errorf("migrate: user %q references missing shop %q", u.ID, u.ShopID)
			}
			role := strings.ToUpper(strings.TrimSpace(u.Role))
			if role == "" {
				role = "OWNER"
			}
			if role != "OWNER" && role != "STAFF" && role != "AGENT" {
				return out, ImportCounts{}, fmt.Errorf("migrate: user %q has invalid role %q", u.ID, role)
			}
			out.Members = append(out.Members, preparedMember{ShopID: u.ShopID, UserID: u.ID, Role: role})
		}
	}

	devIDs := make([]string, 0, len(m.Devices))
	for id := range m.Devices {
		devIDs = append(devIDs, id)
	}
	sort.Strings(devIDs)
	for _, id := range devIDs {
		d := m.Devices[id]
		if d == nil {
			continue
		}
		if d.ID == "" {
			d.ID = id
		}
		if m.Shops[d.ShopID] == nil {
			return out, ImportCounts{}, fmt.Errorf("migrate: device %q references missing shop %q", d.ID, d.ShopID)
		}
		out.Devices = append(out.Devices, d)
	}

	counts := ImportCounts{
		Shops:       len(out.Shops),
		Users:       len(out.Users),
		ShopMembers: len(out.Members),
		Devices:     len(out.Devices),
	}
	return out, counts, nil
}

func classifyUser(u *store.User, shop *store.Shop) (preparedUser, error) {
	pu := preparedUser{ID: u.ID, Email: u.Email}
	if shop != nil && strings.TrimSpace(shop.OwnerName) != "" && strings.ToUpper(u.Role) != "AGENT" {
		pu.DisplayName = shop.OwnerName
	}
	switch {
	case strings.TrimSpace(u.GoogleUID) != "":
		sub := strings.TrimSpace(u.GoogleUID)
		pu.Provider = "google"
		pu.IdentitySubject = &sub
	case strings.TrimSpace(u.PasswordUID) != "":
		sub := strings.TrimSpace(u.PasswordUID)
		pu.Provider = "password"
		pu.IdentitySubject = &sub
	case strings.ToUpper(strings.TrimSpace(u.Role)) == "AGENT" || strings.TrimSpace(u.PassHash) != "":
		pu.Provider = "agent"
		if strings.TrimSpace(u.PassHash) != "" {
			ph := u.PassHash
			pu.PassHash = &ph
		}
	default:
		return pu, fmt.Errorf("migrate: user %q has neither google/password uid nor agent role", u.ID)
	}
	return pu, nil
}

// ImportStore upserts shops, users, shop_members and devices from m into b with the same IDs.
// It is idempotent: running it twice produces the exact same rows.
func ImportStore(ctx context.Context, b db.Beginner, m *store.MemStore) (ImportCounts, error) {
	prep, counts, err := PrepareImport(m)
	if err != nil {
		return ImportCounts{}, err
	}

	// Upsert users first (users has no RLS; referenced by shop_members).
	tx, err := b.Begin(ctx)
	if err != nil {
		return ImportCounts{}, fmt.Errorf("migrate: begin users tx: %w", err)
	}
	defer tx.Rollback(ctx)
	for _, u := range prep.Users {
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, email, identity_subject, provider, display_name, pass_hash)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (id) DO UPDATE SET
				email = EXCLUDED.email,
				identity_subject = EXCLUDED.identity_subject,
				provider = EXCLUDED.provider,
				display_name = EXCLUDED.display_name,
				pass_hash = EXCLUDED.pass_hash`,
			u.ID, u.Email, u.IdentitySubject, u.Provider, u.DisplayName, u.PassHash); err != nil {
			return ImportCounts{}, fmt.Errorf("migrate: upsert user %s: %w", u.ID, err)
		}
	}

	// Use a savepoint per shop for its RLS scope, within the same import transaction.
	membersByShop := map[string][]preparedMember{}
	for _, mem := range prep.Members {
		membersByShop[mem.ShopID] = append(membersByShop[mem.ShopID], mem)
	}
	devicesByShop := map[string][]*store.Device{}
	for _, d := range prep.Devices {
		devicesByShop[d.ShopID] = append(devicesByShop[d.ShopID], d)
	}

	for _, s := range prep.Shops {
		s := s
		lang := s.PreferredLanguage
		if lang == "" {
			lang = "hi-IN"
		}
		tz := s.Timezone
		if tz == "" {
			tz = "Asia/Kolkata"
		}
		created := s.CreatedAt
		if created.IsZero() {
			created = time.Now().UTC()
		}
		err := db.WithShop(ctx, tx, s.ID, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `
				INSERT INTO shops (id, name, owner_name, preferred_language, timezone, created_at)
				VALUES ($1, $2, $3, $4, $5, $6)
				ON CONFLICT (id) DO UPDATE SET
					name = EXCLUDED.name,
					owner_name = EXCLUDED.owner_name,
					preferred_language = EXCLUDED.preferred_language,
					timezone = EXCLUDED.timezone`,
				s.ID, s.Name, s.OwnerName, lang, tz, created); err != nil {
				return fmt.Errorf("upsert shop %s: %w", s.ID, err)
			}
			for _, mem := range membersByShop[s.ID] {
				if _, err := tx.Exec(ctx, `
					INSERT INTO shop_members (shop_id, user_id, role)
					VALUES ($1, $2, $3)
					ON CONFLICT (shop_id, user_id) DO UPDATE SET role = EXCLUDED.role`,
					mem.ShopID, mem.UserID, mem.Role); err != nil {
					return fmt.Errorf("upsert member %s/%s: %w", mem.ShopID, mem.UserID, err)
				}
			}
			for _, d := range devicesByShop[s.ID] {
				if _, err := tx.Exec(ctx, `
					INSERT INTO devices (id, shop_id, label, type, status, last_seen_at)
					VALUES ($1, $2, $3, 'MOBILE', 'ACTIVE', $4)
					ON CONFLICT (id) DO UPDATE SET
						label = EXCLUDED.label,
						last_seen_at = COALESCE(EXCLUDED.last_seen_at, devices.last_seen_at)`,
					d.ID, d.ShopID, d.Label, d.LastSeenAt); err != nil {
					return fmt.Errorf("upsert device %s: %w", d.ID, err)
				}
			}
			return nil
		})
		if err != nil {
			return ImportCounts{}, fmt.Errorf("migrate: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return ImportCounts{}, fmt.Errorf("migrate: commit import: %w", err)
	}
	return counts, nil
}

// ShopObjectPrefixes returns the Cloud Storage prefixes that hold audio, transcripts and analysis
// objects for shopID (docs/api-contract.md §12.1).
func ShopObjectPrefixes(shopID string) []string {
	return []string{
		"audio/raw/" + shopID + "/",
		"audio/clean/" + shopID + "/",
		"transcripts/raw/" + shopID + "/",
		"transcripts/clean/" + shopID + "/",
		"analysis/" + shopID + "/",
		"quarantine/" + shopID + "/",
	}
}

// DemoReset deletes all business rows, chunks, sessions, and storage objects of shopID only.
// confirm must equal shopID. Accounts (shops, users, shop_members, devices) stay intact.
func DemoReset(ctx context.Context, b db.Beginner, cleaner ObjectCleaner, shopID, confirm string) (ResetCounts, error) {
	if strings.TrimSpace(shopID) == "" || confirm != shopID {
		return ResetCounts{}, errors.New("migrate: demo-reset requires --shop <id> and matching --confirm <id>")
	}
	var counts ResetCounts
	// Delete order respects foreign keys (children before parents).
	tables := []string{
		"khata_entries",
		"demand_signals",
		"feedback_entries",
		"demand_heatmap",
		"occasion_effects",
		"reports",
		"daily_summaries",
		"chat_messages",
		"audit_log",
		"processing_runs",
		"audio_chunks",
		"upload_intents",
		"sessions",
		"customers",
	}
	err := db.WithShop(ctx, b, shopID, func(tx pgx.Tx) error {
		for _, tbl := range tables {
			tag, err := tx.Exec(ctx, "DELETE FROM "+tbl+" WHERE shop_id = $1", shopID)
			if err != nil {
				return fmt.Errorf("delete %s: %w", tbl, err)
			}
			counts.DBRows += tag.RowsAffected()
		}
		for _, tbl := range []string{"processed_messages", "failed_messages"} {
			tag, err := tx.Exec(ctx, "DELETE FROM "+tbl+" WHERE shop_id = $1", shopID)
			if err != nil {
				return fmt.Errorf("delete %s: %w", tbl, err)
			}
			counts.DBRows += tag.RowsAffected()
		}
		return nil
	})
	if err != nil {
		return ResetCounts{}, fmt.Errorf("migrate: demo-reset db: %w", err)
	}

	if cleaner != nil {
		for _, pfx := range ShopObjectPrefixes(shopID) {
			objs, err := cleaner.ListPrefix(ctx, pfx)
			if err != nil {
				return counts, fmt.Errorf("migrate: list %s: %w", pfx, err)
			}
			for _, obj := range objs {
				if err := cleaner.Delete(ctx, obj); err != nil {
					return counts, fmt.Errorf("migrate: delete %s: %w", obj, err)
				}
				counts.Objects++
			}
		}
	}
	return counts, nil
}

// ParseGSURL splits "gs://bucket/path/to/object" into bucket and object.
func ParseGSURL(raw string) (bucket, object string, ok bool) {
	if !strings.HasPrefix(raw, "gs://") {
		return "", "", false
	}
	rest := strings.TrimPrefix(raw, "gs://")
	i := strings.IndexByte(rest, '/')
	if i <= 0 || i == len(rest)-1 {
		return "", "", false
	}
	return rest[:i], rest[i+1:], true
}

// gcsCleaner implements ObjectCleaner against the GCS JSON API (and fake-gcs-server).
type gcsCleaner struct {
	Client *gcs.Client
}

func (g gcsCleaner) Delete(ctx context.Context, object string) error {
	return g.Client.Delete(ctx, object)
}

func (g gcsCleaner) ListPrefix(ctx context.Context, prefix string) ([]string, error) {
	base := g.Client.Endpoint
	if base == "" {
		base = "https://storage.googleapis.com"
	}
	base = strings.TrimRight(base, "/")
	var out []string
	pageToken := ""
	for {
		u := fmt.Sprintf("%s/storage/v1/b/%s/o?prefix=%s", base, url.PathEscape(g.Client.Bucket), url.QueryEscape(prefix))
		if pageToken != "" {
			u += "&pageToken=" + url.QueryEscape(pageToken)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		if g.Client.Tokens != nil {
			tok, err := g.Client.Tokens.Token(ctx)
			if err != nil {
				return nil, err
			}
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		resp, err := g.Client.HTTP.Do(req)
		if err != nil {
			return nil, err
		}
		raw, rerr := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		resp.Body.Close()
		if rerr != nil {
			return nil, rerr
		}
		if resp.StatusCode/100 != 2 {
			return nil, fmt.Errorf("gcs list: status %d", resp.StatusCode)
		}
		var body struct {
			Items []struct {
				Name string `json:"name"`
			} `json:"items"`
			NextPageToken string `json:"nextPageToken"`
		}
		if err := json.Unmarshal(raw, &body); err != nil {
			return nil, fmt.Errorf("gcs list: decode: %w", err)
		}
		for _, it := range body.Items {
			out = append(out, it.Name)
		}
		if body.NextPageToken == "" {
			break
		}
		pageToken = body.NextPageToken
	}
	return out, nil
}

// DBConfigFromEnv loads the migrator database configuration (supporting DB_USER or DB_IAM_USER,
// and DB_PASSWORD or DB_PASSWORD_FILE as configured in deploy/k8s/base/migrate-job.yaml).
func DBConfigFromEnv(lookup func(string) string, readFile func(string) ([]byte, error)) (db.Config, error) {
	get := func(k, def string) string {
		if v := strings.TrimSpace(lookup(k)); v != "" {
			return v
		}
		return def
	}
	port, err := strconv.Atoi(get("DB_PORT", "5432"))
	if err != nil || port < 1 || port > 65535 {
		return db.Config{}, fmt.Errorf("migrate: invalid DB_PORT %q", lookup("DB_PORT"))
	}
	user := get("DB_USER", get("DB_IAM_USER", ""))
	pw := lookup("DB_PASSWORD")
	if pf := strings.TrimSpace(lookup("DB_PASSWORD_FILE")); pf != "" {
		if strings.TrimSpace(pw) != "" {
			return db.Config{}, errors.New("migrate: set DB_PASSWORD or DB_PASSWORD_FILE, not both")
		}
		b, err := readFile(pf)
		if err != nil {
			return db.Config{}, errors.New("migrate: DB_PASSWORD_FILE: cannot read file")
		}
		pw = strings.TrimSpace(string(b))
	}
	cfg := db.Config{
		Host:     get("DB_HOST", "127.0.0.1"),
		Port:     port,
		Name:     get("DB_NAME", ""),
		User:     user,
		Password: pw,
		SSLMode:  get("DB_SSLMODE", "disable"),
	}
	if _, err := cfg.DSN(); err != nil {
		return db.Config{}, err
	}
	return cfg, nil
}

// ReadStoreBytes loads a store.json from either a local file path or gs://bucket/object.
func ReadStoreBytes(ctx context.Context, objectArg string, openGCS func(bucket, object string) (io.ReadCloser, error)) ([]byte, error) {
	if bucket, obj, ok := ParseGSURL(objectArg); ok {
		rc, err := openGCS(bucket, obj)
		if err != nil {
			return nil, fmt.Errorf("migrate: open %s: %w", objectArg, err)
		}
		defer rc.Close()
		return io.ReadAll(io.LimitReader(rc, 64<<20))
	}
	path := strings.TrimPrefix(objectArg, "file://")
	return os.ReadFile(path)
}
