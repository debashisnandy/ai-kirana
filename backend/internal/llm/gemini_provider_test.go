package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/gemini"
)

// modelDoer answers each call with the next scripted candidate text; "HTTP 400" gives a 400.
type modelDoer struct {
	texts  []string
	bodies []map[string]any
}

func (d *modelDoer) Do(r *http.Request) (*http.Response, error) {
	var body map[string]any
	b, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(b, &body)
	d.bodies = append(d.bodies, body)
	i := min(len(d.bodies)-1, len(d.texts)-1)
	if d.texts[i] == "HTTP 400" {
		return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader("bad"))}, nil
	}
	resp, _ := json.Marshal(map[string]any{"candidates": []any{map[string]any{
		"content": map[string]any{"parts": []any{map[string]any{"text": d.texts[i]}}}, "finishReason": "STOP"}}})
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(resp)))}, nil
}

func provider(texts ...string) (Gemini, *modelDoer) {
	d := &modelDoer{texts: texts}
	c := gemini.New(config.Gemini{Project: "p", Location: "asia-south1", StaticToken: "t", TextModel: "text-m"},
		gemini.WithHTTP(d), gemini.WithSleeper(func(context.Context, time.Duration) error { return nil }))
	return Gemini{C: c}, d
}

const transcript = "[A/customer] भैया, पाँच किलो आटा देना।\n[B/shopkeeper] सुरेश भाई, 300 रुपये खाते में लिख दिए।\n[A/customer] Maggi नहीं है क्या?\n"

func f(v float64) *float64 { return &v }

func khata(excerpt string, amount *float64) Khata {
	return Khata{CustomerName: "Suresh", Type: "CREDIT", Items: []KhataItem{{Name: "atta"}}, Amount: amount, Excerpt: excerpt, Confidence: 0.9}
}

// --- EvidenceCheck (ADR-021, D-4, D-5) ---

func TestEvidenceCheck_Rules(t *testing.T) {
	cases := []struct {
		name    string
		excerpt string
		keep    bool
	}{
		{"exact line text", "सुरेश भाई, 300 रुपये खाते में लिख दिए।", true},
		{"part of a line", "300 रुपये खाते में", true},
		{"with speaker tag", "[B/shopkeeper] सुरेश भाई, 300 रुपये खाते में लिख दिए।", true},
		{"extra spaces", "सुरेश   भाई,  300 रुपये खाते में", true},
		{"not in transcript", "रमेश जी, 500 रुपये", false},
		{"only a tag", "[B/shopkeeper]", false},
		{"tag text inside", "B/shopkeeper] सुरेश", false},
		{"spans two lines", "देना। सुरेश भाई", false},
		{"too short", "भैया", false},
		{"punctuation", "।", false},
		{"empty", "", false},
	}
	for _, tc := range cases {
		out := EvidenceCheck(transcript, Extraction{Khata: []Khata{khata(tc.excerpt, nil)}})
		if (len(out.Khata) == 1) != tc.keep {
			t.Errorf("%s: kept=%v want %v", tc.name, len(out.Khata) == 1, tc.keep)
		}
	}
}

func TestEvidenceCheck_KeptExcerptIsCleaned(t *testing.T) {
	out := EvidenceCheck(transcript, Extraction{Khata: []Khata{khata("[B/shopkeeper]  सुरेश भाई, 300 रुपये", f(300))}})
	if out.Khata[0].Excerpt != "सुरेश भाई, 300 रुपये" {
		t.Fatalf("excerpt %q", out.Khata[0].Excerpt)
	}
}

func TestEvidenceCheck_AmountMustBeInExcerpt(t *testing.T) {
	// Amount present: kept unchanged.
	out := EvidenceCheck(transcript, Extraction{Khata: []Khata{khata("सुरेश भाई, 300 रुपये खाते में", f(300))}})
	if k := out.Khata[0]; k.Amount == nil || *k.Amount != 300 || k.Confidence != 0.9 {
		t.Fatalf("valid amount changed: %+v", k)
	}
	// Amount not in excerpt: removed, confidence below the review threshold, record kept.
	out = EvidenceCheck(transcript, Extraction{Khata: []Khata{khata("सुरेश भाई, 300 रुपये खाते में", f(450))}})
	if k := out.Khata[0]; k.Amount != nil || !NeedsReview(k.Confidence) {
		t.Fatalf("unproven amount kept: %+v", k)
	}
}

