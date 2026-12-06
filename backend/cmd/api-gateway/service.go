// Package main implements api-gateway: the single public entry point on GKE
// (execution-plan P20, ADR-008, ADR-021, ADR-026, ADR-029).
//
// Responsibility:
//   - Authenticate owners (Identity Platform Google/password) and read-only agent (login)
//     against Cloud SQL (shops, users, shop_members), issuing HS256 JWTs whose liveness is
//     re-checked on every request.
//   - Serve REST signed uploads (POST /v1/uploads, POST /v1/uploads/{id}/complete) and legacy
//     POST /api/upload/chunk (until P22), publishing audio.uploaded.
//   - Serve GraphQL (v3 + v4): read queries through galla_gateway under forced RLS, signed
//     10-minute evidence.audioUrl (own shop + BUSINESS/NOT_SURE spans only), async
//     triggerProcessing (inserts processing_runs + publishes day.close), owner decisions
//     forwarded to record-service internal HTTP, and sendChatMessage forwarded to
//     analysis-service internal HTTP and stored in chat_messages.
//   - Serve public /health and /healthz. Never writes business tables directly and never logs
//     tokens, passwords, transcript text, names, or amounts.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5"

	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/db"
	"voice-book-keeper/backend/internal/gcs"
	"voice-book-keeper/backend/internal/identity"
	"voice-book-keeper/backend/internal/llm"
	"voice-book-keeper/backend/internal/pubsub"
)

const (
	DefaultTimezone = "Asia/Kolkata"
	MaxUploadBytes  = 52428800 // 50 MiB (rest/create-upload.request.json)
)

// Service implements api-gateway's HTTP routes.
type Service struct {
	DB                   db.Beginner
	GCS                  gcs.Store
	Signer               gcs.Signer
	SignHost             string // optional override for V4 signed URL host (tests/local)
	SignScheme           string // optional override for V4 signed URL scheme (tests/local)
	PubSub               pubsub.Client
	Identity             *identity.Verifier
	Judge                config.Judge
	Agent                config.Agent
	Bucket               string
	UploadURLTTL         time.Duration
	AudioURLTTL          time.Duration
	TopicPrefix          string
	InternalToken        string
	RecordServiceURL     string
	AnalysisServiceURL   string
	HTTP                 *http.Client
	Prober               AudioProber
	Now                  func() time.Time
	Role                 string // optional SET LOCAL ROLE for integration tests (e.g. "galla_gateway")
	GeminiBackend        string // reported by /health ("google" | "fake")
	DecisionsMode        string // reported by /health (e.g. "fallback")
	RequireImportedJudge bool   // production judge account comes from the legacy store import
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) topic(name string) string { return s.TopicPrefix + name }

func (s *Service) scope(shopID string) db.Scope {
	return db.Scope{ShopID: shopID, Role: s.Role}
}

func (s *Service) userScope(userID string) db.Scope {
	return db.Scope{UserID: userID, Role: s.Role}
}

func (s *Service) uploadTTL() time.Duration {
	if s.UploadURLTTL > 0 {
		return s.UploadURLTTL
	}
	return config.DefaultUploadURLTTL
}

func (s *Service) audioTTL() time.Duration {
	if s.AudioURLTTL > 0 {
		return s.AudioURLTTL
	}
	return config.DefaultAudioURLTTL
}

func (s *Service) httpClient() *http.Client {
	if s.HTTP != nil {
		return s.HTTP
	}
	return &http.Client{Timeout: 30 * time.Second}
}

// Routes returns the public HTTP handler of api-gateway.
func (s *Service) Routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("/v1/uploads", s.handleCreateUpload)
	mux.HandleFunc("/v1/uploads/", s.handleUploadSubpath)
	mux.HandleFunc("/api/upload/chunk", s.handleLegacyUpload)
	mux.HandleFunc("/graphql", s.handleGraphQL)
	return mux
}

func cors(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization,Content-Type")
	w.Header().Set("Access-Control-Allow-Methods", "GET,POST,OPTIONS")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return true
	}
	return false
}

