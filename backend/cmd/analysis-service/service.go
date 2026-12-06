// Package main implements analysis-service: read-only Gemini 3.5 Flash analysis of one shop day
// (extraction with line IDs, daily summary text, report explanation text, and grounded assistant;
// execution-plan P19, ADR-021, ADR-024 to ADR-026).
//
// It NEVER writes to Cloud SQL (galla_analysis is SELECT-only under forced RLS), never invents
// numbers in text, and never logs transcript text, customer names, or amounts.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"voice-book-keeper/backend/internal/db"
	"voice-book-keeper/backend/internal/events"
	"voice-book-keeper/backend/internal/evidence"
	"voice-book-keeper/backend/internal/gcs"
	"voice-book-keeper/backend/internal/llm"
	"voice-book-keeper/backend/internal/pubsub"
)

// Analyzer is the LLM surface used by analysis-service (implemented by llm.Gemini).
type Analyzer interface {
	ExtractDay(ctx context.Context, day llm.Day, lang string, hints llm.Hints) (llm.DayExtraction, error)
	DailySummary(ctx context.Context, lang string, facts llm.Facts, empty bool) (string, error)
	ReportText(ctx context.Context, period, periodStart, lang string, numbers llm.Facts) (string, error)
	ChatFacts(ctx context.Context, facts []llm.Fact, msg, lang string) (string, []llm.Source, error)
	TextModel() string
}

// AnalysisDocument is the JSON object written to analysis/<shop>/<date>/<run>.json and consumed
// by record-service (cmd/record-service/types.go).
type AnalysisDocument struct {
	ShopID          string            `json:"shop_id,omitempty"`
	Date            string            `json:"date,omitempty"`
	RunID           string            `json:"run_id,omitempty"`
	CleanObjects    []string          `json:"clean_objects"`
	Khata           []llm.DayKhata    `json:"khata"`
	Demand          []llm.DayDemand   `json:"demand"`
	Feedback        []llm.DayFeedback `json:"feedback"`
	SummaryText     string            `json:"summary_text,omitempty"`
	SummaryLanguage string            `json:"summary_language,omitempty"`
	Models          map[string]string `json:"models,omitempty"`
}

// Service implements analysis-service's day.ready consumer and internal HTTP endpoints.
type Service struct {
	DB            db.Beginner
	GCS           gcs.Store
	PubSub        pubsub.Client
	Analyzer      Analyzer
	TopicPrefix   string
	InternalToken string
	Now           func() time.Time
	Role          string // optional SET LOCAL ROLE for integration tests (e.g. "galla_analysis")
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now().UTC()
}

func (s *Service) topic(name string) string { return s.TopicPrefix + name }

func (s *Service) scope(shopID string) db.Scope {
	return db.Scope{ShopID: shopID, Role: s.Role}
}

func (s *Service) modelName() string {
	if s.Analyzer != nil {
		if m := strings.TrimSpace(s.Analyzer.TextModel()); m != "" {
			return m
		}
	}
	return "gemini-3.5-flash"
}

