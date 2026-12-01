package llm

import (
	"context"
	"encoding/json"
	"math"
	"testing"
)

func TestValidateExtractionAcceptsMockOutput(t *testing.T) {
	ex, err := Mock{}.Extract(context.Background(), "রমেশ test", "bn-IN")
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateExtraction(ex); err != nil {
		t.Fatalf("mock extraction should validate: %v", err)
	}
}

func TestValidateExtractionFromJSON(t *testing.T) {
	raw := `{"khata":[{"customerName":"Ramesh-da","items":[{"name":"rice","quantity":"2kg"}],"amount":450,"type":"CREDIT","excerpt":"khata likhe dao","confidence":0.88}],"demand":[{"itemName":"Horlicks","excerpt":"Horlicks achhe?","confidence":0.91}],"feedback":[{"category":"QUALITY","sentiment":"NEGATIVE","text":"sugar bad","excerpt":"chini bhalo na","confidence":0.84}]}`
	var ex Extraction
	if err := json.Unmarshal([]byte(raw), &ex); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if ex.Khata[0].CustomerName != "Ramesh-da" || ex.Khata[0].Confidence != 0.88 || ex.Demand[0].ItemName != "Horlicks" {
		t.Fatalf("json tags broken: %+v", ex)
	}
	if err := ValidateExtraction(ex); err != nil {
		t.Fatalf("validate: %v", err)
	}
}

func TestValidateExtractionRejectsBad(t *testing.T) {
	amt := -5.0
	cases := map[string]Extraction{
		"confidence>1":  {Khata: []Khata{{CustomerName: "A", Excerpt: "x", Type: "CREDIT", Confidence: 1.5}}},
		"emptyCustomer": {Khata: []Khata{{CustomerName: " ", Excerpt: "x", Type: "CREDIT", Confidence: 0.9}}},
		"emptyExcerpt":  {Khata: []Khata{{CustomerName: "A", Excerpt: "", Type: "CREDIT", Confidence: 0.9}}},
		"badType":       {Khata: []Khata{{CustomerName: "A", Excerpt: "x", Type: "LOAN", Confidence: 0.9}}},
		"negativeAmt":   {Khata: []Khata{{CustomerName: "A", Excerpt: "x", Type: "CREDIT", Amount: &amt, Confidence: 0.9}}},
		"badCategory":   {Feedback: []Feedback{{Category: "TASTE", Sentiment: "NEGATIVE", Excerpt: "x", Confidence: 0.9}}},
		"badSentiment":  {Feedback: []Feedback{{Category: "QUALITY", Sentiment: "ANGRY", Excerpt: "x", Confidence: 0.9}}},
		"demandNoItem":  {Demand: []Demand{{ItemName: "", Excerpt: "x", Confidence: 0.9}}},
	}
	for name, ex := range cases {
		if err := ValidateExtraction(ex); err == nil {
			t.Errorf("%s: expected error, got nil", name)
		}
	}
}

func TestConfidenceGate(t *testing.T) {
	if !NeedsReview(0.42) || !NeedsReview(0.59) {
		t.Error("below 0.60 must need review")
	}
	if NeedsReview(0.60) || NeedsReview(0.88) || NeedsReview(1.0) {
		t.Error(">= 0.60 must not need review")
	}
}

func TestConfidenceGateBoundaryTable(t *testing.T) {
	if ConfidenceThreshold != 0.60 {
		t.Fatalf("threshold = %v, want 0.60 (api-contract NEEDS_REVIEW_THRESHOLD)", ConfidenceThreshold)
	}
	for _, c := range []struct {
		conf float64
		want bool
	}{{0, true}, {0.59, true}, {0.599999, true}, {0.60, false}, {0.61, false}, {1.0, false}, {-0.1, true}} {
		if got := NeedsReview(c.conf); got != c.want {
			t.Errorf("NeedsReview(%v) = %v, want %v", c.conf, got, c.want)
		}
	}
	// Mock must exercise the gate: one confirmed + one needs-review khata per extract.
	ex, _ := Mock{}.Extract(context.Background(), "test রমেশ", "bn-IN")
	var low, high int
	for _, k := range ex.Khata {
		if NeedsReview(k.Confidence) {
			low++
		} else {
			high++
		}
	}
	if low < 1 || high < 1 {
		t.Errorf("mock khata low=%d high=%d, want >=1 each", low, high)
	}
}

func TestValidateExtractionRejectsNaNInfAndBounds(t *testing.T) {
	for name, conf := range map[string]float64{"nan": math.NaN(), "inf": math.Inf(1), "negInf": math.Inf(-1), "below0": -0.01, "above1": 1.01} {
		ex := Extraction{Khata: []Khata{{CustomerName: "A", Excerpt: "x", Type: "CREDIT", Confidence: conf}}}
		if err := ValidateExtraction(ex); err == nil {
			t.Errorf("%s khata conf %v: expected error", name, conf)
		}
		exD := Extraction{Demand: []Demand{{ItemName: "X", Excerpt: "x", Confidence: conf}}}
		if err := ValidateExtraction(exD); err == nil {
			t.Errorf("%s demand conf %v: expected error", name, conf)
		}
		exF := Extraction{Feedback: []Feedback{{Category: "QUALITY", Sentiment: "POSITIVE", Excerpt: "x", Confidence: conf}}}
		if err := ValidateExtraction(exF); err == nil {
			t.Errorf("%s feedback conf %v: expected error", name, conf)
		}
	}
	// Bounds 0 and 1 are valid confidences.
	ok := Extraction{Khata: []Khata{{CustomerName: "A", Excerpt: "x", Type: "PAYMENT", Confidence: 0}, {CustomerName: "B", Excerpt: "y", Type: "CREDIT", Confidence: 1}}}
	if err := ValidateExtraction(ok); err != nil {
		t.Errorf("0/1 confidence must validate: %v", err)
	}
	if err := ValidateExtraction(Extraction{}); err != nil {
		t.Errorf("empty extraction must validate: %v", err)
	}
}
