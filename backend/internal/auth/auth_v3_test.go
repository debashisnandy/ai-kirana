package auth

// Execution-plan v3 P6: password hashing and roles.

import (
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

// defaultIterations keeps the production work factor before TestMain lowers it for speed.
var defaultIterations = Iterations

func TestMain(m *testing.M) {
	Iterations = 1000 // hashes store their own count; the default is checked below
	os.Exit(m.Run())
}

// Protects: the production work factor stays at the OWASP 2023 value for PBKDF2-SHA256.
func TestIterations_DefaultIsOWASP2023(t *testing.T) {
	if defaultIterations != 600_000 {
		t.Fatalf("default iterations = %d, want 600000", defaultIterations)
	}
}

// Protects: the PBKDF2 implementation matches the published PBKDF2-HMAC-SHA256 test vectors.
func TestPBKDF2SHA256_KnownVectors(t *testing.T) {
	for _, tc := range []struct {
		iter int
		want string
	}{
		{1, "120fb6cffcf8b32c43e7225256c4f837a86548c92ccc35480805987cb70be17b"},
		{2, "ae4d0c95af6b46d32d0adff928f06dd02a303f8ef3c251dfd6e2d85a95474c43"},
		{4096, "c5e478d59288c841aa530db6845c4c8d962893a001ce4e11a4963873aa98134a"},
	} {
		got := hex.EncodeToString(pbkdf2SHA256([]byte("password"), []byte("salt"), tc.iter, 32))
		if got != tc.want {
			t.Errorf("iter %d: %s, want %s", tc.iter, got, tc.want)
		}
	}
}

// Protects: new hashes are salted PBKDF2 (two hashes of one password differ), never the old
// unsalted format.
func TestHashPassword_SaltedPBKDF2Format(t *testing.T) {
	a, b := HashPassword("s3cret-value"), HashPassword("s3cret-value")
	if a == b {
		t.Fatal("same password must hash differently (random salt)")
	}
	if !strings.HasPrefix(a, "pbkdf2-sha256$1000$") || IsLegacyHash(a) || NeedsRehash(a) {
		t.Fatalf("unexpected format %q", a)
	}
	if !CheckPassword("s3cret-value", a) || CheckPassword("s3cret-valuE", a) {
		t.Fatal("check must accept only the exact password")
	}
}

// Protects: hashes written before v3 still verify and are flagged for re-hashing.
func TestCheckPassword_LegacyAcceptedAndFlagged(t *testing.T) {
	old := legacyHash("old-pass")
	if !IsLegacyHash(old) || !NeedsRehash(old) {
		t.Fatal("legacy hash not recognised")
	}
	if !CheckPassword("old-pass", old) || CheckPassword("other", old) {
		t.Fatal("legacy check wrong")
	}
}

// Protects: an empty, truncated or tampered hash never matches (accounts without a password,
// such as Google owners, cannot log in with any password).
func TestCheckPassword_MalformedNeverMatches(t *testing.T) {
	good := HashPassword("pw")
	parts := strings.Split(good, "$")
	flip := "A"
	if parts[3][0] == 'A' {
		flip = "B"
	}
	for name, h := range map[string]string{
		"empty":        "",
		"no fields":    "pbkdf2-sha256",
		"bad iter":     "pbkdf2-sha256$x$" + parts[2] + "$" + parts[3],
		"zero iter":    "pbkdf2-sha256$0$" + parts[2] + "$" + parts[3],
		"huge iter":    "pbkdf2-sha256$99999999999$" + parts[2] + "$" + parts[3],
		"bad salt":     "pbkdf2-sha256$1000$***$" + parts[3],
		"empty key":    "pbkdf2-sha256$1000$" + parts[2] + "$",
		"other algo":   "bcrypt$1000$" + parts[2] + "$" + parts[3],
		"upper hex":    strings.ToUpper(legacyHash("pw")),
		"short hex":    legacyHash("pw")[:63],
		"tampered key": parts[0] + "$" + parts[1] + "$" + parts[2] + "$" + flip + parts[3][1:],
	} {
		if CheckPassword("pw", h) {
			t.Errorf("%s: matched", name)
		}
	}
}

// Protects: the role travels in the token, and pre-role tokens count as owner.
func TestClaims_RoleRoundTripAndDefault(t *testing.T) {
	tok, _ := Sign(Claims{Sub: "a", ShopID: "s", Role: RoleAgent})
	c, err := Parse(tok)
	if err != nil || c.EffectiveRole() != RoleAgent {
		t.Fatalf("role lost: %+v %v", c, err)
	}
	old, _ := Sign(Claims{Sub: "o", ShopID: "s"})
	c, _ = Parse(old)
	if c.EffectiveRole() != RoleOwner {
		t.Fatalf("empty role must be owner, got %q", c.EffectiveRole())
	}
	var nilClaims *Claims
	if nilClaims.EffectiveRole() != RoleOwner {
		t.Fatal("nil claims")
	}
}
