package gemini

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// TokenSource returns an OAuth access token for Gemini Enterprise Agent Platform.
type TokenSource interface {
	Token(ctx context.Context) (string, error)
}

// TokenFunc adapts a function to TokenSource (used by cmd/server for the dev-only gcloud source).
type TokenFunc func(ctx context.Context) (string, error)

func (f TokenFunc) Token(ctx context.Context) (string, error) { return f(ctx) }

// StaticToken always returns the same token. For the fake server and tests only.
type StaticToken string

func (s StaticToken) Token(context.Context) (string, error) {
	if s == "" {
		return "", errors.New("gemini: empty static token")
	}
	return string(s), nil
}

// MetadataURL is the token endpoint of the GCE / Cloud Run / GKE metadata server.
const MetadataURL = "http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/token"

// MetadataTokenSource fetches the service account token from the metadata server. Use it
// through NewCachedTokenSource; it does not cache by itself.
type MetadataTokenSource struct {
	HTTP Doer
	URL  string // default MetadataURL
}

// expiringToken is implemented by sources that know the token lifetime.
type expiringToken interface {
	tokenWithExpiry(ctx context.Context) (string, time.Duration, error)
}

func (m MetadataTokenSource) Token(ctx context.Context) (string, error) {
	t, _, err := m.tokenWithExpiry(ctx)
	return t, err
}

func (m MetadataTokenSource) tokenWithExpiry(ctx context.Context) (string, time.Duration, error) {
	u := m.URL
	if u == "" {
		u = MetadataURL
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Metadata-Flavor", "Google")
	resp, err := m.HTTP.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return "", 0, fmt.Errorf("gemini: metadata server unreachable: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", 0, fmt.Errorf("gemini: metadata server status %d", resp.StatusCode)
	}
	var tok struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tok); err != nil || tok.AccessToken == "" {
		return "", 0, errors.New("gemini: metadata server returned no token")
	}
	return tok.AccessToken, time.Duration(tok.ExpiresIn) * time.Second, nil
}

// FirstOf tries each source in order and returns the first token. The error lists every
// failure. Used for "metadata server, else gcloud" in local development.
// The result keeps the token lifetime of the source that answered, so a cache around it
// expires metadata-server tokens on time (D-30).
func FirstOf(sources ...TokenSource) TokenSource { return firstOf(sources) }

type firstOf []TokenSource

func (f firstOf) Token(ctx context.Context) (string, error) {
	t, _, err := f.tokenWithExpiry(ctx)
	return t, err
}

// tokenWithExpiry returns the lifetime reported by the answering source, or 0 if it reports none.
func (f firstOf) tokenWithExpiry(ctx context.Context) (string, time.Duration, error) {
	errs := []error{}
	for _, s := range f {
		var (
			t    string
			life time.Duration
			err  error
		)
		if e, ok := s.(expiringToken); ok {
			t, life, err = e.tokenWithExpiry(ctx)
		} else {
			t, err = s.Token(ctx)
		}
		if err == nil && t != "" {
			if _, ok := s.(expiringToken); !ok {
				life = DefaultTokenLifetime
			}
			return t, life, nil
		}
		if err == nil {
			err = errors.New("empty token")
		}
		errs = append(errs, err)
	}
	if len(errs) == 0 {
		errs = append(errs, errors.New("no token sources configured"))
	}
	return "", 0, fmt.Errorf("gemini: no credentials: %w", errors.Join(errs...)) // D-43
}

// CachedTokenSource reuses a token until one minute before it expires. A token whose reported
// lifetime is a minute or less (or zero/negative) is used once and not cached. Invalidate drops
// the cached token (the client calls it on HTTP 401). Safe for concurrent use.
type CachedTokenSource struct {
	src     TokenSource
	now     func() time.Time
	mu      sync.Mutex
	token   string
	expires time.Time
}

// DefaultTokenLifetime is assumed when the source does not report one.
const DefaultTokenLifetime = 45 * time.Minute

// NewCachedTokenSource wraps src. now is injectable for tests (time.Now in production).
func NewCachedTokenSource(src TokenSource, now func() time.Time) *CachedTokenSource {
	return &CachedTokenSource{src: src, now: now}
}

func (c *CachedTokenSource) Token(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && c.now().Before(c.expires) {
		return c.token, nil
	}
	var (
		tok  string
		life = DefaultTokenLifetime
		err  error
	)
	if e, ok := c.src.(expiringToken); ok {
		// The source's own lifetime, even if zero or negative: never trust a token longer than
		// its issuer said (D-30).
		tok, life, err = e.tokenWithExpiry(ctx)
	} else {
		tok, err = c.src.Token(ctx)
	}
	if err != nil {
		return "", err
	}
	c.token, c.expires = tok, c.now().Add(life-time.Minute)
	if life <= time.Minute {
		c.token = "" // too short to reuse safely
	}
	return tok, nil
}

// Invalidate drops the cached token so the next Token call fetches a new one.
func (c *CachedTokenSource) Invalidate() {
	c.mu.Lock()
	c.token = ""
	c.mu.Unlock()
}
