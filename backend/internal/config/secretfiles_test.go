package config

import (
	"errors"
	"strings"
	"testing"
)

func TestWithSecretFiles_ReadsMountedSecret_OnlyForSecretKeys(t *testing.T) {
	env := map[string]string{
		"INTERNAL_TOKEN_FILE": "/secrets/internal/token",
		"DATA_BUCKET_FILE":    "/secrets/bucket", // not a secret key: ignored
		"DECISIONS_API_KEY":   "direct-value",
		"JWT_SECRET_FILE":     "/missing",
	}
	files := map[string]string{
		"/secrets/internal/token": "  0123456789abcdef0123456789abcdef\n",
		"/secrets/bucket":         "should-not-be-read",
	}
	read := func(p string) ([]byte, error) {
		if v, ok := files[p]; ok {
			return []byte(v), nil
		}
		return nil, errors.New("no such file")
	}
	l := WithSecretFiles(func(k string) string { return env[k] }, read)
	if got := l("INTERNAL_TOKEN"); got != "0123456789abcdef0123456789abcdef" {
		t.Fatalf("INTERNAL_TOKEN from file: %q", got)
	}
	if got := l("DATA_BUCKET"); got != "" {
		t.Fatalf("non-secret key read from a file: %q", got)
	}
	if got := l("DECISIONS_API_KEY"); got != "direct-value" {
		t.Fatalf("direct value must win: %q", got)
	}
	if got := l("JWT_SECRET"); got != "" {
		t.Fatalf("unreadable file must give empty: %q", got)
	}
	err := CheckSecretFiles(func(k string) string { return env[k] }, read)
	if err == nil || !strings.Contains(err.Error(), "JWT_SECRET_FILE") {
		t.Fatalf("unreadable file not reported: %v", err)
	}
	if strings.Contains(err.Error(), "/missing") {
		t.Fatal("error leaks the path")
	}
}

func TestCheckSecretFiles_RefusesBothSources(t *testing.T) {
	env := map[string]string{"INTERNAL_TOKEN": "x", "INTERNAL_TOKEN_FILE": "/f"}
	read := func(string) ([]byte, error) { return []byte("y"), nil }
	if err := CheckSecretFiles(func(k string) string { return env[k] }, read); err == nil {
		t.Fatal("both sources accepted")
	}
}

func TestLoadService_TranscriptWithMountedKeyAndToken(t *testing.T) {
	env := map[string]string{
		"GALLA_ENV": "prod", "GOOGLE_CLOUD_PROJECT": "galla-demo-123", "DATA_BUCKET": "b",
		"GEMINI_LOCATION":     "asia-south1",
		"INTERNAL_TOKEN_FILE": "/secrets/internal-token/value", "DECISIONS_API_KEY_FILE": "/secrets/decisions/value",
	}
	files := map[string]string{
		"/secrets/internal-token/value": strings.Repeat("t", 48),
		"/secrets/decisions/value":      "TEST-ONLY-not-a-real-key-0123456789",
	}
	read := func(p string) ([]byte, error) { return []byte(files[p]), nil }
	c, err := LoadService(TranscriptService, WithSecretFiles(func(k string) string { return env[k] }, read))
	if err != nil {
		t.Fatal(err)
	}
	if c.InternalToken != strings.Repeat("t", 48) || c.Decisions == nil {
		t.Fatalf("secrets from files not loaded: token %d chars, decisions %v", len(c.InternalToken), c.Decisions != nil)
	}
}
