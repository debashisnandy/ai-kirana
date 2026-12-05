package main

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"voice-book-keeper/backend/internal/llm"
	"voice-book-keeper/backend/internal/store"
	"voice-book-keeper/backend/internal/stt"
)

func f64p(v float64) *float64 { return &v }

func TestChecksumKnownVector(t *testing.T) {
	// SHA-256("hello") — well-known vector.
	if got := Checksum([]byte("hello")); got != "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824" {
		t.Fatalf("checksum = %s", got)
	}
	if Checksum([]byte("hello")) == Checksum([]byte("hellp")) {
		t.Fatal("different bytes must give different checksums")
	}
	if Checksum(nil) != Checksum([]byte{}) {
		t.Fatal("nil and empty must hash identically")
	}
}

func TestChunkDedupe(t *testing.T) {
	chunks := map[string]*store.Chunk{
		"c1": {ID: "c1", DeviceID: "dev-1", Date: "2026-11-30", ChunkSeq: 3, Checksum: "abc"},
	}
	if IsDuplicateChunk(chunks, "dev-1", "2026-11-30", 3, "zzz") == nil {
		t.Error("same device+date+seq must be duplicate")
	}
	if IsDuplicateChunk(chunks, "dev-1", "2026-11-30", 9, "abc") == nil {
		t.Error("same device+date+checksum must be duplicate")
	}
	if IsDuplicateChunk(chunks, "dev-1", "2026-12-01", 3, "abc") != nil {
		t.Error("different date must not be duplicate")
	}
	if IsDuplicateChunk(chunks, "dev-2", "2026-11-30", 3, "abc") != nil {
		t.Error("different device must not be duplicate")
	}
	if IsDuplicateChunk(chunks, "dev-1", "2026-11-30", 4, "def") != nil {
		t.Error("new seq+checksum must not be duplicate")
	}
}

func TestChecksumEmptyAndBinary(t *testing.T) {
	// SHA-256("") well-known vector.
	if got := Checksum(nil); got != "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" {
		t.Fatalf("empty checksum = %s", got)
	}
	if len(Checksum([]byte{0, 1, 2, 255})) != 64 {
		t.Fatal("checksum must be 64 hex chars")
	}
	if Checksum([]byte{0}) == Checksum([]byte{1}) {
		t.Fatal("binary bytes must affect checksum")
	}
}

func TestChunkDedupeEdgeCases(t *testing.T) {
	if IsDuplicateChunk(nil, "dev-1", "2026-11-30", 0, "abc") != nil {
		t.Error("nil map must not dedupe")
	}
	if IsDuplicateChunk(map[string]*store.Chunk{}, "dev-1", "2026-11-30", 0, "abc") != nil {
		t.Error("empty map must not dedupe")
	}
	chunks := map[string]*store.Chunk{"c1": {ID: "c1", DeviceID: "dev-1", Date: "2026-11-30", ChunkSeq: 5, Checksum: ""}}
	if IsDuplicateChunk(chunks, "dev-1", "2026-11-30", 9, "") != nil {
		t.Error("empty checksum must never dedupe (seq differs)")
	}
	if IsDuplicateChunk(chunks, "dev-1", "2026-11-30", 5, "") == nil {
		t.Error("same seq must dedupe even with empty checksum")
	}
	// Checksum match is exact/case-sensitive hex (upload recomputes lowercase hex).
	chunks["c1"].Checksum = "ABC"
	if IsDuplicateChunk(chunks, "dev-1", "2026-11-30", 9, "abc") != nil {
		t.Error("checksum match must be exact")
	}
}

func TestCustomerDuesPaymentTypeAndNilAmount(t *testing.T) {
	s := seedStore()
	s.Khata["k1"] = &store.Khata{ID: "k1", ShopID: "shop-1", CustomerName: "A", Type: "CREDIT", Amount: f64p(500), Confirmed: true}
	s.Khata["k2"] = &store.Khata{ID: "k2", ShopID: "shop-1", CustomerName: "A", Type: "PAYMENT", Amount: f64p(200), Confirmed: true}
	s.Khata["k3"] = &store.Khata{ID: "k3", ShopID: "shop-1", CustomerName: "A", Type: "CREDIT", Amount: nil, Confirmed: true} // amount-not-spoken: ignored, no panic
	s.Khata["k4"] = &store.Khata{ID: "k4", ShopID: "shop-1", CustomerName: "B", Type: "PAYMENT", Amount: f64p(50), Confirmed: true}
	if got := CustomerDues(s, "shop-1")["A"]; got != 300 {
		t.Errorf("CREDIT-PAYMENT due = %v, want 300", got)
	}
	if got := CustomerDues(s, "shop-1")["B"]; got != -50 {
		t.Errorf("payment-only due = %v, want -50 (sum CREDIT - sum PAYMENT)", got)
	}
	if got := CustomerDues(s, "no-such-shop"); len(got) != 0 {
		t.Errorf("unknown shop dues = %v, want empty", got)
	}
}

