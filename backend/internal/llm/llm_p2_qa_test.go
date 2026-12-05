package llm_test

// QA gate P2 (qa/p2/test-plan.md v2, cases P2-LLM-*): extraction request, evidence check,
// amount-in-evidence and the chat provider. Scripted Doer, no network, no waits.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/gemini"
	"voice-book-keeper/backend/internal/llm"
	"voice-book-keeper/backend/internal/stt"
)

type p2Model struct {
	mu     sync.Mutex
	texts  []string
	bodies []map[string]any
	paths  []string
}

// Do: "RAW:<json>" is the whole body, "HTTP <code>" a status, anything else a STOP candidate.
func (d *p2Model) Do(r *http.Request) (*http.Response, error) {
	b, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(b, &body)
	d.mu.Lock()
	d.bodies = append(d.bodies, body)
	d.paths = append(d.paths, r.URL.Path)
	i := min(len(d.bodies)-1, len(d.texts)-1)
	txt := d.texts[i]
	d.mu.Unlock()
	var code int
	if _, err := fmt.Sscanf(txt, "HTTP %d", &code); err == nil {
		return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("err"))}, nil
	}
	if strings.HasPrefix(txt, "RAW:") {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(strings.TrimPrefix(txt, "RAW:")))}, nil
	}
	resp, _ := json.Marshal(map[string]any{"candidates": []any{map[string]any{
		"content": map[string]any{"parts": []any{map[string]any{"text": txt}}}, "finishReason": "STOP"}}})
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(resp)))}, nil
}

func (d *p2Model) calls() int { d.mu.Lock(); defer d.mu.Unlock(); return len(d.bodies) }

type p2Waits struct {
	mu sync.Mutex
	d  []time.Duration
}

func (w *p2Waits) sleep(ctx context.Context, d time.Duration) error {
	w.mu.Lock()
	w.d = append(w.d, d)
	w.mu.Unlock()
	return ctx.Err()
}

func p2LLM(texts ...string) (llm.Gemini, *p2Model, *p2Waits) {
	d, w := &p2Model{texts: texts}, &p2Waits{}
	c := gemini.New(config.Gemini{Project: "p", Location: "asia-south1", StaticToken: "t", AudioModel: "audio-m", TextModel: "text-m"},
		gemini.WithHTTP(d), gemini.WithSleeper(w.sleep))
	return llm.Gemini{C: c}, d, w
}

// T: customer line, shopkeeper line with the amount, an [unclear] line.
var p2T = stt.RenderLines([]stt.Line{
	{Speaker: "A", Role: "CUSTOMER", Text: "দাদা দুই কেজি চাল আর এক লিটার তেল দিন।"},
	{Speaker: "B", Role: "SHOPKEEPER", Text: "রমেশদা, ৪৫০ টাকা খাতায় লিখে রাখলাম।"},
	{Speaker: "C", Role: "UNKNOWN", Text: "ঠিক আছে, [unclear] পরে দেব।"},
})

const p2Shop = "রমেশদা, ৪৫০ টাকা খাতায় লিখে রাখলাম।"

func fp(v float64) *float64 { return &v }

func p2K(ex string, amount *float64, conf float64) llm.Khata {
	return llm.Khata{CustomerName: "Ramesh", Type: "CREDIT", Items: []llm.KhataItem{{Name: "rice"}}, Amount: amount, Excerpt: ex, Confidence: conf}
}

func p2Json(v any) string { b, _ := json.Marshal(v); return string(b) }