func jw(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func restErr(w http.ResponseWriter, status int, code, msg string) {
	jw(w, status, map[string]any{"error": map[string]any{"code": code, "message": msg}})
}

func gqlErr(w http.ResponseWriter, msg, code string) {
	jw(w, http.StatusOK, map[string]any{
		"data":   nil,
		"errors": []any{map[string]any{"message": msg, "extensions": map[string]any{"code": code}}},
	})
}

// handleHealth serves public /health and probe /healthz.
func (s *Service) handleHealth(w http.ResponseWriter, r *http.Request) {
	if cors(w, r) {
		return
	}
	dbStatus := "ok"
	if s.DB != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if tx, err := s.DB.Begin(ctx); err != nil {
			dbStatus = "error"
		} else {
			var one int
			if err := tx.QueryRow(ctx, "SELECT 1").Scan(&one); err != nil {
				dbStatus = "error"
			}
			_ = tx.Rollback(ctx)
		}
	}
	psStatus := "ok"
	if s.PubSub == nil {
		psStatus = "unconfigured"
	}
	gem := s.GeminiBackend
	if gem == "" {
		gem = "google"
	}
	dec := s.DecisionsMode
	if dec == "" {
		dec = "fallback"
	}
	status := "ok"
	code := http.StatusOK
	if dbStatus != "ok" {
		status = "degraded"
		code = http.StatusServiceUnavailable
	}
	jw(w, code, map[string]any{
		"status":    status,
		"mock":      false,
		"gemini":    gem,
		"decisions": dec,
		"db":        dbStatus,
		"pubsub":    psStatus,
	})
}

// ---------- internal HTTP clients (record-service & analysis-service) ----------

type decisionActor struct {
	UserID string `json:"userId"`
	Role   string `json:"role"`
}

type decisionResponse struct {
	OK       bool  `json:"ok"`
	Affected int64 `json:"affected"`
	AuditID  int64 `json:"auditId,omitempty"`
}

type internalHTTPError struct {
	Status  int
	Code    string
	Message string
}

func (e *internalHTTPError) Error() string { return e.Message }

