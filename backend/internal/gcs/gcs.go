// Package gcs is a small Cloud Storage client over the JSON API, V4 signed URLs signed through
// IAM signBlob, and an in-memory fake.
//
// Responsibility: put, open, stat and delete objects in one bucket, and sign upload and playback
// URLs (ADR-008). The REST client also talks to fake-gcs-server (Endpoint "http://host:port",
// no token).
//
// It never logs object contents, and never holds a service account key: signatures come from
// the IAM Credentials API.
package gcs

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
	"sync"
	"time"
)

// Doer sends an HTTP request. *http.Client satisfies it.
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// TokenSource returns an OAuth access token. Nil on Client means no token (fake-gcs-server).
type TokenSource interface {
	Token(ctx context.Context) (string, error)
}

// ErrNotExist is returned for a missing object.
var ErrNotExist = errors.New("gcs: object does not exist")

// StatusError is a non-2xx answer other than 404.
type StatusError struct {
	Code int
	Op   string
}

func (e *StatusError) Error() string { return fmt.Sprintf("gcs: %s: status %d", e.Op, e.Code) }

// Temporary is true for 408, 429 and 5xx.
func (e *StatusError) Temporary() bool { return e.Code == 408 || e.Code == 429 || e.Code >= 500 }

// Attrs are the object facts services need.
type Attrs struct {
	Size        int64
	ContentType string
	Updated     time.Time
}

// Store is what services depend on. *Client and *Fake implement it.
type Store interface {
	Put(ctx context.Context, object, contentType string, data []byte) error
	Open(ctx context.Context, object string) (io.ReadCloser, error)
	Stat(ctx context.Context, object string) (Attrs, error)
	Delete(ctx context.Context, object string) error
}

// Client is the JSON API client for one bucket.
type Client struct {
	Bucket   string
	Endpoint string // default https://storage.googleapis.com
	HTTP     Doer
	Tokens   TokenSource
}

func (c *Client) base() string {
	if c.Endpoint == "" {
		return "https://storage.googleapis.com"
	}
	return strings.TrimRight(c.Endpoint, "/")
}

func (c *Client) do(ctx context.Context, op, method, u, contentType string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c.Tokens != nil {
		tok, err := c.Tokens.Token(ctx)
		if err != nil {
			return nil, fmt.Errorf("gcs: token: %w", err)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gcs: %s: %w", op, err)
	}
	if resp.StatusCode == http.StatusNotFound {
		resp.Body.Close()
		return nil, ErrNotExist
	}
	if resp.StatusCode/100 != 2 {
		resp.Body.Close()
		return nil, &StatusError{Code: resp.StatusCode, Op: op}
	}
	return resp, nil
}

func (c *Client) objectURL(object string) string {
	return c.base() + "/storage/v1/b/" + url.PathEscape(c.Bucket) + "/o/" + url.PathEscape(object)
}

// Put writes the whole object (simple media upload).
func (c *Client) Put(ctx context.Context, object, contentType string, data []byte) error {
	u := c.base() + "/upload/storage/v1/b/" + url.PathEscape(c.Bucket) + "/o?uploadType=media&name=" + url.QueryEscape(object)
	resp, err := c.do(ctx, "put", http.MethodPost, u, contentType, bytes.NewReader(data))
	if err != nil {
		return err
	}
	io.Copy(io.Discard, resp.Body)
	return resp.Body.Close()
}

// Open streams the object's bytes. The caller closes the reader.
func (c *Client) Open(ctx context.Context, object string) (io.ReadCloser, error) {
	resp, err := c.do(ctx, "open", http.MethodGet, c.objectURL(object)+"?alt=media", "", nil)
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

// Stat returns the object's size, content type and update time.
func (c *Client) Stat(ctx context.Context, object string) (Attrs, error) {
	resp, err := c.do(ctx, "stat", http.MethodGet, c.objectURL(object), "", nil)
	if err != nil {
		return Attrs{}, err
	}
	defer resp.Body.Close()
	var m struct {
		Size        string    `json:"size"`
		ContentType string    `json:"contentType"`
		Updated     time.Time `json:"updated"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&m); err != nil {
		return Attrs{}, fmt.Errorf("gcs: stat: decode: %w", err)
	}
	size, err := strconv.ParseInt(m.Size, 10, 64)
	if err != nil {
		return Attrs{}, fmt.Errorf("gcs: stat: size %q", m.Size)
	}
	return Attrs{Size: size, ContentType: m.ContentType, Updated: m.Updated}, nil
}

// Delete removes the object. A missing object is not an error (deletes are retried).
func (c *Client) Delete(ctx context.Context, object string) error {
	resp, err := c.do(ctx, "delete", http.MethodDelete, c.objectURL(object), "", nil)
	if errors.Is(err, ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

// Fake is an in-memory Store for unit tests.
type Fake struct {
	mu   sync.Mutex
	objs map[string]fakeObj
	Now  func() time.Time
}

type fakeObj struct {
	data        []byte
	contentType string
	updated     time.Time
}

// NewFake returns an empty fake store.
func NewFake() *Fake { return &Fake{objs: map[string]fakeObj{}, Now: time.Now} }

func (f *Fake) Put(_ context.Context, object, contentType string, data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.objs[object] = fakeObj{append([]byte(nil), data...), contentType, f.Now()}
	return nil
}

func (f *Fake) Open(_ context.Context, object string) (io.ReadCloser, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, ok := f.objs[object]
	if !ok {
		return nil, ErrNotExist
	}
	return io.NopCloser(bytes.NewReader(o.data)), nil
}

func (f *Fake) Stat(_ context.Context, object string) (Attrs, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, ok := f.objs[object]
	if !ok {
		return Attrs{}, ErrNotExist
	}
	return Attrs{Size: int64(len(o.data)), ContentType: o.contentType, Updated: o.updated}, nil
}

func (f *Fake) Delete(_ context.Context, object string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.objs, object)
	return nil
}

// Objects lists the stored object names (for test assertions).
func (f *Fake) Objects() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, 0, len(f.objs))
	for k := range f.objs {
		out = append(out, k)
	}
	return out
}
