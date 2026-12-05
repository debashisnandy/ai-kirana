package main

// QA gate P2 (qa/p2/test-plan.md v2, cases P2-PIPE-N12…N16): the pipeline under concurrency.
// Blocking stubs signal through channels; every wait has a 5 s watchdog (never a pass criterion).

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"voice-book-keeper/backend/internal/llm"
)

type p2Res struct {
	out map[string]any
	err error
}

func p2GoTrigger(base, date string) <-chan p2Res {
	return p2Async(func() p2Res {
		out, err := p2RawGQL(context.Background(), base, qaToken("shop-1"), p2TriggerQ, map[string]any{"d": date})
		return p2Res{out, err}
	})
}

func p2ChunkStatus(app *App, id string) string {
	app.S.Mu.Lock()
	defer app.S.Mu.Unlock()
	if c := app.S.Chunks[id]; c != nil {
		return c.Status
	}
	return "<gone>"
}

// P2-PIPE-N12: a chunk uploaded during a run is not marked DONE/FAILED by that run (D-28).
func TestQA_P2_PIPE_N12_UploadDuringRun(t *testing.T) {
	for _, failing := range []bool{false, true} {
		t.Run(fmt.Sprintf("stt_fails=%v", failing), func(t *testing.T) {
			s := p2NewSTT("[A/customer] x\n")
			app, base := p2StubApp(t, s, p2FixedLLM(llm.Extraction{}))
			p2Upload(t, base, 0, p2At(0), []byte("seq0"))
			entered, release := s.arm()
			res := p2GoTrigger(base, p2Day)
			p2Wait(t, p2Async(func() struct{} { <-entered; return struct{}{} }), "STT entered")
			code, out, err := p2RawUpload(base, "shop-1", "device-1", 1, p2At(1), []byte("seq1"))
			if err != nil || code != 201 {
				close(release)
				t.Fatalf("upload during run: %d %v %v", code, out, err)
			}
			newID := out["chunkId"].(string)
			if failing {
				s.set(p2ErrBoom)
			}
			close(release)
			r := p2Wait(t, res, "trigger")
			if r.err != nil {
				t.Fatalf("trigger: %v", r.err)
			}
			j := dig(r.out, "data", "triggerProcessing")
			st := p2ChunkStatus(app, newID)
			if st == "DONE" || st == "FAILED" {
				t.Errorf("[D-28] chunk uploaded during the run (never transcribed) is %s after the run; want RECEIVED/PROCESSING", st)
			}
			if p, tot := dig(j, "processedChunks").(float64), dig(j, "totalChunks").(float64); p > tot {
				t.Errorf("[D-28] processedChunks %v > totalChunks %v", p, tot)
			}
			s.set(nil)
			before := len(s.calls())
			p2Trigger(t, base, p2Day)
			seen := false
			for _, p := range s.calls()[before:] {
				if strings.Contains(p, newID) {
					seen = true
				}
			}
			if !seen {
				t.Errorf("next run did not transcribe %s", newID)
			}
		})
	}
}

// P2-PIPE-N13: deleteSession during a run: the run finishes (no panic), nothing is re-created (D-29).
func TestQA_P2_PIPE_N13_DeleteSessionDuringRun(t *testing.T) {
	s := p2NewSTT("[A/customer] x\n")
	app, base := p2StubApp(t, s, p2FixedLLM(p2TwoKhata()))
	p2Upload(t, base, 0, p2At(0), []byte("seq0"))
	sess := p2Session(app, p2Day)
	entered, release := s.arm()
	res := p2GoTrigger(base, p2Day)
	p2Wait(t, p2Async(func() struct{} { <-entered; return struct{}{} }), "STT entered")
	del := p2Wait(t, p2Async(func() p2Res {
		out, err := p2RawGQL(context.Background(), base, qaToken("shop-1"), `mutation($id: ID!){ deleteSession(id:$id) }`, map[string]any{"id": sess.ID})
		return p2Res{out, err}
	}), "deleteSession while STT is blocked")
	close(release)
	if del.err != nil || dig(del.out, "data", "deleteSession") != true {
		t.Errorf("deleteSession: %v %v", del.out, del.err)
	}
	r := p2Wait(t, res, "trigger")
	if r.err != nil {
		t.Errorf("[D-29] triggerProcessing after deleteSession: %v (handler panicked; want a DONE or FAILED job)", r.err)
	} else if st := dig(r.out, "data", "triggerProcessing", "state"); st != "DONE" && st != "FAILED" {
		t.Errorf("[D-29] trigger answered %v", r.out)
	}
	ps := p2Wait(t, p2Async(func() p2Res {
		out, err := p2RawGQL(context.Background(), base, qaToken("shop-1"), `{ processingStatus(shopId:"shop-1", date:"2026-12-05"){ state } }`, nil)
		return p2Res{out, err}
	}), "processingStatus")
	if st := dig(ps.out, "data", "processingStatus", "state"); st == "RUNNING" {
		t.Errorf("[D-29] job stuck RUNNING after the run ended")
	}
	app.S.Mu.Lock()
	defer app.S.Mu.Unlock()
	if app.S.Sessions[sess.ID] != nil {
		t.Errorf("deleted session re-created")
	}
	for id, k := range app.S.Khata {
		if k.SessionID == sess.ID {
			t.Errorf("record %s points at the deleted session", id)
		}
	}
}

