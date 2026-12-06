package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"voice-book-keeper/backend/internal/auth"
	"voice-book-keeper/backend/internal/db"
	"voice-book-keeper/backend/internal/events"
	"voice-book-keeper/backend/internal/evidence"
	"voice-book-keeper/backend/internal/gcs"
)

func (s *Service) handleGraphQL(w http.ResponseWriter, r *http.Request) {
	if cors(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		gqlErr(w, "POST required", "BAD_USER_INPUT")
		return
	}
	var req gqlReq
	_ = json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&req)
	q := req.Query
	v := req.Variables
	if v == nil {
		v = map[string]any{}
	}
	field := RootField(q)
	args := ParseArgs(q, field, v)
	isPublic := publicFields[field]

	ctx := r.Context()
	claims := s.authenticate(ctx, r)
	if !isPublic && claims == nil {
		gqlErr(w, "unauthenticated", "UNAUTHENTICATED")
		return
	}
	// Agent role is strictly read-only across all v3 and v4 mutations (g12).
	if !isPublic && claims.EffectiveRole() != auth.RoleOwner && mutationFields[field] {
		gqlErr(w, "forbidden", "FORBIDDEN")
		return
	}

	switch field {
	case "login":
		s.handleLogin(w, r, args, v)
		return
	case "signInWithGoogle", "registerShop":
		s.handleGoogleOp(w, r, field, args, v)
		return
	case "signInWithPassword":
		s.handlePasswordSignIn(w, r, argStr(args, v, "idToken"))
		return
	}

	shopID := argStr(args, v, "shopId")
	if shopID == "" && claims != nil {
		shopID = claims.ShopID
	}
	if field == "shop" {
		if id := argStr(args, v, "id"); id != "" {
			shopID = id
		}
	}
	// Shop isolation: a token may only address its own shop.
	if shopID != claims.ShopID {
		gqlErr(w, "forbidden", "FORBIDDEN")
		return
	}

	date := argStr(args, v, "date")
	from := argStr(args, v, "from")
	to := argStr(args, v, "to")
	if (date != "" && !validDate(date)) || (from != "" && !validDate(from)) || (to != "" && !validDate(to)) ||
		(field == "triggerProcessing" && !validDate(date)) || badDateArg(args, v) {
		gqlErr(w, "date must be YYYY-MM-DD", "BAD_USER_INPUT")
		return
	}
	if date == "" {
		date = s.shopDateFor(ctx, shopID, s.now())
	}
	period := argStr(args, v, "period")
	if period == "" {
		period = "DAILY"
	}

	switch field {
	case "me":
		jw(w, http.StatusOK, map[string]any{"data": map[string]any{
			"me": map[string]any{
				"id":     claims.Sub,
				"email":  claims.Email,
				"shopId": claims.ShopID,
				"role":   claims.EffectiveRole(),
			},
		}})
	case "shop":
		sh, devs, err := s.loadShop(ctx, shopID)
		if err != nil {
			gqlErr(w, "failed to load shop", "INTERNAL")
			return
		}
		if sh == nil {
			gqlErr(w, "shop not found", "NOT_FOUND")
			return
		}
		jw(w, http.StatusOK, map[string]any{"data": map[string]any{"shop": sh.toJSON(devs)}})

	case "devices":
		_, devs, err := s.loadShop(ctx, shopID)
		if err != nil {
			gqlErr(w, "failed to load devices", "INTERNAL")
			return
		}
		jw(w, http.StatusOK, map[string]any{"data": map[string]any{"devices": devs}})

	case "chunks":
		out, err := s.queryChunks(ctx, shopID, date)
		if err != nil {
			gqlErr(w, "failed to load chunks", "INTERNAL")
			return
		}
		jw(w, http.StatusOK, map[string]any{"data": map[string]any{"chunks": out}})

	case "session":
		out, err := s.querySessionByID(ctx, shopID, argStr(args, v, "id"))
		if err != nil {
			gqlErr(w, "failed to load session", "INTERNAL")
			return
		}
		jw(w, http.StatusOK, map[string]any{"data": map[string]any{"session": out}})

	case "sessions", "transcripts":
		out, err := s.querySessions(ctx, shopID, date, field == "transcripts")
		if err != nil {
			gqlErr(w, "failed to load sessions", "INTERNAL")
			return
		}
		jw(w, http.StatusOK, map[string]any{"data": map[string]any{field: out}})

	case "khataLedger":
		out, err := s.queryKhata(ctx, shopID, from, to, argBool(args, v, "needsReviewOnly"))
		if err != nil {
			gqlErr(w, "failed to load khata ledger", "INTERNAL")
			return
		}
		jw(w, http.StatusOK, map[string]any{"data": map[string]any{"khataLedger": out}})

	case "needsReview":
		out, err := s.queryKhata(ctx, shopID, "", "", true)
		if err != nil {
			gqlErr(w, "failed to load needsReview", "INTERNAL")
			return
		}
		jw(w, http.StatusOK, map[string]any{"data": map[string]any{"needsReview": out}})

	case "customerDues":
		out, err := s.queryCustomerDues(ctx, shopID)
		if err != nil {
			gqlErr(w, "failed to load customer dues", "INTERNAL")
			return
		}
		jw(w, http.StatusOK, map[string]any{"data": map[string]any{"customerDues": out}})

	case "customers":
		out, err := s.queryCustomers(ctx, shopID)
		if err != nil {
			gqlErr(w, "failed to load customers", "INTERNAL")
			return
		}
		jw(w, http.StatusOK, map[string]any{"data": map[string]any{"customers": out}})

	case "demandBoard":
		out, err := s.queryDemandBoard(ctx, shopID, period, date)
		if err != nil {
			gqlErr(w, "failed to load demand board", "INTERNAL")
			return
		}
		jw(w, http.StatusOK, map[string]any{"data": map[string]any{"demandBoard": out}})

	case "feedbackBoard":
		out, err := s.queryFeedbackBoard(ctx, shopID, period, date)
		if err != nil {
			gqlErr(w, "failed to load feedback board", "INTERNAL")
			return
		}
		jw(w, http.StatusOK, map[string]any{"data": map[string]any{"feedbackBoard": out}})

	case "heatmap":
		if from == "" || to == "" {
			gqlErr(w, "from and to dates are required", "BAD_USER_INPUT")
			return
		}
		if from > to {
			gqlErr(w, "from date must be <= to date", "BAD_USER_INPUT")
			return
		}
		out, err := s.queryHeatmap(ctx, shopID, from, to)
		if err != nil {
			gqlErr(w, "failed to load heatmap", "INTERNAL")
			return
		}
		jw(w, http.StatusOK, map[string]any{"data": map[string]any{"heatmap": out}})

	case "dailySummaries":
		if from == "" || to == "" {
			gqlErr(w, "from and to dates are required", "BAD_USER_INPUT")
			return
		}
		out, err := s.queryDailySummaries(ctx, shopID, from, to)
		if err != nil {
			gqlErr(w, "failed to load daily summaries", "INTERNAL")
			return
		}
		jw(w, http.StatusOK, map[string]any{"data": map[string]any{"dailySummaries": out}})

	case "report", "reports", "improvementScore":
		rep, err := s.queryReport(ctx, shopID, period, date)
		if err != nil {
			gqlErr(w, "failed to load report", "INTERNAL")
			return
		}
		if field == "reports" {
			jw(w, http.StatusOK, map[string]any{"data": map[string]any{"reports": []any{rep}}})
		} else {
			jw(w, http.StatusOK, map[string]any{"data": map[string]any{field: rep}})
		}

	case "processingStatus":
		st, err := s.queryProcessingStatus(ctx, shopID, date)
		if err != nil {
			gqlErr(w, "failed to load processing status", "INTERNAL")
			return
		}
		jw(w, http.StatusOK, map[string]any{"data": map[string]any{"processingStatus": st}})

	case "dashboard":
		dash, err := s.queryDashboard(ctx, shopID, date)
		if err != nil {
			gqlErr(w, "failed to load dashboard", "INTERNAL")
			return
		}
		jw(w, http.StatusOK, map[string]any{"data": map[string]any{"dashboard": dash}})

	case "chatHistory":
		out, err := s.queryChatHistory(ctx, shopID, argInt(args, v, "limit"))
		if err != nil {
			gqlErr(w, "failed to load chat history", "INTERNAL")
			return
		}
		jw(w, http.StatusOK, map[string]any{"data": map[string]any{"chatHistory": out}})

	// ---------- Mutations ----------

	case "triggerProcessing":
		s.mutTriggerProcessing(w, r, claims, shopID, date)

	case "confirmExtraction":
		s.mutConfirmOrDismiss(w, r, claims, "approve", "confirmExtraction", args, v)

	case "dismissExtraction":
		s.mutConfirmOrDismiss(w, r, claims, "reject", "dismissExtraction", args, v)

	case "approveAllClear":
		s.mutApproveAllClear(w, r, claims, shopID)

	case "selectCustomer":
		s.mutSelectCustomer(w, r, claims, args, v)

	case "updateKhataEntry":
		s.mutUpdateKhata(w, r, claims, args, v)

	case "markKhataPaid":
		s.mutMarkKhataPaid(w, r, claims, args, v)

	case "setDemandStatus":
		s.mutSetDemandStatus(w, r, claims, args, v)

	case "addCustomer":
		s.mutAddCustomer(w, r, claims, shopID, args, v)

	case "addCustomerLabel":
		s.mutAddCustomerLabel(w, r, claims, args, v)

	case "registerDevice":
		s.mutRegisterDevice(w, r, shopID, argStr(args, v, "label"))

	case "createUploadSession":
		s.mutCreateUploadSession(w, r, shopID, argStr(args, v, "deviceId"))

	case "updateShopSettings":
		s.mutUpdateShopSettings(w, r, shopID, args, v)

	case "sendChatMessage":
		s.mutSendChatMessage(w, r, claims, shopID, argStr(args, v, "message"))

	case "deleteSession":
		s.mutDeleteSession(w, r, shopID, argStr(args, v, "id"))

	default:
		gqlErr(w, "unknown operation", "BAD_USER_INPUT")
	}
}

