// Package main implements dlq-handler: the dead-letter queue consumer and operator redrive CLI
// (execution-plan P17, ADR-016).
//
// Responsibility:
//   - Consume all 7 dlq-<sub> Pub/Sub subscriptions (configured via DLQ_*_SUBSCRIPTION env vars).
//   - Record failures in failed_messages using IDs, error codes, and fingerprints ONLY — never
//     transcript text, customer names, amounts, or audio.
//   - Mark affected audio_chunks or sessions as CORRUPT (for corrupt audio) or FAILED_WAITING
//     under galla_dlq's all_shops RLS policy.
//   - Automatically redrive TEMPORARY errors with backoff up to MaxRedrives (3).
//   - Provide operator CLI `dlq-handler redrive --id <id> | --fingerprint <fp>`.
//   - Serve unauthenticated /health and /healthz probes.
//
// It never calls any LLM and never writes business tables.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"voice-book-keeper/backend/internal/db"
	"voice-book-keeper/backend/internal/events"
	"voice-book-keeper/backend/internal/pubsub"
)

// MaxRedrives caps automatic and manual redrives per failed message (0001_init.sql CHECK <= 3).
const MaxRedrives = 3

// Route maps one DLQ subscription to the service that failed and the source topic for redrive.
type Route struct {
	EnvKey       string
	Subscription string
	Service      string
	SourceTopic  string
}

// DefaultRoutes returns the 7 DLQ subscriptions created by Terraform (p16-dev.md).
func DefaultRoutes(prefix string, lookup func(string) string) []Route {
	specs := []struct {
		envKey string
		sub    string
		svc    string
		topic  string
	}{
		{"DLQ_VOICE_SUBSCRIPTION", "dlq-voice", "voice-service", events.TopicAudioUploaded},
		{"DLQ_TRANSCRIPT_SUBSCRIPTION", "dlq-transcript", "transcript-service", events.TopicTranscriptReady},
		{"DLQ_RECORD_STATUS_SUBSCRIPTION", "dlq-record-status", "record-service", events.TopicTranscriptReady},
		{"DLQ_RECORD_STATUS_CLEANED_SUBSCRIPTION", "dlq-record-status-cleaned", "record-service", events.TopicTranscriptCleaned},
		{"DLQ_RECORD_DAY_SUBSCRIPTION", "dlq-record-day", "record-service", events.TopicDayClose},
		{"DLQ_ANALYSIS_SUBSCRIPTION", "dlq-analysis", "analysis-service", events.TopicDayReady},
		{"DLQ_RECORD_SUBSCRIPTION", "dlq-record", "record-service", events.TopicAnalysisReady},
	}
	routes := make([]Route, 0, len(specs))
	for _, sp := range specs {
		sub := prefix + sp.sub
		if lookup != nil {
			if v := strings.TrimSpace(lookup(sp.envKey)); v != "" {
				sub = v
			}
		}
		routes = append(routes, Route{
			EnvKey:       sp.envKey,
			Subscription: sub,
			Service:      sp.svc,
			SourceTopic:  prefix + sp.topic,
		})
	}
	return routes
}

// Handler processes dead-lettered messages and runs operator redrives.
type Handler struct {
	DB      db.Beginner
	PubSub  pubsub.Client
	Now     func() time.Time
	Backoff func(ctx context.Context, redriveCount int) error
	Role    string // optional SET LOCAL ROLE for integration tests (e.g. "galla_dlq")
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now().UTC()
}

