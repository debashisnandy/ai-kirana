package main

// Execution-plan v3 P6: no default account, the read-only agent account, Google sign-in and
// shop registration (§3.2–§3.3), and the nightly run for every shop.

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"time"

	"voice-book-keeper/backend/internal/auth"
	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/llm"
	"voice-book-keeper/backend/internal/store"
	"voice-book-keeper/backend/internal/stt"
)

// acctApp is a seeded app with Google sign-in on (test key) and offline providers.
func acctApp(t *testing.T) (*App, string) {
	t.Helper()
	app := &App{S: store.New(), STT: stt.Mock{}, LLM: llm.Mock{}, DataDir: t.TempDir(), Identity: testVerifier()}
	SeedDemo(app.S, &store.Shop{ID: "shop-1", Name: "Mondal Store", PreferredLanguage: "bn-IN", Timezone: "Asia/Kolkata", CreatedAt: time.Now()})
	return app, httpTest(t, app)
}

const (
	qLogin    = `mutation L($email: String!, $password: String!) { login(email: $email, password: $password) { token shop { id } } }`
	qSignIn   = `mutation S($idToken: String!) { signInWithGoogle(idToken: $idToken) { status email displayName auth { token shop { id name } } } }`
	qRegister = `mutation R($idToken: String!, $input: RegisterShopInput!) { registerShop(idToken: $idToken, input: $input) { token shop { id name ownerName preferredLanguage timezone } } }`
)

func goodInput() map[string]any {
	return map[string]any{"shopName": "  Das Store ", "ownerName": "Asha Das", "preferredLanguage": "bn-IN"}
}

// Protects: the constant used to purge the pre-v3 default account is the hash of the published
// password, and a store with that account loses it at start-up.
func TestV3_LegacyDefaultAccountRemoved(t *testing.T) {
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte("vbk-salt:"+"demo1234")))
	if sum != legacyDefaultHash {
		t.Fatal("legacyDefaultHash does not match the published pre-v3 password")
	}
	s := store.New()
	s.Shops["shop-1"] = &store.Shop{ID: "shop-1"}
	s.Users["u1"] = &store.User{ID: "user-1", Email: "owner@mondal.store", ShopID: "shop-1", PassHash: legacyDefaultHash}
	s.Users["keep"] = &store.User{ID: "user-2", Email: "x@y.z", ShopID: "shop-1", GoogleUID: "g"}
	if n := RemoveLegacyDefaultAccounts(s); n != 1 || s.Users["u1"] != nil || s.Users["keep"] == nil {
		t.Fatalf("removed %d, users %v", n, s.Users)
	}
}

// Protects: an empty store has no account; the old demo login and an empty login fail.
func TestV3_EmptyStoreHasNoAccount(t *testing.T) {
	app := &App{S: store.New(), STT: stt.Mock{}, LLM: llm.Mock{}, DataDir: t.TempDir()}
	base := httpTest(t, app)
	if len(app.S.Users) != 0 || len(app.S.Shops) != 0 {
		t.Fatal("new store must be empty")
	}
	for _, v := range [][2]string{{"owner@mondal.store", "demo1234"}, {"", ""}} {
		out := gql(t, base, "", qLogin, map[string]any{"email": v[0], "password": v[1]})
		if qaCode(out) != "UNAUTHENTICATED" {
			t.Errorf("login %q: %v", v[0], out)
		}
	}
}