// ---------- Read queries (galla_gateway under forced RLS) ----------

func (s *Service) queryChunks(ctx context.Context, shopID, date string) ([]any, error) {
	out := []any{}
	err := db.WithScope(ctx, s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, device_id, shop_id, chunk_seq, started_at, duration_sec, sample_rate, codec, checksum, status, created_at
			FROM audio_chunks
			WHERE shop_id = $1 AND shop_date = $2
			ORDER BY chunk_seq ASC, created_at ASC`, shopID, date)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id, devID, sid, codec, checksum, status string
			var seq, sr int
			var dur float64
			var startedAt, createdAt time.Time
			if err := rows.Scan(&id, &devID, &sid, &seq, &startedAt, &dur, &sr, &codec, &checksum, &status, &createdAt); err != nil {
				return err
			}
			out = append(out, map[string]any{
				"id":          id,
				"deviceId":    devID,
				"shopId":      sid,
				"chunkSeq":    seq,
				"startedAt":   startedAt.UTC().Format(time.RFC3339),
				"durationSec": dur,
				"sampleRate":  sr,
				"codec":       codec,
				"checksum":    checksum,
				"status":      mapChunkStatus(status),
				"createdAt":   createdAt.UTC().Format(time.RFC3339),
			})
		}
		return rows.Err()
	})
	return out, err
}

func mapChunkStatus(st string) string {
	switch st {
	case "RECEIVED":
		return "RECEIVED"
	case "TRANSCRIBING", "TRANSCRIBED":
		return "PROCESSING"
	case "CLEANED":
		return "DONE"
	case "FAILED_WAITING", "CORRUPT", "EXPIRED":
		return "FAILED"
	default:
		return "STORED"
	}
}

func mapSessionStatus(st string) string {
	switch st {
	case "PENDING", "TRANSCRIBING", "TRANSCRIBED", "DONE":
		return st
	case "CLEANED", "ANALYSING":
		return "EXTRACTING"
	case "FAILED_WAITING", "CORRUPT", "EXPIRED":
		return "FAILED"
	default:
		return "PENDING"
	}
}

type sessionRow struct {
	id        string
	shopID    string
	deviceID  *string
	shopDate  string
	startedAt *time.Time
	languages []string
	rawPath   *string
	cleanPath *string
	status    string
	chunkIDs  []string
}

func (s *Service) hydrateSession(ctx context.Context, row sessionRow) map[string]any {
	var lang any
	if len(row.languages) > 0 {
		lang = row.languages[0]
	}
	var started any
	if row.startedAt != nil {
		started = row.startedAt.UTC().Format(time.RFC3339)
	}
	lines := []any{}
	var transcript any
	// Privacy rule (ADR-013): NEVER serve raw_transcript_path (it may contain unredacted personal
	// talk). Only serve clean_transcript_path after transcript-service has labelled and redacted it.
	tPath := ""
	if row.cleanPath != nil && *row.cleanPath != "" {
		tPath = *row.cleanPath
	}
	if tPath != "" && s.GCS != nil && objectUnderShop(tPath, row.shopID) {
		if ct, err := s.loadCleanTranscript(ctx, tPath); err == nil {
			if lang == nil && ct.Language != "" {
				lang = ct.Language
			}
			var sb strings.Builder
			for _, l := range ct.Lines {
				lbl := strings.ToUpper(strings.TrimSpace(l.Label))
				if lbl != "BUSINESS" && lbl != "NOT_BUSINESS" && lbl != "NOT_SURE" {
					if l.Redacted {
						lbl = "NOT_BUSINESS"
					} else {
						lbl = "NOT_SURE"
					}
				}
				labeler := l.Labeler
				if labeler == "" {
					labeler = "fallback"
				}
				lines = append(lines, map[string]any{
					"id":       l.ID,
					"speaker":  l.Speaker,
					"role":     l.Role,
					"text":     l.Text,
					"label":    lbl,
					"redacted": l.IsRedacted(),
					"labeler":  labeler,
				})
				if !l.IsRedacted() && strings.TrimSpace(l.Text) != "" {
					if sb.Len() > 0 {
						sb.WriteByte('\n')
					}
					fmt.Fprintf(&sb, "[%s/%s] %s", l.Speaker, l.Role, l.Text)
				}
			}
			if sb.Len() > 0 {
				transcript = sb.String()
			}
		}
	}
	if row.chunkIDs == nil {
		row.chunkIDs = []string{}
	}
	return map[string]any{
		"id":               row.id,
		"shopId":           row.shopID,
		"deviceId":         row.deviceID,
		"date":             row.shopDate,
		"startedAt":        started,
		"audioChunkIds":    row.chunkIDs,
		"transcript":       transcript,
		"language":         lang,
		"status":           mapSessionStatus(row.status),
		"excerptAudioPath": nil,
		"lines":            lines,
	}
}

func (s *Service) querySessionByID(ctx context.Context, shopID, sessionID string) (any, error) {
	var row *sessionRow
	err := db.WithScope(ctx, s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		var r sessionRow
		err := tx.QueryRow(ctx, `
			SELECT id, shop_id, device_id, to_char(shop_date, 'YYYY-MM-DD'), started_at, languages, raw_transcript_path, clean_transcript_path, status
			FROM sessions WHERE shop_id = $1 AND id = $2`, shopID, sessionID).
			Scan(&r.id, &r.shopID, &r.deviceID, &r.shopDate, &r.startedAt, &r.languages, &r.rawPath, &r.cleanPath, &r.status)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		cRows, err := tx.Query(ctx, `SELECT id FROM audio_chunks WHERE shop_id = $1 AND session_id = $2 ORDER BY chunk_seq ASC`, shopID, r.id)
		if err != nil {
			return err
		}
		defer cRows.Close()
		for cRows.Next() {
			var cid string
			if err := cRows.Scan(&cid); err != nil {
				return err
			}
			r.chunkIDs = append(r.chunkIDs, cid)
		}
		row = &r
		return cRows.Err()
	})
	if err != nil || row == nil {
		return nil, err
	}
	return s.hydrateSession(ctx, *row), nil
}

func (s *Service) querySessions(ctx context.Context, shopID, date string, transcriptsOnly bool) ([]any, error) {
	var list []sessionRow
	err := db.WithScope(ctx, s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		q := `SELECT id, shop_id, device_id, to_char(shop_date, 'YYYY-MM-DD'), started_at, languages, raw_transcript_path, clean_transcript_path, status
		      FROM sessions WHERE shop_id = $1 AND shop_date = $2`
		if transcriptsOnly {
			q += ` AND clean_transcript_path IS NOT NULL`
		}
		q += ` ORDER BY started_at ASC NULLS LAST, id ASC`
		rows, err := tx.Query(ctx, q, shopID, date)
		if err != nil {
			return err
		}
		for rows.Next() {
			var r sessionRow
			if err := rows.Scan(&r.id, &r.shopID, &r.deviceID, &r.shopDate, &r.startedAt, &r.languages, &r.rawPath, &r.cleanPath, &r.status); err != nil {
				rows.Close()
				return err
			}
			list = append(list, r)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()

		for i := range list {
			cRows, err := tx.Query(ctx, `SELECT id FROM audio_chunks WHERE shop_id = $1 AND session_id = $2 ORDER BY chunk_seq ASC`, shopID, list[i].id)
			if err != nil {
				return err
			}
			for cRows.Next() {
				var cid string
				if err := cRows.Scan(&cid); err != nil {
					cRows.Close()
					return err
				}
				list[i].chunkIDs = append(list[i].chunkIDs, cid)
			}
			cRows.Close()
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := make([]any, 0, len(list))
	for _, r := range list {
		out = append(out, s.hydrateSession(ctx, r))
	}
	return out, nil
}

type custInfo struct {
	id        string
	name      string
	phone     *string
	labels    []string
	duePaise  int64
	entries   int
	lastEntry *time.Time
}

func loadCustomerMap(ctx context.Context, tx pgx.Tx, shopID string) (map[string]*custInfo, []string, error) {
	m := map[string]*custInfo{}
	var order []string
	rows, err := tx.Query(ctx, `SELECT id, name, phone, alternative_names FROM customers WHERE shop_id = $1 ORDER BY name ASC, id ASC`, shopID)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		c := &custInfo{}
		if err := rows.Scan(&c.id, &c.name, &c.phone, &c.labels); err != nil {
			rows.Close()
			return nil, nil, err
		}
		if c.labels == nil {
			c.labels = []string{}
		}
		m[c.id] = c
		order = append(order, c.id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, err
	}
	rows.Close()

	// Derive approved balances from khata_entries (ADR-020: balances are never stored).
	kRows, err := tx.Query(ctx, `
		SELECT customer_id, type, amount_paise, paid_paise, created_at
		FROM khata_entries
		WHERE shop_id = $1 AND status = 'APPROVED' AND customer_id IS NOT NULL AND amount_paise IS NOT NULL`, shopID)
	if err != nil {
		return nil, nil, err
	}
	defer kRows.Close()
	for kRows.Next() {
		var cid, typ string
		var amt int64
		var paid *int64
		var createdAt time.Time
		if err := kRows.Scan(&cid, &typ, &amt, &paid, &createdAt); err != nil {
			return nil, nil, err
		}
		c, ok := m[cid]
		if !ok {
			continue
		}
		c.entries++
		if c.lastEntry == nil || createdAt.After(*c.lastEntry) {
			t := createdAt
			c.lastEntry = &t
		}
		if typ == "PAYMENT" {
			c.duePaise -= amt
		} else {
			p := int64(0)
			if paid != nil {
				p = *paid
			}
			c.duePaise += amt - p
		}
	}
	return m, order, kRows.Err()
}

func customerJSON(shopID string, c *custInfo) map[string]any {
	if c == nil {
		return nil
	}
	labels := c.labels
	if labels == nil {
		labels = []string{}
	}
	return map[string]any{
		"id":       c.id,
		"shopId":   shopID,
		"name":     c.name,
		"phone":    c.phone,
		"totalDue": paiseToRupees(c.duePaise),
		"labels":   labels,
	}
}

func (s *Service) queryCustomers(ctx context.Context, shopID string) ([]any, error) {
	out := []any{}
	err := db.WithScope(ctx, s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		m, order, err := loadCustomerMap(ctx, tx, shopID)
		if err != nil {
			return err
		}
		for _, id := range order {
			out = append(out, customerJSON(shopID, m[id]))
		}
		return nil
	})
	return out, err
}

func (s *Service) queryCustomerDues(ctx context.Context, shopID string) ([]any, error) {
	out := []any{}
	err := db.WithScope(ctx, s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		m, order, err := loadCustomerMap(ctx, tx, shopID)
		if err != nil {
			return err
		}
		for _, id := range order {
			c := m[id]
			if c.entries == 0 {
				continue
			}
			var last any
			if c.lastEntry != nil {
				last = c.lastEntry.UTC().Format(time.RFC3339)
			}
			out = append(out, map[string]any{
				"customer":    customerJSON(shopID, c),
				"totalDue":    paiseToRupees(c.duePaise),
				"entryCount":  c.entries,
				"lastEntryAt": last,
			})
		}
		return nil
	})
	return out, err
}

type rawKhataRow struct {
	id            string
	shopID        string
	customerID    *string
	spokenName    string
	sessionID     *string
	typ           string
	itemsRaw      []byte
	amountPaise   *int64
	paidPaise     *int64
	dueHint       *string
	evidenceRaw   []byte
	confidence    float64
	reviewReasons []string
	candidatesRaw []byte
	status        string
	createdAt     time.Time
	cleanPath     *string
	audioPath     *string
}

func (s *Service) queryKhata(ctx context.Context, shopID, from, to string, needsReviewOnly bool) ([]any, error) {
	return s.queryKhataFilter(ctx, shopID, "", from, to, needsReviewOnly)
}

func (s *Service) queryKhataByID(ctx context.Context, shopID, id string) (any, error) {
	list, err := s.queryKhataFilter(ctx, shopID, id, "", "", false)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return list[0], nil
}

func (s *Service) queryKhataFilter(ctx context.Context, shopID, onlyID, from, to string, needsReviewOnly bool) ([]any, error) {
	var rowsList []rawKhataRow
	var custMap map[string]*custInfo

	err := db.WithScope(ctx, s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		var err error
		custMap, _, err = loadCustomerMap(ctx, tx, shopID)
		if err != nil {
			return err
		}
		q := `
			SELECT k.id, k.shop_id, k.customer_id, k.spoken_name, k.session_id, k.type,
			       k.items, k.amount_paise, k.paid_paise, k.due_hint, k.evidence,
			       k.confidence, k.review_reasons, k.candidates, k.status, k.created_at,
			       s.clean_transcript_path,
			       (SELECT c.storage_path FROM audio_chunks c WHERE c.shop_id = k.shop_id AND c.session_id = k.session_id ORDER BY c.chunk_seq ASC LIMIT 1)
			FROM khata_entries k
			LEFT JOIN sessions s ON s.id = k.session_id AND s.shop_id = k.shop_id
			WHERE k.shop_id = $1 AND k.status <> 'REJECTED'`
		qArgs := []any{shopID}
		if onlyID != "" {
			qArgs = append(qArgs, onlyID)
			q += fmt.Sprintf(" AND k.id = $%d", len(qArgs))
		}
		if needsReviewOnly {
			q += " AND k.status = 'PENDING'"
		}
		if from != "" {
			qArgs = append(qArgs, from)
			q += fmt.Sprintf(" AND COALESCE(s.shop_date, (k.created_at AT TIME ZONE 'Asia/Kolkata')::date) >= $%d", len(qArgs))
		}
		if to != "" {
			qArgs = append(qArgs, to)
			q += fmt.Sprintf(" AND COALESCE(s.shop_date, (k.created_at AT TIME ZONE 'Asia/Kolkata')::date) <= $%d", len(qArgs))
		}
		q += " ORDER BY k.created_at DESC, k.id ASC"

		rows, err := tx.Query(ctx, q, qArgs...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r rawKhataRow
			if err := rows.Scan(&r.id, &r.shopID, &r.customerID, &r.spokenName, &r.sessionID, &r.typ,
				&r.itemsRaw, &r.amountPaise, &r.paidPaise, &r.dueHint, &r.evidenceRaw,
				&r.confidence, &r.reviewReasons, &r.candidatesRaw, &r.status, &r.createdAt,
				&r.cleanPath, &r.audioPath); err != nil {
				return err
			}
			rowsList = append(rowsList, r)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}

	// Cache loaded clean transcripts per request so evidence.audioUrl checks are fast.
	transcriptCache := map[string]*evidence.CleanTranscript{}
	out := make([]any, 0, len(rowsList))
	for _, r := range rowsList {
		var custObj any
		if r.customerID != nil {
			if c := custMap[*r.customerID]; c != nil {
				custObj = customerJSON(shopID, c)
			}
		}
		items := []any{}
		_ = json.Unmarshal(r.itemsRaw, &items)
		if items == nil {
			items = []any{}
		}
		reasons := r.reviewReasons
		if reasons == nil {
			reasons = []string{}
		}

		// Hydrate SAME_NAME candidates with Customer objects and rupee balances.
		cands := []any{}
		var rawCands []struct {
			CustomerID   string  `json:"customer_id"`
			CustomerIDCC string  `json:"customerId"`
			BalancePaise *int64  `json:"balance_paise"`
			Balance      float64 `json:"balance"`
			Reason       string  `json:"reason"`
		}
		_ = json.Unmarshal(r.candidatesRaw, &rawCands)
		for _, rc := range rawCands {
			cid := rc.CustomerID
			if cid == "" {
				cid = rc.CustomerIDCC
			}
			c := custMap[cid]
			if c == nil {
				continue
			}
			bal := paiseToRupees(c.duePaise)
			if rc.BalancePaise != nil {
				bal = paiseToRupees(*rc.BalancePaise)
			}
			reason := rc.Reason
			if reason == "" {
				reason = "name"
			}
			cands = append(cands, map[string]any{
				"customer": customerJSON(shopID, c),
				"balance":  bal,
				"reason":   reason,
			})
		}

		// Hydrate evidence + signed 10-minute audioUrl (own shop, BUSINESS or NOT_SURE lines only).
		var ev struct {
			SessionID string   `json:"session_id"`
			LineIDs   []string `json:"line_ids"`
			Words     string   `json:"words"`
			StartSec  *float64 `json:"start_sec"`
			EndSec    *float64 `json:"end_sec"`
		}
		_ = json.Unmarshal(r.evidenceRaw, &ev)
		sessID := ev.SessionID
		if sessID == "" && r.sessionID != nil {
			sessID = *r.sessionID
		}
		if ev.LineIDs == nil {
			ev.LineIDs = []string{}
		}
		audioURL := s.signEvidenceAudio(ctx, shopID, r.cleanPath, r.audioPath, ev.LineIDs, transcriptCache)
		evObj := map[string]any{
			"sessionId": sessID,
			"lineIds":   ev.LineIDs,
			"words":     ev.Words,
			"startSec":  ev.StartSec,
			"endSec":    ev.EndSec,
			"audioUrl":  audioURL,
		}

		out = append(out, map[string]any{
			"id":            r.id,
			"shopId":        r.shopID,
			"customer":      custObj,
			"spokenName":    r.spokenName,
			"reviewReasons": reasons,
			"candidates":    cands,
			"evidence":      evObj,
			"sessionId":     sessID,
			"items":         items,
			"amount":        paisePtrToRupees(r.amountPaise),
			"type":          r.typ,
			"dueHint":       r.dueHint,
			"excerpt":       ev.Words,
			"confidence":    r.confidence,
			"needsReview":   r.status == "PENDING",
			"confirmed":     r.status == "APPROVED",
			"paidAmount":    paisePtrToRupees(r.paidPaise),
			"createdAt":     r.createdAt.UTC().Format(time.RFC3339),
		})
	}
	return out, nil
}

// signEvidenceAudio returns a 10-minute signed GET URL for evidence audio ONLY when:
//   - s.Signer is configured;
//   - the clean transcript belongs to shopID and every cited line is BUSINESS or NOT_SURE (never redacted);
//   - the audio object path sits strictly under audio/(clean|raw)/<shopID>/.
func (s *Service) signEvidenceAudio(ctx context.Context, shopID string, cleanPath, audioPath *string, lineIDs []string, cache map[string]*evidence.CleanTranscript) any {
	if s.Signer == nil || s.GCS == nil || cleanPath == nil || *cleanPath == "" || len(lineIDs) == 0 {
		return nil
	}
	cp := *cleanPath
	if !objectUnderShop(cp, shopID) {
		return nil
	}
	ct, ok := cache[cp]
	if !ok {
		loaded, err := s.loadCleanTranscript(ctx, cp)
		if err != nil {
			cache[cp] = nil
			return nil
		}
		ct = &loaded
		cache[cp] = ct
	}
	if ct == nil {
		return nil
	}
	idx, err := evidence.BuildLineIndex([]evidence.CleanTranscript{*ct})
	if err != nil {
		return nil
	}
	for _, lid := range lineIDs {
		il, exists := idx[lid]
		if !exists || il.Line.IsRedacted() {
			return nil
		}
		lbl := strings.ToUpper(strings.TrimSpace(il.Line.Label))
		if lbl != "BUSINESS" && lbl != "NOT_SURE" {
			return nil
		}
	}

	// Check whether any line in the chunk was redacted; if so, NEVER fall back to unredacted audio/raw.
	hasRedacted := false
	for _, l := range ct.Lines {
		if l.IsRedacted() {
			hasRedacted = true
			break
		}
	}

	// Prefer audio/clean/<shop>/<date>/<chunk>.wav (created when spans were cut), else audio_chunks.storage_path
	// ONLY when no line in the chunk was redacted.
	target := ""
	if ct.ShopDate != "" && ct.ChunkID != "" {
		cleanCandidate := fmt.Sprintf("audio/clean/%s/%s/%s.wav", shopID, ct.ShopDate, ct.ChunkID)
		if _, err := s.GCS.Stat(ctx, cleanCandidate); err == nil {
			target = cleanCandidate
		}
	}
	if target == "" && !hasRedacted && audioPath != nil && *audioPath != "" && objectUnderShop(*audioPath, shopID) {
		target = *audioPath
	}
	if target == "" || !objectUnderShop(target, shopID) {
		return nil
	}
	u, err := gcs.SignedURL(ctx, s.Signer, gcs.SignOptions{
		Method:  http.MethodGet,
		Bucket:  s.Bucket,
		Object:  target,
		Expires: s.audioTTL(),
		Now:     s.now(),
		Host:    s.SignHost,
		Scheme:  s.SignScheme,
	})
	if err != nil {
		return nil
	}
	return u
}

func (s *Service) loadCleanTranscript(ctx context.Context, obj string) (evidence.CleanTranscript, error) {
	rc, err := s.GCS.Open(ctx, obj)
	if err != nil {
		return evidence.CleanTranscript{}, err
	}
	raw, rerr := io.ReadAll(io.LimitReader(rc, 32<<20))
	_ = rc.Close()
	if rerr != nil {
		return evidence.CleanTranscript{}, rerr
	}
	var ct evidence.CleanTranscript
	if err := json.Unmarshal(raw, &ct); err != nil {
		return evidence.CleanTranscript{}, err
	}
	return ct, nil
}

func objectUnderShop(obj, shopID string) bool {
	if shopID == "" || strings.Contains(obj, "..") {
		return false
	}
	parts := strings.Split(obj, "/")
	if len(parts) < 3 {
		return false
	}
	if parts[0] == "analysis" || parts[0] == "quarantine" {
		return parts[1] == shopID
	}
	return parts[2] == shopID
}

func (s *Service) queryDemandBoard(ctx context.Context, shopID, period, date string) ([]any, error) {
	start, end := periodWindow(period, date)
	return s.queryDemandFilter(ctx, shopID, "", start, end)
}

func (s *Service) queryDemandByID(ctx context.Context, shopID, id string) (any, error) {
	list, err := s.queryDemandFilter(ctx, shopID, id, "", "")
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return list[0], nil
}

func (s *Service) queryDemandFilter(ctx context.Context, shopID, onlyID, start, end string) ([]any, error) {
	out := []any{}
	err := db.WithScope(ctx, s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		q := `
			SELECT d.id, d.shop_id, d.item_name, d.count, d.status, COALESCE(d.evidence->>'words', ''),
			       d.confidence, d.needs_review, d.first_seen_at, d.last_seen_at, COALESCE(d.session_id, '')
			FROM demand_signals d
			LEFT JOIN sessions s ON s.id = d.session_id AND s.shop_id = d.shop_id
			WHERE d.shop_id = $1`
		args := []any{shopID}
		if onlyID != "" {
			args = append(args, onlyID)
			q += fmt.Sprintf(" AND d.id = $%d", len(args))
		} else {
			q += ` AND d.status <> 'DISMISSED'`
			if start != "" && end != "" {
				args = append(args, start, end)
				q += fmt.Sprintf(" AND COALESCE(s.shop_date, (d.first_seen_at AT TIME ZONE 'Asia/Kolkata')::date) BETWEEN $%d AND $%d", len(args)-1, len(args))
			}
			q += ` ORDER BY d.count DESC, d.last_seen_at DESC, d.id ASC`
		}
		rows, err := tx.Query(ctx, q, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id, sid, item, status, excerpt, sessID string
			var count int
			var conf float64
			var needsReview bool
			var firstSeen, lastSeen time.Time
			if err := rows.Scan(&id, &sid, &item, &count, &status, &excerpt, &conf, &needsReview, &firstSeen, &lastSeen, &sessID); err != nil {
				return err
			}
			out = append(out, map[string]any{
				"id":          id,
				"shopId":      sid,
				"itemName":    item,
				"count":       count,
				"status":      status,
				"excerpt":     excerpt,
				"confidence":  conf,
				"needsReview": needsReview,
				"firstSeenAt": firstSeen.UTC().Format(time.RFC3339),
				"lastSeenAt":  lastSeen.UTC().Format(time.RFC3339),
				"sessionId":   sessID,
			})
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) queryFeedbackBoard(ctx context.Context, shopID, period, date string) ([]any, error) {
	start, end := periodWindow(period, date)
	return s.queryFeedbackWindow(ctx, shopID, start, end)
}

func (s *Service) queryFeedbackWindow(ctx context.Context, shopID, start, end string) ([]any, error) {
	out := []any{}
	err := db.WithScope(ctx, s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		q := `
			SELECT f.id, f.shop_id, f.category, f.sentiment, f.text, COALESCE(f.evidence->>'words', ''),
			       f.confidence, f.needs_review, COALESCE(f.session_id, ''), f.created_at
			FROM feedback_entries f
			LEFT JOIN sessions s ON s.id = f.session_id AND s.shop_id = f.shop_id
			WHERE f.shop_id = $1 AND f.status <> 'REJECTED'`
		args := []any{shopID}
		if start != "" && end != "" {
			args = append(args, start, end)
			q += fmt.Sprintf(" AND COALESCE(s.shop_date, (f.created_at AT TIME ZONE 'Asia/Kolkata')::date) BETWEEN $%d AND $%d", len(args)-1, len(args))
		}
		q += ` ORDER BY f.created_at DESC, f.id ASC`
		rows, err := tx.Query(ctx, q, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id, sid, cat, sent, text, excerpt, sessID string
			var conf float64
			var needsReview bool
			var createdAt time.Time
			if err := rows.Scan(&id, &sid, &cat, &sent, &text, &excerpt, &conf, &needsReview, &sessID, &createdAt); err != nil {
				return err
			}
			out = append(out, map[string]any{
				"id":          id,
				"shopId":      sid,
				"category":    cat,
				"sentiment":   sent,
				"text":        text,
				"excerpt":     excerpt,
				"confidence":  conf,
				"needsReview": needsReview,
				"sessionId":   sessID,
				"createdAt":   createdAt.UTC().Format(time.RFC3339),
			})
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) queryHeatmap(ctx context.Context, shopID, from, to string) ([]any, error) {
	weeks := isoWeeksInRange(from, to)
	out := []any{}
	if len(weeks) == 0 {
		return out, nil
	}
	err := db.WithScope(ctx, s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT day_of_week, hour, normalized_item, SUM(requests), SUM(refused)
			FROM demand_heatmap
			WHERE shop_id = $1 AND period = ANY($2)
			GROUP BY day_of_week, hour, normalized_item
			ORDER BY day_of_week ASC, hour ASC, normalized_item ASC`, shopID, weeks)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var dow, hour, reqs, ref int
			var item string
			if err := rows.Scan(&dow, &hour, &item, &reqs, &ref); err != nil {
				return err
			}
			out = append(out, map[string]any{
				"dayOfWeek": dow,
				"hour":      hour,
				"item":      item,
				"requests":  reqs,
				"refused":   ref,
			})
		}
		return rows.Err()
	})
	return out, err
}

