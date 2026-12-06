package gcs

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Signer signs bytes as a Google service account. IAMSigner (IAM Credentials signBlob) is the
// production one: the gateway has no private key, only roles/iam.serviceAccountTokenCreator on
// itself (execution-plan P16).
type Signer interface {
	Email() string
	SignBlob(ctx context.Context, payload []byte) ([]byte, error)
}

// MaxSignedURLExpiry is the V4 limit (7 days).
const MaxSignedURLExpiry = 7 * 24 * time.Hour

// SignOptions describe one V4 signed URL.
type SignOptions struct {
	Method  string // GET, PUT, POST, DELETE, HEAD
	Bucket  string
	Object  string
	Expires time.Duration // 1 s – 7 days
	// Headers the client must send with exactly these values (e.g. Content-Type,
	// x-goog-content-length-range). They become signed headers.
	Headers map[string]string
	Query   map[string]string
	Now     time.Time // signing time (inject a clock; zero is refused)
	Host    string    // default storage.googleapis.com
	Scheme  string    // default https
}

const (
	defaultHost = "storage.googleapis.com"
	algorithm   = "GOOG4-RSA-SHA256"
)

// SignedURL builds a V4 signed URL (path style). The signature comes from s, so no key ever
// sits in the pod.
func SignedURL(ctx context.Context, s Signer, o SignOptions) (string, error) {
	_, toSign, rawURL, err := buildV4(s.Email(), o)
	if err != nil {
		return "", err
	}
	sig, err := s.SignBlob(ctx, []byte(toSign))
	if err != nil {
		return "", fmt.Errorf("gcs: sign: %w", err)
	}
	return rawURL + "&X-Goog-Signature=" + hex.EncodeToString(sig), nil
}

var spaces = regexp.MustCompile(`\s+`)

// buildV4 returns the canonical request, the string to sign and the URL without signature.
func buildV4(email string, o SignOptions) (string, string, string, error) {
	switch o.Method {
	case "GET", "PUT", "POST", "DELETE", "HEAD":
	default:
		return "", "", "", fmt.Errorf("gcs: method %q", o.Method)
	}
	if o.Bucket == "" {
		return "", "", "", errors.New("gcs: bucket is empty")
	}
	if o.Expires < time.Second || o.Expires > MaxSignedURLExpiry {
		return "", "", "", fmt.Errorf("gcs: expiry %s outside 1 s – 7 days", o.Expires)
	}
	if o.Now.IsZero() {
		return "", "", "", errors.New("gcs: signing time is zero")
	}
	if email == "" {
		return "", "", "", errors.New("gcs: signer has no email")
	}
	host := o.Host
	if host == "" {
		host = defaultHost
	}
	scheme := o.Scheme
	if scheme == "" {
		scheme = "https"
	}
	now := o.Now.UTC()
	stamp := now.Format("20060102T150405Z")
	scope := now.Format("20060102") + "/auto/storage/goog4_request"

	headers := map[string]string{"host": host}
	for k, v := range o.Headers {
		headers[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(spaces.ReplaceAllString(v, " "))
	}
	names := make([]string, 0, len(headers))
	for k := range headers {
		names = append(names, k)
	}
	sort.Strings(names)
	var canonHeaders strings.Builder
	for _, n := range names {
		canonHeaders.WriteString(n + ":" + headers[n] + "\n")
	}
	signedHeaders := strings.Join(names, ";")

	q := map[string]string{
		"X-Goog-Algorithm":     algorithm,
		"X-Goog-Credential":    email + "/" + scope,
		"X-Goog-Date":          stamp,
		"X-Goog-Expires":       fmt.Sprint(int64(o.Expires / time.Second)),
		"X-Goog-SignedHeaders": signedHeaders,
	}
	for k, v := range o.Query {
		q[k] = v
	}
	type kv struct{ k, v string }
	enc := make([]kv, 0, len(q))
	for k, v := range q {
		enc = append(enc, kv{encode(k, false), encode(v, false)})
	}
	sort.Slice(enc, func(i, j int) bool { return enc[i].k < enc[j].k })
	parts := make([]string, len(enc))
	for i, e := range enc {
		parts[i] = e.k + "=" + e.v
	}
	canonQuery := strings.Join(parts, "&")

	path := "/" + encode(o.Bucket, false)
	if o.Object != "" {
		path += "/" + encode(o.Object, true)
	}
	payload := "UNSIGNED-PAYLOAD"
	if v, ok := headers["x-goog-content-sha256"]; ok {
		payload = v
	}
	canonical := strings.Join([]string{o.Method, path, canonQuery, canonHeaders.String(), signedHeaders, payload}, "\n")
	sum := sha256.Sum256([]byte(canonical))
	toSign := strings.Join([]string{algorithm, stamp, scope, hex.EncodeToString(sum[:])}, "\n")
	return canonical, toSign, scheme + "://" + host + path + "?" + canonQuery, nil
}

// encode percent-encodes everything except RFC 3986 unreserved characters (and "/" in object
// paths), with upper-case hex, as V4 signing requires.
func encode(s string, keepSlash bool) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '-', c == '.', c == '_', c == '~':
			b.WriteByte(c)
		case c == '/' && keepSlash:
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// IAMSigner signs through the IAM Credentials API (signBlob) as ServiceAccount.
type IAMSigner struct {
	ServiceAccount string
	Endpoint       string // default https://iamcredentials.googleapis.com
	HTTP           Doer
	Tokens         TokenSource
}

func (s *IAMSigner) Email() string { return s.ServiceAccount }

// SignBlob returns the RSA-SHA256 signature of payload.
func (s *IAMSigner) SignBlob(ctx context.Context, payload []byte) ([]byte, error) {
	base := s.Endpoint
	if base == "" {
		base = "https://iamcredentials.googleapis.com"
	}
	u := strings.TrimRight(base, "/") + "/v1/projects/-/serviceAccounts/" + url.PathEscape(s.ServiceAccount) + ":signBlob"
	body, _ := json.Marshal(map[string]string{"payload": base64.StdEncoding.EncodeToString(payload)})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	tok, err := s.Tokens.Token(ctx)
	if err != nil {
		return nil, fmt.Errorf("gcs: token: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := s.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gcs: signBlob: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return nil, &StatusError{Code: resp.StatusCode, Op: "signBlob"}
	}
	var out struct {
		SignedBlob string `json:"signedBlob"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.SignedBlob == "" {
		return nil, errors.New("gcs: signBlob: empty signature")
	}
	return base64.StdEncoding.DecodeString(out.SignedBlob)
}
