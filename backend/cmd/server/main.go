// Voice Book Keeper backend: Go + GraphQL (SDL in internal/graph/schema.graphqls, gqlgen.yml) + REST chunk upload.
// Stdlib executor dispatches the contract SDL so MVP runs offline; Gemini providers when GOOGLE_CLOUD_PROJECT or GEMINI_API_KEY is set.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"voice-book-keeper/backend/internal/auth"
	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/gemini"
	"voice-book-keeper/backend/internal/identity"
	"voice-book-keeper/backend/internal/llm"
	"voice-book-keeper/backend/internal/store"
	"voice-book-keeper/backend/internal/stt"
)

const threshold = llm.ConfidenceThreshold

// Checksum returns the hex SHA-256 of chunk bytes (upload integrity, plan §5.2).
func Checksum(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

// IsDuplicateChunk: same device+date with same seq or same checksum is a re-upload.
// An empty checksum never matches (guards missing-checksum uploads false-deduping).
func IsDuplicateChunk(chunks map[string]*store.Chunk, deviceID, date string, seq int, sum string) *store.Chunk {
	// A chunk with the same seq wins over one with the same bytes, so the answer (409 for a
	// reused seq with other audio, else a duplicate ack) never depends on map order (D-45).
	var bySum *store.Chunk
	for _, c := range chunks {
		if c.DeviceID != deviceID || c.Date != date {
			continue
		}
		if c.ChunkSeq == seq {
			return c
		}
		if sum != "" && c.Checksum == sum && (bySum == nil || c.ID < bySum.ID) {
			bySum = c
		}
	}
	return bySum
}

// CustomerDues aggregates confirmed, non-dismissed khata per customer.
// Contract (api-contract §4.2 Customer.totalDue): sum(CREDIT) - sum(PAYMENT),
// where a CREDIT row's PaidAmount (markKhataPaid) also reduces the due.
// Legacy rows with empty Type are treated as CREDIT (seed/test fixtures).
func CustomerDues(s *store.MemStore, shopID string) map[string]float64 {
	dues := map[string]float64{}
	for _, k := range s.Khata {
		if k.ShopID == shopID && k.Confirmed && !k.Dismissed && k.Amount != nil {
			if k.Type == "PAYMENT" {
				dues[k.CustomerName] -= *k.Amount
				continue
			}
			dues[k.CustomerName] += *k.Amount
			if k.PaidAmount != nil {
				dues[k.CustomerName] -= *k.PaidAmount
			}
		}
	}
	return dues
}

type App struct {
	S   *store.MemStore
	STT stt.Provider
	LLM llm.Provider
	// GeminiBackend is "google" (real endpoint), "fake" (GEMINI_ENDPOINT override, local stack and
	// tests) or "" (not configured: Mock providers). Reported by /healthz so a fake-backed stack is
	// never mistaken for a live one (ADR-036).
	GeminiBackend string
	DataDir       string
	// Identity verifies ID tokens for Google onboarding and judge email sign-in.
	Identity *identity.Verifier
	Judge    config.Judge
	// procMu serialises Process runs (QA D-2): two "Process now" taps, or the nightly run plus a
	// tap, must not interleave. Model calls happen outside S.Mu, so the API stays responsive.
	procMu sync.Mutex
}

func sp(s string) *string   { return &s }
func fp(v float64) *float64 { return &v }
func shopJSON(s *store.Shop) map[string]any {
	return map[string]any{"id": s.ID, "name": s.Name, "ownerName": s.OwnerName, "preferredLanguage": s.PreferredLanguage, "timezone": s.Timezone, "createdAt": s.CreatedAt.Format(time.RFC3339), "devices": []any{}}
}
func khataJSON(k *store.Khata) map[string]any {
	items := []any{}
	for _, it := range k.Items {
		items = append(items, it)
	}
	return map[string]any{"id": k.ID, "shopId": k.ShopID, "customer": map[string]any{"id": k.CustomerID, "shopId": k.ShopID, "name": k.CustomerName, "totalDue": 0}, "sessionId": k.SessionID, "items": items, "amount": k.Amount, "type": k.Type, "dueHint": k.DueHint, "excerpt": k.Excerpt, "confidence": k.Confidence, "needsReview": k.NeedsReview, "confirmed": k.Confirmed, "paidAmount": k.PaidAmount, "createdAt": k.CreatedAt.Format(time.RFC3339)}
}
func demandJSON(d *store.Demand) map[string]any {
	return map[string]any{"id": d.ID, "shopId": d.ShopID, "itemName": d.ItemName, "count": d.Count, "status": d.Status, "excerpt": d.Excerpt, "confidence": d.Confidence, "needsReview": d.NeedsReview, "firstSeenAt": d.FirstSeenAt.Format(time.RFC3339), "lastSeenAt": d.LastSeenAt.Format(time.RFC3339), "sessionId": d.SessionID}
}
func fbJSON(f *store.Feedback) map[string]any {
	return map[string]any{"id": f.ID, "shopId": f.ShopID, "category": f.Category, "sentiment": f.Sentiment, "text": f.Text, "excerpt": f.Excerpt, "confidence": f.Confidence, "needsReview": f.NeedsReview, "sessionId": f.SessionID, "createdAt": f.CreatedAt.Format(time.RFC3339)}
}
func sessJSON(s *store.Session) map[string]any {
	return map[string]any{"id": s.ID, "shopId": s.ShopID, "deviceId": s.DeviceID, "date": s.Date, "audioChunkIds": s.AudioChunkIds, "transcript": s.Transcript, "language": s.Language, "status": deref(s.Status), "excerptAudioPath": s.ExcerptAudioPath}
}
func deref(s *string) string {
	if s == nil {
		return "PENDING"
	}
	return *s
}
func jobJSON(j *store.Job) map[string]any {
	if j == nil {
		return nil
	}
	return map[string]any{"id": j.ID, "shopId": j.ShopID, "date": j.Date, "state": j.State, "stage": j.Stage, "processedChunks": j.Processed, "totalChunks": j.Total, "message": j.Message, "startedAt": j.StartedAt, "finishedAt": j.FinishedAt}
}

func (a *App) score(shopId string) (float64, []map[string]any) {
	// Factors: sentiment .30, repeatComplaintReduction .25, demandFulfilment .20, khataRecovery .15, volumeTrend .10
	pos, neg, totalFb, fulfilled, demTotal, paid, cred := 0, 0, 0, 0, 0, 0.0, 0.0
	for _, f := range a.S.Feedback {
		if f.ShopID == shopId && !f.Dismissed {
			totalFb++
			if f.Sentiment == "POSITIVE" {
				pos++
			}
			if f.Sentiment == "NEGATIVE" {
				neg++
			}
		}
	}
	for _, d := range a.S.Demand {
		if d.ShopID == shopId && !d.Dismissed {
			demTotal++
			if d.Status == "FULFILLED" {
				fulfilled++
			}
		}
	}
	for _, k := range a.S.Khata {
		if k.ShopID == shopId && k.Confirmed && !k.Dismissed && k.Amount != nil {
			if k.Type == "PAYMENT" {
				paid += *k.Amount
				continue
			}
			cred += *k.Amount
			if k.PaidAmount != nil {
				paid += *k.PaidAmount
			}
		}
	}
	sent := 70.0
	if totalFb > 0 {
		sent = float64(pos) / float64(totalFb) * 100
	}
	rec := 60.0
	if cred > 0 {
		rec = paid / cred * 100
		if rec > 100 {
			rec = 100 // over-payment must not push the 0-100 score out of range
		}
		if rec < 0 {
			rec = 0
		}
	}
	dem := 50.0
	if demTotal > 0 {
		dem = float64(fulfilled) / float64(demTotal) * 100
	}
	bd := []map[string]any{{"key": "sentimentTrend", "label": "Sentiment trend", "weight": 0.30, "value": sent}, {"key": "repeatComplaintReduction", "label": "Repeat complaint reduction", "weight": 0.25, "value": 65.0}, {"key": "demandFulfilment", "label": "Demand fulfilment", "weight": 0.20, "value": dem}, {"key": "khataRecovery", "label": "Khata recovery", "weight": 0.15, "value": rec}, {"key": "volumeTrend", "label": "Volume trend", "weight": 0.10, "value": 60.0}}
	total := sent*0.30 + 65*0.25 + dem*0.20 + rec*0.15 + 60*0.10
	return total, bd
}

func (a *App) persist() {
	if a.DataDir == "" || a.S == nil {
		return
	}
	if err := a.S.Save(filepath.Join(a.DataDir, "store.json")); err != nil {
		log.Printf("persist: %v", err)
	}
}

// PeriodWindow returns [start,end] (inclusive, YYYY-MM-DD) for a period anchored at date (P1-3).
func PeriodWindow(period, date string) (string, string) {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date, date
	}
	switch period {
	case "WEEKLY":
		// Monday-start week containing date.
		off := (int(t.Weekday()) + 6) % 7
		start := t.AddDate(0, 0, -off)
		return start.Format("2006-01-02"), start.AddDate(0, 0, 6).Format("2006-01-02")
	case "MONTHLY":
		start := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
		end := start.AddDate(0, 1, -1)
		return start.Format("2006-01-02"), end.Format("2006-01-02")
	default:
		return date, date
	}
}

