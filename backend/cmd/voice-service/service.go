// Package main implements voice-service: audio decode, VAD, native-script transcription with
// line IDs and original-chunk timestamps (execution-plan P18, ADR-006, ADR-009, ADR-016).
//
// Responsibility:
//   - Consume audio.uploaded from Pub/Sub and download the audio object from Cloud Storage.
//   - Probe and decode to 16 kHz mono WAV (with optional RNNoise). Corrupt audio is quarantined
//     under quarantine/<shop>/... and sent straight to the DLQ (PERMANENT / CORRUPT).
//   - Run VAD: if there is no speech, write an empty raw transcript and publish transcript.ready
//     with line_count=0 without calling Gemini.
//   - Otherwise send joined speech segments to Gemini in asia-south1, map timestamps back to
//     original chunk time, write transcripts/raw/<shop>/<date>/<chunk>.json, and publish
//     transcript.ready.
//   - Serve unauthenticated /health and /healthz probes.
//
// It never touches a database, never sends audio outside asia-south1, never translates, and
// never logs transcript text.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"voice-book-keeper/backend/internal/audio"
	"voice-book-keeper/backend/internal/events"
	"voice-book-keeper/backend/internal/evidence"
	"voice-book-keeper/backend/internal/gcs"
	"voice-book-keeper/backend/internal/pubsub"
	"voice-book-keeper/backend/internal/stt"
)

// Service handles audio.uploaded events and /health probes.
type Service struct {
	GCS         gcs.Store
	PubSub      pubsub.Client
	Audio       audio.Processor
	STT         stt.TimedProvider
	TopicPrefix string
	Now         func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now().UTC()
}

func (s *Service) topic(name string) string { return s.TopicPrefix + name }

// HandleAudioUploaded processes one audio.uploaded Pub/Sub message.
func (s *Service) HandleAudioUploaded(ctx context.Context, m pubsub.Message) error {
	ev, err := events.Decode[events.AudioUploaded](m.Data)
	if err != nil {
		return fmt.Errorf("voice-service: decode audio.uploaded: %w", err)
	}

	rc, err := s.GCS.Open(ctx, ev.Object)
	if err != nil {
		return fmt.Errorf("voice-service: open %s: %w", ev.Object, err)
	}
	raw, rerr := io.ReadAll(io.LimitReader(rc, 64<<20))
	_ = rc.Close()
	if rerr != nil {
		return fmt.Errorf("voice-service: read %s: %w", ev.Object, rerr)
	}

	wav, err := s.Audio.DecodeTo16kMonoWAV(ctx, raw, ev.Codec)
	if errors.Is(err, audio.ErrCorruptAudio) {
		return s.quarantineCorrupt(ctx, ev, raw, m.Data)
	}
	if err != nil {
		return fmt.Errorf("voice-service: decode audio: %w", err)
	}

	joinedWAV, timeMap, segs, err := s.Audio.DetectAndJoin(wav)
	if err != nil {
		if errors.Is(err, audio.ErrCorruptAudio) {
			return s.quarantineCorrupt(ctx, ev, raw, m.Data)
		}
		return err
	}

	sessionID := "sess-" + ev.ChunkID
	rawObj := fmt.Sprintf("transcripts/raw/%s/%s/%s.json", ev.ShopID, ev.ShopDate, ev.ChunkID)

	ct := evidence.CleanTranscript{
		SessionID: sessionID,
		ChunkID:   ev.ChunkID,
		ShopID:    ev.ShopID,
		ShopDate:  ev.ShopDate,
		Language:  "unknown",
		StartedAt: ev.StartedAt,
		Lines:     []evidence.CleanLine{},
	}

	// No speech detected -> write empty transcript and skip Gemini entirely.
	geminiCalls := 0
	if len(segs) > 0 && len(joinedWAV) > 0 {
		geminiCalls++
		res, err := s.STT.TranscribeTimed(ctx, joinedWAV, "audio/wav", "")
		if err != nil {
			return fmt.Errorf("voice-service: transcribe chunk %s: %w", ev.ChunkID, err)
		}
		ct.Language = normalizeLang(res.Language)
		for _, l := range res.Lines {
			origStart := timeMap.ToOriginal(l.StartSec)
			origEnd := timeMap.ToOriginal(l.EndSec)
			if origEnd < origStart {
				origEnd = origStart
			}
			ct.Lines = append(ct.Lines, evidence.CleanLine{
				ID:       l.ID,
				Speaker:  l.Speaker,
				Role:     l.Role,
				Text:     l.Text,
				StartSec: origStart,
				EndSec:   origEnd,
			})
		}
	}

	outBytes, err := json.Marshal(ct)
	if err != nil {
		return err
	}
	if err := s.GCS.Put(ctx, rawObj, "application/json", outBytes); err != nil {
		return fmt.Errorf("voice-service: write raw transcript: %w", err)
	}

	ready := events.TranscriptReady{
		Envelope: events.Envelope{
			SchemaVersion: events.SchemaVersion,
			MessageID:     "tr-" + ev.ChunkID,
			ShopID:        ev.ShopID,
			OccurredAt:    s.now(),
		},
		ChunkID:   ev.ChunkID,
		SessionID: sessionID,
		RawObject: rawObj,
		LineCount: len(ct.Lines),
		Language:  ct.Language,
	}
	payload, err := events.Encode(ready)
	if err != nil {
		return err
	}
	if _, err := s.PubSub.Publish(ctx, s.topic(events.TopicTranscriptReady), payload, nil); err != nil {
		return fmt.Errorf("voice-service: publish transcript.ready: %w", err)
	}
	log.Printf("voice transcription completed chunk_id=%s gemini_calls=%d", ev.ChunkID, geminiCalls)
	return nil
}

// quarantineCorrupt copies undecodable audio to quarantine/<shop>/<date>/<chunk> and sends the
// message straight to dlq.voice with PERMANENT/CORRUPT so it does not retry 5 times (ADR-016 §5).
func (s *Service) quarantineCorrupt(ctx context.Context, ev events.AudioUploaded, raw, origEvent []byte) error {
	qObj := fmt.Sprintf("quarantine/%s/%s/%s", ev.ShopID, ev.ShopDate, ev.ChunkID)
	if err := s.GCS.Put(ctx, qObj, ev.Codec, raw); err != nil {
		return fmt.Errorf("voice-service: write quarantine object: %w", err)
	}
	dlqTopic := s.topic(events.DLQTopic(events.SubVoice))
	if _, err := s.PubSub.Publish(ctx, dlqTopic, origEvent, map[string]string{
		"error_class": "PERMANENT",
		"error_code":  "CORRUPT",
		"CloudPubSubDeadLetterSourceSubscription":  s.topic(events.SubVoice),
		"CloudPubSubDeadLetterSourceDeliveryCount": "1",
	}); err != nil {
		return fmt.Errorf("voice-service: publish corrupt to dlq: %w", err)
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

func normalizeLang(lang string) string {
	lang = strings.TrimSpace(lang)
	if lang == "" {
		return "unknown"
	}
	return lang
}