func isoWeeksInRange(from, to string) []string {
	t1, e1 := time.Parse("2006-01-02", from)
	t2, e2 := time.Parse("2006-01-02", to)
	if e1 != nil || e2 != nil || t2.Before(t1) {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for d := t1; !d.After(t2) && len(out) < 54; d = d.AddDate(0, 0, 1) {
		y, w := d.ISOWeek()
		k := fmt.Sprintf("%04d-W%02d", y, w)
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}

func (s *Service) queryDailySummaries(ctx context.Context, shopID, from, to string) ([]any, error) {
	out := []any{}
	err := db.WithScope(ctx, s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT to_char(shop_date, 'YYYY-MM-DD'), language, summary_text, model_version
			FROM daily_summaries
			WHERE shop_id = $1 AND shop_date >= $2 AND shop_date <= $3
			ORDER BY shop_date DESC, id ASC`, shopID, from, to)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var date, lang, text, mv string
			if err := rows.Scan(&date, &lang, &text, &mv); err != nil {
				return err
			}
			out = append(out, map[string]any{
				"date":         date,
				"language":     lang,
				"summaryText":  text,
				"modelVersion": mv,
			})
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) queryReport(ctx context.Context, shopID, period, date string) (map[string]any, error) {
	dbPeriod := gqlToDBPeriod(period)
	start, end := periodWindow(period, date)
	var out map[string]any
	err := db.WithScope(ctx, s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		recordingHours, err := recentRecordingHours(ctx, tx, shopID, date)
		if err != nil {
			return err
		}
		var id, p, ps, pe string
		var dataRaw, bdRaw []byte
		var score *float64
		var genAt time.Time
		err = tx.QueryRow(ctx, `
			SELECT id, period, to_char(period_start, 'YYYY-MM-DD'), to_char(period_end, 'YYYY-MM-DD'),
			       data, improvement_score, score_breakdown, generated_at
			FROM reports
			WHERE shop_id = $1 AND period = $2 AND period_start = $3
			LIMIT 1`, shopID, dbPeriod, start).
			Scan(&id, &p, &ps, &pe, &dataRaw, &score, &bdRaw, &genAt)
		if err == nil {
			payload := map[string]any{}
			_ = json.Unmarshal(dataRaw, &payload)
			if payload == nil {
				payload = map[string]any{}
			}
			payload["recordingHours"] = recordingHours
			bd := []any{}
			_ = json.Unmarshal(bdRaw, &bd)
			sc := 0.0
			if score != nil {
				sc = *score
			}
			out = map[string]any{
				"id":               id,
				"shopId":           shopID,
				"period":           dbToGQLPeriod(p),
				"periodStart":      ps,
				"periodEnd":        pe,
				"payload":          payload,
				"improvementScore": sc,
				"scoreBreakdown":   bd,
				"generatedAt":      genAt.UTC().Format(time.RFC3339),
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		// Compute deterministic report on the fly when no stored row exists yet.
		var givenPaise, recPaise int64
		kRows, err := tx.Query(ctx, `
			SELECT k.type, k.amount_paise, k.paid_paise
			FROM khata_entries k
			LEFT JOIN sessions s ON s.id = k.session_id AND s.shop_id = k.shop_id
			WHERE k.shop_id = $1 AND k.status = 'APPROVED' AND k.amount_paise IS NOT NULL
			  AND COALESCE(s.shop_date, (k.created_at AT TIME ZONE 'Asia/Kolkata')::date) BETWEEN $2 AND $3`, shopID, start, end)
		if err != nil {
			return err
		}
		for kRows.Next() {
			var typ string
			var amt int64
			var paid *int64
			if err := kRows.Scan(&typ, &amt, &paid); err != nil {
				kRows.Close()
				return err
			}
			if typ == "PAYMENT" {
				recPaise += amt
			} else {
				givenPaise += amt
				if paid != nil {
					recPaise += *paid
				}
			}
		}
		kRows.Close()

		top := []string{}
		demTotal, fulfilled := 0, 0
		dRows, err := tx.Query(ctx, `
			SELECT d.item_name, d.status
			FROM demand_signals d
			LEFT JOIN sessions s ON s.id = d.session_id AND s.shop_id = d.shop_id
			WHERE d.shop_id = $1 AND d.status <> 'DISMISSED'
			  AND COALESCE(s.shop_date, (d.first_seen_at AT TIME ZONE 'Asia/Kolkata')::date) BETWEEN $2 AND $3`, shopID, start, end)
		if err != nil {
			return err
		}
		for dRows.Next() {
			var item, st string
			if err := dRows.Scan(&item, &st); err != nil {
				dRows.Close()
				return err
			}
			demTotal++
			if st == "FULFILLED" {
				fulfilled++
			}
			top = append(top, item)
		}
		dRows.Close()

		themes := []string{}
		pos, totalFb := 0, 0
		fRows, err := tx.Query(ctx, `
			SELECT f.sentiment, f.text
			FROM feedback_entries f
			LEFT JOIN sessions s ON s.id = f.session_id AND s.shop_id = f.shop_id
			WHERE f.shop_id = $1 AND f.status <> 'REJECTED'
			  AND COALESCE(s.shop_date, (f.created_at AT TIME ZONE 'Asia/Kolkata')::date) BETWEEN $2 AND $3`, shopID, start, end)
		if err != nil {
			return err
		}
		for fRows.Next() {
			var sent, txt string
			if err := fRows.Scan(&sent, &txt); err != nil {
				fRows.Close()
				return err
			}
			totalFb++
			if sent == "POSITIVE" {
				pos++
			}
			themes = append(themes, txt)
		}
		fRows.Close()
		sort.Strings(top)
		sort.Strings(themes)

		sent := 70.0
		if totalFb > 0 {
			sent = float64(pos) / float64(totalFb) * 100
		}
		rec := 60.0
		if givenPaise > 0 {
			rec = float64(recPaise) / float64(givenPaise) * 100
			if rec > 100 {
				rec = 100
			}
		}
		dem := 50.0
		if demTotal > 0 {
			dem = float64(fulfilled) / float64(demTotal) * 100
		}
		bd := []map[string]any{
			{"key": "sentimentTrend", "label": "Sentiment trend", "weight": 0.30, "value": sent},
			{"key": "repeatComplaintReduction", "label": "Repeat complaint reduction", "weight": 0.25, "value": 65.0},
			{"key": "demandFulfilment", "label": "Demand fulfilment", "weight": 0.20, "value": dem},
			{"key": "khataRecovery", "label": "Khata recovery", "weight": 0.15, "value": rec},
			{"key": "volumeTrend", "label": "Volume trend", "weight": 0.10, "value": 60.0},
		}
		sc := sent*0.30 + 65*0.25 + dem*0.20 + rec*0.15 + 60*0.10
		out = map[string]any{
			"id":          "report-" + period + "-" + start,
			"shopId":      shopID,
			"period":      period,
			"periodStart": start,
			"periodEnd":   end,
			"payload": map[string]any{
				"totalKhataGiven": paiseToRupees(givenPaise),
				"totalRecovered":  paiseToRupees(recPaise),
				"topDemand":       top,
				"feedbackThemes":  themes,
				"recordingHours":  recordingHours,
			},
			"improvementScore": sc,
			"scoreBreakdown":   bd,
			"generatedAt":      s.now().Format(time.RFC3339),
		}
		return nil
	})
	return out, err
}

// recentRecordingHours groups processed recordings into local calendar hours. It covers the
// selected shop date and its six preceding dates, including recordings without a demand signal.
func recentRecordingHours(ctx context.Context, tx pgx.Tx, shopID, date string) ([]map[string]int, error) {
	rows, err := tx.Query(ctx, `
		SELECT EXTRACT(DOW FROM c.started_at AT TIME ZONE shop.timezone)::int,
		       EXTRACT(HOUR FROM c.started_at AT TIME ZONE shop.timezone)::int,
		       COUNT(*)
		FROM audio_chunks c
		JOIN shops shop ON shop.id = c.shop_id
		WHERE c.shop_id = $1 AND c.shop_date BETWEEN $2::date - 6 AND $2::date
		      AND c.status = 'CLEANED'
		GROUP BY 1, 2 ORDER BY 1, 2`, shopID, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	hours := []map[string]int{}
	for rows.Next() {
		var day, hour, count int
		if err := rows.Scan(&day, &hour, &count); err != nil {
			return nil, err
		}
		hours = append(hours, map[string]int{"dayOfWeek": day, "hour": hour, "count": count})
	}
	return hours, rows.Err()
}

var stageOrder = []string{"UPLOADED", "TRANSCRIBING", "CLEANING", "ANALYSING", "STORING", "DONE", "FAILED_WAITING"}

func (s *Service) queryProcessingStatus(ctx context.Context, shopID, date string) (any, error) {
	var out any
	err := db.WithScope(ctx, s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		var id, state, stage string
		var countsRaw []byte
		var startedAt time.Time
		var finishedAt *time.Time
		err := tx.QueryRow(ctx, `
			SELECT id, state, stage, counts, started_at, finished_at
			FROM processing_runs
			WHERE shop_id = $1 AND shop_date = $2
			ORDER BY started_at DESC
			LIMIT 1`, shopID, date).
			Scan(&id, &state, &stage, &countsRaw, &startedAt, &finishedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}

		cleanedStage := stage
		switch stage {
		case "DONE", "STORING", "ANALYSING":
		default:
			cleanedStage = "CLEANING"
		}
		// Live chunk counts for processedChunks / totalChunks and stageCounts.
		var totalChunks, cleanedChunks int
		chunkByStage := map[string]int{}
		cRows, err := tx.Query(ctx, `SELECT status, COUNT(*) FROM audio_chunks WHERE shop_id = $1 AND shop_date = $2 GROUP BY status`, shopID, date)
		if err != nil {
			return err
		}
		for cRows.Next() {
			var st string
			var cnt int
			if err := cRows.Scan(&st, &cnt); err != nil {
				cRows.Close()
				return err
			}
			totalChunks += cnt
			switch st {
			case "RECEIVED":
				if stage == "TRANSCRIBING" {
					chunkByStage["TRANSCRIBING"] += cnt
				} else {
					chunkByStage["UPLOADED"] += cnt
				}
			case "TRANSCRIBING":
				chunkByStage["TRANSCRIBING"] += cnt
			case "TRANSCRIBED":
				chunkByStage["CLEANING"] += cnt
			case "CLEANED":
				cleanedChunks += cnt
				chunkByStage[cleanedStage] += cnt
			case "FAILED_WAITING", "CORRUPT", "EXPIRED":
				chunkByStage["FAILED_WAITING"] += cnt
			}
		}
		cRows.Close()
		if err := cRows.Err(); err != nil {
			return err
		}

		// Derive stageCounts from live audio_chunks statuses (always valid ProcessingStage keys);
		// fall back to mapping processing_runs.counts keys when no chunks exist yet.
		countsMap := chunkByStage
		if len(countsMap) == 0 {
			rawCounts := map[string]int{}
			_ = json.Unmarshal(countsRaw, &rawCounts)
			countsMap = map[string]int{}
			for k, v := range rawCounts {
				switch k {
				case "RECEIVED", "UPLOADED":
					countsMap["UPLOADED"] += v
				case "TRANSCRIBING":
					countsMap["TRANSCRIBING"] += v
				case "TRANSCRIBED", "CLEANING":
					countsMap["CLEANING"] += v
				case "CLEANED":
					countsMap[cleanedStage] += v
				case "ANALYSING", "STORING", "DONE", "FAILED_WAITING":
					countsMap[k] += v
				case "CORRUPT", "EXPIRED":
					countsMap["FAILED_WAITING"] += v
				}
			}
		}
		stageCounts := []any{}
		for _, st := range stageOrder {
			if c, ok := countsMap[st]; ok {
				stageCounts = append(stageCounts, map[string]any{"stage": st, "count": c})
			}
		}

		gqlState := state
		if gqlState == "FAILED_WAITING" {
			gqlState = "FAILED"
		}
		var fin any
		if finishedAt != nil {
			fin = finishedAt.UTC().Format(time.RFC3339)
		}
		out = map[string]any{
			"id":              id,
			"shopId":          shopID,
			"date":            date,
			"state":           gqlState,
			"stage":           stage,
			"processedChunks": cleanedChunks,
			"totalChunks":     totalChunks,
			"message":         nil,
			"startedAt":       startedAt.UTC().Format(time.RFC3339),
			"finishedAt":      fin,
			"stageCounts":     stageCounts,
		}
		return nil
	})
	return out, err
}

func (s *Service) queryDashboard(ctx context.Context, shopID, date string) (map[string]any, error) {
	var givenPaise, recPaise int64
	var needsReviewCount, openDuesCount int
	err := db.WithScope(ctx, s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		// Today's approved credit/recovery.
		rows, err := tx.Query(ctx, `
			SELECT k.type, k.amount_paise, k.paid_paise
			FROM khata_entries k
			LEFT JOIN sessions s ON s.id = k.session_id AND s.shop_id = k.shop_id
			WHERE k.shop_id = $1 AND k.status = 'APPROVED' AND k.amount_paise IS NOT NULL
			  AND COALESCE(s.shop_date, (k.created_at AT TIME ZONE 'Asia/Kolkata')::date) = $2`, shopID, date)
		if err != nil {
			return err
		}
		for rows.Next() {
			var typ string
			var amt int64
			var paid *int64
			if err := rows.Scan(&typ, &amt, &paid); err != nil {
				rows.Close()
				return err
			}
			if typ == "PAYMENT" {
				recPaise += amt
			} else {
				givenPaise += amt
				if paid != nil {
					recPaise += *paid
				}
			}
		}
		rows.Close()

		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM khata_entries WHERE shop_id = $1 AND status = 'PENDING'`, shopID).Scan(&needsReviewCount); err != nil {
			return err
		}
		custMap, _, err := loadCustomerMap(ctx, tx, shopID)
		if err != nil {
			return err
		}
		for _, c := range custMap {
			if c.duePaise > 0 {
				openDuesCount++
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	dem, err := s.queryDemandFilter(ctx, shopID, "", "", "")
	if err != nil {
		return nil, err
	}
	if len(dem) > 5 {
		dem = dem[:5]
	}
	fb, err := s.queryFeedbackWindow(ctx, shopID, "", "")
	if err != nil {
		return nil, err
	}
	if len(fb) > 5 {
		fb = fb[:5]
	}
	rep, err := s.queryReport(ctx, shopID, "DAILY", date)
	if err != nil {
		return nil, err
	}
	lastJob, err := s.queryProcessingStatus(ctx, shopID, date)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"shopId":               shopID,
		"date":                 date,
		"totalKhataGivenToday": paiseToRupees(givenPaise),
		"totalRecoveredToday":  paiseToRupees(recPaise),
		"openDuesCount":        openDuesCount,
		"topDemand":            dem,
		"latestFeedback":       fb,
		"needsReviewCount":     needsReviewCount,
		"improvementScore":     rep["improvementScore"],
		"lastJob":              lastJob,
	}, nil
}

func (s *Service) queryChatHistory(ctx context.Context, shopID string, limit int) ([]any, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	out := []any{}
	err := db.WithScope(ctx, s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, shop_id, role, content, language, sources, created_at
			FROM (
				SELECT id, shop_id, role, content, language, sources, created_at
				FROM chat_messages
				WHERE shop_id = $1
				ORDER BY created_at DESC, id DESC
				LIMIT $2
			) recent
			ORDER BY created_at ASC, id ASC`, shopID, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id, sid, role, content string
			var lang *string
			var sourcesRaw []byte
			var createdAt time.Time
			if err := rows.Scan(&id, &sid, &role, &content, &lang, &sourcesRaw, &createdAt); err != nil {
				return err
			}
			cited := extractSourceIDs(sourcesRaw)
			out = append(out, map[string]any{
				"id":              id,
				"shopId":          sid,
				"role":            role,
				"content":         content,
				"language":        lang,
				"citedSessionIds": cited,
				"createdAt":       createdAt.UTC().Format(time.RFC3339),
			})
		}
		return rows.Err()
	})
	return out, err
}

func extractSourceIDs(raw []byte) []string {
	var srcs []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &srcs); err == nil && len(srcs) > 0 {
		out := make([]string, 0, len(srcs))
		for _, s := range srcs {
			if s.ID != "" {
				out = append(out, s.ID)
			}
		}
		return out
	}
	var ids []string
	if err := json.Unmarshal(raw, &ids); err == nil && ids != nil {
		return ids
	}
	return []string{}
}

// ---------- Mutations ----------

func (s *Service) mutTriggerProcessing(w http.ResponseWriter, r *http.Request, claims *auth.Claims, shopID, date string) {
	if s.PubSub == nil {
		gqlErr(w, "processing queue not configured", "UNAVAILABLE")
		return
	}
	ctx := r.Context()
	runID := randomID("run-")
	now := s.now()
	var totalChunks int
	err := db.WithScope(ctx, s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM audio_chunks WHERE shop_id = $1 AND shop_date = $2`, shopID, date).Scan(&totalChunks); err != nil {
			return err
		}
		countsJSON, _ := json.Marshal(map[string]int{"UPLOADED": totalChunks})
		_, err := tx.Exec(ctx, `
			INSERT INTO processing_runs (id, shop_id, shop_date, requested_by, state, stage, counts, started_at)
			VALUES ($1, $2, $3, 'owner', 'RUNNING', 'UPLOADED', $4, $5)`,
			runID, shopID, date, countsJSON, now)
		return err
	})
	if err != nil {
		gqlErr(w, "could not start processing run", "INTERNAL")
		return
	}

	ev := events.DayClose{
		Envelope: events.Envelope{
			SchemaVersion: events.SchemaVersion,
			MessageID:     "dc-" + runID,
			ShopID:        shopID,
			OccurredAt:    now,
		},
		Kind:  events.DayCloseOwner,
		Date:  date,
		RunID: runID,
	}
	payload, err := events.Encode(ev)
	if err != nil {
		gqlErr(w, "invalid day.close event", "INTERNAL")
		return
	}
	if _, err := s.PubSub.Publish(ctx, s.topic(events.TopicDayClose), payload, nil); err != nil {
		gqlErr(w, "could not queue processing run", "UNAVAILABLE")
		return
	}
	jw(w, http.StatusOK, map[string]any{"data": map[string]any{
		"triggerProcessing": map[string]any{
			"id":              runID,
			"shopId":          shopID,
			"date":            date,
			"state":           "RUNNING",
			"stage":           "UPLOADED",
			"processedChunks": 0,
			"totalChunks":     totalChunks,
			"message":         nil,
			"startedAt":       now.Format(time.RFC3339),
			"finishedAt":      nil,
			"stageCounts":     []any{map[string]any{"stage": "UPLOADED", "count": totalChunks}},
		},
	}})
}

func (s *Service) mutConfirmOrDismiss(w http.ResponseWriter, r *http.Request, claims *auth.Claims, action, gqlField string, args, vars map[string]any) {
	id, kind := argStr(args, vars, "id"), argStr(args, vars, "kind")
	if id == "" || (kind != "KHATA" && kind != "DEMAND" && kind != "FEEDBACK") {
		gqlErr(w, "id and valid kind required", "BAD_USER_INPUT")
		return
	}
	_, err := s.callRecordDecision(r.Context(), action, map[string]any{
		"shopId":   claims.ShopID,
		"actor":    decisionActor{UserID: claims.Sub, Role: claims.EffectiveRole()},
		"recordId": id,
		"kind":     kind,
	})
	if err != nil {
		writeInternalGQL(w, err)
		return
	}
	jw(w, http.StatusOK, map[string]any{"data": map[string]any{gqlField: true}})
}

func (s *Service) mutApproveAllClear(w http.ResponseWriter, r *http.Request, claims *auth.Claims, shopID string) {
	resp, err := s.callRecordDecision(r.Context(), "approve-all-clear", map[string]any{
		"shopId": shopID,
		"actor":  decisionActor{UserID: claims.Sub, Role: claims.EffectiveRole()},
	})
	if err != nil {
		writeInternalGQL(w, err)
		return
	}
	jw(w, http.StatusOK, map[string]any{"data": map[string]any{"approveAllClear": int(resp.Affected)}})
}

func (s *Service) mutSelectCustomer(w http.ResponseWriter, r *http.Request, claims *auth.Claims, args, vars map[string]any) {
	entryID := argStr(args, vars, "entryId")
	custID := argStr(args, vars, "customerId")
	if entryID == "" || custID == "" {
		gqlErr(w, "entryId and customerId required", "BAD_USER_INPUT")
		return
	}
	_, err := s.callRecordDecision(r.Context(), "select-customer", map[string]any{
		"shopId":     claims.ShopID,
		"actor":      decisionActor{UserID: claims.Sub, Role: claims.EffectiveRole()},
		"recordId":   entryID,
		"customerId": custID,
	})
	if err != nil {
		writeInternalGQL(w, err)
		return
	}
	entry, err := s.queryKhataByID(r.Context(), claims.ShopID, entryID)
	if err != nil || entry == nil {
		gqlErr(w, "not found", "NOT_FOUND")
		return
	}
	jw(w, http.StatusOK, map[string]any{"data": map[string]any{"selectCustomer": entry}})
}

func (s *Service) mutUpdateKhata(w http.ResponseWriter, r *http.Request, claims *auth.Claims, args, vars map[string]any) {
	id := argStr(args, vars, "id")
	if id == "" {
		gqlErr(w, "id required", "BAD_USER_INPUT")
		return
	}
	payload := map[string]any{
		"shopId":   claims.ShopID,
		"actor":    decisionActor{UserID: claims.Sub, Role: claims.EffectiveRole()},
		"recordId": id,
	}
	if amt := argF64(args, vars, "amount"); amt != nil {
		if !validMoney(*amt) {
			gqlErr(w, "amount must be a non-negative number", "BAD_USER_INPUT")
			return
		}
		payload["amountPaise"] = evidence.RupeesToPaise(*amt)
	}
	if rawDH, ok := args["dueHint"]; ok {
		payload["dueHint"] = rawDH
	} else if rawDH, ok := vars["dueHint"]; ok {
		payload["dueHint"] = rawDH
	}
	if _, err := s.callRecordDecision(r.Context(), "update-khata", payload); err != nil {
		writeInternalGQL(w, err)
		return
	}
	entry, err := s.queryKhataByID(r.Context(), claims.ShopID, id)
	if err != nil || entry == nil {
		gqlErr(w, "not found", "NOT_FOUND")
		return
	}
	jw(w, http.StatusOK, map[string]any{"data": map[string]any{"updateKhataEntry": entry}})
}

func (s *Service) mutMarkKhataPaid(w http.ResponseWriter, r *http.Request, claims *auth.Claims, args, vars map[string]any) {
	id := argStr(args, vars, "khataEntryId")
	if id == "" {
		gqlErr(w, "khataEntryId required", "BAD_USER_INPUT")
		return
	}
	payload := map[string]any{
		"shopId":   claims.ShopID,
		"actor":    decisionActor{UserID: claims.Sub, Role: claims.EffectiveRole()},
		"recordId": id,
	}
	if amt := argF64(args, vars, "amount"); amt != nil {
		if !validMoney(*amt) {
			gqlErr(w, "amount must be a non-negative number", "BAD_USER_INPUT")
			return
		}
		payload["amountPaise"] = evidence.RupeesToPaise(*amt)
	}
	if _, err := s.callRecordDecision(r.Context(), "mark-paid", payload); err != nil {
		writeInternalGQL(w, err)
		return
	}
	entry, err := s.queryKhataByID(r.Context(), claims.ShopID, id)
	if err != nil || entry == nil {
		gqlErr(w, "not found", "NOT_FOUND")
		return
	}
	jw(w, http.StatusOK, map[string]any{"data": map[string]any{"markKhataPaid": entry}})
}

func (s *Service) mutSetDemandStatus(w http.ResponseWriter, r *http.Request, claims *auth.Claims, args, vars map[string]any) {
	id := argStr(args, vars, "id")
	st := argStr(args, vars, "status")
	if !demandStatuses[st] {
		gqlErr(w, "status must be OPEN, FULFILLED or DISMISSED", "BAD_USER_INPUT")
		return
	}
	if _, err := s.callRecordDecision(r.Context(), "set-demand-status", map[string]any{
		"shopId":   claims.ShopID,
		"actor":    decisionActor{UserID: claims.Sub, Role: claims.EffectiveRole()},
		"recordId": id,
		"status":   st,
	}); err != nil {
		writeInternalGQL(w, err)
		return
	}
	d, err := s.queryDemandByID(r.Context(), claims.ShopID, id)
	if err != nil || d == nil {
		gqlErr(w, "not found", "NOT_FOUND")
		return
	}
	jw(w, http.StatusOK, map[string]any{"data": map[string]any{"setDemandStatus": d}})
}

func (s *Service) mutAddCustomer(w http.ResponseWriter, r *http.Request, claims *auth.Claims, shopID string, args, vars map[string]any) {
	name := strings.TrimSpace(argStr(args, vars, "name"))
	label := strings.TrimSpace(argStr(args, vars, "label"))
	if name == "" {
		gqlErr(w, "name required", "BAD_USER_INPUT")
		return
	}
	payload := map[string]any{
		"shopId": shopID,
		"actor":  decisionActor{UserID: claims.Sub, Role: claims.EffectiveRole()},
		"name":   name,
	}
	if label != "" {
		payload["label"] = label
	}
	resp, err := s.callRecordDecision(r.Context(), "add-customer", payload)
	if err != nil {
		writeInternalGQL(w, err)
		return
	}

	// Look up the exact customer ID recorded in audit_log for this auditId.
	var custObj map[string]any
	err = db.WithScope(r.Context(), s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		var cid string
		if resp.AuditID > 0 {
			_ = tx.QueryRow(r.Context(), `SELECT COALESCE(record_id, '') FROM audit_log WHERE shop_id = $1 AND id = $2`, shopID, resp.AuditID).Scan(&cid)
		}
		m, _, err := loadCustomerMap(r.Context(), tx, shopID)
		if err != nil {
			return err
		}
		if cid != "" && m[cid] != nil {
			custObj = customerJSON(shopID, m[cid])
			return nil
		}
		for _, c := range m {
			if c.name == name {
				custObj = customerJSON(shopID, c)
				return nil
			}
		}
		return pgx.ErrNoRows
	})
	if err != nil || custObj == nil {
		gqlErr(w, "customer created but could not be loaded", "INTERNAL")
		return
	}
	jw(w, http.StatusOK, map[string]any{"data": map[string]any{"addCustomer": custObj}})
}

