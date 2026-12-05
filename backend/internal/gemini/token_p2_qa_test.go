package gemini_test

// QA gate P2 (qa/p2/test-plan.md v2, cases P2-TOK-*): token sources and the token cache.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"voice-book-keeper/backend/internal/gemini"
)

// p2Clock is a manual clock for the cache.
type p2Clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *p2Clock) now() time.Time      { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *p2Clock) set(t time.Time)     { c.mu.Lock(); c.t = t; c.mu.Unlock() }
func (c *p2Clock) add(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }
func p2NewClock() *p2Clock             { return &p2Clock{t: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)} }

// p2MetaDoer answers the metadata endpoint; each answer has a fresh token.
type p2MetaDoer struct {
	mu        sync.Mutex
	n         int
	expiresIn int
	reqs      []*http.Request
	deadlines []time.Duration
}

func (m *p2MetaDoer) Do(r *http.Request) (*http.Response, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.n++
	m.reqs = append(m.reqs, r)
	if dl, ok := r.Context().Deadline(); ok {
		m.deadlines = append(m.deadlines, time.Until(dl))
	} else {
		m.deadlines = append(m.deadlines, -1)
	}
	body := fmt.Sprintf(`{"access_token":"meta-%d","expires_in":%d}`, m.n, m.expiresIn)
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
}
func (m *p2MetaDoer) count() int { m.mu.Lock(); defer m.mu.Unlock(); return m.n }

// P2-TOK-D01: a plain source is cached 45 min minus 1 min; at exactly t0+44 min it refetches.
func TestQA_P2_TOK_D01_CacheBoundary(t *testing.T) {
	src, clk := &p2CountTok{}, p2NewClock()
	c := gemini.NewCachedTokenSource(src, clk.now)
	t0 := clk.now()
	_, _ = c.Token(context.Background())
	clk.set(t0.Add(44*time.Minute - time.Nanosecond))
	_, _ = c.Token(context.Background())
	if src.count() != 1 {
		t.Errorf("fetched %d times before t0+44m, want 1", src.count())
	}
	clk.set(t0.Add(44 * time.Minute))
	_, _ = c.Token(context.Background())
	if src.count() != 2 {
		t.Errorf("fetched %d times at t0+44m, want 2", src.count())
	}
}

// P2-TOK-D02: the metadata request shape and its expires_in lifetime through the cache.
func TestQA_P2_TOK_D02_MetadataLifetime(t *testing.T) {
	md, clk := &p2MetaDoer{expiresIn: 120}, p2NewClock()
	c := gemini.NewCachedTokenSource(gemini.MetadataTokenSource{HTTP: md, URL: "http://meta.test/token"}, clk.now)
	_, _ = c.Token(context.Background())
	clk.add(59 * time.Second)
	_, _ = c.Token(context.Background())
	if md.count() != 1 {
		t.Errorf("refetched before t0+60s: %d", md.count())
	}
	clk.add(2 * time.Second)
	if tok, _ := c.Token(context.Background()); md.count() != 2 || tok != "meta-2" {
		t.Errorf("at t0+61s: fetches %d token %q", md.count(), tok)
	}
	r := md.reqs[0]
	if r.Method != "GET" || r.Header.Get("Metadata-Flavor") != "Google" {
		t.Errorf("request %s %v", r.Method, r.Header)
	}
	if dl := md.deadlines[0]; dl <= 0 || dl > 2*time.Second {
		t.Errorf("metadata ctx deadline %v, want (0, 2s]", dl)
	}
}

// p2FailTok always fails (stands in for gcloud).
var p2FailTok = gemini.TokenFunc(func(context.Context) (string, error) { return "", errors.New("gcloud missing") })

// P2-TOK-N01: the production wiring Cached(FirstOf(metadata, gcloud)) must honour expires_in (D-30).
func TestQA_P2_TOK_N01_FirstOfKeepsMetadataLifetime(t *testing.T) {
	md, clk := &p2MetaDoer{expiresIn: 300}, p2NewClock()
	c := gemini.NewCachedTokenSource(gemini.FirstOf(gemini.MetadataTokenSource{HTTP: md, URL: "http://meta.test/token"}, p2FailTok), clk.now)
	_, _ = c.Token(context.Background())
	clk.add(5 * time.Minute)
	tok, _ := c.Token(context.Background())
	if md.count() != 2 {
		t.Errorf("[D-30] token with expires_in=300 still served after 5 min (fetches=%d, token %q); want a refetch", md.count(), tok)
	}
}

// P2-TOK-N02: metadata failures are errors without the URL.
func TestQA_P2_TOK_N02_MetadataFailures(t *testing.T) {
	rows := map[string]p2Ans{
		"transport": {err: errors.New("dial tcp: no such host")},
		"404":       {code: 404},
		"500":       {code: 500},
		"empty":     {code: 200, body: `{}`},
		"blank":     {code: 200, body: `{"access_token":""}`},
		"not json":  {code: 200, body: `not json`},
	}
	for name, a := range rows {
		d := &p2Doer{script: []p2Ans{a}}
		tok, err := gemini.MetadataTokenSource{HTTP: d, URL: "http://metadata.google.internal/token"}.Token(context.Background())
		if err == nil || tok != "" {
			t.Errorf("%s: tok %q err %v", name, tok, err)
			continue
		}
		if strings.Contains(err.Error(), "metadata.google.internal") || strings.Contains(err.Error(), "http://") {
			t.Errorf("%s: URL in error: %v", name, err)
		}
	}
}

