package main

// QA gate P2 (qa/p2/test-plan.md v2, cases P2-TZ-*): shop-local dates and the nightly schedule.

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"voice-book-keeper/backend/internal/llm"
	"voice-book-keeper/backend/internal/store"
)

func p2Plain(t *testing.T) (*App, string) {
	return p2StubApp(t, p2NewSTT("[A/customer] x\n"), p2FixedLLM(llm.Extraction{}))
}

func p2ChunkRow(app *App, id string) store.Chunk {
	app.S.Mu.Lock()
	defer app.S.Mu.Unlock()
	return *app.S.Chunks[id]
}

func p2SetTZ(app *App, tz string) {
	app.S.Mu.Lock()
	app.S.Shops["shop-1"].Timezone = tz
	app.S.Mu.Unlock()
}

// P2-TZ-D01: the chunk date is the shop-local (IST) day of startedAt, whatever offset was sent.
func TestQA_P2_TZ_D01_ChunkDateIsShopLocal(t *testing.T) {
	app, base := p2Plain(t)
	rows := []struct{ at, date string }{
		{"2026-12-04T18:29:59Z", "2026-12-04"},
		{"2026-12-04T18:30:00Z", "2026-12-05"},
		{"2026-12-04T19:00:00Z", "2026-12-05"},
		{"2026-12-05T00:30:00+05:30", "2026-12-05"},
		{"2026-12-04T23:30:00-08:00", "2026-12-05"},
	}
	ids := map[string][]string{}
	for i, r := range rows {
		id := p2Upload(t, base, i, r.at, []byte(fmt.Sprint("tz", i)))
		c := p2ChunkRow(app, id)
		if c.Date != r.date || !strings.Contains(c.Path, filepath.Join("audio", "shop-1", r.date)+string(filepath.Separator)) {
			t.Errorf("%s: date %s path %s, want %s", r.at, c.Date, c.Path, r.date)
		}
		ids[r.date] = append(ids[r.date], id)
	}
	for date, want := range ids {
		l := qaList(p2Mut(t, base, `query($d: Date!){ chunks(shopId:"shop-1", date:$d){ id } }`, map[string]any{"d": date}), "chunks")
		if len(l) != len(want) {
			t.Errorf("chunks(%s) lists %d, want %d", date, len(l), len(want))
		}
	}
	s := p2Session(app, "2026-12-05")
	if s == nil || len(s.AudioChunkIds) != 4 {
		t.Errorf("12-05 session %+v, want one session with 4 chunks", s)
	}
}

// P2-TZ-D02: changing the shop time zone affects later chunks only.
func TestQA_P2_TZ_D02_TimezoneChange(t *testing.T) {
	app, base := p2Plain(t)
	p2SetTZ(app, "UTC")
	a := p2Upload(t, base, 0, "2026-12-04T19:00:00Z", []byte("a"))
	out := p2Mut(t, base, `mutation($input: UpdateShopInput!){ updateShopSettings(shopId:"shop-1", input:$input){ timezone } }`, map[string]any{"input": map[string]any{"timezone": "Asia/Kolkata"}})
	if dig(out, "data", "updateShopSettings", "timezone") != "Asia/Kolkata" {
		t.Fatalf("update %v", out)
	}
	b := p2Upload(t, base, 1, "2026-12-04T19:05:00Z", []byte("b"))
	if da, db := p2ChunkRow(app, a).Date, p2ChunkRow(app, b).Date; da != "2026-12-04" || db != "2026-12-05" {
		t.Errorf("dates %s %s, want 2026-12-04 2026-12-05", da, db)
	}
}

// P2-TZ-D03: the same seq on two shop-days is two chunks, no CHUNK_CONFLICT.
func TestQA_P2_TZ_D03_SameSeqTwoDays(t *testing.T) {
	_, base := p2Plain(t)
	p2Upload(t, base, 0, "2026-12-04T18:29:00Z", []byte("day1"))
	code, out := qaUpload(t, base, qaToken("shop-1"), qaFields("shop-1", "device-1", 0, "2026-12-04T18:31:00Z", []byte("day2")), []byte("day2"), false)
	if code != 201 {
		t.Errorf("second day seq 0: %d %v", code, out)
	}
}