func TestEvidenceCheck_DemandAndFeedback(t *testing.T) {
	out := EvidenceCheck(transcript, Extraction{
		Demand:   []Demand{{ItemName: "Maggi", Excerpt: "Maggi नहीं है", Confidence: 0.9}, {ItemName: "x", Excerpt: "Horlicks", Confidence: 0.9}},
		Feedback: []Feedback{{Category: "OTHER", Sentiment: "NEUTRAL", Excerpt: "[A/customer] पाँच किलो आटा", Confidence: 0.9}, {Category: "OTHER", Sentiment: "NEUTRAL", Excerpt: "nope nope", Confidence: 0.9}},
	})
	if len(out.Demand) != 1 || len(out.Feedback) != 1 || out.Feedback[0].Excerpt != "पाँच किलो आटा" {
		t.Fatalf("%+v", out)
	}
	if empty := EvidenceCheck("", Extraction{}); empty.Khata == nil || empty.Demand == nil || empty.Feedback == nil {
		t.Fatal("arrays must never be nil")
	}
}

func TestAmountInText(t *testing.T) {
	cases := []struct {
		amount float64
		text   string
		want   bool
	}{
		{450, "রমেশদা, ৪৫০ টাকা খাতায়", true}, // Bengali digits
		{300, "३०० रुपये", true},               // Devanagari
		{380, "௩௮௦ ரூபாய்", true},              // Tamil
		{1200, "1,200 रुपये", true},
		{120000, "1,20,000 रुपये", true}, // Indian grouping
		{99.5, "99.50 दे दो", true},
		{450, "4500 रुपये", false}, // different number
		{450, "1450 रुपये", false},
		{45, "450", false},
		{450, "चार सौ पचास", false}, // number words are not digits: owner confirms
		{450, "", false},
		{0, "0 रुपये", true},
		{12, "12.", true}, // trailing dot is punctuation
	}
	for _, tc := range cases {
		if got := AmountInText(tc.amount, tc.text); got != tc.want {
			t.Errorf("AmountInText(%v, %q) = %v", tc.amount, tc.text, got)
		}
	}
}

func TestASCIIDigits(t *testing.T) {
	if got := ASCIIDigits("৪৫০ ३०० ௩ ೯ ٧ ۸ abc"); got != "450 300 3 9 7 8 abc" {
		t.Fatalf("got %q", got)
	}
}

func TestTruncateRunes(t *testing.T) {
	s := strings.Repeat("টাকা", 100) // 400 runes, multi-byte
	got := TruncateRunes(s, 200)
	if len([]rune(got)) != 200 || !strings.HasPrefix(s, got) {
		t.Fatalf("len %d", len([]rune(got)))
	}
	if TruncateRunes("abc", 10) != "abc" {
		t.Fatal("short string changed")
	}
}

func TestStripTag(t *testing.T) {
	for in, want := range map[string]string{"[A/x] hi": "hi", "  [B/y/overlap] yo ": "yo", "no tag": "no tag", "[broken": "[broken"} {
		if got := stripTag(in); got != want {
			t.Errorf("stripTag(%q) = %q", in, got)
		}
	}
}

// --- Extract ---

func TestExtract_SendsTranscriptAndSchema(t *testing.T) {
	ans, _ := json.Marshal(Extraction{Khata: []Khata{khata("सुरेश भाई, 300 रुपये", f(300))}, Demand: []Demand{}, Feedback: []Feedback{}})
	g, d := provider(string(ans))
	ex, err := g.Extract(context.Background(), transcript, "hi-IN")
	if err != nil || len(ex.Khata) != 1 {
		t.Fatalf("%+v %v", ex, err)
	}
	b, _ := json.Marshal(d.bodies[0])
	if !strings.Contains(string(b), "सुरेश भाई") || !strings.Contains(string(b), "responseSchema") || !strings.Contains(string(b), "hi-IN") {
		t.Fatalf("request: %s", b)
	}
}

// No speech: no model call at all (invented-text control).
func TestExtract_EmptyTranscriptNoCall(t *testing.T) {
	g, d := provider("{}")
	ex, err := g.Extract(context.Background(), "  \n ", "hi-IN")
	if err != nil || len(d.bodies) != 0 || len(ex.Khata) != 0 {
		t.Fatalf("%+v %v calls %d", ex, err, len(d.bodies))
	}
}