// P2-PIPE-N14: triggers, uploads, chat, confirm and reads at once: serialised runs, no race.
func TestQA_P2_PIPE_N14_EverythingAtOnce(t *testing.T) {
	l := p2FixedLLM(p2TwoKhata())
	app, base := p2StubApp(t, p2NewSTT("[A/customer] x\n"), l)
	p2Upload(t, base, 0, p2At(0), []byte("seq0"))
	p2Trigger(t, base, p2Day)
	first := p2FirstPending(t, base)["id"].(string)
	tok := qaToken("shop-1")
	var wg sync.WaitGroup
	var failures int32
	errs := make(chan string, 64)
	fail := func(f string, a ...any) { atomic.AddInt32(&failures, 1); errs <- fmt.Sprintf(f, a...) }
	gql := func(q string, vars map[string]any) {
		defer wg.Done()
		out, err := p2RawGQL(context.Background(), base, tok, q, vars)
		if err != nil || out["errors"] != nil {
			fail("%s: %v %v", q[:20], out, err)
		}
	}
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go gql(p2TriggerQ, map[string]any{"d": p2Day})
	}
	for i := 1; i <= 3; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if code, out, err := p2RawUpload(base, "shop-1", "device-1", i, p2At(i), []byte(fmt.Sprintf("seq%d", i))); code != 201 {
				fail("upload %d: %d %v %v", i, code, out, err)
			}
		}(i)
	}
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go gql(`mutation{ sendChatMessage(shopId:"shop-1", message:"dues?"){ id } }`, nil)
	}
	wg.Add(1)
	go gql(`mutation($id: ID!){ confirmExtraction(id:$id, kind:KHATA) }`, map[string]any{"id": first})
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go gql(`{ needsReview(shopId:"shop-1"){ id } }`, nil)
	}
	p2Wait(t, p2Async(func() struct{} { wg.Wait(); return struct{}{} }), "parallel calls")
	close(errs)
	for e := range errs {
		t.Error(e)
	}
	if m := atomic.LoadInt32(&l.maxAct); m != 1 {
		t.Errorf("max concurrent Extract %d, want 1", m)
	}
	if j := p2Trigger(t, base, p2Day); j["state"] != "DONE" {
		t.Errorf("final run %v", j)
	}
	app.S.Mu.Lock()
	defer app.S.Mu.Unlock()
	seen := map[string]string{}
	for id, k := range app.S.Khata {
		key := fmt.Sprint(k.SessionID, k.Type, strings.ToLower(k.CustomerName), amountKey(k.Amount), k.Excerpt)
		if other, dup := seen[key]; dup {
			t.Errorf("two rows with one content hash: %s %s", other, id)
		}
		seen[key] = id
	}
}

