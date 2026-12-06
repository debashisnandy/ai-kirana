// Package identity verifies Identity Platform (Firebase Auth compatible) ID tokens.
//
// Responsibility: turn the ID token a client got from Identity Platform into trusted
// claims (uid, email, name), or refuse it (execution-plan v3 §3.3). The API then issues its own
// session token (package auth); the Identity Platform token is never stored.
//
// Must never: accept an unsigned token outside emulator mode, accept a token of another project,
// put token text in an error, or make a network call other than fetching Google's public keys.
package identity

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// GoogleKeysURL serves the public keys that sign Identity Platform ID tokens (JWK set).
const GoogleKeysURL = "https://www.googleapis.com/service_accounts/v1/jwk/securetoken@system.gserviceaccount.com"

// Skew is the clock tolerance for exp/iat/auth_time.
const Skew = 5 * time.Minute

// ErrInvalidToken is returned for every rejected token. The wrapped reason is for logs and
// tests; clients get only "UNAUTHENTICATED".
var ErrInvalidToken = errors.New("identity: invalid ID token")

// ErrKeysUnavailable means Google's keys could not be fetched (temporary; clients may retry).
var ErrKeysUnavailable = errors.New("identity: signing keys unavailable")

// Claims are the verified facts about the signed-in person.
type Claims struct {
	UID   string // Identity Platform user id (token "sub"); the account key
	Email string // verified email
	Name  string // display name, may be empty
}

// KeySource returns the current RSA public keys by key id. refresh asks for a fresh fetch (used
// when a token names an unknown kid).
type KeySource interface {
	Keys(ctx context.Context, refresh bool) (map[string]*rsa.PublicKey, error)
}

// Verifier checks ID tokens for one project.
type Verifier struct {
	// ProjectID is the Google Cloud project whose tokens are accepted (aud and iss).
	ProjectID string
	// Keys supplies the signing keys. Not used in emulator mode.
	Keys KeySource
	// Emulator accepts the Firebase Auth emulator's unsigned tokens (local stack only; config
	// refuses it on Cloud Run).
	Emulator bool
	// Now is the clock (time.Now when nil).
	Now func() time.Time
}

type header struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
}

