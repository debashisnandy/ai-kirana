package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"voice-book-keeper/backend/internal/events"
	"voice-book-keeper/backend/internal/pubsub"
)

func TestDefaultRoutes_AllSevenAndStagingPrefix(t *testing.T) {
	prod := DefaultRoutes("", nil)
	if len(prod) != 7 {
		t.Fatalf("want 7 prod DLQ routes, got %d", len(prod))
	}
	stg := DefaultRoutes(events.StagingPrefix, nil)
	if stg[0].Subscription != "stg-dlq-voice" || stg[0].SourceTopic != "stg-audio.uploaded" {
		t.Fatalf("staging route[0] = %+v", stg[0])
	}
	override := DefaultRoutes("", func(k string) string {
		if k == "DLQ_VOICE_SUBSCRIPTION" {
			return "custom-dlq-voice"
		}
		return ""
	})
	if override[0].Subscription != "custom-dlq-voice" {
		t.Fatalf("override = %+v", override[0])
	}
}

func TestParseFailure_ValidAndPoison(t *testing.T) {
	rt := DefaultRoutes("", nil)[0] // voice
	payload, err := events.Encode(events.AudioUploaded{
		Envelope:  events.Envelope{SchemaVersion: 1, MessageID: "m-1", ShopID: "shop-1", OccurredAt: time.Now().UTC()},
		ChunkID:   "ch-1",
		DeviceID:  "dev-1",
		Object:    "audio/raw/shop-1/2026-12-06/ch-1.mp3",
		Codec:     "audio/mpeg",
		StartedAt: time.Now().UTC(),
		ShopDate:  "2026-12-06",
	})
	if err != nil {
		t.Fatal(err)
	}

	pf := ParseFailure(rt, pubsub.Message{
		ID:              "ps-1",
		Data:            payload,
		DeliveryAttempt: 5,
		Attributes: map[string]string{
			"error_class": "TEMPORARY",
			"error_code":  "GEMINI_503",
			"CloudPubSubDeadLetterSourceDeliveryCount": "5",
		},
	})
	if !pf.ValidEvent || pf.ShopID != "shop-1" || pf.ChunkID != "ch-1" || pf.ErrorClass != "TEMPORARY" || pf.ErrorCode != "GEMINI_503" || pf.Attempts != 5 {
		t.Fatalf("valid parse = %+v", pf)
	}

	// Poison / malformed JSON -> PERMANENT + SCHEMA, ValidEvent=false.
	poison := ParseFailure(rt, pubsub.Message{
		ID:              "ps-2",
		Data:            []byte(`{not-valid-json`),
		DeliveryAttempt: 5,
	})
	if poison.ValidEvent || poison.ErrorClass != "PERMANENT" || poison.ErrorCode != "SCHEMA" {
		t.Fatalf("poison parse = %+v", poison)
	}
}

func TestHTTPHandler_Health(t *testing.T) {
	h := (&Handler{}).HTTPHandler()
	for _, p := range []string{"/health", "/healthz"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d", p, rec.Code)
		}
	}
}
