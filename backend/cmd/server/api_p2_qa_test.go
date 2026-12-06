package main

// QA gate P2 (qa/p2/test-plan.md v2): GraphQL validation (P2-GQL-*), /healthz (P2-HZ-*),
// upload edge cases (P2-UP-*) and the contract E2E in two apps (P2-CT-N04).

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"voice-book-keeper/backend/internal/contract"
	"voice-book-keeper/backend/internal/store"
)

var p2BadDates = []string{"2026-13-45", "2026-02-30", "2026-02-29", "04-12-2026", "2026/12/05", "2026-12-5", "2026-12-05T00:00:00Z", " 2026-12-05", "２０２６-１２-０５", "x' OR 1=1"}

func p2NoJob(t *testing.T, e *p2FakeEnv, snap, label string) {
	t.Helper()
	if s := qaSnapshot(e.App, "shop-1"); s != snap {
		t.Errorf("%s: store changed", label)
	}
	if n := len(e.FG.Requests()); n != 0 {
		t.Errorf("%s: %d model calls", label, n)
	}
}

// P2-GQL-N01: triggerProcessing rejects every date that is not a real YYYY-MM-DD (D-20).
func TestQA_P2_GQL_N01_TriggerDateValidation(t *testing.T) {
	e := p2FakeApp(t)
	p2Upload(t, e.Base, 0, p2At(0), p2Suresh)
	snap := qaSnapshot(e.App, "shop-1")
	for _, d := range p2BadDates {
		lit, _ := json.Marshal(d)
		for name, out := range map[string]map[string]any{
			"literal":  p2Mut(t, e.Base, `mutation{ triggerProcessing(shopId:"shop-1", date:`+string(lit)+`){ id } }`, nil),
			"variable": p2Mut(t, e.Base, p2TriggerQ, map[string]any{"d": d}),
		} {
			if qaCode(out) != "BAD_USER_INPUT" {
				t.Errorf("%s %q: %v", name, d, out)
			}
			if errs, _ := out["errors"].([]any); len(errs) == 0 {
				continue
			}
			if msg, _ := dig(out["errors"].([]any)[0], "message").(string); msg == "" {
				t.Errorf("%s %q: error without message", name, d)
			}
		}
		ps := dig(p2Mut(t, e.Base, `query($d: Date!){ processingStatus(shopId:"shop-1", date:$d){ state } }`, map[string]any{"d": d}), "data", "processingStatus")
		if ps != nil {
			t.Errorf("%q: job created %v", d, ps)
		}
		p2NoJob(t, e, snap, d)
	}
	if j := p2Trigger(t, e.Base, "2028-02-29"); j["state"] == nil {
		t.Errorf("2028-02-29: %v", j)
	}
}

// P2-GQL-N02: an empty, null or missing date is BAD_USER_INPUT, not "today" (D-33).
func TestQA_P2_GQL_N02_MissingDate(t *testing.T) {
	e := p2FakeApp(t)
	snap := qaSnapshot(e.App, "shop-1")
	rows := map[string]map[string]any{
		`date:""`:       p2Mut(t, e.Base, `mutation{ triggerProcessing(shopId:"shop-1", date:""){ id } }`, nil),
		`date:null`:     p2Mut(t, e.Base, `mutation{ triggerProcessing(shopId:"shop-1", date:null){ id } }`, nil),
		`$d not sent`:   p2Mut(t, e.Base, p2TriggerQ, map[string]any{}),
		`$d = 20261205`: p2Mut(t, e.Base, p2TriggerQ, map[string]any{"d": 20261205}),
	}
	for name, out := range rows {
		if qaCode(out) != "BAD_USER_INPUT" {
			t.Errorf("[D-33] triggerProcessing %s: got %v, want BAD_USER_INPUT and nothing created", name, dig(out, "data", "triggerProcessing", "state"))
		}
	}
	p2NoJob(t, e, snap, "missing date")
}

