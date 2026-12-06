package main

import (
	"path/filepath"
	"testing"

	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/store"
)

func testJudge() config.Judge {
	return config.Judge{UID: "test-judge-uid", Email: "judge@example.test"}
}

func judgeClaims(j config.Judge) map[string]any {
	claims := testSigner.Claims(j.UID, j.Email, "Demo Owner")
	claims["firebase"] = map[string]any{"sign_in_provider": "password"}
	return claims
}

func TestJudgeProvisionAndPasswordSignIn(t *testing.T) {
	app, base := acctApp(t)
	app.Judge = testJudge()
	shopID, err := app.ensureJudge()
	if err != nil || shopID == "" || shopID == "shop-1" {
		t.Fatalf("provision dedicated shop: %q %v", shopID, err)
	}
	path := filepath.Join(t.TempDir(), "store.json")
	if err := app.S.Save(path); err != nil {
		t.Fatal(err)
	}
	restart := &App{Judge: app.Judge}
	restart.S, err = store.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := restart.ensureJudge(); got != shopID || err != nil {
		t.Fatalf("restart provision duplicated shop: %q %v", got, err)
	}

	const q = `mutation { signInWithPassword(idToken: $idToken) { token shop { id } } }`
	provisioned := testSigner.Token(judgeClaims(app.Judge))
	out := gql(t, base, "", q, map[string]any{"idToken": provisioned})
	token, _ := dig(out, "data", "signInWithPassword", "token").(string)
	if token == "" || dig(out, "data", "signInWithPassword", "shop", "id") != shopID {
		t.Fatalf("judge sign-in did not open the provisioned shop")
	}
	if got := gql(t, base, token, `{ shop(id: "shop-1") { id } }`, nil); qaCode(got) != "FORBIDDEN" {
		t.Fatalf("judge can access another shop: %v", got)
	}
	if got := gql(t, base, "", qRegister, map[string]any{"idToken": provisioned, "input": goodInput()}); qaCode(got) != "UNAUTHENTICATED" {
		t.Fatalf("password token allowed Google registration: %v", got)
	}

	unverified := judgeClaims(app.Judge)
	unverified["email_verified"] = false
	for name, idToken := range map[string]string{
		"wrong UID":   testSigner.Token(judgeClaims(config.Judge{UID: "another-uid", Email: app.Judge.Email})),
		"wrong email": testSigner.Token(judgeClaims(config.Judge{UID: app.Judge.UID, Email: "another@example.test"})),
		"Google":      testSigner.IDToken(app.Judge.UID, app.Judge.Email, ""),
		"unverified":  testSigner.Token(unverified),
	} {
		if got := gql(t, base, "", q, map[string]any{"idToken": idToken}); qaCode(got) != "UNAUTHENTICATED" {
			t.Errorf("%s token was accepted", name)
		}
	}

	restart.Identity = app.Identity
	restart.Judge = config.Judge{}
	disabledURL := httpTest(t, restart)
	if got := gql(t, disabledURL, token, `{ me { role } }`, nil); qaCode(got) != "UNAUTHENTICATED" {
		t.Fatalf("judge session survived removal of its configuration: %v", got)
	}
}
