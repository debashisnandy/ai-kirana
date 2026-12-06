//go:build integration

package gcs

// Runs the JSON API client against fake-gcs-server (STORAGE_ENDPOINT, e.g. http://gcs:4443).

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"testing"
	"time"
)

func TestIntegration_FakeGCS_PutOpenStatDelete(t *testing.T) {
	ep := os.Getenv("STORAGE_ENDPOINT")
	if ep == "" {
		t.Skip("STORAGE_ENDPOINT not set")
	}
	bucket := fmt.Sprintf("it-%d", time.Now().UnixNano())
	resp, err := http.Post(ep+"/storage/v1/b?project=local-demo", "application/json", bytes.NewBufferString(`{"name":"`+bucket+`"}`))
	if err != nil || resp.StatusCode/100 != 2 {
		t.Fatalf("create bucket: %v %v", resp, err)
	}
	resp.Body.Close()
	ctx := context.Background()
	c := &Client{Bucket: bucket, Endpoint: ep, HTTP: http.DefaultClient}
	obj := "audio/raw/shop-a/2026-12-05/ch 0001.mp3" // a space must survive the round trip
	if err := c.Put(ctx, obj, "audio/mpeg", []byte("ID3-not-real-audio")); err != nil {
		t.Fatal(err)
	}
	a, err := c.Stat(ctx, obj)
	if err != nil || a.Size != 18 || a.ContentType != "audio/mpeg" {
		t.Fatalf("stat %+v %v", a, err)
	}
	rc, err := c.Open(ctx, obj)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(rc)
	rc.Close()
	if string(b) != "ID3-not-real-audio" {
		t.Fatalf("open %q", b)
	}
	if err := c.Delete(ctx, obj); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Stat(ctx, obj); !errors.Is(err, ErrNotExist) {
		t.Fatalf("after delete: %v", err)
	}
	if err := c.Delete(ctx, obj); err != nil {
		t.Fatalf("second delete: %v", err)
	}
}
