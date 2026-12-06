// Package fakegemini is a local stand-in for the Gemini generateContent API.
//
// It exists so that every service can be built and tested before Google Cloud access exists
// (execution-plan Stage 1). It is NOT a model: it returns canned output from the golden
// fixtures (internal/fixtures) and can inject the failures that the real API produces, so the
// error handling of ADR-016 can be tested.
//
// It must never be used in a deployed environment. The backend reports mock=false against it
// because the backend code path is the real Gemini path; only the model behind it is fake.
//
// Request routing (POST {base}/v1/projects/{p}/locations/{l}/publishers/google/models/{m}:generateContent,
// or the express form {base}/v1/publishers/google/models/{m}:generateContent with an API key in
// the x-goog-api-key header or ?key=):
//
//   - request has inline audio            -> transcription: lines of the selected fixture
//   - responseSchema has a "khata" field   -> extraction: expected records of the fixture whose
//     transcript is in the prompt, else empty arrays
//   - anything else                        -> chat: a fixed, clearly labelled text answer
//
// Audio selects a fixture by (1) the payload "FIXTURE:<name>", else (2) the language hint in the
// prompt ("preferred language is bn-IN"), else (3) a stable hash of the bytes.
//
// Admin endpoints (for tests and QA only):
//
//	POST /__admin/failures  {"mode":"429","count":2,"model":""}   queue injected failures
//	POST /__admin/reset                                           clear failures and request log
//	GET  /__admin/requests                                        request log (model, kind, status)
//	GET  /healthz
//
// POST /v1beta/decisions is a fixed stand-in for the Gemini Decisions API (decisions.go).
package fakegemini

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"voice-book-keeper/backend/internal/fixtures"
)

// Failure modes that can be injected.
const (
	Mode429         = "429"          // quota exceeded (temporary)
	Mode500         = "500"          // internal error (temporary)
	Mode503         = "503"          // unavailable (temporary)
	Mode400         = "400"          // bad request (permanent)
	ModeEmpty       = "empty"        // no candidates (permanent for this input)
	ModeBlocked     = "blocked"      // finishReason SAFETY, no text (permanent)
	ModeInvalidJSON = "invalid_json" // candidate text is not JSON (retry once, then permanent)
	ModeDelay       = "delay"        // sleep DelayMS, then answer normally (timeout tests)
)

var validModes = map[string]bool{Mode429: true, Mode500: true, Mode503: true, Mode400: true, ModeEmpty: true, ModeBlocked: true, ModeInvalidJSON: true, ModeDelay: true}

// Failure is one queued fault. Count is how many matching requests it affects (>= 1).
// Model limits it to one model name; empty matches every model.
type Failure struct {
	Mode    string `json:"mode"`
	Count   int    `json:"count"`
	Model   string `json:"model"`
	DelayMS int    `json:"delayMs"`
}

// RequestLog is one served request, for assertions in tests.
type RequestLog struct {
	Model  string `json:"model"`
	Kind   string `json:"kind"` // transcribe, extract, chat, invalid
	Status int    `json:"status"`
}

// Options configure a Server.
type Options struct {
	// RequireToken, when set, makes every generateContent call without
	// "Authorization: Bearer <RequireToken>" (or, in express mode, any non-empty API key in the
	// x-goog-api-key header or ?key=) fail with 401.
	RequireToken string
}

// Server is an http.Handler. The zero value is not usable; call New.
type Server struct {
	opts     Options
	mu       sync.Mutex
	failures []Failure
	log      []RequestLog
	mux      *http.ServeMux
}

// New returns a ready Server.
func New(opts Options) *Server {
	s := &Server{opts: opts, mux: http.NewServeMux()}
	s.mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"status": "ok", "fake": true})
	})
	s.mux.HandleFunc("/__admin/failures", s.adminFailures)
	s.mux.HandleFunc("/__admin/reset", s.adminReset)
	s.mux.HandleFunc("/__admin/requests", s.adminRequests)
	s.mux.HandleFunc("/v1/", s.generate)
	s.mux.HandleFunc("/v1beta/decisions", s.decide)
	// Any other path (e.g. /v1beta/...) answers like Google does: JSON error, not Go's text 404 (D-51).
	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		apiError(w, 404, "NOT_FOUND", "unknown path "+r.URL.Path)
	})
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