// P2-GQL-N03: wrong shop → FORBIDDEN; unknown shop → UNAUTHENTICATED (a token for a shop that
// does not exist is no session; was NOT_FOUND before tokens were checked against live
// accounts); no shopId → own shop.
func TestQA_P2_GQL_N03_ShopChecks(t *testing.T) {
	e := p2FakeApp(t)
	if out := p2Mut(t, e.Base, `mutation{ triggerProcessing(shopId:"shop-x", date:"2026-12-05"){ id } }`, nil); qaCode(out) != "FORBIDDEN" {
		t.Errorf("(a) %v", out)
	}
	out := qaGQL(t, e.Base, qaToken("shop-gone"), `mutation{ triggerProcessing(shopId:"shop-gone", date:"2026-12-05"){ id } }`, nil)
	e.App.S.Mu.Lock()
	jobs, sessions := len(e.App.S.Jobs), len(e.App.S.Sessions)
	e.App.S.Mu.Unlock()
	if qaCode(out) != "UNAUTHENTICATED" || jobs != 0 || sessions != 0 {
		t.Errorf("(b) %v jobs %d sessions %d", out, jobs, sessions)
	}
	if out := p2Mut(t, e.Base, `mutation{ triggerProcessing(date:"2026-12-05"){ state } }`, nil); dig(out, "data", "triggerProcessing", "state") != "DONE" || p2Job(e.App, "shop-1", p2Day) == nil {
		t.Errorf("(c) %v", out)
	}
}

// P2-GQL-N04: read queries with an invalid date answer BAD_USER_INPUT (D-33), never 500/empty.
func TestQA_P2_GQL_N04_ReadQueriesBadDate(t *testing.T) {
	e := p2FakeApp(t)
	qs := map[string]string{
		"dashboard":        `{ dashboard(shopId:"shop-1", date:"2026-13-45"){ date } }`,
		"transcripts":      `{ transcripts(shopId:"shop-1", date:"2026-13-45"){ id } }`,
		"chunks":           `{ chunks(shopId:"shop-1", date:"2026-13-45"){ id } }`,
		"processingStatus": `{ processingStatus(shopId:"shop-1", date:"2026-13-45"){ state } }`,
		"demandBoard":      `{ demandBoard(shopId:"shop-1", period:DAILY, date:"2026-13-45"){ id } }`,
		"feedbackBoard":    `{ feedbackBoard(shopId:"shop-1", period:DAILY, date:"2026-13-45"){ id } }`,
		"report":           `{ report(shopId:"shop-1", period:DAILY, date:"2026-13-45"){ score } }`,
	}
	for name, q := range qs {
		b, _ := json.Marshal(map[string]any{"query": q})
		code, raw := qaPost(t, e.Base, qaToken("shop-1"), b)
		if code >= 500 || len(raw) == 0 {
			t.Errorf("%s: HTTP %d body %q", name, code, raw)
			continue
		}
		var out map[string]any
		_ = json.Unmarshal(raw, &out)
		if qaCode(out) != "BAD_USER_INPUT" {
			t.Errorf("[D-33] %s(date:\"2026-13-45\"): got %.80s, want BAD_USER_INPUT", name, raw)
		}
	}
}

// P2-GQL-N05: invalid enum and negative amounts are BAD_USER_INPUT; the row is unchanged.
func TestQA_P2_GQL_N05_InvalidInputs(t *testing.T) {
	app, base := p2Plain(t)
	p2SeedRows(app, p2Row{id: "k1", cust: "c1", name: "Suresh", amount: p2F(300), state: "approved"})
	app.S.Mu.Lock()
	app.S.Demand["d1"] = &store.Demand{ID: "d1", ShopID: "shop-1", ItemName: "Maggi", Status: "OPEN", Count: 1}
	app.S.Mu.Unlock()
	rows := map[string]string{
		"setDemandStatus BOGUS": `mutation{ setDemandStatus(id:"d1", status:BOGUS){ id status } }`,
		"updateKhataEntry -5":   `mutation{ updateKhataEntry(id:"k1", amount:-5){ id amount } }`,
		"markKhataPaid -5":      `mutation{ markKhataPaid(khataEntryId:"k1", amount:-5){ id paidAmount } }`,
	}
	for name, q := range rows {
		before := p2Records(app, "shop-1")
		out := p2Mut(t, base, q, nil)
		if qaCode(out) != "BAD_USER_INPUT" {
			t.Errorf("[D-50] %s: got %v, want BAD_USER_INPUT", name, out["data"])
		}
		if after := p2Records(app, "shop-1"); fmt.Sprint(after) != fmt.Sprint(before) {
			t.Errorf("[D-50] %s: row changed", name)
			p2Reset(app)
		}
	}
}

