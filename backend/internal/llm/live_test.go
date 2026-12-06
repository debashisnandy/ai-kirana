//go:build live

// Live check of the extraction step against real Gemini (execution-plan P11).
//
// It runs every golden fixture transcript (internal/fixtures/data) through llm.Gemini.Extract
// with the configured text model and compares the result with the fixture's expected records.
// It never runs in the normal suite: it needs the `live` build tag, network access and
// credentials, and it costs a few Gemini calls.
//
//	GOOGLE_CLOUD_PROJECT=build-with-gemini-516904 go test -tags=live -run Live -v ./internal/llm/
//
// Credentials: GEMINI_ACCESS_TOKEN if set, else `gcloud auth application-default
// print-access-token`, else `gcloud auth print-access-token` (gcloud must be on PATH).
// Model and location come from GEMINI_TEXT_MODEL / GEMINI_LOCATION, defaulting to the same
// values as the backend config (gemini-3.5-flash, asia-south1).
//
// Pass rule (same spirit as audio-sample/expected.md): every expected khata record is found
// with the same customer, type and amount (null stays null); no extra khata record; every
// expected demand item and feedback (category, sentiment) is found. Extra demand or feedback
// entries are logged as observations, not failures.
package llm_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/evidence"
	"voice-book-keeper/backend/internal/fixtures"
	"voice-book-keeper/backend/internal/gemini"
	"voice-book-keeper/backend/internal/llm"
)

// nativeNames lists the native-script spellings accepted for the Latin customer names used in
// the golden fixtures. The model may answer in either script.
var nativeNames = map[string][]string{
	"suresh": {"सुरेश"},
	"ramesh": {"रमेश", "রমেশ"},
}

func liveClient(t *testing.T) *gemini.Client {
	t.Helper()
	project := os.Getenv("GOOGLE_CLOUD_PROJECT")
	if project == "" {
		t.Fatal("GOOGLE_CLOUD_PROJECT must be set for the live test")
	}
	get := func(k, def string) string {
		if v := os.Getenv(k); v != "" {
			return v
		}
		return def
	}
	cfg := config.Gemini{
		Project:    project,
		Location:   get("GEMINI_LOCATION", config.DefaultLocation),
		AudioModel: get("GEMINI_AUDIO_MODEL", config.DefaultAudioModel),
		TextModel:  get("GEMINI_TEXT_MODEL", config.DefaultTextModel),
	}
	t.Logf("live Gemini: project=%s location=%s text model=%s", cfg.Project, cfg.Location, cfg.TextModel)
	return gemini.New(cfg, gemini.WithTokenSource(gemini.NewCachedTokenSource(liveTokenSource(), time.Now)))
}

// liveTokenSource returns the caller's own OAuth token. The token is never logged.
func liveTokenSource() gemini.TokenSource {
	return gemini.TokenFunc(func(ctx context.Context) (string, error) {
		if tok := os.Getenv("GEMINI_ACCESS_TOKEN"); tok != "" {
			return tok, nil
		}
		out, err := exec.CommandContext(ctx, "gcloud", "auth", "application-default", "print-access-token").Output()
		if err != nil || strings.TrimSpace(string(out)) == "" {
			out, err = exec.CommandContext(ctx, "gcloud", "auth", "print-access-token").Output()
		}
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(out)), nil
	})
}

func nameMatches(got, want string) bool {
	g, w := strings.ToLower(strings.TrimSpace(got)), strings.ToLower(strings.TrimSpace(want))
	if strings.Contains(g, w) {
		return true
	}
	for _, n := range nativeNames[w] {
		if strings.Contains(got, n) {
			return true
		}
	}
	return false
}

func amountMatches(got, want *float64) bool {
	if want == nil || got == nil {
		return want == nil && got == nil
	}
	return *got == *want
}

func fmtAmount(a *float64) string {
	if a == nil {
		return "unclear"
	}
	return strconv.FormatFloat(*a, 'f', -1, 64)
}

