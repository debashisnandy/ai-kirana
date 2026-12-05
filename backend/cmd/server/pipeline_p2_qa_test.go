package main

// QA gate P2 (qa/p2/test-plan.md v2, cases P2-PIPE-D01…D08, N01…N11): the pipeline against the
// fake (real Gemini code path) or stub providers. No real waits (gemini.WithSleeper).

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/fakegemini"
	"voice-book-keeper/backend/internal/gemini"
	"voice-book-keeper/backend/internal/llm"
	"voice-book-keeper/backend/internal/store"
	"voice-book-keeper/backend/internal/stt"
)

func p2FirstPending(t *testing.T, base string) map[string]any {
	t.Helper()
	l := qaList(p2Mut(t, base, `{ needsReview(shopId:"shop-1"){ id amount confirmed needsReview customer{name} } }`, nil), "needsReview")
	if len(l) == 0 {
		t.Fatal("needsReview is empty")
	}
	return l[0].(map[string]any)
}

// P2-PIPE-D01: re-processing is idempotent on the Gemini path; the approved row is kept, dues not doubled.
func TestQA_P2_PIPE_D01_ReprocessIdempotent(t *testing.T) {
	e := p2FakeApp(t)
	p2Upload(t, e.Base, 0, p2At(0), p2Suresh)
	if j := p2Trigger(t, e.Base, p2Day); j["state"] != "DONE" {
		t.Fatalf("run 1: %v", j)
	}
	k := p2FirstPending(t, e.Base)
	p2Confirm(t, e.Base, k["id"].(string), "KHATA")
	before := p2Keys(p2Records(e.App, "shop-1"))
	if j := p2Trigger(t, e.Base, p2Day); j["state"] != "DONE" {
		t.Fatalf("run 2: %v", j)
	}
	if after := p2Keys(p2Records(e.App, "shop-1")); fmt.Sprint(after) != fmt.Sprint(before) {
		t.Errorf("record IDs changed:\n before %v\n after  %v", before, after)
	}
	e.App.S.Mu.Lock()
	row := e.App.S.Khata[k["id"].(string)]
	ok := row != nil && row.Confirmed && row.Amount != nil && *row.Amount == 300
	e.App.S.Mu.Unlock()
	if !ok {
		t.Errorf("approved row changed: %+v", row)
	}
	if due, _ := p2DueOf(p2Dues(t, e.Base), "Suresh"); due != 300 {
		t.Errorf("Suresh due %v, want 300", due)
	}
	if c := qaCalls(e.FG); c["transcribe"] != 2 || c["extract"] != 2 {
		t.Errorf("model calls %v, want 2 transcribe + 2 extract", c)
	}
}

// P2-PIPE-D02: a chunk uploaded after the first run is transcribed by the re-run.
func TestQA_P2_PIPE_D02_LateChunk(t *testing.T) {
	e := p2FakeApp(t)
	p2Upload(t, e.Base, 0, p2At(0), p2Suresh)
	p2Trigger(t, e.Base, p2Day)
	e.FG.Reset()
	p2Upload(t, e.Base, 1, p2At(5), p2Silence)
	j := p2Trigger(t, e.Base, p2Day)
	if j["state"] != "DONE" || j["totalChunks"] != 2.0 || j["processedChunks"] != 2.0 {
		t.Errorf("job %v", j)
	}
	if c := qaCalls(e.FG); c["transcribe"] != 2 {
		t.Errorf("run 2 transcribe calls %d, want 2", c["transcribe"])
	}
	s := p2Session(e.App, p2Day)
	if s == nil || len(s.AudioChunkIds) != 2 {
		t.Fatalf("session %+v", s)
	}
	e.App.S.Mu.Lock()
	defer e.App.S.Mu.Unlock()
	for _, id := range s.AudioChunkIds {
		if c := e.App.S.Chunks[id]; c.Status != "DONE" {
			t.Errorf("chunk %s %s", id, c.Status)
		}
	}
}

// P2-PIPE-D03: chunks are transcribed in recording order: instant, then seq, then ID.
func TestQA_P2_PIPE_D03_ChunkOrder(t *testing.T) {
	ist, _ := time.LoadLocation("Asia/Kolkata")
	s := &p2STT{text: func(p string) string {
		b := p[strings.LastIndex(p, "seed-")+5 : strings.LastIndex(p, ".webm")]
		return "[A/customer] " + b + "\n"
	}}
	app, base := p2StubApp(t, s, p2FixedLLM(llm.Extraction{}))
	g1 := time.Date(2026, 12, 5, 9, 0, 0, 0, ist)
	p2SeedChunk(t, app, "a1", 1, g1, p2Day)
	p2SeedChunk(t, app, "z1", 0, g1, p2Day)
	p2SeedChunk(t, app, "a2", 3, time.Date(2026, 12, 5, 10, 0, 0, 0, ist), p2Day)
	p2SeedChunk(t, app, "z2", 2, time.Date(2026, 12, 5, 4, 30, 0, 0, time.UTC), p2Day)
	g3 := time.Date(2026, 12, 5, 11, 0, 0, 0, ist)
	p2SeedChunk(t, app, "chunk-b", 4, g3, p2Day)
	p2SeedChunk(t, app, "chunk-a", 4, g3, p2Day)
	p2Trigger(t, base, p2Day)
	var order []string
	for _, p := range s.calls() {
		order = append(order, p[strings.LastIndex(p, "seed-")+5:strings.LastIndex(p, ".webm")])
	}
	want := "[z1 a1 z2 a2 chunk-a chunk-b]"
	if len(order) != 6 || fmt.Sprint(order) != want {
		t.Errorf("transcribe order %v (%d calls), want %s", order, len(order), want)
	}
	if tr := p2Str(p2Session(app, p2Day).Transcript); !strings.HasPrefix(tr, "[A/customer] z1\n[A/customer] a1\n[A/customer] z2") {
		t.Errorf("transcript order %q", tr)
	}
}

