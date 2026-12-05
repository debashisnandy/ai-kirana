package fakegemini_test

// QA gate P2 (qa/p2/test-plan.md v2, cases P2-FG-*): the fake Gemini server (test tool).

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/fakegemini"
	"voice-book-keeper/backend/internal/fixtures"
	"voice-book-keeper/backend/internal/gemini"
	"voice-book-keeper/backend/internal/llm"
	"voice-book-keeper/backend/internal/stt"
)

const p2Path = "/v1/projects/p/locations/l/publishers/google/models/text-m:generateContent"
const p2AudioPath = "/v1/projects/p/locations/l/publishers/google/models/audio-m:generateContent"

func p2Fake(t *testing.T, opts fakegemini.Options) (*fakegemini.Server, string) {
	fg := fakegemini.New(opts)
	srv := httptest.NewServer(fg)
	t.Cleanup(srv.Close)
	return fg, srv.URL
}

func p2Send(t *testing.T, method, url string, body []byte, hdr map[string]string) (int, map[string]any, http.Header) {
	t.Helper()
	req, _ := http.NewRequest(method, url, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	raw, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out, resp.Header
}

func p2Body(text string) []byte {
	b, _ := json.Marshal(map[string]any{"contents": []any{map[string]any{"role": "user", "parts": []any{map[string]any{"text": text}}}}})
	return b
}

func p2AudioBody(audio []byte, prompt string) []byte {
	b, _ := json.Marshal(map[string]any{"contents": []any{map[string]any{"role": "user", "parts": []any{
		map[string]any{"text": prompt}, map[string]any{"inlineData": map[string]any{"mimeType": "audio/webm", "data": base64.StdEncoding.EncodeToString(audio)}}}}}})
	return b
}

func p2Text(out map[string]any) string {
	c, _ := out["candidates"].([]any)
	if len(c) == 0 {
		return ""
	}
	parts, _ := c[0].(map[string]any)["content"].(map[string]any)["parts"].([]any)
	if len(parts) == 0 {
		return ""
	}
	s, _ := parts[0].(map[string]any)["text"].(string)
	return s
}

// P2-FG-D01: a successful answer.
func TestQA_P2_FG_D01_SuccessShape(t *testing.T) {
	_, url := p2Fake(t, fakegemini.Options{})
	code, out, h := p2Send(t, "POST", url+p2Path, p2Body("hi"), nil)
	c, _ := out["candidates"].([]any)
	if code != 200 || len(c) != 1 || c[0].(map[string]any)["finishReason"] != "STOP" || out["modelVersion"] != "text-m-fake" || !strings.HasPrefix(h.Get("Content-Type"), "application/json") {
		t.Errorf("%d %v %v", code, out, h)
	}
}

// P2-FG-N01: unknown paths answer 404 in the Google error shape and are logged as invalid.
func TestQA_P2_FG_N01_UnknownPaths(t *testing.T) {
	fg, url := p2Fake(t, fakegemini.Options{})
	paths := []string{
		"/v1/projects/p/locations/l/publishers/google/models/m:streamGenerateContent",
		"/v1/projects/p/locations/l/publishers/google/models/m:generateContent/",
		"/v1/projects/p/locations/l/publishers/google/models/a/b:generateContent",
		"/v1beta/projects/p/locations/l/publishers/google/models/m:generateContent",
		"/v1/projects/p/publishers/google/models/m:generateContent",
	}
	for _, p := range paths {
		code, out, _ := p2Send(t, "POST", url+p, p2Body("x"), nil)
		e, _ := out["error"].(map[string]any)
		if code != 404 || e == nil || e["status"] != "NOT_FOUND" || e["code"] != 404.0 {
			t.Errorf("[D-51] %s: HTTP %d body %v, want 404 in the Google error shape", p, code, out)
		}
	}
	n := 0
	for _, r := range fg.Requests() {
		if r.Kind == "invalid" && r.Status == 404 {
			n++
		}
	}
	t.Logf("record: %d of %d logged as invalid/404 (paths outside /v1/ never reach the handler)", n, len(paths))
	if n < 4 {
		t.Errorf("logged %d", n)
	}
}

// P2-FG-N02: other methods answer 405 and are logged with the model.
func TestQA_P2_FG_N02_Methods(t *testing.T) {
	fg, url := p2Fake(t, fakegemini.Options{})
	for _, m := range []string{"PUT", "DELETE", "GET"} {
		code, out, _ := p2Send(t, m, url+p2Path, nil, nil)
		if code != 405 || out["error"].(map[string]any)["status"] != "METHOD_NOT_ALLOWED" {
			t.Errorf("%s: %d %v", m, code, out)
		}
	}
	for _, r := range fg.Requests() {
		if r.Model != "text-m" || r.Status != 405 {
			t.Errorf("log %+v", r)
		}
	}
}

// P2-FG-N03: oversized, bad base64, empty last parts → 400; unknown fields → 200.
func TestQA_P2_FG_N03_BadBodies(t *testing.T) {
	if testing.Short() {
		t.Skip("33 MiB body")
	}
	_, url := p2Fake(t, fakegemini.Options{})
	big := append([]byte(`{"contents":[{"parts":[{"text":"`), bytes.Repeat([]byte("a"), 33<<20)...)
	big = append(big, []byte(`"}]}]}`)...)
	rows := map[string]struct {
		body []byte
		code int
	}{
		"33 MiB":         {big, 400},
		"not base64":     {[]byte(`{"contents":[{"parts":[{"inlineData":{"mimeType":"audio/webm","data":"%%%"}}]}]}`), 400},
		"last parts []":  {[]byte(`{"contents":[{"parts":[{"text":"a"}]},{"parts":[]}]}`), 400},
		"unknown fields": {[]byte(`{"contents":[{"parts":[{"text":"a"}]}],"safetySettings":[],"x":1}`), 200},
	}
	for name, r := range rows {
		if code, _, _ := p2Send(t, "POST", url+p2Path, r.body, nil); code != r.code {
			t.Errorf("%s: %d want %d", name, code, r.code)
		}
	}
}

func p2Lines(out map[string]any) []stt.Line {
	var tr struct {
		Lines []stt.Line `json:"lines"`
	}
	_ = json.Unmarshal([]byte(p2Text(out)), &tr)
	return tr.Lines
}

func p2ByHash(audio []byte) fixtures.Fixture {
	var speaking []fixtures.Fixture
	for _, f := range fixtures.All() {
		if len(f.Lines) > 0 {
			speaking = append(speaking, f)
		}
	}
	h := sha256.Sum256(audio)
	return speaking[int(h[0])%len(speaking)]
}

// P2-FG-N04: fixture choice by language hint, else by hash.
func TestQA_P2_FG_N04_PickFixture(t *testing.T) {
	_, url := p2Fake(t, fakegemini.Options{})
	audio := []byte("some real audio bytes")
	rows := map[string]fixtures.Fixture{"ta-IN": p2ByHash(audio), "hi-in": p2ByHash(audio)}
	for _, f := range fixtures.All() {
		if f.Language == "hi-IN" && len(f.Lines) > 0 {
			rows["hi-IN"] = f
			break
		}
	}
	if rows["hi-IN"].Name != "hi-credit-suresh" {
		t.Errorf("first hi-IN fixture %q", rows["hi-IN"].Name)
	}
	for hint, want := range rows {
		_, out, _ := p2Send(t, "POST", url+p2AudioPath, p2AudioBody(audio, "The shop's preferred language is "+hint+"."), nil)
		if !reflect.DeepEqual(p2Lines(out), want.Lines) {
			t.Errorf("hint %s: lines are not those of %s", hint, want.Name)
		}
	}
}

// P2-FG-N05: two audio parts: one fixture only (record which).
func TestQA_P2_FG_N05_TwoAudioParts(t *testing.T) {
	_, url := p2Fake(t, fakegemini.Options{})
	b, _ := json.Marshal(map[string]any{"contents": []any{map[string]any{"parts": []any{
		map[string]any{"inlineData": map[string]any{"mimeType": "audio/webm", "data": base64.StdEncoding.EncodeToString([]byte("FIXTURE:hi-credit-suresh"))}},
		map[string]any{"inlineData": map[string]any{"mimeType": "audio/webm", "data": base64.StdEncoding.EncodeToString([]byte("FIXTURE:bn-credit-ramesh"))}}}}}})
	_, out, _ := p2Send(t, "POST", url+p2AudioPath, b, nil)
	got := p2Lines(out)
	s, _ := fixtures.ByName("hi-credit-suresh")
	r, _ := fixtures.ByName("bn-credit-ramesh")
	switch {
	case reflect.DeepEqual(got, r.Lines):
		t.Log("record: the last audio part wins (bn-credit-ramesh)")
	case reflect.DeepEqual(got, s.Lines):
		t.Log("record: the first audio part wins (hi-credit-suresh)")
	default:
		t.Errorf("mixed lines: %v", got)
	}
}

// P2-FG-N06: request kind from the schema.
func TestQA_P2_FG_N06_KindFromSchema(t *testing.T) {
	fg, url := p2Fake(t, fakegemini.Options{})
	body := func(schema any) []byte {
		b, _ := json.Marshal(map[string]any{"contents": []any{map[string]any{"parts": []any{map[string]any{"text": "unknown transcript"}}}},
			"generationConfig": map[string]any{"responseSchema": schema}})
		return b
	}
	_, _, _ = p2Send(t, "POST", url+p2Path, body(map[string]any{"properties": map[string]any{"lines": map[string]any{}}}), nil)
	_, _, _ = p2Send(t, "POST", url+p2Path, body(map[string]any{"properties": "x"}), nil)
	_, out, _ := p2Send(t, "POST", url+p2Path, body(map[string]any{"properties": map[string]any{"khata": map[string]any{}}}), nil)
	var kinds []string
	for _, r := range fg.Requests() {
		kinds = append(kinds, r.Kind)
	}
	if strings.Join(kinds, ",") != "chat,chat,extract" || p2Text(out) != `{"khata":[],"demand":[],"feedback":[]}` {
		t.Errorf("kinds %v extract %q", kinds, p2Text(out))
	}
}

// P2-FG-N07: queued failures are served in order.
func TestQA_P2_FG_N07_QueueOrder(t *testing.T) {
	fg, url := p2Fake(t, fakegemini.Options{})
	_ = fg.Inject(fakegemini.Failure{Mode: "503", Count: 1})
	_ = fg.Inject(fakegemini.Failure{Mode: "400", Count: 1})
	a, _, _ := p2Send(t, "POST", url+p2Path, p2Body("x"), nil)
	b, _, _ := p2Send(t, "POST", url+p2Path, p2Body("x"), nil)
	if a != 503 || b != 400 {
		t.Errorf("%d %d", a, b)
	}
}

// P2-FG-N08: a failure for another model stays queued.
func TestQA_P2_FG_N08_ModelFilter(t *testing.T) {
	fg, url := p2Fake(t, fakegemini.Options{})
	_ = fg.Inject(fakegemini.Failure{Mode: "503", Count: 1, Model: "audio-m"})
	_ = fg.Inject(fakegemini.Failure{Mode: "400", Count: 1})
	if c, _, _ := p2Send(t, "POST", url+p2Path, p2Body("x"), nil); c != 400 {
		t.Errorf("text-m got %d", c)
	}
	if c, _, _ := p2Send(t, "POST", url+p2AudioPath, p2AudioBody([]byte("FIXTURE:no-speech"), "x"), nil); c != 503 {
		t.Errorf("audio entry not kept: %d", c)
	}
}

// P2-FG-N09: invalid_json through the real providers.
func TestQA_P2_FG_N09_InvalidJSONThroughProviders(t *testing.T) {
	fg, url := p2Fake(t, fakegemini.Options{})
	gc := gemini.New(config.Gemini{Project: "p", Location: "l", Endpoint: url, AudioModel: "audio-m", TextModel: "text-m", StaticToken: "t"},
		gemini.WithSleeper(func(context.Context, time.Duration) error { return nil }))
	p := filepath.Join(t.TempDir(), "a.webm")
	_ = os.WriteFile(p, []byte("FIXTURE:hi-credit-suresh"), 0o644)
	_ = fg.Inject(fakegemini.Failure{Mode: "invalid_json", Count: 1, Model: "audio-m"})
	if r, err := stt.New(gc).Transcribe(context.Background(), p, "audio/webm", "hi-IN"); err != nil || r.Text == "" || len(fg.Requests()) != 2 {
		t.Errorf("transcribe: %v calls %d", err, len(fg.Requests()))
	}
	_ = fg.Inject(fakegemini.Failure{Mode: "invalid_json", Count: 1, Model: "text-m"})
	if reply, _, err := llm.New(gc).Chat(context.Background(), "ctx", nil, "q"); err != nil || reply != "this is {not json" {
		t.Errorf("chat: %q %v", reply, err)
	}
}

// P2-FG-N10: delay mode answers normally after the delay (the only real wait, inside the fake).
func TestQA_P2_FG_N10_Delay(t *testing.T) {
	fg, url := p2Fake(t, fakegemini.Options{})
	_ = fg.Inject(fakegemini.Failure{Mode: "delay", Count: 1, DelayMS: 20})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "POST", url+p2Path, bytes.NewReader(p2Body("x")))
	start := time.Now()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 || time.Since(start) < 20*time.Millisecond || fg.Requests()[0].Status != 200 {
		t.Errorf("%d after %v log %v", resp.StatusCode, time.Since(start), fg.Requests())
	}
}

