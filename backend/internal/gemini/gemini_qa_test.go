package gemini_test

// QA gate P1 (qa/p1/test-plan.md v2): the real Gemini client against a capture server and the
// fake. External package: fakegemini imports fixtures → stt/llm → gemini (import cycle otherwise).

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/fakegemini"
	"voice-book-keeper/backend/internal/gemini"
)

type captured struct {
	Path, RawQuery string
	Header         http.Header
}

// captureServer records every request and answers with a fixed status/body.
func captureServer(t *testing.T, status int, body string) (*httptest.Server, func() []captured) {
	t.Helper()
	var mu sync.Mutex
	var got []captured
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = append(got, captured{r.URL.Path, r.URL.RawQuery, r.Header.Clone()})
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(ts.Close)
	return ts, func() []captured { mu.Lock(); defer mu.Unlock(); return append([]captured(nil), got...) }
}

const okBody = `{"candidates":[{"content":{"role":"model","parts":[{"text":"ok"}]},"finishReason":"STOP"}]}`

func textReq() gemini.Request {
	return gemini.Request{Contents: []gemini.Content{{Role: "user", Parts: []gemini.Part{{Text: "x"}}}}}
}

// P1-GEM-D01: URL path, query and auth headers for regional, global, express and project+key
// modes (Endpoint replaces scheme+host only; the API key is never in the URL).
func TestQA_Gemini_URLAndHeaders(t *testing.T) {
	cases := []struct {
		name                 string
		cfg                  config.Gemini
		wantPath             string
		wantBearer, wantProj string
		wantAPIKeyHdr        string
	}{
		{"regional", config.Gemini{Project: "p", Location: "asia-south1", StaticToken: "tok"},
			"/v1/projects/p/locations/asia-south1/publishers/google/models/m:generateContent", "Bearer tok", "p", ""},
		{"global", config.Gemini{Project: "p", Location: "global", StaticToken: "tok"},
			"/v1/projects/p/locations/global/publishers/google/models/m:generateContent", "Bearer tok", "p", ""},
		{"express", config.Gemini{APIKey: "sekret-key", Location: "asia-south1"},
			"/v1/publishers/google/models/m:generateContent", "", "", "sekret-key"},
		{"project+key", config.Gemini{Project: "p", APIKey: "sekret-key", Location: "asia-south1", StaticToken: "tok"},
			"/v1/projects/p/locations/asia-south1/publishers/google/models/m:generateContent", "Bearer tok", "p", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ts, got := captureServer(t, 200, okBody)
			tc.cfg.Endpoint = ts.URL
			if _, err := gemini.New(tc.cfg).Generate(context.Background(), "m", textReq()); err != nil {
				t.Fatal(err)
			}
			r := got()
			if len(r) != 1 {
				t.Fatalf("calls = %d", len(r))
			}
			c := r[0]
			if c.Path != tc.wantPath {
				t.Errorf("path = %q, want %q", c.Path, tc.wantPath)
			}
			if strings.Contains(c.RawQuery, "key") || strings.Contains(c.Path+c.RawQuery, "sekret-key") {
				t.Errorf("API key in URL: %q?%q", c.Path, c.RawQuery)
			}
			if h := c.Header.Get("Authorization"); h != tc.wantBearer {
				t.Errorf("Authorization = %q, want %q", h, tc.wantBearer)
			}
			if h := c.Header.Get("x-goog-user-project"); h != tc.wantProj {
				t.Errorf("x-goog-user-project = %q, want %q", h, tc.wantProj)
			}
			if tc.wantAPIKeyHdr != "" && c.Header.Get("x-goog-api-key") != tc.wantAPIKeyHdr {
				t.Errorf("x-goog-api-key = %q", c.Header.Get("x-goog-api-key"))
			}
			if c.Header.Get("Content-Type") != "application/json" {
				t.Errorf("Content-Type = %q", c.Header.Get("Content-Type"))
			}
		})
	}
}

// P1-GEM-N03: permanent errors are not retried: exactly 1 call each (ADR-016 retries only
// 429/503). Fake modes 500/400/empty/blocked, a token mismatch (401), capture 401/403/404.
func TestQA_Gemini_PermanentErrorsAreNotRetried(t *testing.T) {
	for _, mode := range []string{fakegemini.Mode500, fakegemini.Mode400, fakegemini.ModeEmpty, fakegemini.ModeBlocked} {
		t.Run("fake-"+mode, func(t *testing.T) {
			fs := fakegemini.New(fakegemini.Options{RequireToken: "tok"})
			ts := httptest.NewServer(fs)
			defer ts.Close()
			_ = fs.Inject(fakegemini.Failure{Mode: mode, Count: 5})
			c := gemini.New(config.Gemini{Project: "p", Location: "asia-south1", Endpoint: ts.URL, StaticToken: "tok"})
			if _, err := c.Generate(context.Background(), "m", textReq()); err == nil {
				t.Fatal("want error")
			}
			if n := len(fs.Requests()); n != 1 {
				t.Fatalf("calls = %d, want 1", n)
			}
		})
	}
	t.Run("fake-token-mismatch", func(t *testing.T) {
		fs := fakegemini.New(fakegemini.Options{RequireToken: "right"})
		ts := httptest.NewServer(fs)
		defer ts.Close()
		c := gemini.New(config.Gemini{Project: "p", Location: "asia-south1", Endpoint: ts.URL, StaticToken: "wrong"})
		_, err := c.Generate(context.Background(), "m", textReq())
		var se *gemini.StatusError
		if !errors.As(err, &se) || se.Code != 401 {
			t.Fatalf("want StatusError 401, got %v", err)
		}
		if n := len(fs.Requests()); n != 1 {
			t.Fatalf("calls = %d, want 1", n)
		}
	})
	for _, code := range []int{401, 403, 404} {
		ts, got := captureServer(t, code, `{"error":{}}`)
		c := gemini.New(config.Gemini{Project: "p", Location: "asia-south1", Endpoint: ts.URL, StaticToken: "tok"})
		_, err := c.Generate(context.Background(), "m", textReq())
		var se *gemini.StatusError
		if !errors.As(err, &se) || se.Code != code || len(got()) != 1 {
			t.Errorf("capture %d: err=%v calls=%d, want StatusError %d after 1 call", code, err, len(got()), code)
		}
	}
}

// P1-GEM-N13 (slow, ~10 s): express-mode transport failure; after all attempts the error text
// does not contain the API key (it is logged by Process). No ctx deadline, so the full retry
// path runs.
func TestQA_Gemini_TransportErrorDoesNotLeakAPIKey(t *testing.T) {
	t.Parallel()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close() // closed port: connection refused
	c := gemini.New(config.Gemini{APIKey: "sekret-key", Location: "asia-south1", Endpoint: "http://" + addr})
	_, err = c.Generate(context.Background(), "m", textReq())
	if err == nil {
		t.Fatal("want error from a closed port")
	}
	if strings.Contains(err.Error(), "sekret-key") {
		t.Fatalf("error leaks the API key: %v", err)
	}
}
