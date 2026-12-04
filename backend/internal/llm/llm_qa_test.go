package llm_test

// QA gate P1 (qa/p1/test-plan.md v2): evidence check through the real Gemini provider
// (ADR-021, §11.2 rule 4). External package to share the client setup with other tests.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/gemini"
	"voice-book-keeper/backend/internal/llm"
	"voice-book-keeper/backend/internal/stt"
)

// P1-PIPE-N11: an excerpt not in the transcript is dropped; one with a "[B/shopkeeper] " tag is
// kept; one with extra inner spaces is kept.
func TestQA_LLM_EvidenceCheckThroughProvider(t *testing.T) {
	lines := []stt.Line{
		{Speaker: "A", Role: "CUSTOMER", Text: "भैया, पाँच किलो आटा देना।"},
		{Speaker: "B", Role: "SHOPKEEPER", Text: "सुरेश भाई, 300 रुपये खाते में लिख दिए।"},
	}
	transcript := stt.RenderLines(lines)
	mk := func(ex string) llm.Khata {
		a := 300.0
		return llm.Khata{CustomerName: "Suresh", Type: "CREDIT", Items: []llm.KhataItem{{Name: "atta"}}, Amount: &a, Excerpt: ex, Confidence: 0.9}
	}
	answer := llm.Extraction{Khata: []llm.Khata{
		mk("रमेश जी, 500 रुपये लिख दिए।"),                           // not in transcript
		mk("[B/shopkeeper] सुरेश भाई, 300 रुपये खाते में लिख दिए।"), // tagged
		mk("सुरेश  भाई,   300 रुपये खाते में लिख दिए।"),             // extra inner spaces
	}}
	text, _ := json.Marshal(answer)
	body, _ := json.Marshal(map[string]any{"candidates": []any{map[string]any{
		"content": map[string]any{"role": "model", "parts": []any{map[string]any{"text": string(text)}}}, "finishReason": "STOP"}}})
	calls := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}))
	defer ts.Close()
	c := gemini.New(config.Gemini{Project: "p", Location: "asia-south1", Endpoint: ts.URL, StaticToken: "t", TextModel: "m"})
	ex, err := llm.Gemini{C: c}.Extract(context.Background(), transcript, "hi-IN")
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || len(ex.Khata) != 2 {
		t.Fatalf("calls=%d kept=%d, want 1 call and 2 kept: %+v", calls, len(ex.Khata), ex.Khata)
	}
	for _, k := range ex.Khata {
		if strings.Contains(k.Excerpt, "रमेश") {
			t.Errorf("excerpt not in the transcript was kept: %q", k.Excerpt)
		}
	}
}