// Inject queues a failure. It returns an error for an unknown mode or a count below 1.
func (s *Server) Inject(f Failure) error {
	if !validModes[f.Mode] {
		return fmt.Errorf("unknown mode %q", f.Mode)
	}
	if f.Count < 1 {
		return fmt.Errorf("count must be >= 1, got %d", f.Count)
	}
	if f.Mode == ModeDelay && f.DelayMS <= 0 {
		return fmt.Errorf("delay mode needs delayMs > 0")
	}
	s.mu.Lock()
	s.failures = append(s.failures, f)
	s.mu.Unlock()
	return nil
}

// Reset clears queued failures and the request log.
func (s *Server) Reset() {
	s.mu.Lock()
	s.failures, s.log = nil, nil
	s.mu.Unlock()
}

// Requests returns a copy of the request log.
func (s *Server) Requests() []RequestLog {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]RequestLog(nil), s.log...)
}

// takeFailure pops one use of the first queued failure that matches model.
func (s *Server) takeFailure(model string) *Failure {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.failures {
		f := &s.failures[i]
		if f.Model != "" && f.Model != model {
			continue
		}
		out := *f
		f.Count--
		if f.Count == 0 {
			s.failures = append(s.failures[:i], s.failures[i+1:]...)
		}
		return &out
	}
	return nil
}

func (s *Server) record(model, kind string, status int) {
	s.mu.Lock()
	s.log = append(s.log, RequestLog{Model: model, Kind: kind, Status: status})
	s.mu.Unlock()
}

var pathRe = regexp.MustCompile(`^/v1/(?:projects/[^/]+/locations/[^/]+/)?publishers/google/models/([^/:]+):generateContent$`)

// request mirrors the parts of the generateContent body that the fake reads.
type request struct {
	Contents []struct {
		Role  string `json:"role"`
		Parts []struct {
			Text       string `json:"text"`
			InlineData *struct {
				MimeType string `json:"mimeType"`
				Data     []byte `json:"data"`
			} `json:"inlineData"`
		} `json:"parts"`
	} `json:"contents"`
	SystemInstruction *struct {
		Parts []struct {
			Text string `json:"text"`
		} `json:"parts"`
	} `json:"systemInstruction"`
	GenerationConfig struct {
		ResponseSchema map[string]any `json:"responseSchema"`
	} `json:"generationConfig"`
}

func (s *Server) generate(w http.ResponseWriter, r *http.Request) {
	m := pathRe.FindStringSubmatch(r.URL.Path)
	if m == nil {
		s.record("", "invalid", 404)
		apiError(w, 404, "NOT_FOUND", "unknown path "+r.URL.Path)
		return
	}
	model := m[1]
	if r.Method != http.MethodPost {
		s.record(model, "invalid", 405)
		apiError(w, 405, "METHOD_NOT_ALLOWED", "use POST")
		return
	}
	if tok := s.opts.RequireToken; tok != "" {
		express := !strings.Contains(r.URL.Path, "/projects/")
		key := r.Header.Get("x-goog-api-key")
		if key == "" {
			key = r.URL.Query().Get("key")
		}
		ok := r.Header.Get("Authorization") == "Bearer "+tok || (express && key != "")
		if !ok {
			s.record(model, "invalid", 401)
			apiError(w, 401, "UNAUTHENTICATED", "missing or wrong bearer token")
			return
		}
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 32<<20))
	if err != nil {
		s.record(model, "invalid", 400)
		apiError(w, 400, "INVALID_ARGUMENT", "cannot read body")
		return
	}
	var req request
	if err := json.Unmarshal(body, &req); err != nil {
		s.record(model, "invalid", 400)
		apiError(w, 400, "INVALID_ARGUMENT", "body is not valid JSON")
		return
	}
	if len(req.Contents) == 0 || len(req.Contents[len(req.Contents)-1].Parts) == 0 {
		s.record(model, "invalid", 400)
		apiError(w, 400, "INVALID_ARGUMENT", "contents must not be empty")
		return
	}
	kind, text := s.answer(req)

	if f := s.takeFailure(model); f != nil {
		switch f.Mode {
		case Mode429:
			s.record(model, kind, 429)
			apiError(w, 429, "RESOURCE_EXHAUSTED", "injected: quota exceeded")
			return
		case Mode500:
			s.record(model, kind, 500)
			apiError(w, 500, "INTERNAL", "injected: internal error")
			return
		case Mode503:
			s.record(model, kind, 503)
			apiError(w, 503, "UNAVAILABLE", "injected: service unavailable")
			return
		case Mode400:
			s.record(model, kind, 400)
			apiError(w, 400, "INVALID_ARGUMENT", "injected: bad request")
			return
		case ModeEmpty:
			s.record(model, kind, 200)
			writeJSON(w, 200, map[string]any{"candidates": []any{}})
			return
		case ModeBlocked:
			s.record(model, kind, 200)
			writeJSON(w, 200, map[string]any{"candidates": []any{map[string]any{"content": map[string]any{"role": "model", "parts": []any{}}, "finishReason": "SAFETY"}}})
			return
		case ModeInvalidJSON:
			text = "this is {not json"
		case ModeDelay:
			select {
			case <-time.After(time.Duration(f.DelayMS) * time.Millisecond):
			case <-r.Context().Done():
				s.record(model, kind, 499)
				return
			}
		}
	}
	s.record(model, kind, 200)
	writeJSON(w, 200, map[string]any{
		"candidates": []any{map[string]any{
			"content":      map[string]any{"role": "model", "parts": []any{map[string]any{"text": text}}},
			"finishReason": "STOP",
		}},
		"modelVersion": model + "-fake",
	})
}