// Protects: EnsureAgent creates, updates, re-hashes and removes the agent account from config,
// and never creates it for a missing shop or over another user's email.
func TestV3_EnsureAgent(t *testing.T) {
	s := store.New()
	s.Shops["shop-1"] = &store.Shop{ID: "shop-1"}
	cfg := config.Agent{Email: "agent@galla.app", Password: "first-password-000000001", ShopID: "shop-1"}
	if got := EnsureAgent(s, cfg); got != "created" {
		t.Fatalf("got %s", got)
	}
	u := s.Users[agentUserKey]
	if u.Role != auth.RoleAgent || u.GoogleUID != "" || !auth.CheckPassword(cfg.Password, u.PassHash) {
		t.Fatalf("agent %+v", u)
	}
	first := u.PassHash
	if EnsureAgent(s, cfg); s.Users[agentUserKey].PassHash != first {
		t.Fatal("unchanged password must not be re-hashed")
	}
	cfg.Password = "second-password-00000002"
	if got := EnsureAgent(s, cfg); got != "updated" || auth.CheckPassword("first-password-000000001", s.Users[agentUserKey].PassHash) || !auth.CheckPassword(cfg.Password, s.Users[agentUserKey].PassHash) {
		t.Fatal("password change not applied")
	}
	if got := EnsureAgent(s, config.Agent{Email: "a@b.c", Password: cfg.Password, ShopID: "shop-missing"}); got != "no-shop" || s.Users[agentUserKey] != nil {
		t.Fatalf("missing shop: %s", got)
	}
	s.Users["owner"] = &store.User{ID: "user-o", Email: "taken@x.y", ShopID: "shop-1", GoogleUID: "g"}
	if got := EnsureAgent(s, config.Agent{Email: "taken@x.y", Password: cfg.Password, ShopID: "shop-1"}); got != "email-taken" || s.Users[agentUserKey] != nil {
		t.Fatalf("email collision: %s", got)
	}
	EnsureAgent(s, cfg)
	if got := EnsureAgent(s, config.Agent{}); got != "disabled" || s.Users[agentUserKey] != nil {
		t.Fatal("unconfigured agent must be removed (revoked password stops working)")
	}
}

