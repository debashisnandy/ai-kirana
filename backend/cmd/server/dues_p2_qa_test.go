package main

// QA gate P2 (qa/p2/test-plan.md v2, cases P2-DUES-*): dues, dashboard totals and invariants.
// Seeded rows follow review R5: pending = NeedsReview:true, Confirmed:false; approved =
// NeedsReview:false, Confirmed:true; CreatedAt and session on the queried date p2Day.
// Decision D-36: "…Today" totals count only rows of the queried date; openDuesCount is all-time.

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"voice-book-keeper/backend/internal/llm"
	"voice-book-keeper/backend/internal/store"
)

type p2Row struct {
	id, shop, cust, name, typ, state string // state: pending | approved | dismissed
	amount, paid                     *float64
	at                               time.Time
	date                             string
}

func p2Noon(h int) time.Time {
	ist, _ := time.LoadLocation("Asia/Kolkata")
	return time.Date(2026, 12, 5, h, 0, 0, 0, ist)
}

// p2SeedRows writes khata rows (and their sessions / customers) straight into the store.
func p2SeedRows(app *App, rows ...p2Row) {
	app.S.Mu.Lock()
	defer app.S.Mu.Unlock()
	for _, r := range rows {
		if r.shop == "" {
			r.shop = "shop-1"
		}
		if r.date == "" {
			r.date = p2Day
		}
		if r.at.IsZero() {
			r.at = p2Noon(10)
		}
		if r.typ == "" {
			r.typ = "CREDIT"
		}
		sid := "sess-" + r.shop + "-" + r.date
		if app.S.Sessions[sid] == nil {
			app.S.Sessions[sid] = &store.Session{ID: sid, ShopID: r.shop, Date: r.date, Status: sp("DONE")}
		}
		if r.cust != "" && app.S.Customers[r.cust] == nil {
			app.S.Customers[r.cust] = &store.Customer{ID: r.cust, ShopID: r.shop, Name: r.name}
		}
		k := &store.Khata{ID: r.id, ShopID: r.shop, CustomerID: r.cust, CustomerName: r.name, SessionID: sid, Type: r.typ,
			Amount: r.amount, PaidAmount: r.paid, Excerpt: "evidence " + r.id, Confidence: 0.9, CreatedAt: r.at}
		switch r.state {
		case "pending":
			k.NeedsReview = true
		case "approved":
			k.Confirmed = true
		case "dismissed":
			k.Confirmed, k.Dismissed = true, true
		}
		app.S.Khata[r.id] = k
	}
}

type p2Dash struct {
	given, recovered float64
	open, review     int
	raw              any
}

func p2Dashboard(t *testing.T, base, date string) p2Dash {
	t.Helper()
	d := dig(p2Mut(t, base, `query($d: Date!){ dashboard(shopId:"shop-1", date:$d){ totalKhataGivenToday totalRecoveredToday openDuesCount needsReviewCount topDemand{ id itemName count } latestFeedback{ id createdAt } } }`, map[string]any{"d": date}), "data", "dashboard")
	f := func(k string) float64 { v, _ := dig(d, k).(float64); return v }
	return p2Dash{f("totalKhataGivenToday"), f("totalRecoveredToday"), int(f("openDuesCount")), int(f("needsReviewCount")), d}
}

// p2Invariants checks I1–I3 and I5 (I4 is checked by the rows themselves).
func p2Invariants(t *testing.T, app *App, base, step string) {
	t.Helper()
	dues := p2Dues(t, base)
	sum, open := 0.0, 0
	for _, r := range dues {
		v := dig(r, "totalDue").(float64)
		sum += v
		if v > 0.005 {
			open++
		}
	}
	d := p2Dashboard(t, base, p2Day)
	if math.Abs(sum-(d.given-d.recovered)) > 0.005 {
		t.Errorf("%s: I1 Σdues %v != given %v − recovered %v", step, sum, d.given, d.recovered)
	}
	if d.open != open {
		t.Errorf("%s: I2 openDuesCount %d, rows with due > 0: %d", step, d.open, open)
	}
	if n := len(qaList(p2Mut(t, base, `{ needsReview(shopId:"shop-1"){ id } }`, nil), "needsReview")); n != d.review {
		t.Errorf("%s: I3 needsReviewCount %d != len(needsReview) %d", step, d.review, n)
	}
	app.S.Mu.Lock()
	ctx, _ := BuildChatContext(app.S, "shop-1")
	app.S.Mu.Unlock()
	if n := strings.Count(ctx, "khata_due:"); n != len(dues) {
		t.Errorf("%s: I5 %d khata_due lines, %d dues rows", step, n, len(dues))
	}
}

