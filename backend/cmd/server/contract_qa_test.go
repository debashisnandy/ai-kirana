package main

// QA gate P1 (qa/p1/test-plan.md v2): contract behaviour rules (§11.2) tested as a black box
// against the real handler + real Gemini client + fake Gemini.

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"voice-book-keeper/backend/internal/auth"
	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/contract"
	"voice-book-keeper/backend/internal/fakegemini"
	"voice-book-keeper/backend/internal/fixtures"
	"voice-book-keeper/backend/internal/store"
)

const (
	qNeedsReview = `query($shopId: ID!){ needsReview(shopId: $shopId){ id customer { name } amount confirmed needsReview sessionId } }`
	qDues        = `query($shopId: ID!){ customerDues(shopId: $shopId){ customer { name } totalDue } }`
	qTrigger     = `mutation($shopId: ID!, $date: Date!){ triggerProcessing(shopId: $shopId, date: $date){ state processedChunks totalChunks } }`
	qConfirm     = `mutation($id: ID!, $kind: ExtractionKind!){ confirmExtraction(id: $id, kind: $kind) }`
	qDismiss     = `mutation($id: ID!, $kind: ExtractionKind!){ dismissExtraction(id: $id, kind: $kind) }`
	qDemand      = `query($shopId: ID!, $date: Date!){ demandBoard(shopId: $shopId, period: DAILY, date: $date){ id itemName sessionId } }`
	qFeedback    = `query($shopId: ID!, $date: Date!){ feedbackBoard(shopId: $shopId, period: DAILY, date: $date){ id sessionId } }`
	qTranscripts = `query($shopId: ID!, $date: Date!){ transcripts(shopId: $shopId, date: $date){ id language status transcript } }`
)

// qaRunFixture uploads one fixture chunk for date and triggers processing; returns the job.
func qaRunFixture(t *testing.T, base, name, date string) map[string]any {
	t.Helper()
	f, ok := fixtures.ByName(name)
	if !ok {
		t.Fatalf("fixture %s", name)
	}
	qaMustUpload(t, base, 0, date+"T10:00:00+05:30", f.AudioMarker())
	out := qaGQL(t, base, qaToken("shop-1"), qTrigger, map[string]any{"shopId": "shop-1", "date": date})
	job, _ := dig(out, "data", "triggerProcessing").(map[string]any)
	if job == nil {
		t.Fatalf("trigger: %v", out)
	}
	return job
}

// P1-CT-D04 (+ PIPE-D01): Hindi fixture end to end: pending ₹300 Suresh khata (ADR-018),
// Maggi demand, one feedback, language hi-IN, one call per model, dues only after approval.
func TestQA_Contract_HindiEndToEnd(t *testing.T) {
	_, api, fg := qaApp(t)
	tok, date := qaToken("shop-1"), "2026-12-01"
	job := qaRunFixture(t, api.URL, "hi-credit-suresh", date)
	if job["state"] != "DONE" {
		t.Fatalf("job = %v", job)
	}
	nr := qaList(qaGQL(t, api.URL, tok, qNeedsReview, map[string]any{"shopId": "shop-1"}), "needsReview")
	if len(nr) != 1 {
		t.Fatalf("needsReview = %v", nr)
	}
	k := nr[0].(map[string]any)
	if dig(k, "customer", "name") != "Suresh" || k["amount"] != 300.0 || k["confirmed"] != false || k["needsReview"] != true {
		t.Fatalf("pending khata wrong: %v", k)
	}
	dem := qaList(qaGQL(t, api.URL, tok, qDemand, map[string]any{"shopId": "shop-1", "date": date}), "demandBoard")
	if len(dem) != 1 || dig(dem[0], "itemName") != "Maggi" {
		t.Errorf("demand = %v, want [Maggi]", dem)
	}
	if fb := qaList(qaGQL(t, api.URL, tok, qFeedback, map[string]any{"shopId": "shop-1", "date": date}), "feedbackBoard"); len(fb) != 1 {
		t.Errorf("feedback = %v, want 1", fb)
	}
	tr := qaList(qaGQL(t, api.URL, tok, qTranscripts, map[string]any{"shopId": "shop-1", "date": date}), "transcripts")
	if len(tr) != 1 || dig(tr[0], "language") != "hi-IN" {
		t.Errorf("transcripts = %v, want language hi-IN", tr)
	}
	var au, tx int
	for _, r := range fg.Requests() {
		if r.Kind == "transcribe" && r.Model == config.DefaultAudioModel {
			au++
		}
		if r.Kind == "extract" && r.Model == config.DefaultTextModel {
			tx++
		}
	}
	if au != 1 || tx != 1 || len(fg.Requests()) != 2 {
		t.Errorf("model calls: transcribe@audio=%d extract@text=%d total=%d, want 1/1/2", au, tx, len(fg.Requests()))
	}
	if d := qaList(qaGQL(t, api.URL, tok, qDues, map[string]any{"shopId": "shop-1"}), "customerDues"); len(d) != 0 {
		t.Fatalf("pending khata must not be in dues: %v", d)
	}
	if out := qaGQL(t, api.URL, tok, qConfirm, map[string]any{"id": k["id"], "kind": "KHATA"}); dig(out, "data", "confirmExtraction") != true {
		t.Fatalf("confirm: %v", out)
	}
	d := qaList(qaGQL(t, api.URL, tok, qDues, map[string]any{"shopId": "shop-1"}), "customerDues")
	if len(d) != 1 || dig(d[0], "customer", "name") != "Suresh" || dig(d[0], "totalDue") != 300.0 {
		t.Fatalf("dues after approval = %v, want Suresh 300", d)
	}
}

