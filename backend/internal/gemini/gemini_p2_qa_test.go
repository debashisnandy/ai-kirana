package gemini_test

// QA gate P2 (qa/p2/test-plan.md v2, cases P2-GEM-*): the Gemini client with a scripted Doer and
// a recording Sleeper. No network, no real waits.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"

	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/gemini"
)

// p2Ans is one scripted answer: an HTTP response or a transport error.
type p2Ans struct {
	code int
	body string
	hdr  map[string]string
	err  error
	rdr  func() io.Reader // streaming body (overrides body)
}

// p2Doer answers from a script (the last answer repeats), records requests and honours ctx.
type p2Doer struct {
	mu     sync.Mutex
	script []p2Ans
	reqs   []*http.Request
	bodies [][]byte
}

func (d *p2Doer) Do(r *http.Request) (*http.Response, error) {
	var b []byte
	if r.Body != nil {
		b, _ = io.ReadAll(r.Body)
	}
	d.mu.Lock()
	d.reqs = append(d.reqs, r)
	d.bodies = append(d.bodies, b)
	i := len(d.reqs) - 1
	if i >= len(d.script) {
		i = len(d.script) - 1
	}
	a := d.script[i]
	d.mu.Unlock()
	if err := r.Context().Err(); err != nil {
		return nil, &url.Error{Op: "Post", URL: r.URL.String(), Err: err}
	}
	if a.err != nil {
		return nil, &url.Error{Op: "Post", URL: r.URL.String(), Err: a.err}
	}
	h := http.Header{}
	for k, v := range a.hdr {
		h[http.CanonicalHeaderKey(k)] = []string{v}
	}
	var body io.Reader = strings.NewReader(a.body)
	if a.rdr != nil {
		body = a.rdr()
	}
	return &http.Response{StatusCode: a.code, Header: h, Body: io.NopCloser(body), Request: r}, nil
}

func (d *p2Doer) calls() int { d.mu.Lock(); defer d.mu.Unlock(); return len(d.reqs) }

// p2Sleeps records waits and returns at once (no real sleep).
type p2Sleeps struct {
	mu sync.Mutex
	d  []time.Duration
}

func (s *p2Sleeps) sleep(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	s.d = append(s.d, d)
	s.mu.Unlock()
	return nil
}
func (s *p2Sleeps) waits() []time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]time.Duration(nil), s.d...)
}

func p2Text(text string) p2Ans {
	b, _ := json.Marshal(map[string]any{"candidates": []any{map[string]any{"content": map[string]any{"parts": []any{map[string]any{"text": text}}}, "finishReason": "STOP"}}})
	return p2Ans{code: 200, body: string(b)}
}

var p2OK = p2Text("ok")

func p2Cfg() config.Gemini {
	return config.Gemini{Project: "p", Location: "asia-south1", Endpoint: "http://model.test", AudioModel: "audio-m", TextModel: "text-m", StaticToken: "tok"}
}

func p2Client(cfg config.Gemini, d *p2Doer, s *p2Sleeps, opts ...gemini.Option) *gemini.Client {
	return gemini.New(cfg, append([]gemini.Option{gemini.WithHTTP(d), gemini.WithSleeper(s.sleep)}, opts...)...)
}

var p2Req = gemini.Request{Contents: []gemini.Content{{Role: "user", Parts: []gemini.Part{{Text: "hi"}}}}}

// p2Gen runs Generate with a 5 s watchdog (the assertion is the sleeper, not the clock).
func p2Gen(t *testing.T, c *gemini.Client, ctx context.Context, r gemini.Request) (string, error) {
	t.Helper()
	type res struct {
		s   string
		err error
	}
	ch := make(chan res, 1)
	go func() { s, err := c.Generate(ctx, "text-m", r); ch <- res{s, err} }()
	select {
	case r := <-ch:
		return r.s, r.err
	case <-time.After(5 * time.Second):
		t.Fatal("watchdog: Generate did not return within 5 s")
		return "", nil
	}
}