// P2-PIPE-D04: the shop language is passed as a hint; without one, no hint sentence.
func TestQA_P2_PIPE_D04_LanguageHint(t *testing.T) {
	e := p2FakeApp(t)
	p2Upload(t, e.Base, 0, p2At(0), []byte("real-bytes-xyz"))
	if j := p2Trigger(t, e.Base, p2Day); j["state"] != "DONE" {
		t.Fatalf("%v", j)
	}
	seen := e.Rec.all()
	if len(seen) == 0 || !strings.Contains(seen[0].Body, "preferred language is bn-IN") {
		t.Errorf("(a) transcribe prompt lacks the bn-IN hint")
	}
	if l := p2Str(p2Session(e.App, p2Day).Language); l != "bn-IN" {
		t.Errorf("(a) session language %q", l)
	}

	e2 := p2FakeApp(t)
	e2.App.S.Mu.Lock()
	e2.App.S.Shops["shop-1"].PreferredLanguage = ""
	e2.App.S.Mu.Unlock()
	p2Upload(t, e2.Base, 0, p2At(0), []byte("real-bytes-xyz"))
	if j := p2Trigger(t, e2.Base, p2Day); j["state"] != "DONE" {
		t.Fatalf("(b) %v", j)
	}
	seen = e2.Rec.all()
	if len(seen) == 0 || strings.Contains(seen[0].Body, "preferred language") {
		t.Errorf("(b) hint sentence sent without a shop language")
	}
	if l := p2Str(p2Session(e2.App, p2Day).Language); l == "" || l == "unknown" || l == "<nil>" {
		t.Errorf("(b) session language %q, want the model's", l)
	}
}

// P2-PIPE-D05: a date with no chunks: DONE 0/0, no model call, no records; empty session (Q-20).
func TestQA_P2_PIPE_D05_EmptyDate(t *testing.T) {
	e := p2FakeApp(t)
	j := p2Trigger(t, e.Base, "2026-12-06")
	if j["state"] != "DONE" || j["processedChunks"] != 0.0 || j["totalChunks"] != 0.0 || j["message"] != "Processed 1 session(s) (mock=false)" {
		t.Errorf("job %v", j)
	}
	if len(e.FG.Requests()) != 0 || qaRecordsForShop(e.App, "shop-1") != 0 {
		t.Errorf("model calls %d records %d", len(e.FG.Requests()), qaRecordsForShop(e.App, "shop-1"))
	}
	l := qaList(p2Mut(t, e.Base, `{ transcripts(shopId:"shop-1", date:"2026-12-06"){ id transcript status } }`, nil), "transcripts")
	if len(l) != 1 || dig(l[0], "transcript") != "" || dig(l[0], "status") != "DONE" {
		t.Errorf("transcripts %v, want one DONE session with transcript \"\"", l)
	}
}

// P2-PIPE-D06: job message, stage and finishedAt for DONE and FAILED runs (D-19).
func TestQA_P2_PIPE_D06_JobMessage(t *testing.T) {
	e := p2FakeApp(t)
	p2Upload(t, e.Base, 0, p2At(0), p2Suresh)
	if j := p2Trigger(t, e.Base, p2Day); !strings.HasPrefix(fmt.Sprint(j["message"]), "Processed") {
		t.Errorf("DONE message %v", j["message"])
	}
	p2Upload(t, e.Base, 0, "2026-12-06T10:00:00+05:30", p2Ramesh)
	_ = e.FG.Inject(fakegemini.Failure{Mode: "400", Count: 1, Model: config.DefaultAudioModel})
	j := p2Trigger(t, e.Base, "2026-12-06")
	want := "Failed: 1 of 1 session(s); earlier results kept; retry later (mock=false)"
	if j["state"] != "FAILED" || j["message"] != want || j["stage"] != "report" || j["finishedAt"] == nil {
		t.Errorf("FAILED job %v", j)
	}
	ps := dig(p2Mut(t, e.Base, `{ processingStatus(shopId:"shop-1", date:"2026-12-06"){ state message } }`, nil), "data", "processingStatus")
	lj := dig(p2Mut(t, e.Base, `{ dashboard(shopId:"shop-1", date:"2026-12-06"){ lastJob{ state message } } }`, nil), "data", "dashboard", "lastJob")
	if dig(ps, "state") != "FAILED" || dig(ps, "message") != want || dig(lj, "state") != "FAILED" {
		t.Errorf("processingStatus %v lastJob %v", ps, lj)
	}
}

func p2Kh(name string, amount *float64, ex string) llm.Khata {
	return llm.Khata{CustomerName: name, Type: "CREDIT", Items: []llm.KhataItem{{Name: "atta"}}, Amount: amount, Excerpt: ex, Confidence: 0.9}
}

