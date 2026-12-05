package main

// Shared helpers for the P2 QA gate (qa/p2/test-plan.md v2). Names start with "p2" so they never
// clash with the main agent's helpers or the P1 QA helpers ("qa…"), which are reused as is.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/fakegemini"
	"voice-book-keeper/backend/internal/gemini"
	"voice-book-keeper/backend/internal/llm"
	"voice-book-keeper/backend/internal/store"
	"voice-book-keeper/backend/internal/stt"
)

const p2Day = "2026-12-05"

var (
	p2Suresh  = []byte("FIXTURE:hi-credit-suresh")
	p2Ramesh  = []byte("FIXTURE:bn-credit-ramesh")
	p2Silence = []byte("FIXTURE:no-speech")
)

// p2At is a mid-day IST capture time on p2Day, minute m.
func p2At(m int) string { return fmt.Sprintf("2026-12-05T10:%02d:00+05:30", m) }

// p2Sleeper records waits; never sleeps.
type p2Sleeper struct {
	mu sync.Mutex
	d  []time.Duration
}

func (s *p2Sleeper) sleep(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	s.d = append(s.d, d)
	s.mu.Unlock()
	return nil
}
func (s *p2Sleeper) n() int { s.mu.Lock(); defer s.mu.Unlock(); return len(s.d) }

// p2Seen is one model request seen by the recording proxy in front of the fake.
type p2Seen struct {
	Path, Auth, APIKey, Body string
}

type p2Rec struct {
	mu   sync.Mutex
	seen []p2Seen
}

func (r *p2Rec) all() []p2Seen {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]p2Seen(nil), r.seen...)
}

// p2FakeEnv is a fake-backed app (real Gemini code path) with a recording proxy and a sleeper.
type p2FakeEnv struct {
	App   *App
	Base  string
	FG    *fakegemini.Server
	FGURL string
	Rec   *p2Rec
	Sleep *p2Sleeper
}

func p2NewFake(t *testing.T) (*fakegemini.Server, string, *p2Rec) {
	fg := fakegemini.New(fakegemini.Options{RequireToken: "test-token"})
	rec := &p2Rec{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(b))
		if strings.HasPrefix(r.URL.Path, "/v1/") {
			rec.mu.Lock()
			rec.seen = append(rec.seen, p2Seen{Path: r.URL.Path, Auth: r.Header.Get("Authorization"), APIKey: r.Header.Get("x-goog-api-key"), Body: string(b)})
			rec.mu.Unlock()
		}
		fg.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return fg, srv.URL, rec
}

// p2FakeApp: demo seed (shop-1, bn-IN, Asia/Kolkata), real stt/llm against the fake.
func p2FakeApp(t *testing.T) *p2FakeEnv {
	t.Helper()
	fg, url, rec := p2NewFake(t)
	sl := &p2Sleeper{}
	gc := gemini.New(config.Gemini{Project: "local", Location: "asia-south1", Endpoint: url,
		AudioModel: config.DefaultAudioModel, TextModel: config.DefaultTextModel, StaticToken: "test-token"}, gemini.WithSleeper(sl.sleep))
	app := &App{S: store.New(), STT: stt.New(gc), LLM: llm.New(gc), DataDir: t.TempDir(), GeminiBackend: "fake"}
	SeedDemo(app.S, &store.Shop{ID: "shop-1", Name: "Mondal Store", OwnerName: "Mondal", PreferredLanguage: "bn-IN", Timezone: "Asia/Kolkata", CreatedAt: time.Now()})
	return &p2FakeEnv{App: app, Base: httpTest(t, app), FG: fg, FGURL: url, Rec: rec, Sleep: sl}
}

// p2StubApp: demo seed with the given providers, served over HTTP.
func p2StubApp(t *testing.T, s stt.Provider, l llm.Provider) (*App, string) {
	t.Helper()
	app := &App{S: store.New(), STT: s, LLM: l, DataDir: t.TempDir(), GeminiBackend: "fake"}
	SeedDemo(app.S, &store.Shop{ID: "shop-1", Name: "Mondal Store", OwnerName: "Mondal", PreferredLanguage: "bn-IN", Timezone: "Asia/Kolkata", CreatedAt: time.Now()})
	return app, httpTest(t, app)
}

// p2SeedChunk adds a chunk with a real file (prepareRun skips chunks without a path, R4).
func p2SeedChunk(t *testing.T, app *App, id string, seq int, started time.Time, date string) string {
	t.Helper()
	p := filepath.Join(app.DataDir, "seed-"+id+".webm")
	if err := os.WriteFile(p, []byte("audio-"+id), 0o644); err != nil {
		t.Fatal(err)
	}
	app.S.Mu.Lock()
	app.S.Chunks[id] = &store.Chunk{ID: id, ShopID: "shop-1", DeviceID: "device-1", Date: date, Status: "RECEIVED", Path: p, Codec: "audio/webm", ChunkSeq: seq, StartedAt: started}
	app.S.Mu.Unlock()
	return p
}

// --- stub providers ---