// P2-GEM-D01: request body shape — optional keys only when set, temperature always, audio round-trips.
func TestQA_P2_GEM_D01_RequestBodyShape(t *testing.T) {
	d, s := &p2Doer{script: []p2Ans{p2OK}}, &p2Sleeps{}
	c := p2Client(p2Cfg(), d, s)
	if _, err := p2Gen(t, c, context.Background(), gemini.Request{Contents: p2Req.Contents, Temp: 0}); err != nil {
		t.Fatal(err)
	}
	audio := make([]byte, 256)
	for i := range audio {
		audio[i] = byte(i)
	}
	schema := map[string]any{"type": "OBJECT"}
	if _, err := p2Gen(t, c, context.Background(), gemini.Request{System: "S", Schema: schema, Contents: []gemini.Content{{Role: "user", Parts: []gemini.Part{{InlineData: &gemini.InlineData{MimeType: "audio/webm", Data: audio}}}}}}); err != nil {
		t.Fatal(err)
	}
	var a, b map[string]any
	_ = json.Unmarshal(d.bodies[0], &a)
	_ = json.Unmarshal(d.bodies[1], &b)
	gc := a["generationConfig"].(map[string]any)
	if _, ok := a["systemInstruction"]; ok {
		t.Error("(a) systemInstruction sent without System")
	}
	if _, ok := gc["responseMimeType"]; ok {
		t.Error("(a) responseMimeType sent without schema")
	}
	if _, ok := gc["responseSchema"]; ok {
		t.Error("(a) responseSchema sent without schema")
	}
	if v, ok := gc["temperature"]; !ok || v.(float64) != 0 {
		t.Errorf("(a) temperature must be present and 0: %v", gc)
	}
	gb := b["generationConfig"].(map[string]any)
	if b["systemInstruction"] == nil || gb["responseMimeType"] != "application/json" || gb["responseSchema"] == nil {
		t.Errorf("(b) system/schema missing: %s", d.bodies[1])
	}
	data := b["contents"].([]any)[0].(map[string]any)["parts"].([]any)[0].(map[string]any)["inlineData"].(map[string]any)["data"].(string)
	got, err := base64.StdEncoding.DecodeString(data)
	if err != nil || !bytes.Equal(got, audio) {
		t.Errorf("(c) inlineData does not round-trip: %v", err)
	}
}

// P2-GEM-D02: the text of all parts of the FIRST candidate is joined; accepted finish reasons.
func TestQA_P2_GEM_D02_FirstCandidatePartsJoined(t *testing.T) {
	for _, fr := range []string{"", "STOP", "FINISH_REASON_UNSPECIFIED"} {
		body, _ := json.Marshal(map[string]any{"candidates": []any{
			map[string]any{"content": map[string]any{"parts": []any{map[string]any{"text": "ab"}, map[string]any{"text": "c"}}}, "finishReason": fr},
			map[string]any{"content": map[string]any{"parts": []any{map[string]any{"text": "zzz"}}}},
		}})
		d, s := &p2Doer{script: []p2Ans{{code: 200, body: string(body)}}}, &p2Sleeps{}
		got, err := p2Gen(t, p2Client(p2Cfg(), d, s), context.Background(), p2Req)
		if err != nil || got != "abc" {
			t.Errorf("finishReason %q: got %q, %v; want \"abc\"", fr, got, err)
		}
	}
}

// P2-GEM-D03: express mode sends the key only in x-goog-api-key, never in the URL (D-8).
func TestQA_P2_GEM_D03_ExpressKeyOnlyInHeader(t *testing.T) {
	key := "k&x=1#frag ?"
	cfg := config.Gemini{Location: "asia-south1", Endpoint: "http://model.test", TextModel: "text-m", APIKey: key}
	d, s := &p2Doer{script: []p2Ans{p2OK}}, &p2Sleeps{}
	if _, err := p2Gen(t, p2Client(cfg, d, s), context.Background(), p2Req); err != nil {
		t.Fatal(err)
	}
	r := d.reqs[0]
	if r.Header.Get("x-goog-api-key") != key {
		t.Errorf("x-goog-api-key = %q", r.Header.Get("x-goog-api-key"))
	}
	if r.URL.RawQuery != "" || strings.Contains(r.URL.String(), "key") {
		t.Errorf("key or query in URL: %s", r.URL)
	}
	if r.Header.Get("Authorization") != "" || r.Header.Get("x-goog-user-project") != "" {
		t.Errorf("express mode sent project auth headers: %v", r.Header)
	}
	if r.URL.Path != "/v1/publishers/google/models/text-m:generateContent" {
		t.Errorf("path %s", r.URL.Path)
	}
}

