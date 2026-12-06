package main

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"voice-book-keeper/backend/internal/auth"
	"voice-book-keeper/backend/internal/llm"
	"voice-book-keeper/backend/internal/store"
)

// --- shop-local dates (QA decision 5) ---

func TestShopDate_UsesShopTimezone(t *testing.T) {
	// 19:30 UTC on 3 Dec is 01:00 IST on 4 Dec.
	ts := time.Date(2026, 12, 3, 19, 30, 0, 0, time.UTC)
	if got := ShopDate(&store.Shop{Timezone: "Asia/Kolkata"}, ts); got != "2026-12-04" {
		t.Fatalf("IST: %s", got)
	}
	if got := ShopDate(&store.Shop{Timezone: "UTC"}, ts); got != "2026-12-03" {
		t.Fatalf("UTC: %s", got)
	}
	// Unset or invalid timezone: India default, never a panic.
	for _, s := range []*store.Shop{nil, {}, {Timezone: "Mars/Base"}} {
		if got := ShopDate(s, ts); got != "2026-12-04" {
			t.Fatalf("%+v: %s", s, got)
		}
	}
}

func TestNightlyRun(t *testing.T) {
	ist := ShopLocation(nil)
	cases := []struct {
		now          time.Time
		wantAt, date string
	}{
		{time.Date(2026, 12, 4, 0, 4, 0, 0, ist), "2026-12-04T00:05:00+05:30", "2026-12-03"},
		{time.Date(2026, 12, 4, 0, 5, 0, 0, ist), "2026-12-05T00:05:00+05:30", "2026-12-04"},
		{time.Date(2026, 12, 4, 23, 0, 0, 0, ist), "2026-12-05T00:05:00+05:30", "2026-12-04"},
		// Server clock in UTC: still shop-local midnight.
		{time.Date(2026, 12, 4, 18, 0, 0, 0, time.UTC), "2026-12-05T00:05:00+05:30", "2026-12-04"},
		{time.Date(2026, 12, 31, 20, 0, 0, 0, ist), "2027-01-01T00:05:00+05:30", "2026-12-31"},
	}
	for _, tc := range cases {
		at, date := NightlyRun(tc.now, ist)
		if at.Format(time.RFC3339) != tc.wantAt || date != tc.date {
			t.Errorf("%v: %s %s", tc.now, at.Format(time.RFC3339), date)
		}
	}
}

func TestValidDate(t *testing.T) {
	for d, want := range map[string]bool{"2026-12-04": true, "2026-02-30": false, "2026-12-4": false, "04-12-2026": false, "": false, "2026-12-04T00:00": false, "x' OR 1": false} {
		if ValidDate(d) != want {
			t.Errorf("%q", d)
		}
	}
}

// --- dues and totals (D-17, D-18) ---

func ledgerStore() *store.MemStore {
	s := seedStore()
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	add := func(id, cust, name, typ string, a float64, paid *float64, confirmed, dismissed bool, at time.Time) {
		s.Khata[id] = &store.Khata{ID: id, ShopID: "shop-1", CustomerID: cust, CustomerName: name, Type: typ, Amount: &a, PaidAmount: paid, Confirmed: confirmed, Dismissed: dismissed, NeedsReview: !confirmed, CreatedAt: at}
	}
	s.Customers["c1"] = &store.Customer{ID: "c1", ShopID: "shop-1", Name: "Ramesh"}
	add("k1", "c1", "Ramesh", "CREDIT", 450, amt(150), true, false, t0)
	add("k2", "c1", "ramesh", "CREDIT", 200, nil, true, false, t0.Add(2*time.Hour)) // same customer, other spelling
	add("k3", "c1", "Ramesh", "PAYMENT", 100, nil, true, false, t0.Add(time.Hour))
	add("k4", "c2", "Ramesh", "CREDIT", 80, nil, true, false, t0) // a different Ramesh
	add("k5", "c3", "Suresh", "CREDIT", 300, amt(300), true, false, t0)
	add("k6", "c4", "Pending", "CREDIT", 999, nil, false, false, t0) // not approved
	add("k7", "c5", "Rejected", "CREDIT", 999, nil, true, true, t0)  // rejected after approval
	s.Khata["k8"] = &store.Khata{ID: "k8", ShopID: "shop-2", CustomerID: "x", Type: "CREDIT", Amount: amt(5000), Confirmed: true}
	return s
}

