package main

// Pure helpers over the store: shop-local dates, customer dues, dashboard totals and the
// assistant's grounded context. Callers hold a.S.Mu (read). No I/O, no model calls, so each is
// unit-tested with a plain store (shopdata_test.go).

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // the alpine image has no zoneinfo; embed it so Asia/Kolkata always loads

	"voice-book-keeper/backend/internal/store"
)

// DefaultTimezone is used when a shop has no valid timezone (prototype shops are in India).
const DefaultTimezone = "Asia/Kolkata"

// ShopLocation returns the shop's time zone, DefaultTimezone if unset or unknown.
func ShopLocation(shop *store.Shop) *time.Location {
	if shop != nil && shop.Timezone != "" {
		if loc, err := time.LoadLocation(shop.Timezone); err == nil {
			return loc
		}
	}
	loc, _ := time.LoadLocation(DefaultTimezone)
	return loc
}

// ShopDate is the shop-local calendar date (YYYY-MM-DD) of t: a chunk recorded at 00:30 IST
// belongs to that IST day, not the previous UTC day (QA decision 5).
func ShopDate(shop *store.Shop, t time.Time) string {
	return t.In(ShopLocation(shop)).Format("2006-01-02")
}

// ValidDate reports whether s is a real calendar date in YYYY-MM-DD form (D-20).
func ValidDate(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

// tzRe: IANA zone names ("Asia/Kolkata", "America/Argentina/Buenos_Aires") or "UTC". No spaces,
// dots, offsets or abbreviations.
var tzRe = regexp.MustCompile(`^([A-Z][A-Za-z_-]+(/[A-Z][A-Za-z0-9_+-]+)+|UTC)$`)

// ValidTimezone reports whether name is an IANA time zone the server can load (not "Local").
func ValidTimezone(name string) bool {
	if !tzRe.MatchString(name) {
		return false
	}
	_, err := time.LoadLocation(name)
	return err == nil
}

// NightlyRun returns when the next nightly run starts (00:05 shop-local, strictly after now)
// and the shop-local date it processes: the day that just ended. On a day whose 00:05 does not
// exist (clocks jump forward at midnight) the run starts at the first 00:05-or-later instant of
// that day, so every date is processed exactly once (D-48).
func NightlyRun(now time.Time, loc *time.Location) (at time.Time, date string) {
	n := now.In(loc)
	for d := 0; ; d++ {
		day := time.Date(n.Year(), n.Month(), n.Day()+d, 0, 0, 0, 0, time.UTC) // calendar only
		at = time.Date(day.Year(), day.Month(), day.Day(), 0, 5, 0, 0, loc)
		for h := 1; at.In(loc).Format("2006-01-02") != day.Format("2006-01-02") && h <= 3; h++ {
			at = time.Date(day.Year(), day.Month(), day.Day(), h, 5, 0, 0, loc)
		}
		if at.After(n) {
			return at, day.AddDate(0, 0, -1).Format("2006-01-02")
		}
	}
}

// DueRow is one customer's balance from approved khata records.
type DueRow struct {
	CustomerID, Name string
	Due              float64
	Entries          int
	LastEntryAt      time.Time
}

// counts reports whether a khata row is part of the ledger: approved, not rejected, amount known.
func counts(k *store.Khata, shopID string) bool {
	return k.ShopID == shopID && k.Confirmed && !k.Dismissed && k.Amount != nil
}

// signedDue is the row's effect on the customer's due: credit minus its paid part, or minus a
// payment.
func signedDue(k *store.Khata) float64 {
	if k.Type == "PAYMENT" {
		return -*k.Amount
	}
	d := *k.Amount
	if k.PaidAmount != nil {
		d -= *k.PaidAmount
	}
	return d
}

// CustomerLedger groups approved khata by customer ID (D-18): two customers with the same name
// stay apart, and one customer's rows under spellings of the name stay together. Rows without a
// customer ID group by name. LastEntryAt is the newest row. Sorted by due, highest first.
func CustomerLedger(s *store.MemStore, shopID string) []DueRow {
	rows := map[string]*DueRow{}
	for _, k := range s.Khata {
		if !counts(k, shopID) {
			continue
		}
		key := k.CustomerID
		if key == "" {
			key = "name:" + k.CustomerName
		}
		r := rows[key]
		if r == nil {
			r = &DueRow{CustomerID: k.CustomerID, Name: k.CustomerName}
			if c := s.Customers[k.CustomerID]; c != nil {
				r.Name = c.Name
			}
			rows[key] = r
		}
		r.Due += signedDue(k)
		r.Entries++
		if k.CreatedAt.After(r.LastEntryAt) {
			r.LastEntryAt = k.CreatedAt
		}
	}
	out := make([]DueRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Due != out[j].Due {
			return out[i].Due > out[j].Due
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Totals are the dashboard's figures for one shop-local date (contract §4.2: "…Today").
// Given and Recovered count approved, not-rejected rows of that date; OpenDues counts customers
// whose all-time due (CustomerLedger) is above zero; NeedsReview counts rows waiting for the
// owner, matching the needsReview list.
type Totals struct {
	Given, Recovered float64
	OpenDues         int
	NeedsReview      int
}

// KhataDate is the shop-local date of a khata row: its session's date, else its creation day.
func KhataDate(s *store.MemStore, k *store.Khata) string {
	if sess := s.Sessions[k.SessionID]; sess != nil && sess.Date != "" {
		return sess.Date
	}
	return ShopDate(s.Shops[k.ShopID], k.CreatedAt)
}

// DashboardTotals computes Totals for date (D-36), from the same rows CustomerLedger uses (D-17).
func DashboardTotals(s *store.MemStore, shopID, date string) Totals {
	var t Totals
	for _, k := range s.Khata {
		if k.ShopID == shopID && k.NeedsReview && !k.Dismissed {
			t.NeedsReview++
		}
		if !counts(k, shopID) || KhataDate(s, k) != date {
			continue
		}
		if k.Type == "PAYMENT" {
			t.Recovered += *k.Amount
			continue
		}
		t.Given += *k.Amount
		if k.PaidAmount != nil {
			t.Recovered += *k.PaidAmount
		}
	}
	for _, r := range CustomerLedger(s, shopID) {
		if r.Due > 0.005 {
			t.OpenDues++
		}
	}
	return t
}

// BuildChatContext is the assistant's only view of the shop (ADR-026): one fact per line from
// structured data of this shop, and the sessions those facts come from. Pending khata are
// labelled so the model never reports them as dues. Lines are sorted so the same data always
// gives the same context.
func BuildChatContext(s *store.MemStore, shopID string) (ctx string, sessions []string) {
	// q quotes free text (names, evidence) and breaks any "session:" inside it, so only the
	// structural session tokens can be read as citations (D-41).
	q := func(t string) string { return strconv.Quote(strings.ReplaceAll(t, "session:", "session :")) }
	var lines []string
	cited := map[string]bool{}
	cite := func(id string) {
		if id != "" {
			cited[id] = true
		}
	}
	for _, r := range CustomerLedger(s, shopID) {
		lines = append(lines, fmt.Sprintf("khata_due: customer=%s due_rupees=%.0f approved_entries=%d", q(r.Name), r.Due, r.Entries))
	}
	for _, k := range s.Khata {
		if k.ShopID != shopID || k.Dismissed {
			continue
		}
		amt := "unknown"
		if k.Amount != nil {
			amt = fmt.Sprintf("%.0f", *k.Amount)
		}
		state := "PENDING_OWNER_APPROVAL"
		if k.Confirmed {
			state = "APPROVED"
		}
		lines = append(lines, fmt.Sprintf("khata_entry: customer=%s type=%s amount_rupees=%s status=%s evidence=%s, session:%s", q(k.CustomerName), k.Type, amt, state, q(k.Excerpt), k.SessionID))
		cite(k.SessionID)
	}
	for _, d := range s.Demand {
		if d.ShopID == shopID && !d.Dismissed {
			lines = append(lines, fmt.Sprintf("demand: item=%s count=%d status=%s evidence=%s, session:%s", q(d.ItemName), d.Count, d.Status, q(d.Excerpt), d.SessionID))
			cite(d.SessionID)
		}
	}
	for _, f := range s.Feedback {
		if f.ShopID == shopID && !f.Dismissed {
			lines = append(lines, fmt.Sprintf("feedback: category=%s sentiment=%s text=%s evidence=%s, session:%s", f.Category, f.Sentiment, q(f.Text), q(f.Excerpt), f.SessionID))
			cite(f.SessionID)
		}
	}
	sort.Strings(lines)
	for id := range cited {
		sessions = append(sessions, id)
	}
	sort.Strings(sessions)
	if len(lines) == 0 {
		return "no records yet for this shop", sessions
	}
	return strings.Join(lines, "\n"), sessions
}