// P2-GEM-D04: the regional (ADR-002) and global hosts when no endpoint override is set.
func TestQA_P2_GEM_D04_RegionalAndGlobalHosts(t *testing.T) {
	for loc, host := range map[string]string{"asia-south1": "asia-south1-aiplatform.googleapis.com", "global": "aiplatform.googleapis.com"} {
		cfg := config.Gemini{Project: "my-proj", Location: loc, TextModel: "text-m", StaticToken: "t"}
		d, s := &p2Doer{script: []p2Ans{p2OK}}, &p2Sleeps{}
		if _, err := p2Gen(t, p2Client(cfg, d, s), context.Background(), p2Req); err != nil {
			t.Fatal(err)
		}
		u := d.reqs[0].URL
		want := "/v1/projects/my-proj/locations/" + loc + "/publishers/google/models/text-m:generateContent"
		if u.Scheme != "https" || u.Host != host || u.Path != want {
			t.Errorf("%s: got %s, want https://%s%s", loc, u, host, want)
		}
	}
}

// P2-GEM-N01: 429 twice then success — 3 calls, waits 2 s and 8 s (no real wait).
func TestQA_P2_GEM_N01_RetryTwiceThenSuccess(t *testing.T) {
	d, s := &p2Doer{script: []p2Ans{{code: 429}, {code: 429}, p2OK}}, &p2Sleeps{}
	got, err := p2Gen(t, p2Client(p2Cfg(), d, s), context.Background(), p2Req)
	if err != nil || got != "ok" {
		t.Fatalf("got %q %v", got, err)
	}
	if d.calls() != 3 || fmt.Sprint(s.waits()) != "[2s 8s]" {
		t.Errorf("calls=%d waits=%v, want 3 and [2s 8s]", d.calls(), s.waits())
	}
}

// P2-GEM-N02: 503 three times exhausts the retries; no 4th call.
func TestQA_P2_GEM_N02_ExhaustsAfterThreeCalls(t *testing.T) {
	d, s := &p2Doer{script: []p2Ans{{code: 503}, {code: 503}, {code: 503}, p2OK}}, &p2Sleeps{}
	_, err := p2Gen(t, p2Client(p2Cfg(), d, s), context.Background(), p2Req)
	var se *gemini.StatusError
	if !errors.As(err, &se) || se.Code != 503 || !gemini.IsTemporary(err) {
		t.Fatalf("err %v", err)
	}
	if d.calls() != 3 || len(s.waits()) != 2 {
		t.Errorf("calls=%d waits=%v", d.calls(), s.waits())
	}
}

// P2-GEM-N03: only 429/503 are retried; 500/502/504 and 4xx are permanent (D-12, Q-12).
func TestQA_P2_GEM_N03_OtherStatusesNotRetried(t *testing.T) {
	for _, code := range []int{400, 401, 403, 404, 409, 500, 501, 502, 504} {
		d, s := &p2Doer{script: []p2Ans{{code: code, body: "x"}, p2OK}}, &p2Sleeps{}
		_, err := p2Gen(t, p2Client(p2Cfg(), d, s), context.Background(), p2Req)
		var se *gemini.StatusError
		if !errors.As(err, &se) || se.Code != code || gemini.IsTemporary(err) || d.calls() != 1 {
			t.Errorf("%d: err=%v calls=%d", code, err, d.calls())
		}
	}
	for code, want := range map[int]bool{400: false, 401: false, 429: true, 500: false, 503: true, 504: false} {
		if (&gemini.StatusError{Code: code}).Temporary() != want {
			t.Errorf("Temporary(%d) != %v", code, want)
		}
	}
}

