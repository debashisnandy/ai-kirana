package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHeatmapBucket_AsiaKolkata(t *testing.T) {
	loc := ShopLocation("Asia/Kolkata")
	// 2026-12-06 18:45:00 UTC == 2026-12-07 00:15:00 IST (Monday, hour 0, ISO week 2026-W50).
	start := time.Date(2026, 12, 6, 18, 45, 0, 0, time.UTC)
	dow, hour, week := HeatmapBucket(start, 30.0, loc)
	if dow != int(time.Monday) || hour != 0 || week != "2026-W50" {
		t.Fatalf("got dow=%d hour=%d week=%s, want dow=1 hour=0 week=2026-W50", dow, hour, week)
	}

	// 2026-12-06 04:00:00 UTC + 120s == 2026-12-06 09:32:00 IST (Sunday, hour 9, 2026-W49).
	start2 := time.Date(2026, 12, 6, 4, 0, 0, 0, time.UTC)
	dow2, hour2, week2 := HeatmapBucket(start2, 120.0, loc)
	if dow2 != int(time.Sunday) || hour2 != 9 || week2 != "2026-W49" {
		t.Fatalf("got dow=%d hour=%d week=%s, want dow=0 hour=9 week=2026-W49", dow2, hour2, week2)
	}
}

func TestComputeReport_NumbersAndScore(t *testing.T) {
	rep := ComputeReport(
		[]ReportKhata{
			{Type: "CREDIT", AmountPaise: 50000, PaidPaise: 20000},
			{Type: "PAYMENT", AmountPaise: 10000},
		},
		[]ReportDemand{
			{ItemName: "Pepsodent", Status: "FULFILLED", Count: 1},
			{ItemName: "Maggi", Status: "OPEN", Count: 1, Refused: true},
		},
		[]ReportFeedback{
			{Sentiment: "POSITIVE", Text: "Good quality"},
			{Sentiment: "NEGATIVE", Text: "High price"},
		},
	)
	if rep.Data["totalKhataGivenPaise"] != int64(50000) {
		t.Fatalf("given: %v", rep.Data["totalKhataGivenPaise"])
	}
	if rep.Data["totalRecoveredPaise"] != int64(30000) {
		t.Fatalf("recovered: %v", rep.Data["totalRecoveredPaise"])
	}
	if rep.Data["estimatedLabel"] != "Estimated from conversations" {
		t.Fatalf("label: %v", rep.Data["estimatedLabel"])
	}
	// sent=50 (1/2), repeat=65, dem=50 (1/2), rec=60 (30000/50000), vol=60 -> 15+16.25+10+9+6 = 56.25
	if rep.ImprovementScore != 56.25 {
		t.Fatalf("score = %v, want 56.25", rep.ImprovementScore)
	}
	if len(rep.ScoreBreakdown) != 5 {
		t.Fatalf("breakdown len = %d", len(rep.ScoreBreakdown))
	}
}

func TestValidateAnalysis(t *testing.T) {
	amt := 100.0
	good := AnalysisDocument{
		CleanObjects: []string{"transcripts/clean/shop-1/2026-12-06/ch-1.json"},
		Khata: []ProposedKhata{{
			SpokenName: "Ramesh",
			Type:       "CREDIT",
			Amount:     &amt,
			LineIDs:    []string{"L0001"},
			Words:      "450 rupay baki",
			Confidence: 0.9,
		}},
	}
	if err := ValidateAnalysis(good); err != nil {
		t.Fatalf("valid doc rejected: %v", err)
	}
	bad := good
	bad.CleanObjects = nil
	if err := ValidateAnalysis(bad); err == nil {
		t.Fatal("expected empty clean_objects to fail")
	}
	neg := -5.0
	badAmt := good
	badAmt.Khata = []ProposedKhata{{SpokenName: "Ramesh", Type: "CREDIT", Amount: &neg, LineIDs: []string{"L0001"}, Confidence: 0.9}}
	if err := ValidateAnalysis(badAmt); err == nil {
		t.Fatal("expected negative amount to fail")
	}
}

func TestHTTP_HealthAndAuthGuards(t *testing.T) {
	svc := &Service{InternalToken: "0123456789abcdef0123456789abcdef"}
	h := svc.Handler()

	// /health and /healthz do not require X-Internal-Token.
	for _, p := range []string{"/health", "/healthz"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200", p, rec.Code)
		}
	}

	// Internal endpoints reject missing or wrong token.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/internal/v1/shops/shop-1/mask-terms", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing token = %d, want 401", rec.Code)
	}

	// Agent role is forbidden on decision mutations.
	body := []byte(`{"shopId":"shop-1","actor":{"userId":"u-agent","role":"AGENT"}}`)
	req := httptest.NewRequest(http.MethodPost, "/internal/v1/decisions/approve-all-clear", bytes.NewReader(body))
	req.Header.Set("X-Internal-Token", svc.InternalToken)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("AGENT role = %d, want 403", rec2.Code)
	}

	// Unknown JSON fields are refused.
	badBody := []byte(`{"shopId":"shop-1","actor":{"userId":"u-1","role":"OWNER"},"extra":"nope"}`)
	req3 := httptest.NewRequest(http.MethodPost, "/internal/v1/decisions/approve-all-clear", bytes.NewReader(badBody))
	req3.Header.Set("X-Internal-Token", svc.InternalToken)
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusBadRequest {
		t.Fatalf("unknown field = %d, want 400", rec3.Code)
	}
}
