package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"voice-book-keeper/backend/internal/auth"
	"voice-book-keeper/backend/internal/db"
	"voice-book-keeper/backend/internal/identity"
)

// RegisterInput is the validated RegisterShopInput (ported from cmd/server/accounts.go).
type RegisterInput struct {
	ShopName, OwnerName, Language, Timezone string
}

var allowedLanguages = map[string]bool{"hi-IN": true, "bn-IN": true, "en-IN": true}

// ParseRegisterInput trims and validates RegisterShopInput (§3.3).
func ParseRegisterInput(in map[string]any) (RegisterInput, error) {
	if in == nil {
		return RegisterInput{}, errors.New("input is required")
	}
	r := RegisterInput{
		ShopName:  strings.TrimSpace(str(in, "shopName")),
		OwnerName: strings.TrimSpace(str(in, "ownerName")),
		Language:  strings.TrimSpace(str(in, "preferredLanguage")),
		Timezone:  strings.TrimSpace(str(in, "timezone")),
	}
	if r.Timezone == "" {
		r.Timezone = DefaultTimezone
	}
	var bad []string
	for name, v := range map[string]string{"shopName": r.ShopName, "ownerName": r.OwnerName} {
		if n := utf8.RuneCountInString(v); n < 1 || n > 80 || strings.ContainsAny(v, "\x00\r\n\t") {
			bad = append(bad, name+" must be 1-80 characters on one line")
		}
	}
	if !allowedLanguages[r.Language] {
		bad = append(bad, "preferredLanguage must be hi-IN, bn-IN or en-IN")
	}
	if !validTimezone(r.Timezone) {
		bad = append(bad, "timezone must be an IANA name such as Asia/Kolkata")
	}
	if len(bad) > 0 {
		sort.Strings(bad)
		return RegisterInput{}, errors.New(strings.Join(bad, "; "))
	}
	return r, nil
}

type dbUser struct {
	ID              string
	Email           string
	IdentitySubject *string
	Provider        string
	DisplayName     string
	PassHash        *string
}

type dbShop struct {
	ID                string
	Name              string
	OwnerName         string
	PreferredLanguage string
	Timezone          string
	CreatedAt         time.Time
}

func (sh dbShop) toJSON(devices []any) map[string]any {
	if devices == nil {
		devices = []any{}
	}
	return map[string]any{
		"id":                sh.ID,
		"name":              sh.Name,
		"ownerName":         sh.OwnerName,
		"preferredLanguage": sh.PreferredLanguage,
		"timezone":          sh.Timezone,
		"createdAt":         sh.CreatedAt.UTC().Format(time.RFC3339),
		"devices":           devices,
	}
}

func (s *Service) isConfiguredJudge(u dbUser) bool {
	return s.Judge.Enabled() &&
		u.Provider == "password" &&
		u.IdentitySubject != nil && *u.IdentitySubject == s.Judge.UID &&
		strings.EqualFold(u.Email, s.Judge.Email)
}

// lookupUserByID reads users (no RLS on users; galla_gateway has SELECT).
func (s *Service) lookupUserByID(ctx context.Context, userID string) (*dbUser, error) {
	var u dbUser
	err := db.WithScope(ctx, s.DB, s.userScope(userID), func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT id, email, identity_subject, provider, display_name, pass_hash
			FROM users WHERE id = $1`, userID).
			Scan(&u.ID, &u.Email, &u.IdentitySubject, &u.Provider, &u.DisplayName, &u.PassHash)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &u, err
}

func (s *Service) lookupUserBySubject(ctx context.Context, subject, provider string) (*dbUser, error) {
	var u dbUser
	// Use a deterministic userScope placeholder just to open a scoped tx with s.Role; users has no RLS.
	err := db.WithScope(ctx, s.DB, s.userScope("lookup"), func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT id, email, identity_subject, provider, display_name, pass_hash
			FROM users WHERE identity_subject = $1 AND provider = $2`, subject, provider).
			Scan(&u.ID, &u.Email, &u.IdentitySubject, &u.Provider, &u.DisplayName, &u.PassHash)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &u, err
}