// P2-GEM-N04: Retry-After honoured (seconds or HTTP-date), capped at 30 s, never < 0 (D-9, D-31).
func TestQA_P2_GEM_N04_RetryAfter(t *testing.T) {
	cases := []struct {
		v        string
		min, max time.Duration
	}{
		{"1", time.Second, time.Second},
		{"  3 ", 3 * time.Second, 3 * time.Second},
		{"0", 2 * time.Second, 2 * time.Second},
		{"-5", 2 * time.Second, 2 * time.Second},
		{"abc", 2 * time.Second, 2 * time.Second},
		{"120", 30 * time.Second, 30 * time.Second},
		{time.Now().Add(20 * time.Second).UTC().Format(http.TimeFormat), 15 * time.Second, 20 * time.Second},
		{time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat), 2 * time.Second, 2 * time.Second},
		{"99999999999", 30 * time.Second, 30 * time.Second},
		{"18446744074", 30 * time.Second, 30 * time.Second}, // D-31: overflow
	}
	for _, tc := range cases {
		d, s := &p2Doer{script: []p2Ans{{code: 429, hdr: map[string]string{"Retry-After": tc.v}}, p2OK}}, &p2Sleeps{}
		if _, err := p2Gen(t, p2Client(p2Cfg(), d, s), context.Background(), p2Req); err != nil {
			t.Fatalf("%q: %v", tc.v, err)
		}
		w := s.waits()
		if len(w) != 1 || w[0] < tc.min || w[0] > tc.max {
			t.Errorf("[D-31] Retry-After %q: wait %v, want in [%v, %v]", tc.v, w, tc.min, tc.max)
		}
	}
	// The second wait uses the second answer's header.
	d, s := &p2Doer{script: []p2Ans{{code: 429, hdr: map[string]string{"Retry-After": "1"}}, {code: 503, hdr: map[string]string{"Retry-After": "4"}}, p2OK}}, &p2Sleeps{}
	if _, err := p2Gen(t, p2Client(p2Cfg(), d, s), context.Background(), p2Req); err != nil || fmt.Sprint(s.waits()) != "[1s 4s]" {
		t.Errorf("per-answer Retry-After: waits %v err %v", s.waits(), err)
	}
	// Retry-After on a 500 causes no retry.
	d, s = &p2Doer{script: []p2Ans{{code: 500, hdr: map[string]string{"Retry-After": "1"}}, p2OK}}, &p2Sleeps{}
	if _, err := p2Gen(t, p2Client(p2Cfg(), d, s), context.Background(), p2Req); err == nil || d.calls() != 1 || len(s.waits()) != 0 {
		t.Errorf("500 with Retry-After: calls %d waits %v", d.calls(), s.waits())
	}
}

// P2-GEM-N05: a done context stops at once with ctx.Err() and no further call.
func TestQA_P2_GEM_N05_ContextStopsRetries(t *testing.T) {
	// (a) cancelled during the wait
	ctx, cancel := context.WithCancel(context.Background())
	d := &p2Doer{script: []p2Ans{{code: 429}, p2OK}}
	c := gemini.New(p2Cfg(), gemini.WithHTTP(d), gemini.WithSleeper(func(ctx context.Context, _ time.Duration) error { cancel(); return ctx.Err() }))
	_, err := p2Gen(t, c, ctx, p2Req)
	if !errors.Is(err, context.Canceled) || d.calls() != 1 {
		t.Errorf("(a) err=%v calls=%d", err, d.calls())
	}
	// (b) cancelled before the call
	ctx, cancel = context.WithCancel(context.Background())
	cancel()
	d, s := &p2Doer{script: []p2Ans{p2OK}}, &p2Sleeps{}
	_, err = p2Gen(t, p2Client(p2Cfg(), d, s), ctx, p2Req)
	if !errors.Is(err, context.Canceled) || d.calls() > 1 {
		t.Errorf("(b) err=%v calls=%d", err, d.calls())
	}
	// (c) deadline already passed: DeadlineExceeded, not a TransportError, no retry
	ctx, cancel = context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	d, s = &p2Doer{script: []p2Ans{p2OK}}, &p2Sleeps{}
	_, err = p2Gen(t, p2Client(p2Cfg(), d, s), ctx, p2Req)
	var te *gemini.TransportError
	if !errors.Is(err, context.DeadlineExceeded) || errors.As(err, &te) || d.calls() > 1 || len(s.waits()) != 0 {
		t.Errorf("(c) err=%v calls=%d waits=%v", err, d.calls(), s.waits())
	}
}