func (a *App) inWindow(sessionID, start, end string) bool {
	s := a.S.Sessions[sessionID]
	if s == nil {
		return true // legacy rows without a session stay visible
	}
	return s.Date >= start && s.Date <= end
}

func (a *App) scoreWindow(shopId, start, end string) (float64, []map[string]any) {
	// Same formula as score() but restricted to rows whose session is in-window.
	pos, neg, totalFb, fulfilled, demTotal := 0, 0, 0, 0, 0
	paid, cred := 0.0, 0.0
	_ = neg
	for _, f := range a.S.Feedback {
		if f.ShopID == shopId && !f.Dismissed && a.inWindow(f.SessionID, start, end) {
			totalFb++
			if f.Sentiment == "POSITIVE" {
				pos++
			}
			if f.Sentiment == "NEGATIVE" {
				neg++
			}
		}
	}
	for _, d := range a.S.Demand {
		if d.ShopID == shopId && !d.Dismissed && a.inWindow(d.SessionID, start, end) {
			demTotal++
			if d.Status == "FULFILLED" {
				fulfilled++
			}
		}
	}
	for _, k := range a.S.Khata {
		if k.ShopID == shopId && k.Confirmed && !k.Dismissed && k.Amount != nil && a.inWindow(k.SessionID, start, end) {
			if k.Type == "PAYMENT" {
				paid += *k.Amount
				continue
			}
			cred += *k.Amount
			if k.PaidAmount != nil {
				paid += *k.PaidAmount
			}
		}
	}
	sent := 70.0
	if totalFb > 0 {
		sent = float64(pos) / float64(totalFb) * 100
	}
	rec := 60.0
	if cred > 0 {
		rec = paid / cred * 100
		if rec > 100 {
			rec = 100
		}
		if rec < 0 {
			rec = 0
		}
	}
	dem := 50.0
	if demTotal > 0 {
		dem = float64(fulfilled) / float64(demTotal) * 100
	}
	bd := []map[string]any{{"key": "sentimentTrend", "label": "Sentiment trend", "weight": 0.30, "value": sent}, {"key": "repeatComplaintReduction", "label": "Repeat complaint reduction", "weight": 0.25, "value": 65.0}, {"key": "demandFulfilment", "label": "Demand fulfilment", "weight": 0.20, "value": dem}, {"key": "khataRecovery", "label": "Khata recovery", "weight": 0.15, "value": rec}, {"key": "volumeTrend", "label": "Volume trend", "weight": 0.10, "value": 60.0}}
	return sent*0.30 + 65*0.25 + dem*0.20 + rec*0.15 + 60*0.10, bd
}

func (a *App) report(shopId, period, date string) map[string]any {
	start, end := PeriodWindow(period, date)
	score, bd := a.scoreWindow(shopId, start, end)
	var given, rec float64
	top := []string{}
	themes := []string{}
	for _, k := range a.S.Khata {
		if k.ShopID == shopId && k.Confirmed && !k.Dismissed && k.Amount != nil && a.inWindow(k.SessionID, start, end) {
			if k.Type == "PAYMENT" {
				rec += *k.Amount
				continue
			}
			given += *k.Amount
			if k.PaidAmount != nil {
				rec += *k.PaidAmount
			}
		}
	}
	for _, d := range a.S.Demand {
		if d.ShopID == shopId && !d.Dismissed && a.inWindow(d.SessionID, start, end) {
			top = append(top, d.ItemName)
		}
	}
	for _, f := range a.S.Feedback {
		if f.ShopID == shopId && !f.Dismissed && a.inWindow(f.SessionID, start, end) {
			themes = append(themes, f.Text)
		}
	}
	sort.Strings(top)
	sort.Strings(themes)
	return map[string]any{"id": "report-" + period + "-" + start, "shopId": shopId, "period": period, "periodStart": start, "periodEnd": end, "payload": map[string]any{"totalKhataGiven": given, "totalRecovered": rec, "topDemand": top, "feedbackThemes": themes}, "improvementScore": score, "scoreBreakdown": bd, "generatedAt": time.Now().Format(time.RFC3339)}
}