// P2-TZ-D04: NightlyRun boundaries in Asia/Kolkata.
func TestQA_P2_TZ_D04_NightlyRunBoundaries(t *testing.T) {
	ist, _ := time.LoadLocation("Asia/Kolkata")
	d := func(y int, m time.Month, dd, h, mi, s int) time.Time { return time.Date(y, m, dd, h, mi, s, 0, ist) }
	rows := []struct {
		now  time.Time
		at   time.Time
		date string
	}{
		{d(2026, 12, 4, 23, 59, 59), d(2026, 12, 5, 0, 5, 0), "2026-12-04"},
		{d(2026, 12, 5, 0, 4, 59), d(2026, 12, 5, 0, 5, 0), "2026-12-04"},
		{d(2026, 12, 5, 0, 5, 0), d(2026, 12, 6, 0, 5, 0), "2026-12-05"},
		{d(2026, 12, 5, 0, 5, 1), d(2026, 12, 6, 0, 5, 0), "2026-12-05"},
		{time.Date(2026, 12, 4, 18, 40, 0, 0, time.UTC), d(2026, 12, 6, 0, 5, 0), "2026-12-05"},
		{d(2027, 1, 1, 0, 1, 0), d(2027, 1, 1, 0, 5, 0), "2026-12-31"},
		{d(2028, 3, 1, 0, 1, 0), d(2028, 3, 1, 0, 5, 0), "2028-02-29"},
	}
	for _, r := range rows {
		at, date := NightlyRun(r.now, ist)
		if !at.Equal(r.at) || date != r.date || !at.After(r.now) {
			t.Errorf("now %v: at %v date %s, want %v %s", r.now, at, date, r.at, r.date)
		}
	}
	t.Log("record: now = 00:05:00 exactly schedules the next day (at must be strictly after now)")
}

// p2Chain runs NightlyRun n times from start (now = previous at).
func p2Chain(start time.Time, loc *time.Location, n int) (ats []time.Time, dates []string) {
	now := start
	for i := 0; i < n; i++ {
		at, date := NightlyRun(now, loc)
		ats, dates = append(ats, at), append(dates, date)
		now = at
	}
	return
}

// P2-TZ-D05: consecutive nightly runs: no gap, no repeat, also over DST and skipped midnights (D-48).
func TestQA_P2_TZ_D05_NightlyRunChains(t *testing.T) {
	ist, _ := time.LoadLocation("Asia/Kolkata")
	ats, dates := p2Chain(time.Date(2026, 1, 1, 0, 0, 0, 0, ist), ist, 400)
	for i := 1; i < len(ats); i++ {
		prev, _ := time.Parse("2006-01-02", dates[i-1])
		if ats[i].Sub(ats[i-1]) != 24*time.Hour || prev.AddDate(0, 0, 1).Format("2006-01-02") != dates[i] {
			t.Errorf("(a) run %d: gap %v dates %s → %s", i, ats[i].Sub(ats[i-1]), dates[i-1], dates[i])
			break
		}
	}

	ny, _ := time.LoadLocation("America/New_York")
	for _, start := range []time.Time{time.Date(2026, 3, 5, 12, 0, 0, 0, ny), time.Date(2026, 10, 29, 12, 0, 0, 0, ny)} {
		ats, dates := p2Chain(start, ny, 6)
		gaps := map[time.Duration]int{}
		for i, at := range ats {
			if l := at.In(ny); l.Hour() != 0 || l.Minute() != 5 {
				t.Errorf("(b) local time %v", l)
			}
			if i > 0 {
				gaps[at.Sub(ats[i-1])]++
				prev, _ := time.Parse("2006-01-02", dates[i-1])
				if prev.AddDate(0, 0, 1).Format("2006-01-02") != dates[i] {
					t.Errorf("(b) dates %s → %s", dates[i-1], dates[i])
				}
			}
		}
		if gaps[23*time.Hour]+gaps[25*time.Hour] != 1 || gaps[24*time.Hour] != 4 {
			t.Errorf("(b) from %v: gaps %v", start, gaps)
		}
	}

	sa, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 9, 3, 0, 0, 0, 0, sa)
	seen := map[string]int{}
	for i := 0; i < 5; i++ {
		at, date := NightlyRun(now, sa)
		if !at.After(now) {
			t.Errorf("[D-48] (c) now %v: at %v not after now", now, at)
			break
		}
		seen[date]++
		now = at
	}
	for _, d := range []string{"2026-09-03", "2026-09-04", "2026-09-05", "2026-09-06"} {
		if seen[d] != 1 {
			t.Errorf("[D-48] (c) America/Santiago: date %s processed %d times, want exactly 1 (dates %v)", d, seen[d], seen)
		}
	}
}