// P2-GEM-N06: transport errors are temporary, retried, and never show the URL or key (D-8/D-9).
func TestQA_P2_GEM_N06_TransportErrors(t *testing.T) {
	cfg := config.Gemini{Location: "asia-south1", Endpoint: "http://model.test", TextModel: "text-m", APIKey: "sekret-key"}
	refused := p2Ans{err: syscall.ECONNREFUSED}
	d, s := &p2Doer{script: []p2Ans{refused}}, &p2Sleeps{}
	_, err := p2Gen(t, p2Client(cfg, d, s), context.Background(), p2Req)
	var te *gemini.TransportError
	if !errors.As(err, &te) || !gemini.IsTemporary(err) || d.calls() != 3 {
		t.Fatalf("(a) err=%v calls=%d", err, d.calls())
	}
	for _, bad := range []string{"http", "sekret-key", "503", "model.test"} {
		if strings.Contains(err.Error(), bad) {
			t.Errorf("(a) error text contains %q: %v", bad, err)
		}
	}
	d, s = &p2Doer{script: []p2Ans{refused, refused, p2OK}}, &p2Sleeps{}
	if got, err := p2Gen(t, p2Client(cfg, d, s), context.Background(), p2Req); err != nil || got != "ok" || d.calls() != 3 {
		t.Errorf("(b) got %q err %v calls %d", got, err, d.calls())
	}
}

type p2BrokenReader struct{ n int }

func (r *p2BrokenReader) Read(p []byte) (int, error) {
	if r.n > 0 {
		r.n = 0
		return copy(p, `{"candidates":[`), nil
	}
	return 0, errors.New("connection reset by peer")
}

// P2-GEM-N07: a body that fails half way is a temporary transport error and is retried.
func TestQA_P2_GEM_N07_BodyReadFailureRetried(t *testing.T) {
	broken := p2Ans{code: 200, rdr: func() io.Reader { return &p2BrokenReader{n: 1} }}
	d, s := &p2Doer{script: []p2Ans{broken, p2OK}}, &p2Sleeps{}
	got, err := p2Gen(t, p2Client(p2Cfg(), d, s), context.Background(), p2Req)
	if err != nil || got != "ok" || d.calls() != 2 {
		t.Errorf("got %q err %v calls %d", got, err, d.calls())
	}
	d, s = &p2Doer{script: []p2Ans{broken}}, &p2Sleeps{}
	_, err = p2Gen(t, p2Client(p2Cfg(), d, s), context.Background(), p2Req)
	var te *gemini.TransportError
	if !errors.As(err, &te) || d.calls() != 3 {
		t.Errorf("3 broken bodies: err %v calls %d", err, d.calls())
	}
}

// P2-GEM-N08: decode, empty, blocked and truncated answers are permanent and classified (D-10).
func TestQA_P2_GEM_N08_AnswerClassification(t *testing.T) {
	cand := func(fr string, parts ...string) string {
		ps := []any{}
		for _, p := range parts {
			ps = append(ps, map[string]any{"text": p})
		}
		b, _ := json.Marshal(map[string]any{"candidates": []any{map[string]any{"content": map[string]any{"parts": ps}, "finishReason": fr}}})
		return string(b)
	}
	type want int
	const (
		wDecode want = iota
		wEmpty
		wBlocked
		wTrunc
	)
	rows := []struct {
		name, body string
		w          want
	}{
		{"not json", "not json", wDecode},
		{"no candidates", `{"candidates":[]}`, wEmpty},
		{"whitespace text", cand("STOP", "  \n"), wEmpty},
		{"parts missing", `{"candidates":[{"content":{}}]}`, wEmpty},
		{"content null", `{"candidates":[{"content":null}]}`, wEmpty},
		{"prompt blocked", `{"promptFeedback":{"blockReason":"SAFETY"}}`, wBlocked},
		{"max tokens", cand("MAX_TOKENS", `{"a":`), wTrunc},
		{"safety", cand("SAFETY", "x"), wBlocked},
		{"recitation", cand("RECITATION", "x"), wBlocked},
		{"other", cand("OTHER", "x"), wBlocked},
		{"new reason", cand("NEW_REASON", "x"), wBlocked},
	}
	for _, r := range rows {
		d, s := &p2Doer{script: []p2Ans{{code: 200, body: r.body}, p2OK}}, &p2Sleeps{}
		_, err := p2Gen(t, p2Client(p2Cfg(), d, s), context.Background(), p2Req)
		var se *gemini.StatusError
		ok := err != nil && d.calls() == 1
		switch r.w {
		case wDecode:
			ok = ok && !errors.Is(err, gemini.ErrEmpty) && !errors.As(err, &se)
		case wEmpty:
			ok = ok && errors.Is(err, gemini.ErrEmpty) && !errors.Is(err, gemini.ErrBlocked)
		case wBlocked:
			ok = ok && errors.Is(err, gemini.ErrBlocked) && errors.Is(err, gemini.ErrEmpty)
		case wTrunc:
			ok = ok && errors.Is(err, gemini.ErrTruncated) && !errors.Is(err, gemini.ErrEmpty)
		}
		if !ok {
			t.Errorf("%s: err=%v calls=%d", r.name, err, d.calls())
		}
	}
}

