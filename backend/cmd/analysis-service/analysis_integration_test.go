//go:build integration

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	contractv4 "voice-book-keeper/backend/internal/contract/v4"
	"voice-book-keeper/backend/internal/db"
	"voice-book-keeper/backend/internal/events"
	"voice-book-keeper/backend/internal/evidence"
	"voice-book-keeper/backend/internal/gcs"
	"voice-book-keeper/backend/internal/pubsub"
)

func scratchPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	admin := os.Getenv("GALLA_TEST_DATABASE_URL")
	if admin == "" {
		t.Skip("GALLA_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	name := "galla_an_" + hex.EncodeToString(b)
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = conn.Exec(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)")
		_ = conn.Close(context.Background())
	})
	cfg, err := pgxpool.ParseConfig(admin)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func seedAnalysisData(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO shops (id, name, preferred_language, timezone) VALUES
		   ('shop-demo01','Demo Shop','bn-IN','Asia/Kolkata'),
		   ('shop-other','Other Shop','hi-IN','Asia/Kolkata'),
		   ('shop-empty','Empty Shop','hi-IN','Asia/Kolkata')`,
		`INSERT INTO customers (id, shop_id, name, alternative_names) VALUES
		   ('cust-ramesh','shop-demo01','রমেশ', ARRAY['Building 4']),
		   ('cust-gupta','shop-demo01','গুপ্তা জী', ARRAY['Gupta ji']),
		   ('cust-other','shop-other','Secret Other Customer', ARRAY['Secret Label'])`,
		`INSERT INTO khata_entries (id, shop_id, customer_id, spoken_name, type, amount_paise, paid_paise, evidence, confidence, status) VALUES
		   ('kh-ramesh-500','shop-demo01','cust-ramesh','রমেশ','CREDIT',50000,0,'{"words":"রমেশ ₹500 বাকি"}',0.95,'APPROVED'),
		   ('kh-gupta-300','shop-demo01','cust-gupta','গুপ্তা জী','CREDIT',30000,0,'{"words":"গুপ্তা জী ₹300 বাকি"}',0.92,'APPROVED'),
		   ('kh-pending-900','shop-demo01','cust-ramesh','রমেশ','CREDIT',90000,0,'{"words":"রমেশ ৯০০"}',0.50,'PENDING'),
		   ('kh-rejected-100','shop-demo01','cust-ramesh','রমেশ','CREDIT',10000,0,'{"words":"rejected"}',0.20,'REJECTED'),
		   ('kh-other-999','shop-other','cust-other','Secret Other Customer','CREDIT',99900,0,'{"words":"other shop secret"}',0.95,'APPROVED')`,
		`INSERT INTO demand_signals (id, shop_id, item_name, normalized_item, count, refused, evidence, confidence, status, first_seen_at, last_seen_at) VALUES
		   ('dem-pepsodent','shop-demo01','Pepsodent','pepsodent',4,true,'{"words":"Pepsodent নেই"}',0.9,'OPEN',now(),now()),
		   ('dem-other','shop-other','SecretItem','secretitem',9,true,'{"words":"secret item"}',0.9,'OPEN',now(),now())`,
		`INSERT INTO feedback_entries (id, shop_id, category, sentiment, text, evidence, confidence, status) VALUES
		   ('fb-sugar','shop-demo01','QUALITY','NEGATIVE','Sugar quality complaint','{"words":"চিনি ভালো না"}',0.88,'APPROVED'),
		   ('fb-other','shop-other','PRICE','NEGATIVE','Other shop secret feedback','{"words":"secret"}',0.88,'APPROVED')`,
		`INSERT INTO demand_heatmap (shop_id, normalized_item, day_of_week, hour, period, requests, refused) VALUES
		   ('shop-demo01','pepsodent',5,18,'all',4,2),
		   ('shop-other','secretitem',1,10,'all',9,9)`,
		`INSERT INTO daily_summaries (id, shop_id, shop_date, summary_text, language, model_version) VALUES
		   ('sum-demo-1','shop-demo01','2026-12-05','গতকাল ₹800 বাকি ও Pepsodent চাহিদা ছিল।','bn-IN','gemini-3.5-flash'),
		   ('sum-other-1','shop-other','2026-12-05','Other shop summary secret','hi-IN','gemini-3.5-flash')`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
}

// TestIntegration_GallaAnalysisRoleIsReadOnly verifies that galla_analysis cannot write to any
// business table (execution-plan P19, ADR-021).
func TestIntegration_GallaAnalysisRoleIsReadOnly(t *testing.T) {
	pool := scratchPool(t)
	seedAnalysisData(t, pool)
	ctx := context.Background()

	writes := []struct {
		name string
		sql  string
	}{
		{"insert customer", `INSERT INTO customers (id, shop_id, name) VALUES ('c-bad','shop-demo01','Bad')`},
		{"update khata", `UPDATE khata_entries SET amount_paise = 1 WHERE id = 'kh-ramesh-500'`},
		{"delete demand", `DELETE FROM demand_signals WHERE id = 'dem-pepsodent'`},
		{"insert summary", `INSERT INTO daily_summaries (id, shop_id, shop_date, summary_text, language, model_version) VALUES ('s-bad','shop-demo01','2026-12-06','x','hi-IN','m')`},
		{"update shop", `UPDATE shops SET name = 'Hacked' WHERE id = 'shop-demo01'`},
	}
	for _, tc := range writes {
		err := db.WithScope(ctx, pool, db.Scope{ShopID: "shop-demo01", Role: "galla_analysis"}, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, tc.sql)
			return err
		})
		if err == nil {
			t.Errorf("galla_analysis was allowed to %s — must be read-only!", tc.name)
		}
	}
}

// TestIntegration_HintsAndChat_RLSAndContractExamples runs analysis-service under the real
// galla_analysis role against Postgres 16, checking cross-shop isolation, hints, chat sources,
// no-data refusal, and P15 contract examples i11-chat and i12-report-text.
func TestIntegration_HintsAndChat_RLSAndContractExamples(t *testing.T) {
	pool := scratchPool(t)
	seedAnalysisData(t, pool)
	ctx := context.Background()

	// 1. Hints under galla_analysis: sees shop-demo01 only, never shop-other.
	svcHints := &Service{DB: pool, Role: "galla_analysis"}
	hints, shopLang, err := svcHints.loadHintsAndLang(ctx, "shop-demo01")
	if err != nil {
		t.Fatalf("loadHintsAndLang: %v", err)
	}
	if shopLang != "bn-IN" {
		t.Fatalf("shopLang = %q, want bn-IN", shopLang)
	}
	joinedCust := strings.Join(hints.Customers, "|")
	if !strings.Contains(joinedCust, "রমেশ") || !strings.Contains(joinedCust, "Building 4") {
		t.Fatalf("missing expected customer hints: %v", hints.Customers)
	}
	if strings.Contains(joinedCust, "Secret Other Customer") {
		t.Fatalf("RLS leak in customer hints: %v", hints.Customers)
	}
	joinedItems := strings.Join(hints.FrequentItems, "|")
	if !strings.Contains(joinedItems, "Pepsodent") || strings.Contains(joinedItems, "SecretItem") {
		t.Fatalf("unexpected frequent item hints: %v", hints.FrequentItems)
	}

	// 2. Chat facts under galla_analysis: includes KHATA, DEMAND, FEEDBACK, HEATMAP, SUMMARY;
	// excludes REJECTED khata and shop-other rows; marks PENDING clearly.
	facts, _, err := svcHints.loadChatFacts(ctx, "shop-demo01")
	if err != nil {
		t.Fatalf("loadChatFacts: %v", err)
	}
	kinds := map[string]bool{}
	var allText strings.Builder
	for _, f := range facts {
		kinds[f.Source.Kind] = true
		allText.WriteString(f.Source.Kind + ":" + f.Source.ID + " " + f.Text + "\n")
	}
	for _, k := range []string{"KHATA", "DEMAND", "FEEDBACK", "HEATMAP", "SUMMARY"} {
		if !kinds[k] {
			t.Errorf("chat facts missing source kind %s", k)
		}
	}
	dump := allText.String()
	if strings.Contains(dump, "Secret Other") || strings.Contains(dump, "SecretItem") || strings.Contains(dump, "kh-rejected-100") {
		t.Fatalf("RLS leak or rejected record in chat facts:\n%s", dump)
	}
	if !strings.Contains(dump, "PENDING_OWNER_APPROVAL") || !strings.Contains(dump, `due_rupees=500`) {
		t.Fatalf("expected approved due 500 and pending label in chat facts:\n%s", dump)
	}

	// 3. Validate P15 contract examples i11-chat and i12-report-text against live HTTP handler.
	tok := strings.Repeat("z", 32)
	chatAnswer := `{"answer":"রমেশ ₹500, গুপ্তা জী ₹300।","sources":["KHATA:kh-ramesh-500","KHATA:kh-gupta-300"]}`
	reportAnswer := "इस हफ्ते ₹980 उधार दिया गया और ₹700 वापस आए (अनुमान)।"
	az, doer := newTestAnalyzer(chatAnswer, reportAnswer)
	svc := &Service{DB: pool, Analyzer: az, InternalToken: tok, Role: "galla_analysis"}
	h := svc.Handler()

	type internalExample struct {
		Method         string          `json:"method"`
		Path           string          `json:"path"`
		Status         int             `json:"status"`
		RequestSchema  string          `json:"requestSchema"`
		Request        json.RawMessage `json:"request"`
		ResponseSchema string          `json:"responseSchema"`
	}
	for _, name := range []string{"i11-chat.json", "i12-report-text.json"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "internal", "contract", "v4", "examples", name))
		if err != nil {
			t.Fatal(err)
		}
		var ex internalExample
		if err := json.Unmarshal(raw, &ex); err != nil {
			t.Fatal(err)
		}
		if problems := contractv4.Validate(ex.RequestSchema, ex.Request); len(problems) > 0 {
			t.Fatalf("%s request schema: %v", name, problems)
		}
		req := httptest.NewRequest(ex.Method, ex.Path, bytes.NewReader(ex.Request))
		req.Header.Set("X-Internal-Token", tok)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != ex.Status {
			t.Fatalf("%s: status = %d want %d body=%s", name, rec.Code, ex.Status, rec.Body.String())
		}
		if problems := contractv4.Validate(ex.ResponseSchema, rec.Body.Bytes()); len(problems) > 0 {
			t.Fatalf("%s response schema: %v (body=%s)", name, problems, rec.Body.String())
		}
	}

	// 4. Empty shop returns refusal with 0 sources and makes NO additional LLM call.
	callsBefore := len(doer.bodies)
	emptyBody := `{"shopId":"shop-empty","userId":"usr-1","message":"किसका उधार बाकी है?"}`
	reqEmpty := httptest.NewRequest(http.MethodPost, "/internal/v1/chat", strings.NewReader(emptyBody))
	reqEmpty.Header.Set("X-Internal-Token", tok)
	recEmpty := httptest.NewRecorder()
	h.ServeHTTP(recEmpty, reqEmpty)
	if recEmpty.Code != http.StatusOK {
		t.Fatalf("empty shop chat status=%d body=%s", recEmpty.Code, recEmpty.Body.String())
	}
	if len(doer.bodies) != callsBefore {
		t.Fatalf("empty shop must not call LLM: calls before=%d after=%d", callsBefore, len(doer.bodies))
	}
	var emptyResp chatResponse
	_ = json.Unmarshal(recEmpty.Body.Bytes(), &emptyResp)
	if len(emptyResp.Sources) != 0 || emptyResp.Language != "hi-IN" {
		t.Fatalf("unexpected empty shop response: %+v", emptyResp)
	}

	// 5. HandleDayReady reads hints from Postgres under galla_analysis and publishes analysis.ready.
	st := gcs.NewFake()
	ps := pubsub.NewFake()
	ps.Subscribe("record", events.TopicAnalysisReady, events.DLQTopic("record"), events.MaxDeliveryAttempts)
	ct := evidence.CleanTranscript{
		SessionID: "sess-1", ChunkID: "ch-1", ShopID: "shop-demo01", ShopDate: "2026-12-06", Language: "bn-IN",
		Lines: []evidence.CleanLine{
			{ID: "L0001", Speaker: "A", Role: "shopkeeper", Text: "রমেশ দা ₹500 খাতায় লিখে দিলাম", StartSec: 0, EndSec: 3, Label: "BUSINESS"},
		},
	}
	ctBytes, _ := json.Marshal(ct)
	ctObj := "transcripts/clean/shop-demo01/2026-12-06/ch-1.json"
	_ = st.Put(ctx, ctObj, "application/json", ctBytes)

	azDay, doerDay := newTestAnalyzer(
		`{"khata":[{"spokenName":"রমেশ","type":"CREDIT","items":[],"amount":500,"lineIds":["L0001"],"confirmingLineId":"L0001","words":"রমেশ দা ₹500 খাতায় লিখে দিলাম","confidence":0.95}],"demand":[],"feedback":[]}`,
		"আজ ₹500 বাকি (অनुमान) প্রস্তাব করা হয়েছে।",
	)
	daySvc := &Service{DB: pool, GCS: st, PubSub: ps, Analyzer: azDay, Role: "galla_analysis", Now: time.Now}
	evData, _ := events.Encode(events.DayReady{
		Envelope:     events.Envelope{SchemaVersion: 1, MessageID: "m-int-1", ShopID: "shop-demo01", OccurredAt: time.Now().UTC()},
		Date:         "2026-12-06",
		RunID:        "run-int-1",
		CleanObjects: []string{ctObj},
	})
	if err := daySvc.HandleDayReady(ctx, pubsub.Message{Data: evData}); err != nil {
		t.Fatalf("HandleDayReady integration: %v", err)
	}
	extractPrompt, _ := json.Marshal(doerDay.bodies[0])
	if !strings.Contains(string(extractPrompt), "Building 4") || !strings.Contains(string(extractPrompt), "Pepsodent") {
		t.Fatalf("expected DB hints in extraction prompt: %s", extractPrompt)
	}
	if strings.Contains(string(extractPrompt), "Secret Other") {
		t.Fatalf("RLS leak in extraction hints: %s", extractPrompt)
	}
}