func (h *Handler) sleepBackoff(ctx context.Context, redriveCount int) error {
	if h.Backoff != nil {
		return h.Backoff(ctx, redriveCount)
	}
	d := 15 * time.Second << redriveCount
	if d > 2*time.Minute {
		d = 2 * time.Minute
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// redriveNote is stored in failed_messages.note: source topic plus base64 of the validated
// ID-only event envelope (never content; poison payloads omit payload_b64).
type redriveNote struct {
	SourceTopic string `json:"source_topic"`
	PayloadB64  string `json:"payload_b64,omitempty"`
	Poison      bool   `json:"poison,omitempty"`
}

// ParsedFailure holds safe metadata extracted from a dead-lettered message (no content).
type ParsedFailure struct {
	Service          string
	MessageKey       string
	ShopID           string
	ChunkID          string
	SessionID        string
	ChunkOrSessionID string
	ErrorClass       string // TEMPORARY, PERMANENT, UNKNOWN
	ErrorCode        string
	Fingerprint      string
	Attempts         int
	RedriveCount     int
	ValidEvent       bool
}

// Fingerprint computes a deterministic, privacy-safe hash of service, error class, and error code.
func Fingerprint(service, errorClass, errorCode string) string {
	sum := sha256.Sum256([]byte(service + "|" + errorClass + "|" + errorCode))
	return hex.EncodeToString(sum[:8])
}

// ParseFailure extracts ONLY IDs and error classification from a DLQ Pub/Sub message.
func ParseFailure(route Route, m pubsub.Message) ParsedFailure {
	pf := ParsedFailure{
		Service:    route.Service,
		MessageKey: m.ID,
		ErrorClass: "UNKNOWN",
		ErrorCode:  "UNKNOWN",
		Attempts:   m.DeliveryAttempt,
	}
	if pf.MessageKey == "" {
		sum := sha256.Sum256(m.Data)
		pf.MessageKey = "msg-" + hex.EncodeToString(sum[:8])
	}
	if v := strings.TrimSpace(m.Attributes["CloudPubSubDeadLetterSourceDeliveryCount"]); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			pf.Attempts = n
		}
	}
	if v := strings.TrimSpace(m.Attributes["redrive_count"]); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			pf.RedriveCount = n
		}
	}
	if c := strings.ToUpper(strings.TrimSpace(m.Attributes["error_class"])); c == "TEMPORARY" || c == "PERMANENT" || c == "UNKNOWN" {
		pf.ErrorClass = c
	}
	if code := strings.TrimSpace(m.Attributes["error_code"]); code != "" {
		pf.ErrorCode = code
	}

	// Validate against the source topic's event schema (IDs and object paths only).
	if ev, err := events.DecodeFor(route.SourceTopic, m.Data); err == nil {
		pf.ValidEvent = true
		switch e := ev.(type) {
		case events.AudioUploaded:
			pf.MessageKey, pf.ShopID, pf.ChunkID = e.MessageID, e.ShopID, e.ChunkID
		case events.TranscriptReady:
			pf.MessageKey, pf.ShopID, pf.ChunkID, pf.SessionID = e.MessageID, e.ShopID, e.ChunkID, e.SessionID
		case events.TranscriptCleaned:
			pf.MessageKey, pf.ShopID, pf.ChunkID = e.MessageID, e.ShopID, e.ChunkID
		case events.DayClose:
			pf.MessageKey, pf.ShopID, pf.ChunkOrSessionID = e.MessageID, e.ShopID, e.RunID
		case events.DayReady:
			pf.MessageKey, pf.ShopID, pf.ChunkOrSessionID = e.MessageID, e.ShopID, e.RunID
		case events.AnalysisReady:
			pf.MessageKey, pf.ShopID, pf.ChunkOrSessionID = e.MessageID, e.ShopID, e.RunID
		}
		if pf.ChunkOrSessionID == "" {
			if pf.ChunkID != "" {
				pf.ChunkOrSessionID = pf.ChunkID
			} else if pf.SessionID != "" {
				pf.ChunkOrSessionID = pf.SessionID
			}
		}
	} else {
		// Malformed or unknown-schema message is PERMANENT / SCHEMA (ADR-016 §5).
		if pf.ErrorClass == "UNKNOWN" {
			pf.ErrorClass = "PERMANENT"
		}
		if pf.ErrorCode == "UNKNOWN" {
			pf.ErrorCode = "SCHEMA"
		}
	}

	if pf.ErrorCode == "CORRUPT" {
		pf.ErrorClass = "PERMANENT"
	}
	pf.Fingerprint = Fingerprint(pf.Service, pf.ErrorClass, pf.ErrorCode)
	return pf
}

