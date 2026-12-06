package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"voice-book-keeper/backend/internal/audio"
	"voice-book-keeper/backend/internal/events"
	"voice-book-keeper/backend/internal/evidence"
	"voice-book-keeper/backend/internal/gcs"
	"voice-book-keeper/backend/internal/pubsub"
	"voice-book-keeper/backend/internal/stt"
)

type fakeSTT struct {
	calls int
	res   stt.TimedResult
	err   error
}

func (f *fakeSTT) TranscribeTimed(_ context.Context, _ []byte, _, _ string) (stt.TimedResult, error) {
	f.calls++
	return f.res, f.err
}

type failRunner struct{}

func (failRunner) Run(context.Context, string, ...string) ([]byte, error) {
	return nil, errors.New("bad audio")
}

func synthToneWAV(parts []struct{ dur, amp float64 }) []byte {
	var samples []int16
	for _, p := range parts {
		n := int(math.Round(p.dur * audio.SampleRate))
		for i := 0; i < n; i++ {
			v := p.amp * math.Sin(2*math.Pi*440*float64(i)/audio.SampleRate)
			samples = append(samples, int16(v*32767))
		}
	}
	return audio.WriteWAV16kMono(samples, audio.SampleRate)
}

func audioUploadedMsg(t *testing.T, obj, codec string) pubsub.Message {
	t.Helper()
	b, err := events.Encode(events.AudioUploaded{
		Envelope:  events.Envelope{SchemaVersion: 1, MessageID: "m-1", ShopID: "shop-1", OccurredAt: time.Now().UTC()},
		ChunkID:   "ch-1",
		DeviceID:  "dev-1",
		Object:    obj,
		Codec:     codec,
		StartedAt: time.Date(2026, 12, 6, 4, 30, 0, 0, time.UTC),
		ShopDate:  "2026-12-06",
	})
	if err != nil {
		t.Fatal(err)
	}
	return pubsub.Message{ID: "1", Data: b}
}

func TestHandleAudioUploaded_SilenceSkipsGemini(t *testing.T) {
	st := gcs.NewFake()
	ps := pubsub.NewFake()
	ps.Subscribe("transcript", events.TopicTranscriptReady, "", 5)

	obj := "audio/raw/shop-1/2026-12-06/ch-1.wav"
	_ = st.Put(context.Background(), obj, "audio/wav", synthToneWAV([]struct{ dur, amp float64 }{{2.0, 0.0}}))

	fstt := &fakeSTT{}
	svc := &Service{GCS: st, PubSub: ps, Audio: audio.Processor{}, STT: fstt}

	if err := svc.HandleAudioUploaded(context.Background(), audioUploadedMsg(t, obj, "audio/wav")); err != nil {
		t.Fatal(err)
	}
	if fstt.calls != 0 {
		t.Fatalf("expected 0 Gemini calls on silence, got %d", fstt.calls)
	}
	msgs, _ := ps.Pull(context.Background(), "transcript", 5)
	if len(msgs) != 1 {
		t.Fatalf("expected 1 transcript.ready message, got %d", len(msgs))
	}
	ev, err := events.Decode[events.TranscriptReady](msgs[0].Data)
	if err != nil || ev.LineCount != 0 {
		t.Fatalf("transcript.ready = %+v err=%v", ev, err)
	}
}

func TestHandleAudioUploaded_SpeechMapsOriginalTime(t *testing.T) {
	st := gcs.NewFake()
	ps := pubsub.NewFake()
	ps.Subscribe("transcript", events.TopicTranscriptReady, "", 5)

	// 2.0s leading silence, then 1.5s tone [2.0..3.5]
	obj := "audio/raw/shop-1/2026-12-06/ch-1.wav"
	_ = st.Put(context.Background(), obj, "audio/wav", synthToneWAV([]struct{ dur, amp float64 }{{2.0, 0.0}, {1.5, 0.4}}))

	fstt := &fakeSTT{res: stt.TimedResult{
		Language: "hi-IN",
		Lines: []stt.TimedLine{
			{ID: "L0001", Speaker: "A", Role: "shopkeeper", Text: "गुप्ता जी के 300 रुपये बाकी", StartSec: 0.2, EndSec: 1.2},
		},
	}}
	svc := &Service{GCS: st, PubSub: ps, Audio: audio.Processor{}, STT: fstt}

	if err := svc.HandleAudioUploaded(context.Background(), audioUploadedMsg(t, obj, "audio/wav")); err != nil {
		t.Fatal(err)
	}
	if fstt.calls != 1 {
		t.Fatalf("expected 1 Gemini call, got %d", fstt.calls)
	}
	msgs, _ := ps.Pull(context.Background(), "transcript", 5)
	ev, err := events.Decode[events.TranscriptReady](msgs[0].Data)
	if err != nil || ev.LineCount != 1 || ev.Language != "hi-IN" {
		t.Fatalf("transcript.ready = %+v err=%v", ev, err)
	}
	rc, err := st.Open(context.Background(), ev.RawObject)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(rc)
	var ct evidence.CleanTranscript
	if err := json.Unmarshal(b, &ct); err != nil || len(ct.Lines) != 1 {
		t.Fatalf("raw transcript = %s err=%v", string(b), err)
	}
	// Cleaned 0.2s must map back near ~2.1s in original chunk time (accounting for 2.0s silence + 0.1s VAD pad).
	if ct.Lines[0].StartSec < 1.9 || ct.Lines[0].StartSec > 2.4 {
		t.Fatalf("mapped StartSec = %.3f, want ~2.1s", ct.Lines[0].StartSec)
	}
}

func TestHandleAudioUploaded_CorruptQuarantinedAndSentToDLQ(t *testing.T) {
	st := gcs.NewFake()
	ps := pubsub.NewFake()
	ps.Subscribe("dlq-voice", events.DLQTopic(events.SubVoice), "", 5)

	obj := "audio/raw/shop-1/2026-12-06/ch-1.mp3"
	_ = st.Put(context.Background(), obj, "audio/mpeg", []byte("corrupt-junk"))

	fstt := &fakeSTT{}
	svc := &Service{GCS: st, PubSub: ps, Audio: audio.Processor{Runner: failRunner{}}, STT: fstt}

	if err := svc.HandleAudioUploaded(context.Background(), audioUploadedMsg(t, obj, "audio/mpeg")); err != nil {
		t.Fatalf("corrupt audio must ack after quarantine+DLQ, got %v", err)
	}
	if fstt.calls != 0 {
		t.Fatal("corrupt audio must not call Gemini")
	}
	if _, err := st.Stat(context.Background(), "quarantine/shop-1/2026-12-06/ch-1"); err != nil {
		t.Fatalf("quarantine object missing: %v", err)
	}
	msgs, _ := ps.Pull(context.Background(), "dlq-voice", 5)
	if len(msgs) != 1 || msgs[0].Attributes["error_code"] != "CORRUPT" || msgs[0].Attributes["error_class"] != "PERMANENT" {
		t.Fatalf("dlq message = %+v", msgs)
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
