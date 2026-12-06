package config

// QA gate P1 (qa/p1/test-plan.md v2): config loading and validation.

import (
	"sort"
	"strings"
	"testing"
)

// P1-CFG-D01: Load reads only through lookup (never the process env) and asks for exactly the
// 10 documented keys (execution-plan §2.1 "config is read once").
func TestQA_Config_ReadsOnlyLookupAndKnownKeys(t *testing.T) {
	t.Setenv("PORT", "1234")
	t.Setenv("GOOGLE_CLOUD_PROJECT", "from-process-env")
	seen := map[string]bool{}
	c, err := Load(func(k string) string { seen[k] = true; return "" })
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != DefaultPort || c.Gemini.Enabled() {
		t.Fatalf("process env leaked into Load: %+v", c)
	}
	// v3 P6 adds the agent account, Google sign-in and K_SERVICE (execution-plan v3 §3.7).
	want := []string{"AGENT_EMAIL", "AGENT_PASSWORD", "AGENT_SHOP_ID", "DATA_DIR", "GEMINI_API_KEY",
		"GEMINI_AUDIO_MODEL", "GEMINI_ENDPOINT", "GEMINI_LOCATION", "GEMINI_STATIC_TOKEN", "GEMINI_TEXT_MODEL",
		"GOOGLE_CLOUD_PROJECT", "IDENTITY_EMULATOR_HOST", "IDENTITY_PROJECT_ID", "JUDGE_IDENTITY_EMAIL", "JUDGE_IDENTITY_UID", "JWT_SECRET", "K_SERVICE", "PORT"}
	var got []string
	for k := range seen {
		got = append(got, k)
	}
	sort.Strings(got)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("looked-up keys = %v, want %v", got, want)
	}
}

// P1-CFG-N01: PORT boundaries; every invalid value is reported naming PORT.
func TestQA_Config_PortBoundaries(t *testing.T) {
	for _, p := range []string{"1", "65535", " 8080 "} {
		if _, err := Load(env(map[string]string{"PORT": p})); err != nil {
			t.Errorf("PORT %q must be valid: %v", p, err)
		}
	}
	for _, p := range []string{"65536", "-1", "+80", "123456", "８０８０", "80 80", "0x50"} {
		_, err := Load(env(map[string]string{"PORT": p}))
		if err == nil || !strings.Contains(err.Error(), "PORT") {
			t.Errorf("PORT %q: want error naming PORT, got %v", p, err)
		}
	}
}

// P1-CFG-N06: endpoint forms. No host is an error; upper-case scheme, IPv6 literal and trailing
// slashes are valid (trailing slashes trimmed so URL joins never produce "//").
func TestQA_Config_EndpointForms(t *testing.T) {
	base := map[string]string{"GOOGLE_CLOUD_PROJECT": "p"}
	with := func(e string) map[string]string {
		m := map[string]string{"GEMINI_ENDPOINT": e}
		for k, v := range base {
			m[k] = v
		}
		return m
	}
	for _, e := range []string{"http://", "https://"} {
		if _, err := Load(env(with(e))); err == nil || !strings.Contains(err.Error(), "GEMINI_ENDPOINT") {
			t.Errorf("%q: want GEMINI_ENDPOINT error, got %v", e, err)
		}
	}
	for e, want := range map[string]string{
		"HTTP://FAKE:8090":    "HTTP://FAKE:8090",
		"https://[::1]:8090":  "https://[::1]:8090",
		"http://fake:8090///": "http://fake:8090",
	} {
		c, err := Load(env(with(e)))
		if err != nil {
			t.Errorf("%q must be valid: %v", e, err)
			continue
		}
		if c.Gemini.Endpoint != want {
			t.Errorf("%q: endpoint = %q, want %q", e, c.Gemini.Endpoint, want)
		}
	}
}

// P1-CFG-N12: config errors never echo secrets (static token, API key, endpoint credentials);
// the error goes to log.Fatalf.
func TestQA_Config_ErrorsDoNotEchoSecrets(t *testing.T) {
	cases := []map[string]string{
		// invalid config (bad port, bad location) that also carries secrets
		{"PORT": "x", "GEMINI_LOCATION": "a b", "GEMINI_STATIC_TOKEN": "sekret-tok", "GEMINI_API_KEY": "sekret-key"},
		// static token without project/key → error; must not print the token
		{"GEMINI_STATIC_TOKEN": "sekret-tok", "GEMINI_ENDPOINT": "http://fake:8090"},
		// credentials inside the endpoint
		{"GOOGLE_CLOUD_PROJECT": "p", "GEMINI_ENDPOINT": "http://u:sekret-pw@fake:8090"},
	}
	for i, m := range cases {
		_, err := Load(env(m))
		if err == nil {
			t.Errorf("case %d: want an error", i)
			continue
		}
		if strings.Contains(err.Error(), "sekret-") {
			t.Errorf("case %d: error leaks a secret: %v", i, err)
		}
	}
}
