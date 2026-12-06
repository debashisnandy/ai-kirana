package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"voice-book-keeper/backend/internal/audio"
	"voice-book-keeper/backend/internal/events"
	"voice-book-keeper/backend/internal/evidence"
	"voice-book-keeper/backend/internal/gcs"
	"voice-book-keeper/backend/internal/mask"
	"voice-book-keeper/backend/internal/pubsub"
)

// MaskTermsFetcher loads shop customer names and labels from record-service.
type MaskTermsFetcher interface {
	Fetch(ctx context.Context, shopID string) ([]mask.Term, error)
}

// HTTPMaskTermsFetcher calls GET /internal/v1/shops/{id}/mask-terms on record-service.
type HTTPMaskTermsFetcher struct {
	BaseURL       string // e.g. http://record-service:8080
	InternalToken string
	HTTP          *http.Client
}

func (f HTTPMaskTermsFetcher) Fetch(ctx context.Context, shopID string) ([]mask.Term, error) {
	if strings.TrimSpace(f.BaseURL) == "" {
		return nil, nil
	}
	hc := f.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	u := strings.TrimRight(f.BaseURL, "/") + "/internal/v1/shops/" + url.PathEscape(shopID) + "/mask-terms"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	if f.InternalToken != "" {
		req.Header.Set("X-Internal-Token", f.InternalToken)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("transcript-service: mask-terms: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("transcript-service: mask-terms status %d", resp.StatusCode)
	}
	var body struct {
		ShopID string      `json:"shopId"`
		Terms  []mask.Term `json:"terms"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&body); err != nil {
		return nil, fmt.Errorf("transcript-service: mask-terms decode: %w", err)
	}
	return body.Terms, nil
}

// Service handles transcript.ready events and /health probes.
type Service struct {
	GCS         gcs.Store
	PubSub      pubsub.Client
	Audio       audio.Processor
	MaskTerms   MaskTermsFetcher
	Labeler     LineLabeler
	Threshold   float64 // default 0.80
	Concurrency int     // default 5
	TopicPrefix string
	Now         func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now().UTC()
}

func (s *Service) threshold() float64 {
	if s.Threshold > 0 {
		return s.Threshold
	}
	return 0.80
}

func (s *Service) concurrency() int {
	if s.Concurrency > 0 {
		return s.Concurrency
	}
	return 5
}

func (s *Service) topic(name string) string { return s.TopicPrefix + name }

// HandleTranscriptReady masks, labels, redacts personal lines (and cuts their audio spans),
// writes transcripts/clean/<shop>/<date>/<chunk>.json, and publishes transcript.cleaned.
func (s *Service) HandleTranscriptReady(ctx context.Context, m pubsub.Message) error {
	ev, err := events.Decode[events.TranscriptReady](m.Data)
	if err != nil {
		return fmt.Errorf("transcript-service: decode transcript.ready: %w", err)
	}

	rc, err := s.GCS.Open(ctx, ev.RawObject)
	if err != nil {
		return fmt.Errorf("transcript-service: open %s: %w", ev.RawObject, err)
	}
	raw, rerr := io.ReadAll(io.LimitReader(rc, 32<<20))
	_ = rc.Close()
	if rerr != nil {
		return fmt.Errorf("transcript-service: read %s: %w", ev.RawObject, rerr)
	}

	var ct evidence.CleanTranscript
	if err := json.Unmarshal(raw, &ct); err != nil {
		return fmt.Errorf("transcript-service: parse raw transcript: %w", err)
	}

	var terms []mask.Term
	if len(ct.Lines) > 0 && s.MaskTerms != nil {
		terms, err = s.MaskTerms.Fetch(ctx, ev.ShopID)
		if err != nil {
			return err
		}
	}

	// Label all lines concurrently (bounded by s.concurrency(), default 5) on MASKED text only.
	results := make([]LabelResult, len(ct.Lines))
	if len(ct.Lines) > 0 {
		sem := make(chan struct{}, s.concurrency())
		var (
			wg       sync.WaitGroup
			mu       sync.Mutex
			firstErr error
		)
		for i := range ct.Lines {
			i := i
			masked := mask.Mask(ct.Lines[i].Text, terms)
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				res, lerr := s.Labeler.Label(ctx, masked)
				mu.Lock()
				defer mu.Unlock()
				if lerr != nil && firstErr == nil {
					firstErr = fmt.Errorf("transcript-service: label line %s: %w", ct.Lines[i].ID, lerr)
					return
				}
				results[i] = res
			}()
		}
		wg.Wait()
		if firstErr != nil {
			return firstErr
		}
	}

	// Apply 0.80 threshold, redact personal lines keeping line IDs, collect audio cut spans.
	redactedCount := 0
	var redactSpans []audio.Segment
	usedLabeler := events.LabelerFallback
	for i := range ct.Lines {
		res := results[i]
		lbl := ApplyThreshold(res, s.threshold())
		if res.Labeler != "" {
			usedLabeler = res.Labeler
		}
		ct.Lines[i].Label = lbl
		ct.Lines[i].Labeler = usedLabeler
		if lbl == LabelNotBusiness {
			ct.Lines[i].Text = RedactedText
			ct.Lines[i].Redacted = true
			redactedCount++
			if ct.Lines[i].EndSec > ct.Lines[i].StartSec {
				redactSpans = append(redactSpans, audio.Segment{
					StartSec: ct.Lines[i].StartSec,
					EndSec:   ct.Lines[i].EndSec,
				})
			}
		} else {
			ct.Lines[i].Redacted = false
		}
	}

	// If any line was redacted, cut its audio span into audio/clean/... and delete audio/raw/... (ADR-013).
	if len(redactSpans) > 0 {
		if err := s.redactChunkAudio(ctx, ev.ShopID, ct.ShopDate, ev.ChunkID, redactSpans); err != nil {
			return err
		}
	}

	cleanObj := strings.Replace(ev.RawObject, "transcripts/raw/", "transcripts/clean/", 1)
	if cleanObj == ev.RawObject {
		cleanObj = fmt.Sprintf("transcripts/clean/%s/%s/%s.json", ev.ShopID, ct.ShopDate, ev.ChunkID)
	}
	outBytes, err := json.Marshal(ct)
	if err != nil {
		return err
	}
	if err := s.GCS.Put(ctx, cleanObj, "application/json", outBytes); err != nil {
		return fmt.Errorf("transcript-service: write clean transcript: %w", err)
	}

	cleaned := events.TranscriptCleaned{
		Envelope: events.Envelope{
			SchemaVersion: events.SchemaVersion,
			MessageID:     "tc-" + ev.ChunkID,
			ShopID:        ev.ShopID,
			OccurredAt:    s.now(),
		},
		ChunkID:       ev.ChunkID,
		CleanObject:   cleanObj,
		RedactedLines: redactedCount,
		Labeler:       usedLabeler,
	}
	payload, err := events.Encode(cleaned)
	if err != nil {
		return err
	}
	if _, err := s.PubSub.Publish(ctx, s.topic(events.TopicTranscriptCleaned), payload, nil); err != nil {
		return fmt.Errorf("transcript-service: publish transcript.cleaned: %w", err)
	}
	return nil
}

// redactChunkAudio finds the raw audio object for chunkID, cuts redactSpans, writes the cleaned
// audio under audio/clean/<shop>/<date>/<chunk>.wav, and deletes the original raw audio object.
func (s *Service) redactChunkAudio(ctx context.Context, shopID, shopDate, chunkID string, spans []audio.Segment) error {
	if shopDate == "" {
		return nil
	}
	candidates := []struct {
		ext   string
		codec string
	}{
		{".wav", "audio/wav"},
		{".mp3", "audio/mpeg"},
		{".m4a", "audio/mp4"},
		{".webm", "audio/webm"},
		{".ogg", "audio/ogg"},
		{".flac", "audio/flac"},
		{"", "audio/wav"},
	}
	var (
		rawObj   string
		rawCodec string
		rawBytes []byte
	)
	for _, c := range candidates {
		path := fmt.Sprintf("audio/raw/%s/%s/%s%s", shopID, shopDate, chunkID, c.ext)
		rc, err := s.GCS.Open(ctx, path)
		if errors.Is(err, gcs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("transcript-service: open raw audio %s: %w", path, err)
		}
		b, rerr := io.ReadAll(io.LimitReader(rc, 64<<20))
		_ = rc.Close()
		if rerr != nil {
			return fmt.Errorf("transcript-service: read raw audio %s: %w", path, rerr)
		}
		rawObj, rawCodec, rawBytes = path, c.codec, b
		break
	}
	if rawObj == "" {
		// Original raw audio already deleted (idempotent redelivery after ADR-013 redaction).
		return nil
	}
	cutWAV, err := s.Audio.CutSpans(ctx, rawBytes, rawCodec, spans)
	if err != nil {
		return fmt.Errorf("transcript-service: cut redacted audio: %w", err)
	}
	cleanAudio := fmt.Sprintf("audio/clean/%s/%s/%s.wav", shopID, shopDate, chunkID)
	if err := s.GCS.Put(ctx, cleanAudio, "audio/wav", cutWAV); err != nil {
		return fmt.Errorf("transcript-service: write clean audio: %w", err)
	}
	if err := s.GCS.Delete(ctx, rawObj); err != nil {
		return fmt.Errorf("transcript-service: delete raw audio: %w", err)
	}
	return nil
}

// HTTPHandler serves /health and /healthz probes on PORT (p16-dev.md).
func (s *Service) HTTPHandler() http.Handler {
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