// P2-DUES-D01: due = approved credits − approved payments; pending ignored.
func TestQA_P2_DUES_D01_Basic(t *testing.T) {
	app, base := p2Plain(t)
	p2SeedRows(app, p2Row{id: "k1", cust: "c1", name: "Ramesh", amount: p2F(500), state: "approved"},
		p2Row{id: "k2", cust: "c1", name: "Ramesh", typ: "PAYMENT", amount: p2F(200), state: "approved"},
		p2Row{id: "k3", cust: "c1", name: "Ramesh", amount: p2F(50), state: "pending"})
	if due, _ := p2DueOf(p2Dues(t, base), "Ramesh"); due != 300 {
		t.Errorf("due %v", due)
	}
	d := p2Dashboard(t, base, p2Day)
	if d.given != 500 || d.recovered != 200 || d.open != 1 || d.review != 1 {
		t.Errorf("dashboard %+v", d)
	}
	p2Invariants(t, app, base, "D01")
}

// P2-DUES-D02: dues group by customer ID, not by name (D-18).
func TestQA_P2_DUES_D02_GroupByCustomerID(t *testing.T) {
	app, base := p2Plain(t)
	p2SeedRows(app, p2Row{id: "k1", cust: "c1", name: "Ramesh", amount: p2F(100), state: "approved", at: p2Noon(10)},
		p2Row{id: "k2", cust: "c1", name: "Ramesh-da", amount: p2F(50), state: "approved", at: p2Noon(12)},
		p2Row{id: "k3", cust: "c1", name: "রমেশ", amount: p2F(100), state: "approved", at: p2Noon(9)},
		p2Row{id: "k4", cust: "c2", name: "Ramesh", amount: p2F(150), state: "approved", at: p2Noon(11)})
	app.S.Mu.Lock()
	app.S.Customers["c2"].Name = "Ramesh"
	app.S.Mu.Unlock()
	dues := p2Dues(t, base)
	if len(dues) != 2 {
		t.Fatalf("dues %v", dues)
	}
	if dig(dues[0], "customer", "id") != "c1" || dig(dues[0], "totalDue") != 250.0 || dig(dues[1], "customer", "id") != "c2" || dig(dues[1], "totalDue") != 150.0 {
		t.Errorf("rows %v", dues)
	}
	if !strings.HasPrefix(fmt.Sprint(dig(dues[0], "lastEntryAt")), "2026-12-05T12:00:00") && !strings.HasPrefix(fmt.Sprint(dig(dues[0], "lastEntryAt")), "2026-12-05T06:30:00Z") {
		t.Errorf("c1 lastEntryAt %v, want 12:00 IST", dig(dues[0], "lastEntryAt"))
	}
	if dig(dues[0], "customer", "name") != "Ramesh" {
		t.Errorf("c1 name %v", dig(dues[0], "customer", "name"))
	}
	p2Invariants(t, app, base, "D02")
}