func TestCustomerLedger_GroupsByCustomerID(t *testing.T) {
	rows := CustomerLedger(ledgerStore(), "shop-1")
	if len(rows) != 3 {
		t.Fatalf("rows %+v", rows)
	}
	r := rows[0]
	// c1: 450-150 + 200 - 100 = 400, three entries, newest at +2h, name from the customer record.
	if r.CustomerID != "c1" || r.Due != 400 || r.Entries != 3 || r.Name != "Ramesh" || r.LastEntryAt.Hour() != 12 {
		t.Fatalf("c1: %+v", r)
	}
	if rows[1].CustomerID != "c2" || rows[1].Due != 80 || rows[2].Due != 0 {
		t.Fatalf("order/values: %+v", rows)
	}
}

func TestDashboardTotals_MatchLedger(t *testing.T) {
	s := ledgerStore()
	tot := DashboardTotals(s, "shop-1", "2026-12-01")
	sum := 0.0
	for _, r := range CustomerLedger(s, "shop-1") {
		sum += r.Due
	}
	if tot.Given-tot.Recovered != sum {
		t.Fatalf("given %v - recovered %v != dues %v", tot.Given, tot.Recovered, sum)
	}
	if tot.Given != 1030 || tot.Recovered != 550 || tot.OpenDues != 2 || tot.NeedsReview != 1 {
		t.Fatalf("%+v", tot)
	}
}

// --- assistant context (ADR-026, D-22) ---

func TestBuildChatContext(t *testing.T) {
	s := ledgerStore()
	s.Khata["k6"].SessionID = "sess-9"
	s.Demand["d1"] = &store.Demand{ID: "d1", ShopID: "shop-1", ItemName: "Maggi", Count: 2, Status: "OPEN", SessionID: "sess-2"}
	s.Demand["d2"] = &store.Demand{ID: "d2", ShopID: "shop-2", ItemName: "Secret", SessionID: "sess-x"}
	ctx, sessions := BuildChatContext(s, "shop-1")
	if !strings.Contains(ctx, `customer="Ramesh" due_rupees=400`) || !strings.Contains(ctx, "status=PENDING_OWNER_APPROVAL") ||
		!strings.Contains(ctx, `item="Maggi"`) || strings.Contains(ctx, "Secret") || strings.Contains(ctx, "Rejected") {
		t.Fatalf("context:\n%s", ctx)
	}
	if strings.Join(sessions, ",") != "sess-2,sess-9" {
		t.Fatalf("sessions %v", sessions)
	}
	// Same data, same context (sorted lines).
	if again, _ := BuildChatContext(s, "shop-1"); again != ctx {
		t.Fatal("context not deterministic")
	}
	if empty, _ := BuildChatContext(seedStore(), "shop-1"); empty != "no records yet for this shop" {
		t.Fatalf("empty: %q", empty)
	}
	// The context lists the sessions in the provider's citation format.
	if got := llm.CitedSessions(ctx); len(got) != 2 {
		t.Fatalf("cited %v", got)
	}
}

// blockingLLM holds Chat until released, to prove the store lock is free meanwhile.
type blockingLLM struct {
	llm.Mock
	entered, release chan struct{}
}

func (b blockingLLM) Chat(ctx context.Context, sys string, h []llm.Turn, m string) (string, []string, error) {
	close(b.entered)
	<-b.release
	return "ok", nil, nil
}

func TestChat_StoreUnlockedDuringModelCall(t *testing.T) {
	app, api, _ := newFakeBackedApp(t)
	b := blockingLLM{entered: make(chan struct{}), release: make(chan struct{})}
	app.LLM = b
	tok, _ := auth.Sign(auth.Claims{Sub: "user-1", ShopID: "shop-1"})
	done := make(chan map[string]any)
	go func() {
		done <- gql(t, api.URL, tok, `mutation{ sendChatMessage(shopId: "shop-1", message: "hi"){ content citedSessionIds } }`, nil)
	}()
	<-b.entered
	got := make(chan struct{})
	go func() { app.S.Mu.Lock(); app.S.Mu.Unlock(); close(got) }()
	select {
	case <-got:
	case <-time.After(2 * time.Second):
		close(b.release)
		t.Fatal("store lock held during the model call")
	}
	close(b.release)
	if out := <-done; errCode(out) != "" {
		t.Fatalf("chat: %v", out)
	}
}

