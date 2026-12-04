package main

// Shared helpers for the P1 QA gate tests (qa/p1/test-plan.md v2). Names start with "qa" to
// stay clear of the main agent's test helpers.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"voice-book-keeper/backend/internal/auth"
	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/fakegemini"
	"voice-book-keeper/backend/internal/llm"
	"voice-book-keeper/backend/internal/store"
	"voice-book-keeper/backend/internal/stt"
)

// qaToken returns a valid token for the shop (same signing path as login).
func qaToken(shopID string) string {
	sub := "user-1"
	if shopID != "shop-1" {
		sub = "user-" + shopID
	}
	tok, _ := auth.Sign(auth.Claims{Sub: sub, Email: sub + "@x", ShopID: shopID})
	return tok
}

// qaSeedShop2 adds shop-2 with a user and a device (SeedDemo seeds only shop-1).
func qaSeedShop2(app *App) {
	app.S.Mu.Lock()
	defer app.S.Mu.Unlock()
	app.S.Shops["shop-2"] = &store.Shop{ID: "shop-2", Name: "Other Store", PreferredLanguage: "hi-IN", Timezone: "Asia/Kolkata", CreatedAt: time.Now()}
	app.S.Users["u2"] = &store.User{ID: "user-shop-2", Email: "owner2@x", ShopID: "shop-2", PassHash: auth.HashPassword("pw2")}
	app.S.Devices["device-2"] = &store.Device{ID: "device-2", ShopID: "shop-2", Label: "Other"}
}

// qaPost sends a raw body to /graphql with an optional token; returns HTTP status and raw body.
func qaPost(t *testing.T, base, tok string, body []byte) (int, []byte) {
	t.Helper()
	req, _ := http.NewRequest("POST", base+"/graphql", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, raw
}

// qaGQL runs a GraphQL operation and decodes the response.
func qaGQL(t *testing.T, base, tok, q string, vars map[string]any) map[string]any {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"query": q, "variables": vars})
	code, raw := qaPost(t, base, tok, b)
	if code != 200 {
		t.Fatalf("graphql HTTP %d: %s", code, raw)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("graphql body not JSON: %q", raw)
	}
	return out
}

func qaCode(out map[string]any) string {
	errs, _ := out["errors"].([]any)
	if len(errs) == 0 {
		return ""
	}
	c, _ := dig(errs[0], "extensions", "code").(string)
	return c
}

func qaList(out map[string]any, field string) []any {
	l, _ := dig(out, "data", field).([]any)
	return l
}

// qaFields builds valid upload form fields for file.
func qaFields(shop, dev string, seq int, startedAt string, file []byte) map[string]string {
	return map[string]string{"shopId": shop, "deviceId": dev, "chunkSeq": itoa(seq), "startedAt": startedAt,
		"durationSec": "30", "sampleRate": "16000", "codec": "audio/webm", "checksum": Checksum(file), "clientChunkId": "c-" + itoa(seq)}
}

func itoa(i int) string { b, _ := json.Marshal(i); return string(b) }