// Protects: the agent logs in with its password, gets the AGENT role, reads its shop, and is
// refused on every mutation, on upload and on another shop (ADR-021, D-108b).
func TestV3_AgentIsReadOnly(t *testing.T) {
	app, base := acctApp(t)
	qaSeedShop2(app)
	out := gql(t, base, "", qLogin, map[string]any{"email": testAgentEmail, "password": testAgentPassword})
	tok, _ := dig(out, "data", "login", "token").(string)
	if tok == "" {
		t.Fatalf("agent login: %v", out)
	}
	c, _ := auth.Parse(tok)
	if c.Role != auth.RoleAgent || c.ShopID != "shop-1" {
		t.Fatalf("claims %+v", c)
	}
	if out := gql(t, base, tok, `query { me { id role } }`, nil); dig(out, "data", "me", "role") != "AGENT" {
		t.Fatalf("me: %v", out)
	}
	for _, q := range []string{`query { needsReview(shopId: "shop-1") { id } }`, `query { customerDues(shopId: "shop-1") { totalDue } }`} {
		if out := gql(t, base, tok, q, nil); out["errors"] != nil {
			t.Errorf("agent read refused: %v", out)
		}
	}
	if out := gql(t, base, tok, `query { needsReview(shopId: "shop-2") { id } }`, nil); qaCode(out) != "FORBIDDEN" {
		t.Errorf("other shop: %v", out)
	}
	for f := range mutationFields {
		if publicFields[f] {
			continue
		}
		out := gql(t, base, tok, `mutation { `+f+`(shopId: "shop-1", id: "x", kind: KHATA, date: "2026-12-06", message: "m", label: "l", deviceId: "d", status: OPEN, khataEntryId: "x", input: {}) { __typename } }`, nil)
		if qaCode(out) != "FORBIDDEN" {
			t.Errorf("agent %s: %v", f, out)
		}
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("shopId", "shop-1")
	fw, _ := mw.CreateFormFile("file", "c.webm")
	_, _ = fw.Write([]byte("x"))
	_ = mw.Close()
	req, _ := http.NewRequest("POST", base+"/api/upload/chunk", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("agent upload: %d", resp.StatusCode)
	}
}

// Protects: owners have no password (any password fails with the same message as a wrong one),
// and a legacy hash is replaced by PBKDF2 on the next successful login.
func TestV3_LoginRules(t *testing.T) {
	app, base := acctApp(t)
	owner := gql(t, base, "", qLogin, map[string]any{"email": testOwnerEmail, "password": ""})
	wrong := gql(t, base, "", qLogin, map[string]any{"email": testAgentEmail, "password": "wrong-password-0000000"})
	if qaCode(owner) != "UNAUTHENTICATED" || qaCode(wrong) != "UNAUTHENTICATED" {
		t.Fatalf("owner %v wrong %v", owner, wrong)
	}
	if dig(owner["errors"].([]any)[0], "message") != dig(wrong["errors"].([]any)[0], "message") {
		t.Fatal("owner-without-password and wrong-password messages differ (account enumeration)")
	}
	legacy := fmt.Sprintf("%x", sha256.Sum256([]byte("vbk-salt:"+"legacy-agent-password-01")))
	app.S.Mu.Lock()
	app.S.Users[agentUserKey].PassHash = legacy
	app.S.Mu.Unlock()
	if out := gql(t, base, "", qLogin, map[string]any{"email": testAgentEmail, "password": "legacy-agent-password-01"}); out["errors"] != nil {
		t.Fatalf("legacy login: %v", out)
	}
	app.S.Mu.Lock()
	h := app.S.Users[agentUserKey].PassHash
	app.S.Mu.Unlock()
	if auth.IsLegacyHash(h) || !auth.CheckPassword("legacy-agent-password-01", h) {
		t.Fatal("legacy hash not replaced after login")
	}
}

// Protects: a known Google account signs in to its shop; a new one gets NEEDS_REGISTRATION and
// nothing is created; bad tokens and a missing verifier are refused.
func TestV3_SignInWithGoogle(t *testing.T) {
	app, base := acctApp(t)
	out := gql(t, base, "", qSignIn, map[string]any{"idToken": testSigner.IDToken(testOwnerUID, testOwnerEmail, "Mondal")})
	if dig(out, "data", "signInWithGoogle", "status") != "SIGNED_IN" || dig(out, "data", "signInWithGoogle", "auth", "shop", "id") != "shop-1" {
		t.Fatalf("known owner: %v", out)
	}
	tok, _ := dig(out, "data", "signInWithGoogle", "auth", "token").(string)
	if c, _ := auth.Parse(tok); c == nil || c.EffectiveRole() != auth.RoleOwner || c.Sub != "user-1" {
		t.Fatalf("owner claims %+v", c)
	}
	users, shops := len(app.S.Users), len(app.S.Shops)
	out = gql(t, base, "", qSignIn, map[string]any{"idToken": testSigner.IDToken("new-uid", "new@example.test", "Asha")})
	r, _ := dig(out, "data", "signInWithGoogle").(map[string]any)
	if r["status"] != "NEEDS_REGISTRATION" || r["auth"] != nil || r["email"] != "new@example.test" || r["displayName"] != "Asha" {
		t.Fatalf("new person: %v", out)
	}
	if len(app.S.Users) != users || len(app.S.Shops) != shops {
		t.Fatal("signInWithGoogle must not create anything")
	}
	// Same email as the owner but another Google account: not the owner (lookup is by uid).
	out = gql(t, base, "", qSignIn, map[string]any{"idToken": testSigner.IDToken("other-uid", testOwnerEmail, "")})
	if dig(out, "data", "signInWithGoogle", "status") != "NEEDS_REGISTRATION" {
		t.Fatalf("email match must not sign in: %v", out)
	}
	for name, tk := range map[string]string{"garbage": "x.y.z", "empty": "", "expired": func() string {
		m := testSigner.Claims(testOwnerUID, testOwnerEmail, "")
		m["exp"] = time.Now().Add(-time.Hour).Unix()
		return testSigner.Token(m)
	}()} {
		if out := gql(t, base, "", qSignIn, map[string]any{"idToken": tk}); qaCode(out) != "UNAUTHENTICATED" {
			t.Errorf("%s: %v", name, out)
		}
	}
	off := &App{S: app.S, STT: stt.Mock{}, LLM: llm.Mock{}, DataDir: t.TempDir()}
	if out := gql(t, httpTest(t, off), "", qSignIn, map[string]any{"idToken": testSigner.IDToken(testOwnerUID, testOwnerEmail, "")}); qaCode(out) != "UNAVAILABLE" {
		t.Fatalf("sign-in off: %v", out)
	}
}

// Protects: registerShop creates one shop + owner + device per Google account, returns a
// session for it, is idempotent, validates input before storing, and isolates the new shop.
func TestV3_RegisterShop(t *testing.T) {
	app, base := acctApp(t)
	idTok := testSigner.IDToken("uid-asha", "asha@example.test", "Asha Das")
	for name, in := range map[string]map[string]any{
		"no input":       nil,
		"empty shop":     {"shopName": "  ", "ownerName": "A", "preferredLanguage": "bn-IN"},
		"long owner":     {"shopName": "S", "ownerName": strings.Repeat("ক", 81), "preferredLanguage": "bn-IN"},
		"newline":        {"shopName": "S\nX", "ownerName": "A", "preferredLanguage": "bn-IN"},
		"bad language":   {"shopName": "S", "ownerName": "A", "preferredLanguage": "fr-FR"},
		"bad timezone":   {"shopName": "S", "ownerName": "A", "preferredLanguage": "hi-IN", "timezone": "IST"},
		"missing fields": {},
	} {
		vars := map[string]any{"idToken": idTok}
		if in != nil {
			vars["input"] = in
		}
		if out := gql(t, base, "", qRegister, vars); qaCode(out) != "BAD_USER_INPUT" {
			t.Errorf("%s: %v", name, out)
		}
	}
	if len(app.S.Shops) != 1 {
		t.Fatal("invalid input must store nothing")
	}
	out := gql(t, base, "", qRegister, map[string]any{"idToken": idTok, "input": goodInput()})
	shop, _ := dig(out, "data", "registerShop", "shop").(map[string]any)
	id, _ := shop["id"].(string)
	if !strings.HasPrefix(id, "shop-") || len(id) != len("shop-")+12 || shop["name"] != "Das Store" || shop["timezone"] != "Asia/Kolkata" || shop["preferredLanguage"] != "bn-IN" {
		t.Fatalf("register: %v", out)
	}
	tok, _ := dig(out, "data", "registerShop", "token").(string)
	c, _ := auth.Parse(tok)
	if c == nil || c.ShopID != id || c.EffectiveRole() != auth.RoleOwner {
		t.Fatalf("session claims %+v", c)
	}
	app.S.Mu.Lock()
	u := app.S.UserByGoogleUID("uid-asha")
	devs := 0
	for _, d := range app.S.Devices {
		if d.ShopID == id && d.Label == "Counter" {
			devs++
		}
	}
	app.S.Mu.Unlock()
	if u == nil || u.PassHash != "" || u.Email != "asha@example.test" || devs != 1 {
		t.Fatalf("owner %+v devices %d", u, devs)
	}
	again := gql(t, base, "", qRegister, map[string]any{"idToken": idTok, "input": map[string]any{"shopName": "Other", "ownerName": "A", "preferredLanguage": "hi-IN"}})
	if dig(again, "data", "registerShop", "shop", "id") != id || len(app.S.Shops) != 2 {
		t.Fatalf("second register must return the same shop: %v", again)
	}
	if out := gql(t, base, "", qSignIn, map[string]any{"idToken": idTok}); dig(out, "data", "signInWithGoogle", "auth", "shop", "id") != id {
		t.Fatalf("sign-in after register: %v", out)
	}
	if out := gql(t, base, tok, `query { needsReview(shopId: "shop-1") { id } }`, nil); qaCode(out) != "FORBIDDEN" {
		t.Fatalf("new owner read the demo shop: %v", out)
	}
	if out := gql(t, base, tok, `query { dashboard(shopId: "`+id+`", date: "2026-12-06") { shopId } }`, nil); dig(out, "data", "dashboard", "shopId") != id {
		t.Fatalf("new owner own dashboard: %v", out)
	}
	if out := gql(t, base, "", qRegister, map[string]any{"idToken": testSigner.IDToken("uid-x", testAgentEmail, ""), "input": goodInput()}); qaCode(out) != "BAD_USER_INPUT" {
		t.Fatalf("agent email must not get a shop: %v", out)
	}
}

// Protects: the nightly run covers every shop in its own timezone, once per day, and a shop
// first seen mid-day is not run for a day the service did not see end.
func TestV3_NightlyDue(t *testing.T) {
	shops := []*store.Shop{{ID: "in", Timezone: "Asia/Kolkata"}, {ID: "ny", Timezone: "America/New_York"}}
	done := map[string]string{}
	t0 := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC) // IST 17:30, NY 07:00
	if got := NightlyDue(t0, shops, done); len(got) != 0 || done["in"] != "2026-12-05" || done["ny"] != "2026-12-05" {
		t.Fatalf("first sight must not run: %v %v", got, done)
	}
	t1 := time.Date(2026, 12, 6, 18, 40, 0, 0, time.UTC) // IST 7 Dec 00:10 → due; NY 13:40 → not
	got := NightlyDue(t1, shops, done)
	if len(got) != 1 || got[0] != (NightlyJob{"in", "2026-12-06"}) {
		t.Fatalf("IST run: %v", got)
	}
	if again := NightlyDue(t1.Add(time.Minute), shops, done); len(again) != 0 {
		t.Fatalf("ran twice: %v", again)
	}
	t2 := time.Date(2026, 12, 7, 5, 10, 0, 0, time.UTC) // NY 7 Dec 00:10 → due
	if got := NightlyDue(t2, shops, done); len(got) != 1 || got[0] != (NightlyJob{"ny", "2026-12-06"}) {
		t.Fatalf("NY run: %v", got)
	}
}

