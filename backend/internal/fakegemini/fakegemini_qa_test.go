package fakegemini

// QA gate P1 (qa/p1/test-plan.md v2): fake Gemini routing, auth, failure injection, admin API.

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"voice-book-keeper/backend/internal/fixtures"
	"voice-book-keeper/backend/internal/gemini"
	"voice-book-keeper/backend/internal/stt"
)

// rawPost sends body to url with headers and returns the status.
func qaRawPost(t *testing.T, url, body string, hdr map[string]string) int {
	t.Helper()
	req, _ := http.NewRequest("POST", url, strings.NewReader(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

const qaText = `{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`

// P1-FG-D01: health and an empty request log are well-formed (requests is [] not null).
func TestQA_Fake_HealthAndEmptyLog(t *testing.T) {
	_, ts, _ := start(t, Options{})
	resp, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	var h map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&h)
	resp.Body.Close()
	if resp.StatusCode != 200 || h["status"] != "ok" || h["fake"] != true || len(h) != 2 {
		t.Fatalf("healthz = %d %v", resp.StatusCode, h)
	}
	resp, _ = http.Get(ts.URL + "/__admin/requests")
	var raw map[string]json.RawMessage
	_ = json.NewDecoder(resp.Body).Decode(&raw)
	resp.Body.Close()
	if string(raw["requests"]) != "[]" {
		t.Fatalf("requests = %s, want []", raw["requests"])
	}
}

// P1-FG-N03: token check. Wrong-case scheme, double space, and ?key on the project path are
// rejected; express mode needs a non-empty key (header or query); any non-empty key is
// accepted (decision 3).
func TestQA_Fake_TokenRules(t *testing.T) {
	_, ts, _ := start(t, Options{RequireToken: "s"})
	proj := ts.URL + projectPath + "m:generateContent"
	expr := ts.URL + "/v1/publishers/google/models/m:generateContent"
	cases := []struct {
		name, url string
		hdr       map[string]string
		want      int
	}{
		{"lower-case bearer", proj, map[string]string{"Authorization": "bearer s"}, 401},
		{"double space", proj, map[string]string{"Authorization": "Bearer  s"}, 401},
		{"project path with ?key and no header", proj + "?key=s", nil, 401},
		{"project path right token", proj, map[string]string{"Authorization": "Bearer s"}, 200},
		{"express empty key", expr + "?key=", nil, 401},
		{"express no key", expr, nil, 401},
		{"express any query key", expr + "?key=anything", nil, 200},
		{"express header key", expr, map[string]string{"x-goog-api-key": "anything"}, 200},
	}
	for _, tc := range cases {
		if got := qaRawPost(t, tc.url, qaText, tc.hdr); got != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, got, tc.want)
		}
	}
}

// P1-FG-N06: a request rejected by auth does not use up a queued failure.
func TestQA_Fake_AuthFailureDoesNotConsumeInjection(t *testing.T) {
	fs, ts, _ := start(t, Options{RequireToken: "s"})
	url := ts.URL + projectPath + "m:generateContent"
	_ = fs.Inject(Failure{Mode: Mode503, Count: 1})
	if c := qaRawPost(t, url, qaText, nil); c != 401 {
		t.Fatalf("no token: %d", c)
	}
	if c := qaRawPost(t, url, qaText, map[string]string{"Authorization": "Bearer s"}); c != 503 {
		t.Fatalf("queued 503 was consumed by the 401 request: got %d", c)
	}
}

// P1-FG-N08: marker parsing. Trimmed name selects; lower-case prefix is not a marker; empty
// or path-like names behave like silence, never like a random conversation.
func TestQA_Fake_MarkerParsing(t *testing.T) {
	if f := pickFixture([]byte("FIXTURE: hi-credit-suresh \n"), ""); f.Name != "hi-credit-suresh" {
		t.Errorf("spaces around name -> %s", f.Name)
	}
	if f := pickFixture([]byte("fixture:hi-credit-suresh"), ""); len(f.Lines) == 0 {
		t.Errorf("lower-case prefix must use the hash path (a speaking fixture), got %s", f.Name)
	}
	for _, m := range []string{"FIXTURE:", "FIXTURE:../no-speech", "FIXTURE:hi-credit-suresh/../x"} {
		if f := pickFixture([]byte(m), ""); f.Name != "no-speech" {
			t.Errorf("%q -> %s, want no-speech", m, f.Name)
		}
	}
}