// P1-CT-D05: unclear amount stays null in JSON (never 0), the record is pending, and after
// approval Ramesh is not listed with 0 in dues (§11.2 rule 5).
func TestQA_Contract_UnclearAmountIsNull(t *testing.T) {
	_, api, _ := qaApp(t)
	tok := qaToken("shop-1")
	if job := qaRunFixture(t, api.URL, "hi-unclear-amount", "2026-12-01"); job["state"] != "DONE" {
		t.Fatalf("job = %v", job)
	}
	nr := qaList(qaGQL(t, api.URL, tok, qNeedsReview, map[string]any{"shopId": "shop-1"}), "needsReview")
	if len(nr) != 1 {
		t.Fatalf("needsReview = %v", nr)
	}
	k := nr[0].(map[string]any)
	amt, present := k["amount"]
	if !present || amt != nil || k["confirmed"] != false || k["needsReview"] != true {
		t.Fatalf("unclear khata: %v (amount must be present and null)", k)
	}
	qaGQL(t, api.URL, tok, qConfirm, map[string]any{"id": k["id"], "kind": "KHATA"})
	for _, d := range qaList(qaGQL(t, api.URL, tok, qDues, map[string]any{"shopId": "shop-1"}), "customerDues") {
		if dig(d, "customer", "name") == "Ramesh" {
			t.Fatalf("Ramesh listed in dues with an unclear amount: %v", d)
		}
	}
}

// P1-CT-D06: silence: job DONE, one transcribe call, no extraction call, no records, empty
// transcript.
func TestQA_Contract_NoSpeech(t *testing.T) {
	_, api, fg := qaApp(t)
	tok, date := qaToken("shop-1"), "2026-12-01"
	if job := qaRunFixture(t, api.URL, "no-speech", date); job["state"] != "DONE" {
		t.Fatalf("job = %v", job)
	}
	if c := qaCalls(fg); c["transcribe"] != 1 || c["extract"] != 0 {
		t.Fatalf("calls = %v, want transcribe 1, extract 0", c)
	}
	if l := qaList(qaGQL(t, api.URL, tok, qNeedsReview, map[string]any{"shopId": "shop-1"}), "needsReview"); len(l) != 0 {
		t.Errorf("needsReview = %v", l)
	}
	if l := qaList(qaGQL(t, api.URL, tok, qDemand, map[string]any{"shopId": "shop-1", "date": date}), "demandBoard"); len(l) != 0 {
		t.Errorf("demandBoard = %v", l)
	}
	if l := qaList(qaGQL(t, api.URL, tok, qFeedback, map[string]any{"shopId": "shop-1", "date": date}), "feedbackBoard"); len(l) != 0 {
		t.Errorf("feedbackBoard = %v", l)
	}
	for _, s := range qaList(qaGQL(t, api.URL, tok, qTranscripts, map[string]any{"shopId": "shop-1", "date": date}), "transcripts") {
		if tr, _ := dig(s, "transcript").(string); strings.TrimSpace(tr) != "" {
			t.Errorf("transcript must be empty: %q", tr)
		}
	}
}

