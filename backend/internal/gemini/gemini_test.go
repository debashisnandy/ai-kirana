package gemini

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"
)

// --- test doubles ---

// reply is one scripted HTTP answer (or transport error).
type reply struct {
	code   int
	body   string
	header map[string]string
	err    error
}

// scriptDoer answers requests from a script and records them.
type scriptDoer struct {
	script []reply
	reqs   []*http.Request
	bodies []string
}

func (d *scriptDoer) Do(r *http.Request) (*http.Response, error) {
	d.reqs = append(d.reqs, r)
	var b []byte
	if r.Body != nil {
		b, _ = io.ReadAll(r.Body)
	}
	d.bodies = append(d.bodies, string(b))
	i := len(d.reqs) - 1
	if i >= len(d.script) {
		i = len(d.script) - 1
	}
	rp := d.script[i]
	if rp.err != nil {
		return nil, &url.Error{Op: "Post", URL: r.URL.String(), Err: rp.err}
	}
	h := http.Header{}
	for k, v := range rp.header {
		h.Set(k, v)
	}
	return &http.Response{StatusCode: rp.code, Header: h, Body: io.NopCloser(strings.NewReader(rp.body))}, nil
}

// sleeps records the waits instead of waiting.
type sleeps []time.Duration

func (s *sleeps) sleep(ctx context.Context, d time.Duration) error {
	*s = append(*s, d)
	return ctx.Err()
}

func ok(text string) reply {
	b, _ := json.Marshal(map[string]any{"candidates": []any{map[string]any{
		"content": map[string]any{"parts": []any{map[string]any{"text": text}}}, "finishReason": "STOP"}}})
	return reply{code: 200, body: string(b)}
}

func newTest(cfg Config, script ...reply) (*Client, *scriptDoer, *sleeps) {
	d := &scriptDoer{script: script}
	s := &sleeps{}
	return New(cfg, WithHTTP(d), WithSleeper(s.sleep)), d, s
}

var projCfg = Config{Project: "proj", Location: "asia-south1", StaticToken: "tok"}

func req() Request {
	return Request{Contents: []Content{{Role: "user", Parts: []Part{{Text: "hi"}}}}}
}

// --- URL and headers ---

func TestURL_Forms(t *testing.T) {
	cases := []struct {
		name string
		cfg  Config
		want string
	}{
		{"regional", Config{Project: "p", Location: "asia-south1"}, "https://asia-south1-aiplatform.googleapis.com/v1/projects/p/locations/asia-south1/publishers/google/models/m:generateContent"},
		{"global", Config{Project: "p", Location: "global"}, "https://aiplatform.googleapis.com/v1/projects/p/locations/global/publishers/google/models/m:generateContent"},
		{"endpoint override", Config{Project: "p", Location: "asia-south1", Endpoint: "http://fake:8090"}, "http://fake:8090/v1/projects/p/locations/asia-south1/publishers/google/models/m:generateContent"},
		// The API key is never part of the URL (D-8).
		{"express", Config{APIKey: "k", Location: "asia-south1"}, "https://asia-south1-aiplatform.googleapis.com/v1/publishers/google/models/m:generateContent"},
	}
	for _, tc := range cases {
		if got := New(tc.cfg).url("m"); got != tc.want {
			t.Errorf("%s:\n got %s\nwant %s", tc.name, got, tc.want)
		}
	}
	// Unsafe characters in ids are escaped, not interpreted as path or query.
	if u := New(Config{Project: "p", Location: "asia-south1"}).url("a?b#c"); strings.ContainsAny(strings.TrimPrefix(u, "https://"), "?#") {
		t.Errorf("model id not escaped: %s", u)
	}
}

func TestGenerate_SendsAuthAndBody(t *testing.T) {
	c, d, _ := newTest(projCfg, ok("hello"))
	r := req()
	r.System = "sys"
	r.Schema = map[string]any{"type": "OBJECT"}
	got, err := c.Generate(context.Background(), "m", r)
	if err != nil || got != "hello" {
		t.Fatalf("got %q %v", got, err)
	}
	h := d.reqs[0].Header
	if h.Get("Authorization") != "Bearer tok" || h.Get("x-goog-user-project") != "proj" || h.Get("x-goog-api-key") != "" {
		t.Fatalf("headers: %v", h)
	}
	var body map[string]any
	_ = json.Unmarshal([]byte(d.bodies[0]), &body)
	gen := body["generationConfig"].(map[string]any)
	if gen["responseMimeType"] != "application/json" || gen["responseSchema"] == nil || body["systemInstruction"] == nil {
		t.Fatalf("body: %s", d.bodies[0])
	}
}

