package evidence

import (
	"testing"
	"time"
)

func sampleIndex(t *testing.T) LineIndex {
	t.Helper()
	ts := []CleanTranscript{{
		SessionID: "sess-1",
		ChunkID:   "ch-1",
		StartedAt: time.Date(2026, 12, 6, 4, 30, 0, 0, time.UTC),
		Lines: []CleanLine{
			{ID: "L0001", Speaker: "B", Role: "customer", Text: "Ramesh ji ka 450 rupay khate mein likh do", StartSec: 1.0, EndSec: 4.5, Label: "BUSINESS"},
			{ID: "L0002", Speaker: "A", Role: "shopkeeper", Text: "Theek hai, 450 likh diya", StartSec: 4.6, EndSec: 6.2, Label: "BUSINESS"},
			{ID: "L0003", Speaker: "B", Role: "customer", Text: "[personal, removed]", StartSec: 7.0, EndSec: 9.0, Label: "NOT_BUSINESS", Redacted: true},
			{ID: "L0004", Speaker: "B", Role: "customer", Text: "রমেশ দা ৪৫০ টাকা বাকি", StartSec: 10.0, EndSec: 13.0, Label: "BUSINESS"},
		},
	}}
	idx, err := BuildLineIndex(ts)
	if err != nil {
		t.Fatal(err)
	}
	return idx
}

func TestCheckLines_ValidAndTiming(t *testing.T) {
	idx := sampleIndex(t)
	ev, err := CheckLines(idx, []string{"L0001", "L0002"}, "450 rupay khate mein likh do")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ev.SessionID != "sess-1" || ev.StartSec != 1.0 || ev.EndSec != 6.2 {
		t.Fatalf("got %+v", ev)
	}
	if len(ev.LineIDs) != 2 {
		t.Fatalf("line ids %v", ev.LineIDs)
	}
}

func TestCheckLines_RejectsUnknownLineID(t *testing.T) {
	idx := sampleIndex(t)
	if _, err := CheckLines(idx, []string{"L9999"}, "450 rupay khate mein"); err == nil {
		t.Fatal("expected unknown line id to be rejected")
	}
}

func TestCheckLines_RejectsRedactedLine(t *testing.T) {
	idx := sampleIndex(t)
	if _, err := CheckLines(idx, []string{"L0003"}, "[personal, removed]"); err == nil {
		t.Fatal("expected redacted line to be rejected")
	}
	if _, err := CheckLines(idx, []string{"L0001", "L0003"}, "450 rupay khate mein"); err == nil {
		t.Fatal("expected mix with redacted line to be rejected")
	}
}

func TestCheckLines_RejectsWordsNotInCitedLine(t *testing.T) {
	idx := sampleIndex(t)
	if _, err := CheckLines(idx, []string{"L0001"}, "900 rupay khate mein"); err == nil {
		t.Fatal("expected fabricated words to be rejected")
	}
	if _, err := CheckLines(idx, []string{"L0002"}, "450 rupay khate mein"); err == nil {
		t.Fatal("expected words from another line to be rejected")
	}
	if _, err := CheckLines(idx, []string{"L0001"}, "450"); err == nil {
		t.Fatal("expected excerpt shorter than MinEvidenceRunes to be rejected")
	}
}

func TestHasConfirmingLine(t *testing.T) {
	idx := sampleIndex(t)
	if !HasConfirmingLine(idx, "L0002") {
		t.Fatal("expected shopkeeper line L0002 to confirm")
	}
	if HasConfirmingLine(idx, "L0001") {
		t.Fatal("customer line L0001 must not count as owner confirming line")
	}
	if HasConfirmingLine(idx, "L0003") {
		t.Fatal("redacted line must not confirm")
	}
	if HasConfirmingLine(idx, "L9999") || HasConfirmingLine(idx, "") {
		t.Fatal("unknown/empty line must not confirm")
	}
}

func TestAmountInTextAndPaise(t *testing.T) {
	if !AmountInText(450, "রমেশ দা ৪৫০ টাকা বাকি") {
		t.Fatal("expected Bengali digits to match 450")
	}
	if !AmountInText(120000, "1,20,000 rupay") {
		t.Fatal("expected Indian digit grouping to match")
	}
	if AmountInText(500, "Ramesh ji ka 450 rupay khate mein") {
		t.Fatal("expected mismatched amount to return false")
	}
	if got := RupeesToPaise(450.75); got != 45075 {
		t.Fatalf("RupeesToPaise(450.75) = %d, want 45075", got)
	}
	if got := RupeesToPaise(19.99); got != 1999 {
		t.Fatalf("RupeesToPaise(19.99) = %d, want 1999", got)
	}
}

func TestRecordIDDeterministic(t *testing.T) {
	a := RecordID("khata", "sess-1", "CREDIT", "ramesh", "450.00")
	b := RecordID("khata", "sess-1", "CREDIT", "ramesh", "450.00")
	c := RecordID("khata", "sess-1", "CREDIT", "ramesh", "500.00")
	if a != b || a == c {
		t.Fatalf("unexpected ids: %q %q %q", a, b, c)
	}
}

func TestBuildLineIndex_MultiChunkQualification(t *testing.T) {
	ts := []CleanTranscript{
		{
			SessionID: "sess-1",
			ChunkID:   "ch-1",
			Lines: []CleanLine{
				{ID: "L0001", Speaker: "A", Role: "shopkeeper", Text: "Ramesh ji 450 rupay likh diya", StartSec: 1, EndSec: 4, Label: "BUSINESS"},
				{ID: "L0002", Speaker: "B", Role: "customer", Text: "Pepsodent hai kya", StartSec: 5, EndSec: 7, Label: "BUSINESS"},
			},
		},
		{
			SessionID: "sess-2",
			ChunkID:   "ch-2",
			Lines: []CleanLine{
				{ID: "L0001", Speaker: "A", Role: "shopkeeper", Text: "Suresh bhai 300 rupay jama", StartSec: 2, EndSec: 5, Label: "BUSINESS"},
			},
		},
	}
	idx, err := BuildLineIndex(ts)
	if err != nil {
		t.Fatal(err)
	}
	// Plain L0001 is ambiguous across ch-1 and ch-2, so it must be rejected.
	if _, err := CheckLines(idx, []string{"L0001"}, "Ramesh ji 450 rupay"); err == nil {
		t.Fatal("expected ambiguous plain line ID L0001 to be rejected")
	}
	// Qualified IDs resolve to the exact chunk and session.
	ev1, err := CheckLines(idx, []string{QualifiedLineID("ch-1", "L0001")}, "Ramesh ji 450 rupay")
	if err != nil || ev1.SessionID != "sess-1" {
		t.Fatalf("ch-1:L0001 got %+v err=%v", ev1, err)
	}
	ev2, err := CheckLines(idx, []string{QualifiedLineID("ch-2", "L0001")}, "Suresh bhai 300 rupay")
	if err != nil || ev2.SessionID != "sess-2" {
		t.Fatalf("ch-2:L0001 got %+v err=%v", ev2, err)
	}
	if !HasConfirmingLine(idx, "ch-2:L0001") {
		t.Fatal("expected qualified shopkeeper line ch-2:L0001 to confirm")
	}
	// Unique plain ID L0002 still works both plain and qualified.
	if _, err := CheckLines(idx, []string{"L0002"}, "Pepsodent hai kya"); err != nil {
		t.Fatalf("unique plain L0002 failed: %v", err)
	}
}
