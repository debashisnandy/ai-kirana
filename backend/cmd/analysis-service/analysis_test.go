package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"voice-book-keeper/backend/internal/config"
	contractv4 "voice-book-keeper/backend/internal/contract/v4"
	"voice-book-keeper/backend/internal/events"
	"voice-book-keeper/backend/internal/evidence"
	"voice-book-keeper/backend/internal/gcs"
	"voice-book-keeper/backend/internal/gemini"
	"voice-book-keeper/backend/internal/llm"
	"voice-book-keeper/backend/internal/pubsub"
)

type scriptedDoer struct {
	texts  []string
	bodies []map[string]any
}

func (d *scriptedDoer) Do(r *http.Request) (*http.Response, error) {
	b, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(b, &body)
	d.bodies = append(d.bodies, body)
	idx := len(d.bodies) - 1
	if idx >= len(d.texts) {
		idx = len(d.texts) - 1
	}
	resp, _ := json.Marshal(map[string]any{
		"candidates": []any{map[string]any{
			"content":      map[string]any{"parts": []any{map[string]any{"text": d.texts[idx]}}},
			"finishReason": "STOP",
		}},
	})
	return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(resp))}, nil
}

func newTestAnalyzer(texts ...string) (llm.Gemini, *scriptedDoer) {
	d := &scriptedDoer{texts: texts}
	c := gemini.New(
		config.Gemini{Project: "p", Location: "asia-south1", StaticToken: "tok", TextModel: "gemini-3.5-flash"},
		gemini.WithHTTP(d),
		gemini.WithSleeper(func(context.Context, time.Duration) error { return nil }),
	)
	return llm.Gemini{C: c}, d
}

