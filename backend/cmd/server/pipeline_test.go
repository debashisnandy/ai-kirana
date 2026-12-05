package main

// Unit tests of the pipeline steps (pipeline.go) with scripted providers: no network, no fake
// server, no files except the chunk stand-ins.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"voice-book-keeper/backend/internal/llm"
	"voice-book-keeper/backend/internal/store"
	"voice-book-keeper/backend/internal/stt"
)

// scriptSTT returns one result per call (by chunk path) or fails when err is set.
type scriptSTT struct {
	byPath map[string]string
	err    error
	paths  []string
}

func (s *scriptSTT) Transcribe(_ context.Context, path, _, _ string) (stt.Result, error) {
	s.paths = append(s.paths, path)
	if s.err != nil {
		return stt.Result{}, s.err
	}
	return stt.Result{Text: s.byPath[path], Language: "hi-IN"}, nil
}
func (s *scriptSTT) IsMock() bool { return false }

// scriptLLM returns a fixed extraction or error.
type scriptLLM struct {
	ex    llm.Extraction
	err   error
	calls int
}

func (l *scriptLLM) Extract(context.Context, string, string) (llm.Extraction, error) {
	l.calls++
	return l.ex, l.err
}
func (l *scriptLLM) Chat(context.Context, string, []llm.Turn, string) (string, []string, error) {
	return "", nil, nil
}
func (l *scriptLLM) IsMock() bool { return false }

const day = "2026-12-04"

func pipelineApp(t *testing.T, s *scriptSTT, l *scriptLLM) *App {
	st := seedStore()
	t0 := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	// Uploaded out of order: seq 2 starts later than seq 1.
	st.Chunks["chunk-b"] = &store.Chunk{ID: "chunk-b", ShopID: "shop-1", Date: day, Status: "RECEIVED", Path: "/b", Codec: "audio/webm", ChunkSeq: 2, StartedAt: t0.Add(time.Minute)}
	st.Chunks["chunk-a"] = &store.Chunk{ID: "chunk-a", ShopID: "shop-1", Date: day, Status: "RECEIVED", Path: "/a", Codec: "audio/webm", ChunkSeq: 1, StartedAt: t0}
	return &App{S: st, STT: s, LLM: l, DataDir: t.TempDir()}
}

func amt(v float64) *float64 { return &v }

func suresh(a float64, ex string) llm.Khata {
	return llm.Khata{CustomerName: "Suresh", Type: "CREDIT", Items: []llm.KhataItem{{Name: "atta"}}, Amount: amt(a), Excerpt: ex, Confidence: 0.9}
}

func TestPipeline_HappyPathOrderAndPending(t *testing.T) {
	s := &scriptSTT{byPath: map[string]string{"/a": "[A/customer] one", "/b": "[B/shopkeeper] 300 रुपये लिख दिए\n"}}
	l := &scriptLLM{ex: llm.Extraction{Khata: []llm.Khata{suresh(300, "300 रुपये लिख दिए")}}}
	app := pipelineApp(t, s, l)
	job := app.Process(context.Background(), "shop-1", day)

	if job.State != "DONE" || job.Total != 2 || job.Processed != 2 || !strings.HasPrefix(*job.Message, "Processed") {
		t.Fatalf("job %+v msg %q", job, *job.Message)
	}
	if strings.Join(s.paths, ",") != "/a,/b" {
		t.Fatalf("chunks transcribed out of recording order: %v", s.paths)
	}
	if len(app.S.Khata) != 1 {
		t.Fatalf("khata %d", len(app.S.Khata))
	}
	for _, k := range app.S.Khata {
		if k.Confirmed || !k.NeedsReview { // ADR-018
			t.Fatalf("khata must be pending: %+v", k)
		}
	}
	for _, sess := range app.S.Sessions {
		if *sess.Status != "DONE" || *sess.Transcript != "[A/customer] one\n[B/shopkeeper] 300 रुपये लिख दिए" {
			t.Fatalf("session %q transcript %q", *sess.Status, *sess.Transcript)
		}
	}
	for _, c := range app.S.Chunks {
		if c.Status != "DONE" {
			t.Fatalf("chunk %s %s", c.ID, c.Status)
		}
	}
}