func (s *Service) lookupUserByEmail(ctx context.Context, email string) (*dbUser, error) {
	var u dbUser
	err := db.WithScope(ctx, s.DB, s.userScope("lookup"), func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT id, email, identity_subject, provider, display_name, pass_hash
			FROM users WHERE lower(email) = lower($1)`, email).
			Scan(&u.ID, &u.Email, &u.IdentitySubject, &u.Provider, &u.DisplayName, &u.PassHash)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &u, err
}

func (s *Service) lookupMembership(ctx context.Context, userID string) (shopID, role string, found bool, err error) {
	err = db.WithScope(ctx, s.DB, s.userScope(userID), func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT shop_id, role FROM shop_members WHERE user_id = $1 ORDER BY created_at ASC LIMIT 1`, userID).
			Scan(&shopID, &role)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	return shopID, role, true, nil
}

func (s *Service) loadShop(ctx context.Context, shopID string) (*dbShop, []any, error) {
	var sh dbShop
	devs := []any{}
	err := db.WithScope(ctx, s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			SELECT id, name, owner_name, preferred_language, timezone, created_at
			FROM shops WHERE id = $1`, shopID).
			Scan(&sh.ID, &sh.Name, &sh.OwnerName, &sh.PreferredLanguage, &sh.Timezone, &sh.CreatedAt); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT d.id, d.shop_id, d.label, d.last_seen_at,
			       (SELECT COUNT(*) FROM audio_chunks c WHERE c.shop_id = d.shop_id AND c.device_id = d.id)
			FROM devices d
			WHERE d.shop_id = $1
			ORDER BY d.created_at ASC, d.id ASC`, shopID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id, sid, label string
			var lastSeen *time.Time
			var cnt int
			if err := rows.Scan(&id, &sid, &label, &lastSeen, &cnt); err != nil {
				return err
			}
			var ls any
			if lastSeen != nil {
				ls = lastSeen.UTC().Format(time.RFC3339)
			}
			devs = append(devs, map[string]any{"id": id, "shopId": sid, "label": label, "lastSeenAt": ls, "chunkCount": cnt})
		}
		return rows.Err()
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	return &sh, devs, nil
}

// authPayload signs an HS256 JWT for u and returns AuthPayload, or nil if u's shop is missing.
func (s *Service) authPayload(ctx context.Context, u dbUser, shopID, role string) (map[string]any, error) {
	sh, devs, err := s.loadShop(ctx, shopID)
	if err != nil || sh == nil {
		return nil, err
	}
	if role == "" {
		role = auth.RoleOwner
	}
	tok, exp := auth.Sign(auth.Claims{Sub: u.ID, Email: u.Email, ShopID: shopID, Role: role})
	return map[string]any{
		"token":     tok,
		"expiresAt": exp.UTC().Format(time.RFC3339),
		"shop":      sh.toJSON(devs),
	}, nil
}

// authenticate validates the Bearer JWT and verifies the account, membership, role, and shop
// are still live in Cloud SQL (P6 follow-up: sessions end immediately with the account).
func (s *Service) authenticate(ctx context.Context, r *http.Request) *auth.Claims {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return nil
	}
	c, err := auth.Parse(strings.TrimPrefix(h, "Bearer "))
	if err != nil {
		return nil
	}
	if !s.accountLive(ctx, c) {
		return nil
	}
	return c
}

func (s *Service) accountLive(ctx context.Context, c *auth.Claims) bool {
	if c == nil || c.Sub == "" || c.ShopID == "" || s.DB == nil {
		return false
	}
	u, err := s.lookupUserByID(ctx, c.Sub)
	if err != nil || u == nil {
		return false
	}
	if u.Provider == "password" && !s.isConfiguredJudge(*u) {
		return false
	}
	if u.Provider == "agent" {
		if u.PassHash == nil || *u.PassHash == "" {
			return false
		}
		if u.ID == "user-agent" && (!s.Agent.Enabled() || c.ShopID != s.Agent.ShopID) {
			return false
		}
		if s.Agent.Enabled() && c.ShopID != s.Agent.ShopID {
			return false
		}
	}
	var role string
	err = db.WithScope(ctx, s.DB, s.userScope(c.Sub), func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT role FROM shop_members WHERE shop_id = $1 AND user_id = $2`,
			c.ShopID, c.Sub).Scan(&role)
	})
	if err != nil || role != c.EffectiveRole() {
		return false
	}
	var exists bool
	err = db.WithScope(ctx, s.DB, s.scope(c.ShopID), func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM shops WHERE id = $1)`, c.ShopID).Scan(&exists)
	})
	return err == nil && exists
}