func TestGenerate_NoSchemaMeansPlainText(t *testing.T) {
	c, d, _ := newTest(projCfg, ok("x"))
	_, _ = c.Generate(context.Background(), "m", req())
	if strings.Contains(d.bodies[0], "responseSchema") || strings.Contains(d.bodies[0], "systemInstruction") {
		t.Fatalf("unexpected fields: %s", d.bodies[0])
	}
}

func TestGenerate_ExpressModeSendsKeyHeaderOnly(t *testing.T) {
	c, d, _ := newTest(Config{APIKey: "sekret", Location: "asia-south1"}, ok("x"))
	_, _ = c.Generate(context.Background(), "m", req())
	h := d.reqs[0].Header
	if h.Get("x-goog-api-key") != "sekret" || h.Get("Authorization") != "" || strings.Contains(d.reqs[0].URL.String(), "sekret") {
		t.Fatalf("express request wrong: %v %s", h, d.reqs[0].URL)
	}
}

// --- retry policy (ADR-016) ---

func TestGenerate_RetriesTemporaryThenSucceeds(t *testing.T) {
	for _, code := range []int{429, 503} {
		c, d, s := newTest(projCfg, reply{code: code, body: "busy"}, reply{code: code, body: "busy"}, ok("done"))
		got, err := c.Generate(context.Background(), "m", req())
		if err != nil || got != "done" || len(d.reqs) != 3 {
			t.Fatalf("%d: got %q %v after %d calls", code, got, err, len(d.reqs))
		}
		// Default backoff 2 s then 8 s.
		if len(*s) != 2 || (*s)[0] != 2*time.Second || (*s)[1] != 8*time.Second {
			t.Fatalf("%d: waits %v", code, *s)
		}
	}
}

func TestGenerate_GivesUpAfterMaxRetries(t *testing.T) {
	c, d, _ := newTest(projCfg, reply{code: 503, body: "down"})
	_, err := c.Generate(context.Background(), "m", req())
	var se *StatusError
	if !errors.As(err, &se) || se.Code != 503 || len(d.reqs) != MaxRetries+1 {
		t.Fatalf("err %v after %d calls", err, len(d.reqs))
	}
}

// Every other status is permanent: one call, no wait (D-12: matches Temporary()).
func TestGenerate_PermanentStatusNotRetried(t *testing.T) {
	for _, code := range []int{400, 401, 403, 404, 500, 502, 504} {
		c, d, s := newTest(projCfg, reply{code: code, body: "no"})
		_, err := c.Generate(context.Background(), "m", req())
		if err == nil || len(d.reqs) != 1 || len(*s) != 0 || IsTemporary(err) {
			t.Errorf("%d: err %v, calls %d, waits %v", code, err, len(d.reqs), *s)
		}
	}
}

// Retry-After is honoured (seconds or HTTP date) and capped (D-9).
func TestGenerate_RetryAfter(t *testing.T) {
	c, _, s := newTest(projCfg, reply{code: 429, header: map[string]string{"Retry-After": "5"}}, ok("x"))
	if _, err := c.Generate(context.Background(), "m", req()); err != nil || (*s)[0] != 5*time.Second {
		t.Fatalf("seconds: %v %v", err, *s)
	}
	c, _, s = newTest(projCfg, reply{code: 503, header: map[string]string{"Retry-After": "3600"}}, ok("x"))
	if _, _ = c.Generate(context.Background(), "m", req()); (*s)[0] != MaxRetryAfter {
		t.Fatalf("cap: %v", *s)
	}
	c, _, s = newTest(projCfg, reply{code: 503, header: map[string]string{"Retry-After": "soon"}}, ok("x"))
	if _, _ = c.Generate(context.Background(), "m", req()); (*s)[0] != 2*time.Second {
		t.Fatalf("invalid header must fall back to backoff: %v", *s)
	}
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	cases := map[string]time.Duration{
		"": 0, "0": 0, "-5": 0, "x": 0, "7": 7 * time.Second,
		now.Add(10 * time.Second).Format(http.TimeFormat): 10 * time.Second,
		now.Add(-time.Minute).Format(http.TimeFormat):     0,
	}
	for in, want := range cases {
		if got := parseRetryAfter(in, now); got != want {
			t.Errorf("%q: %v want %v", in, got, want)
		}
	}
}