// qaJWT builds a token by hand (auth.Sign always sets exp = now + 7 days).
func qaJWT(secret []byte, c auth.Claims) string {
	enc := func(v any) string { b, _ := json.Marshal(v); return base64.RawURLEncoding.EncodeToString(b) }
	h, p := enc(map[string]string{"alg": "HS256", "typ": "JWT"}), enc(c)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(h + "." + p))
	return h + "." + p + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// P1-CT-N01: every auth:true example is rejected with no token, garbage, a token signed with
// another secret, and an expired token: REST 401, GraphQL UNAUTHENTICATED with no data.
func TestQA_Contract_AuthRequired(t *testing.T) {
	_, api, _ := qaApp(t)
	orig := auth.Secret
	auth.Secret = []byte("another-secret")
	other, _ := auth.Sign(auth.Claims{Sub: "user-1", ShopID: "shop-1"})
	auth.Secret = orig
	t.Cleanup(func() { auth.Secret = orig })
	expired := qaJWT(auth.Secret, auth.Claims{Sub: "user-1", ShopID: "shop-1", Exp: time.Now().Add(-time.Hour).Unix()})
	toks := map[string]string{"none": "", "garbage": "garbage", "other-secret": other, "expired": expired}

	all, _ := contract.All()
	vals := map[string]string{"pendingKhataId": "k", "feedbackId": "f", "token": "x", "checksum": "c"}
	for _, ex := range all {
		if !ex.Auth {
			continue
		}
		for name, tok := range toks {
			if ex.Kind == "rest" {
				file := []byte(ex.Request.File)
				f := map[string]string{}
				for k, v := range ex.Request.Multipart {
					f[k] = fill(v, map[string]string{"checksum": Checksum(file)}).(string)
				}
				code, out := qaUpload(t, api.URL, tok, f, file, false)
				if code != 401 || dig(out, "error", "code") != "UNAUTHENTICATED" {
					t.Errorf("%s/%s: %d %v, want 401 UNAUTHENTICATED", ex.Name, name, code, out)
				}
				continue
			}
			b, _ := json.Marshal(map[string]any{"query": ex.Request.Query, "variables": fill(ex.Request.Variables, vals)})
			code, raw := qaPost(t, api.URL, tok, b)
			var out map[string]any
			_ = json.Unmarshal(raw, &out)
			if _, hasData := out["data"]; code != 200 || qaCode(out) != "UNAUTHENTICATED" || hasData {
				t.Errorf("%s/%s: %d %s, want UNAUTHENTICATED without data", ex.Name, name, code, raw)
			}
		}
	}
}