// P2-PIPE-N15: runs of two shops at once keep their data apart.
func TestQA_P2_PIPE_N15_TwoShopsAtOnce(t *testing.T) {
	s := &p2STT{text: func(p string) string {
		if strings.Contains(p, "shop-2") {
			return "[A/customer] SHOP2\n"
		}
		return "[A/customer] SHOP1\n"
	}}
	l := &p2LLM{ex: func(tr string) (llm.Extraction, error) {
		name := "S1"
		if strings.Contains(tr, "SHOP2") {
			name = "S2"
		}
		return llm.Extraction{Khata: []llm.Khata{p2Kh(name, p2F(100), "x "+name)}}, nil
	}}
	app, base := p2StubApp(t, s, l)
	qaSeedShop2(app)
	p2Upload(t, base, 0, p2At(0), []byte("s1"))
	if code, out, err := p2RawUpload(base, "shop-2", "device-2", 0, p2At(0), []byte("s2")); code != 201 {
		t.Fatalf("shop-2 upload %d %v %v", code, out, err)
	}
	r1 := p2GoTrigger(base, p2Day)
	r2 := p2Async(func() p2Res {
		out, err := p2RawGQL(context.Background(), base, qaToken("shop-2"), `mutation{ triggerProcessing(shopId:"shop-2", date:"2026-12-05"){ state } }`, nil)
		return p2Res{out, err}
	})
	for _, r := range []p2Res{p2Wait(t, r1, "shop-1 run"), p2Wait(t, r2, "shop-2 run")} {
		if r.err != nil || r.out["errors"] != nil {
			t.Errorf("run: %v %v", r.out, r.err)
		}
	}
	app.S.Mu.Lock()
	defer app.S.Mu.Unlock()
	for _, k := range app.S.Khata {
		if want := map[string]string{"shop-1": "S1", "shop-2": "S2"}[k.ShopID]; k.CustomerName != want {
			t.Errorf("khata of %s has %s", k.ShopID, k.CustomerName)
		}
	}
	for _, se := range app.S.Sessions {
		for _, cid := range se.AudioChunkIds {
			if c := app.S.Chunks[cid]; c != nil && c.ShopID != se.ShopID {
				t.Errorf("session %s (%s) holds chunk of %s", se.ID, se.ShopID, c.ShopID)
			}
		}
	}
	t.Log("record: runs of different shops are serialised by the single App.procMu")
}

// P2-PIPE-N16: a client disconnect does not cancel the run (Q-15 decided); it finishes DONE (D-49).
func TestQA_P2_PIPE_N16_ClientDisconnectDoesNotCancel(t *testing.T) {
	s := p2NewSTT("[A/customer] x\n")
	s.ctxStop = true
	app := &App{}
	app, _ = p2StubApp(t, s, p2FixedLLM(p2TwoKhata()))
	tr := p2Serve(t, app)
	p2Upload(t, tr.Base, 0, p2At(0), []byte("seq0"))
	if j := p2Trigger(t, tr.Base, p2Day); j["state"] != "DONE" {
		t.Fatalf("run 1 %v", j)
	}
	recs := p2Keys(p2Records(app, "shop-1"))
	entered, release := s.arm()
	ctx, cancel := context.WithCancel(context.Background())
	res := p2Async(func() p2Res {
		out, err := p2TrackedGQL(ctx, tr.Base, qaToken("shop-1"), p2TriggerQ, map[string]any{"d": p2Day})
		return p2Res{out, err}
	})
	srvCtx := p2Wait(t, tr.ctxs, "server request")
	p2Wait(t, p2Async(func() struct{} { <-entered; return struct{}{} }), "STT entered")
	cancel()
	p2Wait(t, res, "client returns after cancel")
	p2Wait(t, p2Async(func() struct{} { <-srvCtx.Done(); return struct{}{} }), "server notices the disconnect")
	s.mu.Lock()
	stubCtx := s.ctxs[len(s.ctxs)-1]
	s.mu.Unlock()
	for i := 0; i < 1000 && stubCtx.Err() == nil; i++ {
		runtime.Gosched()
	}
	cancelled := stubCtx.Err() != nil
	close(release)
	p2Wait(t, tr.handled, "trigger handler returns")
	if cancelled {
		t.Errorf("[D-49] the client disconnect cancelled the run's context (%v); want the run to go on (Q-15)", stubCtx.Err())
	}
	j := p2Job(app, "shop-1", p2Day)
	if j == nil || j.State != "DONE" {
		t.Errorf("[D-49] job after the disconnect: %+v, want DONE", j)
	}
	if got := p2Keys(p2Records(app, "shop-1")); fmt.Sprint(got) != fmt.Sprint(recs) {
		t.Errorf("records %v, want %v", got, recs)
	}
	p2Wait(t, p2Async(func() bool {
		out, err := p2RawGQL(context.Background(), tr.Base, qaToken("shop-1"), `{ needsReview(shopId:"shop-1"){ id } }`, nil)
		return err == nil && out["errors"] == nil
	}), "needsReview after the run (lock free)")
}
