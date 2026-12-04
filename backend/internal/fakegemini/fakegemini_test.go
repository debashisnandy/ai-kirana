package fakegemini

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/fixtures"
	"voice-book-keeper/backend/internal/gemini"
	"voice-book-keeper/backend/internal/llm"
	"voice-book-keeper/backend/internal/stt"
)

const projectPath = "/v1/projects/p/locations/asia-south1/publishers/google/models/"

// start runs a fake server and returns it with a real gemini.Client pointed at it.
func start(t *testing.T, opts Options) (*Server, *httptest.Server, *gemini.Client) {
	t.Helper()
	fs := New(opts)
	ts := httptest.NewServer(fs)
	t.Cleanup(ts.Close)
	c := gemini.New(config.Gemini{Project: "p", Location: "asia-south1", Endpoint: ts.URL,
		AudioModel: "audio-m", TextModel: "text-m", StaticToken: "tok"})
	return fs, ts, c
}

// post sends a raw generateContent body and returns status and decoded JSON.
func post(t *testing.T, url string, body any, hdr map[string]string) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", url, bytes.NewReader(b))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func textBody(s string) map[string]any {
	return map[string]any{"contents": []any{map[string]any{"role": "user", "parts": []any{map[string]any{"text": s}}}}}
}

// --- Compatibility with the real client (happy paths) ---

// Audio marker selects the fixture; output renders to the fixture transcript.
func TestTranscribe_MarkerSelectsFixture(t *testing.T) {
	_, ts, c := start(t, Options{})
	_ = ts
	for _, f := range fixtures.All() {
		path := writeTemp(t, f.AudioMarker())
		res, err := stt.Gemini{C: c}.Transcribe(context.Background(), path, "audio/webm", "")
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		if res.Text != f.Transcript() || res.Language != f.Language {
			t.Fatalf("%s: got %q/%q want %q/%q", f.Name, res.Text, res.Language, f.Transcript(), f.Language)
		}
	}
}

// Extraction returns the expected records for a fixture transcript, after the evidence check.
func TestExtract_ReturnsExpectedRecords(t *testing.T) {
	_, _, c := start(t, Options{})
	f, _ := fixtures.ByName("bn-credit-ramesh")
	ex, err := llm.Gemini{C: c}.Extract(context.Background(), f.Transcript(), f.Language)
	if err != nil {
		t.Fatal(err)
	}
	if len(ex.Khata) != 1 || *ex.Khata[0].Amount != 450 || ex.Khata[0].CustomerName != "Ramesh" ||
		len(ex.Demand) != 1 || len(ex.Feedback) != 1 {
		t.Fatalf("unexpected extraction: %+v", ex)
	}
}

// An unknown transcript gives empty arrays, never another fixture's records.
func TestExtract_UnknownTranscriptIsEmpty(t *testing.T) {
	_, _, c := start(t, Options{})
	ex, err := llm.Gemini{C: c}.Extract(context.Background(), "[A/customer] some other talk\n", "hi-IN")
	if err != nil {
		t.Fatal(err)
	}
	if len(ex.Khata)+len(ex.Demand)+len(ex.Feedback) != 0 {
		t.Fatalf("want empty, got %+v", ex)
	}
}

// Chat answers are clearly labelled as fake so nobody mistakes them for model output.
func TestChat_IsLabelledFake(t *testing.T) {
	_, _, c := start(t, Options{})
	reply, _, err := llm.Gemini{C: c}.Chat(context.Background(), "a\nb", nil, "who owes me?")
	if err != nil || !strings.HasPrefix(reply, "[fake-gemini]") {
		t.Fatalf("reply %q err %v", reply, err)
	}
}

// The client calls the audio model for audio and the text model for extraction.
func TestRequestLog_RecordsModelAndKind(t *testing.T) {
	fs, _, c := start(t, Options{})
	f, _ := fixtures.ByName("hi-credit-suresh")
	_, _ = stt.Gemini{C: c}.Transcribe(context.Background(), writeTemp(t, f.AudioMarker()), "audio/webm", "")
	_, _ = llm.Gemini{C: c}.Extract(context.Background(), f.Transcript(), f.Language)
	got := fs.Requests()
	if len(got) != 2 || got[0] != (RequestLog{"audio-m", "transcribe", 200}) || got[1] != (RequestLog{"text-m", "extract", 200}) {
		t.Fatalf("log = %+v", got)
	}
}