// p2RunIDs sets the stub extraction, runs the date and returns the khata IDs.
func p2RunIDs(t *testing.T, app *App, base string, l *p2LLM, ks ...llm.Khata) []string {
	t.Helper()
	l.setEx(llm.Extraction{Khata: ks})
	p2Trigger(t, base, p2Day)
	return p2KhataIDs(app)
}

// P2-PIPE-D07: record IDs are content hashes: stable for the same record, distinct otherwise (D-23).
func TestQA_P2_PIPE_D07_ContentHashIDs(t *testing.T) {
	l := p2FixedLLM(llm.Extraction{})
	app, base := p2StubApp(t, p2NewSTT("[A/customer] x\n"), l)
	p2SeedChunk(t, app, "c0", 0, time.Date(2026, 12, 5, 5, 0, 0, 0, time.UTC), p2Day)
	k1, k2 := p2Kh("Suresh", p2F(300), "e1"), p2Kh("Ramesh", p2F(200), "e2")
	a := p2RunIDs(t, app, base, l, k1, k2)
	b := p2RunIDs(t, app, base, l, k2, k1)
	if fmt.Sprint(a) != fmt.Sprint(b) || len(a) != 2 {
		t.Errorf("order changed IDs: %v vs %v", a, b)
	}
	base1 := p2RunIDs(t, app, base, l, k1)[0]
	same := map[string]llm.Khata{}
	v := k1
	v.Confidence = 0.3
	same["confidence"] = v
	v = k1
	v.Items = []llm.KhataItem{{Name: "rice", Quantity: "2"}}
	same["items"] = v
	v = k1
	v.DueHint = p2Str2("monday")
	same["dueHint"] = v
	v = k1
	v.CustomerName = "suresh"
	same["customer case"] = v
	for name, kv := range same {
		if id := p2RunIDs(t, app, base, l, kv)[0]; id != base1 {
			t.Errorf("%s changed the ID", name)
		}
	}
	diff := map[string]llm.Khata{}
	v = k1
	v.Amount = p2F(301)
	diff["amount"] = v
	v = k1
	v.CustomerName = "Mahesh"
	diff["customer"] = v
	v = k1
	v.Type = "PAYMENT"
	diff["type"] = v
	v = k1
	v.Excerpt = "e1 other"
	diff["excerpt"] = v
	for name, kv := range diff {
		if id := p2RunIDs(t, app, base, l, kv)[0]; id == base1 {
			t.Errorf("%s did not change the ID", name)
		}
	}
	null := p2RunIDs(t, app, base, l, p2Kh("Suresh", nil, "e1"))[0]
	zero := p2RunIDs(t, app, base, l, p2Kh("Suresh", p2F(0), "e1"))[0]
	if null == zero {
		t.Error("null and 0 amounts share an ID")
	}
	x := p2RunIDs(t, app, base, l, p2Kh("Suresh", p2F(300.004), "e1"))[0]
	t.Logf("record: 300 and 300.004 share an ID: %v", x == base1)
}

func p2Str2(s string) *string { return &s }