// createShopSQL creates shop + owner user + OWNER membership + default "Counter" device in one tx.
func (s *Service) createShopSQL(ctx context.Context, email, provider string, subject *string, displayName string, in RegisterInput) (dbUser, string, error) {
	shopID := randomID("shop-")
	userID := randomID("user-")
	devID := randomID("device-")
	now := s.now()
	u := dbUser{
		ID:              userID,
		Email:           email,
		IdentitySubject: subject,
		Provider:        provider,
		DisplayName:     displayName,
	}
	err := db.WithScope(ctx, s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO shops (id, name, owner_name, preferred_language, timezone, created_at)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			shopID, in.ShopName, in.OwnerName, in.Language, in.Timezone, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, email, identity_subject, provider, display_name, created_at)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			userID, email, subject, provider, displayName, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO shop_members (shop_id, user_id, role, created_at)
			VALUES ($1, $2, 'OWNER', $3)`,
			shopID, userID, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO devices (id, shop_id, label, type, status, created_at)
			VALUES ($1, $2, 'Counter', 'MOBILE', 'ACTIVE', $3)`,
			devID, shopID, now); err != nil {
			return err
		}
		return nil
	})
	return u, shopID, err
}

// EnsureJudge provisions the configured judge owner & demo shop in Cloud SQL once per UID
// (ported from cmd/server/judge.go).
func (s *Service) EnsureJudge(ctx context.Context) (string, error) {
	if !s.Judge.Enabled() || s.DB == nil {
		return "", nil
	}
	u, err := s.lookupUserBySubject(ctx, s.Judge.UID, "password")
	if err != nil {
		return "", err
	}
	if u != nil {
		shopID, role, found, err := s.lookupMembership(ctx, u.ID)
		if err != nil {
			return "", err
		}
		if !s.isConfiguredJudge(*u) || !found || role != auth.RoleOwner {
			return "", errors.New("configured judge does not match the persisted owner and shop")
		}
		sh, _, err := s.loadShop(ctx, shopID)
		if err != nil || sh == nil {
			return "", errors.New("configured judge shop is missing")
		}
		return shopID, nil
	}
	if s.RequireImportedJudge {
		return "", nil
	}
	if g, err := s.lookupUserBySubject(ctx, s.Judge.UID, "google"); err != nil {
		return "", err
	} else if g != nil {
		return "", errors.New("judge Identity Platform UID already belongs to a Google owner")
	}
	if e, err := s.lookupUserByEmail(ctx, s.Judge.Email); err != nil {
		return "", err
	} else if e != nil {
		return "", errors.New("judge email already belongs to an account")
	}
	uid := s.Judge.UID
	_, shopID, err := s.createShopSQL(ctx, s.Judge.Email, "password", &uid, "Demo Owner", RegisterInput{
		ShopName:  "Galla Demo Shop",
		OwnerName: "Demo Owner",
		Language:  "en-IN",
		Timezone:  DefaultTimezone,
	})
	return shopID, err
}

// EnsureAgent creates, updates, or disables the read-only agent service account in Cloud SQL
// (ported from cmd/server/accounts.go). Disabling clears pass_hash so existing agent tokens
// fail accountLive immediately without requiring DELETE on users.
func (s *Service) EnsureAgent(ctx context.Context) (string, error) {
	if s.DB == nil {
		return "disabled", nil
	}
	if !s.Agent.Enabled() {
		err := db.WithScope(ctx, s.DB, s.userScope("agent-disable"), func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE users SET pass_hash = NULL WHERE provider = 'agent'`)
			return err
		})
		return "disabled", err
	}
	sh, _, err := s.loadShop(ctx, s.Agent.ShopID)
	if err != nil {
		return "", err
	}
	if sh == nil {
		_ = db.WithScope(ctx, s.DB, s.userScope("agent-disable"), func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE users SET pass_hash = NULL WHERE provider = 'agent'`)
			return err
		})
		return "no-shop", nil
	}

	existing, err := s.lookupUserByID(ctx, "user-agent")
	if err != nil {
		return "", err
	}
	if other, err := s.lookupUserByEmail(ctx, s.Agent.Email); err != nil {
		return "", err
	} else if other != nil && other.ID != "user-agent" {
		_ = db.WithScope(ctx, s.DB, s.userScope("agent-disable"), func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE users SET pass_hash = NULL WHERE provider = 'agent'`)
			return err
		})
		return "email-taken", nil
	}

	status := "updated"
	var passHash string
	if existing == nil {
		status = "created"
		passHash = auth.HashPassword(s.Agent.Password)
	} else if existing.PassHash == nil || !auth.CheckPassword(s.Agent.Password, *existing.PassHash) || auth.NeedsRehash(*existing.PassHash) {
		passHash = auth.HashPassword(s.Agent.Password)
	} else {
		passHash = *existing.PassHash
	}

	now := s.now()
	err = db.WithScope(ctx, s.DB, s.scope(s.Agent.ShopID), func(tx pgx.Tx) error {
		if existing == nil {
			if _, err := tx.Exec(ctx, `
				INSERT INTO users (id, email, identity_subject, provider, display_name, pass_hash, created_at)
				VALUES ('user-agent', $1, NULL, 'agent', 'Galla Agent', $2, $3)`,
				s.Agent.Email, passHash, now); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(ctx, `
				UPDATE users SET email = $1, pass_hash = $2 WHERE id = 'user-agent'`,
				s.Agent.Email, passHash); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO shop_members (shop_id, user_id, role, created_at)
			VALUES ($1, 'user-agent', 'AGENT', $2)
			ON CONFLICT (shop_id, user_id) DO UPDATE SET role = 'AGENT'`,
			s.Agent.ShopID, now); err != nil {
			return err
		}
		return nil
	})
	return status, err
}

