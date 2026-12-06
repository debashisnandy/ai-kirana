package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"voice-book-keeper/backend/internal/evidence"
	"voice-book-keeper/backend/internal/gcs"
)

type fakeSigner struct{ email string }

func (f fakeSigner) Email() string { return f.email }
func (f fakeSigner) SignBlob(_ context.Context, _ []byte) ([]byte, error) {
	return []byte{0x0a, 0x1b, 0x2c, 0x3d}, nil
}

func TestParseRegisterInput(t *testing.T) {
	valid, err := ParseRegisterInput(map[string]any{
		"shopName":          "  Sharma Kirana  ",
		"ownerName":         "Ramesh Sharma",
		"preferredLanguage": "hi-IN",
	})
	if err != nil {
		t.Fatalf("valid input rejected: %v", err)
	}
	if valid.ShopName != "Sharma Kirana" || valid.Timezone != DefaultTimezone {
		t.Fatalf("unexpected parsed input: %+v", valid)
	}

	cases := []map[string]any{
		nil,
		{"shopName": "", "ownerName": "A", "preferredLanguage": "hi-IN"},
		{"shopName": "A\nB", "ownerName": "A", "preferredLanguage": "hi-IN"},
		{"shopName": "A", "ownerName": "B", "preferredLanguage": "fr-FR"},
		{"shopName": "A", "ownerName": "B", "preferredLanguage": "bn-IN", "timezone": "Not/A_Zone"},
		{"shopName": "A", "ownerName": "B", "preferredLanguage": "en-IN", "timezone": "Local"},
	}
	for i, tc := range cases {
		if _, err := ParseRegisterInput(tc); err == nil {
			t.Errorf("case %d (%+v): expected error", i, tc)
		}
	}
}

func TestGraphQLParser_V3AndV4Operations(t *testing.T) {
	cases := []struct {
		query string
		want  string
	}{
		{`# comment mentioning login
		  query($shopId: ID!) { customers(shopId: $shopId) { id name labels totalDue } }`, "customers"},
		{`mutation($shopId: ID!) { approveAllClear(shopId: $shopId) }`, "approveAllClear"},
		{`mutation($entryId: ID!, $customerId: ID!) { selectCustomer(entryId: $entryId, customerId: $customerId) { id } }`, "selectCustomer"},
		{`mutation($shopId: ID!, $name: String!, $label: String) { addCustomer(shopId: $shopId, name: $name, label: $label) { id } }`, "addCustomer"},
		{`mutation($customerId: ID!, $label: String!) { addCustomerLabel(customerId: $customerId, label: $label) { id } }`, "addCustomerLabel"},
		{`query($shopId: ID!, $from: Date!, $to: Date!) { heatmap(shopId: $shopId, from: $from, to: $to) { item } }`, "heatmap"},
		{`query($shopId: ID!, $from: Date!, $to: Date!) { dailySummaries(shopId: $shopId, from: $from, to: $to) { date } }`, "dailySummaries"},
		{`query { me { id email shopId role } }`, "me"},
		{`mutation { registerShop(idToken: "tok", input: { shopName: "Shop", ownerName: "Owner", preferredLanguage: "bn-IN" }) { token } }`, "registerShop"},
	}
	for _, tc := range cases {
		if got := RootField(tc.query); got != tc.want {
			t.Errorf("RootField(%q) = %q, want %q", tc.query, got, tc.want)
		}
	}

	// Verify nested input parsing and variable resolution.
	args := ParseArgs(`mutation($tok: String!) { registerShop(idToken: $tok, input: { shopName: "Demo", ownerName: "Owner", preferredLanguage: "hi-IN" }) { token } }`,
		"registerShop", map[string]any{"tok": "id-tok-1"})
	if args["idToken"] != "id-tok-1" {
		t.Fatalf("idToken = %v", args["idToken"])
	}
	inp, _ := args["input"].(map[string]any)
	if inp == nil || inp["shopName"] != "Demo" || inp["preferredLanguage"] != "hi-IN" {
		t.Fatalf("input = %+v", args["input"])
	}

	// Every non-public mutation must be in mutationFields so agent is blocked.
	for _, mut := range []string{"approveAllClear", "selectCustomer", "addCustomer", "addCustomerLabel", "triggerProcessing", "sendChatMessage", "registerDevice"} {
		if !mutationFields[mut] {
			t.Errorf("mutation %q missing from mutationFields", mut)
		}
	}
}

func TestAudioHeaderValidation(t *testing.T) {
	valid := []struct {
		codec string
		bytes []byte
	}{
		{"audio/wav", append([]byte("RIFF\x24\x00\x00\x00WAVEfmt "), make([]byte, 20)...)},
		{"audio/mpeg", []byte{0xFF, 0xFB, 0x90, 0xC4, 0x00, 0x00}},
		{"audio/mpeg", []byte("ID3\x03\x00\x00\x00\x00\x00\x00")},
		{"audio/mp4", []byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'M', '4', 'A', ' '}},
		{"audio/aac", []byte{0xFF, 0xF1, 0x50, 0x80, 0x00, 0x00}},
		{"audio/webm", []byte{0x1A, 0x45, 0xDF, 0xA3, 0x9F, 0x42}},
		{"audio/ogg", []byte("OggS\x00\x02\x00\x00")},
		{"audio/flac", []byte("fLaC\x00\x00\x00\x22")},
	}
	for _, tc := range valid {
		if !hasValidAudioHeader(tc.bytes, tc.codec) {
			t.Errorf("valid %s header rejected", tc.codec)
		}
	}
	for _, codec := range []string{"audio/wav", "audio/mpeg", "audio/mp4", "audio/webm", "audio/ogg", "audio/flac"} {
		if hasValidAudioHeader([]byte("this is plain text, not audio"), codec) {
			t.Errorf("plain text accepted as %s", codec)
		}
		if hasValidAudioHeader([]byte{0x01, 0x02}, codec) {
			t.Errorf("tiny bytes accepted as %s", codec)
		}
	}
}

