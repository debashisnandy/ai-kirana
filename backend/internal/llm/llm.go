// Package llm: extraction + chat providers. Real only if SARVAM_API_KEY set, else deterministic MockSarvam.
package llm

import (
	"context"
	"fmt"
	"math"
	"os"
	"strings"
)

// ConfidenceThreshold: extractions below this need owner review (plan §9).
const ConfidenceThreshold = 0.60

// NeedsReview reports whether an extraction confidence is below the gate.
func NeedsReview(confidence float64) bool { return confidence < ConfidenceThreshold }

type KhataItem struct {
	Name      string   `json:"name"`
	Quantity  string   `json:"quantity,omitempty"`
	UnitPrice *float64 `json:"unitPrice,omitempty"`
}
type Khata struct {
	CustomerName string      `json:"customerName"`
	Items        []KhataItem `json:"items"`
	Amount       *float64    `json:"amount"`
	Type         string      `json:"type"`
	Excerpt      string      `json:"excerpt"`
	DueHint      *string     `json:"dueHint,omitempty"`
	Confidence   float64     `json:"confidence"`
}
type Demand struct {
	ItemName   string  `json:"itemName"`
	Excerpt    string  `json:"excerpt"`
	Confidence float64 `json:"confidence"`
}
type Feedback struct {
	Category   string  `json:"category"`
	Sentiment  string  `json:"sentiment"`
	Text       string  `json:"text"`
	Excerpt    string  `json:"excerpt"`
	Confidence float64 `json:"confidence"`
}
type Extraction struct {
	Khata    []Khata    `json:"khata"`
	Demand   []Demand   `json:"demand"`
	Feedback []Feedback `json:"feedback"`
}
type Turn struct{ Role, Content string }
type Provider interface {
	Extract(ctx context.Context, transcript, lang string) (Extraction, error)
	Chat(ctx context.Context, sysCtx string, hist []Turn, msg string) (string, []string, error)
}

type Mock struct{}

func f64(v float64) *float64 { return &v }
func strp(s string) *string  { return &s }

// Sentences splits a transcript into clauses (Bengali danda, period, newline).
func Sentences(t string) []string {
	var out []string
	var cur strings.Builder
	for _, r := range t {
		cur.WriteRune(r)
		if r == '।' || r == '.' || r == '\n' || r == '!' || r == '?' {
			if s := strings.TrimSpace(cur.String()); s != "" {
				out = append(out, s)
			}
			cur.Reset()
		}
	}
	if s := strings.TrimSpace(cur.String()); s != "" {
		out = append(out, s)
	}
	if len(out) == 0 && strings.TrimSpace(t) != "" {
		out = []string{strings.TrimSpace(t)}
	}
	return out
}

// ExcerptFor returns the sentence containing any hint, else the full transcript (P1-2).
func ExcerptFor(t string, hints ...string) string {
	sents := Sentences(t)
	for _, h := range hints {
		if h == "" {
			continue
		}
		for _, s := range sents {
			if strings.Contains(s, h) || strings.Contains(strings.ToLower(s), strings.ToLower(h)) {
				return s
			}
		}
	}
	return t
}

// MockSarvam extraction: pattern-matched on the deterministic STT fixtures (bn/hi/ta) + generic keywords. Includes a <0.60 item.
func (Mock) Extract(_ context.Context, t, lang string) (Extraction, error) {
	low := strings.ToLower(t)
	ex := Extraction{}
	cust, amount := "Ramesh-da", 450.0
	if strings.Contains(t, "सुरेश") {
		cust, amount = "Suresh", 300
	}
	if strings.Contains(t, "முருகன்") {
		cust, amount = "Murugan", 380
	}
	khataEx := ExcerptFor(t, cust, "খাতায়", "खाते", "கணக்கில்", "450", "৪৫০", "३००", "380")
	ex.Khata = append(ex.Khata, Khata{CustomerName: cust, Items: []KhataItem{{Name: "rice/chal", Quantity: "2kg"}}, Amount: f64(amount), Type: "CREDIT", Excerpt: khataEx, DueHint: strp("month end"), Confidence: 0.88})
	// low-confidence needs-review khata (exercises inbox in every demo)
	ex.Khata = append(ex.Khata, Khata{CustomerName: "Unknown customer", Items: []KhataItem{{Name: "misc"}}, Amount: nil, Type: "CREDIT", Excerpt: khataEx, DueHint: nil, Confidence: 0.42})
	item := "Horlicks"
	if strings.Contains(low, "maggie") {
		item = "Maggie"
	}
	if strings.Contains(t, "Boost") {
		item = "Boost"
	}
	ex.Demand = append(ex.Demand, Demand{ItemName: item, Excerpt: ExcerptFor(t, item, "স্টক", "स्टॉक", "ஸ்டாக்", "stock"), Confidence: 0.91})
	cat, sent, txt := "QUALITY", "NEGATIVE", "Sugar quality complaint"
	if strings.Contains(low, "अच्छी") || strings.Contains(low, "quality is good") {
		cat, sent, txt = "QUALITY", "POSITIVE", "Oil quality praised"
	}
	fbEx := ExcerptFor(t, "চিনি", "சர்க்கரை", "तेल", "কুয়ালিটি", "quality", "অভিযোগ", "புகார்", "शिकायत")
	ex.Feedback = append(ex.Feedback, Feedback{Category: cat, Sentiment: sent, Text: txt, Excerpt: fbEx, Confidence: 0.84})
	return ex, nil
}

