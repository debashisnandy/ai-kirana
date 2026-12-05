package main

// The processing pipeline of one shop day ("Process now" and the nightly run).
//
// Steps, each a small function so it can be tested alone (execution-plan P2):
//
//	prepareRun        lock held   create the job, attach chunks to sessions, snapshot the work
//	transcribeSession no lock     every chunk of a session, in recording order, through STT
//	extractSession    no lock     analysis + validation of the model output
//	storeRecords      lock held   replace the session's unreviewed records with the new ones
//	failSession       lock held   mark a session and its chunks FAILED; keep earlier records
//	finishJob         lock held   totals, state and message of the job
//
// Rules:
//   - No sample data in place of a failed result (ADR-016, ADR-036). A failed session keeps the
//     records and transcript of its last successful run, so a temporary Gemini outage never
//     empties the owner's review queue (D-19, QA decision 6).
//   - Every khata record is pending until the owner approves it (ADR-018).
//   - Records the owner acted on (approved, rejected, demand fulfilled) are never replaced.
//   - Record IDs come from the record content, so a re-run gives the same IDs for the same
//     records and a new record never takes the ID of an approved one (D-23).
//   - Gemini calls run without the store lock; runs are serialised by App.procMu.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"voice-book-keeper/backend/internal/llm"
	"voice-book-keeper/backend/internal/store"
)

// MaxExcerptRunes limits a stored excerpt. Cut on a character boundary (D-3).
const MaxExcerptRunes = 200

// chunkRef is the part of a chunk that transcription needs.
type chunkRef struct{ ID, Path, Codec string }

// sessionWork is one session to process, snapshotted under the lock.
type sessionWork struct {
	ID     string
	Chunks []chunkRef
	// ChunkIDs are every chunk of the session at snapshot time. Only these are marked DONE or
	// FAILED: a chunk uploaded during the run waits for the next run (D-28).
	ChunkIDs []string
}

// Process runs the pipeline for one shop day and returns the finished job.
func (a *App) Process(ctx context.Context, shopId, date string) *store.Job {
	a.procMu.Lock()
	defer a.procMu.Unlock()

	a.S.Mu.Lock()
	job, work, hint := a.prepareRun(shopId, date, time.Now())
	a.S.Mu.Unlock()

	failed := 0
	for _, w := range work {
		if !a.sessionExists(w.ID) {
			continue // deleted during the run (D-29): nothing to store
		}
		if len(w.Chunks) == 0 && a.STT.IsMock() {
			// Offline Mock only (healthz mock=true): a stand-in file so the Mock can run.
			w.Chunks = []chunkRef{a.mockAudio(w.ID)}
		}
		a.setSessionStatus(w.ID, "TRANSCRIBING")
		text, lang, err := a.transcribeSession(ctx, w.Chunks, hint)
		if err != nil {
			log.Printf("process: transcribe session %s: %v", w.ID, err)
			failed++
			a.S.Mu.Lock()
			a.failSession(w)
			a.S.Mu.Unlock()
			continue
		}
		a.setSessionStatus(w.ID, "EXTRACTING")
		ex, err := a.extractSession(ctx, text, lang)
		if err != nil {
			log.Printf("process: extract session %s: %v", w.ID, err)
			failed++
			a.S.Mu.Lock()
			a.failSession(w)
			a.S.Mu.Unlock()
			continue
		}
		a.S.Mu.Lock()
		job.Processed += a.storeSession(shopId, w, text, lang, ex, time.Now())
		a.S.Mu.Unlock()
	}

	a.S.Mu.Lock()
	defer a.S.Mu.Unlock()
	finishJob(job, len(work), failed, a.STT.IsMock(), time.Now())
	a.persist()
	return job
}