// p2STT: text per path (by substring), optional error, optional blocking on the first call(s).
type p2STT struct {
	mu      sync.Mutex
	text    func(path string) string
	err     error
	paths   []string
	ctxs    []context.Context
	block   bool
	entered chan struct{}
	release chan struct{}
	ctxStop bool // while blocked, also return when ctx is done
}

func p2NewSTT(text string) *p2STT { return &p2STT{text: func(string) string { return text }} }

func (s *p2STT) Transcribe(ctx context.Context, path, _, _ string) (stt.Result, error) {
	s.mu.Lock()
	s.paths = append(s.paths, path)
	s.ctxs = append(s.ctxs, ctx)
	block, entered, release := s.block, s.entered, s.release
	s.block = false
	s.mu.Unlock()
	if block {
		close(entered)
		if s.ctxStop {
			select {
			case <-release:
			case <-ctx.Done():
				return stt.Result{}, ctx.Err()
			}
		} else {
			<-release
		}
	}
	s.mu.Lock()
	err, text := s.err, s.text
	s.mu.Unlock()
	if err != nil {
		return stt.Result{}, err
	}
	return stt.Result{Text: text(path), Language: "hi-IN"}, nil
}
func (s *p2STT) IsMock() bool { return false }

// arm makes the next call block until release is closed.
func (s *p2STT) arm() (entered, release chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.block, s.entered, s.release = true, make(chan struct{}), make(chan struct{})
	return s.entered, s.release
}
func (s *p2STT) set(err error) { s.mu.Lock(); s.err = err; s.mu.Unlock() }
func (s *p2STT) calls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.paths...)
}

// p2LLM: extraction from a function of the transcript; chat captured; cites like real providers.
type p2LLM struct {
	mu       sync.Mutex
	ex       func(transcript string) (llm.Extraction, error)
	active   int32
	maxAct   int32
	extracts int
	chatFn   func(ctx context.Context, sysCtx string, hist []llm.Turn, msg string) (string, error)
	sysCtxs  []string
	hists    [][]llm.Turn
}

func p2FixedLLM(ex llm.Extraction) *p2LLM {
	return &p2LLM{ex: func(string) (llm.Extraction, error) { return ex, nil }}
}

func (l *p2LLM) setEx(ex llm.Extraction) {
	l.mu.Lock()
	l.ex = func(string) (llm.Extraction, error) { return ex, nil }
	l.mu.Unlock()
}

func (l *p2LLM) Extract(_ context.Context, tr, _ string) (llm.Extraction, error) {
	n := atomic.AddInt32(&l.active, 1)
	for {
		m := atomic.LoadInt32(&l.maxAct)
		if n <= m || atomic.CompareAndSwapInt32(&l.maxAct, m, n) {
			break
		}
	}
	runtime.Gosched()
	defer atomic.AddInt32(&l.active, -1)
	l.mu.Lock()
	l.extracts++
	f := l.ex
	l.mu.Unlock()
	return f(tr)
}

func (l *p2LLM) Chat(ctx context.Context, sysCtx string, hist []llm.Turn, msg string) (string, []string, error) {
	l.mu.Lock()
	l.sysCtxs = append(l.sysCtxs, sysCtx)
	l.hists = append(l.hists, append([]llm.Turn(nil), hist...))
	f := l.chatFn
	l.mu.Unlock()
	reply := "reply to " + msg
	if f != nil {
		var err error
		if reply, err = f(ctx, sysCtx, hist, msg); err != nil {
			return "", nil, err
		}
	}
	return reply, llm.CitedSessions(sysCtx), nil
}
func (l *p2LLM) IsMock() bool { return false }

// --- HTTP helpers that are safe in goroutines (no t.Fatal) ---

func p2RawGQL(ctx context.Context, base, tok, q string, vars map[string]any) (map[string]any, error) {
	b, _ := json.Marshal(map[string]any{"query": q, "variables": vars})
	req, _ := http.NewRequestWithContext(ctx, "POST", base+"/graphql", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("HTTP %d, body %q", resp.StatusCode, raw)
	}
	return out, nil
}

// p2Async runs f in a goroutine and returns a channel with its result.
func p2Async[T any](f func() T) <-chan T {
	ch := make(chan T, 1)
	go func() { ch <- f() }()
	return ch
}

// p2Wait waits for ch with a 5 s watchdog (a guard, never the pass criterion).
func p2Wait[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(5 * time.Second):
		t.Fatalf("watchdog: %s did not happen within 5 s", what)
		var zero T
		return zero
	}
}

func p2Trigger(t *testing.T, base, date string) map[string]any {
	t.Helper()
	out := qaGQL(t, base, qaToken("shop-1"), `mutation($d: Date!){ triggerProcessing(shopId:"shop-1", date:$d){ id state processedChunks totalChunks message stage finishedAt } }`, map[string]any{"d": date})
	j, _ := dig(out, "data", "triggerProcessing").(map[string]any)
	if j == nil {
		t.Fatalf("trigger %s: %v", date, out)
	}
	return j
}