// P2-DUES-D03: a confirmed then rejected credit leaves every view, also after a re-run.
func TestQA_P2_DUES_D03_ConfirmDismissRerun(t *testing.T) {
	e := p2FakeApp(t)
	p2Upload(t, e.Base, 0, p2At(0), p2Suresh)
	p2Trigger(t, e.Base, p2Day)
	id := p2FirstPending(t, e.Base)["id"].(string)
	p2Confirm(t, e.Base, id, "KHATA")
	p2Dismiss(t, e.Base, id, "KHATA")
	check := func(step string) {
		if _, ok := p2DueOf(p2Dues(t, e.Base), "Suresh"); ok {
			t.Errorf("%s: Suresh still in dues", step)
		}
		if d := p2Dashboard(t, e.Base, p2Day); d.given != 0 || d.open != 0 {
			t.Errorf("%s: dashboard %+v", step, d)
		}
		for _, r := range qaList(p2Mut(t, e.Base, `{ khataLedger(shopId:"shop-1"){ id } }`, nil), "khataLedger") {
			if dig(r, "id") == id {
				t.Errorf("%s: rejected row in khataLedger", step)
			}
		}
		e.App.S.Mu.Lock()
		ctx, _ := BuildChatContext(e.App.S, "shop-1")
		e.App.S.Mu.Unlock()
		if strings.Contains(ctx, "Suresh") && strings.Contains(ctx, "amount_rupees=300") {
			t.Errorf("%s: rejected credit in the chat context", step)
		}
		p2Invariants(t, e.App, e.Base, step)
	}
	check("after dismiss")
	p2Trigger(t, e.Base, p2Day)
	check("after re-run")
}

// P2-DUES-D04: confirming twice counts once; dismiss removes it (I1–I3 each step).
func TestQA_P2_DUES_D04_ConfirmTwice(t *testing.T) {
	app, base := p2Plain(t)
	p2SeedRows(app, p2Row{id: "k1", cust: "c1", name: "Suresh", amount: p2F(300), state: "pending"})
	p2Invariants(t, app, base, "pending")
	for i := 1; i <= 2; i++ {
		if out := p2Confirm(t, base, "k1", "KHATA"); dig(out, "data", "confirmExtraction") != true {
			t.Errorf("confirm %d: %v", i, out)
		}
		if due, _ := p2DueOf(p2Dues(t, base), "Suresh"); due != 300 {
			t.Errorf("confirm %d: due %v", i, due)
		}
		p2Invariants(t, app, base, fmt.Sprint("confirm ", i))
	}
	p2Dismiss(t, base, "k1", "KHATA")
	if _, ok := p2DueOf(p2Dues(t, base), "Suresh"); ok {
		t.Error("due after dismiss")
	}
	p2Invariants(t, app, base, "dismiss")
}

// P2-DUES-N01: payments larger than credits, pending and null-amount payments.
func TestQA_P2_DUES_N01_Payments(t *testing.T) {
	app, base := p2Plain(t)
	p2SeedRows(app, p2Row{id: "k1", cust: "c1", name: "OnlyPay", typ: "PAYMENT", amount: p2F(200), state: "approved"},
		p2Row{id: "k2", cust: "c2", name: "OverPay", amount: p2F(100), state: "approved"},
		p2Row{id: "k3", cust: "c2", name: "OverPay", typ: "PAYMENT", amount: p2F(300), state: "approved"},
		p2Row{id: "k4", cust: "c3", name: "PendPay", typ: "PAYMENT", amount: p2F(50), state: "pending"},
		p2Row{id: "k5", cust: "c4", name: "NullPay", typ: "PAYMENT", state: "approved"})
	dues := p2Dues(t, base)
	t.Logf("record Q-17: negative dues rows %v", dues)
	for _, n := range []string{"PendPay", "NullPay"} {
		if _, ok := p2DueOf(dues, n); ok {
			t.Errorf("%s listed", n)
		}
	}
	if d := p2Dashboard(t, base, p2Day); d.open != 0 {
		t.Errorf("open %d", d.open)
	}
	p2Invariants(t, app, base, "N01")
}