func TestImprovementScoreExtremesAndIsolation(t *testing.T) {
	// Empty shop exact defaults: 70*.30+65*.25+50*.20+60*.15+60*.10 = 62.25
	if got, _ := (&App{S: seedStore()}).score("shop-1"); math.Abs(got-62.25) > 0.01 {
		t.Errorf("empty score = %v, want 62.25", got)
	}
	s := seedStore()
	s.Feedback["f1"] = &store.Feedback{ID: "f1", ShopID: "shop-1", Sentiment: "POSITIVE"}
	s.Feedback["f2"] = &store.Feedback{ID: "f2", ShopID: "shop-1", Sentiment: "POSITIVE", Dismissed: true}
	s.Feedback["fx"] = &store.Feedback{ID: "fx", ShopID: "other", Sentiment: "NEGATIVE"}
	s.Demand["d1"] = &store.Demand{ID: "d1", ShopID: "shop-1", Status: "FULFILLED"}
	s.Demand["d2"] = &store.Demand{ID: "d2", ShopID: "shop-1", Status: "OPEN", Dismissed: true}
	s.Khata["k1"] = &store.Khata{ID: "k1", ShopID: "shop-1", Type: "CREDIT", Amount: f64p(100), PaidAmount: f64p(250), Confirmed: true} // overpaid
	total, bd := (&App{S: s}).score("shop-1")
	// sent 100, demand 100 (dismissed excluded), recovery clamped 100: 30+16.25+20+15+6=87.25
	if math.Abs(total-87.25) > 0.01 {
		t.Errorf("score = %v, want 87.25 (recovery clamped at 100)", total)
	}
	if total < 0 || total > 100 {
		t.Errorf("score out of [0,100]: %v", total)
	}
	keys := map[string]bool{}
	for _, f := range bd {
		keys[f["key"].(string)] = true
		if v := f["value"].(float64); v < 0 || v > 100 {
			t.Errorf("factor %v out of [0,100]: %v", f["key"], v)
		}
	}
	for _, k := range []string{"sentimentTrend", "repeatComplaintReduction", "demandFulfilment", "khataRecovery", "volumeTrend"} {
		if !keys[k] {
			t.Errorf("missing score factor %s", k)
		}
	}
	// All-negative feedback floors sentiment at 0, still in range.
	s2 := seedStore()
	s2.Feedback["f1"] = &store.Feedback{ID: "f1", ShopID: "shop-1", Sentiment: "NEGATIVE"}
	if got, _ := (&App{S: s2}).score("shop-1"); got < 0 || got > 100 {
		t.Errorf("all-negative score out of range: %v", got)
	}
}

func seedStore() *store.MemStore {
	s := store.New()
	s.Shops["shop-1"] = &store.Shop{ID: "shop-1", Name: "Mondal", PreferredLanguage: "bn-IN"}
	return s
}

func TestCustomerDuesAggregation(t *testing.T) {
	s := seedStore()
	add := func(id, cust string, amt, paid *float64, confirmed, dismissed bool) {
		s.Khata[id] = &store.Khata{ID: id, ShopID: "shop-1", CustomerName: cust, Amount: amt, PaidAmount: paid, Confirmed: confirmed, Dismissed: dismissed}
	}
	add("k1", "Ramesh-da", f64p(450), f64p(150), true, false)
	add("k2", "Ramesh-da", f64p(200), nil, true, false)
	add("k3", "Suresh", f64p(300), f64p(300), true, false) // fully paid → 0
	add("k4", "Ghost", f64p(999), nil, false, false)       // needs-review (unconfirmed) excluded
	add("k5", "Ghost2", f64p(888), nil, true, true)        // dismissed excluded
	s.Khata["k6"] = &store.Khata{ID: "k6", ShopID: "other", CustomerName: "Ramesh-da", Amount: f64p(777), Confirmed: true}

	dues := CustomerDues(s, "shop-1")
	if dues["Ramesh-da"] != 500 {
		t.Errorf("Ramesh-da due = %v, want 500 (450-150+200)", dues["Ramesh-da"])
	}
	if dues["Suresh"] != 0 {
		t.Errorf("Suresh due = %v, want 0", dues["Suresh"])
	}
	if _, ok := dues["Ghost"]; ok {
		t.Error("unconfirmed khata must not count toward dues")
	}
	if _, ok := dues["Ghost2"]; ok {
		t.Error("dismissed khata must not count toward dues")
	}
}