func (s *Service) mutAddCustomerLabel(w http.ResponseWriter, r *http.Request, claims *auth.Claims, args, vars map[string]any) {
	custID := argStr(args, vars, "customerId")
	label := strings.TrimSpace(argStr(args, vars, "label"))
	if custID == "" || label == "" {
		gqlErr(w, "customerId and label required", "BAD_USER_INPUT")
		return
	}
	if _, err := s.callRecordDecision(r.Context(), "add-customer-label", map[string]any{
		"shopId":     claims.ShopID,
		"actor":      decisionActor{UserID: claims.Sub, Role: claims.EffectiveRole()},
		"customerId": custID,
		"label":      label,
	}); err != nil {
		writeInternalGQL(w, err)
		return
	}
	var custObj map[string]any
	err := db.WithScope(r.Context(), s.DB, s.scope(claims.ShopID), func(tx pgx.Tx) error {
		m, _, err := loadCustomerMap(r.Context(), tx, claims.ShopID)
		if err != nil {
			return err
		}
		if m[custID] == nil {
			return pgx.ErrNoRows
		}
		custObj = customerJSON(claims.ShopID, m[custID])
		return nil
	})
	if err != nil || custObj == nil {
		gqlErr(w, "not found", "NOT_FOUND")
		return
	}
	jw(w, http.StatusOK, map[string]any{"data": map[string]any{"addCustomerLabel": custObj}})
}