// P2-DUES-N02: markKhataPaid on a pending row must not leave it both in review and in dues (D-37).
func TestQA_P2_DUES_N02_MarkPaidPending(t *testing.T) {
	app, base := p2Plain(t)
	p2SeedRows(app, p2Row{id: "k1", cust: "c1", name: "Suresh", amount: p2F(300), state: "pending"})
	out := p2Mut(t, base, `mutation{ markKhataPaid(khataEntryId:"k1", amount:100){ id paidAmount } }`, nil)
	inReview := false
	for _, r := range qaList(p2Mut(t, base, `{ needsReview(shopId:"shop-1"){ id } }`, nil), "needsReview") {
		inReview = inReview || dig(r, "id") == "k1"
	}
	if qaCode(out) == "" && inReview {
		t.Errorf("[D-37] markKhataPaid on a pending khata: the row is still in needsReview and is counted in dues (needsReviewCount %d)", p2Dashboard(t, base, p2Day).review)
	}
	if qaCode(out) == "" {
		if due, _ := p2DueOf(p2Dues(t, base), "Suresh"); due != 200 {
			t.Errorf("due %v, want 200", due)
		}
	}
	p2Invariants(t, app, base, "N02")
}

// P2-DUES-N03: overpaid, paid in full, paying a rejected row.
func TestQA_P2_DUES_N03_MarkPaidEdges(t *testing.T) {
	app, base := p2Plain(t)
	p2SeedRows(app, p2Row{id: "k1", cust: "c1", name: "Over", amount: p2F(300), state: "approved"},
		p2Row{id: "k2", cust: "c2", name: "Full", amount: p2F(300), state: "approved"},
		p2Row{id: "k3", cust: "c3", name: "Gone", amount: p2F(300), state: "dismissed"})
	p2Mut(t, base, `mutation{ markKhataPaid(khataEntryId:"k1", amount:400){ id } }`, nil)
	p2Mut(t, base, `mutation{ markKhataPaid(khataEntryId:"k2"){ id } }`, nil)
	p2Mut(t, base, `mutation{ markKhataPaid(khataEntryId:"k3", amount:100){ id } }`, nil)
	dues := p2Dues(t, base)
	over, _ := p2DueOf(dues, "Over")
	full, _ := p2DueOf(dues, "Full")
	t.Logf("record: overpaid due %v", over)
	if full != 0 {
		t.Errorf("paid in full: due %v", full)
	}
	if _, ok := p2DueOf(dues, "Gone"); ok {
		t.Error("rejected row in dues after markKhataPaid")
	}
	if d := p2Dashboard(t, base, p2Day); d.open != 0 {
		t.Errorf("open %d", d.open)
	}
	p2Invariants(t, app, base, "N03")
}

// P2-DUES-N04: an approved row with an unclear amount is never shown as 0 (rule 5).
func TestQA_P2_DUES_N04_NullAmount(t *testing.T) {
	app, base := p2Plain(t)
	p2SeedRows(app, p2Row{id: "k1", cust: "c3", name: "Unclear", state: "approved"})
	if _, ok := p2DueOf(p2Dues(t, base), "Unclear"); ok {
		t.Error("null-amount customer listed in dues")
	}
	l := qaList(p2Mut(t, base, `{ khataLedger(shopId:"shop-1"){ id amount } }`, nil), "khataLedger")
	if len(l) != 1 {
		t.Fatalf("ledger %v", l)
	}
	if v, ok := l[0].(map[string]any)["amount"]; !ok || v != nil {
		t.Errorf("ledger amount %v (present %v), want null", v, ok)
	}
	if d := p2Dashboard(t, base, p2Day); d.given != 0 {
		t.Errorf("given %v", d.given)
	}
	p2Invariants(t, app, base, "N04")
}