type payload struct {
	Iss           string `json:"iss"`
	Aud           any    `json:"aud"`
	Sub           string `json:"sub"`
	Iat           *int64 `json:"iat"`
	Exp           *int64 `json:"exp"`
	AuthTime      *int64 `json:"auth_time"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	Firebase      struct {
		SignInProvider string `json:"sign_in_provider"`
	} `json:"firebase"`
}

func reject(reason string) error { return fmt.Errorf("%w: %s", ErrInvalidToken, reason) }

// Verify checks token and returns its claims.
//
// Rules: RS256 signed by a current Google key (unsigned "none" only in emulator mode);
// iss = https://securetoken.google.com/<ProjectID>; aud = ProjectID; exp in the future and iat
// and auth_time not in the future (Skew tolerance); sub 1–128 chars; email verified; signed in
// with google.com. Errors: ErrInvalidToken (permanent) or ErrKeysUnavailable (temporary).
func (v *Verifier) Verify(ctx context.Context, token string) (Claims, error) {
	return v.verify(ctx, token, "google.com")
}

// VerifyPassword applies the same signature and verified email rules to password sign-in.
func (v *Verifier) VerifyPassword(ctx context.Context, token string) (Claims, error) {
	return v.verify(ctx, token, "password")
}

func (v *Verifier) verify(ctx context.Context, token, provider string) (Claims, error) {
	if v == nil || v.ProjectID == "" {
		return Claims{}, reject("verifier not configured")
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 || len(token) > 8192 {
		return Claims{}, reject("not a JWT")
	}
	var h header
	if err := decodeSegment(parts[0], &h); err != nil {
		return Claims{}, reject("bad header")
	}
	switch {
	case h.Alg == "RS256":
		if err := v.checkSignature(ctx, h.Kid, parts); err != nil {
			return Claims{}, err
		}
	case strings.EqualFold(h.Alg, "none") && v.Emulator:
		if parts[2] != "" {
			return Claims{}, reject("unsigned token with a signature")
		}
	default:
		return Claims{}, reject("algorithm not allowed")
	}
	var p payload
	if err := decodeSegment(parts[1], &p); err != nil {
		return Claims{}, reject("bad payload")
	}
	now := time.Now
	if v.Now != nil {
		now = v.Now
	}
	t := now()
	switch {
	case p.Iss != "https://securetoken.google.com/"+v.ProjectID:
		return Claims{}, reject("wrong issuer")
	case !audienceIs(p.Aud, v.ProjectID):
		return Claims{}, reject("wrong audience")
	case p.Exp == nil || time.Unix(*p.Exp, 0).Add(Skew).Before(t):
		return Claims{}, reject("expired")
	case p.Iat == nil || time.Unix(*p.Iat, 0).After(t.Add(Skew)):
		return Claims{}, reject("issued in the future")
	case p.AuthTime != nil && time.Unix(*p.AuthTime, 0).After(t.Add(Skew)):
		return Claims{}, reject("auth_time in the future")
	case p.Sub == "" || len(p.Sub) > 128:
		return Claims{}, reject("bad subject")
	case p.Email == "" || !p.EmailVerified:
		return Claims{}, reject("email not verified")
	case p.Firebase.SignInProvider != provider:
		return Claims{}, reject("unexpected sign-in provider")
	}
	return Claims{UID: p.Sub, Email: p.Email, Name: strings.TrimSpace(p.Name)}, nil
}

func (v *Verifier) checkSignature(ctx context.Context, kid string, parts []string) error {
	if kid == "" || v.Keys == nil {
		return reject("no key id")
	}
	keys, err := v.Keys.Keys(ctx, false)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrKeysUnavailable, err)
	}
	key := keys[kid]
	if key == nil { // Google rotates keys: one fresh fetch before refusing.
		if keys, err = v.Keys.Keys(ctx, true); err != nil {
			return fmt.Errorf("%w: %v", ErrKeysUnavailable, err)
		}
		if key = keys[kid]; key == nil {
			return reject("unknown key id")
		}
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return reject("bad signature encoding")
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if rsa.VerifyPKCS1v15(key, crypto.SHA256, sum[:], sig) != nil {
		return reject("bad signature")
	}
	return nil
}

func audienceIs(aud any, want string) bool {
	switch a := aud.(type) {
	case string:
		return a == want
	case []any: // a single-element list is valid JWT; Identity Platform sends a string
		return len(a) == 1 && a[0] == want
	}
	return false
}

func decodeSegment(seg string, v any) error {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(seg, "="))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// Doer is the HTTP client used to fetch keys (http.DefaultClient fits; tests inject one).
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// HTTPKeySource fetches Google's JWK set and caches it for the response's Cache-Control
// max-age (1 hour when absent). A forced refresh happens at most once a minute, so tokens with
// random key ids cannot make the API hammer Google.
type HTTPKeySource struct {
	HTTP Doer
	URL  string // GoogleKeysURL when empty
	Now  func() time.Time

	mu        sync.Mutex
	keys      map[string]*rsa.PublicKey
	expires   time.Time
	lastFetch time.Time
}

var maxAgeRe = regexp.MustCompile(`max-age=(\d+)`)

// Keys implements KeySource.
func (s *HTTPKeySource) Keys(ctx context.Context, refresh bool) (map[string]*rsa.PublicKey, error) {
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	t := now()
	fresh := s.keys != nil && t.Before(s.expires)
	recently := !s.lastFetch.IsZero() && t.Sub(s.lastFetch) < time.Minute
	if fresh && (!refresh || recently) {
		return s.keys, nil
	}
	if s.keys != nil && recently {
		return s.keys, nil
	}
	url := s.URL
	if url == "" {
		url = GoogleKeysURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	s.lastFetch = t
	resp, err := s.HTTP.Do(req)
	if err != nil {
		if s.keys != nil {
			return s.keys, nil // keep serving the last good set
		}
		return nil, errors.New("fetch keys: transport error")
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		if s.keys != nil {
			return s.keys, nil
		}
		return nil, fmt.Errorf("fetch keys: HTTP %d", resp.StatusCode)
	}
	keys, err := ParseJWKS(body)
	if err != nil {
		return nil, err
	}
	maxAge := time.Hour
	if m := maxAgeRe.FindStringSubmatch(resp.Header.Get("Cache-Control")); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			maxAge = time.Duration(n) * time.Second
		}
	}
	s.keys, s.expires = keys, t.Add(maxAge)
	return keys, nil
}

// ParseJWKS reads RSA keys from a JWK set ({"keys":[{"kid","kty":"RSA","n","e"}]}).
func ParseJWKS(b []byte) (map[string]*rsa.PublicKey, error) {
	var set struct {
		Keys []struct {
			Kid string `json:"kid"`
			Kty string `json:"kty"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(b, &set); err != nil {
		return nil, errors.New("keys: not a JWK set")
	}
	out := map[string]*rsa.PublicKey{}
	for _, k := range set.Keys {
		if k.Kty != "RSA" || k.Kid == "" {
			continue
		}
		n, err1 := base64.RawURLEncoding.DecodeString(k.N)
		e, err2 := base64.RawURLEncoding.DecodeString(k.E)
		if err1 != nil || err2 != nil || len(n) < 256 || len(e) == 0 || len(e) > 4 {
			continue // shorter than 2048 bits or malformed: never trusted
		}
		ev := 0
		for _, c := range e {
			ev = ev<<8 | int(c)
		}
		out[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: ev}
	}
	if len(out) == 0 {
		return nil, errors.New("keys: no usable RSA key")
	}
	return out, nil
}