func p2Mut(t *testing.T, base, q string, vars map[string]any) map[string]any {
	t.Helper()
	return qaGQL(t, base, qaToken("shop-1"), q, vars)
}

func p2Confirm(t *testing.T, base, id, kind string) map[string]any {
	return p2Mut(t, base, `mutation($id: ID!){ confirmExtraction(id:$id, kind:`+kind+`) }`, map[string]any{"id": id})
}

func p2Dismiss(t *testing.T, base, id, kind string) map[string]any {
	return p2Mut(t, base, `mutation($id: ID!){ dismissExtraction(id:$id, kind:`+kind+`) }`, map[string]any{"id": id})
}

func p2Upload(t *testing.T, base string, seq int, startedAt string, file []byte) string {
	t.Helper()
	return qaMustUpload(t, base, seq, startedAt, file)
}

// p2Records returns JSON of every khata/demand/feedback row of the shop keyed by ID.
func p2Records(app *App, shop string) map[string]string {
	app.S.Mu.Lock()
	defer app.S.Mu.Unlock()
	out := map[string]string{}
	for id, k := range app.S.Khata {
		if k.ShopID == shop {
			b, _ := json.Marshal(k)
			out["k:"+id] = string(b)
		}
	}
	for id, d := range app.S.Demand {
		if d.ShopID == shop {
			b, _ := json.Marshal(d)
			out["d:"+id] = string(b)
		}
	}
	for id, f := range app.S.Feedback {
		if f.ShopID == shop {
			b, _ := json.Marshal(f)
			out["f:"+id] = string(b)
		}
	}
	return out
}

func p2Keys(m map[string]string) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

func p2KhataIDs(app *App) []string {
	app.S.Mu.Lock()
	defer app.S.Mu.Unlock()
	var ids []string
	for id := range app.S.Khata {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// p2Session returns a copy of the only session of a date (nil if none / more than one).
func p2Session(app *App, date string) *store.Session {
	app.S.Mu.Lock()
	defer app.S.Mu.Unlock()
	var found *store.Session
	for _, s := range app.S.Sessions {
		if s.Date == date && s.ShopID == "shop-1" {
			if found != nil {
				return nil
			}
			c := *s
			found = &c
		}
	}
	return found
}

func p2Str(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

func p2Job(app *App, shop, date string) *store.Job {
	app.S.Mu.Lock()
	defer app.S.Mu.Unlock()
	if j := app.S.Jobs[shop+date]; j != nil {
		c := *j
		return &c
	}
	return nil
}

func p2Dues(t *testing.T, base string) []any {
	t.Helper()
	return qaList(p2Mut(t, base, `{ customerDues(shopId:"shop-1"){ customer{id name} totalDue entryCount lastEntryAt } }`, nil), "customerDues")
}

func p2DueOf(rows []any, name string) (float64, bool) {
	for _, r := range rows {
		if dig(r, "customer", "name") == name {
			v, _ := dig(r, "totalDue").(float64)
			return v, true
		}
	}
	return 0, false
}

func p2F(v float64) *float64 { return &v }

var p2ErrBoom = errors.New("model down")

// p2RawUpload uploads a chunk for shop/device without t (goroutine-safe); returns status and body.
func p2RawUpload(base, shop, dev string, seq int, startedAt string, file []byte) (int, map[string]any, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range qaFields(shop, dev, seq, startedAt, file) {
		_ = mw.WriteField(k, v)
	}
	fw, _ := mw.CreateFormFile("file", "chunk.webm")
	_, _ = fw.Write(file)
	_ = mw.Close()
	req, _ := http.NewRequest("POST", base+"/api/upload/chunk", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+qaToken(shop))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out, nil
}

// p2Tracked serves app.Routes() and reports, for requests carrying header X-P2-Track, the
// server-side request context and when the handler returned.
type p2Tracked struct {
	Base    string
	ctxs    chan context.Context
	handled chan struct{}
}

func p2Serve(t *testing.T, app *App) *p2Tracked {
	t.Helper()
	tr := &p2Tracked{ctxs: make(chan context.Context, 8), handled: make(chan struct{}, 8)}
	routes := app.Routes()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-P2-Track") == "" {
			routes.ServeHTTP(w, r)
			return
		}
		tr.ctxs <- r.Context()
		defer func() { tr.handled <- struct{}{} }()
		routes.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	tr.Base = srv.URL
	return tr
}

// p2TrackedGQL sends a tracked GraphQL request with ctx (cancel ctx to disconnect).
func p2TrackedGQL(ctx context.Context, base, tok, q string, vars map[string]any) (map[string]any, error) {
	b, _ := json.Marshal(map[string]any{"query": q, "variables": vars})
	req, _ := http.NewRequestWithContext(ctx, "POST", base+"/graphql", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("X-P2-Track", "1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out map[string]any
	err = json.NewDecoder(resp.Body).Decode(&out)
	return out, err
}

const p2TriggerQ = `mutation($d: Date!){ triggerProcessing(shopId:"shop-1", date:$d){ id state processedChunks totalChunks message } }`
