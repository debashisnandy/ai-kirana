package fixtures

import (
	"strings"
	"testing"

	"voice-book-keeper/backend/internal/llm"
)

// The fixture set must cover the demo languages and the negative paths.
func TestAll_CoversRequiredCases(t *testing.T) {
	want := []string{"bn-credit-ramesh", "hi-credit-suresh", "hi-unclear-amount", "no-speech"}
	all := All()
	if len(all) != len(want) {
		t.Fatalf("got %d fixtures, want %d", len(all), len(want))
	}
	for i, f := range all {
		if f.Name != want[i] {
			t.Fatalf("fixture %d = %q, want %q (sorted by name)", i, f.Name, want[i])
		}
	}
}

// Every expected excerpt must survive the evidence check, or the fixture contradicts ADR-021.
func TestAll_ExcerptsAreInTranscript(t *testing.T) {
	for _, f := range All() {
		tr := f.Transcript()
		check := func(kind, ex string) {
			if ex == "" || !strings.Contains(tr, ex) {
				t.Errorf("%s: %s excerpt %q not in transcript", f.Name, kind, ex)
			}
		}
		for _, k := range f.Expected.Khata {
			check("khata", k.Excerpt)
		}
		for _, d := range f.Expected.Demand {
			check("demand", d.Excerpt)
		}
		for _, fb := range f.Expected.Feedback {
			check("feedback", fb.Excerpt)
		}
		// EvidenceCheck must keep every expected record unchanged in count.
		kept := llm.EvidenceCheck(tr, f.Expected)
		if len(kept.Khata) != len(f.Expected.Khata) || len(kept.Demand) != len(f.Expected.Demand) || len(kept.Feedback) != len(f.Expected.Feedback) {
			t.Errorf("%s: evidence check dropped expected records", f.Name)
		}
	}
}

// Expected output must pass the same validation as live model output.
func TestAll_ExpectedPassesValidation(t *testing.T) {
	for _, f := range All() {
		if err := llm.ValidateExtraction(f.Expected); err != nil {
			t.Errorf("%s: %v", f.Name, err)
		}
		if f.Language == "" || f.Description == "" {
			t.Errorf("%s: language and description are required", f.Name)
		}
	}
}

// The unclear-amount fixture protects the "never guess an amount" rule.
func TestUnclearAmount_HasNullAmountAndLowConfidence(t *testing.T) {
	f, ok := ByName("hi-unclear-amount")
	if !ok || len(f.Expected.Khata) != 1 {
		t.Fatal("hi-unclear-amount fixture missing")
	}
	k := f.Expected.Khata[0]
	if k.Amount != nil || !llm.NeedsReview(k.Confidence) {
		t.Fatalf("unclear amount must be null with confidence < %.2f: %+v", llm.ConfidenceThreshold, k)
	}
}

// Silence must render to an empty transcript, so no analysis call happens.
func TestNoSpeech_RendersEmpty(t *testing.T) {
	f, _ := ByName("no-speech")
	if f.Transcript() != "" {
		t.Fatalf("no-speech transcript = %q", f.Transcript())
	}
}

func TestByName_Unknown(t *testing.T) {
	if _, ok := ByName("does-not-exist"); ok {
		t.Fatal("unknown fixture must return false")
	}
}

func TestAudioMarker_HasPrefix(t *testing.T) {
	f, _ := ByName("bn-credit-ramesh")
	if string(f.AudioMarker()) != MarkerPrefix+"bn-credit-ramesh" {
		t.Fatalf("marker = %q", f.AudioMarker())
	}
}