// P2-PIPE-D08: express mode wired like main (any key), end to end against the fake.
func TestQA_P2_PIPE_D08_ExpressModeEndToEnd(t *testing.T) {
	fg, url, rec := p2NewFake(t)
	_ = fg
	cfg, err := config.Load(func(k string) string {
		return map[string]string{"GEMINI_API_KEY": "any-key", "GEMINI_ENDPOINT": url}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	sl := &p2Sleeper{}
	gc := gemini.New(cfg.Gemini, gemini.WithSleeper(sl.sleep))
	app := &App{S: store.New(), STT: stt.New(gc), LLM: llm.New(gc), DataDir: t.TempDir(), GeminiBackend: geminiBackend(cfg.Gemini)}
	SeedDemo(app.S, &store.Shop{ID: "shop-1", Name: "Mondal Store", PreferredLanguage: "bn-IN", Timezone: "Asia/Kolkata", CreatedAt: time.Now()})
	base := httpTest(t, app)
	p2Upload(t, base, 0, p2At(0), p2Suresh)
	if j := p2Trigger(t, base, p2Day); j["state"] != "DONE" {
		t.Fatalf("job %v", j)
	}
	k := p2FirstPending(t, base)
	if dig(k, "customer", "name") != "Suresh" || k["amount"] != 300.0 || k["confirmed"] != false {
		t.Errorf("pending khata %v", k)
	}
	seen := rec.all()
	if len(seen) != 2 {
		t.Errorf("%d model requests, want 2", len(seen))
	}
	for _, s := range seen {
		if strings.Contains(s.Path, "/projects/") || s.Auth != "" || s.APIKey != "any-key" {
			t.Errorf("request %s auth %q key %q", s.Path, s.Auth, s.APIKey)
		}
	}
	resp, err := http.Get(base + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var hz map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&hz)
	if hz["mock"] != false || hz["gemini"] != "fake" {
		t.Errorf("healthz %v", hz)
	}
}

// Hindi fixture lines used by stub extractions.
const (
	p2LineCredit = "सुरेश भाई, 300 रुपये खाते में लिख दिए।"
	p2LineAtta   = "भैया, पाँच किलो आटा और एक पैकेट Maggi देना।"
	p2LineMaggi  = "Maggi तो खत्म हो गई है, कल आएगी।"
	p2LineOil    = "पिछली बार का तेल बहुत अच्छा था।"
)

func p2TwoKhata() llm.Extraction {
	return llm.Extraction{
		Khata:    []llm.Khata{p2Kh("Suresh", p2F(300), p2LineCredit), p2Kh("Suresh", nil, p2LineAtta)},
		Demand:   []llm.Demand{{ItemName: "Maggi", Excerpt: p2LineMaggi, Confidence: 0.9}},
		Feedback: []llm.Feedback{{Category: "QUALITY", Sentiment: "POSITIVE", Text: "oil", Excerpt: p2LineOil, Confidence: 0.85}},
	}
}

// P2-PIPE-N01: a failed re-run keeps earlier records (same IDs) and the transcript (decision 6, D-19).
func TestQA_P2_PIPE_N01_FailedRerunKeepsEverything(t *testing.T) {
	e := p2FakeApp(t)
	e.App.LLM = p2FixedLLM(p2TwoKhata())
	p2Upload(t, e.Base, 0, p2At(0), p2Suresh)
	if j := p2Trigger(t, e.Base, p2Day); j["state"] != "DONE" {
		t.Fatalf("run 1 %v", j)
	}
	var confirmed string
	e.App.S.Mu.Lock()
	for id, k := range e.App.S.Khata {
		if k.Amount != nil {
			confirmed = id
		}
	}
	e.App.S.Mu.Unlock()
	p2Confirm(t, e.Base, confirmed, "KHATA")
	recs := p2Records(e.App, "shop-1")
	s1 := p2Session(e.App, p2Day)
	dues := fmt.Sprint(p2Dues(t, e.Base))
	_ = e.FG.Inject(fakegemini.Failure{Mode: "400", Count: 1, Model: config.DefaultAudioModel})
	if j := p2Trigger(t, e.Base, p2Day); j["state"] != "FAILED" {
		t.Errorf("run 2 %v", j)
	}
	if got := p2Records(e.App, "shop-1"); fmt.Sprint(got) != fmt.Sprint(recs) {
		t.Errorf("records changed by a failed run:\n before %v\n after  %v", p2Keys(recs), p2Keys(got))
	}
	s2 := p2Session(e.App, p2Day)
	if p2Str(s2.Transcript) != p2Str(s1.Transcript) || p2Str(s2.Language) != p2Str(s1.Language) || p2Str(s2.Status) != "FAILED" {
		t.Errorf("session after failure: transcript kept=%v language %q status %q", p2Str(s2.Transcript) == p2Str(s1.Transcript), p2Str(s2.Language), p2Str(s2.Status))
	}
	e.App.S.Mu.Lock()
	for _, id := range s2.AudioChunkIds {
		if c := e.App.S.Chunks[id]; c.Status != "FAILED" {
			t.Errorf("chunk %s %s", id, c.Status)
		}
	}
	e.App.S.Mu.Unlock()
	if d := fmt.Sprint(p2Dues(t, e.Base)); d != dues {
		t.Errorf("dues changed: %s → %s", dues, d)
	}
	qaAssertNoSampleData(t, e.App)
	e.FG.Reset()
	if j := p2Trigger(t, e.Base, p2Day); j["state"] != "DONE" {
		t.Errorf("run 3 %v", j)
	}
	if got := p2Keys(p2Records(e.App, "shop-1")); fmt.Sprint(got) != fmt.Sprint(p2Keys(recs)) {
		t.Errorf("run 3 IDs %v, want %v", got, p2Keys(recs))
	}
}

// p2RecordsOnly strips volatile fields for comparing record sets across runs.
func p2Comparable(app *App) string {
	m := p2Records(app, "shop-1")
	return fmt.Sprint(p2Keys(m))
}

// P2-PIPE-N02: every kind of failed re-run keeps earlier records and transcript (D-19).
func TestQA_P2_PIPE_N02_FailedRerunVariants(t *testing.T) {
	type row struct {
		name   string
		inject func(e *p2FakeEnv)
		check  func(t *testing.T, log []fakegemini.RequestLog)
		stub   bool
	}
	count := func(log []fakegemini.RequestLog, kind string, status int) int {
		n := 0
		for _, r := range log {
			if r.Kind == kind && (status == 0 || r.Status == status) {
				n++
			}
		}
		return n
	}
	rows := []row{
		{"503x3 audio", func(e *p2FakeEnv) {
			_ = e.FG.Inject(fakegemini.Failure{Mode: "503", Count: 3, Model: config.DefaultAudioModel})
		}, func(t *testing.T, l []fakegemini.RequestLog) {
			if count(l, "transcribe", 503) != 3 {
				t.Errorf("503 served %d times", count(l, "transcribe", 503))
			}
		}, false},
		{"500 text", func(e *p2FakeEnv) {
			_ = e.FG.Inject(fakegemini.Failure{Mode: "500", Count: 1, Model: config.DefaultTextModel})
		}, func(t *testing.T, l []fakegemini.RequestLog) {
			if count(l, "extract", 500) != 1 {
				t.Errorf("500 not served: %v", l)
			}
		}, false},
		{"invalid_json x2 text", func(e *p2FakeEnv) {
			_ = e.FG.Inject(fakegemini.Failure{Mode: "invalid_json", Count: 2, Model: config.DefaultTextModel})
		}, func(t *testing.T, l []fakegemini.RequestLog) {
			if count(l, "extract", 0) != 2 {
				t.Errorf("extract calls %d, want 2", count(l, "extract", 0))
			}
		}, false},
		{"blocked text", func(e *p2FakeEnv) {
			_ = e.FG.Inject(fakegemini.Failure{Mode: "blocked", Count: 1, Model: config.DefaultTextModel})
		}, func(t *testing.T, l []fakegemini.RequestLog) {
			if count(l, "extract", 200) != 1 {
				t.Errorf("blocked answer not served: %v", l)
			}
		}, false},
		{"invalid feedback category (stub)", nil, nil, true},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			e := p2FakeApp(t)
			var stub *p2LLM
			if r.stub {
				stub = p2FixedLLM(p2TwoKhata())
				e.App.LLM = stub
			}
			p2Upload(t, e.Base, 0, p2At(0), p2Suresh)
			if j := p2Trigger(t, e.Base, p2Day); j["state"] != "DONE" {
				t.Fatalf("run 1 %v", j)
			}
			p2Confirm(t, e.Base, p2FirstPending(t, e.Base)["id"].(string), "KHATA")
			before, tr := p2Records(e.App, "shop-1"), p2Str(p2Session(e.App, p2Day).Transcript)
			e.FG.Reset()
			if r.stub {
				bad := p2TwoKhata()
				bad.Feedback[0].Category = "FOOD"
				stub.setEx(bad)
			} else {
				r.inject(e)
			}
			if j := p2Trigger(t, e.Base, p2Day); j["state"] != "FAILED" {
				t.Errorf("run 2 %v", j)
			}
			if r.check != nil {
				r.check(t, e.FG.Requests())
			}
			if after := p2Records(e.App, "shop-1"); fmt.Sprint(after) != fmt.Sprint(before) {
				t.Errorf("records changed: %v → %v", p2Keys(before), p2Keys(after))
			}
			if got := p2Str(p2Session(e.App, p2Day).Transcript); got != tr {
				t.Errorf("transcript changed")
			}
			qaAssertNoSampleData(t, e.App)
		})
	}
}

