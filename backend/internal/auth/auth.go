// Package auth signs and checks the API's own session tokens (HS256 JWT) and password hashes.
//
// Responsibility: session tokens for every client, and password hashes for the accounts that
// have a password (today only the agent service account; shop owners sign in with Google,
// execution-plan v3 §3.2). Must never: log or return a password, a hash or a token in an error.
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var Secret = []byte("dev-secret-change-me")

// Roles carried in Claims.Role and store.User.Role.
const (
	// RoleOwner may do everything for its own shop. An empty role means owner (tokens and
	// stores written before roles existed).
	RoleOwner = "OWNER"
	// RoleAgent is the Gemini Enterprise agent's service account: read-only queries for one
	// shop (ADR-021, QA D-108b).
	RoleAgent = "AGENT"
)

type Claims struct {
	Sub    string `json:"sub"`
	Email  string `json:"email"`
	ShopID string `json:"shopId"`
	Role   string `json:"role,omitempty"`
	Exp    int64  `json:"exp"`
}

// EffectiveRole returns the role, treating the empty (pre-role) value as RoleOwner.
func (c *Claims) EffectiveRole() string {
	if c == nil || c.Role == "" {
		return RoleOwner
	}
	return c.Role
}

// Iterations is the PBKDF2-HMAC-SHA256 work factor for new hashes (OWASP 2023 value). Tests may
// lower it; each hash stores its own count, so existing hashes keep verifying.
var Iterations = 600_000

const hashPrefix = "pbkdf2-sha256"

// HashPassword returns a salted PBKDF2-HMAC-SHA256 hash "pbkdf2-sha256$<iter>$<salt>$<key>".
//
// Why PBKDF2 and not bcrypt: the backend builds from the standard library only (no go.sum, no
// module download in the Docker build); PBKDF2 is a NIST-approved password KDF built from
// crypto/hmac. Side effects: reads crypto/rand. Panics only if the system RNG fails.
func HashPassword(p string) string {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		panic("auth: crypto/rand failed: " + err.Error())
	}
	key := pbkdf2SHA256([]byte(p), salt, Iterations, 32)
	return fmt.Sprintf("%s$%d$%s$%s", hashPrefix, Iterations,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
}

// legacyHash is the pre-v3 format: hex SHA-256 of a fixed salt plus the password. It is still
// accepted so stores written before v3 keep working, and is replaced on the next login
// (NeedsRehash).
func legacyHash(p string) string {
	h := sha256.Sum256([]byte("vbk-salt:" + p))
	return fmt.Sprintf("%x", h)
}

// IsLegacyHash reports whether hash uses the pre-v3 format.
func IsLegacyHash(hash string) bool {
	if len(hash) != 64 {
		return false
	}
	for _, r := range hash {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return false
		}
	}
	return true
}

// NeedsRehash reports whether a stored hash should be replaced after a successful login.
func NeedsRehash(hash string) bool { return IsLegacyHash(hash) }

// CheckPassword reports whether p matches hash (PBKDF2 or legacy format), in constant time
// for a given hash. An empty or malformed hash never matches.
func CheckPassword(p, hash string) bool {
	if IsLegacyHash(hash) {
		return subtle.ConstantTimeCompare([]byte(legacyHash(p)), []byte(hash)) == 1
	}
	parts := strings.Split(hash, "$")
	if len(parts) != 4 || parts[0] != hashPrefix {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 1 || iter > 10_000_000 {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[2])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[3])
	if err1 != nil || err2 != nil || len(want) == 0 {
		return false
	}
	got := pbkdf2SHA256([]byte(p), salt, iter, len(want))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// pbkdf2SHA256 implements RFC 8018 PBKDF2 with HMAC-SHA256.
func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	prf := hmac.New(sha256.New, password)
	hLen := prf.Size()
	blocks := (keyLen + hLen - 1) / hLen
	out := make([]byte, 0, blocks*hLen)
	buf := make([]byte, 4)
	u := make([]byte, hLen)
	t := make([]byte, hLen)
	for b := 1; b <= blocks; b++ {
		prf.Reset()
		prf.Write(salt)
		binary.BigEndian.PutUint32(buf, uint32(b))
		prf.Write(buf)
		u = prf.Sum(u[:0])
		copy(t, u)
		for i := 1; i < iter; i++ {
			prf.Reset()
			prf.Write(u)
			u = prf.Sum(u[:0])
			for j := range t {
				t[j] ^= u[j]
			}
		}
		out = append(out, t...)
	}
	return out[:keyLen]
}

func enc(v any) string { b, _ := json.Marshal(v); return base64.RawURLEncoding.EncodeToString(b) }
func Sign(c Claims) (string, time.Time) {
	exp := time.Now().Add(7 * 24 * time.Hour)
	c.Exp = exp.Unix()
	h := enc(map[string]string{"alg": "HS256", "typ": "JWT"})
	p := enc(c)
	mac := hmac.New(sha256.New, Secret)
	mac.Write([]byte(h + "." + p))
	return h + "." + p + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), exp
}
func Parse(tok string) (*Claims, error) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return nil, errors.New("bad token")
	}
	mac := hmac.New(sha256.New, Secret)
	mac.Write([]byte(parts[0] + "." + parts[1]))
	if !hmac.Equal([]byte(base64.RawURLEncoding.EncodeToString(mac.Sum(nil))), []byte(parts[2])) {
		return nil, errors.New("bad signature")
	}
	b, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("auth: decode payload: %w", err)
	}
	var c Claims
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("auth: unmarshal claims: %w", err)
	}
	if time.Now().Unix() > c.Exp {
		return nil, errors.New("expired")
	}
	return &c, nil
}
