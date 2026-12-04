package config

// QA gate P1, group G3 (repo-mounted): .env.example parity. Skipped when QA_REPO_ROOT is unset
// (the backend-test image does not contain the .env.example files).

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func qaRepoRoot(t *testing.T) string {
	t.Helper()
	r := os.Getenv("QA_REPO_ROOT")
	if r == "" {
		t.Skip("QA_REPO_ROOT not set (G3 parity test, run with the repo mounted)")
	}
	return r
}

// readEnvExample returns KEY=VALUE pairs of an .env.example file (comments and blanks skipped).
func readEnvExample(t *testing.T, p string) map[string]string {
	t.Helper()
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			t.Errorf("%s: malformed line %q", p, line)
			continue
		}
		out[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return out
}

// P1-CFG-N14: backend/.env.example documents exactly the keys Load reads, and its values load
// as valid offline (Mock) config; agent and mobile examples hold the required keys and no real
// secret (demo values demo1234 / change-me are allowed).
func TestQA_Config_EnvExampleParity(t *testing.T) {
	root := qaRepoRoot(t)
	be := readEnvExample(t, filepath.Join(root, "backend", ".env.example"))
	seen := map[string]bool{}
	c, err := Load(func(k string) string { seen[k] = true; return be[k] })
	if err != nil {
		t.Fatalf("backend/.env.example values must load: %v", err)
	}
	if c.Gemini.Enabled() {
		t.Fatal("backend/.env.example must default to offline Mock (no project)")
	}
	var a, b []string
	for k := range be {
		a = append(a, k)
	}
	for k := range seen {
		b = append(b, k)
	}
	sort.Strings(a)
	sort.Strings(b)
	if strings.Join(a, ",") != strings.Join(b, ",") {
		t.Errorf("backend/.env.example keys %v != keys read by Load %v", a, b)
	}

	ag := readEnvExample(t, filepath.Join(root, "agent", ".env.example"))
	for _, k := range []string{"GALLA_API_URL", "GALLA_API_EMAIL", "GALLA_API_PASSWORD", "GALLA_SHOP_ID"} {
		if _, ok := ag[k]; !ok {
			t.Errorf("agent/.env.example missing %s", k)
		}
	}
	mo := readEnvExample(t, filepath.Join(root, "mobile", ".env.example"))
	for k := range mo {
		if !strings.HasPrefix(k, "EXPO_PUBLIC_") {
			t.Errorf("mobile/.env.example: %s is not EXPO_PUBLIC_* (Expo would not expose it)", k)
		}
	}
	secret := regexp.MustCompile(`AIza[0-9A-Za-z_\-]{10,}|ya29\.|-----BEGIN`)
	for name, m := range map[string]map[string]string{"backend": be, "agent": ag, "mobile": mo} {
		for k, v := range m {
			if secret.MatchString(v) {
				t.Errorf("%s/.env.example %s looks like a real secret", name, k)
			}
		}
	}
}