func (s *Service) mutRegisterDevice(w http.ResponseWriter, r *http.Request, shopID, label string) {
	devID := randomID("dev-")
	now := s.now()
	err := db.WithScope(r.Context(), s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		_, err := tx.Exec(r.Context(), `
			INSERT INTO devices (id, shop_id, label, type, status, created_at)
			VALUES ($1, $2, $3, 'MOBILE', 'ACTIVE', $4)`,
			devID, shopID, strings.TrimSpace(label), now)
		return err
	})
	if err != nil {
		gqlErr(w, "could not register device", "INTERNAL")
		return
	}
	jw(w, http.StatusOK, map[string]any{"data": map[string]any{
		"registerDevice": map[string]any{
			"id":         devID,
			"shopId":     shopID,
			"label":      strings.TrimSpace(label),
			"lastSeenAt": nil,
			"chunkCount": 0,
		},
	}})
}

func (s *Service) mutUpdateShopSettings(w http.ResponseWriter, r *http.Request, shopID string, args, vars map[string]any) {
	inp, _ := args["input"].(map[string]any)
	if inp == nil {
		inp, _ = vars["input"].(map[string]any)
	}
	if inp != nil {
		if tz := str(inp, "timezone"); tz != "" && !validTimezone(tz) {
			gqlErr(w, "timezone must be an IANA name such as Asia/Kolkata", "BAD_USER_INPUT")
			return
		}
	}
	err := db.WithScope(r.Context(), s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		var name, ownerName, lang, tz string
		if err := tx.QueryRow(r.Context(), `
			SELECT name, owner_name, preferred_language, timezone FROM shops WHERE id = $1`, shopID).
			Scan(&name, &ownerName, &lang, &tz); err != nil {
			return err
		}
		if inp != nil {
			if x := strings.TrimSpace(str(inp, "name")); x != "" {
				name = x
			}
			if x := strings.TrimSpace(str(inp, "ownerName")); x != "" {
				ownerName = x
			}
			if x := strings.TrimSpace(str(inp, "preferredLanguage")); x != "" {
				lang = x
			}
			if x := strings.TrimSpace(str(inp, "timezone")); x != "" {
				tz = x
			}
		}
		_, err := tx.Exec(r.Context(), `
			UPDATE shops SET name = $1, owner_name = $2, preferred_language = $3, timezone = $4 WHERE id = $5`,
			name, ownerName, lang, tz, shopID)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		gqlErr(w, "shop not found", "NOT_FOUND")
		return
	}
	if err != nil {
		gqlErr(w, "could not update shop settings", "INTERNAL")
		return
	}
	sh, devs, err := s.loadShop(r.Context(), shopID)
	if err != nil || sh == nil {
		gqlErr(w, "shop not found", "NOT_FOUND")
		return
	}
	jw(w, http.StatusOK, map[string]any{"data": map[string]any{"updateShopSettings": sh.toJSON(devs)}})
}