// --- Fixture selection ---

func TestPickFixture_Order(t *testing.T) {
	// Unknown marker behaves like silence, never like a random conversation.
	if f := pickFixture([]byte("FIXTURE:nope"), ""); f.Name != "no-speech" {
		t.Fatalf("unknown marker -> %s", f.Name)
	}
	// Language hint picks a speaking fixture of that language.
	if f := pickFixture([]byte("real audio bytes"), "preferred language is bn-IN"); f.Language != "bn-IN" || len(f.Lines) == 0 {
		t.Fatalf("hint -> %s", f.Name)
	}
	// Hash fallback is stable and never picks the silent fixture.
	a, b := pickFixture([]byte("xyz"), ""), pickFixture([]byte("xyz"), "")
	if a.Name != b.Name || len(a.Lines) == 0 {
		t.Fatalf("hash fallback unstable or silent: %s %s", a.Name, b.Name)
	}
}

// --- Request validation (negative) ---

func TestGenerate_RejectsBadRequests(t *testing.T) {
	_, ts, _ := start(t, Options{})
	cases := []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{"unknown path", "POST", "/v1/models/x:generateContent", `{}`, 404},
		{"wrong verb", "GET", projectPath + "m:generateContent", ``, 405},
		{"not json", "POST", projectPath + "m:generateContent", `{oops`, 400},
		{"no contents", "POST", projectPath + "m:generateContent", `{"contents":[]}`, 400},
		{"empty parts", "POST", projectPath + "m:generateContent", `{"contents":[{"role":"user","parts":[]}]}`, 400},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest(tc.method, ts.URL+tc.path, strings.NewReader(tc.body))
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != tc.want {
				t.Fatalf("status %d want %d", resp.StatusCode, tc.want)
			}
		})
	}
}

func TestGenerate_RequireToken(t *testing.T) {
	_, ts, _ := start(t, Options{RequireToken: "secret"})
	url := ts.URL + projectPath + "m:generateContent"
	if code, _ := post(t, url, textBody("hi"), nil); code != 401 {
		t.Fatalf("no token: %d", code)
	}
	if code, _ := post(t, url, textBody("hi"), map[string]string{"Authorization": "Bearer wrong"}); code != 401 {
		t.Fatalf("wrong token: %d", code)
	}
	if code, _ := post(t, url, textBody("hi"), map[string]string{"Authorization": "Bearer secret"}); code != 200 {
		t.Fatalf("right token: %d", code)
	}
	// Express mode accepts an API key instead of a bearer token.
	if code, _ := post(t, ts.URL+"/v1/publishers/google/models/m:generateContent?key=k", textBody("hi"), nil); code != 200 {
		t.Fatalf("express key: %d", code)
	}
}

// --- Failure injection ---

func TestInject_StatusModes(t *testing.T) {
	for _, tc := range []struct {
		mode string
		code int
	}{{Mode429, 429}, {Mode500, 500}, {Mode503, 503}, {Mode400, 400}} {
		t.Run(tc.mode, func(t *testing.T) {
			fs, ts, _ := start(t, Options{})
			url := ts.URL + projectPath + "m:generateContent"
			if err := fs.Inject(Failure{Mode: tc.mode, Count: 1}); err != nil {
				t.Fatal(err)
			}
			code, out := post(t, url, textBody("x"), nil)
			e, _ := out["error"].(map[string]any)
			if code != tc.code || e == nil || e["status"] == "" {
				t.Fatalf("got %d %v", code, out)
			}
			// Count=1: the next request succeeds.
			if code, _ := post(t, url, textBody("x"), nil); code != 200 {
				t.Fatalf("failure not consumed: %d", code)
			}
		})
	}
}

// Empty and blocked responses reach the client as gemini.ErrEmpty (permanent).
func TestInject_EmptyAndBlockedGiveErrEmpty(t *testing.T) {
	for _, mode := range []string{ModeEmpty, ModeBlocked} {
		fs, _, c := start(t, Options{})
		_ = fs.Inject(Failure{Mode: mode, Count: 1})
		_, err := c.Generate(context.Background(), "m", gemini.Request{Contents: []gemini.Content{{Role: "user", Parts: []gemini.Part{{Text: "x"}}}}})
		if !errors.Is(err, gemini.ErrEmpty) {
			t.Fatalf("%s: err = %v", mode, err)
		}
	}
}