func TestHandleDayReady_EndToEndAndContractSchema(t *testing.T) {
	ctx := context.Background()
	st := gcs.NewFake()
	ps := pubsub.NewFake()
	ps.Subscribe("record", events.TopicAnalysisReady, events.DLQTopic("record"), events.MaxDeliveryAttempts)

	ct1 := evidence.CleanTranscript{
		SessionID: "sess-1",
		ChunkID:   "ch-1",
		ShopID:    "shop-demo01",
		ShopDate:  "2026-12-05",
		Language:  "hi-IN",
		StartedAt: time.Date(2026, 12, 5, 4, 30, 0, 0, time.UTC),
		Lines: []evidence.CleanLine{
			{ID: "L0001", Speaker: "B", Role: "customer", Text: "सुरेश भाई का 300 रुपये खाते में लिख दो", StartSec: 1, EndSec: 4, Label: "BUSINESS"},
			{ID: "L0002", Speaker: "A", Role: "shopkeeper", Text: "ठीक है सुरेश जी 300 रुपये लिख दिए", StartSec: 4.5, EndSec: 7, Label: "BUSINESS"},
			{ID: "L0003", Speaker: "B", Role: "customer", Text: "[personal, removed]", StartSec: 8, EndSec: 10, Label: "NOT_BUSINESS", Redacted: true},
		},
	}
	ct2 := evidence.CleanTranscript{
		SessionID: "sess-2",
		ChunkID:   "ch-2",
		ShopID:    "shop-demo01",
		ShopDate:  "2026-12-05",
		Language:  "hi-IN",
		StartedAt: time.Date(2026, 12, 5, 6, 0, 0, 0, time.UTC),
		Lines: []evidence.CleanLine{
			{ID: "L0001", Speaker: "C", Role: "customer", Text: "Pepsodent नहीं है क्या?", StartSec: 1, EndSec: 3, Label: "BUSINESS"},
		},
	}
	obj1 := "transcripts/clean/shop-demo01/2026-12-05/ch-1.json"
	obj2 := "transcripts/clean/shop-demo01/2026-12-05/ch-2.json"
	b1, _ := json.Marshal(ct1)
	b2, _ := json.Marshal(ct2)
	_ = st.Put(ctx, obj1, "application/json", b1)
	_ = st.Put(ctx, obj2, "application/json", b2)

	extractJSON := `{
		"khata": [{
			"spokenName": "सुरेश",
			"spokenLabel": null,
			"type": "CREDIT",
			"items": [{"name": "atta", "quantity": "5kg"}],
			"amount": 300,
			"dueHint": null,
			"lineIds": ["L0001", "L0002"],
			"confirmingLineId": "L0002",
			"words": "ठीक है सुरेश जी 300 रुपये लिख दिए",
			"confidence": 0.92
		}],
		"demand": [{
			"itemName": "Pepsodent",
			"refused": true,
			"lineIds": ["L0003"],
			"words": "Pepsodent नहीं है क्या?",
			"confidence": 0.9
		}],
		"feedback": []
	}`
	summaryText := "आज ₹300 उधार का 1 प्रस्ताव और 1 आउट-ऑफ-स्टॉक मांग (अनुमान) मिली। कृपया जांच कर स्वीकृत करें।"

	az, doer := newTestAnalyzer(extractJSON, summaryText)
	svc := &Service{
		GCS:      st,
		PubSub:   ps,
		Analyzer: az,
		Now:      func() time.Time { return time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC) },
	}

	inEv := events.DayReady{
		Envelope: events.Envelope{
			SchemaVersion: events.SchemaVersion,
			MessageID:     "m-e06",
			ShopID:        "shop-demo01",
			OccurredAt:    time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC),
		},
		Date:         "2026-12-05",
		RunID:        "run-0001",
		CleanObjects: []string{obj1, obj2},
	}
	inData, err := events.Encode(inEv)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.HandleDayReady(ctx, pubsub.Message{ID: "m-e06", Data: inData}); err != nil {
		t.Fatalf("HandleDayReady: %v", err)
	}
	if len(doer.bodies) != 2 {
		t.Fatalf("expected 2 Gemini calls (extract + summary), got %d", len(doer.bodies))
	}

	// Verify redacted line was never sent to the model.
	req0, _ := json.Marshal(doer.bodies[0])
	if strings.Contains(string(req0), "[personal, removed]") {
		t.Fatal("redacted line was sent to extraction model")
	}

	// Verify published analysis.ready passes events.Decode and the frozen v4 JSON Schema.
	msgs, err := ps.Pull(ctx, "record", 10)
	if err != nil || len(msgs) != 1 {
		t.Fatalf("expected 1 analysis.ready message, got %d err=%v", len(msgs), err)
	}
	if problems := contractv4.Validate("events/analysis.ready.json", msgs[0].Data); len(problems) > 0 {
		t.Fatalf("analysis.ready schema violations: %v", problems)
	}
	outEv, err := events.Decode[events.AnalysisReady](msgs[0].Data)
	if err != nil {
		t.Fatalf("decode analysis.ready: %v", err)
	}
	wantObj := "analysis/shop-demo01/2026-12-05/run-0001.json"
	if outEv.AnalysisObject != wantObj || outEv.Models["text"] != "gemini-3.5-flash" {
		t.Fatalf("unexpected analysis.ready: %+v", outEv)
	}

	// Verify written analysis object matches record-service expectations and evidence.CheckLines.
	rc, err := st.Open(ctx, wantObj)
	if err != nil {
		t.Fatalf("open analysis object: %v", err)
	}
	defer rc.Close()
	rawDoc, _ := io.ReadAll(rc)
	var doc AnalysisDocument
	if err := json.Unmarshal(rawDoc, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Khata) != 1 || len(doc.Demand) != 1 || doc.SummaryText != summaryText {
		t.Fatalf("unexpected analysis doc: %+v", doc)
	}
	if doc.Khata[0].LineIDs[0] != "ch-1:L0001" || doc.Khata[0].ConfirmingLineID != "L0002" {
		t.Fatalf("unexpected khata line ids: %+v", doc.Khata[0])
	}
	if doc.Demand[0].LineIDs[0] != "ch-2:L0001" {
		t.Fatalf("unexpected demand line ids: %+v", doc.Demand[0])
	}
	idx, err := evidence.BuildLineIndex([]evidence.CleanTranscript{ct1, ct2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := evidence.CheckLines(idx, doc.Khata[0].LineIDs, doc.Khata[0].Words); err != nil {
		t.Fatalf("khata failed evidence.CheckLines: %v", err)
	}
	if !evidence.HasConfirmingLine(idx, doc.Khata[0].ConfirmingLineID) {
		t.Fatal("khata confirming line failed HasConfirmingLine")
	}
	if _, err := evidence.CheckLines(idx, doc.Demand[0].LineIDs, doc.Demand[0].Words); err != nil {
		t.Fatalf("demand failed evidence.CheckLines: %v", err)
	}
}

func TestHandleDayReady_AllRedactedMakesZeroModelCalls(t *testing.T) {
	ctx := context.Background()
	st := gcs.NewFake()
	ps := pubsub.NewFake()
	ps.Subscribe("record", events.TopicAnalysisReady, events.DLQTopic("record"), events.MaxDeliveryAttempts)

	ct := evidence.CleanTranscript{
		SessionID: "sess-1", ChunkID: "ch-1", ShopID: "shop-demo01", ShopDate: "2026-12-05", Language: "hi-IN",
		Lines: []evidence.CleanLine{{ID: "L0001", Text: "[personal, removed]", Label: "NOT_BUSINESS", Redacted: true}},
	}
	obj := "transcripts/clean/shop-demo01/2026-12-05/ch-1.json"
	b, _ := json.Marshal(ct)
	_ = st.Put(ctx, obj, "application/json", b)

	az, doer := newTestAnalyzer("should-not-run")
	svc := &Service{GCS: st, PubSub: ps, Analyzer: az}

	inData, _ := events.Encode(events.DayReady{
		Envelope:     events.Envelope{SchemaVersion: 1, MessageID: "m-empty", ShopID: "shop-demo01", OccurredAt: time.Now().UTC()},
		Date:         "2026-12-05",
		RunID:        "run-empty",
		CleanObjects: []string{obj},
	})
	if err := svc.HandleDayReady(ctx, pubsub.Message{Data: inData}); err != nil {
		t.Fatal(err)
	}
	if len(doer.bodies) != 0 {
		t.Fatalf("expected 0 model calls on all-redacted day, got %d", len(doer.bodies))
	}
	msgs, _ := ps.Pull(ctx, "record", 5)
	if len(msgs) != 1 {
		t.Fatalf("expected analysis.ready published even on empty day, got %d", len(msgs))
	}
}

func TestHTTP_HealthAndAuth(t *testing.T) {
	az, _ := newTestAnalyzer("ok")
	svc := &Service{Analyzer: az, InternalToken: strings.Repeat("t", 32)}
	h := svc.Handler()

	// Health requires no token.
	for _, path := range []string{"/health", "/healthz"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200", path, rec.Code)
		}
	}

	// Internal endpoints reject missing/wrong token.
	for _, path := range []string{"/internal/v1/chat", "/internal/v1/report-text"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`)))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("POST %s without token = %d, want 401", path, rec.Code)
		}
	}
}

func TestHTTP_Chat_NoDataRefusalWithoutModelCall(t *testing.T) {
	az, doer := newTestAnalyzer("should-not-be-called")
	tok := strings.Repeat("k", 32)
	svc := &Service{Analyzer: az, InternalToken: tok} // DB nil -> 0 facts
	h := svc.Handler()

	cases := []struct {
		msg      string
		wantLang string
	}{
		{"কার কাছে টাকা পাব?", "bn-IN"},
		{"किसके पास पैसे बाकी हैं?", "hi-IN"},
		{"Who owes me money?", "en-IN"},
	}
	for _, tc := range cases {
		body, _ := json.Marshal(map[string]any{"shopId": "shop-demo01", "userId": "usr-1", "message": tc.msg})
		req := httptest.NewRequest(http.MethodPost, "/internal/v1/chat", bytes.NewReader(body))
		req.Header.Set("X-Internal-Token", tok)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("chat(%q) status = %d body=%s", tc.msg, rec.Code, rec.Body.String())
		}
		if problems := contractv4.Validate("internal/chat.response.json", rec.Body.Bytes()); len(problems) > 0 {
			t.Fatalf("chat response schema violations: %v", problems)
		}
		var resp chatResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp.Language != tc.wantLang || len(resp.Sources) != 0 || resp.Content == "" {
			t.Fatalf("chat(%q) got %+v", tc.msg, resp)
		}
	}
	if len(doer.bodies) != 0 {
		t.Fatalf("expected 0 model calls when shop has no data, got %d", len(doer.bodies))
	}
}

func TestHTTP_ReportText_ContractAndUngroundedRejection(t *testing.T) {
	tok := strings.Repeat("r", 32)
	az, _ := newTestAnalyzer("इस हफ्ते ₹980 उधार दिया गया और ₹700 वापस आए (अनुमान)।")
	svc := &Service{Analyzer: az, InternalToken: tok}
	h := svc.Handler()

	reqBody := `{
		"shopId": "shop-demo01",
		"period": "WEEK",
		"periodStart": "2026-11-30",
		"language": "hi-IN",
		"numbers": {
			"creditGivenPaise": 98000,
			"recoveredPaise": 70000,
			"openDues": 5,
			"topUnmetDemand": "Pepsodent"
		}
	}`
	if problems := contractv4.Validate("internal/report-text.request.json", []byte(reqBody)); len(problems) > 0 {
		t.Fatalf("request failed contract schema: %v", problems)
	}
	req := httptest.NewRequest(http.MethodPost, "/internal/v1/report-text", strings.NewReader(reqBody))
	req.Header.Set("X-Internal-Token", tok)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if problems := contractv4.Validate("internal/report-text.response.json", rec.Body.Bytes()); len(problems) > 0 {
		t.Fatalf("response failed contract schema: %v", problems)
	}

	// Reject boolean in numbers map (forbidden by schema).
	badReq := httptest.NewRequest(http.MethodPost, "/internal/v1/report-text", strings.NewReader(`{"shopId":"shop-1","period":"DAY","periodStart":"2026-12-06","language":"hi-IN","numbers":{"bad":true}}`))
	badReq.Header.Set("X-Internal-Token", tok)
	badRec := httptest.NewRecorder()
	h.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for boolean in numbers, got %d", badRec.Code)
	}

	// Reject invented numbers from model with 502.
	azBad, _ := newTestAnalyzer("₹99999 उधार दिया गया।", "₹88888 उधार दिया गया।")
	svcBad := &Service{Analyzer: azBad, InternalToken: tok}
	req2 := httptest.NewRequest(http.MethodPost, "/internal/v1/report-text", strings.NewReader(reqBody))
	req2.Header.Set("X-Internal-Token", tok)
	rec2 := httptest.NewRecorder()
	svcBad.Handler().ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 for ungrounded model output, got %d body=%s", rec2.Code, rec2.Body.String())
	}
}