// P2-DUES-N05: rejected rows never on the dashboard (D-35); "…Today" totals count only the date (D-36).
func TestQA_P2_DUES_N05_DashboardBoardsAndDate(t *testing.T) {
	app, base := p2Plain(t)
	app.S.Mu.Lock()
	sess := map[string]string{p2Day: "sess-today", "2026-12-04": "sess-yday"}
	for d, id := range sess {
		app.S.Sessions[id] = &store.Session{ID: id, ShopID: "shop-1", Date: d, Status: sp("DONE")}
	}
	for i := 1; i <= 7; i++ {
		id := fmt.Sprint("d", i)
		app.S.Demand[id] = &store.Demand{ID: id, ShopID: "shop-1", ItemName: id, SessionID: "sess-today", Status: "OPEN", Count: i, Dismissed: i >= 6, FirstSeenAt: p2Noon(9), LastSeenAt: p2Noon(9)}
		fid := fmt.Sprint("f", i)
		app.S.Feedback[fid] = &store.Feedback{ID: fid, ShopID: "shop-1", Category: "OTHER", Sentiment: "NEUTRAL", Text: fid, SessionID: "sess-today", Dismissed: i >= 6, CreatedAt: p2Noon(8 + i)}
	}
	app.S.Demand["d-old"] = &store.Demand{ID: "d-old", ShopID: "shop-1", ItemName: "old", SessionID: "sess-yday", Status: "OPEN", Count: 99}
	app.S.Mu.Unlock()
	ist, _ := time.LoadLocation("Asia/Kolkata")
	yday := time.Date(2026, 12, 4, 10, 0, 0, 0, ist)
	p2SeedRows(app, p2Row{id: "k-today", cust: "c1", name: "A", amount: p2F(300), paid: p2F(100), state: "approved"},
		p2Row{id: "k-yday", cust: "c2", name: "B", amount: p2F(1000), paid: p2F(50), state: "approved", at: yday, date: "2026-12-04"})

	d := p2Dashboard(t, base, p2Day)
	dem, _ := dig(d.raw, "topDemand").([]any)
	fb, _ := dig(d.raw, "latestFeedback").([]any)
	if len(dem) > 5 || len(fb) > 5 {
		t.Errorf("topDemand %d latestFeedback %d, want <= 5", len(dem), len(fb))
	}
	for _, r := range dem {
		if id := dig(r, "id"); id == "d6" || id == "d7" {
			t.Errorf("[D-35] rejected demand %v in dashboard.topDemand", id)
		}
	}
	for i, r := range fb {
		if id := dig(r, "id"); id == "f6" || id == "f7" {
			t.Errorf("[D-35] rejected feedback %v in dashboard.latestFeedback", id)
		}
		if i > 0 && fmt.Sprint(dig(r, "createdAt")) > fmt.Sprint(dig(fb[i-1], "createdAt")) {
			t.Errorf("latestFeedback not newest first")
		}
	}
	for _, r := range dem {
		if dig(r, "id") == "d-old" {
			t.Logf("record: topDemand shows a row of another date (d-old)")
		}
	}
	if d.given != 300 || d.recovered != 100 {
		t.Errorf("[D-36] dashboard(%s) totalKhataGivenToday %v totalRecoveredToday %v; want 300 / 100 (rows of that date only)", p2Day, d.given, d.recovered)
	}
	if d.open != 2 {
		t.Errorf("openDuesCount %d, want 2 (all-time)", d.open)
	}
}

// P2-DUES-N06: a name shared by two customers maps to the same customer on every run (D-38).
func TestQA_P2_DUES_N06_CustomerMatchDeterministic(t *testing.T) {
	got := map[string]int{}
	for i := 0; i < 200; i++ {
		app := &App{S: store.New()}
		app.S.Shops["shop-1"] = &store.Shop{ID: "shop-1"}
		app.S.Customers["c1"] = &store.Customer{ID: "c1", ShopID: "shop-1", Name: "Ramesh"}
		app.S.Customers["c2"] = &store.Customer{ID: "c2", ShopID: "shop-1", Name: "Ramesh"}
		app.S.Sessions["s1"] = &store.Session{ID: "s1", ShopID: "shop-1", Date: p2Day}
		app.S.Mu.Lock()
		app.storeRecords("shop-1", "s1", "t", "hi-IN", llm.Extraction{Khata: []llm.Khata{p2Kh("Ramesh", p2F(10), "e")}}, time.Now())
		for _, k := range app.S.Khata {
			got[k.CustomerID]++
		}
		app.S.Mu.Unlock()
	}
	if len(got) != 1 {
		t.Errorf("[D-38] with two customers named Ramesh, 200 fresh runs chose %v; want the same customer every time", got)
	}
	app := &App{S: store.New()}
	app.S.Customers["c1"] = &store.Customer{ID: "c1", ShopID: "shop-1", Name: "Ramesh"}
	app.S.Sessions["s1"] = &store.Session{ID: "s1", ShopID: "shop-1", Date: p2Day}
	app.storeRecords("shop-1", "s1", "t", "hi-IN", llm.Extraction{Khata: []llm.Khata{p2Kh("ramesh", p2F(10), "e")}}, time.Now())
	for _, k := range app.S.Khata {
		t.Logf("record: khata \"ramesh\" → customer %s (\"Ramesh\" is c1)", k.CustomerID)
	}
}