func (s *Service) mutSendChatMessage(w http.ResponseWriter, r *http.Request, claims *auth.Claims, shopID, msg string) {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		gqlErr(w, "message required", "BAD_USER_INPUT")
		return
	}
	ctx := r.Context()
	ans, err := s.callAnalysisChat(ctx, shopID, claims.Sub, msg)
	if err != nil {
		writeInternalGQL(w, err)
		return
	}
	now := s.now()
	userMsgID := randomID("chat-")
	asstMsgID := randomID("chat-")
	sourcesJSON, _ := json.Marshal(ans.Sources)
	if ans.Sources == nil {
		sourcesJSON = []byte("[]")
	}

	err = db.WithScope(ctx, s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO chat_messages (id, shop_id, user_id, role, content, language, sources, created_at)
			VALUES ($1, $2, $3, 'user', $4, $5, '[]'::jsonb, $6)`,
			userMsgID, shopID, claims.Sub, msg, ans.Language, now); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO chat_messages (id, shop_id, user_id, role, content, language, sources, created_at)
			VALUES ($1, $2, $3, 'assistant', $4, $5, $6, $7)`,
			asstMsgID, shopID, claims.Sub, ans.Content, ans.Language, sourcesJSON, now.Add(time.Millisecond))
		return err
	})
	if err != nil {
		gqlErr(w, "could not store chat message", "INTERNAL")
		return
	}

	cited := make([]string, 0, len(ans.Sources))
	for _, src := range ans.Sources {
		if src.ID != "" {
			cited = append(cited, src.ID)
		}
	}
	jw(w, http.StatusOK, map[string]any{"data": map[string]any{
		"sendChatMessage": map[string]any{
			"id":              asstMsgID,
			"shopId":          shopID,
			"role":            "assistant",
			"content":         ans.Content,
			"language":        ans.Language,
			"citedSessionIds": cited,
			"createdAt":       now.Add(time.Millisecond).Format(time.RFC3339),
		},
	}})
}

