package main

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"voice-book-keeper/backend/internal/audio"
	"voice-book-keeper/backend/internal/events"
	"voice-book-keeper/backend/internal/evidence"
	"voice-book-keeper/backend/internal/gcs"
	"voice-book-keeper/backend/internal/mask"
	"voice-book-keeper/backend/internal/pubsub"
)

type staticTerms []mask.Term

func (s staticTerms) Fetch(context.Context, string) ([]mask.Term, error) { return s, nil }

type recordingLabeler struct {
	mu       sync.Mutex
	seen     []string
	inFlight int32
	maxConc  int32
	fn       func(masked string) LabelResult
}

func (r *recordingLabeler) Label(_ context.Context, masked string) (LabelResult, error) {
	cur := atomic.AddInt32(&r.inFlight, 1)
	defer atomic.AddInt32(&r.inFlight, -1)
	r.mu.Lock()
	if cur > r.maxConc {
		r.maxConc = cur
	}
	r.seen = append(r.seen, masked)
	r.mu.Unlock()
	time.Sleep(5 * time.Millisecond)
	return r.fn(masked), nil
}

func make3SecWAV() []byte {
	n := 3 * audio.SampleRate
	samples := make([]int16, n)
	for i := 0; i < n; i++ {
		samples[i] = int16(0.3 * 32767 * math.Sin(2*math.Pi*440*float64(i)/audio.SampleRate))
	}
	return audio.WriteWAV16kMono(samples, audio.SampleRate)
}

func TestHandleTranscriptReady_MasksThresholdsRedactsAndCutsAudio(t *testing.T) {
	st := gcs.NewFake()
	ps := pubsub.NewFake()
	ps.Subscribe("record-status-cleaned", events.TopicTranscriptCleaned, "", 5)

	rawObj := "transcripts/raw/shop-1/2026-12-06/ch-1.json"
	rawAudio := "audio/raw/shop-1/2026-12-06/ch-1.wav"
	_ = st.Put(context.Background(), rawAudio, "audio/wav", make3SecWAV())

	ctBytes, _ := json.Marshal(evidence.CleanTranscript{
		SessionID: "sess-ch-1",
		ChunkID:   "ch-1",
		ShopID:    "shop-1",
		ShopDate:  "2026-12-06",
		Language:  "hi-IN",
		StartedAt: time.Date(2026, 12, 6, 4, 30, 0, 0, time.UTC),
		Lines: []evidence.CleanLine{
			{ID: "L0001", Speaker: "A", Role: "shopkeeper", Text: "गुप्ता जी का 300 रुपये बाकी है", StartSec: 0.0, EndSec: 1.0},
			{ID: "L0002", Speaker: "B", Role: "customer", Text: "मेरे बेटे को बुखार है, नंबर ९८७६५४३२१०", StartSec: 1.0, EndSec: 2.0},
			{ID: "L0003", Speaker: "A", Role: "shopkeeper", Text: "और कैसे हो?", StartSec: 2.0, EndSec: 3.0},
		},
	})
	_ = st.Put(context.Background(), rawObj, "application/json", ctBytes)

	lbl := &recordingLabeler{
		fn: func(masked string) LabelResult {
			switch {
			case strings.Contains(masked, "300"):
				return LabelResult{Label: LabelBusiness, NotBusinessProb: 0.02, Labeler: events.LabelerFallback}
			case strings.Contains(masked, "बुखार"):
				return LabelResult{Label: LabelNotBusiness, NotBusinessProb: 0.92, Labeler: events.LabelerFallback}
			default:
				// Below 0.80 threshold -> must be downgraded to NOT_SURE and kept!
				return LabelResult{Label: LabelNotBusiness, NotBusinessProb: 0.72, Labeler: events.LabelerFallback}
			}
		},
	}

	svc := &Service{
		GCS:         st,
		PubSub:      ps,
		Audio:       audio.Processor{},
		MaskTerms:   staticTerms{{Text: "गुप्ता जी", Kind: "CUSTOMER_NAME"}},
		Labeler:     lbl,
		Threshold:   0.80,
		Concurrency: 5,
	}

	evBytes, _ := events.Encode(events.TranscriptReady{
		Envelope:  events.Envelope{SchemaVersion: 1, MessageID: "tr-ch-1", ShopID: "shop-1", OccurredAt: time.Now().UTC()},
		ChunkID:   "ch-1",
		SessionID: "sess-ch-1",
		RawObject: rawObj,
		LineCount: 3,
		Language:  "hi-IN",
	})

	if err := svc.HandleTranscriptReady(context.Background(), pubsub.Message{ID: "1", Data: evBytes}); err != nil {
		t.Fatal(err)
	}

	// 1. Verify NO unmasked customer name or phone ever reached the labeler.
	for _, s := range lbl.seen {
		if strings.Contains(s, "गुप्ता जी") || strings.Contains(s, "९८७६५४३२१०") {
			t.Fatalf("unmasked PII sent to labeler: %q", s)
		}
	}

	// 2. Verify clean transcript kept IDs, redacted L0002, kept L0001 and L0003 (downgraded to NOT_SURE).
	msgs, _ := ps.Pull(context.Background(), "record-status-cleaned", 5)
	if len(msgs) != 1 {
		t.Fatalf("expected 1 transcript.cleaned event, got %d", len(msgs))
	}
	cev, err := events.Decode[events.TranscriptCleaned](msgs[0].Data)
	if err != nil || cev.RedactedLines != 1 || cev.Labeler != events.LabelerFallback {
		t.Fatalf("transcript.cleaned = %+v err=%v", cev, err)
	}
	rc, err := st.Open(context.Background(), cev.CleanObject)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(rc)
	var clean evidence.CleanTranscript
	_ = json.Unmarshal(b, &clean)
	if len(clean.Lines) != 3 {
		t.Fatalf("expected 3 lines keeping IDs, got %d", len(clean.Lines))
	}
	if clean.Lines[0].ID != "L0001" || clean.Lines[0].Label != LabelBusiness || clean.Lines[0].Redacted {
		t.Fatalf("L0001 = %+v", clean.Lines[0])
	}
	if clean.Lines[1].ID != "L0002" || clean.Lines[1].Label != LabelNotBusiness || !clean.Lines[1].Redacted || clean.Lines[1].Text != RedactedText {
		t.Fatalf("L0002 = %+v", clean.Lines[1])
	}
	if clean.Lines[2].ID != "L0003" || clean.Lines[2].Label != LabelNotSure || clean.Lines[2].Redacted {
		t.Fatalf("L0003 = %+v (expected NOT_SURE below 0.80 threshold)", clean.Lines[2])
	}

	// 3. Verify original raw audio was deleted and clean audio is 2.0s (1.0s cut out).
	if _, err := st.Stat(context.Background(), rawAudio); err == nil {
		t.Fatal("raw audio was not deleted after personal span redaction (ADR-013)")
	}
	crc, err := st.Open(context.Background(), "audio/clean/shop-1/2026-12-06/ch-1.wav")
	if err != nil {
		t.Fatalf("clean audio missing: %v", err)
	}
	cb, _ := io.ReadAll(crc)
	samples, sr, err := audio.ReadWAV16kMono(cb)
	if err != nil {
		t.Fatal(err)
	}
	dur := float64(len(samples)) / float64(sr)
	if math.Abs(dur-2.0) > 0.02 {
		t.Fatalf("clean audio duration = %.3fs, want 2.0s", dur)
	}

	// 4. Idempotent redelivery succeeds even though rawAudio is already deleted.
	if err := svc.HandleTranscriptReady(context.Background(), pubsub.Message{ID: "1", Data: evBytes}); err != nil {
		t.Fatalf("redelivery failed: %v", err)
	}
}