// P1-CT-N02: shop isolation (§11.2 rule 8). A shop-2 token cannot read or change shop-1:
// (a) any shopId:"shop-1" call → FORBIDDEN; (b) mutations on shop-1 record ids → NOT_FOUND or
// FORBIDDEN; the shop-1 store is unchanged after every call; (c) without shopId, shop-2 sees
// only its own rows.
func TestQA_Contract_ShopIsolation(t *testing.T) {
	app, api, _ := qaApp(t)
	qaSeedShop2(app)
	if job := qaRunFixture(t, api.URL, "hi-credit-suresh", "2026-12-01"); job["state"] != "DONE" {
		t.Fatalf("setup job: %v", job)
	}
	app.S.Mu.Lock()
	var khataID, demandID, feedbackID, sessionID string
	for id, k := range app.S.Khata {
		if k.ShopID == "shop-1" {
			khataID, sessionID = id, k.SessionID
		}
	}
	for id := range app.S.Demand {
		demandID = id
	}
	for id := range app.S.Feedback {
		feedbackID = id
	}
	amt := 77.0
	app.S.Khata["k-s2"] = &store.Khata{ID: "k-s2", ShopID: "shop-2", CustomerName: "Shop2Cust", Type: "CREDIT", Amount: &amt, NeedsReview: true, CreatedAt: time.Now()}
	app.S.Khata["k-s2c"] = &store.Khata{ID: "k-s2c", ShopID: "shop-2", CustomerName: "Shop2Paid", Type: "CREDIT", Amount: &amt, Confirmed: true, CreatedAt: time.Now()}
	app.S.Mu.Unlock()
	if khataID == "" || demandID == "" || feedbackID == "" {
		t.Fatal("setup produced no shop-1 records")
	}
	t2 := qaToken("shop-2")
	before := qaSnapshot(app, "shop-1")
	s1 := map[string]any{"shopId": "shop-1", "date": "2026-12-01"}

	forbidden := []string{
		qTrigger, qNeedsReview, qTranscripts, qDues,
		`query($shopId: ID!){ khataLedger(shopId: $shopId){ id } }`,
		qDemand, qFeedback,
		`query($shopId: ID!, $date: Date!){ dashboard(shopId: $shopId, date: $date){ needsReviewCount } }`,
		`mutation($shopId: ID!){ updateShopSettings(shopId: $shopId, input: {name: "Hacked"}){ id name } }`,
		`mutation($shopId: ID!){ registerDevice(shopId: $shopId, label: "evil"){ id } }`,
		`mutation($shopId: ID!){ sendChatMessage(shopId: $shopId, message: "who owes me?"){ id content } }`,
		`query($shopId: ID!){ chatHistory(shopId: $shopId){ id } }`,
	}
	for _, q := range forbidden {
		out := qaGQL(t, api.URL, t2, q, s1)
		if c := qaCode(out); c != "FORBIDDEN" {
			t.Errorf("(a) %s: code %q, want FORBIDDEN; body %v", q, c, out)
		}
		if after := qaSnapshot(app, "shop-1"); after != before {
			t.Fatalf("(a) shop-1 store changed by: %s", q)
		}
	}
	byID := []struct {
		q    string
		vars map[string]any
	}{
		{qConfirm, map[string]any{"id": khataID, "kind": "KHATA"}},
		{qDismiss, map[string]any{"id": feedbackID, "kind": "FEEDBACK"}},
		{`mutation($id: ID!){ markKhataPaid(khataEntryId: $id, amount: 1){ id } }`, map[string]any{"id": khataID}},
		{`mutation($id: ID!){ updateKhataEntry(id: $id, amount: 1){ id } }`, map[string]any{"id": khataID}},
		{`mutation($id: ID!){ setDemandStatus(id: $id, status: FULFILLED){ id } }`, map[string]any{"id": demandID}},
		{`mutation($id: ID!){ deleteSession(id: $id) }`, map[string]any{"id": sessionID}},
	}
	for _, c := range byID {
		out := qaGQL(t, api.URL, t2, c.q, c.vars)
		if code := qaCode(out); code != "NOT_FOUND" && code != "FORBIDDEN" {
			t.Errorf("(b) %s: code %q, want NOT_FOUND/FORBIDDEN; body %v", c.q, code, out)
		}
		if after := qaSnapshot(app, "shop-1"); after != before {
			t.Fatalf("(b) shop-1 store changed by: %s", c.q)
		}
	}
	nr := qaList(qaGQL(t, api.URL, t2, `query{ needsReview{ id shopId customer { name } } }`, nil), "needsReview")
	if len(nr) != 1 || dig(nr[0], "id") != "k-s2" {
		t.Errorf("(c) shop-2 needsReview = %v, want only k-s2", nr)
	}
	d := qaList(qaGQL(t, api.URL, t2, `query{ customerDues{ customer { name shopId } totalDue } }`, nil), "customerDues")
	if len(d) != 1 || dig(d[0], "customer", "name") != "Shop2Paid" {
		t.Errorf("(c) shop-2 dues = %v, want only Shop2Paid", d)
	}
}

// P1-CT-N03: confirm/dismiss input errors; the store is unchanged in every row.
func TestQA_Contract_ConfirmDismissInputErrors(t *testing.T) {
	app, api, _ := qaApp(t)
	qaRunFixture(t, api.URL, "hi-credit-suresh", "2026-12-01")
	var kid string
	app.S.Mu.Lock()
	for id := range app.S.Khata {
		kid = id
	}
	app.S.Mu.Unlock()
	tok := qaToken("shop-1")
	before := qaSnapshot(app, "shop-1")
	rows := []struct {
		name string
		vars map[string]any
		want []string
	}{
		{"unknown id", map[string]any{"id": "nope", "kind": "KHATA"}, []string{"NOT_FOUND"}},
		{"kind lower-case", map[string]any{"id": kid, "kind": "khata"}, []string{"BAD_USER_INPUT"}},
		{"kind empty", map[string]any{"id": kid, "kind": ""}, []string{"BAD_USER_INPUT"}},
		{"kind LOAN", map[string]any{"id": kid, "kind": "LOAN"}, []string{"BAD_USER_INPUT"}},
		{"id missing", map[string]any{"kind": "KHATA"}, []string{"BAD_USER_INPUT", "NOT_FOUND"}},
	}
	for _, q := range []string{qConfirm, qDismiss} {
		for _, r := range rows {
			code := qaCode(qaGQL(t, api.URL, tok, q, r.vars))
			ok := false
			for _, w := range r.want {
				ok = ok || code == w
			}
			if !ok {
				t.Errorf("%s / %s: code %q, want %v", q[:30], r.name, code, r.want)
			}
			if qaSnapshot(app, "shop-1") != before {
				t.Fatalf("%s / %s changed the store", q[:30], r.name)
			}
		}
	}
}