// ---------- GraphQL auth operations ----------

func (s *Service) handleLogin(w http.ResponseWriter, r *http.Request, args, vars map[string]any) {
	ctx := r.Context()
	email := argStr(args, vars, "email")
	pw := argStr(args, vars, "password")
	u, err := s.lookupUserByEmail(ctx, email)
	if err != nil || u == nil || u.PassHash == nil || *u.PassHash == "" || !auth.CheckPassword(pw, *u.PassHash) {
		gqlErr(w, "invalid credentials", "UNAUTHENTICATED")
		return
	}
	if auth.NeedsRehash(*u.PassHash) {
		rehashed := auth.HashPassword(pw)
		_ = db.WithScope(ctx, s.DB, s.userScope(u.ID), func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE users SET pass_hash = $1 WHERE id = $2`, rehashed, u.ID)
			return err
		})
	}
	var shopID, role string
	var found bool
	if u.Provider == "agent" && u.ID == "user-agent" {
		if !s.Agent.Enabled() {
			gqlErr(w, "invalid credentials", "UNAUTHENTICATED")
			return
		}
		err = db.WithScope(ctx, s.DB, s.userScope(u.ID), func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `
				SELECT shop_id, role FROM shop_members WHERE user_id = $1 AND shop_id = $2`,
				u.ID, s.Agent.ShopID).Scan(&shopID, &role)
		})
		found = (err == nil)
		if errors.Is(err, pgx.ErrNoRows) {
			err = nil
		}
	} else {
		shopID, role, found, err = s.lookupMembership(ctx, u.ID)
	}
	if err != nil || !found {
		gqlErr(w, "invalid credentials", "UNAUTHENTICATED")
		return
	}
	payload, err := s.authPayload(ctx, *u, shopID, role)
	if err != nil || payload == nil {
		gqlErr(w, "invalid credentials", "UNAUTHENTICATED")
		return
	}
	jw(w, http.StatusOK, map[string]any{"data": map[string]any{"login": payload}})
}

func (s *Service) verifyGoogle(ctx context.Context, tok string) (identity.Claims, string, string) {
	if s.Identity == nil {
		return identity.Claims{}, "UNAVAILABLE", "Google sign-in is not configured"
	}
	c, err := s.Identity.Verify(ctx, tok)
	switch {
	case errors.Is(err, identity.ErrKeysUnavailable):
		log.Printf("google sign-in: %v", err)
		return identity.Claims{}, "UNAVAILABLE", "sign-in temporarily unavailable, retry"
	case err != nil:
		log.Printf("google sign-in refused: %v", err)
		return identity.Claims{}, "UNAUTHENTICATED", "invalid Google sign-in"
	}
	return c, "", ""
}

func (s *Service) handleGoogleOp(w http.ResponseWriter, r *http.Request, field string, args, vars map[string]any) {
	ctx := r.Context()
	c, code, msg := s.verifyGoogle(ctx, argStr(args, vars, "idToken"))
	if code != "" {
		gqlErr(w, msg, code)
		return
	}
	var in RegisterInput
	if field == "registerShop" {
		raw, _ := args["input"].(map[string]any)
		if raw == nil {
			raw, _ = vars["input"].(map[string]any)
		}
		var err error
		if in, err = ParseRegisterInput(raw); err != nil {
			gqlErr(w, err.Error(), "BAD_USER_INPUT")
			return
		}
	}

	u, err := s.lookupUserBySubject(ctx, c.UID, "google")
	if err != nil {
		gqlErr(w, "sign-in failed", "INTERNAL")
		return
	}

	if field == "signInWithGoogle" {
		res := map[string]any{
			"status":      "NEEDS_REGISTRATION",
			"auth":        nil,
			"email":       c.Email,
			"displayName": nilIfEmpty(c.Name),
		}
		if u != nil {
			if shopID, role, found, err := s.lookupMembership(ctx, u.ID); err == nil && found {
				if p, err := s.authPayload(ctx, *u, shopID, role); err == nil && p != nil {
					res["status"], res["auth"] = "SIGNED_IN", p
				}
			}
		}
		jw(w, http.StatusOK, map[string]any{"data": map[string]any{"signInWithGoogle": res}})
		return
	}

	// registerShop: idempotent (one shop per Google UID).
	if u != nil {
		if shopID, role, found, err := s.lookupMembership(ctx, u.ID); err == nil && found {
			if p, err := s.authPayload(ctx, *u, shopID, role); err == nil && p != nil {
				jw(w, http.StatusOK, map[string]any{"data": map[string]any{"registerShop": p}})
				return
			}
		}
	}
	if other, err := s.lookupUserByEmail(ctx, c.Email); err != nil {
		gqlErr(w, "registration failed", "INTERNAL")
		return
	} else if other != nil {
		gqlErr(w, "this email already has an account", "BAD_USER_INPUT")
		return
	}
	if pwU, err := s.lookupUserBySubject(ctx, c.UID, "password"); err != nil {
		gqlErr(w, "registration failed", "INTERNAL")
		return
	} else if pwU != nil {
		gqlErr(w, "this email already has an account", "BAD_USER_INPUT")
		return
	}

	uid := c.UID
	created, shopID, err := s.createShopSQL(ctx, c.Email, "google", &uid, c.Name, in)
	if err != nil {
		gqlErr(w, "registration failed", "INTERNAL")
		return
	}
	log.Printf("registered shop %s", shopID)
	payload, err := s.authPayload(ctx, created, shopID, auth.RoleOwner)
	if err != nil || payload == nil {
		gqlErr(w, "registration failed", "INTERNAL")
		return
	}
	jw(w, http.StatusOK, map[string]any{"data": map[string]any{"registerShop": payload}})
}

func (s *Service) handlePasswordSignIn(w http.ResponseWriter, r *http.Request, tok string) {
	ctx := r.Context()
	if s.Identity == nil {
		gqlErr(w, "email sign-in is unavailable", "UNAVAILABLE")
		return
	}
	if !s.Judge.Enabled() {
		gqlErr(w, "invalid email sign-in", "UNAUTHENTICATED")
		return
	}
	c, err := s.Identity.VerifyPassword(ctx, tok)
	if errors.Is(err, identity.ErrKeysUnavailable) {
		log.Printf("email sign-in: %v", err)
		gqlErr(w, "sign-in temporarily unavailable, retry", "UNAVAILABLE")
		return
	}
	if err != nil || c.UID != s.Judge.UID || !strings.EqualFold(c.Email, s.Judge.Email) {
		gqlErr(w, "invalid email sign-in", "UNAUTHENTICATED")
		return
	}
	u, err := s.lookupUserBySubject(ctx, c.UID, "password")
	if err != nil || u == nil || !s.isConfiguredJudge(*u) {
		gqlErr(w, "invalid email sign-in", "UNAUTHENTICATED")
		return
	}
	shopID, role, found, err := s.lookupMembership(ctx, u.ID)
	if err != nil || !found || role != auth.RoleOwner {
		gqlErr(w, "invalid email sign-in", "UNAUTHENTICATED")
		return
	}
	payload, err := s.authPayload(ctx, *u, shopID, role)
	if err != nil || payload == nil {
		gqlErr(w, "invalid email sign-in", "UNAUTHENTICATED")
		return
	}
	jw(w, http.StatusOK, map[string]any{"data": map[string]any{"signInWithPassword": payload}})
}