// D-19 / QA decision 6: a failed re-run keeps the records and transcript of the last good run.
func TestPipeline_FailedRerunKeepsEarlierRecords(t *testing.T) {
	s := &scriptSTT{byPath: map[string]string{"/a": "[B/shopkeeper] 300 रुपये", "/b": ""}}
	l := &scriptLLM{ex: llm.Extraction{Khata: []llm.Khata{suresh(300, "300 रुपये")}, Demand: []llm.Demand{{ItemName: "Maggi", Excerpt: "x", Confidence: 0.9}}}}
	app := pipelineApp(t, s, l)
	app.Process(context.Background(), "shop-1", day)
	before := len(app.S.Khata) + len(app.S.Demand)

	for _, mode := range []string{"stt", "llm"} {
		s.err, l.err = nil, nil
		if mode == "stt" {
			s.err = errors.New("503 from gemini")
		} else {
			l.err = errors.New("blocked")
		}
		job := app.Process(context.Background(), "shop-1", day)
		if job.State != "FAILED" || !strings.HasPrefix(*job.Message, "Failed") {
			t.Fatalf("%s: job %s %q", mode, job.State, *job.Message)
		}
		if got := len(app.S.Khata) + len(app.S.Demand); got != before {
			t.Fatalf("%s: records %d, want %d kept", mode, got, before)
		}
		for _, sess := range app.S.Sessions {
			if *sess.Status != "FAILED" || sess.Transcript == nil || *sess.Transcript == "" {
				t.Fatalf("%s: session %q transcript lost", mode, *sess.Status)
			}
		}
		for _, c := range app.S.Chunks {
			if c.Status != "FAILED" {
				t.Fatalf("%s: chunk %s %s", mode, c.ID, c.Status)
			}
		}
	}
	// Recovery: next good run replaces the pending rows, no duplicates.
	s.err, l.err = nil, nil
	if job := app.Process(context.Background(), "shop-1", day); job.State != "DONE" || len(app.S.Khata) != 1 {
		t.Fatalf("recovery: %s khata %d", job.State, len(app.S.Khata))
	}
}

// An invalid extraction is a failure, not partial data.
func TestPipeline_InvalidExtractionFails(t *testing.T) {
	bad := suresh(300, "x")
	bad.Type = "LOAN"
	app := pipelineApp(t, &scriptSTT{byPath: map[string]string{}}, &scriptLLM{ex: llm.Extraction{Khata: []llm.Khata{bad}}})
	if job := app.Process(context.Background(), "shop-1", day); job.State != "FAILED" || len(app.S.Khata) != 0 {
		t.Fatalf("job %s khata %d", job.State, len(app.S.Khata))
	}
}

// A date with no chunks reports 0/0 (with Gemini providers: nothing to transcribe).
func TestPipeline_EmptyDate(t *testing.T) {
	l := &scriptLLM{}
	app := pipelineApp(t, &scriptSTT{}, l)
	job := app.Process(context.Background(), "shop-1", "2026-12-01")
	if job.Total != 0 || job.Processed != 0 || job.State != "DONE" {
		t.Fatalf("job %d/%d %s", job.Processed, job.Total, job.State)
	}
}

