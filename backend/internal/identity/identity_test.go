package identity_test

// Execution-plan v3 P6: ID token verification rules (§3.3).

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"voice-book-keeper/backend/internal/identity"
	"voice-book-keeper/backend/internal/identity/identitytest"
)

const project = "demo-galla"

func verifier(s *identitytest.Signer) *identity.Verifier {
	return &identity.Verifier{ProjectID: project, Keys: s}
}

// Protects: a correct Google ID token yields uid, email and name.
func TestVerify_ValidToken(t *testing.T) {
	s := identitytest.New(project)
	c, err := verifier(s).Verify(context.Background(), s.IDToken("uid-1", "owner@example.test", " Asha "))
	if err != nil {
		t.Fatal(err)
	}
	if c.UID != "uid-1" || c.Email != "owner@example.test" || c.Name != "Asha" {
		t.Fatalf("claims %+v", c)
	}
}

// Protects: every rule in §3.3 refuses a token that breaks it, with ErrInvalidToken and no
// token text in the error.
func TestVerify_RejectsEachBrokenRule(t *testing.T) {
	s := identitytest.New(project)
	now := time.Now().Unix()
	edit := func(f func(m map[string]any)) string {
		m := s.Claims("uid-1", "owner@example.test", "")
		f(m)
		return s.Token(m)
	}
	other := &identitytest.Signer{Kid: s.Kid, Key: s.Key, Project: "other-project"}
	cases := map[string]string{
		"wrong audience":     edit(func(m map[string]any) { m["aud"] = "other-project" }),
		"audience list of 2": edit(func(m map[string]any) { m["aud"] = []any{project, "x"} }),
		"wrong issuer":       edit(func(m map[string]any) { m["iss"] = "https://accounts.google.com" }),
		"other project":      other.IDToken("uid-1", "owner@example.test", ""),
		"expired":            edit(func(m map[string]any) { m["exp"] = now - 3600 }),
		"no exp":             edit(func(m map[string]any) { delete(m, "exp") }),
		"iat in future":      edit(func(m map[string]any) { m["iat"] = now + 3600 }),
		"no iat":             edit(func(m map[string]any) { delete(m, "iat") }),
		"auth_time future":   edit(func(m map[string]any) { m["auth_time"] = now + 3600 }),
		"empty sub":          edit(func(m map[string]any) { m["sub"] = "" }),
		"long sub":           edit(func(m map[string]any) { m["sub"] = strings.Repeat("u", 129) }),
		"email unverified":   edit(func(m map[string]any) { m["email_verified"] = false }),
		"no email":           edit(func(m map[string]any) { m["email"] = "" }),
		"password provider":  edit(func(m map[string]any) { m["firebase"] = map[string]any{"sign_in_provider": "password"} }),
		"anonymous provider": edit(func(m map[string]any) { m["firebase"] = map[string]any{"sign_in_provider": "anonymous"} }),
		"alg none":           identitytest.Unsigned(s.Claims("uid-1", "owner@example.test", "")),
		"alg HS256":          s.TokenWithHeader(map[string]any{"alg": "HS256", "kid": s.Kid}, s.Claims("uid-1", "owner@example.test", "")),
		"no kid":             s.TokenWithHeader(map[string]any{"alg": "RS256"}, s.Claims("uid-1", "owner@example.test", "")),
		"unknown kid":        s.TokenWithHeader(map[string]any{"alg": "RS256", "kid": "rotated-away"}, s.Claims("uid-1", "owner@example.test", "")),
		"not a JWT":          "abc",
		"empty":              "",
		"garbage segments":   "a.b.c",
	}
	good := s.IDToken("uid-1", "owner@example.test", "")
	i := strings.LastIndex(good, ".")
	cases["bad signature"] = good[:i+1] + "AAAA" + good[i+5:]
	cases["payload swapped"] = strings.Split(good, ".")[0] + "." + strings.Split(edit(func(m map[string]any) { m["sub"] = "attacker" }), ".")[1] + "." + strings.Split(good, ".")[2]
	for name, tok := range cases {
		_, err := verifier(s).Verify(context.Background(), tok)
		if !errors.Is(err, identity.ErrInvalidToken) {
			t.Errorf("%s: err = %v, want ErrInvalidToken", name, err)
			continue
		}
		if tok != "" && len(tok) > 20 && strings.Contains(err.Error(), tok[:20]) {
			t.Errorf("%s: error contains token text", name)
		}
	}
}

// Protects: the clock tolerance is 5 minutes both ways, not more.
func TestVerify_ClockSkew(t *testing.T) {
	s := identitytest.New(project)
	now := time.Now()
	m := s.Claims("uid-1", "owner@example.test", "")
	m["exp"] = now.Add(-4 * time.Minute).Unix()
	if _, err := verifier(s).Verify(context.Background(), s.Token(m)); err != nil {
		t.Fatalf("4 min past exp must pass (skew): %v", err)
	}
	m["exp"] = now.Add(-6 * time.Minute).Unix()
	if _, err := verifier(s).Verify(context.Background(), s.Token(m)); err == nil {
		t.Fatal("6 min past exp must fail")
	}
}