// --- GraphQL validation (D-20) and healthz preflight (D-24) ---

func TestTriggerProcessing_Validation(t *testing.T) {
	app, api, _ := newFakeBackedApp(t)
	tok, _ := auth.Sign(auth.Claims{Sub: "user-1", ShopID: "shop-1"})
	jobs := len(app.S.Jobs)
	for _, d := range []string{"2026-13-01", "yesterday", "2026-12-04T00:00:00Z"} {
		out := gql(t, api.URL, tok, `mutation($d: String){ triggerProcessing(shopId: "shop-1", date: $d){ state } }`, map[string]any{"d": d})
		if errCode(out) != "BAD_USER_INPUT" {
			t.Errorf("%q: %v", d, out)
		}
	}
	// A validly signed token for a shop that does not exist is no session at all (stricter
	// than the NOT_FOUND it got before tokens were checked against live accounts).
	ghost, _ := auth.Sign(auth.Claims{Sub: "u9", ShopID: "shop-9"})
	if out := gql(t, api.URL, ghost, `mutation{ triggerProcessing(shopId: "shop-9", date: "2026-12-04"){ state } }`, nil); errCode(out) != "UNAUTHENTICATED" {
		t.Errorf("unknown shop: %v", out)
	}
	if len(app.S.Jobs) != jobs {
		t.Fatal("rejected requests must not create jobs")
	}
}

func TestUpdateShopSettings_RejectsBadTimezone(t *testing.T) {
	app, api, _ := newFakeBackedApp(t)
	tok, _ := auth.Sign(auth.Claims{Sub: "user-1", ShopID: "shop-1"})
	before := app.S.Shops["shop-1"].Timezone
	for _, tz := range []string{"Mars/Base", "Local", "../etc/passwd"} {
		out := gql(t, api.URL, tok, `mutation($tz: String){ updateShopSettings(shopId: "shop-1", input: {timezone: $tz}){ timezone } }`, map[string]any{"tz": tz})
		if errCode(out) != "BAD_USER_INPUT" || app.S.Shops["shop-1"].Timezone != before {
			t.Errorf("%q: %v", tz, out)
		}
	}
	out := gql(t, api.URL, tok, `mutation{ updateShopSettings(shopId: "shop-1", input: {timezone: "UTC"}){ timezone } }`, nil)
	if errCode(out) != "" || app.S.Shops["shop-1"].Timezone != "UTC" {
		t.Fatalf("valid tz: %v", out)
	}
}

func TestHealthz_PreflightHasNoBody(t *testing.T) {
	_, api, _ := newFakeBackedApp(t)
	req, _ := http.NewRequest("OPTIONS", api.URL+"/healthz", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	buf := make([]byte, 1)
	if n, _ := resp.Body.Read(buf); resp.StatusCode != 204 || n != 0 {
		t.Fatalf("status %d, body bytes %d", resp.StatusCode, n)
	}
}

// Uploads get the shop-local day of startedAt.
func TestUpload_ChunkDateIsShopLocal(t *testing.T) {
	app, api, _ := newFakeBackedApp(t)
	tok, _ := auth.Sign(auth.Claims{Sub: "user-1", ShopID: "shop-1"})
	f := chunkFields("1", []byte("audio"))
	f["startedAt"] = "2026-12-03T19:30:00Z" // 01:00 IST on 4 Dec
	if code := upload(t, api.URL, tok, f, []byte("audio")); code != 201 {
		t.Fatalf("upload %d", code)
	}
	for _, c := range app.S.Chunks {
		if c.Date != "2026-12-04" {
			t.Fatalf("chunk date %s", c.Date)
		}
	}
}