func TestSignEvidenceAudio_EnforcesShopAndNonRedactedLines(t *testing.T) {
	ctx := context.Background()
	st := gcs.NewFake()
	cleanObj := "transcripts/clean/shop-a/2026-12-05/ch-1.json"
	audioObj := "audio/clean/shop-a/2026-12-05/ch-1.wav"
	ct := evidence.CleanTranscript{
		SessionID: "sess-1", ChunkID: "ch-1", ShopID: "shop-a", ShopDate: "2026-12-05",
		Lines: []evidence.CleanLine{
			{ID: "L0001", Text: "Ramesh 500", Label: "BUSINESS"},
			{ID: "L0002", Text: "Hello", Label: "NOT_SURE"},
			{ID: "L0003", Text: "[personal, removed]", Label: "NOT_BUSINESS", Redacted: true},
		},
	}
	ctBytes, _ := json.Marshal(ct)
	_ = st.Put(ctx, cleanObj, "application/json", ctBytes)
	_ = st.Put(ctx, audioObj, "audio/wav", []byte("RIFF\x24\x00\x00\x00WAVEfmt "))

	svc := &Service{
		GCS:         st,
		Signer:      fakeSigner{email: "galla-gw@proj.iam.gserviceaccount.com"},
		Bucket:      "galla-data",
		AudioURLTTL: 10 * time.Minute,
		Now:         func() time.Time { return time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC) },
	}
	rawPath := "audio/raw/shop-a/2026-12-05/ch-1.mp3"
	cache := map[string]*evidence.CleanTranscript{}

	// BUSINESS + NOT_SURE lines for own shop -> signed 10-minute GET URL.
	got := svc.signEvidenceAudio(ctx, "shop-a", &cleanObj, &rawPath, []string{"L0001", "L0002"}, cache)
	u, ok := got.(string)
	if !ok || !strings.Contains(u, "X-Goog-Expires=600") || !strings.Contains(u, "X-Goog-Signature=") || !strings.Contains(u, audioObj) {
		t.Fatalf("expected 10-min signed audio URL for clean wav, got %v", got)
	}

	// Redacted / NOT_BUSINESS line -> MUST return nil!
	if got := svc.signEvidenceAudio(ctx, "shop-a", &cleanObj, &rawPath, []string{"L0001", "L0003"}, cache); got != nil {
		t.Fatalf("redacted line must not get audioUrl, got %v", got)
	}

	// Different shop requesting shop-a's transcript -> MUST return nil!
	if got := svc.signEvidenceAudio(ctx, "shop-b", &cleanObj, &rawPath, []string{"L0001"}, cache); got != nil {
		t.Fatalf("cross-shop audioUrl must be nil, got %v", got)
	}

	// Empty label -> MUST return nil (strict BUSINESS or NOT_SURE only).
	unlabelledObj := "transcripts/clean/shop-a/2026-12-05/ch-2.json"
	unlabelledCT, _ := json.Marshal(evidence.CleanTranscript{
		SessionID: "sess-2", ChunkID: "ch-2", ShopID: "shop-a", ShopDate: "2026-12-05",
		Lines: []evidence.CleanLine{{ID: "L0001", Text: "unlabelled"}},
	})
	_ = st.Put(ctx, unlabelledObj, "application/json", unlabelledCT)
	if got := svc.signEvidenceAudio(ctx, "shop-a", &unlabelledObj, &rawPath, []string{"L0001"}, map[string]*evidence.CleanTranscript{}); got != nil {
		t.Fatalf("unlabelled line must not get audioUrl, got %v", got)
	}

	// If clean audio WAV is missing AND chunk has any redacted line, NEVER fall back to unredacted audio/raw!
	_ = st.Delete(ctx, audioObj)
	if got := svc.signEvidenceAudio(ctx, "shop-a", &cleanObj, &rawPath, []string{"L0001"}, map[string]*evidence.CleanTranscript{}); got != nil {
		t.Fatalf("must not fall back to unredacted audio/raw when chunk contains redacted line, got %v", got)
	}
}

func TestHealthAndCORS(t *testing.T) {
	svc := &Service{GeminiBackend: "google", DecisionsMode: "fallback"}
	h := svc.Routes()

	// OPTIONS preflight
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodOptions, "/health", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("OPTIONS /health = %d, want 204", rec.Code)
	}

	// GET /health
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /health = %d", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"status", "mock", "gemini", "decisions", "db", "pubsub"} {
		if _, ok := body[k]; !ok {
			t.Errorf("/health missing field %q: %+v", k, body)
		}
	}
	if body["status"] != "ok" || body["mock"] != false {
		t.Fatalf("unexpected /health: %+v", body)
	}
}