// P2-TZ-D06: dashboard / processingStatus without a date use today's shop date.
func TestQA_P2_TZ_D06_DefaultDate(t *testing.T) {
	for _, tz := range []string{"Asia/Kolkata", "UTC"} {
		app, base := p2Plain(t)
		p2SetTZ(app, tz)
		shop := &store.Shop{Timezone: tz}
		before := ShopDate(shop, time.Now())
		got := dig(p2Mut(t, base, `{ dashboard(shopId:"shop-1"){ date } }`, nil), "data", "dashboard", "date")
		after := ShopDate(shop, time.Now())
		if got != before && got != after {
			t.Errorf("%s: dashboard date %v, want %s", tz, got, before)
		}
		p2Trigger(t, base, before)
		ps := dig(p2Mut(t, base, `{ processingStatus(shopId:"shop-1"){ state } }`, nil), "data", "processingStatus")
		if ps == nil && before == ShopDate(shop, time.Now()) {
			t.Errorf("%s: processingStatus without date did not find today's job", tz)
		}
	}
	t.Log("report D-46: no injectable clock; the default date can only be checked around time.Now()")
}

// P2-TZ-N01: invalid shop time zones fall back to Asia/Kolkata; no panic.
func TestQA_P2_TZ_N01_InvalidZoneFallback(t *testing.T) {
	at := time.Date(2026, 12, 4, 19, 0, 0, 0, time.UTC)
	for _, tz := range []string{"Mars/Base", "", " Asia/Kolkata"} {
		if got := ShopDate(&store.Shop{Timezone: tz}, at); got != "2026-12-05" {
			t.Errorf("tz %q: %s", tz, got)
		}
	}
	if got := ShopDate(nil, at); got != "2026-12-05" {
		t.Errorf("nil shop: %s", got)
	}
	t.Logf("record: tz \"Local\" → %s (expected: treated as invalid → 2026-12-05)", ShopDate(&store.Shop{Timezone: "Local"}, at))
}

// P2-TZ-N02: an invalid time zone rejects the whole update (no partial save) (D-34).
func TestQA_P2_TZ_N02_UpdateShopSettingsAtomic(t *testing.T) {
	app, base := p2Plain(t)
	q := `mutation($input: UpdateShopInput!){ updateShopSettings(shopId:"shop-1", input:$input){ name ownerName preferredLanguage timezone } }`
	snap := func() store.Shop {
		app.S.Mu.Lock()
		defer app.S.Mu.Unlock()
		return *app.S.Shops["shop-1"]
	}
	for _, tz := range []string{"Local", "Mars/Base", "asia/kolkata", "../../etc/passwd", "+05:30", "IST", " Asia/Kolkata", "Asia/Kolkata\n"} {
		before := snap()
		out := p2Mut(t, base, q, map[string]any{"input": map[string]any{"name": "N2", "ownerName": "O2", "preferredLanguage": "hi-IN", "timezone": tz}})
		after := snap()
		if qaCode(out) != "BAD_USER_INPUT" || after.Timezone != before.Timezone {
			t.Errorf("tz %q: code %q timezone %q", tz, qaCode(out), after.Timezone)
		}
		if after.Name != before.Name || after.OwnerName != before.OwnerName || after.PreferredLanguage != before.PreferredLanguage {
			t.Errorf("[D-34] tz %q rejected but name/ownerName/language were saved: %q %q %q", tz, after.Name, after.OwnerName, after.PreferredLanguage)
			app.S.Mu.Lock()
			s := app.S.Shops["shop-1"]
			s.Name, s.OwnerName, s.PreferredLanguage = before.Name, before.OwnerName, before.PreferredLanguage
			app.S.Mu.Unlock()
		}
	}
	for _, tz := range []string{"Asia/Kolkata", "Asia/Calcutta", "UTC", ""} {
		prev := snap().Timezone
		out := p2Mut(t, base, q, map[string]any{"input": map[string]any{"timezone": tz}})
		want := tz
		if tz == "" {
			want = prev
		}
		got := dig(p2Mut(t, base, `{ shop(id:"shop-1"){ timezone } }`, nil), "data", "shop", "timezone")
		if qaCode(out) != "" || got != want {
			t.Errorf("valid tz %q: code %q stored %v", tz, qaCode(out), got)
		}
	}
}