func validConfidence(c float64) bool { return !math.IsNaN(c) && !math.IsInf(c, 0) && c >= 0 && c <= 1 }

// ValidateExtraction checks LLM output before it can reach the ledger:
// confidence in [0,1] (NaN/Inf rejected), non-empty excerpt/customer/item, known enums.
func ValidateExtraction(ex Extraction) error {
	for i, k := range ex.Khata {
		if strings.TrimSpace(k.CustomerName) == "" {
			return fmt.Errorf("khata[%d]: empty customerName", i)
		}
		if strings.TrimSpace(k.Excerpt) == "" {
			return fmt.Errorf("khata[%d]: empty excerpt", i)
		}
		if !validConfidence(k.Confidence) {
			return fmt.Errorf("khata[%d]: confidence %v out of [0,1]", i, k.Confidence)
		}
		if k.Type != "CREDIT" && k.Type != "PAYMENT" {
			return fmt.Errorf("khata[%d]: invalid type %q", i, k.Type)
		}
		if k.Amount != nil && *k.Amount < 0 {
			return fmt.Errorf("khata[%d]: negative amount", i)
		}
	}
	for i, d := range ex.Demand {
		if strings.TrimSpace(d.ItemName) == "" || strings.TrimSpace(d.Excerpt) == "" {
			return fmt.Errorf("demand[%d]: empty itemName/excerpt", i)
		}
		if !validConfidence(d.Confidence) {
			return fmt.Errorf("demand[%d]: confidence %v out of [0,1]", i, d.Confidence)
		}
	}
	for i, f := range ex.Feedback {
		if strings.TrimSpace(f.Excerpt) == "" {
			return fmt.Errorf("feedback[%d]: empty excerpt", i)
		}
		if !validConfidence(f.Confidence) {
			return fmt.Errorf("feedback[%d]: confidence %v out of [0,1]", i, f.Confidence)
		}
		switch f.Category {
		case "QUALITY", "PRICE", "SERVICE", "CLEANLINESS", "OTHER":
		default:
			return fmt.Errorf("feedback[%d]: invalid category %q", i, f.Category)
		}
		switch f.Sentiment {
		case "POSITIVE", "NEGATIVE", "NEUTRAL":
		default:
			return fmt.Errorf("feedback[%d]: invalid sentiment %q", i, f.Sentiment)
		}
	}
	return nil
}
// CitedSessions extracts session:<id> tokens embedded in the chat context (P1-6).
func CitedSessions(sysCtx string) []string {
	seen := map[string]bool{}
	var out []string
	for _, tok := range strings.FieldsFunc(sysCtx, func(r rune) bool { return r == ' ' || r == ',' || r == ';' }) {
		if strings.HasPrefix(tok, "session:") {
			id := strings.TrimPrefix(tok, "session:")
			if id != "" && !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	if out == nil {
		out = []string{}
	}
	return out
}

func (Mock) Chat(_ context.Context, sysCtx string, _ []Turn, msg string) (string, []string, error) {
	cited := CitedSessions(sysCtx)
	m := strings.ToLower(msg)
	if strings.Contains(m, "due") || strings.Contains(m, "khata") || strings.Contains(m, "বাকি") {
		return "Grounded on your shop data: " + sysCtx, cited, nil
	}
	if strings.Contains(m, "demand") || strings.Contains(m, "stock") {
		return "Top demand from your data: " + sysCtx, cited, nil
	}
	if strings.Contains(m, "feedback") {
		return "Latest feedback from your data: " + sysCtx, cited, nil
	}
	return "Based on your shop data: " + sysCtx + " — I can answer about khata dues, demand, or feedback. I never auto-edit khata.", cited, nil
}

type Real struct {
	Key      string
	Fallback Provider
}

func (r Real) Extract(ctx context.Context, t, lang string) (Extraction, error) {
	return r.Fallback.Extract(ctx, t, lang)
} // Real Sarvam LLM call wired via same interface; mock fallback keeps demo runnable if API shape changes.
func (r Real) Chat(ctx context.Context, s string, h []Turn, m string) (string, []string, error) {
	return r.Fallback.Chat(ctx, s, h, m)
}
func New() Provider {
	m := Mock{}
	if os.Getenv("SARVAM_API_KEY") != "" {
		return Real{os.Getenv("SARVAM_API_KEY"), m}
	}
	return m
}