// p2BlockTok blocks its first call until released.
type p2BlockTok struct {
	p2CountTok
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (b *p2BlockTok) Token(ctx context.Context) (string, error) {
	b.once.Do(func() { close(b.entered); <-b.release })
	return b.p2CountTok.Token(ctx)
}

// P2-TOK-N03: errors are not cached; concurrent callers cause a single fetch.
func TestQA_P2_TOK_N03_ErrorsNotCachedSingleFetch(t *testing.T) {
	src := &p2CountTok{err: errors.New("down")}
	c := gemini.NewCachedTokenSource(src, time.Now)
	if _, err := c.Token(context.Background()); err == nil {
		t.Fatal("first call should fail")
	}
	src.mu.Lock()
	src.err = nil
	src.mu.Unlock()
	if tok, err := c.Token(context.Background()); err != nil || tok == "" {
		t.Errorf("error was cached: %q %v", tok, err)
	}

	b := &p2BlockTok{entered: make(chan struct{}), release: make(chan struct{})}
	bc := gemini.NewCachedTokenSource(b, time.Now)
	var wg sync.WaitGroup
	toks := make(chan string, 32)
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); tok, _ := bc.Token(context.Background()); toks <- tok }()
	}
	<-b.entered
	close(b.release)
	wg.Wait()
	close(toks)
	for tok := range toks {
		if tok != "tok-1" {
			t.Errorf("got %q, want tok-1 for every caller", tok)
		}
	}
	if b.count() != 1 {
		t.Errorf("source called %d times, want 1", b.count())
	}
}

// P2-TOK-N04: a token is never served after its reported lifetime; 0 / negative → not cached (D-30).
func TestQA_P2_TOK_N04_ShortOrInvalidLifetime(t *testing.T) {
	for _, exp := range []int{30, 0, -5} {
		md, clk := &p2MetaDoer{expiresIn: exp}, p2NewClock()
		c := gemini.NewCachedTokenSource(gemini.MetadataTokenSource{HTTP: md, URL: "http://meta.test/token"}, clk.now)
		_, _ = c.Token(context.Background())
		clk.add(31 * time.Second)
		_, _ = c.Token(context.Background())
		if md.count() != 2 {
			t.Errorf("[D-30] expires_in=%d: fetches %d after 31 s, want 2 (not cached)", exp, md.count())
		}
	}
}

// P2-TOK-N05: FirstOf picks the first token and reports every failure cleanly (D-43).
func TestQA_P2_TOK_N05_FirstOf(t *testing.T) {
	okTok := gemini.StaticToken("good")
	if tok, err := gemini.FirstOf(p2FailTok, okTok).Token(context.Background()); err != nil || tok != "good" {
		t.Errorf("(err, ok): %q %v", tok, err)
	}
	f2 := gemini.TokenFunc(func(context.Context) (string, error) { return "", errors.New("second broke") })
	_, err := gemini.FirstOf(p2FailTok, f2).Token(context.Background())
	if err == nil || !strings.Contains(err.Error(), "gcloud missing") || !strings.Contains(err.Error(), "second broke") {
		t.Errorf("(err, err): %v", err)
	}
	blank := gemini.TokenFunc(func(context.Context) (string, error) { return "", nil })
	for name, ts := range map[string]gemini.TokenSource{"blank x2": gemini.FirstOf(blank, blank), "no sources": gemini.FirstOf()} {
		tok, err := ts.Token(context.Background())
		if err == nil || tok != "" {
			t.Errorf("%s: tok %q err %v", name, tok, err)
			continue
		}
		if strings.Contains(err.Error(), "%!") {
			t.Errorf("[D-43] %s: malformed error text %q", name, err.Error())
		}
	}
}

// P2-TOK-N06: a static token is used as is; the metadata server is never called; empty is an error.
func TestQA_P2_TOK_N06_StaticToken(t *testing.T) {
	d, s := &p2Doer{script: []p2Ans{p2OK}}, &p2Sleeps{}
	cfg := p2Cfg()
	cfg.StaticToken = "t"
	if _, err := p2Gen(t, p2Client(cfg, d, s), context.Background(), p2Req); err != nil {
		t.Fatal(err)
	}
	if d.calls() != 1 || !strings.HasSuffix(d.reqs[0].URL.Path, ":generateContent") || d.reqs[0].Header.Get("Authorization") != "Bearer t" {
		t.Errorf("calls %d url %s auth %q", d.calls(), d.reqs[0].URL, d.reqs[0].Header.Get("Authorization"))
	}
	if _, err := gemini.StaticToken("").Token(context.Background()); err == nil {
		t.Error("empty static token accepted")
	}
}

// P2-TOK-N07: a 401 with a cached token must drop the cached token (D-30).
func TestQA_P2_TOK_N07_401DropsCachedToken(t *testing.T) {
	src := &p2CountTok{}
	cached := gemini.NewCachedTokenSource(src, time.Now)
	d, s := &p2Doer{script: []p2Ans{{code: 401}, p2OK}}, &p2Sleeps{}
	c := p2Client(p2Cfg(), d, s, gemini.WithTokenSource(cached))
	if _, err := p2Gen(t, c, context.Background(), p2Req); err == nil || d.calls() != 1 {
		t.Fatalf("401 should be one permanent call: calls %d err %v", d.calls(), err)
	}
	_, _ = p2Gen(t, c, context.Background(), p2Req)
	if got := d.reqs[1].Header.Get("Authorization"); got == "Bearer tok-1" {
		t.Errorf("[D-30] after a 401 the same cached token is sent again (%s); want a fresh token", got)
	}
}