// customerID finds the shop's customer for a spoken name: an exact name match first, then a
// case-insensitive one; among several, the smallest ID, so the choice never depends on map order
// (D-38). A new name creates a customer.
func (a *App) customerID(shopID, name string) string {
	best, bestExact := "", false
	for _, c := range a.S.Customers {
		if c.ShopID != shopID || !strings.EqualFold(c.Name, name) {
			continue
		}
		exact := c.Name == name
		if best == "" || (exact && !bestExact) || (exact == bestExact && c.ID < best) {
			best, bestExact = c.ID, exact
		}
	}
	if best != "" {
		return best
	}
	id := a.S.NextID("cust")
	a.S.Customers[id] = &store.Customer{ID: id, ShopID: shopID, Name: name}
	return id
}

func cors(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization,Content-Type")
	w.Header().Set("Access-Control-Allow-Methods", "GET,POST,OPTIONS")
	if r.Method == "OPTIONS" {
		w.WriteHeader(204)
		return true
	}
	return false
}
func jw(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
func gqlErr(w http.ResponseWriter, msg, code string) {
	jw(w, 200, map[string]any{"errors": []any{map[string]any{"message": msg, "extensions": map[string]any{"code": code}}}})
}

// auth returns the session of the request's bearer token, or nil. A token is a session only
// while its account is live: signature and expiry alone are not enough, because a token
// outlives a removed agent account or a deleted shop or user by up to its full lifetime.
func (a *App) auth(r *http.Request) *auth.Claims {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return nil
	}
	c, e := auth.Parse(strings.TrimPrefix(h, "Bearer "))
	if e != nil {
		return nil
	}
	a.S.Mu.RLock()
	defer a.S.Mu.RUnlock()
	if !a.accountLive(c) {
		return nil
	}
	return c
}

// accountLive reports whether the token's user still exists, still belongs to the token's
// shop with the token's role, and that shop still exists. Caller holds S.Mu (read is enough).
func (a *App) accountLive(c *auth.Claims) bool {
	s := a.S
	if c.Sub == "" || s.ShopByID(c.ShopID) == nil {
		return false
	}
	for _, u := range s.Users {
		if u.ID != c.Sub {
			continue
		}
		role := u.Role
		if role == "" {
			role = auth.RoleOwner
		}
		return u.ShopID == c.ShopID && role == c.EffectiveRole() && (u.PasswordUID == "" || a.isConfiguredJudge(u))
	}
	return false
}

func (a *App) upload(w http.ResponseWriter, r *http.Request) {
	if cors(w, r) {
		return
	}
	claims := a.auth(r)
	if claims == nil {
		jw(w, 401, map[string]any{"error": map[string]any{"code": "UNAUTHENTICATED", "message": "login required"}})
		return
	}
	// The agent account is read-only (ADR-021, D-108b): it never stores audio.
	if claims.EffectiveRole() != auth.RoleOwner {
		jw(w, 403, map[string]any{"error": map[string]any{"code": "FORBIDDEN", "message": "read-only account"}})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 11<<20)
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		jw(w, 400, map[string]any{"error": map[string]any{"code": "BAD_REQUEST", "message": err.Error()}})
		return
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		jw(w, 400, map[string]any{"error": map[string]any{"code": "BAD_REQUEST", "message": "file required"}})
		return
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		jw(w, 400, map[string]any{"error": map[string]any{"code": "BAD_REQUEST", "message": "read file"}})
		return
	}
	if len(data) > 10<<20 {
		jw(w, 413, map[string]any{"error": map[string]any{"code": "TOO_LARGE", "message": ">10MB"}})
		return
	}
	codec := strings.Split(r.FormValue("codec"), ";")[0]
	if codec != "audio/webm" && codec != "audio/wav" && codec != "audio/ogg" && codec != "audio/mpeg" {
		jw(w, 415, map[string]any{"error": map[string]any{"code": "UNSUPPORTED_CODEC", "message": codec}})
		return
	}
	sum := Checksum(data)
	if sum != r.FormValue("checksum") {
		jw(w, 409, map[string]any{"error": map[string]any{"code": "CHECKSUM_MISMATCH", "message": "sha256 mismatch"}})
		return
	}
	shopId, devId := r.FormValue("shopId"), strings.TrimSpace(r.FormValue("deviceId"))
	if devId == "" {
		jw(w, 400, map[string]any{"error": map[string]any{"code": "BAD_REQUEST", "message": "deviceId required"}})
		return
	}
	if shopId != claims.ShopID {
		jw(w, 403, map[string]any{"error": map[string]any{"code": "FORBIDDEN", "message": "shop mismatch"}})
		return
	}
	// chunkSeq is part of the chunk identity (ADR-008); a bad value must not become 0 and
	// collide with the real chunk 0.
	seq, err := strconv.Atoi(strings.TrimSpace(r.FormValue("chunkSeq")))
	if err != nil || seq < 0 {
		jw(w, 400, map[string]any{"error": map[string]any{"code": "BAD_REQUEST", "message": "chunkSeq must be an integer >= 0"}})
		return
	}
	started, err := time.Parse(time.RFC3339, r.FormValue("startedAt"))
	if err != nil {
		jw(w, 400, map[string]any{"error": map[string]any{"code": "BAD_REQUEST", "message": "startedAt"}})
		return
	}
	// Contract §5.4: durationSec must be a positive number.
	dur, err := strconv.ParseFloat(strings.TrimSpace(r.FormValue("durationSec")), 64)
	if err != nil || !(dur > 0) || math.IsInf(dur, 0) {
		jw(w, 400, map[string]any{"error": map[string]any{"code": "BAD_REQUEST", "message": "durationSec must be > 0"}})
		return
	}
	sr, _ := strconv.Atoi(r.FormValue("sampleRate"))
	a.S.Mu.Lock()
	defer a.S.Mu.Unlock()
	// The shop-local day the chunk was recorded, whatever offset the phone sent (QA decision 5).
	date := ShopDate(a.S.Shops[shopId], started)
	if a.S.Devices[devId] == nil {
		a.S.Devices[devId] = &store.Device{ID: devId, ShopID: shopId, Label: devId}
	}
	if a.S.Devices[devId].ShopID != shopId {
		jw(w, 403, map[string]any{"error": map[string]any{"code": "FORBIDDEN", "message": "device mismatch"}})
		return
	}
	if dup := IsDuplicateChunk(a.S.Chunks, devId, date, seq, sum); dup != nil {
		// Same identity but different bytes: NOT an acknowledgement, or the device would delete
		// audio that was never stored (ADR-010). The client must keep the chunk and alert.
		if dup.Checksum != sum && dup.ChunkSeq == seq {
			jw(w, 409, map[string]any{"error": map[string]any{"code": "CHUNK_CONFLICT", "message": "chunkSeq already used with different audio"}})
			return
		}
		jw(w, 200, map[string]any{"chunkId": dup.ID, "status": "RECEIVED", "chunkSeq": seq, "duplicate": true})
		return
	}
	id := a.S.NextID("chunk")
	ext := ".webm"
	if codec == "audio/wav" {
		ext = ".wav"
	}
	dir := filepath.Join(a.DataDir, "audio", shopId, date)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		jw(w, 500, map[string]any{"error": map[string]any{"code": "INTERNAL", "message": "store chunk"}})
		return
	}
	path := filepath.Join(dir, id+ext)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		jw(w, 500, map[string]any{"error": map[string]any{"code": "INTERNAL", "message": "store chunk"}})
		return
	}
	_ = hdr
	a.S.Chunks[id] = &store.Chunk{ID: id, DeviceID: devId, ShopID: shopId, Checksum: sum, Codec: codec, Path: path, ChunkSeq: seq, StartedAt: started, DurationSec: dur, SampleRate: sr, Status: "RECEIVED", Date: date, CreatedAt: time.Now()}
	now := time.Now()
	a.S.Devices[devId].LastSeenAt = &now
	a.S.Devices[devId].ChunkCount++
	// group into session for date
	found := false
	for _, s := range a.S.Sessions {
		if s.ShopID == shopId && s.Date == date {
			s.AudioChunkIds = append(s.AudioChunkIds, id)
			found = true
		}
	}
	if !found {
		s := &store.Session{ID: a.S.NextID("sess"), ShopID: shopId, DeviceID: &devId, Date: date, StartedAt: &started, Status: sp("PENDING"), AudioChunkIds: []string{id}}
		a.S.Sessions[s.ID] = s
	}
	a.persist()
	jw(w, 201, map[string]any{"chunkId": id, "status": "RECEIVED", "chunkSeq": seq, "clientChunkId": r.FormValue("clientChunkId"), "duplicate": false})
}

