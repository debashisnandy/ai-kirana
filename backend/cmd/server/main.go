// Voice Book Keeper backend: Go + GraphQL (SDL in internal/graph/schema.graphqls, gqlgen.yml) + REST chunk upload.
// Stdlib executor dispatches the contract SDL so MVP runs offline; Gemini providers when GOOGLE_CLOUD_PROJECT or GEMINI_API_KEY is set.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"voice-book-keeper/backend/internal/auth"
	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/gemini"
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
	for _, c := range chunks {
		if c.DeviceID == deviceID && c.Date == date && (c.ChunkSeq == seq || (sum != "" && c.Checksum != "" && c.Checksum == sum)) {
			return c
		}
	}
	return nil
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

// stableID derives a deterministic row ID so re-processing keeps owner-visible IDs (P0-2).
func stableID(prefix, sessionID string, idx int) string {
	return prefix + "-" + sessionID + "-" + strconv.Itoa(idx)
}

func (a *App) customerID(shopID, name string) string {
	for _, c := range a.S.Customers {
		if c.ShopID == shopID && c.Name == name {
			return c.ID
		}
	}
	id := a.S.NextID("cust")
	a.S.Customers[id] = &store.Customer{ID: id, ShopID: shopID, Name: name}
	return id
}

// Process: idempotent per date — stable IDs, preserves confirmed/paid/dismissed rows,
// and advances every RECEIVED chunk for the date to DONE/FAILED (P0-2, P0-3).
//
// Locking (QA D-2): every read or write of store data (sessions, chunks, jobs, shops) happens
// under a.S.Mu; Gemini calls happen without it. Runs are serialised by a.procMu.
func (a *App) Process(ctx context.Context, shopId, date string) *store.Job {
	a.procMu.Lock()
	defer a.procMu.Unlock()
	a.S.Mu.Lock()
	job := &store.Job{ID: a.S.NextID("job"), ShopID: shopId, Date: date, State: "RUNNING", Stage: sp("stt")}
	now := time.Now()
	job.StartedAt = &now
	a.S.Jobs[shopId+date] = job
	// collect sessions for date (create from chunks if needed)
	sessIds := map[string]bool{}
	for _, s := range a.S.Sessions {
		if s.ShopID == shopId && s.Date == date {
			sessIds[s.ID] = true
		}
	}
	// sync session chunk lists from uploaded chunks for the date
	chunkIDs := []string{}
	for _, c := range a.S.Chunks {
		if c.ShopID == shopId && c.Date == date {
			chunkIDs = append(chunkIDs, c.ID)
		}
	}
	sort.Strings(chunkIDs)
	if len(sessIds) == 0 {
		s := &store.Session{ID: a.S.NextID("sess"), ShopID: shopId, Date: date, Status: sp("PENDING"), AudioChunkIds: append([]string{}, chunkIDs...)}
		a.S.Sessions[s.ID] = s
		sessIds[s.ID] = true
	} else {
		for id := range sessIds {
			s := a.S.Sessions[id]
			have := map[string]bool{}
			for _, cid := range s.AudioChunkIds {
				have[cid] = true
			}
			for _, cid := range chunkIDs {
				if !have[cid] {
					s.AudioChunkIds = append(s.AudioChunkIds, cid)
				}
			}
		}
	}
	// Snapshot dismissed stable IDs so re-derivation does not resurrect them.
	dismissedKhata := map[string]bool{}
	dismissedDemand := map[string]bool{}
	dismissedFeedback := map[string]bool{}
	for id := range sessIds { // drop unconfirmed, non-dismissed derived rows
		for kid, k := range a.S.Khata {
			if k.SessionID == id && k.Dismissed {
				dismissedKhata[kid] = true
			}
			if k.SessionID == id && !k.Confirmed && !k.Dismissed {
				delete(a.S.Khata, kid)
			}
		}
		for did, d := range a.S.Demand {
			if d.SessionID == id && d.Dismissed {
				dismissedDemand[did] = true
			}
			// Preserve owner-acted rows (FULFILLED/dismissed) on re-run.
			if d.SessionID == id && d.Status != "FULFILLED" && !d.Dismissed {
				delete(a.S.Demand, did)
			}
		}
		for fid, f := range a.S.Feedback {
			if f.SessionID == id && f.Dismissed {
				dismissedFeedback[fid] = true
			}
			if f.SessionID == id && !f.Dismissed {
				delete(a.S.Feedback, fid)
			}
		}
	}
	job.Total = len(chunkIDs)
	// Mark uploaded chunks PROCESSING up front (P0-3 status lifecycle).
	for _, cid := range chunkIDs {
		if c := a.S.Chunks[cid]; c != nil && c.Status == "RECEIVED" {
			c.Status = "PROCESSING"
		}
	}
	hint := "unknown"
	if shop := a.S.Shops[shopId]; shop != nil {
		hint = shop.PreferredLanguage
	}
	a.S.Mu.Unlock()

	// setStatus writes a session status under the store lock.
	setStatus := func(s *store.Session, st string) {
		a.S.Mu.Lock()
		s.Status = sp(st)
		a.S.Mu.Unlock()
	}
	for id := range sessIds {
		a.S.Mu.Lock()
		s := a.S.Sessions[id]
		s.Status = sp("TRANSCRIBING")
		// Every chunk of the session, in upload order (plan §15.4 item 3).
		type chunkRef struct{ path, codec string }
		var refs []chunkRef
		ordered := append([]string{}, s.AudioChunkIds...)
		sort.SliceStable(ordered, func(i, j int) bool {
			ci, cj := a.S.Chunks[ordered[i]], a.S.Chunks[ordered[j]]
			if ci == nil || cj == nil {
				return false
			}
			if !ci.StartedAt.Equal(cj.StartedAt) {
				return ci.StartedAt.Before(cj.StartedAt)
			}
			return ci.ChunkSeq < cj.ChunkSeq
		})
		for _, cid := range ordered {
			if c := a.S.Chunks[cid]; c != nil && c.Path != "" {
				refs = append(refs, chunkRef{c.Path, c.Codec})
			}
		}
		a.S.Mu.Unlock()
		if len(refs) == 0 && a.STT.IsMock() {
			tmp := filepath.Join(a.DataDir, "audio", id+".wav")
			os.MkdirAll(filepath.Dir(tmp), 0o755)
			os.WriteFile(tmp, []byte("mock-audio-"+id), 0o644)
			refs = append(refs, chunkRef{tmp, "audio/wav"})
		}
		failChunks := func() {
			a.S.Mu.Lock()
			for _, cid := range s.AudioChunkIds {
				if c := a.S.Chunks[cid]; c != nil {
					c.Status = "FAILED"
				}
			}
			a.S.Mu.Unlock()
		}
		var full strings.Builder
		lang := hint
		var sttErr error
		for _, ref := range refs {
			tr, err := a.STT.Transcribe(ctx, ref.path, ref.codec, hint)
			if err != nil {
				sttErr = err
				break
			}
			full.WriteString(tr.Text)
			if !strings.HasSuffix(tr.Text, "\n") {
				full.WriteString("\n")
			}
			if tr.Language != "" {
				lang = tr.Language
			}
		}
		if sttErr != nil {
			// No sample data in place of a failed result (ADR-016): the session stays FAILED until retried.
			log.Printf("process: transcribe session %s: %v", id, sttErr)
			setStatus(s, "FAILED")
			failChunks()
			continue
		}
		tr := struct{ Text, Language string }{strings.TrimSpace(full.String()), lang}
		a.S.Mu.Lock()
		s.Transcript = &tr.Text
		s.Language = &tr.Language
		s.Status = sp("EXTRACTING")
		a.S.Mu.Unlock()
		ex, err := a.LLM.Extract(ctx, tr.Text, tr.Language)
		if err != nil {
			log.Printf("process: extract session %s: %v", id, err)
			setStatus(s, "FAILED")
			failChunks()
			continue
		}
		if err := llm.ValidateExtraction(ex); err != nil {
			log.Printf("process: invalid extraction session %s: %v", id, err)
			setStatus(s, "FAILED")
			failChunks()
			continue
		}
		a.S.Mu.Lock()
		for ki, ek := range ex.Khata {
			// Idempotency: a confirmed row for this session+customer+amount already
			// survived the cleanup above; re-deriving it would double-count dues.
			dup := false
			for _, old := range a.S.Khata {
				if old.SessionID == id && old.Confirmed && !old.Dismissed && old.CustomerName == ek.CustomerName && old.Type == ek.Type {
					if (old.Amount == nil && ek.Amount == nil) || (old.Amount != nil && ek.Amount != nil && *old.Amount == *ek.Amount) {
						dup = true
					}
				}
			}
			if dup {
				continue
			}
			kid := stableID("khata", id, ki)
			if dismissedKhata[kid] {
				continue
			}
			if old := a.S.Khata[kid]; old != nil && (old.Confirmed || old.Dismissed) {
				continue
			}
			cid := a.customerID(shopId, ek.CustomerName)
			items := []map[string]any{}
			for _, it := range ek.Items {
				items = append(items, map[string]any{"name": it.Name, "quantity": it.Quantity, "unitPrice": it.UnitPrice})
			}
			k := &store.Khata{ID: kid, ShopID: shopId, CustomerID: cid, CustomerName: ek.CustomerName, SessionID: id, Type: ek.Type, Items: items, Amount: ek.Amount, DueHint: ek.DueHint, Excerpt: ek.Excerpt, Confidence: ek.Confidence, NeedsReview: true, Confirmed: false, CreatedAt: time.Now()} // ADR-018: owner approves every khata record
			if len(k.Excerpt) > 200 {
				k.Excerpt = k.Excerpt[:200]
			}
			a.S.Khata[k.ID] = k
		}
		for di, ed := range ex.Demand {
			// Skip if owner already acted on this item (FULFILLED/dismissed row kept above).
			acted := false
			for _, old := range a.S.Demand {
				if old.SessionID == id && old.ItemName == ed.ItemName && (old.Status == "FULFILLED" || old.Dismissed) {
					acted = true
				}
			}
			if acted {
				continue
			}
			did := stableID("dem", id, di)
			if dismissedDemand[did] {
				continue
			}
			d := &store.Demand{ID: did, ShopID: shopId, ItemName: ed.ItemName, SessionID: id, Status: "OPEN", Excerpt: ed.Excerpt, Count: 1, Confidence: ed.Confidence, NeedsReview: ed.Confidence < threshold, FirstSeenAt: time.Now(), LastSeenAt: time.Now()}
			if len(d.Excerpt) > 200 {
				d.Excerpt = d.Excerpt[:200]
			}
			a.S.Demand[d.ID] = d
		}
		for fi, ef := range ex.Feedback {
			fid := stableID("fb", id, fi)
			if dismissedFeedback[fid] {
				continue
			}
			f := &store.Feedback{ID: fid, ShopID: shopId, Category: ef.Category, Sentiment: ef.Sentiment, Text: ef.Text, Excerpt: ef.Excerpt, SessionID: id, Confidence: ef.Confidence, NeedsReview: ef.Confidence < threshold, CreatedAt: time.Now()}
			if len(f.Excerpt) > 200 {
				f.Excerpt = f.Excerpt[:200]
			}
			a.S.Feedback[f.ID] = f
		}
		// Advance this session's chunks to DONE (P0-3).
		for _, cid := range s.AudioChunkIds {
			if c := a.S.Chunks[cid]; c != nil {
				c.Status = "DONE"
				job.Processed++
			}
		}
		s.Status = sp("DONE")
		a.S.Mu.Unlock()
	}
	a.S.Mu.Lock()
	defer a.S.Mu.Unlock()
	// Sessions with no chunks still count as processed work for the demo fixture path.
	if job.Total == 0 {
		job.Total = len(sessIds)
		job.Processed = len(sessIds)
	}
	job.State = "DONE"
	for id := range sessIds {
		if st := a.S.Sessions[id].Status; st != nil && *st == "FAILED" {
			job.State = "FAILED"
		}
	}
	job.Stage = sp("report")
	fin := time.Now()
	job.FinishedAt = &fin
	job.Message = sp("Processed (mock=" + strconv.FormatBool(a.STT.IsMock()) + ")")
	a.persist()
	return job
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

func (a *App) auth(r *http.Request) *auth.Claims {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return nil
	}
	c, e := auth.Parse(strings.TrimPrefix(h, "Bearer "))
	if e != nil {
		return nil
	}
	return c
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
	date := started.Format("2006-01-02")
	a.S.Mu.Lock()
	defer a.S.Mu.Unlock()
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

var rootFields = []string{"triggerProcessing", "markKhataPaid", "confirmExtraction", "dismissExtraction", "updateKhataEntry", "setDemandStatus", "registerDevice", "createUploadSession", "sendChatMessage", "updateShopSettings", "deleteSession", "processingStatus", "improvementScore", "customerDues", "demandBoard", "feedbackBoard", "khataLedger", "needsReview", "chatHistory", "transcripts", "dashboard", "sessions", "session", "devices", "chunks", "reports", "report", "shop", "login", "me"}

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
	isLogin := field == "login"
	claims := a.auth(r)
	if !isLogin && claims == nil {
		gqlErr(w, "unauthenticated", "UNAUTHENTICATED")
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
	if date == "" {
		date = time.Now().Format("2006-01-02")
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
		u := a.S.UserByEmail(argStr(args, v, "email"))
		if u == nil || !auth.CheckPassword(argStr(args, v, "password"), u.PassHash) {
			gqlErr(w, "invalid credentials", "UNAUTHENTICATED")
			return
		}
		tok, exp := auth.Sign(auth.Claims{Sub: u.ID, Email: u.Email, ShopID: u.ShopID})
		shop := a.S.Shops[u.ShopID]
		if shop == nil {
			gqlErr(w, "shop not found", "NOT_FOUND")
			return
		}
		data["login"] = map[string]any{"token": tok, "expiresAt": exp.Format(time.RFC3339), "shop": shopJSON(shop)}
	case "dashboard":
		given, rec, open, nr := 0.0, 0.0, 0, 0
		dem := []any{}
		fb := []any{}
		for _, k := range a.S.Khata {
			if k.ShopID == shopId {
				if k.NeedsReview && !k.Dismissed {
					nr++
				}
				if k.Confirmed && k.Amount != nil {
					given += *k.Amount
					if k.PaidAmount != nil {
						rec += *k.PaidAmount
					} else {
						open++
					}
				}
			}
		}
		ds := []*store.Demand{}
		for _, d := range a.S.Demand {
			if d.ShopID == shopId {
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
			if f.ShopID == shopId {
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
		data["dashboard"] = map[string]any{"shopId": shopId, "date": date, "totalKhataGivenToday": given, "totalRecoveredToday": rec, "openDuesCount": open, "topDemand": dem, "latestFeedback": fb, "needsReviewCount": nr, "improvementScore": sc, "lastJob": lj}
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
		agg := map[string]*store.Khata{}
		counts := map[string]int{}
		dues := CustomerDues(a.S, shopId)
		for _, k := range a.S.Khata {
			if k.ShopID == shopId && k.Confirmed && !k.Dismissed && k.Amount != nil {
				agg[k.CustomerName] = k
				counts[k.CustomerName]++
			}
		}
		out := []any{}
		for n, d := range dues {
			out = append(out, map[string]any{"customer": map[string]any{"id": agg[n].CustomerID, "shopId": shopId, "name": n, "totalDue": d}, "totalDue": d, "entryCount": counts[n], "lastEntryAt": agg[n].CreatedAt.Format(time.RFC3339)})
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
		a.S.Mu.Unlock()
		job := a.Process(r.Context(), shopId, date)
		a.S.Mu.Lock()
		data["triggerProcessing"] = jobJSON(job)
	case "markKhataPaid":
		k := a.S.Khata[argStr(args, v, "khataEntryId")]
		if k == nil || k.ShopID != claims.ShopID {
			gqlErr(w, "not found", "NOT_FOUND")
			return
		}
		amt := argF64(args, v, "amount")
		if amt == nil {
			amt = k.Amount
		}
		k.PaidAmount = amt
		k.Confirmed = true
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
		if amt := argF64(args, v, "amount"); amt != nil {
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
		d.Status = argStr(args, v, "status")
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
		ctxStr := fmt.Sprintf("dues/demand/feedback for shop %s on %s", shopId, date)
		// grounded context from structured data only, with session citations (P1-6)
		parts := []string{}
		citedSet := map[string]bool{}
		addCited := func(sid string) {
			if sid != "" && !citedSet[sid] {
				citedSet[sid] = true
				parts = append(parts, "session:"+sid)
			}
		}
		for name, due := range CustomerDues(a.S, shopId) {
			parts = append(parts, fmt.Sprintf("khata_due: customer=%q due_rupees=%.0f (approved entries)", name, due))
		}
		for _, k := range a.S.Khata {
			if k.ShopID == shopId && !k.Dismissed {
				amt := "unknown"
				if k.Amount != nil {
					amt = fmt.Sprintf("%.0f", *k.Amount)
				}
				state := "PENDING_OWNER_APPROVAL"
				if k.Confirmed {
					state = "APPROVED"
				}
				parts = append(parts, fmt.Sprintf("khata_entry: customer=%q type=%s amount_rupees=%s status=%s evidence=%q", k.CustomerName, k.Type, amt, state, k.Excerpt))
				addCited(k.SessionID)
			}
		}
		for _, d := range a.S.Demand {
			if d.ShopID == shopId && !d.Dismissed {
				parts = append(parts, fmt.Sprintf("demand: item=%q count=%d status=%s evidence=%q", d.ItemName, d.Count, d.Status, d.Excerpt))
				addCited(d.SessionID)
			}
		}
		for _, f := range a.S.Feedback {
			if f.ShopID == shopId && !f.Dismissed {
				parts = append(parts, fmt.Sprintf("feedback: category=%s sentiment=%s text=%q evidence=%q", f.Category, f.Sentiment, f.Text, f.Excerpt))
				addCited(f.SessionID)
			}
		}
		if len(parts) > 0 {
			ctxStr = strings.Join(parts, "\n")
		}
		var hist []llm.Turn
		for _, c := range a.S.Chats {
			if c.ShopID == shopId {
				hist = append(hist, llm.Turn{Role: c.Role, Content: c.Content})
			}
		}
		if len(hist) > 10 {
			hist = hist[len(hist)-10:]
		}
		reply, cited, err := a.LLM.Chat(r.Context(), ctxStr, hist, msg)
		if err != nil {
			log.Printf("chat: %v", err)
			gqlErr(w, "assistant is not available now, please try again", "UNAVAILABLE")
			return
		}
		um := &store.Chat{ID: a.S.NextID("chat"), ShopID: shopId, Role: "user", Content: msg, Cited: []string{}, CreatedAt: time.Now()}
		a.S.Chats = append(a.S.Chats, um)
		if len(cited) == 0 && len(citedSet) > 0 {
			for sid := range citedSet {
				cited = append(cited, sid)
			}
			sort.Strings(cited)
		}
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
		data["me"] = map[string]any{"id": claims.Sub, "email": claims.Email, "shopId": claims.ShopID}
	default:
		gqlErr(w, "unknown operation", "BAD_USER_INPUT")
		return
	}
	jw(w, 200, map[string]any{"data": data})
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

// SeedDemo writes the demo shop, owner login (owner@mondal.store / demo1234) and one device into
// an empty store. Tests use it to get the same starting state as the local stack.
func SeedDemo(s *store.MemStore, shop *store.Shop) {
	s.Shops[shop.ID] = shop
	s.Users["u1"] = &store.User{ID: "user-1", Email: "owner@mondal.store", ShopID: shop.ID, PassHash: auth.HashPassword("demo1234")}
	s.Devices["device-1"] = &store.Device{ID: "device-1", ShopID: shop.ID, Label: "Counter"}
}

// Routes returns the HTTP handler of the API (contract: docs/api-contract.md "Prototype v1").
// /healthz reports mock=true when either provider is the offline Mock, so clients can show it.
func (a *App) Routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		cors(w, r)
		backend := a.GeminiBackend
		if a.STT.IsMock() || a.LLM.IsMock() {
			backend = "mock"
		}
		jw(w, 200, map[string]any{"status": "ok", "mock": a.STT.IsMock() || a.LLM.IsMock(), "gemini": backend})
	})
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
		gc = gemini.New(cfg.Gemini)
		log.Printf("gemini: location=%s audio=%s text=%s endpoint=%q", cfg.Gemini.Location, cfg.Gemini.AudioModel, cfg.Gemini.TextModel, cfg.Gemini.Endpoint)
	} else {
		log.Print("gemini: not configured; running labelled Mock providers (offline tests only)")
	}
	app := &App{S: store.New(), STT: stt.New(gc), LLM: llm.New(gc), DataDir: dataDir, GeminiBackend: geminiBackend(cfg.Gemini)}
	shop := &store.Shop{ID: "shop-1", Name: "Mondal Store", OwnerName: "Mondal", PreferredLanguage: "bn-IN", Timezone: "Asia/Kolkata", CreatedAt: time.Now()}
	if loaded, err := store.Load(filepath.Join(dataDir, "store.json")); err == nil && loaded.Shops[shop.ID] != nil {
		app.S = loaded
		log.Print("loaded persisted store from data volume")
	} else {
		SeedDemo(app.S, shop)
	}
	// nightly 00:05 shop-local
	go func() {
		for {
			n := time.Now()
			next := time.Date(n.Year(), n.Month(), n.Day(), 0, 5, 0, 0, n.Location())
			if !next.After(n) {
				next = next.Add(24 * time.Hour)
			}
			time.Sleep(time.Until(next))
			app.Process(context.Background(), shop.ID, time.Now().Add(-24*time.Hour).Format("2006-01-02"))
		}
	}()
	mux := app.Routes()
	port := cfg.Port
	log.Printf("listening :%s mock=%v seed owner@mondal.store/demo1234 shop=shop-1", port, app.STT.IsMock())
	log.Fatal(http.ListenAndServe(":"+port, mux))
}