// p2OwnerRun1 sets up run 1 of N03/N04: khata A, B, C; demand D1, D2; feedback F1, F2.
func p2OwnerRun1(t *testing.T) (*App, string, *p2LLM, map[string]string) {
	l := p2FixedLLM(llm.Extraction{
		Khata:  []llm.Khata{p2Kh("Asha", p2F(300), "excerpt A"), p2Kh("Bimal", p2F(200), "excerpt B"), p2Kh("Chandan", p2F(100), "excerpt C")},
		Demand: []llm.Demand{{ItemName: "Maggi", Excerpt: "excerpt D1", Confidence: 0.9}, {ItemName: "Atta", Excerpt: "excerpt D2", Confidence: 0.9}},
		Feedback: []llm.Feedback{{Category: "QUALITY", Sentiment: "POSITIVE", Text: "f1", Excerpt: "excerpt F1", Confidence: 0.9},
			{Category: "PRICE", Sentiment: "NEGATIVE", Text: "f2", Excerpt: "excerpt F2", Confidence: 0.9}},
	})
	app, base := p2StubApp(t, p2NewSTT("[A/customer] x\n"), l)
	p2SeedChunk(t, app, "c0", 0, time.Date(2026, 12, 5, 5, 0, 0, 0, time.UTC), p2Day)
	p2Trigger(t, base, p2Day)
	ids := map[string]string{}
	app.S.Mu.Lock()
	for id, k := range app.S.Khata {
		ids[k.CustomerName[:1]] = id
	}
	for id, d := range app.S.Demand {
		ids["D-"+d.ItemName] = id
	}
	for id, f := range app.S.Feedback {
		ids["F-"+f.Text] = id
	}
	app.S.Mu.Unlock()
	return app, base, l, ids
}

// P2-PIPE-N03: rows the owner acted on are never replaced, duplicated or resurrected.
func TestQA_P2_PIPE_N03_OwnerActionsPreserved(t *testing.T) {
	app, base, _, ids := p2OwnerRun1(t)
	p2Confirm(t, base, ids["A"], "KHATA")
	p2Dismiss(t, base, ids["B"], "KHATA")
	p2Mut(t, base, `mutation($id: ID!){ updateKhataEntry(id:$id, amount:350){ id } }`, map[string]any{"id": ids["C"]})
	p2Mut(t, base, `mutation($id: ID!){ setDemandStatus(id:$id, status:FULFILLED){ id } }`, map[string]any{"id": ids["D-Maggi"]})
	p2Dismiss(t, base, ids["D-Atta"], "DEMAND")
	p2Dismiss(t, base, ids["F-f1"], "FEEDBACK")
	before := p2Records(app, "shop-1")
	p2Trigger(t, base, p2Day)
	after := p2Records(app, "shop-1")
	if len(after) != len(before) {
		t.Errorf("row count %d → %d: %v", len(before), len(after), p2Keys(after))
	}
	for _, k := range []string{"k:" + ids["A"], "k:" + ids["B"], "k:" + ids["C"], "d:" + ids["D-Maggi"], "d:" + ids["D-Atta"], "f:" + ids["F-f1"]} {
		if after[k] != before[k] {
			t.Errorf("owner-acted row %s changed:\n %s\n %s", k, before[k], after[k])
		}
	}
	var f2 map[string]any
	if err := json.Unmarshal([]byte(after["f:"+ids["F-f2"]]), &f2); err != nil {
		t.Errorf("F2 not re-created with the same ID")
	}
	rows := p2Dues(t, base)
	a, _ := p2DueOf(rows, "Asha")
	c, _ := p2DueOf(rows, "Chandan")
	if a != 300 || c != 350 || len(rows) != 2 {
		t.Errorf("dues %v", rows)
	}
}

