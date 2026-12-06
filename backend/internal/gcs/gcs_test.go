package gcs

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

type vector struct {
	Description              string            `json:"description"`
	Bucket                   string            `json:"bucket"`
	Object                   string            `json:"object"`
	Method                   string            `json:"method"`
	Expiration               int               `json:"expiration"`
	Timestamp                time.Time         `json:"timestamp"`
	Headers                  map[string]string `json:"headers"`
	QueryParameters          map[string]string `json:"queryParameters"`
	ExpectedURL              string            `json:"expectedUrl"`
	ExpectedCanonicalRequest string            `json:"expectedCanonicalRequest"`
	ExpectedStringToSign     string            `json:"expectedStringToSign"`
}

const conformanceEmail = "test-iam-credentials@dummy-project-id.iam.gserviceaccount.com"

// replaySigner returns the signature from the expected URL, but only for the expected string to
// sign; so the test proves the whole URL without holding the conformance private key.
type replaySigner struct {
	t      *testing.T
	toSign string
	sig    []byte
}

func (r replaySigner) Email() string { return conformanceEmail }
func (r replaySigner) SignBlob(_ context.Context, p []byte) ([]byte, error) {
	if string(p) != r.toSign {
		r.t.Errorf("string to sign\n got %q\nwant %q", p, r.toSign)
		return nil, errors.New("unexpected payload")
	}
	return r.sig, nil
}