// HandleMessage records one dead-lettered message in failed_messages, updates chunk/session
// status (FAILED_WAITING or CORRUPT), and auto-redrives TEMPORARY failures up to MaxRedrives.
func (h *Handler) HandleMessage(ctx context.Context, route Route, m pubsub.Message) error {
	pf := ParseFailure(route, m)

	noteObj := redriveNote{SourceTopic: route.SourceTopic}
	if pf.ValidEvent {
		noteObj.PayloadB64 = base64.StdEncoding.EncodeToString(m.Data)
	} else {
		noteObj.Poison = true
	}
	noteBytes, _ := json.Marshal(noteObj)
	noteStr := string(noteBytes)

	var (
		rowID        int64
		redriveCount int
	)
	now := h.now()
	err := db.WithScope(ctx, h.DB, db.Scope{AllShops: true, Role: h.Role}, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			INSERT INTO failed_messages
				(service, message_key, shop_id, chunk_or_session_id, error_class, error_code,
				 fingerprint, attempts, redrive_count, first_failed_at, last_failed_at, status, note)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$10,'OPEN',$11)
			ON CONFLICT (service, message_key) DO UPDATE SET
				error_class = EXCLUDED.error_class,
				error_code = EXCLUDED.error_code,
				fingerprint = EXCLUDED.fingerprint,
				attempts = GREATEST(failed_messages.attempts, EXCLUDED.attempts),
				redrive_count = GREATEST(failed_messages.redrive_count, EXCLUDED.redrive_count),
				last_failed_at = EXCLUDED.last_failed_at,
				status = 'OPEN',
				note = EXCLUDED.note
			RETURNING id, redrive_count`,
			pf.Service, pf.MessageKey, nullable(pf.ShopID), nullable(pf.ChunkOrSessionID),
			pf.ErrorClass, pf.ErrorCode, pf.Fingerprint, pf.Attempts, minInt(pf.RedriveCount, MaxRedrives),
			now, noteStr).Scan(&rowID, &redriveCount)
		if err != nil {
			return fmt.Errorf("dlq-handler: upsert failed_messages: %w", err)
		}

		targetStatus := "FAILED_WAITING"
		if pf.ErrorCode == "CORRUPT" {
			targetStatus = "CORRUPT"
		}
		if pf.ChunkID != "" {
			if _, err := tx.Exec(ctx, `UPDATE audio_chunks SET status = $1 WHERE id = $2`, targetStatus, pf.ChunkID); err != nil {
				return fmt.Errorf("dlq-handler: update chunk status: %w", err)
			}
		}
		if pf.SessionID != "" {
			if _, err := tx.Exec(ctx, `UPDATE sessions SET status = $1 WHERE id = $2`, targetStatus, pf.SessionID); err != nil {
				return fmt.Errorf("dlq-handler: update session status: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	// Automatic redrive for TEMPORARY errors with backoff and at most MaxRedrives (3).
	if pf.ErrorClass == "TEMPORARY" && pf.ValidEvent && redriveCount < MaxRedrives && h.PubSub != nil {
		if err := h.sleepBackoff(ctx, redriveCount); err != nil {
			return err
		}
		nextCount := redriveCount + 1
		if _, err := h.PubSub.Publish(ctx, route.SourceTopic, m.Data, map[string]string{
			"redrive_count": strconv.Itoa(nextCount),
		}); err != nil {
			return fmt.Errorf("dlq-handler: auto-redrive publish: %w", err)
		}
		return db.WithScope(ctx, h.DB, db.Scope{AllShops: true, Role: h.Role}, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `
				UPDATE failed_messages
				SET status = 'REDRIVEN', redrive_count = $1, resolved_by = 'auto-redrive'
				WHERE id = $2`, nextCount, rowID)
			return err
		})
	}
	return nil
}

// Redrive republishes matching OPEN failed_messages (by numeric id or fingerprint) back to their
// source topic, incrementing redrive_count (up to MaxRedrives) and marking them REDRIVEN.
func (h *Handler) Redrive(ctx context.Context, id int64, fingerprint string) (int, error) {
	if id <= 0 && strings.TrimSpace(fingerprint) == "" {
		return 0, errors.New("dlq-handler redrive: pass --id <n> or --fingerprint <fp>")
	}
	if h.PubSub == nil {
		return 0, errors.New("dlq-handler redrive: pubsub client not configured")
	}

	type row struct {
		ID           int64
		RedriveCount int
		Note         *string
	}
	var rows []row
	err := db.WithScope(ctx, h.DB, db.Scope{AllShops: true, Role: h.Role}, func(tx pgx.Tx) error {
		var (
			q   string
			arg any
		)
		if id > 0 {
			q = `SELECT id, redrive_count, note FROM failed_messages WHERE id = $1 AND status = 'OPEN' AND redrive_count < $2`
			arg = id
		} else {
			q = `SELECT id, redrive_count, note FROM failed_messages WHERE fingerprint = $1 AND status = 'OPEN' AND redrive_count < $2 ORDER BY id`
			arg = strings.TrimSpace(fingerprint)
		}
		r, err := tx.Query(ctx, q, arg, MaxRedrives)
		if err != nil {
			return err
		}
		defer r.Close()
		for r.Next() {
			var it row
			if err := r.Scan(&it.ID, &it.RedriveCount, &it.Note); err != nil {
				return err
			}
			rows = append(rows, it)
		}
		return r.Err()
	})
	if err != nil {
		return 0, err
	}

	redriven := 0
	for _, r := range rows {
		if r.Note == nil || *r.Note == "" {
			continue
		}
		var n redriveNote
		if err := json.Unmarshal([]byte(*r.Note), &n); err != nil || n.SourceTopic == "" || n.PayloadB64 == "" {
			continue
		}
		data, err := base64.StdEncoding.DecodeString(n.PayloadB64)
		if err != nil {
			continue
		}
		nextCount := r.RedriveCount + 1
		if _, err := h.PubSub.Publish(ctx, n.SourceTopic, data, map[string]string{
			"redrive_count": strconv.Itoa(nextCount),
		}); err != nil {
			return redriven, fmt.Errorf("dlq-handler redrive id=%d: %w", r.ID, err)
		}
		if err := db.WithScope(ctx, h.DB, db.Scope{AllShops: true, Role: h.Role}, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `
				UPDATE failed_messages
				SET status = 'REDRIVEN', redrive_count = $1, resolved_by = 'operator'
				WHERE id = $2`, nextCount, r.ID)
			return err
		}); err != nil {
			return redriven, err
		}
		redriven++
	}
	return redriven, nil
}

// HTTPHandler serves /health and /healthz probes on PORT (p16-dev.md).
func (h *Handler) HTTPHandler() http.Handler {
	mux := http.NewServeMux()
	probe := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}
	mux.HandleFunc("/health", probe)
	mux.HandleFunc("/healthz", probe)
	return mux
}

func nullable(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return &s
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