func p2Reset(app *App) {
	app.S.Mu.Lock()
	defer app.S.Mu.Unlock()
	app.S.Demand["d1"].Status = "OPEN"
	k := app.S.Khata["k1"]
	k.Amount, k.PaidAmount = p2F(300), nil
}

func p2Do(t *testing.T, method, url, tok string) (*http.Response, []byte) {
	t.Helper()
	req, _ := http.NewRequest(method, url, nil)
	if tok != "" {
		req.Header.Set("Authorization", tok)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, b
}

// P2-HZ-D01: CORS preflight: 204, no body, no JSON content type (D-24).
func TestQA_P2_HZ_D01_Preflight(t *testing.T) {
	e := p2FakeApp(t)
	for _, p := range []string{"/health", "/healthz", "/graphql", "/api/upload/chunk"} {
		resp, body := p2Do(t, "OPTIONS", e.Base+p, "")
		if resp.StatusCode != 204 || len(body) != 0 || strings.Contains(resp.Header.Get("Content-Type"), "json") {
			t.Errorf("%s: %d body %q type %q", p, resp.StatusCode, body, resp.Header.Get("Content-Type"))
		}
		if cl := resp.Header.Get("Content-Length"); cl != "" && cl != "0" {
			t.Errorf("%s: Content-Length %q", p, cl)
		}
		if resp.Header.Get("Access-Control-Allow-Origin") != "*" || !strings.Contains(resp.Header.Get("Access-Control-Allow-Methods"), "OPTIONS") {
			t.Errorf("%s: CORS headers %v", p, resp.Header)
		}
	}
}

// P2-HZ-N01: both health routes allow anonymous requests; HEAD has no body.
func TestQA_P2_HZ_N01_NoAuth(t *testing.T) {
	e := p2FakeApp(t)
	for _, path := range []string{"/health", "/healthz"} {
		for _, m := range []string{"GET", "POST", "HEAD"} {
			resp, body := p2Do(t, m, e.Base+path, "Bearer garbage")
			if resp.StatusCode != 200 || (m == "HEAD") != (len(body) == 0) {
				t.Errorf("%s %s: %d body %q", m, path, resp.StatusCode, body)
			}
		}
	}
}

// P2-UP-N01: codec spelling (record; expected: case-insensitive, stored as audio/webm).
func TestQA_P2_UP_N01_CodecSpelling(t *testing.T) {
	app, base := p2Plain(t)
	for i, codec := range []string{"AUDIO/WEBM", "Audio/Webm;codecs=opus", " audio/webm"} {
		f := []byte(fmt.Sprint("codec", i))
		fields := qaFields("shop-1", "device-1", i, p2At(i), f)
		fields["codec"] = codec
		code, out := qaUpload(t, base, qaToken("shop-1"), fields, f, false)
		stored := ""
		if id, _ := out["chunkId"].(string); id != "" {
			stored = p2ChunkRow(app, id).Codec
		}
		t.Logf("record: codec %q → HTTP %d, stored %q (expected 201 / audio/webm)", codec, code, stored)
	}
}

// P2-UP-N02: a seq already holding other bytes answers CHUNK_CONFLICT every time (D-45).
func TestQA_P2_UP_N02_ConflictDeterministic(t *testing.T) {
	answers := map[int]int{}
	for i := 0; i < 50; i++ {
		_, base := p2Plain(t)
		p2Upload(t, base, 0, p2At(0), []byte("bytes-A"))
		p2Upload(t, base, 1, p2At(1), []byte("bytes-B"))
		code, _ := qaUpload(t, base, qaToken("shop-1"), qaFields("shop-1", "device-1", 1, p2At(1), []byte("bytes-A")), []byte("bytes-A"), false)
		answers[code]++
	}
	if answers[409] != 50 {
		t.Errorf("[D-45] seq 1 re-sent with seq 0's bytes: answers %v over 50 fresh apps; want 409 CHUNK_CONFLICT every time", answers)
	}
}

// P2-UP-N03: stored file extension per codec (record).
func TestQA_P2_UP_N03_Extension(t *testing.T) {
	app, base := p2Plain(t)
	for i, codec := range []string{"audio/ogg", "audio/mpeg"} {
		f := []byte(fmt.Sprint("ext", i))
		fields := qaFields("shop-1", "device-1", i, p2At(i), f)
		fields["codec"] = codec
		code, out := qaUpload(t, base, qaToken("shop-1"), fields, f, false)
		if code != 201 {
			t.Errorf("%s: %d %v", codec, code, out)
			continue
		}
		t.Logf("record: %s stored as %s", codec, filepath.Ext(p2ChunkRow(app, out["chunkId"].(string)).Path))
	}
}

// P2-CT-N04: the full contract E2E passes in two fresh apps in one process; shapes are equal.
func TestQA_P2_CT_N04_TwoAppsOneProcess(t *testing.T) {
	examples, err := contract.All()
	if err != nil {
		t.Fatal(err)
	}
	var runs [2]map[string]any
	for i := range runs {
		app, api, _ := newFakeBackedApp(t)
		runs[i] = map[string]any{}
		vals := prepareContractRun(t, app, api.URL, examples)
		for _, ex := range examples {
			got := call(t, api.URL, ex, vals)
			switch ex.Name {
			case "05-needs-review":
				if l, _ := dig(got, "data", "needsReview").([]any); len(l) > 0 {
					vals["pendingKhataId"], _ = dig(l[0], "id").(string)
				}
			case "11-feedback-board":
				if l, _ := dig(got, "data", "feedbackBoard").([]any); len(l) > 0 {
					vals["feedbackId"], _ = dig(l[0], "id").(string)
				}
			}
			var want any
			_ = json.Unmarshal(ex.Response, &want)
			if d := contract.ShapeDiff(want, got, ex.Name); len(d) > 0 {
				t.Errorf("app %d: %v", i+1, d)
			}
			runs[i][ex.Name] = got
		}
	}
	for _, ex := range examples {
		if d := contract.ShapeDiff(runs[0][ex.Name], runs[1][ex.Name], ex.Name); len(d) > 0 {
			t.Errorf("app 1 vs app 2: %v", d)
		}
	}
	_ = context.Background
}

// P2-CT-N03: agent examples are queries by the server's own parser; mutations are detected.
func TestQA_P2_CT_N03_AgentExamplesReadOnly(t *testing.T) {
	isMutation := func(q string) bool {
		return strings.HasPrefix(strings.TrimSpace(cleanQuery(q)), "mutation")
	}
	all, _ := contract.All()
	n := 0
	for _, ex := range all {
		agent := false
		for _, c := range ex.Consumers {
			agent = agent || c == "agent"
		}
		if !agent || ex.Kind != "graphql" {
			continue
		}
		if ex.Name == "02-login" {
			t.Logf("record: 02-login is an agent mutation (readOnly:false): the auth bootstrap, it writes no shop data")
			continue
		}
		n++
		if isMutation(ex.Request.Query) || RootField(ex.Request.Query) == "" {
			t.Errorf("agent example %s is not a read-only query (root %q)", ex.Name, RootField(ex.Request.Query))
		}
	}
	for _, q := range []string{"# c\nmutation { confirmExtraction(id:\"x\", kind:KHATA) }", "  mutation { dismissExtraction(id:\"x\", kind:KHATA) }"} {
		if !isMutation(q) {
			t.Errorf("synthetic mutation not detected: %q", q)
		}
	}
	t.Logf("record: %d agent examples checked", n)
}
