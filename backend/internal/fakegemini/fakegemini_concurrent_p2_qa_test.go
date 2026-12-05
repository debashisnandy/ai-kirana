package fakegemini_test

// QA gate P2 (qa/p2/test-plan.md v2, case P2-FG-N12): the failure queue under concurrency.

import (
	"bytes"
	"net/http"
	"sync"
	"testing"

	"voice-book-keeper/backend/internal/fakegemini"
)

// P2-FG-N12: 50 parallel requests with 503 ×10 queued: exactly 10 × 503, 40 × 200.
func TestQA_P2_FG_N12_ConcurrentQueue(t *testing.T) {
	fg, url := p2Fake(t, fakegemini.Options{})
	if err := fg.Inject(fakegemini.Failure{Mode: "503", Count: 10}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	codes := map[int]int{}
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := http.Post(url+p2Path, "application/json", bytes.NewReader(p2Body("x")))
			code := -1
			if err == nil {
				code = resp.StatusCode
				resp.Body.Close()
			}
			mu.Lock()
			codes[code]++
			mu.Unlock()
		}()
	}
	wg.Wait()
	if codes[503] != 10 || codes[200] != 40 || len(fg.Requests()) != 50 {
		t.Errorf("codes %v log %d", codes, len(fg.Requests()))
	}
}
