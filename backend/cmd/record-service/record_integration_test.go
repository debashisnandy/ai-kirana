//go:build integration

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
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
	rand.Read(b)
	name := "galla_rec_" + hex.EncodeToString(b)
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		conn.Exec(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)")
		conn.Close(context.Background())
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

func seedShopsAndRun(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	sum1 := strings.Repeat("1", 64)
	sum2 := strings.Repeat("2", 64)
	for _, q := range []string{
		`INSERT INTO shops (id, name, preferred_language, timezone) VALUES ('shop-a','Shop A','hi-IN','Asia/Kolkata'), ('shop-b','Shop B','bn-IN','Asia/Kolkata')`,
		`INSERT INTO devices (id, shop_id, label) VALUES ('dev-a','shop-a','Counter'), ('dev-b','shop-b','Counter')`,
		`INSERT INTO sessions (id, shop_id, shop_date, device_id, started_at, clean_transcript_path, status)
		 VALUES ('sess-a1','shop-a','2026-12-06','dev-a','2026-12-06T04:00:00Z','transcripts/clean/shop-a/2026-12-06/ch-a1.json','CLEANED')`,
		`INSERT INTO audio_chunks (id, shop_id, device_id, session_id, chunk_seq, started_at, shop_date, duration_sec, sample_rate, codec, checksum, size_bytes, storage_path, status)
		 VALUES ('ch-a1','shop-a','dev-a','sess-a1',0,'2026-12-06T04:00:00Z','2026-12-06',30,16000,'audio/mpeg','` + sum1 + `',100,'audio/raw/shop-a/2026-12-06/ch-a1.mp3','CLEANED'),
		        ('ch-b1','shop-b','dev-b',NULL,0,'2026-12-06T04:00:00Z','2026-12-06',30,16000,'audio/mpeg','` + sum2 + `',100,'audio/raw/shop-b/2026-12-06/ch-b1.mp3','RECEIVED')`,
		`INSERT INTO processing_runs (id, shop_id, shop_date, requested_by, state, stage, started_at)
		 VALUES ('run-1','shop-a','2026-12-06','owner','RUNNING','ANALYSING','2026-12-06T04:10:00Z')`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("seed: %v\n%s", err, q)
		}
	}
}

func putJSON(t *testing.T, st *gcs.Fake, obj string, v any) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Put(context.Background(), obj, "application/json", b); err != nil {
		t.Fatal(err)
	}
}