func TestSignedURL_MatchesGoogleV4ConformanceVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/v4_signatures.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Cases []vector `json:"cases"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Cases) < 15 {
		t.Fatalf("only %d vectors", len(file.Cases))
	}
	for _, v := range file.Cases {
		t.Run(v.Description, func(t *testing.T) {
			o := SignOptions{Method: v.Method, Bucket: v.Bucket, Object: v.Object, Expires: time.Duration(v.Expiration) * time.Second,
				Headers: v.Headers, Query: v.QueryParameters, Now: v.Timestamp}
			canonical, toSign, _, err := buildV4(conformanceEmail, o)
			if err != nil {
				t.Fatal(err)
			}
			if canonical != v.ExpectedCanonicalRequest {
				t.Fatalf("canonical request\n got %q\nwant %q", canonical, v.ExpectedCanonicalRequest)
			}
			if toSign != v.ExpectedStringToSign {
				t.Fatalf("string to sign\n got %q\nwant %q", toSign, v.ExpectedStringToSign)
			}
			i := strings.Index(v.ExpectedURL, "X-Goog-Signature=")
			sig, err := hex.DecodeString(strings.SplitN(v.ExpectedURL[i+len("X-Goog-Signature="):], "&", 2)[0])
			if err != nil {
				t.Fatal(err)
			}
			got, err := SignedURL(context.Background(), replaySigner{t, v.ExpectedStringToSign, sig}, o)
			if err != nil {
				t.Fatal(err)
			}
			if !sameURL(got, v.ExpectedURL) {
				t.Fatalf("url\n got %s\nwant %s", got, v.ExpectedURL)
			}
		})
	}
}

// sameURL compares with the signature moved to the end (Google's vectors put it either last or,
// with extra query parameters, in sorted position; both are valid).
func sameURL(a, b string) bool {
	norm := func(u string) string {
		base, q, _ := strings.Cut(u, "?")
		var sig string
		var rest []string
		for _, p := range strings.Split(q, "&") {
			if strings.HasPrefix(p, "X-Goog-Signature=") {
				sig = p
				continue
			}
			rest = append(rest, p)
		}
		return base + "?" + strings.Join(rest, "&") + "&" + sig
	}
	return norm(a) == norm(b)
}

func TestSignedURL_RefusesBadOptions(t *testing.T) {
	s := replaySigner{t: t}
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	for name, o := range map[string]SignOptions{
		"8 days":     {Method: "GET", Bucket: "b", Object: "o", Expires: 8 * 24 * time.Hour, Now: now},
		"no expiry":  {Method: "GET", Bucket: "b", Object: "o", Now: now},
		"no clock":   {Method: "GET", Bucket: "b", Object: "o", Expires: time.Minute},
		"bad method": {Method: "PATCH", Bucket: "b", Object: "o", Expires: time.Minute, Now: now},
		"no bucket":  {Method: "GET", Object: "o", Expires: time.Minute, Now: now},
	} {
		if _, err := SignedURL(context.Background(), s, o); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestIAMSigner_CallsSignBlob(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/projects/-/serviceAccounts/galla-gw@p.iam.gserviceaccount.com:signBlob" || r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("path %s auth %q", r.URL.Path, r.Header.Get("Authorization"))
		}
		var in struct{ Payload string }
		json.NewDecoder(r.Body).Decode(&in)
		p, _ := base64.StdEncoding.DecodeString(in.Payload)
		if string(p) != "abc" {
			t.Errorf("payload %q", p)
		}
		json.NewEncoder(w).Encode(map[string]string{"keyId": "k", "signedBlob": base64.StdEncoding.EncodeToString([]byte{1, 2})})
	}))
	defer srv.Close()
	s := &IAMSigner{ServiceAccount: "galla-gw@p.iam.gserviceaccount.com", Endpoint: srv.URL, HTTP: srv.Client(), Tokens: tok("tok")}
	sig, err := s.SignBlob(context.Background(), []byte("abc"))
	if err != nil || hex.EncodeToString(sig) != "0102" {
		t.Fatalf("%x %v", sig, err)
	}
}

type tok string

func (s tok) Token(context.Context) (string, error) { return string(s), nil }

func TestClient_PutOpenStatDelete_WireFormat(t *testing.T) {
	store := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST" && r.URL.Query().Get("name") == "fail":
			w.WriteHeader(503)
		case r.Method == "POST" && r.URL.Path == "/upload/storage/v1/b/bkt/o":
			if r.URL.Query().Get("uploadType") != "media" || r.Header.Get("Content-Type") != "audio/mpeg" {
				t.Errorf("upload %s %s", r.URL.RawQuery, r.Header.Get("Content-Type"))
			}
			b, _ := io.ReadAll(r.Body)
			store[r.URL.Query().Get("name")] = string(b)
			io.WriteString(w, `{}`)
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/storage/v1/b/bkt/o/"):
			name := strings.TrimPrefix(r.URL.Path, "/storage/v1/b/bkt/o/")
			v, ok := store[name]
			if !ok {
				w.WriteHeader(404)
				return
			}
			if r.URL.Query().Get("alt") == "media" {
				io.WriteString(w, v)
				return
			}
			json.NewEncoder(w).Encode(map[string]string{"size": "5", "contentType": "audio/mpeg", "updated": "2026-12-06T10:00:00Z"})
		case r.Method == "DELETE":
			w.WriteHeader(404) // already gone: Delete must still succeed
		default:
			w.WriteHeader(500)
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	c := &Client{Bucket: "bkt", Endpoint: srv.URL, HTTP: srv.Client()}
	obj := "audio/raw/shop-a/2026-12-06/c1.mp3"
	if err := c.Put(ctx, obj, "audio/mpeg", []byte("hello")); err != nil {
		t.Fatal(err)
	}
	rc, err := c.Open(ctx, obj)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(rc)
	rc.Close()
	if string(b) != "hello" {
		t.Fatalf("open %q", b)
	}
	a, err := c.Stat(ctx, obj)
	if err != nil || a.Size != 5 || a.ContentType != "audio/mpeg" {
		t.Fatalf("stat %+v %v", a, err)
	}
	if _, err := c.Open(ctx, "audio/raw/none"); !errors.Is(err, ErrNotExist) {
		t.Fatalf("missing object: %v", err)
	}
	if err := c.Delete(ctx, obj); err != nil {
		t.Fatal(err)
	}
	var se *StatusError
	if err := c.Put(ctx, "fail", "audio/mpeg", nil); !errors.As(err, &se) || !se.Temporary() {
		t.Fatalf("503 should be a temporary StatusError, got %v", err)
	}
}

func TestFake_Store(t *testing.T) {
	ctx := context.Background()
	f := NewFake()
	f.Put(ctx, "a", "text/plain", []byte("xy"))
	a, err := f.Stat(ctx, "a")
	if err != nil || a.Size != 2 {
		t.Fatal(a, err)
	}
	f.Delete(ctx, "a")
	if _, err := f.Open(ctx, "a"); !errors.Is(err, ErrNotExist) {
		t.Fatal("deleted object still open-able")
	}
}