// Approved and rejected rows survive re-runs and are not added again (no double dues).
func TestPipeline_OwnerActionsPreserved(t *testing.T) {
	l := &scriptLLM{ex: llm.Extraction{
		Khata:  []llm.Khata{suresh(300, "300 रुपये"), suresh(50, "50 रुपये")},
		Demand: []llm.Demand{{ItemName: "Maggi", Excerpt: "Maggi", Confidence: 0.9}},
	}}
	app := pipelineApp(t, &scriptSTT{byPath: map[string]string{}}, l)
	app.Process(context.Background(), "shop-1", day)
	for _, k := range app.S.Khata {
		if *k.Amount == 300 {
			k.Confirmed, k.NeedsReview = true, false
		} else {
			k.Dismissed = true
		}
	}
	for _, d := range app.S.Demand {
		d.Status = "FULFILLED"
	}
	app.Process(context.Background(), "shop-1", day)
	if len(app.S.Khata) != 2 || len(app.S.Demand) != 1 {
		t.Fatalf("khata %d demand %d, want 2 and 1", len(app.S.Khata), len(app.S.Demand))
	}
	// Owner edited the approved amount: the re-extracted 300 must not come back as a new row.
	for _, k := range app.S.Khata {
		if k.Confirmed {
			k.Amount = amt(310)
		}
	}
	app.Process(context.Background(), "shop-1", day)
	// Same content ID as the approved row: the owner's correction stands, no duplicate due.
	if len(app.S.Khata) != 2 {
		t.Fatalf("khata %d, want 2 (edited approval not duplicated)", len(app.S.Khata))
	}
}

func TestRecordID_StableAndDistinct(t *testing.T) {
	a := RecordID("khata", "s", "CREDIT", "suresh", "300.00", "x")
	if a != RecordID("khata", "s", "CREDIT", "suresh", "300.00", "x") || !strings.HasPrefix(a, "khata-s-") {
		t.Fatal(a)
	}
	if a == RecordID("khata", "s", "CREDIT", "suresh", "300.00", "y") || a == RecordID("khata", "s", "CREDITx", "suresh", "300.00", "x") {
		t.Fatal("different content must give different IDs")
	}
	// Field separator: ("ab","c") and ("a","bc") differ.
	if RecordID("p", "s", "ab", "c") == RecordID("p", "s", "a", "bc") {
		t.Fatal("parts must be separated")
	}
}

// D-3: long multi-byte excerpts are cut on a character boundary.
func TestPipeline_ExcerptRuneSafe(t *testing.T) {
	long := strings.Repeat("টাকা", 120)
	l := &scriptLLM{ex: llm.Extraction{Khata: []llm.Khata{suresh(1, long)}}}
	app := pipelineApp(t, &scriptSTT{byPath: map[string]string{}}, l)
	app.Process(context.Background(), "shop-1", day)
	for _, k := range app.S.Khata {
		if !utf8.ValidString(k.Excerpt) || utf8.RuneCountInString(k.Excerpt) != MaxExcerptRunes {
			t.Fatalf("excerpt runes %d valid %v", utf8.RuneCountInString(k.Excerpt), utf8.ValidString(k.Excerpt))
		}
	}
}

func TestOrderChunks(t *testing.T) {
	t0 := time.Now()
	cs := []*store.Chunk{{ID: "c", StartedAt: t0, ChunkSeq: 2}, {ID: "b", StartedAt: t0, ChunkSeq: 1}, {ID: "a", StartedAt: t0.Add(-time.Second), ChunkSeq: 9}, {ID: "d", StartedAt: t0, ChunkSeq: 2}}
	var ids []string
	for _, c := range OrderChunks(cs) {
		ids = append(ids, c.ID)
	}
	if strings.Join(ids, "") != "abcd" {
		t.Fatal(ids)
	}
	if cs[0].ID != "c" {
		t.Fatal("input must not be reordered")
	}
}

func TestFinishJob(t *testing.T) {
	j := &store.Job{}
	finishJob(j, 2, 1, false, time.Now())
	if j.State != "FAILED" || !strings.Contains(*j.Message, "1 of 2") || j.FinishedAt == nil {
		t.Fatalf("%+v %q", j, *j.Message)
	}
	finishJob(j, 2, 0, true, time.Now())
	if j.State != "DONE" || !strings.Contains(*j.Message, "mock=true") {
		t.Fatalf("%+v", j)
	}
}