func TestExtract_InvalidJSONRetriedOnce(t *testing.T) {
	g, d := provider("nope", `{"khata":[],"demand":[],"feedback":[]}`)
	if _, err := g.Extract(context.Background(), transcript, "hi-IN"); err != nil || len(d.bodies) != 2 {
		t.Fatalf("%v calls %d", err, len(d.bodies))
	}
	g, d = provider("nope", "nope again")
	if _, err := g.Extract(context.Background(), transcript, "hi-IN"); err == nil || len(d.bodies) != 2 {
		t.Fatalf("%v calls %d", err, len(d.bodies))
	}
}

func TestExtract_ModelErrorReturned(t *testing.T) {
	g, _ := provider("HTTP 400")
	var se *gemini.StatusError
	if _, err := g.Extract(context.Background(), transcript, "hi-IN"); !errors.As(err, &se) {
		t.Fatalf("err %v", err)
	}
}

// --- Chat ---

func TestChat_GroundedRequest(t *testing.T) {
	g, d := provider("  ৩ জন বাকি রেখেছেন।  ")
	reply, cited, err := g.Chat(context.Background(), "khata_due: x\nsession:sess-1", []Turn{{Role: "user", Content: "q1"}, {Role: "assistant", Content: "a1"}}, "কে বাকি রেখেছে?")
	if err != nil || reply != "৩ জন বাকি রেখেছেন।" || len(cited) != 1 || cited[0] != "sess-1" {
		t.Fatalf("%q %v %v", reply, cited, err)
	}
	b, _ := json.Marshal(d.bodies[0])
	s := string(b)
	// System prompt carries the data and the read-only rule; history roles map to user/model.
	if !strings.Contains(s, "SHOP DATA") || !strings.Contains(s, "khata_due: x") || !strings.Contains(s, "cannot change any record") ||
		!strings.Contains(s, `"role":"model"`) || strings.Contains(s, "responseSchema") {
		t.Fatalf("request: %s", s)
	}
}

func TestChat_ErrorReturned(t *testing.T) {
	g, _ := provider("HTTP 400")
	if _, _, err := g.Chat(context.Background(), "", nil, "q"); err == nil {
		t.Fatal("want error")
	}
}

func TestNew_PicksProvider(t *testing.T) {
	if !New(nil).IsMock() || New(gemini.New(config.Gemini{Project: "p"})).IsMock() {
		t.Fatal("provider selection wrong")
	}
}

// P11: the model turned brands into generic names ("Pepsodent" → "toothpaste", "Maggi" →
// "instant noodles"). The instruction must keep a brand name as spoken.
func TestGemini_ExtractKeepsBrandNames(t *testing.T) {
	g, d := provider(`{"khata":[],"demand":[],"feedback":[]}`)
	if _, err := g.Extract(context.Background(), transcript, "hi-IN"); err != nil {
		t.Fatal(err)
	}
	si, _ := d.bodies[0]["systemInstruction"].(map[string]any)
	parts, _ := si["parts"].([]any)
	if len(parts) == 0 {
		t.Fatalf("request has no systemInstruction: %v", d.bodies[0])
	}
	sys, _ := parts[0].(map[string]any)["text"].(string)
	for _, want := range []string{"Keep a brand name as spoken", "Pepsodent", "Maggi", `"rice" for chawal`} {
		if !strings.Contains(sys, want) {
			t.Errorf("extraction instruction lacks %q", want)
		}
	}
}

// P11: real clips said an amount was "pending", that a customer "will pay" later, or that goods
// were "taken" for an amount; the model skipped those credits. The instruction names the cues.
func TestGemini_ExtractNamesCreditCues(t *testing.T) {
	g, d := provider(`{"khata":[],"demand":[],"feedback":[]}`)
	if _, err := g.Extract(context.Background(), transcript, "hi-IN"); err != nil {
		t.Fatal(err)
	}
	si, _ := d.bodies[0]["systemInstruction"].(map[string]any)
	parts, _ := si["parts"].([]any)
	if len(parts) == 0 {
		t.Fatalf("request has no systemInstruction: %v", d.bodies[0])
	}
	sys, _ := parts[0].(map[string]any)["text"].(string)
	for _, want := range []string{`"pending"`, `"will pay" later`, `"taken" for an amount`, `"khate mein likh do"`, "PAYMENT"} {
		if !strings.Contains(sys, want) {
			t.Errorf("extraction instruction lacks credit cue %q", want)
		}
	}
}
