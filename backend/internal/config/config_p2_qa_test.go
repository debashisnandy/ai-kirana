package config_test

// QA gate P2 (qa/p2/test-plan.md v2, cases P2-CFG-*): config validation hardening (D-13…D-16).
// "error" means: a non-nil error that names the variable and never echoes the submitted value.

import (
	"net"
	"strings"
	"testing"

	"voice-book-keeper/backend/internal/config"
)

func p2Load(kv map[string]string) (config.Config, error) {
	return config.Load(func(k string) string { return kv[k] })
}

func p2With(base map[string]string, k, v string) map[string]string {
	m := map[string]string{}
	for a, b := range base {
		m[a] = b
	}
	m[k] = v
	return m
}

var p2Proj = map[string]string{"GOOGLE_CLOUD_PROJECT": "p", "GEMINI_STATIC_TOKEN": "tok"}

// p2Rejects asserts an error naming variable and not echoing value.
func p2Rejects(t *testing.T, kv map[string]string, variable, value, tag string) {
	t.Helper()
	_, err := p2Load(kv)
	if err == nil {
		t.Errorf("%s%s=%q accepted, want an error", tag, variable, value)
		return
	}
	if !strings.Contains(err.Error(), variable) {
		t.Errorf("%s%s=%q: error does not name the variable: %v", tag, variable, value, err)
	}
	if len(value) > 2 && strings.Contains(err.Error(), value) {
		t.Errorf("%s%s=%q: error echoes the value: %v", tag, variable, value, err)
	}
}

// P2-CFG-D01: the "global" location is allowed.
func TestQA_P2_CFG_D01_GlobalLocation(t *testing.T) {
	c, err := p2Load(p2With(p2Proj, "GEMINI_LOCATION", "global"))
	if err != nil || c.Gemini.Location != "global" {
		t.Errorf("%+v %v", c.Gemini, err)
	}
}

// P2-CFG-D02: PORT with leading zeros is a valid port 80 (Q-3).
func TestQA_P2_CFG_D02_PortLeadingZeros(t *testing.T) {
	c, err := p2Load(map[string]string{"PORT": "00080"})
	if err != nil {
		t.Fatal(err)
	}
	p, err := net.LookupPort("tcp", c.Port)
	if err != nil || p != 80 {
		t.Errorf("Port %q resolves to %d (%v), want 80", c.Port, p, err)
	}
	t.Logf("record: Port kept as %q", c.Port)
}

// P2-CFG-N01: placeholder or short JWT secrets are flagged as dev secrets (D-15).
func TestQA_P2_CFG_N01_WeakSecrets(t *testing.T) {
	rows := []struct {
		v    string
		weak bool
	}{
		{"", true}, {"  \t ", true}, {"change-me-dev-only", true}, {"change-me", true}, {"CHANGE-ME", true},
		{"secret", true}, {"Xq7#pL2!vB9$kR4", true}, {"Xq7#pL2!vB9$kR4m", false},
	}
	for _, r := range rows {
		c, err := p2Load(map[string]string{"JWT_SECRET": r.v})
		if err != nil || c.DevSecret != r.weak {
			t.Errorf("JWT_SECRET=%q: DevSecret=%v want %v (%v)", r.v, c.DevSecret, r.weak, err)
		}
	}
	c, _ := p2Load(map[string]string{"JWT_SECRET": "আমারগোপন"})
	t.Logf("record: 6-rune Bengali secret (%d bytes) DevSecret=%v", len("আমারগোপন"), c.DevSecret)
}

// P2-CFG-N02: GEMINI_ENDPOINT must be scheme://host[:port] only, incl. empty ? and # (D-13, D-32).
func TestQA_P2_CFG_N02_EndpointForms(t *testing.T) {
	bad := map[string]string{
		"http://fake:8090#f":      "",
		"http://fake:8090?":       "D-32",
		"http://fake:8090#":       "D-32",
		"http://fake:8090/?":      "D-32",
		"http://fake:8090/%2e%2e": "",
	}
	for v, d := range bad {
		tag := ""
		if d != "" {
			tag = "[" + d + "] "
		}
		if _, err := p2Load(p2With(p2Proj, "GEMINI_ENDPOINT", v)); err == nil || !strings.Contains(err.Error(), "GEMINI_ENDPOINT") {
			t.Errorf("%sGEMINI_ENDPOINT=%q accepted (err %v)", tag, v, err)
		}
	}
	for v, want := range map[string]string{"http://[::1]:8090": "http://[::1]:8090", "http://fake:8090//": "http://fake:8090", "HTTP://FAKE:8090": "HTTP://FAKE:8090"} {
		c, err := p2Load(p2With(p2Proj, "GEMINI_ENDPOINT", v))
		if err != nil || c.Gemini.Endpoint != want {
			t.Errorf("GEMINI_ENDPOINT=%q: %q %v", v, c.Gemini.Endpoint, err)
		}
	}
}