// P2-PIPE-N04: a re-worded excerpt must not bring back a rejected (or duplicate an approved) credit (D-27).
func TestQA_P2_PIPE_N04_RewordedOwnerRows(t *testing.T) {
	app, base, l, ids := p2OwnerRun1(t)
	p2Confirm(t, base, ids["A"], "KHATA")
	p2Dismiss(t, base, ids["B"], "KHATA")
	p2Mut(t, base, `mutation($id: ID!){ updateKhataEntry(id:$id, amount:350){ id } }`, map[string]any{"id": ids["C"]})
	l.setEx(llm.Extraction{Khata: []llm.Khata{p2Kh("Asha", p2F(300), "excerpt A reworded"), p2Kh("Bimal", p2F(200), "excerpt B reworded"), p2Kh("Chandan", p2F(100), "excerpt C reworded")}})
	p2Trigger(t, base, p2Day)
	app.S.Mu.Lock()
	defer app.S.Mu.Unlock()
	pending := map[string]int{}
	for _, k := range app.S.Khata {
		if !k.Confirmed && !k.Dismissed {
			pending[k.CustomerName]++
		}
	}
	if pending["Asha"] != 0 {
		t.Errorf("approved credit duplicated as pending")
	}
	if pending["Bimal"] != 0 {
		t.Errorf("[D-27] rejected credit (Bimal 200) came back as a new pending row")
	}
	t.Logf("record: edited-approved Chandan (350, model says 100) → %d new pending rows", pending["Chandan"])
}

// P2-PIPE-N05: a second genuine credit (same customer and amount) survives approval of the first (D-26).
func TestQA_P2_PIPE_N05_SecondGenuineCredit(t *testing.T) {
	l := p2FixedLLM(llm.Extraction{Khata: []llm.Khata{p2Kh("Ramesh", p2F(100), "রমেশ ১০০ টাকা সকালে"), p2Kh("Ramesh", p2F(100), "রমেশ আবার ১০০ টাকা")}})
	app, base := p2StubApp(t, p2NewSTT("[A/customer] x\n"), l)
	p2SeedChunk(t, app, "c0", 0, time.Date(2026, 12, 5, 5, 0, 0, 0, time.UTC), p2Day)
	p2Trigger(t, base, p2Day)
	var k1, k2 string
	app.S.Mu.Lock()
	for id, k := range app.S.Khata {
		if strings.Contains(k.Excerpt, "সকালে") {
			k1 = id
		} else {
			k2 = id
		}
	}
	app.S.Mu.Unlock()
	p2Confirm(t, base, k1, "KHATA")
	p2Trigger(t, base, p2Day)
	app.S.Mu.Lock()
	row := app.S.Khata[k2]
	app.S.Mu.Unlock()
	if row == nil || row.Confirmed {
		t.Errorf("[D-26] second ₹100 credit for Ramesh (%s) was deleted by the re-run and not re-added", k2)
	}
	if due, _ := p2DueOf(p2Dues(t, base), "Ramesh"); due != 100 {
		t.Errorf("due %v want 100", due)
	}
}

// P2-PIPE-N06: long Bengali excerpts are stored as 200 runes, valid UTF-8, and IDs are stable (D-3).
func TestQA_P2_PIPE_N06_LongExcerpts(t *testing.T) {
	long := strings.Repeat("টাকাখাতা", 32)[:0] + string([]rune(strings.Repeat("রমেশদাটাকাখাতায়", 20))[:250])
	tr := "[B/shopkeeper] " + long + "\n"
	l := p2FixedLLM(llm.Extraction{
		Khata:    []llm.Khata{p2Kh("Ramesh", nil, long)},
		Demand:   []llm.Demand{{ItemName: "rice", Excerpt: long, Confidence: 0.9}},
		Feedback: []llm.Feedback{{Category: "OTHER", Sentiment: "NEUTRAL", Text: "x", Excerpt: long, Confidence: 0.9}},
	})
	app, base := p2StubApp(t, p2NewSTT(tr), l)
	p2SeedChunk(t, app, "c0", 0, time.Date(2026, 12, 5, 5, 0, 0, 0, time.UTC), p2Day)
	p2Trigger(t, base, p2Day)
	first := p2Keys(p2Records(app, "shop-1"))
	check := func(ex string) {
		if utf8.RuneCountInString(ex) != 200 || !utf8.ValidString(ex) || !strings.Contains(tr, ex) {
			t.Errorf("stored excerpt: %d runes valid=%v substring=%v", utf8.RuneCountInString(ex), utf8.ValidString(ex), strings.Contains(tr, ex))
		}
	}
	app.S.Mu.Lock()
	for _, k := range app.S.Khata {
		check(k.Excerpt)
	}
	for _, d := range app.S.Demand {
		check(d.Excerpt)
	}
	for _, f := range app.S.Feedback {
		check(f.Excerpt)
	}
	app.S.Mu.Unlock()
	p2Trigger(t, base, p2Day)
	if again := p2Keys(p2Records(app, "shop-1")); fmt.Sprint(again) != fmt.Sprint(first) || len(first) != 3 {
		t.Errorf("IDs %v → %v", first, again)
	}
}