func TestIntegration_AnalysisReady_ValidationMatchingHeatmapIdempotency(t *testing.T) {
	pool := scratchPool(t)
	seedShopsAndRun(t, pool)
	ctx := context.Background()

	// Seed two customers named "Shyam" to trigger SAME_NAME ranking, plus an already APPROVED khata.
	for _, q := range []string{
		`INSERT INTO customers (id, shop_id, name, alternative_names)
		 VALUES ('cus-shyam-1','shop-a','Shyam',ARRAY['Building 4']),
		        ('cus-shyam-2','shop-a','Shyam',ARRAY['Market'])`,
		`INSERT INTO khata_entries (id, shop_id, customer_id, spoken_name, session_id, type, amount_paise, evidence, confidence, status)
		 VALUES ('kh-approved-old','shop-a','cus-shyam-1','Shyam','sess-a1','CREDIT',30000,'{"words":"seed"}',0.9,'APPROVED')`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}

	st := gcs.NewFake()
	cleanObj := "transcripts/clean/shop-a/2026-12-06/ch-a1.json"
	putJSON(t, st, cleanObj, evidence.CleanTranscript{
		SessionID: "sess-a1",
		ChunkID:   "ch-a1",
		ShopID:    "shop-a",
		ShopDate:  "2026-12-06",
		StartedAt: time.Date(2026, 12, 6, 4, 0, 0, 0, time.UTC), // 09:30 IST Sunday
		Lines: []evidence.CleanLine{
			{ID: "L0001", Speaker: "B", Role: "customer", Text: "Ramesh ji ka 450 rupay khate mein likh do", StartSec: 1.0, EndSec: 4.0, Label: "BUSINESS"},
			{ID: "L0002", Speaker: "A", Role: "shopkeeper", Text: "Haan Ramesh ji 450 likh diya", StartSec: 4.5, EndSec: 6.5, Label: "BUSINESS"},
			{ID: "L0003", Speaker: "B", Role: "customer", Text: "Shyam bhai ka 300 rupay jama kar lo", StartSec: 8.0, EndSec: 11.0, Label: "BUSINESS"},
			{ID: "L0004", Speaker: "A", Role: "shopkeeper", Text: "Theek hai 300 jama", StartSec: 11.5, EndSec: 13.0, Label: "BUSINESS"},
			{ID: "L0005", Speaker: "B", Role: "customer", Text: "[personal, removed]", StartSec: 14.0, EndSec: 16.0, Label: "NOT_BUSINESS", Redacted: true},
			{ID: "L0006", Speaker: "B", Role: "customer", Text: "Pepsodent khatam ho gaya kya?", StartSec: 20.0, EndSec: 23.0, Label: "BUSINESS"},
			{ID: "L0007", Speaker: "B", Role: "customer", Text: "Chini ki quality bahut achhi hai", StartSec: 25.0, EndSec: 28.0, Label: "BUSINESS"},
		},
	})

	a450 := 450.0
	a300 := 300.0
	a999 := 999.0
	analysisObj := "analysis/shop-a/2026-12-06/run-1.json"
	putJSON(t, st, analysisObj, AnalysisDocument{
		ShopID:          "shop-a",
		Date:            "2026-12-06",
		RunID:           "run-1",
		CleanObjects:    []string{cleanObj},
		SummaryText:     "Ramesh took 450 credit; Pepsodent was out of stock.",
		SummaryLanguage: "en-IN",
		Khata: []ProposedKhata{
			// 1. Valid, clear, new customer "Ramesh" -> 0 review_reasons, PENDING
			{SpokenName: "Ramesh ji", Type: "CREDIT", Amount: &a450, LineIDs: []string{"L0001", "L0002"}, ConfirmingLineID: "L0002", Words: "450 rupay khate mein likh do", Confidence: 0.92},
			// 2. Valid evidence, SAME_NAME ("Shyam"), payment matching cus-shyam-1's 30000 balance
			{SpokenName: "Shyam bhai", Type: "PAYMENT", Amount: &a300, LineIDs: []string{"L0003", "L0004"}, ConfirmingLineID: "L0004", Words: "300 rupay jama kar lo", Confidence: 0.88},
			// 3. Amount missing from excerpt (999 not in L0001) + missing confirming line -> amount_paise=NULL + UNCLEAR_AMOUNT + MISSING_CONFIRMING_LINE
			{SpokenName: "Gupta", Type: "CREDIT", Amount: &a999, LineIDs: []string{"L0001"}, Words: "Ramesh ji ka 450 rupay", Confidence: 0.90},
			// 4. Redacted line cited -> MUST BE DROPPED
			{SpokenName: "Personal", Type: "CREDIT", Amount: &a450, LineIDs: []string{"L0005"}, ConfirmingLineID: "L0002", Words: "[personal, removed]", Confidence: 0.90},
			// 5. Unknown line cited -> MUST BE DROPPED
			{SpokenName: "Ghost", Type: "CREDIT", Amount: &a450, LineIDs: []string{"L9999"}, ConfirmingLineID: "L0002", Words: "450 rupay khate mein", Confidence: 0.90},
		},
		Demand: []ProposedDemand{
			{ItemName: "Pepsodent", Refused: true, LineIDs: []string{"L0006"}, Words: "Pepsodent khatam ho gaya", Confidence: 0.90},
		},
		Feedback: []ProposedFeedback{
			{Category: "QUALITY", Sentiment: "POSITIVE", Text: "Good sugar quality", LineIDs: []string{"L0007"}, Words: "Chini ki quality bahut achhi hai", Confidence: 0.85},
		},
	})

	svc := &Service{
		DB:   pool,
		GCS:  st,
		Role: "galla_record",
		Now:  func() time.Time { return time.Date(2026, 12, 6, 5, 0, 0, 0, time.UTC) },
	}
	payload, err := events.Encode(events.AnalysisReady{
		Envelope:       events.Envelope{SchemaVersion: 1, MessageID: "msg-an-1", ShopID: "shop-a", OccurredAt: time.Now().UTC()},
		Date:           "2026-12-06",
		RunID:          "run-1",
		AnalysisObject: analysisObj,
		Models:         map[string]string{"analysis": "gemini-3.5-flash"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// First delivery succeeds.
	if err := svc.HandleAnalysisReady(ctx, pubsub.Message{ID: "1", Data: payload}); err != nil {
		t.Fatalf("HandleAnalysisReady: %v", err)
	}
	// Duplicate delivery is idempotent (no error, no duplicate rows).
	if err := svc.HandleAnalysisReady(ctx, pubsub.Message{ID: "1", Data: payload}); err != nil {
		t.Fatalf("duplicate HandleAnalysisReady: %v", err)
	}

	// Verify DB state via galla_record scoped to shop-a.
	err = db.WithScope(ctx, pool, db.Scope{ShopID: "shop-a", Role: "galla_record"}, func(tx pgx.Tx) error {
		// 1 approved seed + 3 valid new pending rows (2 invalid dropped) = 4 total khata rows.
		var totalKhata, pendingClear, sameNameRows, unclearRows int
		tx.QueryRow(ctx, `SELECT count(*) FROM khata_entries`).Scan(&totalKhata)
		tx.QueryRow(ctx, `SELECT count(*) FROM khata_entries WHERE status='PENDING' AND cardinality(review_reasons)=0`).Scan(&pendingClear)
		tx.QueryRow(ctx, `SELECT count(*) FROM khata_entries WHERE 'SAME_NAME' = ANY(review_reasons) AND customer_id IS NULL`).Scan(&sameNameRows)
		tx.QueryRow(ctx, `SELECT count(*) FROM khata_entries WHERE 'UNCLEAR_AMOUNT' = ANY(review_reasons) AND 'MISSING_CONFIRMING_LINE' = ANY(review_reasons) AND amount_paise IS NULL`).Scan(&unclearRows)
		if totalKhata != 4 || pendingClear != 1 || sameNameRows != 1 || unclearRows != 1 {
			t.Fatalf("khata counts: total=%d clear=%d sameName=%d unclear=%d", totalKhata, pendingClear, sameNameRows, unclearRows)
		}
		// Verify SAME_NAME ranked cus-shyam-1 first because payment 30000 matches its open balance.
		var candsRaw []byte
		tx.QueryRow(ctx, `SELECT candidates FROM khata_entries WHERE 'SAME_NAME' = ANY(review_reasons)`).Scan(&candsRaw)
		var cands []struct {
			CustomerID string `json:"customer_id"`
		}
		if err := json.Unmarshal(candsRaw, &cands); err != nil || len(cands) != 2 || cands[0].CustomerID != "cus-shyam-1" {
			t.Fatalf("unexpected candidates: %s", string(candsRaw))
		}
		// Verify heatmap bucket in Asia/Kolkata (Sunday 09:30 IST -> dow=0, hour=9, 'all' and '2026-W49').
		var reqs, refs int
		if err := tx.QueryRow(ctx, `SELECT requests, refused FROM demand_heatmap WHERE normalized_item='pepsodent' AND day_of_week=0 AND hour=9 AND period='all'`).Scan(&reqs, &refs); err != nil {
			t.Fatalf("heatmap query: %v", err)
		}
		if reqs != 1 || refs != 1 {
			t.Fatalf("heatmap all: reqs=%d refs=%d", reqs, refs)
		}
		// Verify daily_summaries and reports created.
		var sumCount, repCount int
		tx.QueryRow(ctx, `SELECT count(*) FROM daily_summaries WHERE shop_date='2026-12-06'`).Scan(&sumCount)
		tx.QueryRow(ctx, `SELECT count(*) FROM reports WHERE estimated = true`).Scan(&repCount)
		if sumCount != 1 || repCount != 3 {
			t.Fatalf("summaries=%d reports=%d", sumCount, repCount)
		}
		// Verify processing_runs is DONE.
		var state string
		tx.QueryRow(ctx, `SELECT state FROM processing_runs WHERE id='run-1'`).Scan(&state)
		if state != "DONE" {
			t.Fatalf("run state = %q, want DONE", state)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestIntegration_DayClose_WaitsThenMarksFailedAfter30Min(t *testing.T) {
	pool := scratchPool(t)
	seedShopsAndRun(t, pool)
	ctx := context.Background()

	// Add a second chunk for shop-a still TRANSCRIBING.
	sum3 := strings.Repeat("3", 64)
	if _, err := pool.Exec(ctx, `
		INSERT INTO audio_chunks (id, shop_id, device_id, chunk_seq, started_at, shop_date, duration_sec, sample_rate, codec, checksum, size_bytes, storage_path, status)
		VALUES ('ch-a2','shop-a','dev-a',1,'2026-12-06T04:05:00Z','2026-12-06',30,16000,'audio/mpeg','`+sum3+`',100,'audio/raw/shop-a/2026-12-06/ch-a2.mp3','TRANSCRIBING')`); err != nil {
		t.Fatal(err)
	}

	ps := pubsub.NewFake()
	ps.Subscribe("analysis", events.TopicDayReady, "", 5)

	curTime := time.Date(2026, 12, 6, 4, 20, 0, 0, time.UTC) // only 10 min after run-1 started
	svc := &Service{
		DB:     pool,
		PubSub: ps,
		Role:   "galla_record",
		Now:    func() time.Time { return curTime },
	}
	payload, _ := events.Encode(events.DayClose{
		Envelope: events.Envelope{SchemaVersion: 1, MessageID: "dc-1", ShopID: "shop-a", OccurredAt: curTime},
		Kind:     events.DayCloseOwner,
		Date:     "2026-12-06",
		RunID:    "run-1",
	})

	// Before 30m: returns ErrDayNotReady and publishes nothing.
	if err := svc.HandleDayClose(ctx, pubsub.Message{ID: "1", Data: payload, PublishTime: curTime}); !errors.Is(err, ErrDayNotReady) {
		t.Fatalf("before 30m: got %v, want ErrDayNotReady", err)
	}
	if ps.Pending("analysis") != 0 {
		t.Fatal("published day.ready before 30m timeout")
	}

	// After 31m: marks ch-a2 FAILED_WAITING and publishes day.ready with ch-a1's clean object.
	curTime = time.Date(2026, 12, 6, 4, 41, 0, 0, time.UTC)
	if err := svc.HandleDayClose(ctx, pubsub.Message{ID: "1", Data: payload, PublishTime: curTime}); err != nil {
		t.Fatalf("after 30m: %v", err)
	}
	if ps.Pending("analysis") != 1 {
		t.Fatalf("expected 1 day.ready message, got %d", ps.Pending("analysis"))
	}
	var st string
	pool.QueryRow(ctx, `SELECT status FROM audio_chunks WHERE id='ch-a2'`).Scan(&st)
	if st != "FAILED_WAITING" {
		t.Fatalf("ch-a2 status = %q, want FAILED_WAITING", st)
	}
}

func TestIntegration_InternalAPI_P15ContractExamples(t *testing.T) {
	pool := scratchPool(t)
	ctx := context.Background()

	// Seed the exact IDs used in backend/internal/contract/v4/examples/i01..i10.
	for _, q := range []string{
		`INSERT INTO shops (id, name) VALUES ('shop-demo01','Demo Shop'), ('shop-other','Other Shop')`,
		`INSERT INTO customers (id, shop_id, name, alternative_names)
		 VALUES ('cus-ramesh','shop-demo01','রমেশ',ARRAY[]::text[]),
		        ('cus-gupta','shop-demo01','গুপ্তা জী',ARRAY[]::text[]),
		        ('cus-shyam-b4','shop-demo01','শ্যাম',ARRAY['Building 4']),
		        ('cus-other','shop-other','Hidden Other',ARRAY['Secret Label'])`,
		`INSERT INTO khata_entries (id, shop_id, customer_id, spoken_name, type, amount_paise, evidence, confidence, review_reasons, status)
		 VALUES ('kh-ramesh-500','shop-demo01','cus-ramesh','রমেশ','CREDIT',50000,'{"words":"500"}',0.95,'{}','PENDING'),
		        ('kh-clear-2','shop-demo01','cus-ramesh','রমেশ','CREDIT',10000,'{"words":"100"}',0.95,'{}','PENDING'),
		        ('kh-shyam-300','shop-demo01',NULL,'শ্যাম','CREDIT',30000,'{"words":"300"}',0.85,ARRAY['SAME_NAME'],'PENDING'),
		        ('kh-gupta-unclear','shop-demo01','cus-gupta','গুপ্তা জী','CREDIT',NULL,'{"words":"baki"}',0.40,ARRAY['UNCLEAR_AMOUNT'],'PENDING')`,
		`INSERT INTO demand_signals (id, shop_id, item_name, normalized_item, evidence, confidence, status, first_seen_at, last_seen_at)
		 VALUES ('dm-pepsodent','shop-demo01','Pepsodent','pepsodent','{"words":"pepsodent"}',0.9,'OPEN',now(),now())`,
		`INSERT INTO feedback_entries (id, shop_id, category, sentiment, text, evidence, confidence, status)
		 VALUES ('fb-0003','shop-demo01','QUALITY','NEGATIVE','Stale methi','{"words":"methi"}',0.8,'PENDING')`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("seed contract fixtures: %v\n%s", err, q)
		}
	}

	const token = "internal-token-32-characters-long-ok"
	svc := &Service{DB: pool, InternalToken: token, Role: "galla_record"}
	h := svc.Handler()

	// Verify flagged khata (SAME_NAME) cannot be approved yet (409 Conflict, i01 rule).
	flaggedReq := httptest.NewRequest(http.MethodPost, "/internal/v1/decisions/approve",
		bytes.NewBufferString(`{"shopId":"shop-demo01","actor":{"userId":"usr-owner01","role":"OWNER"},"recordId":"kh-shyam-300","kind":"KHATA"}`))
	flaggedReq.Header.Set("X-Internal-Token", token)
	flaggedRec := httptest.NewRecorder()
	h.ServeHTTP(flaggedRec, flaggedReq)
	if flaggedRec.Code != http.StatusConflict {
		t.Fatalf("approve flagged khata: got %d, want 409 (%s)", flaggedRec.Code, flaggedRec.Body.String())
	}

	// Execute all 10 P15 internal contract examples (i01..i10) in order and validate every response
	// against the frozen v4 JSON Schema!
	examplesDir := filepath.Join("..", "..", "internal", "contract", "v4", "examples")
	names := []string{
		"i01-approve.json",
		"i02-approve-all-clear.json",
		"i03-select-customer.json",
		"i04-update-khata.json",
		"i05-add-customer.json",
		"i06-add-customer-label.json",
		"i07-reject.json",
		"i08-set-demand-status.json",
		"i09-mark-paid.json",
		"i10-mask-terms.json",
	}

	for _, name := range names {
		raw, err := os.ReadFile(filepath.Join(examplesDir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		var ex struct {
			Method         string          `json:"method"`
			Path           string          `json:"path"`
			Status         int             `json:"status"`
			Request        json.RawMessage `json:"request"`
			ResponseSchema string          `json:"responseSchema"`
		}
		if err := json.Unmarshal(raw, &ex); err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		var body *bytes.Reader
		if len(ex.Request) > 0 {
			body = bytes.NewReader(ex.Request)
		} else {
			body = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(ex.Method, ex.Path, body)
		req.Header.Set("X-Internal-Token", token)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != ex.Status {
			t.Fatalf("%s: status=%d, want %d; body=%s", name, rec.Code, ex.Status, rec.Body.String())
		}
		if problems := contractv4.Validate(ex.ResponseSchema, rec.Body.Bytes()); len(problems) > 0 {
			t.Fatalf("%s: response violates schema %s: %v\nbody=%s", name, ex.ResponseSchema, problems, rec.Body.String())
		}

		// Verify i02 approve-all-clear approved kh-clear-2 (1 remaining clear row) and skipped flagged rows.
		if name == "i02-approve-all-clear.json" {
			var dr decisionResponse
			_ = json.Unmarshal(rec.Body.Bytes(), &dr)
			if dr.Affected != 1 {
				t.Fatalf("i02 affected=%d, want 1 (kh-clear-2 only; flagged must stay pending)", dr.Affected)
			}
		}
		// Verify i10 mask-terms never leaks shop-other's customer.
		if name == "i10-mask-terms.json" && strings.Contains(rec.Body.String(), "Hidden Other") {
			t.Fatalf("i10 leaked another shop's customer: %s", rec.Body.String())
		}
	}

	// Verify audit_log captured every one of the 9 decision mutations (i01..i09).
	var auditCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE shop_id = 'shop-demo01'`).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 9 {
		t.Fatalf("audit_log count = %d, want 9", auditCount)
	}
}

func TestIntegration_AnalysisReady_PreservesActedOnAndRollsBack(t *testing.T) {
	pool := scratchPool(t)
	seedShopsAndRun(t, pool)
	ctx := context.Background()

	// Seed an APPROVED khata and a PENDING khata on sess-a1.
	for _, q := range []string{
		`INSERT INTO customers (id, shop_id, name) VALUES ('cus-r','shop-a','Ramesh')`,
		`INSERT INTO khata_entries (id, shop_id, customer_id, spoken_name, session_id, type, amount_paise, evidence, confidence, status)
		 VALUES ('kh-kept','shop-a','cus-r','Ramesh','sess-a1','CREDIT',45000,'{"words":"old"}',0.95,'APPROVED'),
		        ('kh-stale-pending','shop-a','cus-r','Old','sess-a1','CREDIT',10000,'{"words":"stale"}',0.95,'PENDING')`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}

	st := gcs.NewFake()
	cleanObj := "transcripts/clean/shop-a/2026-12-06/ch-a1.json"
	putJSON(t, st, cleanObj, evidence.CleanTranscript{
		SessionID: "sess-a1",
		ChunkID:   "ch-a1",
		ShopID:    "shop-a",
		StartedAt: time.Date(2026, 12, 6, 4, 0, 0, 0, time.UTC),
		Lines: []evidence.CleanLine{
			{ID: "L0001", Speaker: "B", Role: "customer", Text: "Ramesh ka 450 rupay likh do", StartSec: 1, EndSec: 3, Label: "BUSINESS"},
			{ID: "L0002", Speaker: "A", Role: "shopkeeper", Text: "Likh diya 450", StartSec: 3, EndSec: 5, Label: "BUSINESS"},
		},
	})
	a450 := 450.0
	analysisObj := "analysis/shop-a/2026-12-06/run-2.json"
	putJSON(t, st, analysisObj, AnalysisDocument{
		CleanObjects: []string{cleanObj},
		Khata: []ProposedKhata{
			// Same customer+type+amount as approved kh-kept -> must be absorbed, not duplicated!
			{SpokenName: "Ramesh ji", Type: "CREDIT", Amount: &a450, LineIDs: []string{"L0001", "L0002"}, ConfirmingLineID: "L0002", Words: "Ramesh ka 450 rupay likh do", Confidence: 0.92},
		},
	})

	svc := &Service{DB: pool, GCS: st, Role: "galla_record"}
	payload, _ := events.Encode(events.AnalysisReady{
		Envelope:       events.Envelope{SchemaVersion: 1, MessageID: "msg-rerun", ShopID: "shop-a", OccurredAt: time.Now().UTC()},
		Date:           "2026-12-06",
		RunID:          "run-1",
		AnalysisObject: analysisObj,
		Models:         map[string]string{"analysis": "gemini-3.5-flash"},
	})
	if err := svc.HandleAnalysisReady(ctx, pubsub.Message{ID: "2", Data: payload}); err != nil {
		t.Fatal(err)
	}

	// kh-kept survives, kh-stale-pending is gone, and no duplicate pending row was added.
	var kept, total int
	pool.QueryRow(ctx, `SELECT count(*) FROM khata_entries WHERE id = 'kh-kept' AND status = 'APPROVED'`).Scan(&kept)
	pool.QueryRow(ctx, `SELECT count(*) FROM khata_entries WHERE shop_id = 'shop-a'`).Scan(&total)
	if kept != 1 || total != 1 {
		t.Fatalf("after rerun: kept=%d total=%d, want 1 and 1", kept, total)
	}

	// Rollback check: an analysis referencing a non-existent shop fails inside the tx and leaves no processed_messages row.
	badClean := "transcripts/clean/shop-missing/2026-12-06/ch-x.json"
	putJSON(t, st, badClean, evidence.CleanTranscript{SessionID: "sess-x", ChunkID: "ch-x", Lines: []evidence.CleanLine{{ID: "L1", Text: "hello world"}}})
	badAn := "analysis/shop-missing/2026-12-06/run-x.json"
	putJSON(t, st, badAn, AnalysisDocument{CleanObjects: []string{badClean}})
	badPayload, _ := events.Encode(events.AnalysisReady{
		Envelope:       events.Envelope{SchemaVersion: 1, MessageID: "msg-rollback", ShopID: "shop-missing", OccurredAt: time.Now().UTC()},
		Date:           "2026-12-06",
		RunID:          "run-x",
		AnalysisObject: badAn,
		Models:         map[string]string{"analysis": "gemini-3.5-flash"},
	})
	if err := svc.HandleAnalysisReady(ctx, pubsub.Message{ID: "3", Data: badPayload}); err == nil {
		t.Fatal("expected error for missing shop")
	}
	var pmCount int
	pool.QueryRow(ctx, `SELECT count(*) FROM processed_messages WHERE message_key = 'analysis.ready:msg-rollback'`).Scan(&pmCount)
	if pmCount != 0 {
		t.Fatalf("rolled-back transaction left processed_messages row")
	}
}

func TestIntegration_TranscriptCleanedRetriesUntilSessionExists(t *testing.T) {
	pool := scratchPool(t)
	seedShopsAndRun(t, pool)
	ctx := context.Background()
	svc := &Service{DB: pool, Role: "galla_record"}
	day := time.Date(2026, 12, 6, 4, 0, 0, 0, time.UTC)
	clean := events.TranscriptCleaned{
		Envelope: events.Envelope{SchemaVersion: 1, MessageID: "clean-b1", ShopID: "shop-b", OccurredAt: day},
		ChunkID:  "ch-b1", CleanObject: "transcripts/clean/shop-b/2026-12-06/ch-b1.json",
		Labeler: events.LabelerFallback,
	}
	cleanBody, err := events.Encode(clean)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.HandleTranscriptCleaned(ctx, pubsub.Message{Data: cleanBody}); err == nil {
		t.Fatal("clean event must be retried when the ready event has not created the session")
	}
	var status string
	if err := pool.QueryRow(ctx, "SELECT status FROM audio_chunks WHERE id = 'ch-b1'").Scan(&status); err != nil || status != "RECEIVED" {
		t.Fatalf("chunk was altered before a session existed: status=%q err=%v", status, err)
	}
	ready := events.TranscriptReady{
		Envelope: events.Envelope{SchemaVersion: 1, MessageID: "ready-b1", ShopID: "shop-b", OccurredAt: day},
		ChunkID:  "ch-b1", SessionID: "sess-b1", RawObject: "transcripts/raw/shop-b/2026-12-06/ch-b1.json",
		Language: "bn-IN", LineCount: 1,
	}
	readyBody, err := events.Encode(ready)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.HandleTranscriptReady(ctx, pubsub.Message{Data: readyBody}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := svc.HandleTranscriptCleaned(ctx, pubsub.Message{Data: cleanBody}); err != nil {
			t.Fatalf("delivery %d: %v", i+1, err)
		}
	}
	var cleanPath string
	err = pool.QueryRow(ctx, `
		SELECT c.status, COALESCE(s.clean_transcript_path, '')
		FROM audio_chunks c JOIN sessions s ON s.id = c.session_id
		WHERE c.id = 'ch-b1'`).Scan(&status, &cleanPath)
	if err != nil || status != "CLEANED" || cleanPath != clean.CleanObject {
		t.Fatalf("chunk was not cleaned after retry: status=%q path=%q err=%v", status, cleanPath, err)
	}
}