// P2-GEM-N09: redirect-class statuses are permanent StatusErrors (the Doer does not follow).
func TestQA_P2_GEM_N09_RedirectStatusesPermanent(t *testing.T) {
	for _, code := range []int{302, 304} {
		d, s := &p2Doer{script: []p2Ans{{code: code}, p2OK}}, &p2Sleeps{}
		_, err := p2Gen(t, p2Client(p2Cfg(), d, s), context.Background(), p2Req)
		var se *gemini.StatusError
		if !errors.As(err, &se) || se.Code != code || d.calls() != 1 {
			t.Errorf("%d: err %v calls %d", code, err, d.calls())
		}
	}
}

// P2-GEM-N10: error bodies are cut to 500 bytes on a rune boundary.
func TestQA_P2_GEM_N10_ErrorBodyRuneSafe(t *testing.T) {
	bn := strings.Repeat("টাকা খাতায় ", 80) // ~2 KB
	mixed := strings.Repeat("a", 499) + "ক"
	for _, body := range []string{bn, mixed} {
		d, s := &p2Doer{script: []p2Ans{{code: 500, body: body}}}, &p2Sleeps{}
		_, err := p2Gen(t, p2Client(p2Cfg(), d, s), context.Background(), p2Req)
		var se *gemini.StatusError
		if !errors.As(err, &se) || len(se.Body) > 500 || !utf8.ValidString(se.Body) || !strings.HasPrefix(body, se.Body) {
			t.Errorf("body len %d valid %v", len(se.Body), utf8.ValidString(se.Body))
		}
	}
	d, s := &p2Doer{script: []p2Ans{{code: 500, body: mixed}}}, &p2Sleeps{}
	_, err := p2Gen(t, p2Client(p2Cfg(), d, s), context.Background(), p2Req)
	var se *gemini.StatusError
	if errors.As(err, &se) && se.Body != strings.Repeat("a", 499) {
		t.Errorf("ASCII+ক row: body len %d", len(se.Body))
	}
}

// P2-GEM-N11: secrets never appear in error texts (D-8).
func TestQA_P2_GEM_N11_NoSecretsInErrors(t *testing.T) {
	proj := p2Cfg()
	proj.StaticToken = "sekret-tok"
	expr := config.Gemini{Location: "asia-south1", Endpoint: "http://model.test", TextModel: "text-m", APIKey: "sekret-key"}
	scripts := map[string][]p2Ans{
		"400":       {{code: 400, body: "bad request"}},
		"503x3":     {{code: 503, body: "unavailable"}},
		"transport": {{err: errors.New("dial tcp: refused")}},
		"decode":    {{code: 200, body: "not json"}},
	}
	for _, cfg := range []config.Gemini{proj, expr} {
		for name, sc := range scripts {
			d, s := &p2Doer{script: sc}, &p2Sleeps{}
			_, err := p2Gen(t, p2Client(cfg, d, s), context.Background(), p2Req)
			if err == nil {
				t.Fatalf("%s: no error", name)
			}
			for _, bad := range []string{"sekret", "Bearer"} {
				if strings.Contains(err.Error(), bad) {
					t.Errorf("%s: error contains %q: %v", name, bad, err)
				}
			}
		}
	}
}