// Transport errors are TransportError (not a fake 503), temporary, retried, and never contain
// the URL (D-8, D-9).
func TestGenerate_TransportError(t *testing.T) {
	c, d, _ := newTest(Config{APIKey: "sekret", Location: "asia-south1", Endpoint: "http://h"}, reply{err: syscall.ECONNREFUSED})
	_, err := c.Generate(context.Background(), "m", req())
	var te *TransportError
	if !errors.As(err, &te) || !IsTemporary(err) || len(d.reqs) != MaxRetries+1 {
		t.Fatalf("err %T %v calls %d", err, err, len(d.reqs))
	}
	var se *StatusError
	if errors.As(err, &se) || strings.Contains(err.Error(), "http://h") || strings.Contains(err.Error(), "sekret") {
		t.Fatalf("transport error misreported or leaks URL: %v", err)
	}
}

// A cancelled context stops retries and returns ctx.Err().
func TestGenerate_ContextCancelStopsRetries(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	d := &scriptDoer{script: []reply{{code: 503}}}
	c := New(projCfg, WithHTTP(d), WithSleeper(func(context.Context, time.Duration) error { cancel(); return context.Canceled }))
	if _, err := c.Generate(ctx, "m", req()); !errors.Is(err, context.Canceled) || len(d.reqs) != 1 {
		t.Fatalf("err %v calls %d", err, len(d.reqs))
	}
}

// --- answer decoding (D-10) ---

func TestDecode_FinishReasonsAndEmpty(t *testing.T) {
	cand := func(reason, text string) string {
		b, _ := json.Marshal(map[string]any{"candidates": []any{map[string]any{
			"content": map[string]any{"parts": []any{map[string]any{"text": text}}}, "finishReason": reason}}})
		return string(b)
	}
	cases := []struct {
		name, body string
		want       error
	}{
		{"stop", cand("STOP", "x"), nil},
		{"unspecified", cand("", "x"), nil},
		{"max tokens with partial text", cand("MAX_TOKENS", `{"khata":[`), ErrTruncated},
		{"safety with text", cand("SAFETY", "partial"), ErrBlocked},
		{"recitation", cand("RECITATION", "x"), ErrBlocked},
		{"no candidates", `{"candidates":[]}`, ErrEmpty},
		{"blank text", cand("STOP", "  "), ErrEmpty},
		{"prompt blocked", `{"promptFeedback":{"blockReason":"SAFETY"}}`, ErrBlocked},
	}
	for _, tc := range cases {
		c, d, _ := newTest(projCfg, reply{code: 200, body: tc.body})
		_, err := c.Generate(context.Background(), "m", req())
		if (tc.want == nil) != (err == nil) || (tc.want != nil && !errors.Is(err, tc.want)) {
			t.Errorf("%s: err %v want %v", tc.name, err, tc.want)
		}
		if tc.want != nil && (IsTemporary(err) || len(d.reqs) != 1) {
			t.Errorf("%s: must be permanent", tc.name)
		}
	}
	// Blocked answers still match ErrEmpty for older callers.
	if !errors.Is(ErrBlocked, ErrEmpty) {
		t.Fatal("ErrBlocked must wrap ErrEmpty")
	}
}

func TestDecode_InvalidBody(t *testing.T) {
	c, _, _ := newTest(projCfg, reply{code: 200, body: "<html>"})
	if _, err := c.Generate(context.Background(), "m", req()); err == nil || IsTemporary(err) {
		t.Fatalf("err %v", err)
	}
}

// Error bodies are truncated on a rune boundary (D-3 class issue for error text).
func TestStatusError_BodyTruncatedOnRuneBoundary(t *testing.T) {
	long := strings.Repeat("টাকা", 200)
	c, _, _ := newTest(projCfg, reply{code: 400, body: long})
	_, err := c.Generate(context.Background(), "m", req())
	var se *StatusError
	if !errors.As(err, &se) || len(se.Body) > 500 || !utf8.ValidString(se.Body) {
		t.Fatalf("body len %d valid %v", len(se.Body), utf8.ValidString(se.Body))
	}
}

// --- token sources ---

