// Package identitytest mints Identity Platform-style ID tokens for tests.
//
// Responsibility: let tests (and only tests) produce tokens that the real identity.Verifier
// accepts, signed by an in-memory RSA key, without any network. Must never be imported by
// production code.
package identitytest

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"sync"
	"time"
)

// Signer holds one test signing key.
type Signer struct {
	Kid     string
	Key     *rsa.PrivateKey
	Project string
}

var (
	once   sync.Once
	shared *rsa.PrivateKey
)

// New returns a signer for project. The RSA key is generated once per test binary (key
// generation is slow under -race).
func New(project string) *Signer {
	once.Do(func() {
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			panic(err)
		}
		shared = k
	})
	return &Signer{Kid: "test-kid-1", Key: shared, Project: project}
}

// Keys is a static identity.KeySource holding the signer's public key.
func (s *Signer) Keys(context.Context, bool) (map[string]*rsa.PublicKey, error) {
	return map[string]*rsa.PublicKey{s.Kid: &s.Key.PublicKey}, nil
}

// Claims returns valid payload claims for uid/email, issued now. Callers may edit the map.
func (s *Signer) Claims(uid, email, name string) map[string]any {
	now := time.Now().Unix()
	return map[string]any{
		"iss":            "https://securetoken.google.com/" + s.Project,
		"aud":            s.Project,
		"sub":            uid,
		"user_id":        uid,
		"iat":            now,
		"auth_time":      now,
		"exp":            now + 3600,
		"email":          email,
		"email_verified": true,
		"name":           name,
		"firebase":       map[string]any{"sign_in_provider": "google.com"},
	}
}

// Token signs claims with RS256 and the signer's kid.
func (s *Signer) Token(claims map[string]any) string {
	return s.TokenWithHeader(map[string]any{"alg": "RS256", "kid": s.Kid, "typ": "JWT"}, claims)
}

// IDToken is Token(Claims(uid, email, name)).
func (s *Signer) IDToken(uid, email, name string) string {
	return s.Token(s.Claims(uid, email, name))
}

// TokenWithHeader signs with any header (alg is not checked here, so tests can forge headers).
func (s *Signer) TokenWithHeader(header, claims map[string]any) string {
	signing := seg(header) + "." + seg(claims)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, s.Key, crypto.SHA256, sum[:])
	if err != nil {
		panic(err)
	}
	return signing + "." + base64.RawURLEncoding.EncodeToString(sig)
}

// Unsigned returns an emulator-style token: alg "none" and an empty signature.
func Unsigned(claims map[string]any) string {
	return seg(map[string]any{"alg": "none", "typ": "JWT"}) + "." + seg(claims) + "."
}

// JWKS returns the signer's public key as a JWK set document.
func (s *Signer) JWKS() []byte {
	e := big.NewInt(int64(s.Key.PublicKey.E)).Bytes()
	b, _ := json.Marshal(map[string]any{"keys": []any{map[string]any{
		"kid": s.Kid, "kty": "RSA", "alg": "RS256", "use": "sig",
		"n": base64.RawURLEncoding.EncodeToString(s.Key.PublicKey.N.Bytes()),
		"e": base64.RawURLEncoding.EncodeToString(e),
	}}})
	return b
}

func seg(v any) string {
	b, _ := json.Marshal(v)
	return base64.RawURLEncoding.EncodeToString(b)
}