// HandleDayReady loads the day's clean transcripts in order, reads shop hints from the read-only
// database role, runs extraction + daily summary, writes analysis/<shop>/<date>/<run>.json to
// Cloud Storage, and publishes analysis.ready.
func (s *Service) HandleDayReady(ctx context.Context, m pubsub.Message) error {
	ev, err := events.Decode[events.DayReady](m.Data)
	if err != nil {
		return fmt.Errorf("analysis-service: decode day.ready: %w", err)
	}

	transcripts := make([]evidence.CleanTranscript, 0, len(ev.CleanObjects))
	for _, obj := range ev.CleanObjects {
		ct, err := s.loadCleanTranscript(ctx, obj)
		if err != nil {
			return err
		}
		transcripts = append(transcripts, ct)
	}

	day := llm.BuildDay(transcripts)

	hints, shopLang, err := s.loadHintsAndLang(ctx, ev.ShopID)
	if err != nil {
		return fmt.Errorf("analysis-service: load hints: %w", err)
	}

	extractLang := day.Language
	if extractLang == "" {
		extractLang = shopLang
	}
	if extractLang == "" {
		extractLang = "hi-IN"
	}

	ex, err := s.Analyzer.ExtractDay(ctx, day, extractLang, hints)
	if err != nil {
		return fmt.Errorf("analysis-service: extract day: %w", err)
	}
	if ex.Khata == nil {
		ex.Khata = []llm.DayKhata{}
	}
	if ex.Demand == nil {
		ex.Demand = []llm.DayDemand{}
	}
	if ex.Feedback == nil {
		ex.Feedback = []llm.DayFeedback{}
	}

	summaryLang := shopLang
	if summaryLang == "" {
		summaryLang = extractLang
	}
	empty := len(day.Lines) == 0 || (len(ex.Khata) == 0 && len(ex.Demand) == 0 && len(ex.Feedback) == 0)
	summaryText, err := s.Analyzer.DailySummary(ctx, summaryLang, llm.SummaryFacts(ev.Date, ex), empty)
	if err != nil {
		return fmt.Errorf("analysis-service: daily summary: %w", err)
	}

	models := map[string]string{"text": s.modelName()}
	doc := AnalysisDocument{
		ShopID:          ev.ShopID,
		Date:            ev.Date,
		RunID:           ev.RunID,
		CleanObjects:    ev.CleanObjects,
		Khata:           ex.Khata,
		Demand:          ex.Demand,
		Feedback:        ex.Feedback,
		SummaryText:     strings.TrimSpace(summaryText),
		SummaryLanguage: summaryLang,
		Models:          models,
	}
	docBytes, err := json.Marshal(doc)
	if err != nil {
		return fmt.Errorf("analysis-service: marshal analysis: %w", err)
	}

	analysisObj := fmt.Sprintf("analysis/%s/%s/%s.json", ev.ShopID, ev.Date, ev.RunID)
	if err := s.GCS.Put(ctx, analysisObj, "application/json", docBytes); err != nil {
		return fmt.Errorf("analysis-service: write analysis object: %w", err)
	}

	msgID := "ar-" + ev.RunID
	if len(msgID) > 128 {
		msgID = msgID[:128]
	}
	ready := events.AnalysisReady{
		Envelope: events.Envelope{
			SchemaVersion: events.SchemaVersion,
			MessageID:     msgID,
			ShopID:        ev.ShopID,
			OccurredAt:    s.now().UTC(),
		},
		Date:           ev.Date,
		RunID:          ev.RunID,
		AnalysisObject: analysisObj,
		Models:         models,
	}
	payload, err := events.Encode(ready)
	if err != nil {
		return fmt.Errorf("analysis-service: encode analysis.ready: %w", err)
	}
	if _, err := s.PubSub.Publish(ctx, s.topic(events.TopicAnalysisReady), payload, nil); err != nil {
		return fmt.Errorf("analysis-service: publish analysis.ready: %w", err)
	}
	return nil
}

func (s *Service) loadCleanTranscript(ctx context.Context, obj string) (evidence.CleanTranscript, error) {
	rc, err := s.GCS.Open(ctx, obj)
	if err != nil {
		return evidence.CleanTranscript{}, fmt.Errorf("analysis-service: open %s: %w", obj, err)
	}
	raw, rerr := io.ReadAll(io.LimitReader(rc, 32<<20))
	_ = rc.Close()
	if rerr != nil {
		return evidence.CleanTranscript{}, fmt.Errorf("analysis-service: read %s: %w", obj, rerr)
	}
	var ct evidence.CleanTranscript
	if err := json.Unmarshal(raw, &ct); err != nil {
		return evidence.CleanTranscript{}, fmt.Errorf("analysis-service: parse %s: %w", obj, err)
	}
	return ct, nil
}

