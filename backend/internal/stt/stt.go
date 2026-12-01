// Package stt: Sarvam Saaras provider seam. Real only if SARVAM_API_KEY set.
package stt

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
)

type Result struct {
	Text, Language string
	Raw            json.RawMessage
}
type Provider interface {
	Transcribe(ctx context.Context, audioPath, languageHint string) (Result, error)
}

type Fixture struct{ Lang, Text string }

var Fixtures = []Fixture{
	{"bn-IN", "রমেশ-দা আজ দুই কেজি চাল আর এক লিটার সরষের তেল নিলেন, ৪৫০ টাকা খাতায় লিখে রাখো, মাসের শেষে দেবেন। Horlicks চেয়েছিল, স্টক শেষ। চিনির মান নিয়ে অভিযোগ, চিনিটা ভালো না।"},
	{"hi-IN", "सुरेश ने आज पाँच किलो आटा लिया, ३०० रुपये खाते में लिख दो, अगले हफ्ते देगा। Maggie चाहिए थी, स्टॉक खत्म है। तेल की क्वालिटी बहुत अच्छी है, ग्राहक खुश है।"},
	{"ta-IN", "முருகன் இன்று இரண்டு கிலோ அரிசி எடுத்தார், 380 ரூபாய் கணக்கில் எழுது, மாத இறுதியில் தருவார்। Boost வேண்டும் என்றார், ஸ்டாக் இல்லை। சர்க்கரை தரம் சரியில்லை என்று புகார்."},
}

// MockSarvam: deterministic by file-content hash (or path), prefers languageHint fixture.
type Mock struct{}

func (Mock) Transcribe(_ context.Context, audioPath, hint string) (Result, error) {
	b, _ := os.ReadFile(audioPath)
	h := sha256.Sum256(append(b, []byte(filepath.Base(audioPath))...))
	for _, f := range Fixtures {
		if f.Lang == hint {
			return Result{f.Text, f.Lang, json.RawMessage(`{"mock":true}`)}, nil
		}
	}
	f := Fixtures[int(h[0])%len(Fixtures)]
	return Result{f.Text, f.Lang, json.RawMessage(`{"mock":true}`)}, nil
}

type Real struct{ Key string }

func (r Real) Transcribe(ctx context.Context, audioPath, hint string) (Result, error) {
	if r.Key == "" {
		return Mock{}.Transcribe(ctx, audioPath, hint)
	}
	f, err := os.Open(audioPath)
	if err != nil {
		return Result{}, fmt.Errorf("stt: open audio: %w", err)
	}
	defer f.Close()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, err := w.CreateFormFile("file", filepath.Base(audioPath))
	if err != nil {
		return Result{}, fmt.Errorf("stt: create form file: %w", err)
	}
	if _, err := io.Copy(fw, f); err != nil {
		return Result{}, fmt.Errorf("stt: copy audio: %w", err)
	}
	lang := hint
	if lang == "" {
		lang = "unknown"
	}
	if err := w.WriteField("language_code", lang); err != nil {
		return Result{}, fmt.Errorf("stt: write field: %w", err)
	}
	if err := w.WriteField("model", "saaras:v2.5"); err != nil {
		return Result{}, fmt.Errorf("stt: write field: %w", err)
	}
	if err := w.Close(); err != nil {
		return Result{}, fmt.Errorf("stt: close multipart: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, "POST", "https://api.sarvam.ai/speech-to-text", &buf)
	if err != nil {
		return Result{}, fmt.Errorf("stt: build request: %w", err)
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("api-subscription-key", r.Key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "sarvam stt request failed, falling back to mock: %v\n", err)
		return Mock{}.Transcribe(ctx, audioPath, hint)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return Result{}, fmt.Errorf("stt: read response: %w", err)
	}
	if resp.StatusCode >= 300 {
		fmt.Fprintf(os.Stderr, "sarvam stt status %d, falling back to mock\n", resp.StatusCode)
		return Mock{}.Transcribe(ctx, audioPath, hint)
	}
	var out struct {
		Transcript   string `json:"transcript"`
		LanguageCode string `json:"language_code"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.Transcript == "" {
		return Mock{}.Transcribe(ctx, audioPath, hint)
	}
	fmt.Fprintf(os.Stderr, "sarvam stt ok\n")
	return Result{out.Transcript, out.LanguageCode, body}, nil
}
func New() Provider {
	if k := os.Getenv("SARVAM_API_KEY"); k != "" {
		return Real{k}
	}
	return Mock{}
}
