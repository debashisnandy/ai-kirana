package main

// QA gate P1 (qa/p1/test-plan.md v2), group G2: concurrency. Run with -race in golang:1.22;
// it must also pass without -race in G1 in under 5 s.

import (
	"strings"
	"sync"
	"testing"
	"time"

	"voice-book-keeper/backend/internal/fakegemini"
)

// P1-PIPE-N22: two triggerProcessing calls and three uploads for the same shop/date run at
// the same time. No race, no panic; every upload is stored; a final run is DONE with no
// duplicate khata and all chunks DONE.
//
// Variant "cold": all five requests start together (as written in the review). The triggers
// often finish before any upload exists, so this variant rarely overlaps model calls with
// uploads. Variant "warm" uploads seq 0 first, so both triggers are inside the (200 ms) model
// calls while seq 1 and 2 are uploaded: this is the window where Process reads and writes
// session/chunk state without the store lock (D-2).
func TestQA_Pipeline_ConcurrentTriggerAndUpload(t *testing.T) {
	for _, warm := range []bool{false, true} {
		name := "cold"
		if warm {
			name = "warm"
		}
		t.Run(name, func(t *testing.T) { qaConcurrent(t, warm) })
	}
}

func qaConcurrent(t *testing.T, warm bool) {
	start := time.Now()
	_, api, fg := qaApp(t)
	_ = fg.Inject(fakegemini.Failure{Mode: fakegemini.ModeDelay, Count: 100, DelayMS: 200})
	tok, date := qaToken("shop-1"), "2026-12-05"
	vars := map[string]any{"shopId": "shop-1", "date": date}
	file := func(i int) []byte { return []byte("FIXTURE:hi-credit-suresh" + strings.Repeat(" ", i+1)) }
	codes := make([]int, 3)
	first := 0
	if warm {
		codes[0], _ = qaUpload(t, api.URL, tok, qaFields("shop-1", "device-1", 0, date+"T10:00:00+05:30", file(0)), file(0), false)
		first = 1
	}
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); qaGQL(t, api.URL, tok, qTrigger, vars) }()
	}
	if warm {
		time.Sleep(50 * time.Millisecond) // both triggers are now waiting on the first model call
	}
	for i := first; i < 3; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i], _ = qaUpload(t, api.URL, tok, qaFields("shop-1", "device-1", i, date+"T10:0"+itoa(i)+":00+05:30", file(i)), file(i), false)
		}(i)
	}
	wg.Wait()
	for i, c := range codes {
		if c != 201 {
			t.Errorf("upload %d: %d, want 201", i, c)
		}
	}
	fg.Reset()
	out := qaGQL(t, api.URL, tok, qTrigger, vars)
	if dig(out, "data", "triggerProcessing", "state") != "DONE" {
		t.Fatalf("final run: %v", out)
	}
	nr := qaList(qaGQL(t, api.URL, tok, qNeedsReview, map[string]any{"shopId": "shop-1"}), "needsReview")
	ids, perSession := map[string]bool{}, map[string]int{}
	for _, k := range nr {
		id, _ := dig(k, "id").(string)
		if ids[id] {
			t.Errorf("duplicate khata id %s", id)
		}
		ids[id] = true
		if dig(k, "customer", "name") == "Suresh" {
			sid, _ := dig(k, "sessionId").(string)
			perSession[sid]++
		}
	}
	for sid, n := range perSession {
		if n > 1 {
			t.Errorf("Suresh appears %d times in session %s", n, sid)
		}
	}
	ch := qaList(qaGQL(t, api.URL, tok, `query($shopId: ID!, $date: Date!){ chunks(shopId: $shopId, date: $date){ id status } }`, vars), "chunks")
	if len(ch) != 3 {
		t.Fatalf("chunks = %v, want 3", ch)
	}
	for _, c := range ch {
		if dig(c, "status") != "DONE" {
			t.Errorf("chunk %v not DONE", c)
		}
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("took %v, want < 5 s", d)
	}
}

// Extra check after the D-2 fix: while a Process run waits on a slow model call (fake delay
// 3000 ms on extraction), GraphQL reads and uploads still answer quickly (the store lock is
// not held during Gemini calls), and the run then completes DONE.
func TestQA_Pipeline_APIResponsiveDuringProcess(t *testing.T) {
	_, api, fg := qaApp(t)
	tok, date := qaToken("shop-1"), "2026-12-07"
	vars := map[string]any{"shopId": "shop-1", "date": date}
	qaMustUpload(t, api.URL, 0, date+"T10:00:00+05:30", []byte("FIXTURE:hi-credit-suresh"))
	_ = fg.Inject(fakegemini.Failure{Mode: fakegemini.ModeDelay, Count: 1, DelayMS: 3000, Model: "gemini-3.5-flash"})
	done := make(chan any, 1)
	runStart := time.Now()
	go func() { done <- dig(qaGQL(t, api.URL, tok, qTrigger, vars), "data", "triggerProcessing", "state") }()
	time.Sleep(500 * time.Millisecond) // the run is now inside the 3 s extraction call

	t0 := time.Now()
	qaGQL(t, api.URL, tok, qNeedsReview, map[string]any{"shopId": "shop-1"})
	if d := time.Since(t0); d > 500*time.Millisecond {
		t.Errorf("needsReview took %v during processing, want < 500 ms", d)
	}
	t0 = time.Now()
	f := []byte("FIXTURE:hi-credit-suresh ")
	if c, _ := qaUpload(t, api.URL, tok, qaFields("shop-1", "device-1", 1, date+"T10:01:00+05:30", f), f, false); c != 201 {
		t.Errorf("upload during processing: %d", c)
	}
	if d := time.Since(t0); d > 500*time.Millisecond {
		t.Errorf("upload took %v during processing, want < 500 ms", d)
	}
	select {
	case st := <-done:
		if st != "DONE" {
			t.Errorf("run state = %v, want DONE", st)
		}
		if time.Since(runStart) < 3*time.Second {
			t.Errorf("run finished before the 3 s delay: the check did not overlap the model call")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("processing did not finish")
	}
}