// prepareRun creates the job, attaches every chunk of the date to the day's session (creating
// it if needed), marks new chunks PROCESSING, and returns a snapshot of the work and the
// language hint. Caller holds a.S.Mu.
func (a *App) prepareRun(shopId, date string, now time.Time) (*store.Job, []sessionWork, string) {
	job := &store.Job{ID: a.S.NextID("job"), ShopID: shopId, Date: date, State: "RUNNING", Stage: sp("stt"), StartedAt: &now}
	a.S.Jobs[shopId+date] = job

	var chunks []*store.Chunk
	for _, c := range a.S.Chunks {
		if c.ShopID == shopId && c.Date == date {
			chunks = append(chunks, c)
		}
	}
	var sessions []*store.Session
	for _, s := range a.S.Sessions {
		if s.ShopID == shopId && s.Date == date {
			sessions = append(sessions, s)
		}
	}
	sort.Slice(sessions, func(i, j int) bool { return sessions[i].ID < sessions[j].ID })
	if len(sessions) == 0 {
		s := &store.Session{ID: a.S.NextID("sess"), ShopID: shopId, Date: date, Status: sp("PENDING")}
		a.S.Sessions[s.ID] = s
		sessions = append(sessions, s)
	}
	// Chunks not yet in any session of the date join the first session.
	inSession := map[string]bool{}
	for _, s := range sessions {
		for _, id := range s.AudioChunkIds {
			inSession[id] = true
		}
	}
	for _, c := range OrderChunks(chunks) {
		if !inSession[c.ID] {
			sessions[0].AudioChunkIds = append(sessions[0].AudioChunkIds, c.ID)
		}
		if c.Status == "RECEIVED" {
			c.Status = "PROCESSING"
		}
	}
	job.Total = len(chunks)

	work := make([]sessionWork, 0, len(sessions))
	for _, s := range sessions {
		var cs []*store.Chunk
		for _, id := range s.AudioChunkIds {
			if c := a.S.Chunks[id]; c != nil {
				cs = append(cs, c)
			}
		}
		w := sessionWork{ID: s.ID}
		for _, c := range cs {
			w.ChunkIDs = append(w.ChunkIDs, c.ID)
		}
		for _, c := range OrderChunks(cs) {
			if c.Path != "" {
				w.Chunks = append(w.Chunks, chunkRef{ID: c.ID, Path: c.Path, Codec: c.Codec})
			}
		}
		work = append(work, w)
	}
	hint := "unknown"
	if shop := a.S.Shops[shopId]; shop != nil && shop.PreferredLanguage != "" {
		hint = shop.PreferredLanguage
	}
	return job, work, hint
}