// loadHintsAndLang reads the shop's preferred language, customer names/labels, and frequent
// demand items using the read-only DB role under forced RLS.
func (s *Service) loadHintsAndLang(ctx context.Context, shopID string) (llm.Hints, string, error) {
	if s.DB == nil {
		return llm.Hints{}, "", nil
	}
	var hints llm.Hints
	var shopLang string
	err := db.WithScope(ctx, s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT preferred_language FROM shops WHERE id = $1`, shopID).Scan(&shopLang); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		cRows, err := tx.Query(ctx, `SELECT name, alternative_names FROM customers ORDER BY id LIMIT 200`)
		if err != nil {
			return err
		}
		for cRows.Next() {
			var name string
			var alts []string
			if err := cRows.Scan(&name, &alts); err != nil {
				cRows.Close()
				return err
			}
			if name = strings.TrimSpace(name); name != "" {
				hints.Customers = append(hints.Customers, name)
			}
			for _, a := range alts {
				if a = strings.TrimSpace(a); a != "" {
					hints.Customers = append(hints.Customers, a)
				}
			}
		}
		if err := cRows.Err(); err != nil {
			cRows.Close()
			return err
		}
		cRows.Close()

		dRows, err := tx.Query(ctx, `
			SELECT item_name
			FROM demand_signals
			WHERE status <> 'DISMISSED'
			GROUP BY item_name
			ORDER BY SUM(count) DESC, item_name ASC
			LIMIT 50`)
		if err != nil {
			return err
		}
		for dRows.Next() {
			var item string
			if err := dRows.Scan(&item); err != nil {
				dRows.Close()
				return err
			}
			if item = strings.TrimSpace(item); item != "" {
				hints.FrequentItems = append(hints.FrequentItems, item)
			}
		}
		if err := dRows.Err(); err != nil {
			dRows.Close()
			return err
		}
		dRows.Close()
		return nil
	})
	return hints, strings.TrimSpace(shopLang), err
}

// loadChatFacts builds the assistant's grounded read-only view of the shop (ADR-026) from
// khata dues/entries, demand signals, feedback, demand heatmap, and daily summaries.
func (s *Service) loadChatFacts(ctx context.Context, shopID string) ([]llm.Fact, string, error) {
	if s.DB == nil {
		return nil, "", nil
	}
	var facts []llm.Fact
	var shopLang string

	err := db.WithScope(ctx, s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT preferred_language FROM shops WHERE id = $1`, shopID).Scan(&shopLang); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		// 1. Khata entries + derived approved customer dues (ADR-020: balances never stored).
		type dueAgg struct {
			name     string
			duePaise int64
			entries  int
			firstID  string
		}
		dues := map[string]*dueAgg{}
		var dueKeys []string

		kRows, err := tx.Query(ctx, `
			SELECT k.id, COALESCE(k.customer_id, ''), COALESCE(c.name, k.spoken_name), k.type,
			       k.amount_paise, k.paid_paise, k.status, COALESCE(k.evidence->>'words', '')
			FROM khata_entries k
			LEFT JOIN customers c ON c.id = k.customer_id
			WHERE k.status <> 'REJECTED'
			ORDER BY k.created_at DESC, k.id ASC
			LIMIT 100`)
		if err != nil {
			return err
		}
		var khataFacts []llm.Fact
		for kRows.Next() {
			var id, custID, name, typ, status, words string
			var amtPaise, paidPaise *int64
			if err := kRows.Scan(&id, &custID, &name, &typ, &amtPaise, &paidPaise, &status, &words); err != nil {
				kRows.Close()
				return err
			}
			amtStr := "unknown"
			if amtPaise != nil {
				amtStr = formatPaiseRupees(*amtPaise)
			}
			state := "PENDING_OWNER_APPROVAL"
			if status == "APPROVED" {
				state = "APPROVED"
				if custID != "" && amtPaise != nil {
					agg, ok := dues[custID]
					if !ok {
						agg = &dueAgg{name: name, firstID: id}
						dues[custID] = agg
						dueKeys = append(dueKeys, custID)
					}
					agg.entries++
					if typ == "PAYMENT" {
						agg.duePaise -= *amtPaise
					} else {
						paid := int64(0)
						if paidPaise != nil {
							paid = *paidPaise
						}
						agg.duePaise += *amtPaise - paid
					}
				}
			}
			khataFacts = append(khataFacts, llm.Fact{
				Source: llm.Source{Kind: "KHATA", ID: id},
				Text: fmt.Sprintf("khata_entry: customer=%s type=%s amount_rupees=%s status=%s evidence=%s",
					strconv.Quote(name), typ, amtStr, state, strconv.Quote(words)),
			})
		}
		if err := kRows.Err(); err != nil {
			kRows.Close()
			return err
		}
		kRows.Close()

		sort.Strings(dueKeys)
		for _, ck := range dueKeys {
			agg := dues[ck]
			facts = append(facts, llm.Fact{
				Source: llm.Source{Kind: "KHATA", ID: agg.firstID},
				Text: fmt.Sprintf("khata_due: customer=%s due_rupees=%s approved_entries=%d",
					strconv.Quote(agg.name), formatPaiseRupees(agg.duePaise), agg.entries),
			})
		}
		facts = append(facts, khataFacts...)

		// 2. Demand signals.
		dRows, err := tx.Query(ctx, `
			SELECT id, item_name, count, refused, status, COALESCE(evidence->>'words', '')
			FROM demand_signals
			WHERE status <> 'DISMISSED'
			ORDER BY last_seen_at DESC, id ASC
			LIMIT 50`)
		if err != nil {
			return err
		}
		for dRows.Next() {
			var id, item, status, words string
			var count int
			var refused bool
			if err := dRows.Scan(&id, &item, &count, &refused, &status, &words); err != nil {
				dRows.Close()
				return err
			}
			facts = append(facts, llm.Fact{
				Source: llm.Source{Kind: "DEMAND", ID: id},
				Text: fmt.Sprintf("demand: item=%s count=%d refused=%t status=%s evidence=%s",
					strconv.Quote(item), count, refused, status, strconv.Quote(words)),
			})
		}
		if err := dRows.Err(); err != nil {
			dRows.Close()
			return err
		}
		dRows.Close()

		// 3. Feedback entries.
		fRows, err := tx.Query(ctx, `
			SELECT id, category, sentiment, text, status, COALESCE(evidence->>'words', '')
			FROM feedback_entries
			WHERE status <> 'REJECTED'
			ORDER BY created_at DESC, id ASC
			LIMIT 50`)
		if err != nil {
			return err
		}
		for fRows.Next() {
			var id, cat, sent, text, status, words string
			if err := fRows.Scan(&id, &cat, &sent, &text, &status, &words); err != nil {
				fRows.Close()
				return err
			}
			facts = append(facts, llm.Fact{
				Source: llm.Source{Kind: "FEEDBACK", ID: id},
				Text: fmt.Sprintf("feedback: category=%s sentiment=%s text=%s status=%s evidence=%s",
					cat, sent, strconv.Quote(text), status, strconv.Quote(words)),
			})
		}
		if err := fRows.Err(); err != nil {
			fRows.Close()
			return err
		}
		fRows.Close()

		// 4. Demand heatmap (all-time buckets).
		hRows, err := tx.Query(ctx, `
			SELECT normalized_item, day_of_week, hour, requests, refused
			FROM demand_heatmap
			WHERE period = 'all'
			ORDER BY requests DESC, normalized_item ASC, day_of_week ASC, hour ASC
			LIMIT 30`)
		if err != nil {
			return err
		}
		dayNames := [...]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
		for hRows.Next() {
			var item string
			var dow, hour, reqs, ref int
			if err := hRows.Scan(&item, &dow, &hour, &reqs, &ref); err != nil {
				hRows.Close()
				return err
			}
			dayLabel := "Day"
			if dow >= 0 && dow < len(dayNames) {
				dayLabel = dayNames[dow]
			}
			facts = append(facts, llm.Fact{
				Source: llm.Source{Kind: "HEATMAP", ID: heatmapSourceID(item, dow, hour)},
				Text: fmt.Sprintf("heatmap: item=%s day=%s hour=%02d:00 requests=%d refused=%d",
					strconv.Quote(item), dayLabel, hour, reqs, ref),
			})
		}
		if err := hRows.Err(); err != nil {
			hRows.Close()
			return err
		}
		hRows.Close()

		// 5. Recent daily summaries.
		sRows, err := tx.Query(ctx, `
			SELECT id, to_char(shop_date, 'YYYY-MM-DD'), summary_text
			FROM daily_summaries
			ORDER BY shop_date DESC, id ASC
			LIMIT 14`)
		if err != nil {
			return err
		}
		for sRows.Next() {
			var id, date, text string
			if err := sRows.Scan(&id, &date, &text); err != nil {
				sRows.Close()
				return err
			}
			facts = append(facts, llm.Fact{
				Source: llm.Source{Kind: "SUMMARY", ID: id},
				Text:   fmt.Sprintf("daily_summary: date=%s text=%s", date, strconv.Quote(text)),
			})
		}
		if err := sRows.Err(); err != nil {
			sRows.Close()
			return err
		}
		sRows.Close()

		return nil
	})
	return facts, strings.TrimSpace(shopLang), err
}

func formatPaiseRupees(paise int64) string {
	return strconv.FormatFloat(float64(paise)/100.0, 'f', -1, 64)
}

// heatmapSourceID builds a contract-valid source ID (^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$).
func heatmapSourceID(item string, dow, hour int) string {
	var b strings.Builder
	b.WriteString("hm-")
	for _, r := range strings.ToLower(strings.TrimSpace(item)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '.' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
		if b.Len() >= 100 {
			break
		}
	}
	fmt.Fprintf(&b, "-d%d-h%02d", dow, hour)
	return b.String()
}