// Protects: ParseRegisterInput trims values and defaults the timezone.
func TestV3_ParseRegisterInput(t *testing.T) {
	r, err := ParseRegisterInput(map[string]any{"shopName": " Mondal ", "ownerName": " Rina ", "preferredLanguage": "hi-IN"})
	if err != nil || r != (RegisterInput{"Mondal", "Rina", "hi-IN", "Asia/Kolkata"}) {
		t.Fatalf("%+v %v", r, err)
	}
	_, err = ParseRegisterInput(map[string]any{"shopName": "secret-shop-name\n", "ownerName": "", "preferredLanguage": "xx"})
	if err == nil || strings.Contains(err.Error(), "secret-shop-name") {
		t.Fatalf("error must name fields, not values: %v", err)
	}
}

// Protects: a signed, unexpired token is a session only while its account is live. A removed
// agent account, a deleted user or shop, a user moved to another shop and a changed role all
// end the session at once (GraphQL UNAUTHENTICATED, REST 401), not when the token expires.
func TestV3_TokenNeedsLiveAccount(t *testing.T) {
	ownerToken := func(t *testing.T, base string) string {
		t.Helper()
		out := gql(t, base, "", qSignIn, map[string]any{"idToken": testSigner.IDToken(testOwnerUID, testOwnerEmail, "Mondal")})
		tok, _ := dig(out, "data", "signInWithGoogle", "auth", "token").(string)
		if tok == "" {
			t.Fatalf("owner sign-in: %v", out)
		}
		return tok
	}
	agentToken := func(t *testing.T, base string) string {
		t.Helper()
		out := gql(t, base, "", qLogin, map[string]any{"email": testAgentEmail, "password": testAgentPassword})
		tok, _ := dig(out, "data", "login", "token").(string)
		if tok == "" {
			t.Fatalf("agent login: %v", out)
		}
		return tok
	}
	const read = `query { needsReview(shopId: "shop-1") { id } }`
	ownerUser := func(app *App) *store.User {
		for _, u := range app.S.Users {
			if u.ID == "user-1" {
				return u
			}
		}
		t.Fatal("seeded owner missing")
		return nil
	}

	cases := []struct {
		name   string
		token  func(*testing.T, string) string
		change func(*App)
	}{
		{"agent account removed (revoked)", agentToken, func(a *App) { EnsureAgent(a.S, config.Agent{}) }},
		{"agent moved to another shop", agentToken, func(a *App) {
			a.S.Shops["shop-2"] = &store.Shop{ID: "shop-2", Name: "Other", CreatedAt: time.Now()}
			a.S.Users[agentUserKey].ShopID = "shop-2"
		}},
		{"owner user deleted", ownerToken, func(a *App) {
			for k, u := range a.S.Users {
				if u.ID == "user-1" {
					delete(a.S.Users, k)
				}
			}
		}},
		{"shop deleted", ownerToken, func(a *App) { delete(a.S.Shops, "shop-1") }},
		{"owner's role changed", ownerToken, func(a *App) { ownerUser(a).Role = auth.RoleAgent }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			app, base := acctApp(t)
			tok := c.token(t, base)
			if out := gql(t, base, tok, read, nil); out["errors"] != nil {
				t.Fatalf("live account refused: %v", out)
			}
			app.S.Mu.Lock()
			c.change(app)
			app.S.Mu.Unlock()
			if out := gql(t, base, tok, read, nil); qaCode(out) != "UNAUTHENTICATED" || out["data"] != nil {
				t.Errorf("graphql after change: %v", out)
			}
			if code := upload(t, base, tok, chunkFields("0", []byte("a")), []byte("a")); code != 401 {
				t.Errorf("upload after change: %d, want 401", code)
			}
		})
	}

	// A stale token sent along with a public call does not get in the way of signing in again.
	t.Run("sign-in works with a stale token attached", func(t *testing.T) {
		app, base := acctApp(t)
		tok := agentToken(t, base)
		app.S.Mu.Lock()
		EnsureAgent(app.S, config.Agent{})
		app.S.Mu.Unlock()
		out := gql(t, base, tok, qSignIn, map[string]any{"idToken": testSigner.IDToken(testOwnerUID, testOwnerEmail, "Mondal")})
		if dig(out, "data", "signInWithGoogle", "status") != "SIGNED_IN" {
			t.Fatalf("sign-in with stale token header: %v", out)
		}
	})
}