type gqlReq struct {
	Query         string         `json:"query"`
	Variables     map[string]any `json:"variables"`
	OperationName string         `json:"operationName"`
}

// --- GraphQL argument binding (P0-1): bind by declared argument name, not variable name ---

var rootFields = []string{"triggerProcessing", "markKhataPaid", "confirmExtraction", "dismissExtraction", "updateKhataEntry", "setDemandStatus", "registerDevice", "createUploadSession", "sendChatMessage", "updateShopSettings", "deleteSession", "processingStatus", "improvementScore", "customerDues", "demandBoard", "feedbackBoard", "khataLedger", "needsReview", "chatHistory", "transcripts", "dashboard", "sessions", "session", "devices", "chunks", "reports", "report", "shop", "login", "me", "signInWithGoogle", "signInWithPassword", "registerShop"}

// cleanQuery strips #-comments and string literals so dispatch cannot be fooled by them (P2-2).
func cleanQuery(q string) string {
	var b strings.Builder
	inStr := false
	for i := 0; i < len(q); i++ {
		c := q[i]
		if inStr {
			if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '"' {
			inStr = true
			b.WriteByte(' ')
			continue
		}
		if c == '#' {
			for i < len(q) && q[i] != '\n' {
				i++
			}
			b.WriteByte(' ')
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// RootField returns the earliest root field name in the operation, or "".
func RootField(q string) string {
	clean := cleanQuery(q)
	best, bestIdx := "", -1
	for _, f := range rootFields {
		idx := strings.Index(clean, f)
		for idx >= 0 {
			// word-boundary check
			beforeOK := idx == 0 || !(clean[idx-1] >= 'a' && clean[idx-1] <= 'z' || clean[idx-1] >= 'A' && clean[idx-1] <= 'Z' || clean[idx-1] == '_')
			after := idx + len(f)
			afterOK := after >= len(clean) || !(clean[after] >= 'a' && clean[after] <= 'z' || clean[after] >= 'A' && clean[after] <= 'Z' || clean[after] >= '0' && clean[after] <= '9' || clean[after] == '_')
			if beforeOK && afterOK {
				if bestIdx == -1 || idx < bestIdx {
					best, bestIdx = f, idx
				}
				break
			}
			next := strings.Index(clean[idx+1:], f)
			if next < 0 {
				break
			}
			idx = idx + 1 + next
		}
	}
	return best
}

func parseValue(tok string, vars map[string]any) any {
	tok = strings.TrimSpace(tok)
	if tok == "" || tok == "null" {
		return nil
	}
	if strings.HasPrefix(tok, "$") {
		return vars[strings.TrimPrefix(tok, "$")]
	}
	if strings.HasPrefix(tok, "\"") {
		var s string
		if err := json.Unmarshal([]byte(tok), &s); err == nil {
			return s
		}
		return strings.Trim(tok, "\"")
	}
	if strings.HasPrefix(tok, "{") && strings.HasSuffix(tok, "}") {
		inner := strings.TrimSpace(tok[1 : len(tok)-1])
		m := map[string]any{}
		for _, part := range splitTop(inner) {
			kv := strings.SplitN(part, ":", 2)
			if len(kv) == 2 {
				m[strings.TrimSpace(kv[0])] = parseValue(kv[1], vars)
			}
		}
		return m
	}
	if tok == "true" {
		return true
	}
	if tok == "false" {
		return false
	}
	if n, err := strconv.ParseFloat(tok, 64); err == nil {
		return n
	}
	return tok // bare enum
}

func splitTop(s string) []string {
	var out []string
	depth := 0
	inStr := false
	start := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inStr {
			if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '(', '{', '[':
			depth++
		case ')', '}', ']':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	out = append(out, s[start:])
	return out
}

// ParseArgs extracts field(...) arguments from query and resolves variables/literals.
func ParseArgs(q, field string, vars map[string]any) map[string]any {
	out := map[string]any{}
	idx := strings.Index(q, field)
	if idx < 0 {
		return out
	}
	rest := q[idx+len(field):]
	open := strings.Index(rest, "(")
	if open < 0 {
		return out
	}
	// find matching close paren
	depth := 0
	inStr := false
	end := -1
	for i := open; i < len(rest); i++ {
		c := rest[i]
		if inStr {
			if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				end = i
			}
		}
		if end >= 0 {
			break
		}
	}
	if end < 0 {
		return out
	}
	inner := rest[open+1 : end]
	for _, part := range splitTop(inner) {
		kv := strings.SplitN(part, ":", 2)
		if len(kv) != 2 {
			continue
		}
		out[strings.TrimSpace(kv[0])] = parseValue(kv[1], vars)
	}
	return out
}

// demandStatuses is the DemandStatus enum of the contract.
var demandStatuses = map[string]bool{"OPEN": true, "FULFILLED": true, "DISMISSED": true}

// validMoney: rupee amounts entered by the owner are finite and not negative.
func validMoney(v float64) bool { return v >= 0 && !math.IsInf(v, 0) && !math.IsNaN(v) }

// badDateArg reports a date argument or variable that is present but not a string (a number,
// object or list), which argStr would silently ignore.
func badDateArg(args, vars map[string]any) bool {
	for _, m := range []map[string]any{args, vars} {
		if x, ok := m["date"]; ok && x != nil {
			if _, isStr := x.(string); !isStr {
				return true
			}
		}
	}
	return false
}

func argStr(args, vars map[string]any, k string) string {
	if s, ok := args[k].(string); ok && s != "" {
		return s
	}
	return str(vars, k)
}
func argF64(args, vars map[string]any, k string) *float64 {
	if args != nil {
		if x, ok := args[k].(float64); ok {
			return &x
		}
		if args[k] == nil {
			// explicitly null or missing variable => nil (paid in full handled by caller)
			if _, present := args[k]; present {
				return nil
			}
		}
	}
	return fnum(vars, k)
}

func str(v map[string]any, k string) string {
	if x, ok := v[k].(string); ok {
		return x
	}
	return ""
}
func fnum(v map[string]any, k string) *float64 {
	if x, ok := v[k].(float64); ok {
		return &x
	}
	return nil
}

func (a *App) graphql(w http.ResponseWriter, r *http.Request) {
	if cors(w, r) {
		return
	}
	var req gqlReq
	json.NewDecoder(r.Body).Decode(&req)
	q := req.Query
	v := req.Variables
	if v == nil {
		v = map[string]any{}
	}
	field := RootField(q)
	args := ParseArgs(q, field, v)
	isLogin := publicFields[field]
	claims := a.auth(r)
	if !isLogin && claims == nil {
		gqlErr(w, "unauthenticated", "UNAUTHENTICATED")
		return
	}
	// The agent account reads one shop and never mutates (ADR-021, D-108b).
	if !isLogin && claims.EffectiveRole() != auth.RoleOwner && mutationFields[field] {
		gqlErr(w, "read-only account", "FORBIDDEN")
		return
	}
	switch field {
	case "signInWithGoogle", "registerShop":
		a.googleOp(w, r, field, args, v)
		return
	case "signInWithPassword":
		a.passwordSignIn(w, r, argStr(args, v, "idToken"))
		return
	}
	data := map[string]any{}
	shopId := argStr(args, v, "shopId")
	if shopId == "" && claims != nil {
		shopId = claims.ShopID
	}
	// shop query uses id arg as shop identifier
	if field == "shop" {
		if id := argStr(args, v, "id"); id != "" {
			shopId = id
		}
	}
	// Shop isolation (contract §11.2 rule 8): a token may only address its own shop.
	if !isLogin && shopId != claims.ShopID {
		gqlErr(w, "forbidden", "FORBIDDEN")
		return
	}
	date := argStr(args, v, "date")
	// D-33: a date that is given must be a real YYYY-MM-DD; processing needs one explicitly.
	if (date != "" && !ValidDate(date)) || (field == "triggerProcessing" && !ValidDate(date)) || badDateArg(args, v) {
		gqlErr(w, "date must be YYYY-MM-DD", "BAD_USER_INPUT")
		return
	}
	if date == "" {
		a.S.Mu.Lock()
		date = ShopDate(a.S.Shops[shopId], time.Now())
		a.S.Mu.Unlock()
	}
	period := argStr(args, v, "period")
	if period == "" {
		period = "DAILY"
	}
	// Write lock: several cases mutate the store; RLock here was a data race.
	a.S.Mu.Lock()
	defer a.S.Mu.Unlock()
	defer a.persist()
	switch field {
	case "login":
		// Only accounts with a password (the agent service account) can log in here; owners
		// have none and sign in with Google. Every failure gives the same message.
		u := a.S.UserByEmail(argStr(args, v, "email"))
		pw := argStr(args, v, "password")
		if u == nil || u.PassHash == "" || !auth.CheckPassword(pw, u.PassHash) {
			gqlErr(w, "invalid credentials", "UNAUTHENTICATED")
			return
		}
		if auth.NeedsRehash(u.PassHash) {
			u.PassHash = auth.HashPassword(pw)
		}
		p := a.authPayload(u)
		if p == nil {
			gqlErr(w, "invalid credentials", "UNAUTHENTICATED")
			return
		}
		data["login"] = p
	case "dashboard":
		dem := []any{}
		fb := []any{}
		tot := DashboardTotals(a.S, shopId, date) // same rows as customerDues (D-17), date only (D-36)
		ds := []*store.Demand{}
		for _, d := range a.S.Demand {
			if d.ShopID == shopId && !d.Dismissed && d.Status != "DISMISSED" { // D-35
				ds = append(ds, d)
			}
		}
		sort.Slice(ds, func(i, j int) bool { return ds[i].Count > ds[j].Count })
		for i, d := range ds {
			if i < 5 {
				dem = append(dem, demandJSON(d))
			}
		}
		fs := []*store.Feedback{}
		for _, f := range a.S.Feedback {
			if f.ShopID == shopId && !f.Dismissed { // D-35
				fs = append(fs, f)
			}
		}
		sort.Slice(fs, func(i, j int) bool { return fs[i].CreatedAt.After(fs[j].CreatedAt) })
		for i, f := range fs {
			if i < 5 {
				fb = append(fb, fbJSON(f))
			}
		}
		sc, _ := a.score(shopId)
		var lj any
		if j := a.S.Jobs[shopId+date]; j != nil {
			lj = jobJSON(j)
		}
		data["dashboard"] = map[string]any{"shopId": shopId, "date": date, "totalKhataGivenToday": tot.Given, "totalRecoveredToday": tot.Recovered, "openDuesCount": tot.OpenDues, "topDemand": dem, "latestFeedback": fb, "needsReviewCount": tot.NeedsReview, "improvementScore": sc, "lastJob": lj}
	case "khataLedger", "needsReview":
		out := []any{}
		for _, k := range a.S.Khata {
			if k.ShopID == shopId && !k.Dismissed {
				if field == "needsReview" && !k.NeedsReview {
					continue
				}
				out = append(out, khataJSON(k))
			}
		}
		key := "khataLedger"
		if field == "needsReview" {
			key = "needsReview"
		}
		data[key] = out
	case "customerDues":
		out := []any{}
		for _, r := range CustomerLedger(a.S, shopId) { // grouped by customer ID (D-18)
			out = append(out, map[string]any{"customer": map[string]any{"id": r.CustomerID, "shopId": shopId, "name": r.Name, "totalDue": r.Due}, "totalDue": r.Due, "entryCount": r.Entries, "lastEntryAt": r.LastEntryAt.Format(time.RFC3339)})
		}
		data["customerDues"] = out
	case "demandBoard":
		out := []any{}
		for _, d := range a.S.Demand {
			if d.ShopID == shopId && !d.Dismissed {
				out = append(out, demandJSON(d))
			}
		}
		data["demandBoard"] = out
	case "feedbackBoard":
		out := []any{}
		for _, f := range a.S.Feedback {
			if f.ShopID == shopId && !f.Dismissed {
				out = append(out, fbJSON(f))
			}
		}
		data["feedbackBoard"] = out
	case "reports", "report", "improvementScore":
		if field == "reports" {
			data["reports"] = []any{a.report(shopId, period, date)}
		} else if field == "improvementScore" {
			data["improvementScore"] = a.report(shopId, period, date)
		} else {
			data["report"] = a.report(shopId, period, date)
		}
	case "transcripts", "sessions", "session":
		if field == "session" {
			s := a.S.Sessions[argStr(args, v, "id")]
			if s == nil || s.ShopID != claims.ShopID {
				data["session"] = nil
			} else {
				data["session"] = sessJSON(s)
			}
			break
		}
		key := "sessions"
		if field == "transcripts" {
			key = "transcripts"
		}
		out := []any{}
		for _, s := range a.S.Sessions {
			if s.ShopID == shopId && s.Date == date {
				if key == "transcripts" && s.Transcript == nil {
					continue
				}
				out = append(out, sessJSON(s))
			}
		}
		data[key] = out
	case "processingStatus":
		data["processingStatus"] = jobJSON(a.S.Jobs[shopId+date])
	case "chatHistory":
		out := []any{}
		for _, c := range a.S.Chats {
			if c.ShopID == shopId {
				out = append(out, map[string]any{"id": c.ID, "shopId": c.ShopID, "role": c.Role, "content": c.Content, "citedSessionIds": func() []string {
					if c.Cited == nil {
						return []string{}
					}
					return c.Cited
				}(), "createdAt": c.CreatedAt.Format(time.RFC3339)})
			}
		}
		data["chatHistory"] = out
	case "devices":
		out := []any{}
		for _, d := range a.S.Devices {
			if d.ShopID == shopId {
				var ls any
				if d.LastSeenAt != nil {
					ls = d.LastSeenAt.Format(time.RFC3339)
				}
				out = append(out, map[string]any{"id": d.ID, "shopId": d.ShopID, "label": d.Label, "lastSeenAt": ls, "chunkCount": d.ChunkCount})
			}
		}
		data["devices"] = out
	case "chunks":
		out := []any{}
		for _, c := range a.S.Chunks {
			if c.ShopID == shopId && c.Date == date {
				out = append(out, map[string]any{"id": c.ID, "deviceId": c.DeviceID, "shopId": c.ShopID, "chunkSeq": c.ChunkSeq, "startedAt": c.StartedAt.Format(time.RFC3339), "durationSec": c.DurationSec, "sampleRate": c.SampleRate, "codec": c.Codec, "checksum": c.Checksum, "status": c.Status, "createdAt": c.CreatedAt.Format(time.RFC3339)})
			}
		}
		data["chunks"] = out
	case "triggerProcessing":
		// D-20: a real date and an existing shop; otherwise no job is created.
		if !ValidDate(date) {
			gqlErr(w, "date must be YYYY-MM-DD", "BAD_USER_INPUT")
			return
		}
		if a.S.Shops[shopId] == nil {
			gqlErr(w, "shop not found", "NOT_FOUND")
			return
		}
		a.S.Mu.Unlock()
		// The run goes on if the client disconnects (Q-15, D-49); the job shows the outcome.
		job := a.Process(context.WithoutCancel(r.Context()), shopId, date)
		a.S.Mu.Lock()
		data["triggerProcessing"] = jobJSON(job)
	case "markKhataPaid":
		k := a.S.Khata[argStr(args, v, "khataEntryId")]
		if k == nil || k.ShopID != claims.ShopID {
			gqlErr(w, "not found", "NOT_FOUND")
			return
		}
		// Only an approved credit can be paid (D-37): paying a pending row would count it in dues
		// while it still waits for review.
		if !k.Confirmed || k.Dismissed {
			gqlErr(w, "approve the entry before marking it paid", "BAD_USER_INPUT")
			return
		}
		amt := argF64(args, v, "amount")
		if amt == nil {
			amt = k.Amount
		}
		if amt != nil && !validMoney(*amt) { // D-50
			gqlErr(w, "amount must be a non-negative number", "BAD_USER_INPUT")
			return
		}
		k.PaidAmount = amt
		data["markKhataPaid"] = khataJSON(k)
	case "confirmExtraction":
		id, kind := argStr(args, v, "id"), argStr(args, v, "kind")
		found := false
		switch kind {
		case "KHATA":
			if k := a.S.Khata[id]; k != nil && k.ShopID == claims.ShopID {
				k.Confirmed = true
				k.NeedsReview = false
				found = true
			}
		case "DEMAND":
			if d := a.S.Demand[id]; d != nil && d.ShopID == claims.ShopID {
				d.NeedsReview = false
				found = true
			}
		case "FEEDBACK":
			if f := a.S.Feedback[id]; f != nil && f.ShopID == claims.ShopID {
				f.NeedsReview = false
				found = true
			}
		default:
			gqlErr(w, "invalid kind", "BAD_USER_INPUT")
			return
		}
		if !found {
			gqlErr(w, "not found", "NOT_FOUND")
			return
		}
		data["confirmExtraction"] = true
	case "dismissExtraction":
		id, kind := argStr(args, v, "id"), argStr(args, v, "kind")
		found := false
		switch kind {
		case "KHATA":
			if k := a.S.Khata[id]; k != nil && k.ShopID == claims.ShopID {
				k.Dismissed = true
				found = true
			}
		case "DEMAND":
			if d := a.S.Demand[id]; d != nil && d.ShopID == claims.ShopID {
				d.Dismissed = true
				found = true
			}
		case "FEEDBACK":
			if f := a.S.Feedback[id]; f != nil && f.ShopID == claims.ShopID {
				f.Dismissed = true
				found = true
			}
		default:
			gqlErr(w, "invalid kind", "BAD_USER_INPUT")
			return
		}
		if !found {
			gqlErr(w, "not found", "NOT_FOUND")
			return
		}
		data["dismissExtraction"] = true
	case "updateKhataEntry":
		k := a.S.Khata[argStr(args, v, "id")]
		if k == nil || k.ShopID != claims.ShopID {
			gqlErr(w, "not found", "NOT_FOUND")
			return
		}
		amt := argF64(args, v, "amount")
		if amt != nil && !validMoney(*amt) { // D-50
			gqlErr(w, "amount must be a non-negative number", "BAD_USER_INPUT")
			return
		}
		if amt != nil {
			k.Amount = amt
		}
		if dh := argStr(args, v, "dueHint"); dh != "" {
			k.DueHint = &dh
		}
		k.Confirmed = true
		k.NeedsReview = false
		data["updateKhataEntry"] = khataJSON(k)
	case "setDemandStatus":
		d := a.S.Demand[argStr(args, v, "id")]
		if d == nil || d.ShopID != claims.ShopID {
			gqlErr(w, "not found", "NOT_FOUND")
			return
		}
		st := argStr(args, v, "status")
		if !demandStatuses[st] { // enum DemandStatus (D-50)
			gqlErr(w, "status must be OPEN, FULFILLED or DISMISSED", "BAD_USER_INPUT")
			return
		}
		d.Status = st
		data["setDemandStatus"] = demandJSON(d)
	case "registerDevice":
		if sid := argStr(args, v, "shopId"); sid != "" {
			shopId = sid
		}
		d := &store.Device{ID: a.S.NextID("dev"), ShopID: shopId, Label: argStr(args, v, "label")}
		a.S.Devices[d.ID] = d
		data["registerDevice"] = map[string]any{"id": d.ID, "shopId": d.ShopID, "label": d.Label, "chunkCount": 0}
	case "createUploadSession":
		data["createUploadSession"] = a.S.NextID("upload")
	case "sendChatMessage":
		msg := argStr(args, v, "message")
		ctxStr, ctxSessions := BuildChatContext(a.S, shopId)
		var hist []llm.Turn
		for _, c := range a.S.Chats {
			if c.ShopID == shopId {
				hist = append(hist, llm.Turn{Role: c.Role, Content: c.Content})
			}
		}
		if len(hist) > 10 {
			hist = hist[len(hist)-10:]
		}
		// The model call runs without the store lock, so uploads and reads go on (D-22).
		a.S.Mu.Unlock()
		reply, cited, err := a.LLM.Chat(r.Context(), ctxStr, hist, msg)
		a.S.Mu.Lock()
		if err != nil {
			log.Printf("chat: %v", err)
			gqlErr(w, "assistant is not available now, please try again", "UNAVAILABLE")
			return
		}
		um := &store.Chat{ID: a.S.NextID("chat"), ShopID: shopId, Role: "user", Content: msg, Cited: []string{}, CreatedAt: time.Now()}
		a.S.Chats = append(a.S.Chats, um)
		if len(cited) == 0 {
			cited = ctxSessions
		}
		// Cite only real sessions of this shop: a "session:" token inside transcript text must not
		// become a citation (D-41).
		real := []string{}
		for _, id := range cited {
			if s := a.S.Sessions[id]; s != nil && s.ShopID == shopId {
				real = append(real, id)
			}
		}
		cited = real
		am := &store.Chat{ID: a.S.NextID("chat"), ShopID: shopId, Role: "assistant", Content: reply, Cited: cited, CreatedAt: time.Now()}
		if am.Cited == nil {
			am.Cited = []string{}
		}
		a.S.Chats = append(a.S.Chats, am)
		data["sendChatMessage"] = map[string]any{"id": am.ID, "shopId": shopId, "role": "assistant", "content": reply, "citedSessionIds": am.Cited, "createdAt": am.CreatedAt.Format(time.RFC3339)}
	case "updateShopSettings":
		s := a.S.Shops[shopId]
		if s == nil {
			gqlErr(w, "shop not found", "NOT_FOUND")
			return
		}
		inp, _ := args["input"].(map[string]any)
		if inp == nil {
			inp, _ = v["input"].(map[string]any)
		}
		// Validate everything before changing anything (D-34).
		if x := str(inp, "timezone"); inp != nil && x != "" && !ValidTimezone(x) {
			gqlErr(w, "timezone must be an IANA name such as Asia/Kolkata", "BAD_USER_INPUT")
			return
		}
		if inp != nil {
			if x := str(inp, "name"); x != "" {
				s.Name = x
			}
			if x := str(inp, "ownerName"); x != "" {
				s.OwnerName = x
			}
			if x := str(inp, "preferredLanguage"); x != "" {
				s.PreferredLanguage = x
			}
			if x := str(inp, "timezone"); x != "" {
				s.Timezone = x
			}
		}
		data["updateShopSettings"] = shopJSON(s)
	case "deleteSession":
		id := argStr(args, v, "id")
		if a.S.Sessions[id] == nil || a.S.Sessions[id].ShopID != claims.ShopID {
			gqlErr(w, "not found", "NOT_FOUND")
			return
		}
		// also remove its audio chunk rows (privacy, contract deleteSession)
		for _, cid := range a.S.Sessions[id].AudioChunkIds {
			delete(a.S.Chunks, cid)
		}
		delete(a.S.Sessions, id)
		data["deleteSession"] = true
	case "shop":
		sh := a.S.Shops[shopId]
		if sh == nil {
			gqlErr(w, "shop not found", "NOT_FOUND")
			return
		}
		data["shop"] = shopJSON(sh)
	case "me":
		data["me"] = map[string]any{"id": claims.Sub, "email": claims.Email, "shopId": claims.ShopID, "role": claims.EffectiveRole()}
	default:
		gqlErr(w, "unknown operation", "BAD_USER_INPUT")
		return
	}
	jw(w, 200, map[string]any{"data": data})
}

// gcloudTokenSource returns tokens from the local gcloud CLI. Development only: Cloud Run uses
// the metadata server and never reaches this source.
func gcloudTokenSource() gemini.TokenSource {
	return gemini.TokenFunc(func(ctx context.Context) (string, error) {
		out, err := exec.CommandContext(ctx, "gcloud", "auth", "print-access-token").Output()
		if err != nil {
			return "", fmt.Errorf("gcloud auth print-access-token: %w", err)
		}
		return strings.TrimSpace(string(out)), nil
	})
}

// geminiBackend names the model backend for /healthz: "fake" when the endpoint is overridden,
// "google" when Gemini is configured normally, "" when not configured.
func geminiBackend(g config.Gemini) string {
	switch {
	case !g.Enabled():
		return ""
	case g.Endpoint != "":
		return "fake"
	default:
		return "google"
	}
}

// Routes returns the HTTP handler of the API (contract: docs/api-contract.md "Prototype v1").
// Both health routes report mock=true when either provider is the offline Mock.
func (a *App) Routes() *http.ServeMux {
	mux := http.NewServeMux()
	health := func(w http.ResponseWriter, r *http.Request) {
		if cors(w, r) { // preflight: 204, no body (D-24)
			return
		}
		backend := a.GeminiBackend
		if a.STT.IsMock() || a.LLM.IsMock() {
			backend = "mock"
		}
		jw(w, 200, map[string]any{"status": "ok", "mock": a.STT.IsMock() || a.LLM.IsMock(), "gemini": backend})
	}
	// Cloud Run reserves some public paths ending in z. Container probes still use /healthz.
	mux.HandleFunc("/health", health)
	mux.HandleFunc("/healthz", health)
	mux.HandleFunc("/api/upload/chunk", a.upload)
	mux.HandleFunc("/graphql", a.graphql)
	return mux
}

func main() {
	// Environment is read once, here (execution-plan §2.1).
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	auth.Secret = []byte(cfg.JWTSecret)
	if cfg.DevSecret {
		log.Print("WARNING: JWT_SECRET not set; using built-in dev secret (set JWT_SECRET in production)")
	}
	dataDir := cfg.DataDir
	var gc *gemini.Client
	if cfg.Gemini.Enabled() {
		var opts []gemini.Option
		if cfg.Gemini.Project != "" && cfg.Gemini.StaticToken == "" {
			// Cloud Run: metadata server. Local development: fall back to `gcloud auth`.
			opts = append(opts, gemini.WithTokenSource(gemini.NewCachedTokenSource(
				gemini.FirstOf(gemini.MetadataTokenSource{HTTP: http.DefaultClient}, gcloudTokenSource()), time.Now)))
		}
		gc = gemini.New(cfg.Gemini, opts...)
		log.Printf("gemini: location=%s audio=%s text=%s endpoint=%q", cfg.Gemini.Location, cfg.Gemini.AudioModel, cfg.Gemini.TextModel, cfg.Gemini.Endpoint)
	} else {
		log.Print("gemini: not configured; running labelled Mock providers (offline tests only)")
	}
	app := &App{S: store.New(), STT: stt.New(gc), LLM: llm.New(gc), DataDir: dataDir, GeminiBackend: geminiBackend(cfg.Gemini)}
	app.Identity = newVerifier(cfg.Identity)
	app.Judge = cfg.Judge
	// No default account (execution-plan v3 §3.2): an empty store starts with no shops and no
	// users. Owners register with Google; the agent account comes from configuration.
	if loaded, err := store.Load(filepath.Join(dataDir, "store.json")); err == nil {
		app.S = loaded
		log.Printf("loaded persisted store: %d shops", len(loaded.Shops))
	} else if !errors.Is(err, os.ErrNotExist) {
		log.Fatalf("store: %v (refusing to start with an empty store over unreadable data)", err)
	}
	if n := RemoveLegacyDefaultAccounts(app.S); n > 0 {
		log.Printf("removed %d pre-v3 default account(s)", n)
	}
	judgeShop, err := app.ensureJudge()
	if err != nil {
		log.Fatalf("judge account: %v", err)
	}
	log.Printf("agent account: %s", EnsureAgent(app.S, cfg.Agent))
	if judgeShop != "" {
		if err := app.S.Save(filepath.Join(dataDir, "store.json")); err != nil {
			log.Fatalf("persist judge account: %v", err)
		}
		log.Printf("judge account: shop %s", judgeShop)
	} else {
		app.persist()
	}
	go app.nightly()
	mux := app.Routes()
	port := cfg.Port
	log.Printf("listening :%s mock=%v google-sign-in=%v emulator=%v", port, app.STT.IsMock(), app.Identity != nil, cfg.Identity.EmulatorHost != "")
	log.Fatal(http.ListenAndServe(":"+port, mux))
}

// newVerifier builds the Google sign-in verifier, or nil when no project is configured.
func newVerifier(c config.Identity) *identity.Verifier {
	if c.ProjectID == "" {
		return nil
	}
	return &identity.Verifier{ProjectID: c.ProjectID, Emulator: c.EmulatorHost != "",
		Keys: &identity.HTTPKeySource{HTTP: &http.Client{Timeout: 10 * time.Second}}}
}

// nightly runs each shop's processing at 00:05 shop-local for the day that ended (QA decision
// 5), for every shop, including shops registered while the service runs.
func (a *App) nightly() {
	done := map[string]string{}
	for {
		a.S.Mu.Lock()
		shops := make([]*store.Shop, 0, len(a.S.Shops))
		for _, sh := range a.S.Shops {
			cp := *sh
			shops = append(shops, &cp)
		}
		a.S.Mu.Unlock()
		for _, j := range NightlyDue(time.Now(), shops, done) {
			a.Process(context.Background(), j.ShopID, j.Date)
		}
		time.Sleep(time.Minute)
	}
}