var langRe = regexp.MustCompile(`preferred language is ([a-z]{2,3}-[A-Z]{2})`)

// answer decides the request kind and the canned text for it.
func (s *Server) answer(req request) (kind, text string) {
	var prompt strings.Builder
	var audio []byte
	hasAudio := false
	for _, c := range req.Contents {
		for _, p := range c.Parts {
			prompt.WriteString(p.Text)
			prompt.WriteString("\n")
			if p.InlineData != nil {
				hasAudio, audio = true, p.InlineData.Data
			}
		}
	}
	if hasAudio {
		f := pickFixture(audio, prompt.String())
		b, _ := json.Marshal(map[string]any{"language": f.Language, "lines": emptyIfNil(f.Lines)})
		return "transcribe", string(b)
	}
	if props, _ := req.GenerationConfig.ResponseSchema["properties"].(map[string]any); props != nil && props["khata"] != nil {
		p := prompt.String()
		for _, f := range fixtures.All() {
			if tr := f.Transcript(); tr != "" && strings.Contains(p, strings.TrimSpace(tr)) {
				b, _ := json.Marshal(f.Expected)
				return "extract", string(b)
			}
		}
		return "extract", `{"khata":[],"demand":[],"feedback":[]}`
	}
	sys := ""
	if req.SystemInstruction != nil {
		for _, p := range req.SystemInstruction.Parts {
			sys += p.Text
		}
	}
	n := strings.Count(sys, "\n")
	return "chat", fmt.Sprintf("[fake-gemini] This is a test answer, not a model answer. I received %d lines of shop data.", n)
}

func emptyIfNil[T any](v []T) []T {
	if v == nil {
		return []T{}
	}
	return v
}

// pickFixture selects the fixture for an audio payload (see package doc for the order).
func pickFixture(audio []byte, prompt string) fixtures.Fixture {
	all := fixtures.All()
	if strings.HasPrefix(string(audio), fixtures.MarkerPrefix) {
		name := strings.TrimSpace(strings.TrimPrefix(string(audio), fixtures.MarkerPrefix))
		if f, ok := fixtures.ByName(name); ok {
			return f
		}
		// Unknown marker: behave like silence, never like a random conversation.
		f, _ := fixtures.ByName("no-speech")
		return f
	}
	if m := langRe.FindStringSubmatch(prompt); m != nil {
		for _, f := range all {
			if f.Language == m[1] && len(f.Lines) > 0 {
				return f
			}
		}
	}
	h := sha256.Sum256(audio)
	speaking := make([]fixtures.Fixture, 0, len(all))
	for _, f := range all {
		if len(f.Lines) > 0 {
			speaking = append(speaking, f)
		}
	}
	return speaking[int(h[0])%len(speaking)]
}

func (s *Server) adminFailures(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		apiError(w, 405, "METHOD_NOT_ALLOWED", "use POST")
		return
	}
	var f Failure
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&f); err != nil {
		apiError(w, 400, "INVALID_ARGUMENT", "body must be JSON")
		return
	}
	if err := s.Inject(f); err != nil {
		apiError(w, 400, "INVALID_ARGUMENT", err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"queued": f})
}

func (s *Server) adminReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		apiError(w, 405, "METHOD_NOT_ALLOWED", "use POST")
		return
	}
	s.Reset()
	writeJSON(w, 200, map[string]any{"reset": true})
}

func (s *Server) adminRequests(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]any{"requests": emptyIfNil(s.Requests())})
}

// apiError writes the Google API error shape: {"error":{"code","message","status"}}.
func apiError(w http.ResponseWriter, code int, status, msg string) {
	writeJSON(w, code, map[string]any{"error": map[string]any{"code": code, "message": msg, "status": status}})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
