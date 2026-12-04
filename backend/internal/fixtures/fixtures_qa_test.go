package fixtures_test

// QA gate P1 (qa/p1/test-plan.md v2): golden fixture integrity. External package so it can use
// fakegemini (which imports fixtures).

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/fakegemini"
	"voice-book-keeper/backend/internal/fixtures"
	"voice-book-keeper/backend/internal/gemini"
	"voice-book-keeper/backend/internal/llm"
	"voice-book-keeper/backend/internal/stt"
)

// P1-FX-N01: each data file's name field equals its file name, names are unique, and the file
// decodes strictly (no unknown keys such as a typo "excerpts").
func TestQA_Fixtures_NamesMatchFilesAndStrictDecode(t *testing.T) {
	entries, err := os.ReadDir("data")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, e := range entries {
		raw, err := os.ReadFile(filepath.Join("data", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		var f fixtures.Fixture
		if err := dec.Decode(&f); err != nil {
			t.Errorf("%s: strict decode: %v", e.Name(), err)
			continue
		}
		if f.Name+".json" != e.Name() {
			t.Errorf("%s: name field %q does not match the file name", e.Name(), f.Name)
		}
		if seen[f.Name] {
			t.Errorf("duplicate fixture name %q", f.Name)
		}
		seen[f.Name] = true
	}
	if len(seen) != len(fixtures.All()) {
		t.Errorf("files %d != All() %d", len(seen), len(fixtures.All()))
	}
}

// P1-FX-N04: every expected excerpt is inside ONE line's text (it does not cross a speaker
// tag or a newline), so stripTag + the evidence check behave as in production.
func TestQA_Fixtures_ExcerptsWithinOneLine(t *testing.T) {
	for _, f := range fixtures.All() {
		var ex []string
		for _, k := range f.Expected.Khata {
			ex = append(ex, k.Excerpt)
		}
		for _, d := range f.Expected.Demand {
			ex = append(ex, d.Excerpt)
		}
		for _, fb := range f.Expected.Feedback {
			ex = append(ex, fb.Excerpt)
		}
		for _, e := range ex {
			ok := false
			for _, l := range f.Lines {
				if strings.Contains(l.Text, e) {
					ok = true
				}
			}
			if !ok || strings.Contains(e, "\n") {
				t.Errorf("%s: excerpt %q is not within a single line", f.Name, e)
			}
		}
	}
}

// P1-FX-N08: no fixture transcript contains another's, so the fake's extraction routing (first
// fixture whose transcript is in the prompt) is unambiguous.
func TestQA_Fixtures_TranscriptsAreDistinct(t *testing.T) {
	all := fixtures.All()
	for _, a := range all {
		for _, b := range all {
			ta, tb := strings.TrimSpace(a.Transcript()), strings.TrimSpace(b.Transcript())
			if a.Name == b.Name || ta == "" || tb == "" {
				continue
			}
			if strings.Contains(tb, ta) {
				t.Errorf("transcript of %s is contained in %s", a.Name, b.Name)
			}
		}
	}
}

// P1-FX-N09: each fixture end to end through the fake: transcribe(marker) then Extract gives
// exactly the expected records (nil and [] treated alike).
func TestQA_Fixtures_EndToEndThroughFake(t *testing.T) {
	ts := httptest.NewServer(fakegemini.New(fakegemini.Options{RequireToken: "tok"}))
	defer ts.Close()
	c := gemini.New(config.Gemini{Project: "p", Location: "asia-south1", Endpoint: ts.URL,
		AudioModel: "a", TextModel: "t", StaticToken: "tok"})
	norm := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	for _, f := range fixtures.All() {
		p := filepath.Join(t.TempDir(), "c.webm")
		if err := os.WriteFile(p, f.AudioMarker(), 0o644); err != nil {
			t.Fatal(err)
		}
		tr, err := stt.Gemini{C: c}.Transcribe(context.Background(), p, "audio/webm", f.Language)
		if err != nil {
			t.Fatalf("%s: transcribe: %v", f.Name, err)
		}
		ex, err := llm.Gemini{C: c}.Extract(context.Background(), tr.Text, tr.Language)
		if err != nil {
			t.Fatalf("%s: extract: %v", f.Name, err)
		}
		if len(ex.Khata) != len(f.Expected.Khata) || len(ex.Demand) != len(f.Expected.Demand) || len(ex.Feedback) != len(f.Expected.Feedback) {
			t.Errorf("%s: counts %d/%d/%d, want %d/%d/%d", f.Name, len(ex.Khata), len(ex.Demand), len(ex.Feedback),
				len(f.Expected.Khata), len(f.Expected.Demand), len(f.Expected.Feedback))
			continue
		}
		for i := range ex.Khata {
			if norm(ex.Khata[i]) != norm(f.Expected.Khata[i]) {
				t.Errorf("%s khata[%d]: %s != %s", f.Name, i, norm(ex.Khata[i]), norm(f.Expected.Khata[i]))
			}
		}
		for i := range ex.Demand {
			if norm(ex.Demand[i]) != norm(f.Expected.Demand[i]) {
				t.Errorf("%s demand[%d] differs", f.Name, i)
			}
		}
		for i := range ex.Feedback {
			if norm(ex.Feedback[i]) != norm(f.Expected.Feedback[i]) {
				t.Errorf("%s feedback[%d] differs", f.Name, i)
			}
		}
	}
}
