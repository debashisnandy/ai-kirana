// Package gemini is a small stdlib-only client for Gemini on Gemini Enterprise Agent Platform
// (Vertex AI API surface). It calls the regional endpoint (asia-south1 by default, ADR-002) and
// never falls back to sample data: errors are returned to the caller (ADR-016, ADR-036).
//
// Every outside dependency is injectable so the package is unit-testable without a network
// (execution-plan §2.1): the HTTP transport (Doer), the credentials (TokenSource) and the wait
// between retries (Sleeper). New fills sensible defaults.
//
// Error classes (ADR-016):
//   - Temporary: HTTP 429/503 and transport failures. Generate retries these at most twice,
//     waiting for Retry-After when the server sends it.
//   - Permanent: every other HTTP status, an empty or blocked answer (ErrEmpty, ErrBlocked),
//     a truncated answer (ErrTruncated) and an undecodable body. Never retried here.
//
// Use IsTemporary(err) to classify an error returned by this package.
package gemini

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"voice-book-keeper/backend/internal/config"
)

// Config is the Gemini section of the backend config (internal/config reads the environment;
// this package never does). Model names are configuration (ADR-004).
type Config = config.Gemini

// Doer sends an HTTP request. *http.Client satisfies it.
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// Sleeper waits for d or until ctx ends, returning ctx.Err() in the second case. Tests inject a
// fake so retry tests do not wait in real time.
type Sleeper func(ctx context.Context, d time.Duration) error

// RealSleep is the production Sleeper.
func RealSleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Retry policy (ADR-016 in-process layer).
const (
	MaxRetries    = 2                // extra attempts after the first one
	MaxRetryAfter = 30 * time.Second // a longer Retry-After is capped (the caller's ctx still rules)
)

// backoff is the wait before retry n (1-based) when the server sends no Retry-After.
func backoff(n int) time.Duration { return time.Duration(n*n) * 2 * time.Second }

// Client calls generateContent. Create it with New.
type Client struct {
	Cfg    Config
	HTTP   Doer
	Tokens TokenSource
	Sleep  Sleeper
}

// Option changes a default of New.
type Option func(*Client)

// WithHTTP sets the transport.
func WithHTTP(d Doer) Option { return func(c *Client) { c.HTTP = d } }

// WithTokenSource sets the credential source used when Cfg.Project is set.
func WithTokenSource(ts TokenSource) Option { return func(c *Client) { c.Tokens = ts } }

// WithSleeper sets the retry wait (tests).
func WithSleeper(s Sleeper) Option { return func(c *Client) { c.Sleep = s } }

// New returns a client. Defaults: *http.Client with a 5 min timeout (one shop day of text fits
// well within it); tokens from Cfg.StaticToken if set, else the GCE/Cloud Run metadata server
// (cached); RealSleep.
func New(cfg Config, opts ...Option) *Client {
	c := &Client{Cfg: cfg, HTTP: &http.Client{Timeout: 5 * time.Minute}, Sleep: RealSleep}
	for _, o := range opts {
		o(c)
	}
	if c.Tokens == nil {
		if cfg.StaticToken != "" {
			c.Tokens = StaticToken(cfg.StaticToken)
		} else {
			c.Tokens = NewCachedTokenSource(MetadataTokenSource{HTTP: c.HTTP}, time.Now)
		}
	}
	return c
}

// Part is one content part: text or inline data (audio).
type Part struct {
	Text       string      `json:"text,omitempty"`
	InlineData *InlineData `json:"inlineData,omitempty"`
}

// InlineData is base64 data in the request (encoding/json base64-encodes []byte).
type InlineData struct {
	MimeType string `json:"mimeType"`
	Data     []byte `json:"data"`
}

// Content is one turn of the conversation.
type Content struct {
	Role  string `json:"role,omitempty"`
	Parts []Part `json:"parts"`
}

// Request is the subset of generateContent that this product uses.
type Request struct {
	System   string
	Contents []Content
	Schema   map[string]any // responseSchema; nil means plain text
	Temp     float64
}

// StatusError is a non-2xx HTTP answer. Body is truncated to 500 bytes on a rune boundary.
type StatusError struct {
	Code       int
	Body       string
	RetryAfter time.Duration // from the Retry-After header; 0 if absent or invalid
}

func (e *StatusError) Error() string { return fmt.Sprintf("gemini: status %d: %s", e.Code, e.Body) }

// Temporary reports whether a retry may succeed. It matches the retry policy of Generate
// exactly: only 429 (quota) and 503 (unavailable). Other 5xx are permanent for this attempt; the
// next pipeline run (Pub/Sub redelivery in production) can still succeed.
func (e *StatusError) Temporary() bool { return e.Code == 429 || e.Code == 503 }

// TransportError is a failure before any HTTP answer (refused connection, reset, timeout of
// the HTTP client). The text never contains the URL. Temporary.
type TransportError struct{ Err error }

func (e *TransportError) Error() string   { return "gemini: transport: " + e.Err.Error() }
func (e *TransportError) Unwrap() error   { return e.Err }
func (e *TransportError) Temporary() bool { return true }

// Permanent answers: never retried.
var (
	// ErrEmpty: no candidate or no text. Repeating the same input gives the same answer.
	ErrEmpty = errors.New("gemini: empty or blocked response")
	// ErrBlocked: the answer was blocked (safety, recitation, ...). errors.Is(err, ErrEmpty) is
	// also true, so callers that only know ErrEmpty keep working.
	ErrBlocked = fmt.Errorf("%w (blocked)", ErrEmpty)
	// ErrTruncated: the model stopped at MAX_TOKENS; partial JSON or text must not be used.
	ErrTruncated = errors.New("gemini: response truncated (MAX_TOKENS)")
)

