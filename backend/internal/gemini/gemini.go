// Package gemini is a small stdlib-only client for Gemini on Gemini Enterprise Agent Platform
// (Vertex AI API surface). It calls the regional endpoint (asia-south1 by default, ADR-002) and
// never falls back to sample data: errors are returned to the caller (ADR-016, ADR-036).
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
	"os/exec"
	"strings"
	"sync"
	"time"

	"voice-book-keeper/backend/internal/config"
)

// Config is the Gemini section of the backend config (internal/config reads the environment;
// this package never does). Model names are configuration (ADR-004).
type Config = config.Gemini

type Client struct {
	Cfg  Config
	HTTP *http.Client

	mu      sync.Mutex
	token   string
	expires time.Time
}

func New(cfg Config) *Client {
	return &Client{Cfg: cfg, HTTP: &http.Client{Timeout: 5 * time.Minute}}
}

// Part is one content part: text or inline data (audio).
type Part struct {
	Text       string      `json:"text,omitempty"`
	InlineData *InlineData `json:"inlineData,omitempty"`
}
type InlineData struct {
	MimeType string `json:"mimeType"`
	Data     []byte `json:"data"` // encoding/json base64-encodes []byte
}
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

// StatusError carries the HTTP status so callers can classify errors (ADR-016).
type StatusError struct {
	Code int
	Body string
}

func (e *StatusError) Error() string { return fmt.Sprintf("gemini: status %d: %s", e.Code, e.Body) }

// Temporary reports whether a retry may succeed (429, 5xx).
func (e *StatusError) Temporary() bool { return e.Code == 429 || e.Code >= 500 }

// ErrEmpty is returned for an empty or safety-blocked response: permanent for this input.
var ErrEmpty = errors.New("gemini: empty or blocked response")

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
	if c.Cfg.APIKey != "" && c.Cfg.Project == "" {
		// Express mode: no project path. The key goes in the x-goog-api-key header, never in
		// the URL, because URLs appear in transport errors and logs.
		return fmt.Sprintf("%s/v1/publishers/google/models/%s:generateContent", base, model)
	}
	return fmt.Sprintf("%s/v1/projects/%s/locations/%s/publishers/google/models/%s:generateContent", base, c.Cfg.Project, loc, model)
}

// accessToken: static token (fake server/tests), then the Cloud Run / GKE metadata server, then
// gcloud (local dev). P2 moves these behind a TokenSource interface.
func (c *Client) accessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Cfg.StaticToken != "" {
		return c.Cfg.StaticToken, nil
	}
	if c.token != "" && time.Now().Before(c.expires) {
		return c.token, nil
	}
	mctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(mctx, "GET", "http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/token", nil)
	req.Header.Set("Metadata-Flavor", "Google")
	if resp, err := http.DefaultClient.Do(req); err == nil {
		defer resp.Body.Close()
		var tok struct {
			AccessToken string `json:"access_token"`
			ExpiresIn   int    `json:"expires_in"`
		}
		if resp.StatusCode == 200 && json.NewDecoder(resp.Body).Decode(&tok) == nil && tok.AccessToken != "" {
			c.token, c.expires = tok.AccessToken, time.Now().Add(time.Duration(tok.ExpiresIn-60)*time.Second)
			return c.token, nil
		}
	}
	out, err := exec.CommandContext(ctx, "gcloud", "auth", "print-access-token").Output()
	if err != nil {
		return "", fmt.Errorf("gemini: no credentials (metadata server, GOOGLE_ACCESS_TOKEN, gcloud): %w", err)
	}
	c.token, c.expires = strings.TrimSpace(string(out)), time.Now().Add(45*time.Minute)
	return c.token, nil
}

// Generate calls generateContent and returns the text of the first candidate.
// It retries at most twice, only for 429/503, after a short wait (ADR-016 in-process layer).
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
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(time.Duration(attempt*attempt) * 2 * time.Second):
			}
		}
		text, err := c.once(ctx, model, payload)
		if err == nil {
			return text, nil
		}
		last = err
		var se *StatusError
		if !errors.As(err, &se) || (se.Code != 429 && se.Code != 503) {
			return "", err
		}
	}
	return "", last
}

func (c *Client) once(ctx context.Context, model string, payload []byte) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", c.url(model), bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Cfg.APIKey != "" && c.Cfg.Project == "" {
		req.Header.Set("x-goog-api-key", c.Cfg.APIKey)
	}
	if c.Cfg.Project != "" {
		tok, err := c.accessToken(ctx)
		if err != nil {
			return "", err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("x-goog-user-project", c.Cfg.Project)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		// Report the cause without the URL (*url.Error includes it). Treated as temporary.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return "", &StatusError{Code: 503, Body: "transport: " + err.Error()}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 300 {
		b := string(raw)
		if len(b) > 500 {
			b = b[:500]
		}
		return "", &StatusError{Code: resp.StatusCode, Body: b}
	}
	var out struct {
		Candidates []struct {
			Content      Content `json:"content"`
			FinishReason string  `json:"finishReason"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("gemini: decode response: %w", err)
	}
	if len(out.Candidates) == 0 {
		return "", ErrEmpty
	}
	var sb strings.Builder
	for _, p := range out.Candidates[0].Content.Parts {
		sb.WriteString(p.Text)
	}
	if strings.TrimSpace(sb.String()) == "" {
		return "", ErrEmpty
	}
	return sb.String(), nil
}
