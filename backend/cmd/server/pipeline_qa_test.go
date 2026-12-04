package main

// QA gate P1 (qa/p1/test-plan.md v2): the processing pipeline wired to Gemini (fake), tested
// through the contract rules: all chunks in order, failure ⇒ FAILED and no records (ADR-016,
// ADR-036), no model call without audio, validation before any write (ADR-021).

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/fakegemini"
	"voice-book-keeper/backend/internal/fixtures"
	"voice-book-keeper/backend/internal/llm"
	"voice-book-keeper/backend/internal/store"
	"voice-book-keeper/backend/internal/stt"
)

func qaFx(t *testing.T, name string) fixtures.Fixture {
	t.Helper()
	f, ok := fixtures.ByName(name)
	if !ok {
		t.Fatalf("fixture %s", name)
	}
	return f
}

// qaSessionState returns status and transcript of the only session of shop/date.
func qaSessionState(t *testing.T, app *App, shop, date string) (status, transcript, id string) {
	t.Helper()
	app.S.Mu.Lock()
	defer app.S.Mu.Unlock()
	n := 0
	for _, s := range app.S.Sessions {
		if s.ShopID == shop && s.Date == date {
			n++
			status, id = deref(s.Status), s.ID
			if s.Transcript != nil {
				transcript = *s.Transcript
			}
		}
	}
	if n != 1 {
		t.Fatalf("sessions for %s/%s = %d, want 1", shop, date, n)
	}
	return
}

func qaChunkStatuses(app *App, shop string) []string {
	app.S.Mu.Lock()
	defer app.S.Mu.Unlock()
	var out []string
	for _, c := range app.S.Chunks {
		if c.ShopID == shop {
			out = append(out, c.Status)
		}
	}
	return out
}

func nonBlankLines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" {
			out = append(out, strings.TrimSpace(l))
		}
	}
	return out
}

// qaAssertFailedNoRecords: job FAILED, session FAILED, no records, no chunk DONE, no sample data.
func qaAssertFailedNoRecords(t *testing.T, app *App, job *store.Job, date string) {
	t.Helper()
	if job.State != "FAILED" {
		t.Errorf("job state = %s, want FAILED", job.State)
	}
	if st, _, _ := qaSessionState(t, app, "shop-1", date); st != "FAILED" {
		t.Errorf("session status = %s, want FAILED", st)
	}
	if n := qaRecordsForShop(app, "shop-1"); n != 0 {
		t.Errorf("records created on failure: %d (ADR-016: no sample data)", n)
	}
	for _, s := range qaChunkStatuses(app, "shop-1") {
		if s == "DONE" {
			t.Errorf("a chunk is DONE after a failed run")
		}
	}
	qaAssertNoSampleData(t, app)
}

// P1-PIPE-D02: every chunk is transcribed, in startedAt order, whatever the upload order.
func TestQA_Pipeline_AllChunksInOrder(t *testing.T) {
	app, api, fg := qaApp(t)
	date := "2026-12-01"
	su, un, ns := qaFx(t, "hi-credit-suresh"), qaFx(t, "hi-unclear-amount"), qaFx(t, "no-speech")
	qaMustUpload(t, api.URL, 2, date+"T10:02:00+05:30", un.AudioMarker())
	qaMustUpload(t, api.URL, 0, date+"T10:00:00+05:30", su.AudioMarker())
	qaMustUpload(t, api.URL, 1, date+"T10:01:00+05:30", ns.AudioMarker())
	job := app.Process(context.Background(), "shop-1", date)
	if job.State != "DONE" || job.Total != 3 || job.Processed != 3 {
		t.Fatalf("job = %+v, want DONE 3/3", job)
	}
	if c := qaCalls(fg); c["transcribe"] != 3 {
		t.Fatalf("transcribe calls = %d, want 3", c["transcribe"])
	}
	_, tr, _ := qaSessionState(t, app, "shop-1", date)
	want := append(nonBlankLines(su.Transcript()), nonBlankLines(un.Transcript())...)
	if got := nonBlankLines(tr); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("transcript order:\n got %q\nwant %q", got, want)
	}
	for _, s := range qaChunkStatuses(app, "shop-1") {
		if s != "DONE" {
			t.Fatalf("chunk status %s, want DONE", s)
		}
	}
}