func TestImprovementScore(t *testing.T) {
	s := seedStore()
	s.Feedback["f1"] = &store.Feedback{ID: "f1", ShopID: "shop-1", Sentiment: "POSITIVE"}
	s.Feedback["f2"] = &store.Feedback{ID: "f2", ShopID: "shop-1", Sentiment: "NEGATIVE"}
	s.Demand["d1"] = &store.Demand{ID: "d1", ShopID: "shop-1", Status: "FULFILLED"}
	s.Demand["d2"] = &store.Demand{ID: "d2", ShopID: "shop-1", Status: "OPEN"}
	s.Khata["k1"] = &store.Khata{ID: "k1", ShopID: "shop-1", Amount: f64p(200), PaidAmount: f64p(100), Confirmed: true}

	app := &App{S: s}
	total, bd := app.score("shop-1")
	// sent 50*.30=15, repeat 65*.25=16.25, demand 50*.20=10, recovery 50*.15=7.5, volume 60*.10=6
	if want := 54.75; math.Abs(total-want) > 0.01 {
		t.Errorf("score = %v, want %v", total, want)
	}
	if len(bd) != 5 {
		t.Fatalf("breakdown factors = %d, want 5", len(bd))
	}
	wsum := 0.0
	for _, f := range bd {
		wsum += f["weight"].(float64)
	}
	if math.Abs(wsum-1.0) > 1e-9 {
		t.Errorf("weights sum = %v, want 1.0", wsum)
	}
	// Empty shop: defaults keep score in [0,100], no div-by-zero panic.
	empty, _ := (&App{S: seedStore()}).score("shop-1")
	if empty < 0 || empty > 100 {
		t.Errorf("empty-shop score out of range: %v", empty)
	}
}

func TestProcessIdempotent(t *testing.T) {
	s := seedStore()
	app := &App{S: s, STT: stt.Mock{}, LLM: llm.Mock{}, DataDir: t.TempDir()}
	date := "2026-11-30"
	s.Sessions["sess-1"] = &store.Session{ID: "sess-1", ShopID: "shop-1", Date: date, Status: sp("PENDING"), AudioChunkIds: []string{}}

	counts := func() (total, confirmed int) {
		for _, k := range s.Khata {
			total++
			if k.Confirmed {
				confirmed++
			}
		}
		return
	}
	app.Process(context.Background(), "shop-1", date)
	t1, c1 := counts()
	if t1 != 2 || c1 != 0 {
		t.Fatalf("after run1: khata total=%d confirmed=%d, want 2/0 (ADR-018: every khata waits for the owner)", t1, c1)
	}
	if got := CustomerDues(s, "shop-1"); len(got) != 0 {
		t.Fatalf("pending khata must not change dues, got %v", got)
	}
	// Owner approves + records payment on the high-confidence entry; re-run must preserve it.
	for _, k := range s.Khata {
		if k.Confidence >= threshold {
			k.Confirmed, k.NeedsReview = true, false
			k.PaidAmount = f64p(450)
		}
	}
	t1, c1 = counts()
	app.Process(context.Background(), "shop-1", date)
	t2, c2 := counts()
	if t2 != t1 || c2 != c1 {
		t.Fatalf("after run2: khata total=%d confirmed=%d, want %d/%d (idempotent)", t2, c2, t1, c1)
	}
	paidKept := false
	for _, k := range s.Khata {
		if k.PaidAmount != nil && *k.PaidAmount == 450 {
			paidKept = true
		}
	}
	if !paidKept {
		t.Error("confirmed/paid khata must survive re-processing")
	}
	// Needs-review gate: the 0.42-confidence row stays out of dues.
	for name, due := range CustomerDues(s, "shop-1") {
		if name == "Unknown customer" && due != 0 {
			t.Errorf("needs-review customer in dues: %v", due)
		}
	}
	_ = time.Now
}

func TestParseArgsBindsByArgumentNameNotVariableName(t *testing.T) {
	q := `mutation MarkKhataPaid($id:ID!,$amt:Float){markKhataPaid(khataEntryId:$id,amount:$amt){id}}`
	args := ParseArgs(q, "markKhataPaid", map[string]any{"id": "khata-9", "amt": 450.0})
	if got := argStr(args, map[string]any{}, "khataEntryId"); got != "khata-9" {
		t.Fatalf("khataEntryId bound = %q, want khata-9 (P0-1)", got)
	}
	if got := argF64(args, nil, "amount"); got == nil || *got != 450 {
		t.Fatalf("amount bound = %v, want 450", got)
	}
	// Inline literal + renamed login vars
	q2 := `mutation L($e:String!,$p:String!){login(email:$e,password:$p){token}}`
	a2 := ParseArgs(q2, "login", map[string]any{"e": "a@b.c", "p": "x"})
	if argStr(a2, nil, "email") != "a@b.c" || argStr(a2, nil, "password") != "x" {
		t.Fatalf("renamed login vars not bound: %v", a2)
	}
	// Input object
	q3 := `mutation U($shopId:ID!,$input:UpdateShopInput!){updateShopSettings(shopId:$shopId,input:$input){id}}`
	a3 := ParseArgs(q3, "updateShopSettings", map[string]any{"shopId": "shop-1", "input": map[string]any{"name": "New"}})
	inp, _ := a3["input"].(map[string]any)
	if inp == nil || inp["name"] != "New" {
		t.Fatalf("input object not bound: %v", a3)
	}
}

