package events

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var at = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

func env(shop string) Envelope {
	return Envelope{SchemaVersion: 1, MessageID: "m-1", ShopID: shop, OccurredAt: at}
}

func validEvents() map[string]any {
	return map[string]any{
		TopicAudioUploaded: AudioUploaded{Envelope: env("shop-a"), ChunkID: "c1", DeviceID: "d1",
			Object: "audio/raw/shop-a/2026-12-06/c1.mp3", Codec: "audio/mpeg", StartedAt: at, ShopDate: "2026-12-06"},
		TopicTranscriptReady: TranscriptReady{Envelope: env("shop-a"), ChunkID: "c1", SessionID: "s1",
			RawObject: "transcripts/raw/shop-a/2026-12-06/c1.json", LineCount: 0, Language: "hi-IN"},
		TopicTranscriptCleaned: TranscriptCleaned{Envelope: env("shop-a"), ChunkID: "c1",
			CleanObject: "transcripts/clean/shop-a/2026-12-06/c1.json", RedactedLines: 2, Labeler: LabelerDecisions},
		TopicDayClose: DayClose{Envelope: env("shop-a"), Kind: DayCloseOwner, Date: "2026-12-06", RunID: "run-1"},
		TopicDayReady: DayReady{Envelope: env("shop-a"), Date: "2026-12-06", RunID: "run-1",
			CleanObjects: []string{"transcripts/clean/shop-a/2026-12-06/c1.json"}},
		TopicAnalysisReady: AnalysisReady{Envelope: env("shop-a"), Date: "2026-12-06", RunID: "run-1",
			AnalysisObject: "analysis/shop-a/2026-12-06/run-1.json", Models: map[string]string{"text": "gemini-3.5-flash"}},
	}
}

func TestValidate_AcceptsEveryValidEvent_AndRoundTrips(t *testing.T) {
	for topic, ev := range validEvents() {
		data, err := Encode(ev)
		if err != nil {
			t.Fatalf("%s: %v", topic, err)
		}
		got, err := DecodeFor(StagingPrefix+topic, data)
		if err != nil {
			t.Fatalf("%s decode: %v", topic, err)
		}
		if _, err := Encode(got); err != nil {
			t.Fatalf("%s re-encode: %v", topic, err)
		}
	}
}

func TestValidate_ScheduledDayCloseIsForAllShops(t *testing.T) {
	ok := DayClose{Envelope: env(AllShops), Kind: DayCloseScheduled}
	if err := Validate(ok); err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string]DayClose{
		"owner close for all shops":  {Envelope: env(AllShops), Kind: DayCloseOwner, Date: "2026-12-06", RunID: "r"},
		"scheduled close for a shop": {Envelope: env("shop-a"), Kind: DayCloseScheduled},
		"owner close without run":    {Envelope: env("shop-a"), Kind: DayCloseOwner, Date: "2026-12-06"},
		"unknown kind":               {Envelope: env("shop-a"), Kind: "manual", Date: "2026-12-06", RunID: "r"},
	} {
		if err := Validate(bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
}

func TestValidate_RefusesObjectsOfAnotherShop(t *testing.T) {
	ev := validEvents()[TopicAudioUploaded].(AudioUploaded)
	for _, obj := range []string{
		"audio/raw/shop-b/2026-12-06/c1.mp3", // another shop
		"audio/raw/shop-a/../shop-b/c1.mp3",  // path escape
		"gs://bucket/audio/raw/shop-a/c1.mp3",
		"secrets/shop-a/x",
	} {
		ev.Object = obj
		if err := Validate(ev); !errors.Is(err, ErrInvalid) {
			t.Errorf("object %q: want ErrInvalid, got %v", obj, err)
		}
	}
}

func TestDecode_RefusesUnknownFields_SoContentCannotSlipIn(t *testing.T) {
	data, _ := Encode(validEvents()[TopicTranscriptReady])
	withText := strings.Replace(string(data), `"line_count"`, `"text":"गुप्ता जी का 50","line_count"`, 1)
	if _, err := Decode[TranscriptReady]([]byte(withText)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("want ErrInvalid for an extra text field, got %v", err)
	}
}

func TestValidate_RefusesWrongVersionAndMissingEnvelope(t *testing.T) {
	ev := validEvents()[TopicDayReady].(DayReady)
	ev.SchemaVersion = 2
	if err := Validate(ev); !errors.Is(err, ErrInvalid) {
		t.Fatal("schema_version 2 accepted")
	}
	ev = validEvents()[TopicDayReady].(DayReady)
	ev.OccurredAt = time.Time{}
	if err := Validate(ev); !errors.Is(err, ErrInvalid) {
		t.Fatal("zero occurred_at accepted")
	}
	ev = validEvents()[TopicDayReady].(DayReady)
	ev.CleanObjects = nil
	if err := Validate(ev); !errors.Is(err, ErrInvalid) {
		t.Fatal("empty clean_objects accepted")
	}
}

func TestValidate_FieldRules(t *testing.T) {
	up := validEvents()[TopicAudioUploaded].(AudioUploaded)
	up.Codec = "video/mp4"
	if Validate(up) == nil {
		t.Error("video codec accepted")
	}
	tc := validEvents()[TopicTranscriptCleaned].(TranscriptCleaned)
	tc.Labeler = "gpt"
	if Validate(tc) == nil {
		t.Error("unknown labeler accepted")
	}
	ar := validEvents()[TopicAnalysisReady].(AnalysisReady)
	ar.Models = map[string]string{"text": "Gemini 3.5 Flash!"}
	if Validate(ar) == nil {
		t.Error("bad model value accepted")
	}
	if _, err := DecodeFor("audio.deleted", []byte(`{}`)); !errors.Is(err, ErrInvalid) {
		t.Error("unknown topic accepted")
	}
	if Validate(struct{}{}) == nil {
		t.Error("unknown type accepted")
	}
}

func TestSubscriptions_CoverEveryTopic(t *testing.T) {
	seen := map[string]bool{}
	for _, topics := range Subscriptions() {
		for _, tp := range topics {
			seen[tp] = true
		}
	}
	for _, tp := range Topics() {
		if !seen[tp] {
			t.Errorf("topic %s has no consumer", tp)
		}
	}
	if DLQTopic(SubVoice) != "dlq.voice" {
		t.Error("DLQ name")
	}
}