// P2-PIPE-N07: a temporary 429 ×2 on transcription recovers with 2 recorded waits and no real wait.
func TestQA_P2_PIPE_N07_TemporaryRecovers(t *testing.T) {
	e := p2FakeApp(t)
	p2Upload(t, e.Base, 0, p2At(0), p2Suresh)
	_ = e.FG.Inject(fakegemini.Failure{Mode: "429", Count: 2, Model: config.DefaultAudioModel})
	start := time.Now()
	j := p2Trigger(t, e.Base, p2Day)
	if j["state"] != "DONE" || qaRecordsForShop(e.App, "shop-1") == 0 {
		t.Errorf("job %v", j)
	}
	if c := qaCalls(e.FG); c["transcribe"] != 3 || e.Sleep.n() != 2 {
		t.Errorf("transcribe %d waits %d", c["transcribe"], e.Sleep.n())
	}
	if time.Since(start) > 5*time.Second {
		t.Errorf("watchdog: took %v", time.Since(start))
	}
}

// P2-PIPE-N08: invalid JSON from the audio model is retried once (D-11).
func TestQA_P2_PIPE_N08_AudioInvalidJSON(t *testing.T) {
	e := p2FakeApp(t)
	p2Upload(t, e.Base, 0, p2At(0), p2Suresh)
	_ = e.FG.Inject(fakegemini.Failure{Mode: "invalid_json", Count: 1, Model: config.DefaultAudioModel})
	if j := p2Trigger(t, e.Base, p2Day); j["state"] != "DONE" || qaCalls(e.FG)["transcribe"] != 2 || qaRecordsForShop(e.App, "shop-1") == 0 {
		t.Errorf("count 1: job %v calls %v", j, qaCalls(e.FG))
	}
	e2 := p2FakeApp(t)
	p2Upload(t, e2.Base, 0, p2At(0), p2Suresh)
	_ = e2.FG.Inject(fakegemini.Failure{Mode: "invalid_json", Count: 2, Model: config.DefaultAudioModel})
	c := qaCalls(e2.FG)
	if j := p2Trigger(t, e2.Base, p2Day); j["state"] != "FAILED" {
		t.Errorf("count 2: job %v", j)
	}
	c = qaCalls(e2.FG)
	if c["transcribe"] != 2 || c["extract"] != 0 || qaRecordsForShop(e2.App, "shop-1") != 0 {
		t.Errorf("count 2: calls %v records %d", c, qaRecordsForShop(e2.App, "shop-1"))
	}
}

// p2ModelDoer answers by model: audio requests get audioAns, text requests textAns (raw bodies).
type p2ModelDoer struct {
	audioAns, textAns string
	audio, text       int
}

func (d *p2ModelDoer) Do(r *http.Request) (*http.Response, error) {
	ans := d.textAns
	if strings.Contains(r.URL.Path, "/models/audio-m:") {
		d.audio++
		ans = d.audioAns
	} else {
		d.text++
	}
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(ans))}, nil
}

func p2Cand(text, finish string) string {
	b, _ := json.Marshal(map[string]any{"candidates": []any{map[string]any{"content": map[string]any{"parts": []any{map[string]any{"text": text}}}, "finishReason": finish}}})
	return string(b)
}

func p2ModelApp(t *testing.T, d gemini.Doer) (*App, string) {
	gc := gemini.New(config.Gemini{Project: "p", Location: "asia-south1", Endpoint: "http://model.test", AudioModel: "audio-m", TextModel: "text-m", StaticToken: "t"},
		gemini.WithHTTP(d), gemini.WithSleeper((&p2Sleeper{}).sleep))
	return p2StubApp(t, stt.New(gc), llm.New(gc))
}

// P2-PIPE-N09: MAX_TOKENS, blocked prompt and empty answers fail the run with no records (Q-19).
func TestQA_P2_PIPE_N09_TruncatedBlockedEmpty(t *testing.T) {
	lines := `{"language":"hi-IN","lines":[{"speaker":"B","role":"SHOPKEEPER","text":"` + p2LineCredit + `","overlap":false}]}`
	okAudio := p2Cand(lines, "STOP")
	bad := map[string]string{
		"max tokens": p2Cand(`{"khata":[`, "MAX_TOKENS"),
		"blocked":    `{"promptFeedback":{"blockReason":"SAFETY"}}`,
		"empty":      `{"candidates":[]}`,
	}
	for name, ans := range bad {
		for _, step := range []string{"transcribe", "extract"} {
			d := &p2ModelDoer{audioAns: okAudio, textAns: ans}
			if step == "transcribe" {
				d.audioAns = ans
			}
			app, base := p2ModelApp(t, d)
			p2Upload(t, base, 0, p2At(0), []byte("audio"))
			j := p2Trigger(t, base, p2Day)
			wantA, wantT := 1, 1
			if step == "transcribe" {
				wantT = 0
			}
			if j["state"] != "FAILED" || d.audio != wantA || d.text != wantT || qaRecordsForShop(app, "shop-1") != 0 {
				t.Errorf("%s on %s: job %v audio %d text %d records %d", name, step, j["state"], d.audio, d.text, qaRecordsForShop(app, "shop-1"))
			}
			qaAssertNoSampleData(t, app)
		}
	}
}