// P2-FG-N11: admin endpoint methods (record).
func TestQA_P2_FG_N11_AdminMethods(t *testing.T) {
	_, url := p2Fake(t, fakegemini.Options{})
	for _, r := range []struct{ m, p string }{{"POST", "/__admin/requests"}, {"GET", "/__admin/reset"}, {"GET", "/__admin/failures"}} {
		code, _, _ := p2Send(t, r.m, url+r.p, nil, nil)
		t.Logf("record: %s %s → %d", r.m, r.p, code)
	}
}

// P2-FG-N13: token rules: express needs a key; the project path needs the bearer.
func TestQA_P2_FG_N13_TokenRules(t *testing.T) {
	_, url := p2Fake(t, fakegemini.Options{RequireToken: "t"})
	express := "/v1/publishers/google/models/text-m:generateContent"
	rows := []struct {
		path string
		hdr  map[string]string
		code int
	}{
		{express, map[string]string{"x-goog-api-key": "k"}, 200},
		{express, nil, 401},
		{p2Path, map[string]string{"x-goog-api-key": "k"}, 401},
	}
	for _, r := range rows {
		if code, _, _ := p2Send(t, "POST", url+r.path, p2Body("x"), r.hdr); code != r.code {
			t.Errorf("%s %v: %d want %d", r.path, r.hdr, code, r.code)
		}
	}
}