// IsTemporary reports whether err (from this package) may succeed on retry.
func IsTemporary(err error) bool {
	var t interface{ Temporary() bool }
	return errors.As(err, &t) && t.Temporary()
}

// url builds the generateContent URL. Cfg.Endpoint (fake server, tests) replaces only the
// scheme and host; the path is the same as the real API so the fake validates it.
func (c *Client) url(model string) string {
	loc := c.Cfg.Location
	base := "https://aiplatform.googleapis.com"
	if loc != "global" {
		base = "https://" + loc + "-aiplatform.googleapis.com"
	}
	if c.Cfg.Endpoint != "" {
		base = c.Cfg.Endpoint
	}
	m := url.PathEscape(model)
	if c.Cfg.Project == "" {
		// Express mode: no project path. The key goes in the x-goog-api-key header, never in
		// the URL, because URLs appear in transport errors and logs.
		return fmt.Sprintf("%s/v1/publishers/google/models/%s:generateContent", base, m)
	}
	return fmt.Sprintf("%s/v1/projects/%s/locations/%s/publishers/google/models/%s:generateContent",
		base, url.PathEscape(c.Cfg.Project), url.PathEscape(loc), m)
}

// Generate calls generateContent and returns the text of the first candidate.
//
// Temporary errors are retried at most MaxRetries times. The wait is the server's Retry-After
// (capped at MaxRetryAfter) or the backoff 2 s, 8 s. A cancelled ctx stops at once and returns
// ctx.Err(). Permanent errors return after one call.
func (c *Client) Generate(ctx context.Context, model string, r Request) (string, error) {
	body := map[string]any{"contents": r.Contents}
	if r.System != "" {
		body["systemInstruction"] = Content{Parts: []Part{{Text: r.System}}}
	}
	gen := map[string]any{"temperature": r.Temp}
	if r.Schema != nil {
		gen["responseMimeType"] = "application/json"
		gen["responseSchema"] = r.Schema
	}
	body["generationConfig"] = gen
	payload, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	var last error
	for attempt := 0; attempt <= MaxRetries; attempt++ {
		if attempt > 0 {
			wait := backoff(attempt)
			var se *StatusError
			if errors.As(last, &se) && se.RetryAfter > 0 {
				wait = min(se.RetryAfter, MaxRetryAfter)
			}
			if err := c.Sleep(ctx, wait); err != nil {
				return "", err
			}
		}
		text, err := c.once(ctx, model, payload)
		if err == nil {
			return text, nil
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		last = err
		if !IsTemporary(err) {
			return "", err
		}
	}
	return "", last
}

// once performs one HTTP call and decodes the answer.
func (c *Client) once(ctx context.Context, model string, payload []byte) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", c.url(model), bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Cfg.Project == "" && c.Cfg.APIKey != "" {
		req.Header.Set("x-goog-api-key", c.Cfg.APIKey)
	}
	if c.Cfg.Project != "" {
		tok, err := c.Tokens.Token(ctx)
		if err != nil {
			return "", err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("x-goog-user-project", c.Cfg.Project)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		// Report the cause without the URL (*url.Error includes it).
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return "", &TransportError{Err: err}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return "", &TransportError{Err: err}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if resp.StatusCode == http.StatusUnauthorized {
			// The token was refused (expired or revoked): drop it so the next call fetches a new
			// one instead of failing with the same token until the cache expires (D-30).
			if inv, ok := c.Tokens.(interface{ Invalidate() }); ok {
				inv.Invalidate()
			}
		}
		return "", &StatusError{Code: resp.StatusCode, Body: truncate(string(raw), 500), RetryAfter: parseRetryAfter(resp.Header.Get("Retry-After"), time.Now())}
	}
	return decodeText(raw)
}

// decodeText extracts the candidate text and applies the finishReason rules.
func decodeText(raw []byte) (string, error) {
	var out struct {
		Candidates []struct {
			Content      Content `json:"content"`
			FinishReason string  `json:"finishReason"`
		} `json:"candidates"`
		PromptFeedback struct {
			BlockReason string `json:"blockReason"`
		} `json:"promptFeedback"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("gemini: decode response: %w", err)
	}
	if out.PromptFeedback.BlockReason != "" {
		return "", fmt.Errorf("%w: prompt %s", ErrBlocked, out.PromptFeedback.BlockReason)
	}
	if len(out.Candidates) == 0 {
		return "", ErrEmpty
	}
	cand := out.Candidates[0]
	switch cand.FinishReason {
	case "", "STOP", "FINISH_REASON_UNSPECIFIED":
	case "MAX_TOKENS":
		return "", ErrTruncated
	default: // SAFETY, RECITATION, BLOCKLIST, PROHIBITED_CONTENT, SPII, OTHER, ...
		return "", fmt.Errorf("%w: %s", ErrBlocked, cand.FinishReason)
	}
	var sb strings.Builder
	for _, p := range cand.Content.Parts {
		sb.WriteString(p.Text)
	}
	if strings.TrimSpace(sb.String()) == "" {
		return "", ErrEmpty
	}
	return sb.String(), nil
}

// parseRetryAfter reads delay-seconds or an HTTP date. Invalid or past values give 0.
func parseRetryAfter(v string, now time.Time) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if s, err := strconv.ParseInt(v, 10, 64); err == nil || errors.Is(err, strconv.ErrRange) {
		if s <= 0 {
			return 0
		}
		// Cap before multiplying: a huge value must not overflow into a tiny wait (D-31).
		if s > int64(MaxRetryAfter/time.Second) {
			return MaxRetryAfter
		}
		return time.Duration(s) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil && t.After(now) {
		return t.Sub(now)
	}
	return 0
}

// truncate cuts s to at most n bytes without splitting a UTF-8 character.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}
