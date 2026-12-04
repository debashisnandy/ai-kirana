package config

import (
	"strings"
	"testing"
)

// env builds a Lookup from a map, so tests never read the real process environment.
func env(m map[string]string) Lookup { return func(k string) string { return m[k] } }

func TestLoad_DefaultsWhenEmpty(t *testing.T) {
	c, err := Load(env(nil))
	if err != nil {
		t.Fatalf("empty env must be valid (offline mock mode): %v", err)
	}
	// Defaults keep data in Mumbai and use the models chosen in ADR-003.
	if c.Port != DefaultPort || c.DataDir != DefaultDataDir || c.Gemini.Location != "asia-south1" ||
		c.Gemini.AudioModel != DefaultAudioModel || c.Gemini.TextModel != DefaultTextModel {
		t.Fatalf("unexpected defaults: %+v", c)
	}
	// Missing JWT secret uses the dev value and is flagged so main can warn.
	if !c.DevSecret || c.JWTSecret == "" {
		t.Fatalf("dev secret not flagged: %+v", c)
	}
	// No project and no key: Gemini disabled, backend runs the labelled Mock.
	if c.Gemini.Enabled() {
		t.Fatal("Gemini must be disabled without project or key")
	}
}

func TestLoad_ReadsEveryVariable(t *testing.T) {
	c, err := Load(env(map[string]string{
		"PORT": "9000", "DATA_DIR": "/d", "JWT_SECRET": "s3",
		"GOOGLE_CLOUD_PROJECT": "p1", "GEMINI_LOCATION": "us-central1",
		"GEMINI_ENDPOINT": "http://fake:8090/", "GEMINI_AUDIO_MODEL": "a", "GEMINI_TEXT_MODEL": "t",
		"GEMINI_STATIC_TOKEN": "tok",
	}))
	if err != nil {
		t.Fatal(err)
	}
	g := c.Gemini
	if c.Port != "9000" || c.DataDir != "/d" || c.JWTSecret != "s3" || c.DevSecret ||
		g.Project != "p1" || g.Location != "us-central1" || g.AudioModel != "a" || g.TextModel != "t" || g.StaticToken != "tok" {
		t.Fatalf("values not read: %+v", c)
	}
	// Trailing slash is trimmed so URL joins never produce "//".
	if g.Endpoint != "http://fake:8090" {
		t.Fatalf("endpoint = %q", g.Endpoint)
	}
	if !g.Enabled() {
		t.Fatal("project set: Gemini must be enabled")
	}
}

func TestLoad_WhitespaceOnlyCountsAsUnset(t *testing.T) {
	c, err := Load(env(map[string]string{"PORT": "  ", "GOOGLE_CLOUD_PROJECT": " \t"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != DefaultPort || c.Gemini.Enabled() {
		t.Fatalf("whitespace must fall back to defaults: %+v", c)
	}
}

func TestLoad_APIKeyAloneEnablesGemini(t *testing.T) {
	c, err := Load(env(map[string]string{"GEMINI_API_KEY": "k"}))
	if err != nil || !c.Gemini.Enabled() {
		t.Fatalf("api key must enable Gemini: %+v %v", c, err)
	}
}

func TestLoad_RejectsInvalidValues(t *testing.T) {
	cases := []struct {
		name, key, val, wantInErr string
		extra                     map[string]string
	}{
		{"port not a number", "PORT", "http", "PORT", nil},
		{"port zero", "PORT", "0", "PORT", nil},
		{"port too large", "PORT", "70000", "PORT", nil},
		{"endpoint without scheme", "GEMINI_ENDPOINT", "fake:8090", "GEMINI_ENDPOINT", map[string]string{"GOOGLE_CLOUD_PROJECT": "p"}},
		{"endpoint ftp", "GEMINI_ENDPOINT", "ftp://x", "GEMINI_ENDPOINT", map[string]string{"GOOGLE_CLOUD_PROJECT": "p"}},
		{"endpoint with path", "GEMINI_ENDPOINT", "http://x/v1", "GEMINI_ENDPOINT", map[string]string{"GOOGLE_CLOUD_PROJECT": "p"}},
		{"endpoint with query", "GEMINI_ENDPOINT", "http://x?key=s", "GEMINI_ENDPOINT", map[string]string{"GOOGLE_CLOUD_PROJECT": "p"}},
		{"endpoint with credentials", "GEMINI_ENDPOINT", "http://u:secret@x", "GEMINI_ENDPOINT", map[string]string{"GOOGLE_CLOUD_PROJECT": "p"}},
		{"location with slash", "GEMINI_LOCATION", "asia/south1", "GEMINI_LOCATION", nil},
		{"model with path", "GEMINI_TEXT_MODEL", "models/x", "GEMINI_TEXT_MODEL", nil},
		{"model with colon", "GEMINI_AUDIO_MODEL", "x:generateContent", "GEMINI_AUDIO_MODEL", nil},
		// Endpoint without credentials would silently run Mock: must fail loudly.
		{"endpoint without project", "GEMINI_ENDPOINT", "http://fake:8090", "GOOGLE_CLOUD_PROJECT", nil},
		{"static token without project", "GEMINI_STATIC_TOKEN", "tok", "GOOGLE_CLOUD_PROJECT", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := map[string]string{tc.key: tc.val}
			for k, v := range tc.extra {
				m[k] = v
			}
			_, err := Load(env(m))
			if err == nil || !strings.Contains(err.Error(), tc.wantInErr) {
				t.Fatalf("want error naming %s, got %v", tc.wantInErr, err)
			}
		})
	}
}

func TestLoad_ReportsAllErrorsTogether(t *testing.T) {
	_, err := Load(env(map[string]string{"PORT": "x", "GEMINI_LOCATION": "a b"}))
	if err == nil || !strings.Contains(err.Error(), "PORT") || !strings.Contains(err.Error(), "GEMINI_LOCATION") {
		t.Fatalf("both errors must be reported: %v", err)
	}
}

// Credentials in a bad endpoint must never be echoed in the error (it is logged).
func TestLoad_EndpointErrorDoesNotLeakCredentials(t *testing.T) {
	_, err := Load(env(map[string]string{"GOOGLE_CLOUD_PROJECT": "p", "GEMINI_ENDPOINT": "http://u:secret@x"}))
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("error must exist and not contain the password: %v", err)
	}
}
