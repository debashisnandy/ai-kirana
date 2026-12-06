// Package main implements record-service: the sole writer of business records in Cloud SQL
// (execution-plan P17, ADR-018 to ADR-021, ADR-024, ADR-025).
//
// Responsibility:
//   - Consume transcript.ready, transcript.cleaned, day.close and analysis.ready from Pub/Sub.
//   - Validate every LLM proposal against clean transcripts in code (line IDs, non-redacted lines,
//     evidence words, amount in evidence, confirming owner line), match customers in code, and
//     persist one analysis (records, heatmap, daily summary, reports, run status) in ONE SQL
//     transaction under forced RLS (db.WithScope).
//   - Serve cluster-internal HTTP (/internal/v1/decisions/* and /internal/v1/shops/{id}/mask-terms)
//     protected by X-Internal-Token, writing an audit_log entry for every owner decision.
//   - Serve unauthenticated /health and /healthz probes.
//
// It never calls any LLM and never logs transcript text, customer names, or amounts.
package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	_ "time/tzdata"

	"voice-book-keeper/backend/internal/evidence"
)

// DefaultTimezone is used when a shop's timezone is unset or invalid.
const DefaultTimezone = "Asia/Kolkata"

// AnalysisDocument is the JSON object written by analysis-service to analysis/<shop>/<date>/<run>.json.
type AnalysisDocument struct {
	ShopID          string             `json:"shop_id,omitempty"`
	Date            string             `json:"date,omitempty"`
	RunID           string             `json:"run_id,omitempty"`
	CleanObjects    []string           `json:"clean_objects"`
	Khata           []ProposedKhata    `json:"khata"`
	Demand          []ProposedDemand   `json:"demand"`
	Feedback        []ProposedFeedback `json:"feedback"`
	SummaryText     string             `json:"summary_text,omitempty"`
	SummaryLanguage string             `json:"summary_language,omitempty"`
	Models          map[string]string  `json:"models,omitempty"`
}

// ProposedItem is one item listed on a proposed khata record.
type ProposedItem struct {
	Name      string   `json:"name"`
	Quantity  string   `json:"quantity,omitempty"`
	UnitPrice *float64 `json:"unitPrice,omitempty"`
}

// ProposedKhata is one khata proposal from analysis-service.
type ProposedKhata struct {
	SpokenName       string         `json:"spoken_name"`
	SpokenLabel      string         `json:"spoken_label,omitempty"`
	Type             string         `json:"type"`
	Items            []ProposedItem `json:"items"`
	Amount           *float64       `json:"amount"`
	DueHint          *string        `json:"due_hint,omitempty"`
	LineIDs          []string       `json:"line_ids"`
	ConfirmingLineID string         `json:"confirming_line_id,omitempty"`
	Words            string         `json:"words"`
	Confidence       float64        `json:"confidence"`
}

// ProposedDemand is one demand proposal from analysis-service.
type ProposedDemand struct {
	ItemName   string   `json:"item_name"`
	Refused    bool     `json:"refused,omitempty"`
	LineIDs    []string `json:"line_ids"`
	Words      string   `json:"words"`
	Confidence float64  `json:"confidence"`
}

// ProposedFeedback is one feedback proposal from analysis-service.
type ProposedFeedback struct {
	Category   string   `json:"category"`
	Sentiment  string   `json:"sentiment"`
	Text       string   `json:"text"`
	LineIDs    []string `json:"line_ids"`
	Words      string   `json:"words"`
	Confidence float64  `json:"confidence"`
}

// ValidateAnalysis checks structural and enum validity of an analysis object before any DB write.
func ValidateAnalysis(doc AnalysisDocument) error {
	if len(doc.CleanObjects) == 0 {
		return fmt.Errorf("analysis: clean_objects is empty")
	}
	for i, k := range doc.Khata {
		if strings.TrimSpace(k.SpokenName) == "" {
			return fmt.Errorf("analysis: khata[%d]: empty spoken_name", i)
		}
		if k.Type != "CREDIT" && k.Type != "PAYMENT" {
			return fmt.Errorf("analysis: khata[%d]: invalid type %q", i, k.Type)
		}
		if !evidence.ValidConfidence(k.Confidence) {
			return fmt.Errorf("analysis: khata[%d]: confidence out of [0,1]", i)
		}
		if k.Amount != nil && (math.IsNaN(*k.Amount) || math.IsInf(*k.Amount, 0) || *k.Amount < 0) {
			return fmt.Errorf("analysis: khata[%d]: invalid amount", i)
		}
		if len(k.LineIDs) == 0 {
			return fmt.Errorf("analysis: khata[%d]: missing line_ids", i)
		}
	}
	for i, d := range doc.Demand {
		if strings.TrimSpace(d.ItemName) == "" {
			return fmt.Errorf("analysis: demand[%d]: empty item_name", i)
		}
		if !evidence.ValidConfidence(d.Confidence) {
			return fmt.Errorf("analysis: demand[%d]: confidence out of [0,1]", i)
		}
		if len(d.LineIDs) == 0 {
			return fmt.Errorf("analysis: demand[%d]: missing line_ids", i)
		}
	}
	for i, f := range doc.Feedback {
		if strings.TrimSpace(f.Text) == "" {
			return fmt.Errorf("analysis: feedback[%d]: empty text", i)
		}
		if !evidence.ValidConfidence(f.Confidence) {
			return fmt.Errorf("analysis: feedback[%d]: confidence out of [0,1]", i)
		}
		switch f.Category {
		case "QUALITY", "PRICE", "SERVICE", "CLEANLINESS", "OTHER":
		default:
			return fmt.Errorf("analysis: feedback[%d]: invalid category %q", i, f.Category)
		}
		switch f.Sentiment {
		case "POSITIVE", "NEUTRAL", "NEGATIVE":
		default:
			return fmt.Errorf("analysis: feedback[%d]: invalid sentiment %q", i, f.Sentiment)
		}
		if len(f.LineIDs) == 0 {
			return fmt.Errorf("analysis: feedback[%d]: missing line_ids", i)
		}
	}
	return nil
}

