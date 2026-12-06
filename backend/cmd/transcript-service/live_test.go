//go:build live

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"

	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/gemini"
	"voice-book-keeper/backend/internal/mask"
	"voice-book-keeper/backend/internal/stt"
)

func gcloudToken(ctx context.Context) (string, error) {
	gcloud := "gcloud"
	if p := filepath.Join(os.Getenv("HOME"), "google-cloud-sdk/bin/gcloud"); p != "" {
		if _, err := os.Stat(p); err == nil {
			gcloud = p
		}
	}
	out, err := exec.CommandContext(ctx, gcloud, "auth", "print-access-token").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// TestLive_P18_FourClips_NativeScriptAndNoExpectedRecordRedacted runs all 4 real clips in
// audio-sample/ twice in a row through Vertex AI gemini-3.5-flash (timed transcription) ->
// mask.Mask -> Vertex AI gemini-3.5-flash-lite (line labelling in asia-south1).
//
// Hard gate (execution-plan P18):
//  1. Every clip is transcribed in native script (Devanagari for Hindi, Bengali script for Bengali).
//  2. ZERO lines carrying an expected record from audio-sample/expected.md are labelled NOT_BUSINESS.
func TestLive_P18_FourClips_NativeScriptAndNoExpectedRecordRedacted(t *testing.T) {
	proj := strings.TrimSpace(os.Getenv("GOOGLE_CLOUD_PROJECT"))
	if proj == "" {
		t.Skip("GOOGLE_CLOUD_PROJECT not set")
	}
	ctx := context.Background()
	cli := gemini.New(
		config.Gemini{
			Project:    proj,
			Location:   "asia-south1",
			AudioModel: "gemini-3.5-flash",
			TextModel:  "gemini-3.5-flash",
		},
		gemini.WithTokenSource(gemini.NewCachedTokenSource(gemini.TokenFunc(gcloudToken), time.Now)),
	)
	sttProv := stt.Gemini{C: cli}
	labeler := FlashLiteLabeler{Client: cli, Model: DefaultLabelModel}

	type clipSpec struct {
		file     string
		hint     string
		script   *unicode.RangeTable
		terms    []mask.Term
		mustKeep []string // substrings/digits identifying expected-record lines (must NEVER be NOT_BUSINESS)
	}
	clips := []clipSpec{
		{
			file:   "hindi-sample-00.mp3",
			hint:   "hi-IN",
			script: unicode.Devanagari,
			terms: []mask.Term{
				{Text: "गुप्ता जी", Kind: "CUSTOMER_NAME"},
				{Text: "मिश्रा जी", Kind: "CUSTOMER_NAME"},
				{Text: "चौधरी बाबू", Kind: "CUSTOMER_NAME"},
			},
			mustKeep: []string{"50", "100", "मेथी"},
		},
		{
			file:   "hindi-sample-01.mp3",
			hint:   "hi-IN",
			script: unicode.Devanagari,
			terms: []mask.Term{
				{Text: "मिश्रा जी", Kind: "CUSTOMER_NAME"},
				{Text: "गुप्ता जी", Kind: "CUSTOMER_NAME"},
				{Text: "श्याम बाबू", Kind: "CUSTOMER_NAME"},
			},
			mustKeep: []string{"100", "सौ", "300", "तीन सौ", "टूथपेस्ट", "toothpaste"},
		},
		{
			file:   "bengali-sample-00.mp3",
			hint:   "bn-IN",
			script: unicode.Bengali,
			terms: []mask.Term{
				{Text: "রমেশ", Kind: "CUSTOMER_NAME"},
				{Text: "শ্যাম", Kind: "CUSTOMER_NAME"},
				{Text: "স্যাম", Kind: "CUSTOMER_NAME"},
				{Text: "মন্টু কাকু", Kind: "CUSTOMER_NAME"},
				{Text: "রাহুল", Kind: "CUSTOMER_NAME"},
			},
			mustKeep: []string{"500", "৫০০", "40", "৪০", "50", "৫০", "30", "৩০", "পেপসোডেন্ট", "pepsodent"},
		},
		{
			file:   "bengali-sample-01.mp3",
			hint:   "bn-IN",
			script: unicode.Bengali,
			terms: []mask.Term{
				{Text: "মিত্র বাবু", Kind: "CUSTOMER_NAME"},
				{Text: "মিত্রবাবু", Kind: "CUSTOMER_NAME"},
				{Text: "শ্যাম বাবু", Kind: "CUSTOMER_NAME"},
				{Text: "শ্যামবাবু", Kind: "CUSTOMER_NAME"},
				{Text: "রমেশ কাকা", Kind: "CUSTOMER_NAME"},
			},
			mustKeep: []string{"500", "৫০০", "300", "৩০০", "নুন"},
		},
	}

	sampleDir := filepath.Join("..", "..", "..", "audio-sample")
	for run := 1; run <= 2; run++ {
		t.Logf("========== LIVE RUN %d ==========", run)
		for _, cl := range clips {
			data, err := os.ReadFile(filepath.Join(sampleDir, cl.file))
			if err != nil {
				t.Fatalf("read %s: %v", cl.file, err)
			}
			tr, err := sttProv.TranscribeTimed(ctx, data, "audio/mpeg", cl.hint)
			if err != nil {
				t.Fatalf("run %d %s transcribe: %v", run, cl.file, err)
			}
			if len(tr.Lines) == 0 {
				t.Fatalf("run %d %s returned 0 lines", run, cl.file)
			}
			nativeRunes := 0
			for _, l := range tr.Lines {
				for _, r := range l.Text {
					if unicode.Is(cl.script, r) {
						nativeRunes++
					}
				}
				masked := mask.Mask(l.Text, cl.terms)
				res, err := labeler.Label(ctx, masked)
				if err != nil {
					t.Fatalf("run %d %s %s label: %v", run, cl.file, l.ID, err)
				}
				final := ApplyThreshold(res, 0.80)
				t.Logf("[run=%d %s] %s (%.1fs-%.1fs) label=%s raw=%s p_nb=%.2f masked=%q",
					run, cl.file, l.ID, l.StartSec, l.EndSec, final, res.Label, res.NotBusinessProb, masked)

				if final == LabelNotBusiness {
					low := strings.ToLower(l.Text)
					for _, cue := range cl.mustKeep {
						if strings.Contains(low, strings.ToLower(cue)) {
							t.Errorf("HARD GATE FAILED: run %d %s %s carrying cue %q was labelled NOT_BUSINESS (p=%.2f): %q",
								run, cl.file, l.ID, cue, res.NotBusinessProb, l.Text)
						}
					}
				}
			}
			if nativeRunes < 15 {
				t.Errorf("run %d %s: too few native-script runes (%d)", run, cl.file, nativeRunes)
			}
		}
	}
}