func TestHandleTranscriptReady_BoundedConcurrency(t *testing.T) {
	st := gcs.NewFake()
	ps := pubsub.NewFake()
	ps.Subscribe("record-status-cleaned", events.TopicTranscriptCleaned, "", 5)

	lines := make([]evidence.CleanLine, 12)
	for i := range lines {
		lines[i] = evidence.CleanLine{ID: "L0001", Text: "100 rupees sugar", StartSec: float64(i), EndSec: float64(i + 1)}
	}
	rawObj := "transcripts/raw/shop-1/2026-12-06/ch-2.json"
	b, _ := json.Marshal(evidence.CleanTranscript{SessionID: "sess-2", ChunkID: "ch-2", ShopID: "shop-1", ShopDate: "2026-12-06", Lines: lines})
	_ = st.Put(context.Background(), rawObj, "application/json", b)

	lbl := &recordingLabeler{fn: func(string) LabelResult {
		return LabelResult{Label: LabelBusiness, NotBusinessProb: 0.01, Labeler: events.LabelerFallback}
	}}
	svc := &Service{GCS: st, PubSub: ps, Labeler: lbl, Concurrency: 5}
	evBytes, _ := events.Encode(events.TranscriptReady{
		Envelope: events.Envelope{SchemaVersion: 1, MessageID: "tr-2", ShopID: "shop-1", OccurredAt: time.Now().UTC()},
		ChunkID:  "ch-2", SessionID: "sess-2", RawObject: rawObj, LineCount: 12, Language: "en-IN",
	})
	if err := svc.HandleTranscriptReady(context.Background(), pubsub.Message{ID: "2", Data: evBytes}); err != nil {
		t.Fatal(err)
	}
	if lbl.maxConc > 5 {
		t.Fatalf("concurrency exceeded 5: max=%d", lbl.maxConc)
	}
}

func TestHTTPHandler_Health(t *testing.T) {
	h := (&Service{}).HTTPHandler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
}