func TestRootFieldIgnoresCommentsAndStrings(t *testing.T) {
	if got := RootField("# login\nquery{shop(id:\"login\"){id}}"); got != "shop" {
		t.Fatalf("RootField with comment/string = %q, want shop", got)
	}
	if got := RootField(`mutation{markKhataPaid(khataEntryId:"x"){id}}`); got != "markKhataPaid" {
		t.Fatalf("RootField = %q", got)
	}
	if got := RootField(`query{reports(shopId:"s"){id}}`); got != "reports" {
		t.Fatalf("RootField reports = %q, want reports (not report)", got)
	}
}

func TestPeriodWindow(t *testing.T) {
	// 2026-11-30 is a Monday
	if s, e := PeriodWindow("DAILY", "2026-11-30"); s != "2026-11-30" || e != "2026-11-30" {
		t.Errorf("DAILY = %s..%s", s, e)
	}
	if s, e := PeriodWindow("WEEKLY", "2026-11-30"); s != "2026-11-30" || e != "2026-12-06" {
		t.Errorf("WEEKLY = %s..%s, want 2026-11-30..2026-12-06", s, e)
	}
	if s, e := PeriodWindow("WEEKLY", "2026-12-02"); s != "2026-11-30" || e != "2026-12-06" {
		t.Errorf("WEEKLY midweek = %s..%s", s, e)
	}
	if s, e := PeriodWindow("MONTHLY", "2026-11-30"); s != "2026-11-01" || e != "2026-11-30" {
		t.Errorf("MONTHLY = %s..%s", s, e)
	}
	if s, e := PeriodWindow("MONTHLY", "2026-02-10"); s != "2026-02-01" || e != "2026-02-28" {
		t.Errorf("MONTHLY Feb = %s..%s", s, e)
	}
}

func TestProcessStableIDsAndChunksDone(t *testing.T) {
	s := seedStore()
	app := &App{S: s, STT: stt.Mock{}, LLM: llm.Mock{}, DataDir: t.TempDir()}
	date := "2026-11-30"
	s.Chunks["chunk-1"] = &store.Chunk{ID: "chunk-1", DeviceID: "device-1", ShopID: "shop-1", Date: date, Status: "RECEIVED", Path: ""}
	s.Sessions["sess-1"] = &store.Session{ID: "sess-1", ShopID: "shop-1", Date: date, Status: sp("PENDING"), AudioChunkIds: []string{"chunk-1"}}
	job := app.Process(context.Background(), "shop-1", date)
	if job.Total != 1 || job.Processed != 1 {
		t.Fatalf("job total/processed = %d/%d, want 1/1 (P0-3)", job.Total, job.Processed)
	}
	if s.Chunks["chunk-1"].Status != "DONE" {
		t.Fatalf("chunk status = %q, want DONE", s.Chunks["chunk-1"].Status)
	}
	ids1 := map[string]bool{}
	for id := range s.Khata {
		ids1[id] = true
	}
	// Content-based IDs (D-23): prefix-session-hash.
	if len(ids1) != 2 {
		t.Fatalf("want 2 khata, got %v", ids1)
	}
	for id := range ids1 {
		if !strings.HasPrefix(id, "khata-sess-1-") {
			t.Fatalf("khata ID %q lacks khata-sess-1- prefix", id)
		}
	}
	// Re-run: IDs must not churn (P0-2)
	app.Process(context.Background(), "shop-1", date)
	for id := range s.Khata {
		if !ids1[id] {
			t.Fatalf("khata ID churned on re-run: %s not in %v", id, ids1)
		}
	}
	if len(s.Khata) != 2 {
		t.Fatalf("khata count after re-run = %d, want 2", len(s.Khata))
	}
	// Demand/feedback excerpts must differ from khata excerpt (P1-2)
	for _, d := range s.Demand {
		for _, k := range s.Khata {
			if k.Confidence > 0.6 && d.Excerpt == k.Excerpt {
				t.Errorf("demand excerpt equals khata excerpt: %q", d.Excerpt)
			}
		}
		if d.Excerpt == "" {
			t.Error("demand excerpt empty")
		}
	}
}