// P1-PIPE-D10: (a) Gemini path, date with no chunks: DONE, 0 model calls, no records, no
// invented audio. (b) Mock providers may create records, but only labelled mock:true/"mock".
func TestQA_Pipeline_NoChunksNoModelCall(t *testing.T) {
	app, api, fg := qaApp(t)
	out := qaGQL(t, api.URL, qaToken("shop-1"), qTrigger, map[string]any{"shopId": "shop-1", "date": "2026-12-09"})
	if dig(out, "data", "triggerProcessing", "state") != "DONE" {
		t.Fatalf("trigger: %v", out)
	}
	if n := len(fg.Requests()); n != 0 {
		t.Errorf("model calls without audio: %d", n)
	}
	if n := qaRecordsForShop(app, "shop-1"); n != 0 {
		t.Errorf("records without audio: %d", n)
	}
	_ = filepath.Walk(app.DataDir, func(p string, info os.FileInfo, err error) error {
		if err == nil && strings.Contains(filepath.Base(p), "sess") && !info.IsDir() {
			t.Errorf("invented audio file %s", p)
		}
		return nil
	})

	mock := &App{S: store.New(), STT: stt.Mock{}, LLM: llm.Mock{}, DataDir: t.TempDir()}
	SeedDemo(mock.S, &store.Shop{ID: "shop-1", PreferredLanguage: "bn-IN"})
	mock.Process(context.Background(), "shop-1", "2026-12-09")
	srv := httpTest(t, mock)
	resp, err := http.Get(srv + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	var h map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&h)
	resp.Body.Close()
	if h["mock"] != true || h["gemini"] != "mock" {
		t.Errorf("mock app healthz = %v, want mock:true gemini:mock", h)
	}
}

// P1-PIPE-N01 (slow, ~10 s): 503 ×3 on the audio model: 3 attempts, no extraction, FAILED,
// no records, no sample data.
func TestQA_Pipeline_TranscribeUnavailableFails(t *testing.T) {
	t.Parallel()
	app, api, fg := qaApp(t)
	date := "2026-12-02"
	f := qaFx(t, "bn-credit-ramesh")
	app2URL := api.URL
	qaMustUpload(t, app2URL, 0, date+"T10:00:00+05:30", f.AudioMarker())
	_ = fg.Inject(fakegemini.Failure{Mode: fakegemini.Mode503, Count: 3, Model: config.DefaultAudioModel})
	job := app.Process(context.Background(), "shop-1", date)
	if c := qaCalls(fg); c["transcribe"] != 3 || c["extract"] != 0 {
		t.Errorf("calls = %v, want transcribe 3, extract 0", c)
	}
	qaAssertFailedNoRecords(t, app, job, date)
	if nr := qaList(qaGQL(t, app2URL, qaToken("shop-1"), qNeedsReview, map[string]any{"shopId": "shop-1"}), "needsReview"); len(nr) != 0 {
		t.Errorf("needsReview = %v, want []", nr)
	}
}

// P1-PIPE-N02 (+ N09): permanent audio-model failures: 1 call, FAILED, no records. After the
// 400 row, resetting the fake and re-triggering recovers with the expected records.
func TestQA_Pipeline_TranscribePermanentFailures(t *testing.T) {
	for _, mode := range []string{fakegemini.Mode500, fakegemini.Mode400, fakegemini.ModeEmpty, fakegemini.ModeBlocked} {
		t.Run(mode, func(t *testing.T) {
			app, api, fg := qaApp(t)
			date := "2026-12-03"
			qaMustUpload(t, api.URL, 0, date+"T10:00:00+05:30", qaFx(t, "hi-credit-suresh").AudioMarker())
			_ = fg.Inject(fakegemini.Failure{Mode: mode, Count: 1, Model: config.DefaultAudioModel})
			job := app.Process(context.Background(), "shop-1", date)
			if c := qaCalls(fg); c["transcribe"] != 1 || c["extract"] != 0 {
				t.Errorf("calls = %v, want transcribe 1, extract 0", c)
			}
			qaAssertFailedNoRecords(t, app, job, date)
			if mode != fakegemini.Mode400 {
				return
			}
			fg.Reset()
			job = app.Process(context.Background(), "shop-1", date)
			if job.State != "DONE" || qaRecordsForShop(app, "shop-1") != 3 {
				t.Fatalf("retry after failure: state %s, records %d, want DONE with 3", job.State, qaRecordsForShop(app, "shop-1"))
			}
			for _, s := range qaChunkStatuses(app, "shop-1") {
				if s != "DONE" {
					t.Errorf("chunk %s after recovery, want DONE", s)
				}
			}
		})
	}
}

// P1-PIPE-N04: extraction failures on the text model: FAILED, no records, no chunk DONE.
func TestQA_Pipeline_ExtractFailures(t *testing.T) {
	rows := []struct {
		mode  string
		count int
	}{{fakegemini.Mode500, 1}, {fakegemini.Mode400, 1}, {fakegemini.ModeEmpty, 1}, {fakegemini.ModeBlocked, 1}, {fakegemini.ModeInvalidJSON, 2}}
	for _, r := range rows {
		t.Run(r.mode, func(t *testing.T) {
			app, api, fg := qaApp(t)
			date := "2026-12-03"
			qaMustUpload(t, api.URL, 0, date+"T10:00:00+05:30", qaFx(t, "hi-credit-suresh").AudioMarker())
			_ = fg.Inject(fakegemini.Failure{Mode: r.mode, Count: r.count, Model: config.DefaultTextModel})
			job := app.Process(context.Background(), "shop-1", date)
			qaAssertFailedNoRecords(t, app, job, date)
		})
	}
}