// Protects: unsigned emulator tokens are accepted only in emulator mode, still with every
// claim check.
func TestVerify_EmulatorMode(t *testing.T) {
	s := identitytest.New(project)
	v := &identity.Verifier{ProjectID: project, Emulator: true}
	if _, err := v.Verify(context.Background(), identitytest.Unsigned(s.Claims("u", "e@x.test", ""))); err != nil {
		t.Fatalf("emulator token refused: %v", err)
	}
	bad := s.Claims("u", "e@x.test", "")
	bad["aud"] = "other"
	if _, err := v.Verify(context.Background(), identitytest.Unsigned(bad)); err == nil {
		t.Fatal("emulator mode must still check aud")
	}
	if _, err := v.Verify(context.Background(), identitytest.Unsigned(s.Claims("u", "e@x.test", ""))+"sig"); err == nil {
		t.Fatal("unsigned token with a signature must fail")
	}
}

// Protects: a verifier without a project refuses everything (sign-in disabled, never open).
func TestVerify_Unconfigured(t *testing.T) {
	s := identitytest.New(project)
	for _, v := range []*identity.Verifier{nil, {Keys: s}} {
		if _, err := v.Verify(context.Background(), s.IDToken("u", "e@x.test", "")); !errors.Is(err, identity.ErrInvalidToken) {
			t.Fatalf("unconfigured verifier: %v", err)
		}
	}
}

type countingDoer struct {
	body   []byte
	status int
	calls  atomic.Int32
	fail   bool
	cache  string
}

func (d *countingDoer) Do(r *http.Request) (*http.Response, error) {
	d.calls.Add(1)
	if d.fail {
		return nil, errors.New("dial tcp: no route to " + r.URL.Host)
	}
	h := http.Header{}
	if d.cache != "" {
		h.Set("Cache-Control", d.cache)
	}
	return &http.Response{StatusCode: d.status, Header: h, Body: io.NopCloser(strings.NewReader(string(d.body)))}, nil
}

// Protects: keys are cached by max-age; an unknown kid refetches at most once a minute; a
// failed refetch keeps the last good keys.
func TestHTTPKeySource_CacheAndRefetchLimit(t *testing.T) {
	s := identitytest.New(project)
	d := &countingDoer{body: s.JWKS(), status: 200, cache: "public, max-age=600, must-revalidate"}
	clock := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	ks := &identity.HTTPKeySource{HTTP: d, Now: func() time.Time { return clock }}
	v := &identity.Verifier{ProjectID: project, Keys: ks, Now: func() time.Time { return clock }}
	m := s.Claims("u", "e@x.test", "")
	m["iat"], m["auth_time"], m["exp"] = clock.Unix(), clock.Unix(), clock.Add(time.Hour).Unix()
	tok := s.Token(m)
	for i := 0; i < 3; i++ {
		if _, err := v.Verify(context.Background(), tok); err != nil {
			t.Fatal(err)
		}
	}
	if d.calls.Load() != 1 {
		t.Fatalf("fetches = %d, want 1 (cached)", d.calls.Load())
	}
	unknown := s.TokenWithHeader(map[string]any{"alg": "RS256", "kid": "nope"}, m)
	for i := 0; i < 5; i++ {
		_, _ = v.Verify(context.Background(), unknown)
	}
	if d.calls.Load() != 1 {
		t.Fatalf("unknown kid within a minute of the fetch refetched: %d", d.calls.Load())
	}
	clock = clock.Add(2 * time.Minute)
	_, _ = v.Verify(context.Background(), unknown)
	if d.calls.Load() != 2 {
		t.Fatalf("unknown kid after a minute must refetch once: %d", d.calls.Load())
	}
	clock = clock.Add(20 * time.Minute) // past max-age
	d.fail = true
	m["iat"], m["auth_time"], m["exp"] = clock.Unix(), clock.Unix(), clock.Add(time.Hour).Unix()
	if _, err := v.Verify(context.Background(), s.Token(m)); err != nil {
		t.Fatalf("failed refresh must keep last good keys: %v", err)
	}
}

// Protects: with no keys at all, a fetch failure is ErrKeysUnavailable (temporary), not
// "invalid token", and the error has no URL.
func TestHTTPKeySource_FirstFetchFails(t *testing.T) {
	s := identitytest.New(project)
	v := &identity.Verifier{ProjectID: project, Keys: &identity.HTTPKeySource{HTTP: &countingDoer{fail: true}}}
	_, err := v.Verify(context.Background(), s.IDToken("u", "e@x.test", ""))
	if !errors.Is(err, identity.ErrKeysUnavailable) || strings.Contains(err.Error(), "googleapis") {
		t.Fatalf("err = %v", err)
	}
	v.Keys = &identity.HTTPKeySource{HTTP: &countingDoer{status: 500}}
	if _, err := v.Verify(context.Background(), s.IDToken("u", "e@x.test", "")); !errors.Is(err, identity.ErrKeysUnavailable) {
		t.Fatalf("HTTP 500: %v", err)
	}
}

// Protects: only RSA keys of at least 2048 bits are trusted from the JWK set.
func TestParseJWKS(t *testing.T) {
	s := identitytest.New(project)
	keys, err := identity.ParseJWKS(s.JWKS())
	if err != nil || keys[s.Kid] == nil {
		t.Fatalf("keys %v err %v", keys, err)
	}
	for name, doc := range map[string]string{
		"not json":  "nope",
		"empty":     `{"keys":[]}`,
		"short key": `{"keys":[{"kid":"k","kty":"RSA","n":"AQAB","e":"AQAB"}]}`,
		"ec key":    `{"keys":[{"kid":"k","kty":"EC","n":"x","e":"AQAB"}]}`,
	} {
		if _, err := identity.ParseJWKS([]byte(doc)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
