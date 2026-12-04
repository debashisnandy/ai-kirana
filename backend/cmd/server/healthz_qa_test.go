package main

// QA gate P1 (qa/p1/test-plan.md v2): /healthz mock flag and gemini backend (§11.2 rule 3).

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/fakegemini"
	"voice-book-keeper/backend/internal/gemini"
	"voice-book-keeper/backend/internal/llm"
	"voice-book-keeper/backend/internal/store"
	"voice-book-keeper/backend/internal/stt"
)

func qaHealth(t *testing.T, app *App) (map[string]any, string) {
	t.Helper()
	resp, err := http.Get(httpTest(t, app) + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var h map[string]any
	if resp.StatusCode != 200 || json.Unmarshal(raw, &h) != nil {
		t.Fatalf("healthz %d %s", resp.StatusCode, raw)
	}
	return h, string(raw)
}

// P1-HZ-D01: mock is true when either provider is the Mock; gemini follows App.GeminiBackend
// only when both are Gemini.
func TestQA_Healthz_ProviderTable(t *testing.T) {
	gc := gemini.New(config.Gemini{Project: "p", Location: "asia-south1", StaticToken: "t", Endpoint: "http://127.0.0.1:1"})
	g, m := stt.New(gc), stt.Provider(stt.Mock{})
	lg, lm := llm.New(gc), llm.Provider(llm.Mock{})
	rows := []struct {
		name    string
		s       stt.Provider
		l       llm.Provider
		mock    bool
		backend string
	}{
		{"gemini/gemini", g, lg, false, "fake"},
		{"mock/gemini", m, lg, true, "mock"},
		{"gemini/mock", g, lm, true, "mock"},
		{"mock/mock", m, lm, true, "mock"},
	}
	for _, r := range rows {
		h, _ := qaHealth(t, &App{S: store.New(), STT: r.s, LLM: r.l, GeminiBackend: "fake"})
		if h["status"] != "ok" || h["mock"] != r.mock || h["gemini"] != r.backend {
			t.Errorf("%s: %v, want mock=%v gemini=%s", r.name, h, r.mock, r.backend)
		}
	}
}

// qaWire builds the app exactly as main does from an environment map.
func qaWire(t *testing.T, envm map[string]string) *App {
	t.Helper()
	cfg, err := config.Load(func(k string) string { return envm[k] })
	if err != nil {
		t.Fatal(err)
	}
	var gc *gemini.Client
	if cfg.Gemini.Enabled() {
		gc = gemini.New(cfg.Gemini)
	}
	return &App{S: store.New(), STT: stt.New(gc), LLM: llm.New(gc), DataDir: t.TempDir(), GeminiBackend: geminiBackend(cfg.Gemini)}
}

// P1-HZ-D02 (absorbs HZ-N04): wiring from config like main: no config → mock; endpoint
// override → fake; Google endpoint → google. Health makes no model call.
func TestQA_Healthz_WiredFromConfig(t *testing.T) {
	fg := fakegemini.New(fakegemini.Options{})
	fs := httptest.NewServer(fg)
	defer fs.Close()
	rows := []struct {
		name    string
		env     map[string]string
		mock    bool
		backend string
	}{
		{"empty env", nil, true, "mock"},
		{"project+endpoint+token", map[string]string{"GOOGLE_CLOUD_PROJECT": "p", "GEMINI_ENDPOINT": fs.URL, "GEMINI_STATIC_TOKEN": "t"}, false, "fake"},
		{"project+token, google endpoint", map[string]string{"GOOGLE_CLOUD_PROJECT": "p", "GEMINI_STATIC_TOKEN": "t"}, false, "google"},
	}
	for _, r := range rows {
		h, _ := qaHealth(t, qaWire(t, r.env))
		if h["mock"] != r.mock || h["gemini"] != r.backend {
			t.Errorf("%s: %v, want mock=%v gemini=%s", r.name, h, r.mock, r.backend)
		}
	}
	if n := len(fg.Requests()); n != 0 {
		t.Errorf("healthz made %d model calls", n)
	}
}

// P1-HZ-N01: the body has exactly status, mock, gemini; no URL, token, project or model.
func TestQA_Healthz_BodyShapeAndNoSecrets(t *testing.T) {
	app := qaWire(t, map[string]string{"GOOGLE_CLOUD_PROJECT": "proj-xyz", "GEMINI_ENDPOINT": "http://fake-host:8090",
		"GEMINI_STATIC_TOKEN": "tok-xyz", "GEMINI_TEXT_MODEL": "model-xyz", "GEMINI_AUDIO_MODEL": "audio-xyz"})
	h, raw := qaHealth(t, app)
	var keys []string
	for k := range h {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if strings.Join(keys, ",") != "gemini,mock,status" {
		t.Errorf("keys = %v, want gemini,mock,status", keys)
	}
	if g := h["gemini"]; g != "fake" && g != "google" && g != "mock" {
		t.Errorf("gemini = %v", g)
	}
	for _, s := range []string{"http", "fake-host", "tok-xyz", "proj-xyz", "model-xyz", "audio-xyz"} {
		if strings.Contains(raw, s) {
			t.Errorf("healthz body leaks %q: %s", s, raw)
		}
	}
}