// qaUpload posts a multipart chunk. omitFile skips the file part. Returns status and body.
func qaUpload(t *testing.T, base, tok string, fields map[string]string, file []byte, omitFile bool) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	if !omitFile {
		fw, _ := mw.CreateFormFile("file", "chunk.webm")
		_, _ = fw.Write(file)
	}
	_ = mw.Close()
	req, _ := http.NewRequest("POST", base+"/api/upload/chunk", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

// qaMustUpload uploads a marker chunk for shop-1/device-1 and fails the test unless 201.
func qaMustUpload(t *testing.T, base string, seq int, startedAt string, file []byte) string {
	t.Helper()
	code, out := qaUpload(t, base, qaToken("shop-1"), qaFields("shop-1", "device-1", seq, startedAt, file), file, false)
	if code != 201 {
		t.Fatalf("upload seq %d: %d %v", seq, code, out)
	}
	id, _ := out["chunkId"].(string)
	return id
}

// qaCalls counts fake-gemini requests by kind ("transcribe", "extract", "chat").
func qaCalls(fg *fakegemini.Server) map[string]int {
	out := map[string]int{}
	for _, r := range fg.Requests() {
		out[r.Kind]++
	}
	return out
}

// qaRecordsForShop counts khata/demand/feedback rows of a shop.
func qaRecordsForShop(app *App, shop string) int {
	app.S.Mu.Lock()
	defer app.S.Mu.Unlock()
	n := 0
	for _, k := range app.S.Khata {
		if k.ShopID == shop {
			n++
		}
	}
	for _, d := range app.S.Demand {
		if d.ShopID == shop {
			n++
		}
	}
	for _, f := range app.S.Feedback {
		if f.ShopID == shop {
			n++
		}
	}
	return n
}

// qaAssertNoSampleData: no Mock output anywhere (ADR-016/036: never substitute sample data).
func qaAssertNoSampleData(t *testing.T, app *App) {
	t.Helper()
	app.S.Mu.Lock()
	defer app.S.Mu.Unlock()
	for _, k := range app.S.Khata {
		switch k.CustomerName {
		case "Ramesh-da", "Unknown customer", "Murugan":
			t.Errorf("mock sample khata present: %+v", k)
		}
	}
	for _, s := range app.S.Sessions {
		if s.Transcript == nil {
			continue
		}
		for _, f := range stt.Fixtures {
			if strings.TrimSpace(*s.Transcript) == strings.TrimSpace(f.Text) {
				t.Errorf("session %s has a mock transcript", s.ID)
			}
		}
	}
}

// qaSnapshot serialises everything that belongs to a shop, for "unchanged" assertions.
func qaSnapshot(app *App, shop string) string {
	app.S.Mu.Lock()
	defer app.S.Mu.Unlock()
	var parts []string
	add := func(prefix string, v any) {
		b, _ := json.Marshal(v)
		parts = append(parts, prefix+string(b))
	}
	for id, k := range app.S.Khata {
		if k.ShopID == shop {
			add("k"+id, k)
		}
	}
	for id, d := range app.S.Demand {
		if d.ShopID == shop {
			add("d"+id, d)
		}
	}
	for id, f := range app.S.Feedback {
		if f.ShopID == shop {
			add("f"+id, f)
		}
	}
	for id, s := range app.S.Sessions {
		if s.ShopID == shop {
			add("s"+id, s)
		}
	}
	for id, c := range app.S.Chunks {
		if c.ShopID == shop {
			add("c"+id, c)
		}
	}
	for id, d := range app.S.Devices {
		if d.ShopID == shop {
			add("v"+id, d)
		}
	}
	for _, c := range app.S.Chats {
		if c.ShopID == shop {
			add("m", c)
		}
	}
	add("shop", app.S.Shops[shop])
	sort.Strings(parts)
	return strings.Join(parts, "\n")
}

// qaApp returns a fake-backed app (real Gemini code path) with the demo seed.
func qaApp(t *testing.T) (*App, *httptest.Server, *fakegemini.Server) {
	t.Helper()
	return newFakeBackedApp(t)
}

// qaStubLLM is an llm.Provider that returns a fixed extraction (no evidence check), so
// validation in Process can be tested with excerpts that are in the transcript.
type qaStubLLM struct{ ex llm.Extraction }

func (s qaStubLLM) Extract(context.Context, string, string) (llm.Extraction, error) { return s.ex, nil }
func (qaStubLLM) Chat(context.Context, string, []llm.Turn, string) (string, []string, error) {
	return "", nil, nil
}
func (qaStubLLM) IsMock() bool { return false }

var _ = config.DefaultTextModel

// httpTest serves app.Routes() and returns the base URL.
func httpTest(t *testing.T, app *App) string {
	t.Helper()
	srv := httptest.NewServer(app.Routes())
	t.Cleanup(srv.Close)
	return srv.URL
}