// Invalid JSON once: extraction retries and succeeds. Twice: extraction fails (no sample data).
func TestInject_InvalidJSON_OneRetryThenFail(t *testing.T) {
	f, _ := fixtures.ByName("hi-credit-suresh")
	fs, _, c := start(t, Options{})
	_ = fs.Inject(Failure{Mode: ModeInvalidJSON, Count: 1})
	if ex, err := (llm.Gemini{C: c}).Extract(context.Background(), f.Transcript(), f.Language); err != nil || len(ex.Khata) != 1 {
		t.Fatalf("one bad answer must be retried: %v %+v", err, ex)
	}
	fs.Reset()
	_ = fs.Inject(Failure{Mode: ModeInvalidJSON, Count: 2})
	if _, err := (llm.Gemini{C: c}).Extract(context.Background(), f.Transcript(), f.Language); err == nil {
		t.Fatal("two bad answers must fail")
	}
	if n := len(fs.Requests()); n != 2 {
		t.Fatalf("exactly one retry expected, got %d calls", n)
	}
}

// A failure limited to one model does not affect the other model.
func TestInject_ModelFilter(t *testing.T) {
	fs, ts, _ := start(t, Options{})
	_ = fs.Inject(Failure{Mode: Mode503, Count: 1, Model: "audio-m"})
	if code, _ := post(t, ts.URL+projectPath+"text-m:generateContent", textBody("x"), nil); code != 200 {
		t.Fatalf("other model affected: %d", code)
	}
	if code, _ := post(t, ts.URL+projectPath+"audio-m:generateContent", textBody("x"), nil); code != 503 {
		t.Fatalf("target model not affected: %d", code)
	}
}

// Delay respects the client's context: a short deadline fails instead of hanging.
func TestInject_DelayHonoursClientTimeout(t *testing.T) {
	fs, _, c := start(t, Options{})
	_ = fs.Inject(Failure{Mode: ModeDelay, Count: 1, DelayMS: 2000})
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := c.Generate(ctx, "m", gemini.Request{Contents: []gemini.Content{{Role: "user", Parts: []gemini.Part{{Text: "x"}}}}})
	if err == nil || time.Since(start) > time.Second {
		t.Fatalf("want fast timeout error, got %v after %v", err, time.Since(start))
	}
}

func TestInject_RejectsInvalidFailures(t *testing.T) {
	fs := New(Options{})
	for _, f := range []Failure{{Mode: "teapot", Count: 1}, {Mode: Mode429, Count: 0}, {Mode: Mode429, Count: -1}, {Mode: ModeDelay, Count: 1}} {
		if err := fs.Inject(f); err == nil {
			t.Fatalf("must reject %+v", f)
		}
	}
}

// --- Admin endpoints ---

func TestAdmin_Endpoints(t *testing.T) {
	_, ts, _ := start(t, Options{})
	if code, _ := post(t, ts.URL+"/__admin/failures", map[string]any{"mode": "503", "count": 1}, nil); code != 200 {
		t.Fatalf("queue: %d", code)
	}
	if code, _ := post(t, ts.URL+"/__admin/failures", map[string]any{"mode": "nope", "count": 1}, nil); code != 400 {
		t.Fatalf("bad mode must be 400: %d", code)
	}
	if code, _ := post(t, ts.URL+projectPath+"m:generateContent", textBody("x"), nil); code != 503 {
		t.Fatalf("queued failure not applied: %d", code)
	}
	resp, _ := http.Get(ts.URL + "/__admin/requests")
	var out struct{ Requests []RequestLog }
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	if len(out.Requests) != 1 || out.Requests[0].Status != 503 {
		t.Fatalf("log = %+v", out)
	}
	if code, _ := post(t, ts.URL+"/__admin/reset", map[string]any{}, nil); code != 200 {
		t.Fatalf("reset: %d", code)
	}
	resp, _ = http.Get(ts.URL + "/__admin/requests")
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	if len(out.Requests) != 0 {
		t.Fatalf("reset did not clear log: %+v", out)
	}
	if resp, _ := http.Get(ts.URL + "/__admin/reset"); resp.StatusCode != 405 {
		t.Fatalf("GET reset must be 405: %d", resp.StatusCode)
	}
	if resp, _ := http.Get(ts.URL + "/healthz"); resp.StatusCode != 200 {
		t.Fatalf("healthz: %d", resp.StatusCode)
	}
}