// P1-PIPE-N07: a failure on the 2nd of 3 chunks fails the whole session; the 3rd chunk is not
// sent and nothing is extracted from the partial transcript.
func TestQA_Pipeline_FailureMidSession(t *testing.T) {
	app, api, fg := qaApp(t)
	date := "2026-12-04"
	for i, n := range []string{"hi-credit-suresh", "bn-credit-ramesh", "hi-unclear-amount"} {
		qaMustUpload(t, api.URL, i, date+"T10:0"+itoa(i)+":00+05:30", qaFx(t, n).AudioMarker())
	}
	_ = fg.Inject(fakegemini.Failure{Mode: fakegemini.ModeDelay, Count: 1, DelayMS: 1, Model: config.DefaultAudioModel})
	_ = fg.Inject(fakegemini.Failure{Mode: fakegemini.Mode400, Count: 1, Model: config.DefaultAudioModel})
	job := app.Process(context.Background(), "shop-1", date)
	if c := qaCalls(fg); c["transcribe"] != 2 || c["extract"] != 0 {
		t.Errorf("calls = %v, want transcribe 2, extract 0", c)
	}
	qaAssertFailedNoRecords(t, app, job, date)
}

// P1-PIPE-N14: model output that fails validation (ADR-021) fails the session with zero
// records, even when only one record of the answer is invalid. Stub LLM: excerpts are in the
// transcript, so the evidence check cannot hide the validation step.
func TestQA_Pipeline_InvalidExtractionWritesNothing(t *testing.T) {
	ex := qaFx(t, "hi-credit-suresh").Expected
	good := ex.Khata[0]
	loan, conf := good, good
	loan.Type = "LOAN"
	conf.Confidence = 1.5
	fb := ex.Feedback[0]
	fb.Category = "FOOD"
	rows := map[string]llm.Extraction{
		"khata type LOAN":         {Khata: []llm.Khata{loan}},
		"khata confidence 1.5":    {Khata: []llm.Khata{conf}},
		"feedback category FOOD":  {Feedback: []llm.Feedback{fb}},
		"one valid + one invalid": {Khata: []llm.Khata{good, loan}, Demand: ex.Demand},
	}
	for name, out := range rows {
		t.Run(name, func(t *testing.T) {
			app, api, _ := qaApp(t)
			app.LLM = qaStubLLM{ex: out}
			date := "2026-12-05"
			qaMustUpload(t, api.URL, 0, date+"T10:00:00+05:30", qaFx(t, "hi-credit-suresh").AudioMarker())
			job := app.Process(context.Background(), "shop-1", date)
			qaAssertFailedNoRecords(t, app, job, date)
		})
	}
}

// P1-PIPE-N23: processing shop-2 never touches shop-1 chunks or records.
func TestQA_Pipeline_ShopIsolation(t *testing.T) {
	app, api, fg := qaApp(t)
	qaSeedShop2(app)
	date := "2026-12-06"
	qaMustUpload(t, api.URL, 0, date+"T10:00:00+05:30", qaFx(t, "hi-credit-suresh").AudioMarker())
	p := filepath.Join(t.TempDir(), "s2.webm")
	_ = os.WriteFile(p, qaFx(t, "bn-credit-ramesh").AudioMarker(), 0o644)
	app.S.Mu.Lock()
	app.S.Chunks["s2-chunk"] = &store.Chunk{ID: "s2-chunk", DeviceID: "device-2", ShopID: "shop-2", Codec: "audio/webm", Path: p,
		StartedAt: time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC), Status: "RECEIVED", Date: date}
	app.S.Mu.Unlock()
	job := app.Process(context.Background(), "shop-2", date)
	if job.State != "DONE" {
		t.Fatalf("shop-2 job = %+v", job)
	}
	if c := qaCalls(fg); c["transcribe"] != 1 {
		t.Errorf("transcribe calls = %d, want 1 (shop-2 chunk only)", c["transcribe"])
	}
	for _, s := range qaChunkStatuses(app, "shop-1") {
		if s != "RECEIVED" {
			t.Errorf("shop-1 chunk status %s, want RECEIVED", s)
		}
	}
	if n := qaRecordsForShop(app, "shop-1"); n != 0 {
		t.Errorf("shop-1 records created: %d", n)
	}
	if n := qaRecordsForShop(app, "shop-2"); n == 0 {
		t.Errorf("shop-2 records missing")
	}
}