// P2-CFG-N03: model ids that are not plain path segments are rejected (D-14).
func TestQA_P2_CFG_N03_ModelIDs(t *testing.T) {
	for _, v := range []string{"a#b", "a%2Fb", "a&b", "..", ".hidden", "मॉडल", "a\tb", "Gemini-3.5", strings.Repeat("a", 129)} {
		for _, k := range []string{"GEMINI_AUDIO_MODEL", "GEMINI_TEXT_MODEL"} {
			p2Rejects(t, p2With(p2Proj, k, v), k, v, "")
			_, err := p2Load(p2With(p2Proj, k, v))
			other := "GEMINI_TEXT_MODEL"
			if k == other {
				other = "GEMINI_AUDIO_MODEL"
			}
			if err != nil && strings.Contains(err.Error(), other) {
				t.Errorf("%s=%q: error blames %s", k, v, other)
			}
		}
	}
	for _, v := range []string{"gemini-2.0-flash-001", "a..b"} {
		if _, err := p2Load(p2With(p2Proj, "GEMINI_TEXT_MODEL", v)); err != nil {
			t.Errorf("valid model %q rejected: %v", v, err)
		}
	}
}

// P2-CFG-N04: location ids (part of host and path) are validated, also in Mock mode (D-14).
func TestQA_P2_CFG_N04_LocationIDs(t *testing.T) {
	for _, v := range []string{"asia-south1?x", "a#b", "আসাম", "ASIA-SOUTH1", "asia.south1", "-x", strings.Repeat("a", 64)} {
		p2Rejects(t, p2With(p2Proj, "GEMINI_LOCATION", v), "GEMINI_LOCATION", v, "")
	}
	for _, v := range []string{"us-central1", "global"} {
		if _, err := p2Load(p2With(p2Proj, "GEMINI_LOCATION", v)); err != nil {
			t.Errorf("%q: %v", v, err)
		}
	}
	_, err := p2Load(map[string]string{"GEMINI_LOCATION": "ASIA-SOUTH1"})
	t.Logf("record: bad location without Gemini configured → error=%v", err != nil)
}

// P2-CFG-N05: project ids are validated; DATA_DIR accepts any text (D-14).
func TestQA_P2_CFG_N05_ProjectIDs(t *testing.T) {
	for _, v := range []string{"a/b", "p?x", "p#x", "P", "1abc", "প্রকল্প", "my_proj", strings.Repeat("a", 64), "example.com:proj"} {
		p2Rejects(t, map[string]string{"GOOGLE_CLOUD_PROJECT": v, "GEMINI_STATIC_TOKEN": "tok"}, "GOOGLE_CLOUD_PROJECT", v, "")
	}
	c, err := p2Load(map[string]string{"GOOGLE_CLOUD_PROJECT": "my-proj-123", "GEMINI_STATIC_TOKEN": "tok", "DATA_DIR": "ডেটা"})
	if err != nil || c.Gemini.Project != "my-proj-123" || c.DataDir != "ডেটা" {
		t.Errorf("%+v %v", c, err)
	}
}

// P2-CFG-N06: exactly one credential mode; errors never contain the key or token (D-16).
func TestQA_P2_CFG_N06_CredentialModes(t *testing.T) {
	rows := []struct {
		name    string
		kv      map[string]string
		ok      bool
		enabled bool
	}{
		{"project+key", map[string]string{"GOOGLE_CLOUD_PROJECT": "p", "GEMINI_API_KEY": "sekret-key"}, false, false},
		{"key+static", map[string]string{"GEMINI_API_KEY": "sekret-key", "GEMINI_STATIC_TOKEN": "sekret-tok"}, false, false},
		{"key+endpoint", map[string]string{"GEMINI_API_KEY": "sekret-key", "GEMINI_ENDPOINT": "http://fake:8090"}, true, true},
		{"project+static", map[string]string{"GOOGLE_CLOUD_PROJECT": "p", "GEMINI_STATIC_TOKEN": "sekret-tok"}, true, true},
		{"static only", map[string]string{"GEMINI_STATIC_TOKEN": "sekret-tok"}, false, false},
		{"endpoint only", map[string]string{"GEMINI_ENDPOINT": "http://fake:8090"}, false, false},
		{"nothing", map[string]string{}, true, false},
	}
	for _, r := range rows {
		c, err := p2Load(r.kv)
		if (err == nil) != r.ok {
			t.Errorf("%s: err %v, want ok=%v", r.name, err, r.ok)
		}
		if err == nil && c.Gemini.Enabled() != r.enabled {
			t.Errorf("%s: Enabled=%v", r.name, c.Gemini.Enabled())
		}
		if err != nil && strings.Contains(err.Error(), "sekret") {
			t.Errorf("%s: secret in error: %v", r.name, err)
		}
	}
	_, err := p2Load(map[string]string{"GOOGLE_CLOUD_PROJECT": "P/x", "GEMINI_API_KEY": "k", "GEMINI_TEXT_MODEL": "a#b"})
	for _, v := range []string{"GOOGLE_CLOUD_PROJECT:", "GEMINI_TEXT_MODEL", "GEMINI_API_KEY"} {
		if err == nil || !strings.Contains(err.Error(), v) {
			t.Errorf("combined row: %q missing from %v", v, err)
		}
	}
}