// P1-FG-N13 (slow, ~10 s): 429 twice on the audio model is retried by the real client and then
// succeeds; a text-model call in the same test is not affected by the audio-only failure.
func TestQA_Fake_429RetriedThenSucceedsOnlyForTargetModel(t *testing.T) {
	t.Parallel()
	fs, _, c := start(t, Options{})
	_ = fs.Inject(Failure{Mode: Mode429, Count: 2, Model: "audio-m"})
	if _, err := c.Generate(context.Background(), "text-m", gemini.Request{Contents: []gemini.Content{{Role: "user", Parts: []gemini.Part{{Text: "x"}}}}}); err != nil {
		t.Fatalf("text model affected: %v", err)
	}
	f, _ := fixtures.ByName("hi-credit-suresh")
	res, err := stt.Gemini{C: c}.Transcribe(context.Background(), writeTemp(t, f.AudioMarker()), "audio/webm", "")
	if err != nil || res.Text != f.Transcript() {
		t.Fatalf("transcribe after 2x429: %v %q", err, res.Text)
	}
	var audio []int
	for _, r := range fs.Requests() {
		if r.Model == "audio-m" {
			audio = append(audio, r.Status)
		}
	}
	if len(audio) != 3 || audio[0] != 429 || audio[1] != 429 || audio[2] != 200 {
		t.Fatalf("audio-model log statuses = %v, want [429 429 200]", audio)
	}
}

// P1-FG-N14: 500 is not retried, so with count 2 one failure stays queued and hits the next
// request (documents the leftover-failure trap for QA scripts).
func TestQA_Fake_LeftoverFailureHitsNextRequest(t *testing.T) {
	fs, ts, c := start(t, Options{})
	_ = fs.Inject(Failure{Mode: Mode500, Count: 2})
	if _, err := c.Generate(context.Background(), "m", gemini.Request{Contents: []gemini.Content{{Role: "user", Parts: []gemini.Part{{Text: "x"}}}}}); err == nil {
		t.Fatal("want 500 error")
	}
	if n := len(fs.Requests()); n != 1 {
		t.Fatalf("calls = %d, want 1 (500 not retried)", n)
	}
	if code := qaRawPost(t, ts.URL+projectPath+"m:generateContent", qaText, nil); code != 500 {
		t.Fatalf("leftover failure not applied: %d", code)
	}
}

// P1-FG-N19: admin failures endpoint validation at the HTTP level.
func TestQA_Fake_AdminFailuresValidation(t *testing.T) {
	_, ts, _ := start(t, Options{})
	url := ts.URL + "/__admin/failures"
	if resp, _ := http.Get(url); resp.StatusCode != 405 {
		t.Errorf("GET: %d, want 405", resp.StatusCode)
	}
	big := `{"mode":"503","count":1,"pad":"` + strings.Repeat("x", 70000) + `"}`
	for name, body := range map[string]string{
		"not json":         `{oops`,
		"count 0":          `{"mode":"503"}`,
		"delay no delayMs": `{"mode":"delay","count":1}`,
		"delay negative":   `{"mode":"delay","count":1,"delayMs":-5}`,
		"unknown mode":     `{"mode":"teapot","count":1}`,
		"over 64 KiB":      big,
	} {
		req, _ := http.NewRequest("POST", url, bytes.NewReader([]byte(body)))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		resp.Body.Close()
		e, _ := out["error"].(map[string]any)
		if resp.StatusCode != 400 || e == nil || e["status"] != "INVALID_ARGUMENT" {
			t.Errorf("%s: %d %v, want 400 Google error shape", name, resp.StatusCode, out)
		}
	}
	if c := qaRawPost(t, url, `{"mode":"503","count":1,"extra":1}`, nil); c != 200 {
		t.Errorf("unknown extra field must be ignored: %d", c)
	}
}

// P1-FG-N21: reset clears a queued failure that never matched, and the log.
func TestQA_Fake_ResetClearsUnmatchedFailure(t *testing.T) {
	fs, ts, _ := start(t, Options{})
	_ = fs.Inject(Failure{Mode: Mode503, Count: 1, Model: "never"})
	_ = qaRawPost(t, ts.URL+projectPath+"m:generateContent", qaText, nil)
	if c := qaRawPost(t, ts.URL+"/__admin/reset", `{}`, nil); c != 200 {
		t.Fatalf("reset: %d", c)
	}
	if n := len(fs.Requests()); n != 0 {
		t.Fatalf("log not cleared: %d", n)
	}
	if c := qaRawPost(t, ts.URL+projectPath+"never:generateContent", qaText, nil); c != 200 {
		t.Fatalf("failure for model 'never' survived reset: %d", c)
	}
}

// P1-FG-N23: chat answers are always labelled as fake (never usable as a model answer).
func TestQA_Fake_ChatAlwaysLabelled(t *testing.T) {
	_, _, c := start(t, Options{})
	for name, r := range map[string]gemini.Request{
		"bengali":   {System: "দোকানের তথ্য\nলাইন", Contents: []gemini.Content{{Role: "user", Parts: []gemini.Part{{Text: "কে টাকা বাকি রেখেছে?"}}}}},
		"english":   {System: "shop data", Contents: []gemini.Content{{Role: "user", Parts: []gemini.Part{{Text: "Who owes me money?"}}}}},
		"no system": {Contents: []gemini.Content{{Role: "user", Parts: []gemini.Part{{Text: "hello"}}}}},
	} {
		out, err := c.Generate(context.Background(), "text-m", r)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !strings.HasPrefix(out, "[fake-gemini]") || !strings.Contains(out, "not a model answer") {
			t.Errorf("%s: unlabelled chat answer %q", name, out)
		}
	}
}