// P1-CT-N05: bad logins are UNAUTHENTICATED with no token, and an unknown user and a wrong
// password give the same message (no account enumeration).
func TestQA_Contract_LoginFailures(t *testing.T) {
	_, api, _ := qaApp(t)
	q := `mutation($email: String!, $password: String!){ login(email: $email, password: $password){ token } }`
	msgs := map[string]string{}
	for name, v := range map[string][2]string{
		"wrong password": {"owner@mondal.store", "nope"},
		"unknown email":  {"nobody@x", "demo1234"},
		"empty":          {"", ""},
		"bengali":        {"মালিক@দোকান.ভারত", "পাসওয়ার্ড"},
		"sql-like":       {"' OR 1=1 --", "' OR '1'='1"},
	} {
		b, _ := json.Marshal(map[string]any{"query": q, "variables": map[string]any{"email": v[0], "password": v[1]}})
		_, raw := qaPost(t, api.URL, "", b)
		var out map[string]any
		_ = json.Unmarshal(raw, &out)
		if qaCode(out) != "UNAUTHENTICATED" || dig(out, "data", "login", "token") != nil {
			t.Errorf("%s: %s", name, raw)
		}
		errs, _ := out["errors"].([]any)
		if len(errs) > 0 {
			msgs[name], _ = dig(errs[0], "message").(string)
		}
	}
	if msgs["wrong password"] != msgs["unknown email"] {
		t.Errorf("messages differ (account enumeration): %q vs %q", msgs["wrong password"], msgs["unknown email"])
	}
}

// P1-CT-N06: malformed GraphQL requests give the §11.2 error shape, never a 500 or an empty body.
func TestQA_Contract_MalformedGraphQL(t *testing.T) {
	_, api, _ := qaApp(t)
	tok := qaToken("shop-1")
	for _, c := range []struct {
		name, tok, body, want string
	}{
		{"bad json", tok, `{oops`, "BAD_USER_INPUT"},
		{"empty body", tok, ``, "BAD_USER_INPUT"},
		{"unknown field", tok, `{"query":"{ nope }"}`, "BAD_USER_INPUT"},
		{"bad json, no token", "", `{oops`, "UNAUTHENTICATED"},
	} {
		code, raw := qaPost(t, api.URL, c.tok, []byte(c.body))
		var out map[string]any
		_ = json.Unmarshal(raw, &out)
		errs, _ := out["errors"].([]any)
		msg, _ := dig(firstOrNil(errs), "message").(string)
		if code != 200 || qaCode(out) != c.want || msg == "" {
			t.Errorf("%s: HTTP %d body %q, want 200 with code %s", c.name, code, raw, c.want)
		}
	}
}

func firstOrNil(l []any) any {
	if len(l) == 0 {
		return nil
	}
	return l[0]
}

// P1-CT-N08: model unavailable during chat → UNAVAILABLE in the §11.2 shape; nothing stored.
func TestQA_Contract_ChatUnavailable(t *testing.T) {
	app, api, fg := qaApp(t)
	if err := fg.Inject(fakegemini.Failure{Mode: fakegemini.Mode500, Count: 1, Model: config.DefaultTextModel}); err != nil {
		t.Fatal(err)
	}
	out := qaGQL(t, api.URL, qaToken("shop-1"), `mutation($shopId: ID!){ sendChatMessage(shopId: $shopId, message: "কে টাকা বাকি?"){ id content } }`, map[string]any{"shopId": "shop-1"})
	errs, _ := out["errors"].([]any)
	if qaCode(out) != "UNAVAILABLE" || len(errs) != 1 || dig(errs[0], "message") == nil {
		t.Fatalf("chat with model down: %v", out)
	}
	app.S.Mu.Lock()
	n := len(app.S.Chats)
	app.S.Mu.Unlock()
	if n != 0 {
		t.Fatalf("chat messages stored on failure: %d", n)
	}
	_ = http.StatusOK
}