func TestGenerate_TokenErrorIsReturned(t *testing.T) {
	d := &scriptDoer{script: []reply{ok("x")}}
	c := New(Config{Project: "p", Location: "asia-south1"}, WithHTTP(d),
		WithTokenSource(TokenFunc(func(context.Context) (string, error) { return "", errors.New("no creds") })))
	if _, err := c.Generate(context.Background(), "m", req()); err == nil || len(d.reqs) != 0 {
		t.Fatalf("err %v calls %d", err, len(d.reqs))
	}
}

func TestStaticToken(t *testing.T) {
	if tok, err := StaticToken("a").Token(context.Background()); tok != "a" || err != nil {
		t.Fatal(tok, err)
	}
	if _, err := StaticToken("").Token(context.Background()); err == nil {
		t.Fatal("empty static token must fail")
	}
}

func TestMetadataTokenSource(t *testing.T) {
	d := &scriptDoer{script: []reply{{code: 200, body: `{"access_token":"at","expires_in":3600}`}}}
	tok, life, err := MetadataTokenSource{HTTP: d}.tokenWithExpiry(context.Background())
	if tok != "at" || life != time.Hour || err != nil {
		t.Fatalf("%q %v %v", tok, life, err)
	}
	if d.reqs[0].Header.Get("Metadata-Flavor") != "Google" || d.reqs[0].URL.String() != MetadataURL {
		t.Fatalf("request: %v %s", d.reqs[0].Header, d.reqs[0].URL)
	}
	for _, r := range []reply{{code: 404}, {code: 200, body: `{}`}, {code: 200, body: "x"}, {err: syscall.ECONNREFUSED}} {
		if _, err := (MetadataTokenSource{HTTP: &scriptDoer{script: []reply{r}}}).Token(context.Background()); err == nil {
			t.Errorf("%+v: want error", r)
		}
	}
}

func TestCachedTokenSource_ReusesUntilExpiry(t *testing.T) {
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	calls := 0
	src := TokenFunc(func(context.Context) (string, error) { calls++; return "t", nil })
	c := NewCachedTokenSource(src, func() time.Time { return now })
	for i := 0; i < 3; i++ {
		_, _ = c.Token(context.Background())
	}
	if calls != 1 {
		t.Fatalf("calls %d, want 1 (cached)", calls)
	}
	now = now.Add(DefaultTokenLifetime) // past expiry minus one minute
	_, _ = c.Token(context.Background())
	if calls != 2 {
		t.Fatalf("calls %d, want refresh", calls)
	}
	// Errors are not cached.
	bad := NewCachedTokenSource(TokenFunc(func(context.Context) (string, error) { return "", errors.New("x") }), time.Now)
	if _, err := bad.Token(context.Background()); err == nil {
		t.Fatal("want error")
	}
}

func TestCachedTokenSource_UsesMetadataLifetime(t *testing.T) {
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	d := &scriptDoer{script: []reply{{code: 200, body: `{"access_token":"at","expires_in":120}`}}}
	c := NewCachedTokenSource(MetadataTokenSource{HTTP: d}, func() time.Time { return now })
	_, _ = c.Token(context.Background())
	now = now.Add(61 * time.Second) // lifetime 120 s minus 60 s margin
	_, _ = c.Token(context.Background())
	if len(d.reqs) != 2 {
		t.Fatalf("calls %d, want refresh after short lifetime", len(d.reqs))
	}
}

func TestFirstOf(t *testing.T) {
	fail := TokenFunc(func(context.Context) (string, error) { return "", errors.New("first") })
	good := StaticToken("g")
	if tok, err := FirstOf(fail, good).Token(context.Background()); tok != "g" || err != nil {
		t.Fatal(tok, err)
	}
	_, err := FirstOf(fail, fail).Token(context.Background())
	if err == nil || !strings.Contains(err.Error(), "first") {
		t.Fatalf("all failures must be reported: %v", err)
	}
}

func TestRealSleep(t *testing.T) {
	if err := RealSleep(context.Background(), time.Millisecond); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := RealSleep(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestNew_Defaults(t *testing.T) {
	c := New(Config{Project: "p"})
	if _, ok := c.Tokens.(*CachedTokenSource); !ok || c.HTTP == nil || c.Sleep == nil {
		t.Fatalf("defaults: %+v", c)
	}
	if _, ok := New(Config{Project: "p", StaticToken: "s"}).Tokens.(StaticToken); !ok {
		t.Fatal("static token must be used when set")
	}
}