func (s *Service) mutCreateUploadSession(w http.ResponseWriter, r *http.Request, shopID, deviceID string) {
	if strings.TrimSpace(deviceID) == "" {
		gqlErr(w, "deviceId required", "BAD_USER_INPUT")
		return
	}
	var devStatus string
	err := db.WithScope(r.Context(), s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		return tx.QueryRow(r.Context(), `SELECT status FROM devices WHERE shop_id = $1 AND id = $2`, shopID, deviceID).Scan(&devStatus)
	})
	if err != nil || devStatus != "ACTIVE" {
		gqlErr(w, "forbidden", "FORBIDDEN")
		return
	}
	jw(w, http.StatusOK, map[string]any{"data": map[string]any{"createUploadSession": randomID("upload-")}})
}

func (s *Service) mutDeleteSession(w http.ResponseWriter, r *http.Request, shopID, sessionID string) {
	if sessionID == "" {
		gqlErr(w, "not found", "NOT_FOUND")
		return
	}
	var exists bool
	err := db.WithScope(r.Context(), s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		return tx.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM sessions WHERE shop_id = $1 AND id = $2)`, shopID, sessionID).Scan(&exists)
	})
	if err != nil || !exists {
		gqlErr(w, "not found", "NOT_FOUND")
		return
	}
	gqlErr(w, "session deletion is not permitted on api-gateway", "FORBIDDEN")
}