func TestLive_GoldenFixtures_ExtractMatchesExpected(t *testing.T) {
	c := liveClient(t)
	p := llm.Gemini{C: c}
	for _, fx := range fixtures.All() {
		fx := fx
		t.Run(fx.Name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			got, err := p.Extract(ctx, fx.Transcript(), fx.Language)
			if err != nil {
				t.Fatalf("extract: %v", err)
			}
			if err := llm.ValidateExtraction(got); err != nil {
				t.Fatalf("invalid extraction: %v", err)
			}

			used := make([]bool, len(got.Khata))
			for _, w := range fx.Expected.Khata {
				found := false
				for i, g := range got.Khata {
					if !used[i] && g.Type == w.Type && nameMatches(g.CustomerName, w.CustomerName) && amountMatches(g.Amount, w.Amount) {
						used[i], found = true, true
						t.Logf("khata ok: %s %s %s (got name %q, excerpt %q, confidence %.2f)", w.CustomerName, w.Type, fmtAmount(w.Amount), g.CustomerName, g.Excerpt, g.Confidence)
						if w.Amount == nil && !llm.NeedsReview(g.Confidence) {
							t.Logf("observation: unclear-amount record has confidence %.2f (owner review comes from amount=null)", g.Confidence)
						}
						break
					}
				}
				if !found {
					t.Errorf("missing khata: %s %s %s; got %+v", w.CustomerName, w.Type, fmtAmount(w.Amount), describeKhata(got.Khata))
				}
			}
			for i, g := range got.Khata {
				if !used[i] {
					t.Errorf("extra khata record: %q %s %s excerpt %q", g.CustomerName, g.Type, fmtAmount(g.Amount), g.Excerpt)
				}
			}

			for _, w := range fx.Expected.Demand {
				found := false
				for _, g := range got.Demand {
					if strings.EqualFold(strings.TrimSpace(g.ItemName), w.ItemName) || strings.Contains(strings.ToLower(g.ItemName), strings.ToLower(w.ItemName)) {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("missing demand %q; got %+v", w.ItemName, got.Demand)
				}
			}
			if len(got.Demand) > len(fx.Expected.Demand) {
				t.Logf("observation: %d demand entries (expected %d): %+v", len(got.Demand), len(fx.Expected.Demand), got.Demand)
			}

			for _, w := range fx.Expected.Feedback {
				found := false
				for _, g := range got.Feedback {
					if g.Category == w.Category && g.Sentiment == w.Sentiment {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("missing feedback %s/%s; got %+v", w.Category, w.Sentiment, got.Feedback)
				}
			}
			if len(got.Feedback) > len(fx.Expected.Feedback) {
				t.Logf("observation: %d feedback entries (expected %d): %+v", len(got.Feedback), len(fx.Expected.Feedback), got.Feedback)
			}
		})
	}
}

func describeKhata(ks []llm.Khata) []string {
	out := make([]string, 0, len(ks))
	for _, k := range ks {
		out = append(out, k.CustomerName+" "+k.Type+" "+fmtAmount(k.Amount))
	}
	return out
}

func describeDayKhata(ks []llm.DayKhata) []string {
	out := make([]string, 0, len(ks))
	for _, k := range ks {
		out = append(out, k.SpokenName+" "+k.Type+" "+fmtAmount(k.Amount)+" lines="+strings.Join(k.LineIDs, ","))
	}
	return out
}

// TestLive_GoldenFixtures_ExtractDayMatchesExpected verifies the P19 v4 day-analysis extraction
// (line_ids + confirming_line_id + evidence.CheckLines) stays at 4/4 on the golden fixtures.
func TestLive_GoldenFixtures_ExtractDayMatchesExpected(t *testing.T) {
	c := liveClient(t)
	p := llm.Gemini{C: c}
	for _, fx := range fixtures.All() {
		fx := fx
		t.Run(fx.Name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()

			lines := make([]evidence.CleanLine, 0, len(fx.Lines))
			for i, l := range fx.Lines {
				lines = append(lines, evidence.CleanLine{
					ID:       fmt.Sprintf("L%04d", i+1),
					Speaker:  l.Speaker,
					Role:     l.Role,
					Text:     l.Text,
					StartSec: float64(i * 3),
					EndSec:   float64(i*3 + 3),
					Label:    "BUSINESS",
				})
			}
			ct := []evidence.CleanTranscript{{
				SessionID: "sess-" + fx.Name,
				ChunkID:   "ch-" + fx.Name,
				Language:  fx.Language,
				Lines:     lines,
			}}
			idx, err := evidence.BuildLineIndex(ct)
			if err != nil {
				t.Fatalf("build line index: %v", err)
			}
			day := llm.BuildDay(ct)

			got, err := p.ExtractDay(ctx, day, fx.Language, llm.Hints{})
			if err != nil {
				t.Fatalf("extract day: %v", err)
			}

			for i, g := range got.Khata {
				if _, err := evidence.CheckLines(idx, g.LineIDs, g.Words); err != nil {
					t.Errorf("khata[%d] failed evidence.CheckLines: %v", i, err)
				}
			}
			for i, g := range got.Demand {
				if _, err := evidence.CheckLines(idx, g.LineIDs, g.Words); err != nil {
					t.Errorf("demand[%d] failed evidence.CheckLines: %v", i, err)
				}
			}
			for i, g := range got.Feedback {
				if _, err := evidence.CheckLines(idx, g.LineIDs, g.Words); err != nil {
					t.Errorf("feedback[%d] failed evidence.CheckLines: %v", i, err)
				}
			}

			used := make([]bool, len(got.Khata))
			for _, w := range fx.Expected.Khata {
				found := false
				for i, g := range got.Khata {
					if !used[i] && g.Type == w.Type && nameMatches(g.SpokenName, w.CustomerName) && amountMatches(g.Amount, w.Amount) {
						used[i], found = true, true
						t.Logf("v4 khata ok: %s %s %s (spoken=%q lines=%v confirm=%q conf=%.2f)",
							w.CustomerName, w.Type, fmtAmount(w.Amount), g.SpokenName, g.LineIDs, g.ConfirmingLineID, g.Confidence)
						break
					}
				}
				if !found {
					t.Errorf("missing khata: %s %s %s; got %+v", w.CustomerName, w.Type, fmtAmount(w.Amount), describeDayKhata(got.Khata))
				}
			}
			for i, g := range got.Khata {
				if !used[i] {
					t.Errorf("extra khata record: %q %s %s words %q", g.SpokenName, g.Type, fmtAmount(g.Amount), g.Words)
				}
			}

			for _, w := range fx.Expected.Demand {
				found := false
				for _, g := range got.Demand {
					if strings.EqualFold(strings.TrimSpace(g.ItemName), w.ItemName) || strings.Contains(strings.ToLower(g.ItemName), strings.ToLower(w.ItemName)) {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("missing demand %q; got %+v", w.ItemName, got.Demand)
				}
			}
			for _, w := range fx.Expected.Feedback {
				found := false
				for _, g := range got.Feedback {
					if g.Category == w.Category && g.Sentiment == w.Sentiment {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("missing feedback %s/%s; got %+v", w.Category, w.Sentiment, got.Feedback)
				}
			}
		})
	}
}