func (s *Service) callRecordDecision(ctx context.Context, action string, payload map[string]any) (decisionResponse, error) {
	base := strings.TrimRight(s.RecordServiceURL, "/")
	if base == "" {
		return decisionResponse{}, &internalHTTPError{Status: http.StatusServiceUnavailable, Code: "UNAVAILABLE", Message: "record-service not configured"}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return decisionResponse{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/internal/v1/decisions/"+action, bytes.NewReader(body))
	if err != nil {
		return decisionResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if s.InternalToken != "" {
		req.Header.Set("X-Internal-Token", s.InternalToken)
	}
	resp, err := s.httpClient().Do(req)
	if err != nil {
		return decisionResponse{}, &internalHTTPError{Status: http.StatusBadGateway, Code: "UNAVAILABLE", Message: "record-service unavailable"}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return decisionResponse{}, parseInternalError(resp.StatusCode, raw)
	}
	var out decisionResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return decisionResponse{}, fmt.Errorf("decode record-service response: %w", err)
	}
	return out, nil
}

type chatInternalResponse struct {
	Content  string       `json:"content"`
	Language string       `json:"language"`
	Sources  []llm.Source `json:"sources"`
}

func (s *Service) callAnalysisChat(ctx context.Context, shopID, userID, msg string) (chatInternalResponse, error) {
	base := strings.TrimRight(s.AnalysisServiceURL, "/")
	if base == "" {
		return chatInternalResponse{}, &internalHTTPError{Status: http.StatusServiceUnavailable, Code: "UNAVAILABLE", Message: "analysis-service not configured"}
	}
	body, err := json.Marshal(map[string]any{
		"shopId":  shopID,
		"userId":  userID,
		"message": msg,
	})
	if err != nil {
		return chatInternalResponse{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/internal/v1/chat", bytes.NewReader(body))
	if err != nil {
		return chatInternalResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if s.InternalToken != "" {
		req.Header.Set("X-Internal-Token", s.InternalToken)
	}
	resp, err := s.httpClient().Do(req)
	if err != nil {
		return chatInternalResponse{}, &internalHTTPError{Status: http.StatusBadGateway, Code: "UNAVAILABLE", Message: "assistant is not available now, please try again"}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return chatInternalResponse{}, parseInternalError(resp.StatusCode, raw)
	}
	var out chatInternalResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return chatInternalResponse{}, fmt.Errorf("decode analysis-service response: %w", err)
	}
	return out, nil
}

func parseInternalError(status int, raw []byte) *internalHTTPError {
	var wrapped struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(raw, &wrapped)
	code := wrapped.Error.Code
	msg := wrapped.Error.Message
	if code == "" {
		code = wrapped.Code
		msg = wrapped.Message
	}
	if code == "" {
		switch status {
		case http.StatusNotFound:
			code = "NOT_FOUND"
		case http.StatusBadRequest:
			code = "BAD_USER_INPUT"
		case http.StatusForbidden:
			code = "FORBIDDEN"
		case http.StatusConflict:
			code = "CONFLICT"
		default:
			code = "UNAVAILABLE"
		}
	}
	if msg == "" {
		msg = "request failed"
	}
	// Map record-service HTTP codes to GraphQL extension codes cleanly.
	if status == http.StatusBadRequest {
		code = "BAD_USER_INPUT"
	} else if status == http.StatusNotFound {
		code = "NOT_FOUND"
	} else if status == http.StatusConflict && (code == "NOT_APPROVED" || code == "REVIEW_REQUIRED") {
		code = "BAD_USER_INPUT"
	}
	return &internalHTTPError{Status: status, Code: code, Message: msg}
}

func writeInternalGQL(w http.ResponseWriter, err error) {
	var ie *internalHTTPError
	if errors.As(err, &ie) {
		gqlErr(w, ie.Message, ie.Code)
		return
	}
	gqlErr(w, "internal error", "INTERNAL")
}

// ---------- time, date, ID, money helpers ----------

func randomID(prefix string) string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	return prefix + hex.EncodeToString(b)
}

func validTimezone(tz string) bool {
	if tz == "" || strings.EqualFold(tz, "local") || strings.Contains(tz, "..") {
		return false
	}
	_, err := time.LoadLocation(tz)
	return err == nil
}

func shopLocation(tz string) *time.Location {
	if tz != "" {
		if loc, err := time.LoadLocation(tz); err == nil {
			return loc
		}
	}
	loc, err := time.LoadLocation(DefaultTimezone)
	if err != nil {
		return time.FixedZone("IST", 5*3600+30*60)
	}
	return loc
}

func validDate(d string) bool {
	if len(d) != 10 {
		return false
	}
	t, err := time.Parse("2006-01-02", d)
	return err == nil && t.Format("2006-01-02") == d
}

func validMoney(v float64) bool { return v >= 0 && !math.IsInf(v, 0) && !math.IsNaN(v) }

func paiseToRupees(paise int64) float64 {
	return float64(paise) / 100.0
}

func paisePtrToRupees(p *int64) any {
	if p == nil {
		return nil
	}
	return paiseToRupees(*p)
}

func periodWindow(period, date string) (string, string) {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date, date
	}
	switch period {
	case "WEEKLY", "WEEK":
		off := (int(t.Weekday()) + 6) % 7
		start := t.AddDate(0, 0, -off)
		return start.Format("2006-01-02"), start.AddDate(0, 0, 6).Format("2006-01-02")
	case "MONTHLY", "MONTH":
		start := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
		end := start.AddDate(0, 1, -1)
		return start.Format("2006-01-02"), end.Format("2006-01-02")
	default:
		return date, date
	}
}

func gqlToDBPeriod(p string) string {
	switch p {
	case "WEEKLY":
		return "WEEK"
	case "MONTHLY":
		return "MONTH"
	default:
		return "DAY"
	}
}

func dbToGQLPeriod(p string) string {
	switch p {
	case "WEEK":
		return "WEEKLY"
	case "MONTH":
		return "MONTHLY"
	default:
		return "DAILY"
	}
}

func (s *Service) shopDateFor(ctx context.Context, shopID string, t time.Time) string {
	tz := DefaultTimezone
	if s.DB != nil && shopID != "" {
		_ = db.WithScope(ctx, s.DB, s.scope(shopID), func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT timezone FROM shops WHERE id = $1`, shopID).Scan(&tz)
		})
	}
	return t.In(shopLocation(tz)).Format("2006-01-02")
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