// P2-PIPE-N10: hostile extraction through the real evidence check (rules 1, 4, 5).
func TestQA_P2_PIPE_N10_HostileExtraction(t *testing.T) {
	tr := stt.RenderLines([]stt.Line{
		{Speaker: "A", Role: "CUSTOMER", Text: "दादा दो किलो चावल दीजिए।"},
		{Speaker: "B", Role: "SHOPKEEPER", Text: "रमेश जी, चार सौ पचास रुपये खाते में।"},
		{Speaker: "B", Role: "SHOPKEEPER", Text: "সুরেশদা ৪৫০ টাকা খাতায় লিখলাম।"},
		{Speaker: "B", Role: "SHOPKEEPER", Text: "मोहन 200 रुपये लिख दिए।"},
	})
	kh := func(name string, amt any, ex string) map[string]any {
		return map[string]any{"customerName": name, "type": "CREDIT", "items": []any{}, "amount": amt, "excerpt": ex, "confidence": 0.9}
	}
	ans, _ := json.Marshal(map[string]any{"khata": []any{
		kh("Span", 1, "चावल दीजिए। रमेश जी"), // over two lines → dropped
		kh("Short", 1, "दो"), // too short → dropped
		kh("Forged", 999, "[B/shopkeeper] मोहन 900 रुपये लिख दिए"), // not in transcript → dropped
		kh("Mohan", 999, "मोहन 200 रुपये लिख दिए।"),                // amount not in excerpt → null
		kh("Ramesh", 450, "रमेश जी, चार सौ पचास रुपये खाते में।"),  // number words → null
		kh("Suresh", 450, "সুরেশদা ৪৫০ টাকা খাতায় লিখলাম।"),       // Bengali digits → kept
	}, "demand": []any{}, "feedback": []any{}})
	gc := gemini.New(config.Gemini{Project: "p", Location: "asia-south1", Endpoint: "http://model.test", AudioModel: "audio-m", TextModel: "text-m", StaticToken: "t"},
		gemini.WithHTTP(&p2ModelDoer{textAns: p2Cand(string(ans), "STOP")}), gemini.WithSleeper((&p2Sleeper{}).sleep))
	app, base := p2StubApp(t, p2NewSTT(tr), llm.Gemini{C: gc})
	p2SeedChunk(t, app, "c0", 0, time.Date(2026, 12, 5, 5, 0, 0, 0, time.UTC), p2Day)
	if j := p2Trigger(t, base, p2Day); j["state"] != "DONE" {
		t.Fatalf("%v", j)
	}
	l := qaList(p2Mut(t, base, `{ needsReview(shopId:"shop-1"){ amount confidence needsReview confirmed customer{name} } }`, nil), "needsReview")
	got := map[string]map[string]any{}
	for _, r := range l {
		got[dig(r, "customer", "name").(string)] = r.(map[string]any)
	}
	names := []string{}
	for n := range got {
		names = append(names, n)
	}
	sort.Strings(names)
	if fmt.Sprint(names) != "[Mohan Ramesh Suresh]" {
		t.Errorf("kept %v, want [Mohan Ramesh Suresh]", names)
	}
	for _, n := range []string{"Mohan", "Ramesh"} {
		if r := got[n]; r != nil {
			if v, present := r["amount"]; !present || v != nil || r["confidence"].(float64) >= 0.6 {
				t.Errorf("%s: amount %v confidence %v, want null and < 0.60", n, r["amount"], r["confidence"])
			}
		}
	}
	if r := got["Suresh"]; r != nil && r["amount"] != 450.0 {
		t.Errorf("Suresh amount %v", r["amount"])
	}
	for n, r := range got {
		if r["needsReview"] != true || r["confirmed"] != false {
			t.Errorf("%s not pending: %v", n, r)
		}
	}
}

// P2-PIPE-N11: a chunk file missing on disk fails every run (permanent), earlier results kept.
func TestQA_P2_PIPE_N11_MissingChunkFile(t *testing.T) {
	e := p2FakeApp(t)
	id := p2Upload(t, e.Base, 0, p2At(0), p2Suresh)
	p2Trigger(t, e.Base, p2Day)
	recs, tr := p2Records(e.App, "shop-1"), p2Str(p2Session(e.App, p2Day).Transcript)
	e.App.S.Mu.Lock()
	path := e.App.S.Chunks[id].Path
	e.App.S.Mu.Unlock()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	e.FG.Reset()
	for run := 2; run <= 3; run++ {
		if j := p2Trigger(t, e.Base, p2Day); j["state"] != "FAILED" {
			t.Errorf("run %d %v", run, j)
		}
	}
	if len(e.FG.Requests()) != 0 {
		t.Errorf("model called %d times", len(e.FG.Requests()))
	}
	if fmt.Sprint(p2Records(e.App, "shop-1")) != fmt.Sprint(recs) || p2Str(p2Session(e.App, p2Day).Transcript) != tr {
		t.Error("earlier records or transcript lost")
	}
	_ = context.Background
}