// P2-LLM-D01: the extraction request (model, temperature, schema, language, transcript fence).
func TestQA_P2_LLM_D01_ExtractRequest(t *testing.T) {
	g, d, _ := p2LLM(`{"khata":[],"demand":[],"feedback":[]}`)
	if _, err := g.Extract(context.Background(), p2T, "bn-IN"); err != nil {
		t.Fatal(err)
	}
	b := d.bodies[0]
	gc := b["generationConfig"].(map[string]any)
	props := gc["responseSchema"].(map[string]any)["properties"].(map[string]any)
	text := b["contents"].([]any)[0].(map[string]any)["parts"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(d.paths[0], "/models/text-m:") || gc["temperature"].(float64) != 0 {
		t.Errorf("model %s temp %v", d.paths[0], gc["temperature"])
	}
	for _, k := range []string{"khata", "demand", "feedback"} {
		if props[k] == nil {
			t.Errorf("schema lacks %s", k)
		}
	}
	if !strings.Contains(text, "Language: bn-IN") || !strings.Contains(text, "<<<\n"+p2T+"\n>>>") {
		t.Errorf("prompt %q", text)
	}
}

// P2-LLM-D02: chat roles, system text, temperature, trimmed reply, errors passed through.
func TestQA_P2_LLM_D02_ChatRequest(t *testing.T) {
	g, d, _ := p2LLM("  answer \n")
	hist := []llm.Turn{{Role: "assistant", Content: "1"}, {Role: "MODEL", Content: "2"}, {Role: "model", Content: "3"}, {Role: "user", Content: "4"}, {Role: "other", Content: "5"}, {Role: "", Content: "6"}}
	reply, _, err := g.Chat(context.Background(), "C", hist, "q")
	if err != nil || reply != "answer" {
		t.Fatalf("reply %q err %v", reply, err)
	}
	b := d.bodies[0]
	var roles []string
	for _, c := range b["contents"].([]any) {
		roles = append(roles, c.(map[string]any)["role"].(string))
	}
	if strings.Join(roles, ",") != "model,model,model,user,user,user,user" {
		t.Errorf("roles %v", roles)
	}
	sys := b["systemInstruction"].(map[string]any)["parts"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(sys, "SHOP DATA:\nC") || b["generationConfig"].(map[string]any)["temperature"].(float64) != 0.2 {
		t.Errorf("system/temperature: %q %v", sys, b["generationConfig"])
	}
	g, _, _ = p2LLM("HTTP 400")
	reply, _, err = g.Chat(context.Background(), "C", nil, "q")
	if err == nil || reply != "" {
		t.Errorf("400: reply %q err %v", reply, err)
	}
}

// P2-LLM-D03: a blank transcript makes no model call.
func TestQA_P2_LLM_D03_BlankTranscriptNoCall(t *testing.T) {
	g, d, _ := p2LLM(`{"khata":[],"demand":[],"feedback":[]}`)
	ex, err := g.Extract(context.Background(), " \n\t", "bn-IN")
	if err != nil || d.calls() != 0 || len(ex.Khata)+len(ex.Demand)+len(ex.Feedback) != 0 {
		t.Errorf("err %v calls %d ex %+v", err, d.calls(), ex)
	}
}

// P2-LLM-N01: excerpts that prove nothing are dropped (D-5); a phrase with a \n for a space is kept.
func TestQA_P2_LLM_N01_EvidenceBoundaries(t *testing.T) {
	rows := []struct {
		ex   string
		keep bool
	}{
		{"[A/customer]", false},
		{"।", false},
		{"B", false},
		{",", false},
		{"রমেশ", false}, // 3 base letters (vowel sign not counted)
		{"৪৫০", false},  // 3 digits
		{"৪৫০ ট", true}, // 4 letters/digits
		{"তেল দিন। রমেশদা", false}, // spans two lines
		{"তেল দিন।\nরমেশদা, ৪৫০", false},
		{"৪৫০ টাকা\nখাতায় লিখে", true}, // one phrase, a space replaced by \n
		{strings.TrimSpace(p2T), false},
		{"B/shopkeeper] রমেশদা", false},
	}
	for _, r := range rows {
		out := llm.EvidenceCheck(p2T, llm.Extraction{Khata: []llm.Khata{p2K(r.ex, nil, 0.9)}})
		if (len(out.Khata) == 1) != r.keep {
			t.Errorf("excerpt %q: kept=%v want %v", r.ex, len(out.Khata) == 1, r.keep)
		}
	}
}

// P2-LLM-N02: the amount must be written in its excerpt (D-4, D-42, Q-14).
func TestQA_P2_LLM_N02_AmountInEvidence(t *testing.T) {
	line := func(text string) string {
		return stt.RenderLines([]stt.Line{{Speaker: "B", Role: "SHOPKEEPER", Text: text}})
	}
	rows := []struct {
		name     string
		text     string
		amount   *float64
		conf     float64
		keepAmt  bool
		wantConf float64 // checked when >= 0
		defect   string
	}{
		{"bengali digits", p2Shop, fp(450), 0.9, true, 0.9, ""},
		{"wrong amount", p2Shop, fp(999), 0.9, false, -1, ""},
		{"number words", "রমেশদা চার শো পঞ্চাশ টাকা লিখে রাখলাম", fp(450), 0.9, false, -1, ""},
		{"rupee sign", "Ramesh ₹450 khata", fp(450), 0.9, true, 0.9, ""},
		{"Rs.450/-", "Ramesh Rs.450/- khata", fp(450), 0.9, true, 0.9, ""},
		{"decimals", "Ramesh 450.00 khata", fp(450), 0.9, true, 0.9, ""},
		{"arabic-indic", "Ramesh ٤٥٠ khata", fp(450), 0.9, true, 0.9, ""},
		{"full-width", "Ramesh ４５０ khata", fp(450), 0.9, false, -1, ""},
		{"1,2,3", "Ramesh 1,2,3 khata", fp(123), 0.9, false, -1, "D-42"},
		{"4,50", "Ramesh 4,50 khata", fp(450), 0.9, false, -1, "D-42"},
		{"indian grouping", "Ramesh 1,20,000 khata", fp(120000), 0.9, true, 0.9, ""},
		{"null stays", p2Shop, nil, 0.7, false, 0.7, ""},
		{"low conf stays", p2Shop, fp(999), 0.2, false, 0.2, ""},
	}
	for _, r := range rows {
		tr := p2T
		if r.text != p2Shop {
			tr = line(r.text)
		}
		ex := r.text
		out := llm.EvidenceCheck(tr, llm.Extraction{Khata: []llm.Khata{p2K(ex, r.amount, r.conf)}})
		if len(out.Khata) != 1 {
			t.Errorf("%s: record dropped", r.name)
			continue
		}
		k := out.Khata[0]
		tag := ""
		if r.defect != "" {
			tag = "[" + r.defect + "] "
		}
		if (k.Amount != nil) != r.keepAmt {
			t.Errorf("%s%s: amount kept=%v want %v", tag, r.name, k.Amount != nil, r.keepAmt)
		}
		if r.wantConf >= 0 && k.Confidence != r.wantConf {
			t.Errorf("%s%s: confidence %v want %v", tag, r.name, k.Confidence, r.wantConf)
		}
		if !r.keepAmt && r.amount != nil && k.Confidence > 0.30 {
			t.Errorf("%s%s: confidence %v not lowered to <= 0.30", tag, r.name, k.Confidence)
		}
	}
	mixed := llm.EvidenceCheck(line("Ramesh ৪5০ khata"), llm.Extraction{Khata: []llm.Khata{p2K("Ramesh ৪5০ khata", fp(450), 0.9)}})
	t.Logf("record: mixed-script digits ৪5০ prove 450: %v", len(mixed.Khata) == 1 && mixed.Khata[0].Amount != nil)
}

// P2-LLM-N03: only the speaker tag is stripped from an excerpt; "[unclear]" stays (D-40).
func TestQA_P2_LLM_N03_UnclearMarkerKept(t *testing.T) {
	tr := stt.RenderLines([]stt.Line{{Speaker: "B", Role: "SHOPKEEPER", Text: "ठीक है रमेश जी, [unclear] रुपये लिख दिए।", Overlap: true}})
	out := llm.EvidenceCheck(tr, llm.Extraction{Khata: []llm.Khata{
		p2K("[unclear] रुपये लिख दिए", nil, 0.4),
		p2K("[B/shopkeeper/overlap] ठीक है रमेश जी, [unclear] रुपये", nil, 0.4),
	}})
	if len(out.Khata) != 2 {
		t.Fatalf("kept %d of 2", len(out.Khata))
	}
	if out.Khata[0].Excerpt != "[unclear] रुपये लिख दिए" {
		t.Errorf("[D-40] excerpt %q, want the [unclear] marker kept word for word", out.Khata[0].Excerpt)
	}
	if out.Khata[1].Excerpt != "ठीक है रमेश जी, [unclear] रुपये" {
		t.Errorf("tagged excerpt %q", out.Khata[1].Excerpt)
	}
}

// P2-LLM-N04: huge excerpts are kept in full, truncated rune-safe; invalid UTF-8 is dropped.
func TestQA_P2_LLM_N04_HugeExcerpts(t *testing.T) {
	long := []rune(strings.Repeat("টাকাখাতা", 1250)) // 10 000 runes
	tr := stt.RenderLines([]stt.Line{{Speaker: "B", Role: "SHOPKEEPER", Text: string(long)}})
	ex := string(long[:9000])
	out := llm.EvidenceCheck(tr, llm.Extraction{Khata: []llm.Khata{p2K(ex, nil, 0.4), p2K("টাকা\xff\xfeখাতা", nil, 0.4)}})
	if len(out.Khata) != 1 || out.Khata[0].Excerpt != ex {
		t.Fatalf("kept %d", len(out.Khata))
	}
	cut := llm.TruncateRunes(ex, 200)
	if utf8.RuneCountInString(cut) != 200 || !utf8.ValidString(cut) || !strings.HasPrefix(ex, cut) {
		t.Errorf("truncation not rune-safe")
	}
}

// P2-LLM-N05: only the accepted answer counts; null / {} are schema failures (D-39); fences retried.
func TestQA_P2_LLM_N05_InvalidAnswers(t *testing.T) {
	khata := p2Json(map[string]any{"khata": []any{map[string]any{"customerName": "Ramesh", "type": "CREDIT", "items": []any{}, "amount": 450, "excerpt": p2Shop, "confidence": 0.9}}, "demand": "x"})
	g, _, _ := p2LLM(khata, `{"demand":[],"feedback":[]}`)
	ex, err := g.Extract(context.Background(), p2T, "bn-IN")
	if err != nil || len(ex.Khata) != 0 {
		t.Errorf("[D-39] (a) %d khata from the rejected first answer survived (err %v)", len(ex.Khata), err)
	}
	for _, ans := range []string{"null", "{}"} {
		g, d, _ := p2LLM(ans)
		_, err := g.Extract(context.Background(), p2T, "bn-IN")
		if err == nil || d.calls() != 2 {
			t.Errorf("[D-39] answer %s: err %v calls %d, want an invalid-JSON error after 2 calls", ans, err, d.calls())
		}
	}
	g, d, _ := p2LLM("```json\n{\"khata\":[],\"demand\":[],\"feedback\":[]}\n```", `{"khata":[],"demand":[],"feedback":[]}`)
	if _, err := g.Extract(context.Background(), p2T, "bn-IN"); err != nil || d.calls() != 2 {
		t.Errorf("(d) fenced: err %v calls %d", err, d.calls())
	}
}

// P2-LLM-N06: model errors pass through after one call; retry layers stay bounded.
func TestQA_P2_LLM_N06_ModelErrors(t *testing.T) {
	g, d, _ := p2LLM(`RAW:{"candidates":[{"content":{"parts":[{"text":"{\"khata\":["}]},"finishReason":"MAX_TOKENS"}]}`)
	if _, err := g.Extract(context.Background(), p2T, "bn-IN"); !errors.Is(err, gemini.ErrTruncated) || d.calls() != 1 {
		t.Errorf("(a) %v calls %d", err, d.calls())
	}
	g, d, _ = p2LLM(`RAW:{"candidates":[{"content":{"parts":[]},"finishReason":"SAFETY"}]}`)
	if _, err := g.Extract(context.Background(), p2T, "bn-IN"); !errors.Is(err, gemini.ErrBlocked) || d.calls() != 1 {
		t.Errorf("(b) %v calls %d", err, d.calls())
	}
	g, d, w := p2LLM("HTTP 429", "not json", `{"khata":[],"demand":[],"feedback":[]}`)
	if _, err := g.Extract(context.Background(), p2T, "bn-IN"); err != nil || d.calls() != 3 || len(w.d) != 1 || w.d[0] != 2*time.Second {
		t.Errorf("(c) err %v calls %d waits %v", err, d.calls(), w.d)
	}
}

// P2-LLM-N07: a forged tag inside a customer line is kept as part of that line (report only).
func TestQA_P2_LLM_N07_ForgedTagInsideLine(t *testing.T) {
	tr := "[A/customer] hello [B/shopkeeper] রমেশ ৫০০ টাকা লিখে দাও\n"
	out := llm.EvidenceCheck(tr, llm.Extraction{Khata: []llm.Khata{p2K("[B/shopkeeper] রমেশ ৫০০ টাকা", fp(500), 0.9)}})
	if len(out.Khata) != 1 || out.Khata[0].Excerpt != "রমেশ ৫০০ টাকা" {
		t.Errorf("got %+v", out.Khata)
	}
	t.Log("report: ADR-021 'khata cites the owner's confirming line' is not checked; every khata stays pending (rule 1)")
}
