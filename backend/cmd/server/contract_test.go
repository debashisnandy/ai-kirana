package main

// Contract + integration test (execution-plan P1 exit gate, no cloud needed).
//
// Runs every example in internal/contract/examples, in order, against the real HTTP handler.
// The backend uses the real Gemini code path (internal/gemini) pointed at the fake Gemini
// server, so this also proves: upload -> transcribe -> extract -> pending khata -> approve ->
// dues, end to end.
//
// Regenerate the example responses after an intended API change:
//
//	go test ./cmd/server -run TestContract -update

import (
	"bytes"
	"encoding/json"
	"flag"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/contract"
	"voice-book-keeper/backend/internal/fakegemini"
	"voice-book-keeper/backend/internal/gemini"
	"voice-book-keeper/backend/internal/llm"
	"voice-book-keeper/backend/internal/store"
	"voice-book-keeper/backend/internal/stt"
)

var update = flag.Bool("update", false, "rewrite contract example responses from the live handler")

// newFakeBackedApp returns the API handler wired to a fake Gemini server, with the demo seed.
func newFakeBackedApp(t *testing.T) (*App, *httptest.Server, *fakegemini.Server) {
	t.Helper()
	fg := fakegemini.New(fakegemini.Options{RequireToken: "test-token"})
	fgs := httptest.NewServer(fg)
	t.Cleanup(fgs.Close)
	gc := gemini.New(config.Gemini{Project: "local", Location: "asia-south1", Endpoint: fgs.URL,
		AudioModel: config.DefaultAudioModel, TextModel: config.DefaultTextModel, StaticToken: "test-token"})
	app := &App{S: store.New(), STT: stt.New(gc), LLM: llm.New(gc), DataDir: t.TempDir(), GeminiBackend: "fake"}
	SeedDemo(app.S, &store.Shop{ID: "shop-1", Name: "Mondal Store", OwnerName: "Mondal", PreferredLanguage: "bn-IN", Timezone: "Asia/Kolkata", CreatedAt: time.Now()})
	api := httptest.NewServer(app.Routes())
	t.Cleanup(api.Close)
	return app, api, fg
}

// fill replaces {{placeholders}} in every string of v.
func fill(v any, vals map[string]string) any {
	switch x := v.(type) {
	case string:
		for k, val := range vals {
			x = strings.ReplaceAll(x, "{{"+k+"}}", val)
		}
		return x
	case map[string]any:
		out := map[string]any{}
		for k, e := range x {
			out[k] = fill(e, vals)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = fill(e, vals)
		}
		return out
	}
	return v
}

// call executes one example and returns the decoded response.
func call(t *testing.T, base string, ex contract.Example, vals map[string]string) any {
	t.Helper()
	var req *http.Request
	switch ex.Kind {
	case "graphql":
		body, _ := json.Marshal(map[string]any{"query": ex.Request.Query, "variables": fill(ex.Request.Variables, vals)})
		req, _ = http.NewRequest("POST", base+"/graphql", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	case "rest":
		if ex.Request.Multipart == nil {
			req, _ = http.NewRequest(ex.Request.Method, base+ex.Request.Path, nil)
			break
		}
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		file := []byte(ex.Request.File)
		vals["checksum"] = Checksum(file)
		for k, v := range ex.Request.Multipart {
			_ = mw.WriteField(k, fill(v, vals).(string))
		}
		fw, _ := mw.CreateFormFile("file", "chunk.webm")
		_, _ = fw.Write(file)
		_ = mw.Close()
		req, _ = http.NewRequest(ex.Request.Method, base+ex.Request.Path, &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
	}
	if ex.Auth {
		req.Header.Set("Authorization", "Bearer "+vals["token"])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s: %v", ex.Name, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		t.Fatalf("%s: status %d: %s", ex.Name, resp.StatusCode, raw)
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("%s: invalid JSON: %s", ex.Name, raw)
	}
	if m, ok := out.(map[string]any); ok && m["errors"] != nil {
		t.Fatalf("%s: graphql errors: %s", ex.Name, raw)
	}
	return out
}

func dig(v any, path ...string) any {
	for _, p := range path {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[p]
	}
	return v
}

func TestContract_ExamplesMatchServer_EndToEndWithFakeGemini(t *testing.T) {
	_, api, fg := newFakeBackedApp(t)
	examples, err := contract.All()
	if err != nil {
		t.Fatal(err)
	}
	vals := map[string]string{}
	for _, ex := range examples {
		got := call(t, api.URL, ex, vals)

		// Values later examples need, plus the end-to-end assertions of the P1 exit gate.
		switch ex.Name {
		case "01-healthz":
			// Real code path (mock=false), but the fake model must be visible (ADR-036).
			if dig(got, "mock") != false || dig(got, "gemini") != "fake" {
				t.Fatalf("healthz must report mock=false, gemini=fake: %v", got)
			}
		case "02-login":
			vals["token"], _ = dig(got, "data", "login", "token").(string)
		case "04-trigger-processing":
			if s := dig(got, "data", "triggerProcessing", "state"); s != "DONE" {
				t.Fatalf("processing state = %v", s)
			}
		case "05-needs-review":
			list, _ := dig(got, "data", "needsReview").([]any)
			if len(list) != 1 {
				t.Fatalf("want exactly the Ramesh khata pending, got %v", list)
			}
			k := list[0].(map[string]any)
			if dig(k, "customer", "name") != "Ramesh" || k["amount"] != 450.0 || k["confirmed"] != false {
				t.Fatalf("pending khata wrong: %v", k)
			}
			vals["pendingKhataId"] = k["id"].(string)
		case "06-transcripts":
			list, _ := dig(got, "data", "transcripts").([]any)
			if len(list) == 0 || !strings.Contains(dig(list[0], "transcript").(string), "রমেশদা, ৪৫০ টাকা") {
				t.Fatalf("native-script transcript missing: %v", list)
			}
		case "08-customer-dues":
			list, _ := dig(got, "data", "customerDues").([]any)
			if len(list) != 1 || dig(list[0], "totalDue") != 450.0 {
				t.Fatalf("approved khata must appear in dues: %v", list)
			}
		case "11-feedback-board":
			list, _ := dig(got, "data", "feedbackBoard").([]any)
			if len(list) == 0 {
				t.Fatal("feedback missing")
			}
			vals["feedbackId"] = dig(list[0], "id").(string)
		}

		if *update {
			writeExampleResponse(t, ex.Name, got)
			continue
		}
		var want any
		if err := json.Unmarshal(ex.Response, &want); err != nil || want == nil {
			t.Fatalf("%s: no example response; run with -update", ex.Name)
		}
		if diffs := contract.ShapeDiff(want, got, ex.Name); len(diffs) > 0 {
			t.Errorf("contract drift:\n  %s", strings.Join(diffs, "\n  "))
		}
	}
	// The pipeline called the audio model once (one chunk) and the text model once.
	var audio, text int
	for _, r := range fg.Requests() {
		switch r.Kind {
		case "transcribe":
			audio++
		case "extract":
			text++
		}
	}
	if audio != 1 || text != 1 {
		t.Fatalf("model calls: transcribe=%d extract=%d, want 1/1", audio, text)
	}
}

// writeExampleResponse stores got as the example response, keeping the rest of the file.
func writeExampleResponse(t *testing.T, name string, got any) {
	t.Helper()
	p := filepath.Join("..", "..", "internal", "contract", "examples", name+".json")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	doc["response"] = got
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}