// P2-DUES-N07: paise rounding: a due of ≈0 is not open; I1 within 0.005.
func TestQA_P2_DUES_N07_Rounding(t *testing.T) {
	app, base := p2Plain(t)
	p2SeedRows(app, p2Row{id: "k1", cust: "c1", name: "P", amount: p2F(100.10), state: "approved"},
		p2Row{id: "k2", cust: "c1", name: "P", amount: p2F(200.20), state: "approved"},
		p2Row{id: "k3", cust: "c1", name: "P", typ: "PAYMENT", amount: p2F(300.30), state: "approved"})
	if d := p2Dashboard(t, base, p2Day); d.open != 0 {
		t.Errorf("open %d", d.open)
	}
	due, _ := p2DueOf(p2Dues(t, base), "P")
	t.Logf("record: due %.17g (float rupees; paise out of scope, ADR-020)", due)
	p2Invariants(t, app, base, "N07")
}

// P2-DUES-N08: shop-2 rows never reach shop-1 views.
func TestQA_P2_DUES_N08_ShopIsolation(t *testing.T) {
	app, base := p2Plain(t)
	qaSeedShop2(app)
	p2SeedRows(app, p2Row{id: "k1", cust: "c1", name: "Ramesh", amount: p2F(100), state: "approved"},
		p2Row{id: "x1", shop: "shop-2", cust: "x-c1", name: "Ramesh", amount: p2F(7000), state: "approved"},
		p2Row{id: "x2", shop: "shop-2", cust: "x-c1", name: "Ramesh", amount: p2F(9), state: "pending"})
	dues := p2Dues(t, base)
	if len(dues) != 1 || dig(dues[0], "totalDue") != 100.0 {
		t.Errorf("dues %v", dues)
	}
	if d := p2Dashboard(t, base, p2Day); d.given != 100 || d.review != 0 {
		t.Errorf("dashboard %+v", d)
	}
	p2Invariants(t, app, base, "N08")
}

// P2-DUES-N09: a rejected pending row stays out after confirm and markKhataPaid.
func TestQA_P2_DUES_N09_DismissedThenConfirmedPaid(t *testing.T) {
	app, base := p2Plain(t)
	p2SeedRows(app, p2Row{id: "k1", cust: "c1", name: "Suresh", amount: p2F(300), state: "pending"})
	p2Dismiss(t, base, "k1", "KHATA")
	c := p2Confirm(t, base, "k1", "KHATA")
	m := p2Mut(t, base, `mutation{ markKhataPaid(khataEntryId:"k1", amount:100){ id } }`, nil)
	t.Logf("record: confirmExtraction → %v %q; markKhataPaid → %q", dig(c, "data", "confirmExtraction"), qaCode(c), qaCode(m))
	if _, ok := p2DueOf(p2Dues(t, base), "Suresh"); ok {
		t.Error("rejected row in dues")
	}
	for _, r := range qaList(p2Mut(t, base, `{ needsReview(shopId:"shop-1"){ id } }`, nil), "needsReview") {
		if dig(r, "id") == "k1" {
			t.Error("rejected row in needsReview")
		}
	}
	app.S.Mu.Lock()
	ctx, _ := BuildChatContext(app.S, "shop-1")
	app.S.Mu.Unlock()
	if strings.Contains(ctx, "khata_due") {
		t.Errorf("rejected row in chat khata_due: %s", ctx)
	}
	p2Invariants(t, app, base, "N09")
}