// p2CountTok counts token fetches; fails when err is set.
type p2CountTok struct {
	mu  sync.Mutex
	n   int
	err error
	tok string
}

func (c *p2CountTok) Token(context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.n++
	if c.err != nil {
		return "", c.err
	}
	if c.tok != "" {
		return c.tok, nil
	}
	return fmt.Sprintf("tok-%d", c.n), nil
}
func (c *p2CountTok) count() int { c.mu.Lock(); defer c.mu.Unlock(); return c.n }

// P2-GEM-N12: a token failure is permanent in-process (Q-13): 1 fetch, no HTTP, no wait.
func TestQA_P2_GEM_N12_TokenFailure(t *testing.T) {
	ts := &p2CountTok{err: errors.New("meta down")}
	d, s := &p2Doer{script: []p2Ans{p2OK}}, &p2Sleeps{}
	_, err := p2Gen(t, p2Client(p2Cfg(), d, s, gemini.WithTokenSource(ts)), context.Background(), p2Req)
	if err == nil || gemini.IsTemporary(err) || ts.count() != 1 || d.calls() != 0 || len(s.waits()) != 0 {
		t.Errorf("(a) err=%v temporary=%v fetches=%d http=%d waits=%v", err, gemini.IsTemporary(err), ts.count(), d.calls(), s.waits())
	}
	ts = &p2CountTok{}
	d, s = &p2Doer{script: []p2Ans{{code: 429}, p2OK}}, &p2Sleeps{}
	if _, err := p2Gen(t, p2Client(p2Cfg(), d, s, gemini.WithTokenSource(ts)), context.Background(), p2Req); err != nil || ts.count() != 2 {
		t.Errorf("(b) err=%v fetches=%d (want one per attempt)", err, ts.count())
	}
	if d.reqs[1].Header.Get("Authorization") != "Bearer tok-2" {
		t.Errorf("(b) second attempt token %q", d.reqs[1].Header.Get("Authorization"))
	}
}

// P2-GEM-N13: one client is safe for 64 concurrent calls; the cached token is fetched once.
func TestQA_P2_GEM_N13_ConcurrentGenerate(t *testing.T) {
	ts := &p2CountTok{}
	cached := gemini.NewCachedTokenSource(ts, time.Now)
	d, s := &p2Doer{script: []p2Ans{p2OK}}, &p2Sleeps{}
	c := p2Client(p2Cfg(), d, s, gemini.WithTokenSource(cached))
	var wg sync.WaitGroup
	errs := make(chan error, 64)
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.Generate(context.Background(), "text-m", p2Req); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if d.calls() != 64 || ts.count() != 1 {
		t.Errorf("http=%d fetches=%d", d.calls(), ts.count())
	}
}

type p2Repeat string

func (r p2Repeat) Read(p []byte) (int, error) {
	return copy(p, r), nil
}

// P2-GEM-N14: an oversized 200 body (64 MiB + 1) is a permanent decode error, no panic.
func TestQA_P2_GEM_N14_OversizedBody(t *testing.T) {
	if testing.Short() {
		t.Skip("large body")
	}
	prefix := `{"candidates":[{"content":{"parts":[{"text":"`
	// Copy a reusable block so the race detector can check a range at a time.
	block := p2Repeat(strings.Repeat("a", 32<<10))
	big := p2Ans{code: 200, rdr: func() io.Reader {
		return io.MultiReader(
			strings.NewReader(prefix),
			io.LimitReader(block, int64(64<<20+1-len(prefix))),
			strings.NewReader(`"}]}}]}`),
		)
	}}
	d, s := &p2Doer{script: []p2Ans{big, p2OK}}, &p2Sleeps{}
	_, err := p2Gen(t, p2Client(p2Cfg(), d, s), context.Background(), p2Req)
	if err == nil || gemini.IsTemporary(err) || d.calls() != 1 {
		t.Errorf("err=%v calls=%d", err, d.calls())
	}
}