// OrderChunks returns chunks in recording order: start time, then sequence, then ID.
func OrderChunks(cs []*store.Chunk) []*store.Chunk {
	out := append([]*store.Chunk(nil), cs...)
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].StartedAt.Equal(out[j].StartedAt) {
			return out[i].StartedAt.Before(out[j].StartedAt)
		}
		if out[i].ChunkSeq != out[j].ChunkSeq {
			return out[i].ChunkSeq < out[j].ChunkSeq
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// transcribeSession transcribes every chunk in order and joins the lines. The language is the
// last one the model reported (hint if none). Any chunk error fails the whole session: a
// partial transcript could hide a credit record. No lock needed.
func (a *App) transcribeSession(ctx context.Context, chunks []chunkRef, hint string) (text, lang string, err error) {
	var full strings.Builder
	lang = hint
	for _, c := range chunks {
		tr, err := a.STT.Transcribe(ctx, c.Path, c.Codec, hint)
		if err != nil {
			return "", "", fmt.Errorf("chunk %s: %w", c.ID, err)
		}
		full.WriteString(tr.Text)
		if tr.Text != "" && !strings.HasSuffix(tr.Text, "\n") {
			full.WriteString("\n")
		}
		if tr.Language != "" {
			lang = tr.Language
		}
	}
	return strings.TrimSpace(full.String()), lang, nil
}

// extractSession runs analysis and validates the result before anything can reach the store
// (ADR-021). No lock needed.
func (a *App) extractSession(ctx context.Context, text, lang string) (llm.Extraction, error) {
	ex, err := a.LLM.Extract(ctx, text, lang)
	if err != nil {
		return llm.Extraction{}, err
	}
	if err := llm.ValidateExtraction(ex); err != nil {
		return llm.Extraction{}, fmt.Errorf("invalid extraction: %w", err)
	}
	return ex, nil
}

// RecordID is the content-based ID of an extracted record: prefix-session-hash. The same record
// in a re-run gets the same ID (idempotency); a different record never collides with an
// approved one (D-23).
func RecordID(prefix, sessionID string, parts ...string) string {
	h := sha256.Sum256([]byte(strings.Join(parts, "\x1f")))
	return prefix + "-" + sessionID + "-" + hex.EncodeToString(h[:6])
}

func amountKey(a *float64) string {
	if a == nil {
		return "null"
	}
	return strconv.FormatFloat(*a, 'f', 2, 64)
}

// storeRecords writes the result of a successful run for one session and marks its chunks
// DONE. It returns the number of chunks marked DONE. Caller holds a.S.Mu.
//
// Unreviewed rows of the session (khata neither approved nor rejected, demand neither fulfilled
// nor rejected, feedback not rejected) are replaced by the new result. Rows the owner acted on
// stay, and a new record equal to one of them is not added again.
func (a *App) storeRecords(shopId, sessID, text, lang string, ex llm.Extraction, now time.Time) int {
	w := sessionWork{ID: sessID}
	if s := a.S.Sessions[sessID]; s != nil {
		w.ChunkIDs = append(w.ChunkIDs, s.AudioChunkIds...)
	}
	return a.storeSession(shopId, w, text, lang, ex, now)
}

// storeSession is storeRecords for a snapshotted session: only w.ChunkIDs are marked DONE (D-28).
func (a *App) storeSession(shopId string, w sessionWork, text, lang string, ex llm.Extraction, now time.Time) int {
	sessID := w.ID
	s := a.S.Sessions[sessID]
	if s == nil {
		return 0 // deleted during the run (D-29)
	}
	s.Transcript, s.Language = &text, &lang

	for id, k := range a.S.Khata {
		if k.SessionID == sessID && !k.Confirmed && !k.Dismissed {
			delete(a.S.Khata, id)
		}
	}
	for id, d := range a.S.Demand {
		if d.SessionID == sessID && d.Status != "FULFILLED" && !d.Dismissed {
			delete(a.S.Demand, id)
		}
	}
	for id, f := range a.S.Feedback {
		if f.SessionID == sessID && !f.Dismissed {
			delete(a.S.Feedback, id)
		}
	}

	// Rows the owner acted on (approved or rejected) each absorb at most ONE new record: first
	// the record with the same content ID, then one with the same customer, type and amount.
	// So a reworded excerpt never brings back a rejected credit (D-27) or duplicates an approved
	// one, and a second genuine credit of the same amount is still added (D-26).
	acted := a.actedKhata(sessID)
	used := map[string]bool{}
	type newKhata struct {
		id string
		k  llm.Khata
	}
	var fresh []newKhata
	for _, ek := range ex.Khata {
		id := RecordID("khata", sessID, ek.Type, strings.ToLower(ek.CustomerName), amountKey(ek.Amount), ek.Excerpt)
		if a.S.Khata[id] != nil && !used[id] && (a.S.Khata[id].Confirmed || a.S.Khata[id].Dismissed) {
			used[id] = true
			continue
		}
		fresh = append(fresh, newKhata{id, ek})
	}
	for _, n := range fresh {
		if match := firstUnused(acted, used, n.k); match != "" {
			used[match] = true
			continue
		}
		if a.S.Khata[n.id] != nil {
			continue // the same record twice in one answer
		}
		ek := n.k
		items := []map[string]any{}
		for _, it := range ek.Items {
			items = append(items, map[string]any{"name": it.Name, "quantity": it.Quantity, "unitPrice": it.UnitPrice})
		}
		a.S.Khata[n.id] = &store.Khata{ID: n.id, ShopID: shopId, CustomerID: a.customerID(shopId, ek.CustomerName), CustomerName: ek.CustomerName,
			SessionID: sessID, Type: ek.Type, Items: items, Amount: ek.Amount, DueHint: ek.DueHint,
			Excerpt: llm.TruncateRunes(ek.Excerpt, MaxExcerptRunes), Confidence: ek.Confidence,
			NeedsReview: true, Confirmed: false, CreatedAt: now} // ADR-018
	}
	for _, ed := range ex.Demand {
		id := RecordID("dem", sessID, strings.ToLower(strings.TrimSpace(ed.ItemName)))
		if a.S.Demand[id] != nil || a.actedDemandExists(sessID, ed.ItemName) {
			continue
		}
		a.S.Demand[id] = &store.Demand{ID: id, ShopID: shopId, ItemName: ed.ItemName, SessionID: sessID, Status: "OPEN",
			Excerpt: llm.TruncateRunes(ed.Excerpt, MaxExcerptRunes), Count: 1, Confidence: ed.Confidence,
			NeedsReview: llm.NeedsReview(ed.Confidence), FirstSeenAt: now, LastSeenAt: now}
	}
	for _, ef := range ex.Feedback {
		id := RecordID("fb", sessID, ef.Category, ef.Excerpt)
		if a.S.Feedback[id] != nil {
			continue
		}
		a.S.Feedback[id] = &store.Feedback{ID: id, ShopID: shopId, Category: ef.Category, Sentiment: ef.Sentiment, Text: ef.Text,
			Excerpt: llm.TruncateRunes(ef.Excerpt, MaxExcerptRunes), SessionID: sessID, Confidence: ef.Confidence,
			NeedsReview: llm.NeedsReview(ef.Confidence), CreatedAt: now}
	}

	done := 0
	for _, cid := range w.ChunkIDs {
		if c := a.S.Chunks[cid]; c != nil {
			c.Status = "DONE"
			done++
		}
	}
	s.Status = sp("DONE")
	return done
}

// actedKhata lists the session's rows the owner approved or rejected, in ID order so matching
// is deterministic.
func (a *App) actedKhata(sessID string) []*store.Khata {
	var out []*store.Khata
	for _, k := range a.S.Khata {
		if k.SessionID == sessID && (k.Confirmed || k.Dismissed) {
			out = append(out, k)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// firstUnused returns the ID of the first acted row not yet used that has the same customer,
// type and amount as ek, or "".
func firstUnused(acted []*store.Khata, used map[string]bool, ek llm.Khata) string {
	for _, old := range acted {
		if !used[old.ID] && strings.EqualFold(old.CustomerName, ek.CustomerName) && old.Type == ek.Type && amountKey(old.Amount) == amountKey(ek.Amount) {
			return old.ID
		}
	}
	return ""
}

// actedDemandExists: the owner already fulfilled or rejected this item for the session.
func (a *App) actedDemandExists(sessID, item string) bool {
	for _, old := range a.S.Demand {
		if old.SessionID == sessID && strings.EqualFold(old.ItemName, item) && (old.Status == "FULFILLED" || old.Dismissed) {
			return true
		}
	}
	return false
}

// failSession marks the session and its chunks FAILED. Its records and transcript from the last
// successful run stay (D-19). Caller holds a.S.Mu.
func (a *App) failSession(w sessionWork) {
	s := a.S.Sessions[w.ID]
	if s == nil {
		return // deleted during the run (D-29)
	}
	s.Status = sp("FAILED")
	for _, cid := range w.ChunkIDs {
		if c := a.S.Chunks[cid]; c != nil {
			c.Status = "FAILED"
		}
	}
}

func (a *App) setSessionStatus(sessID, status string) {
	a.S.Mu.Lock()
	if s := a.S.Sessions[sessID]; s != nil {
		s.Status = sp(status)
	}
	a.S.Mu.Unlock()
}

func (a *App) sessionExists(sessID string) bool {
	a.S.Mu.Lock()
	defer a.S.Mu.Unlock()
	return a.S.Sessions[sessID] != nil
}

// finishJob sets the final state and message. FAILED if any session failed; the message says
// how many, so the dashboard can show "Report delayed — retry" (contract §11.2 rule 2).
// Total and Processed count chunks; a date without chunks reports 0/0.
func finishJob(job *store.Job, sessions, failed int, mock bool, now time.Time) {
	job.State = "DONE"
	job.Message = sp(fmt.Sprintf("Processed %d session(s) (mock=%v)", sessions, mock))
	if failed > 0 {
		job.State = "FAILED"
		job.Message = sp(fmt.Sprintf("Failed: %d of %d session(s); earlier results kept; retry later (mock=%v)", failed, sessions, mock))
	}
	job.Stage = sp("report")
	job.FinishedAt = &now
}

// mockAudio writes a stand-in audio file for the offline Mock (never used with Gemini).
func (a *App) mockAudio(sessID string) chunkRef {
	p := filepath.Join(a.DataDir, "audio", sessID+".wav")
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	_ = os.WriteFile(p, []byte("mock-audio-"+sessID), 0o644)
	return chunkRef{ID: "mock-" + sessID, Path: p, Codec: "audio/wav"}
}