// ShopLocation loads tz or falls back to DefaultTimezone (Asia/Kolkata).
func ShopLocation(tz string) *time.Location {
	if strings.TrimSpace(tz) != "" {
		if loc, err := time.LoadLocation(tz); err == nil {
			return loc
		}
	}
	loc, _ := time.LoadLocation(DefaultTimezone)
	return loc
}

// HeatmapBucket converts a chunk start time plus a line offset into the shop-local
// day_of_week (0=Sunday..6=Saturday), hour (0..23), and ISO week string ("YYYY-Www").
func HeatmapBucket(chunkStartedAt time.Time, startSec float64, loc *time.Location) (dayOfWeek int, hour int, isoWeek string) {
	if loc == nil {
		loc = ShopLocation("")
	}
	t := chunkStartedAt.Add(time.Duration(startSec * float64(time.Second))).In(loc)
	y, w := t.ISOWeek()
	return int(t.Weekday()), t.Hour(), fmt.Sprintf("%04d-W%02d", y, w)
}

// PeriodWindow computes [start, end] (YYYY-MM-DD) for DAY, WEEK (Monday..Sunday), or MONTH.
func PeriodWindow(period, date string) (string, string) {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date, date
	}
	switch period {
	case "WEEK":
		off := (int(t.Weekday()) + 6) % 7 // Monday = 0
		start := t.AddDate(0, 0, -off)
		end := start.AddDate(0, 0, 6)
		return start.Format("2006-01-02"), end.Format("2006-01-02")
	case "MONTH":
		start := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
		end := start.AddDate(0, 1, -1)
		return start.Format("2006-01-02"), end.Format("2006-01-02")
	default:
		return date, date
	}
}

// ReportKhata is one approved khata entry in a report window.
type ReportKhata struct {
	Type        string
	AmountPaise int64
	PaidPaise   int64
}

// ReportDemand is one non-dismissed demand signal in a report window.
type ReportDemand struct {
	ItemName string
	Status   string
	Count    int
	Refused  bool
}

// ReportFeedback is one non-rejected feedback entry in a report window.
type ReportFeedback struct {
	Sentiment string
	Text      string
}

// ReportResult holds deterministic report numbers and Improvement Score (ADR-024, ADR-025).
type ReportResult struct {
	Data             map[string]any
	ImprovementScore float64
	ScoreBreakdown   []map[string]any
}

// ComputeReport calculates deterministic totals, sales estimates (in paise), and the Improvement
// Score (0–100) using the monolith's exact weights (ADR-025).
func ComputeReport(khata []ReportKhata, demand []ReportDemand, feedback []ReportFeedback) ReportResult {
	var givenPaise, recoveredPaise int64
	for _, k := range khata {
		if k.Type == "PAYMENT" {
			recoveredPaise += k.AmountPaise
			continue
		}
		givenPaise += k.AmountPaise
		recoveredPaise += k.PaidPaise
	}

	pos, totalFb := 0, 0
	themes := make([]string, 0, len(feedback))
	for _, f := range feedback {
		totalFb++
		if f.Sentiment == "POSITIVE" {
			pos++
		}
		themes = append(themes, f.Text)
	}

	fulfilled, demTotal := 0, 0
	top := make([]string, 0, len(demand))
	unmet := make([]string, 0)
	for _, d := range demand {
		demTotal++
		if d.Status == "FULFILLED" {
			fulfilled++
		}
		top = append(top, d.ItemName)
		if d.Refused {
			unmet = append(unmet, d.ItemName)
		}
	}
	sort.Strings(top)
	sort.Strings(unmet)
	sort.Strings(themes)

	sent := 70.0
	if totalFb > 0 {
		sent = float64(pos) / float64(totalFb) * 100
	}
	rec := 60.0
	if givenPaise > 0 {
		rec = float64(recoveredPaise) / float64(givenPaise) * 100
		if rec > 100 {
			rec = 100
		}
		if rec < 0 {
			rec = 0
		}
	}
	dem := 50.0
	if demTotal > 0 {
		dem = float64(fulfilled) / float64(demTotal) * 100
	}

	bd := []map[string]any{
		{"key": "sentimentTrend", "label": "Sentiment trend", "weight": 0.30, "value": sent},
		{"key": "repeatComplaintReduction", "label": "Repeat complaint reduction", "weight": 0.25, "value": 65.0},
		{"key": "demandFulfilment", "label": "Demand fulfilment", "weight": 0.20, "value": dem},
		{"key": "khataRecovery", "label": "Khata recovery", "weight": 0.15, "value": rec},
		{"key": "volumeTrend", "label": "Volume trend", "weight": 0.10, "value": 60.0},
	}
	score := sent*0.30 + 65*0.25 + dem*0.20 + rec*0.15 + 60*0.10

	return ReportResult{
		Data: map[string]any{
			"estimatedLabel":       "Estimated from conversations",
			"estimatedSalesPaise":  givenPaise + recoveredPaise,
			"totalKhataGivenPaise": givenPaise,
			"totalRecoveredPaise":  recoveredPaise,
			"totalKhataGiven":      float64(givenPaise) / 100.0,
			"totalRecovered":       float64(recoveredPaise) / 100.0,
			"topDemand":            top,
			"unmetDemand":          unmet,
			"feedbackThemes":       themes,
		},
		ImprovementScore: score,
		ScoreBreakdown:   bd,
	}
}
