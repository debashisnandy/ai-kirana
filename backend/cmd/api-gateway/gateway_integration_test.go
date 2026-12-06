//go:build integration

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"voice-book-keeper/backend/internal/auth"
	"voice-book-keeper/backend/internal/config"
	contractv4 "voice-book-keeper/backend/internal/contract/v4"
	"voice-book-keeper/backend/internal/db"
	"voice-book-keeper/backend/internal/events"
	"voice-book-keeper/backend/internal/evidence"
	"voice-book-keeper/backend/internal/gcs"
	"voice-book-keeper/backend/internal/identity"
	"voice-book-keeper/backend/internal/identity/identitytest"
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
	name := "galla_gw_" + hex.EncodeToString(b)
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

func gqlCall(t *testing.T, h http.Handler, tok, query string, vars map[string]any) map[string]any {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"query": query, "variables": vars})
	req := httptest.NewRequest(http.MethodPost, "/graphql", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("graphql HTTP %d: %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode graphql: %v (%s)", err, rec.Body.String())
	}
	return out
}

func gqlErrCode(resp map[string]any) string {
	errs, _ := resp["errors"].([]any)
	if len(errs) == 0 {
		return ""
	}
	e0, _ := errs[0].(map[string]any)
	ext, _ := e0["extensions"].(map[string]any)
	code, _ := ext["code"].(string)
	return code
}

// startMockInternalServices runs local httptest stubs for record-service (real SQL updates under
// galla_record role) and analysis-service chat so api-gateway can be tested end-to-end.
func startMockInternalServices(t *testing.T, pool *pgxpool.Pool, tok string) (recordURL, analysisURL string) {
	t.Helper()
	recSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Internal-Token") != tok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var req struct {
			ShopID      string  `json:"shopId"`
			RecordID    string  `json:"recordId"`
			Kind        string  `json:"kind"`
			CustomerID  string  `json:"customerId"`
			AmountPaise *int64  `json:"amountPaise"`
			DueHint     *string `json:"dueHint"`
			Status      string  `json:"status"`
			Name        string  `json:"name"`
			Label       string  `json:"label"`
			Actor       struct {
				UserID string `json:"userId"`
				Role   string `json:"role"`
			} `json:"actor"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		action := strings.TrimPrefix(r.URL.Path, "/internal/v1/decisions/")
		var affected int64
		var auditID int64
		err := db.WithScope(r.Context(), pool, db.Scope{ShopID: req.ShopID, Role: "galla_record"}, func(tx pgx.Tx) error {
			var rid *string
			switch action {
			case "approve":
				rid = &req.RecordID
				switch req.Kind {
				case "KHATA":
					tag, err := tx.Exec(r.Context(), `UPDATE khata_entries SET status='APPROVED', decided_by=$1, decided_at=now() WHERE id=$2 AND cardinality(review_reasons)=0`, req.Actor.UserID, req.RecordID)
					if err != nil {
						return err
					}
					affected = tag.RowsAffected()
				case "DEMAND":
					tag, err := tx.Exec(r.Context(), `UPDATE demand_signals SET needs_review=false WHERE id=$1`, req.RecordID)
					if err != nil {
						return err
					}
					affected = tag.RowsAffected()
				case "FEEDBACK":
					tag, err := tx.Exec(r.Context(), `UPDATE feedback_entries SET status='APPROVED', needs_review=false WHERE id=$1`, req.RecordID)
					if err != nil {
						return err
					}
					affected = tag.RowsAffected()
				}
			case "reject":
				rid = &req.RecordID
				switch req.Kind {
				case "KHATA":
					tag, err := tx.Exec(r.Context(), `UPDATE khata_entries SET status='REJECTED' WHERE id=$1`, req.RecordID)
					if err != nil {
						return err
					}
					affected = tag.RowsAffected()
				case "DEMAND":
					tag, err := tx.Exec(r.Context(), `UPDATE demand_signals SET status='DISMISSED' WHERE id=$1`, req.RecordID)
					if err != nil {
						return err
					}
					affected = tag.RowsAffected()
				case "FEEDBACK":
					tag, err := tx.Exec(r.Context(), `UPDATE feedback_entries SET status='REJECTED' WHERE id=$1`, req.RecordID)
					if err != nil {
						return err
					}
					affected = tag.RowsAffected()
				}
			case "approve-all-clear":
				tag, err := tx.Exec(r.Context(), `UPDATE khata_entries SET status='APPROVED', decided_by=$1, decided_at=now() WHERE status='PENDING' AND cardinality(review_reasons)=0 AND customer_id IS NOT NULL AND amount_paise IS NOT NULL`, req.Actor.UserID)
				if err != nil {
					return err
				}
				affected = tag.RowsAffected()
			case "select-customer":
				rid = &req.RecordID
				tag, err := tx.Exec(r.Context(), `UPDATE khata_entries SET customer_id=$1, review_reasons=array_remove(review_reasons,'SAME_NAME'), candidates='[]'::jsonb WHERE id=$2`, req.CustomerID, req.RecordID)
				if err != nil {
					return err
				}
				affected = tag.RowsAffected()
			case "update-khata":
				rid = &req.RecordID
				if req.AmountPaise != nil {
					tag, err := tx.Exec(r.Context(), `UPDATE khata_entries SET amount_paise=$1, due_hint=COALESCE($2, due_hint), review_reasons=array_remove(review_reasons,'UNCLEAR_AMOUNT') WHERE id=$3`, *req.AmountPaise, req.DueHint, req.RecordID)
					if err != nil {
						return err
					}
					affected = tag.RowsAffected()
				}
			case "mark-paid":
				rid = &req.RecordID
				tag, err := tx.Exec(r.Context(), `UPDATE khata_entries SET paid_paise=COALESCE($1, amount_paise) WHERE id=$2 AND status='APPROVED'`, req.AmountPaise, req.RecordID)
				if err != nil {
					return err
				}
				affected = tag.RowsAffected()
			case "set-demand-status":
				rid = &req.RecordID
				tag, err := tx.Exec(r.Context(), `UPDATE demand_signals SET status=$1 WHERE id=$2`, req.Status, req.RecordID)
				if err != nil {
					return err
				}
				affected = tag.RowsAffected()
			case "add-customer":
				cid := randomID("cus-")
				rid = &cid
				alts := []string{}
				if req.Label != "" {
					alts = append(alts, req.Label)
				}
				tag, err := tx.Exec(r.Context(), `INSERT INTO customers (id, shop_id, name, alternative_names) VALUES ($1,$2,$3,$4)`, cid, req.ShopID, req.Name, alts)
				if err != nil {
					return err
				}
				affected = tag.RowsAffected()
			case "add-customer-label":
				rid = &req.CustomerID
				tag, err := tx.Exec(r.Context(), `UPDATE customers SET alternative_names = array_append(alternative_names, $1) WHERE id=$2`, req.Label, req.CustomerID)
				if err != nil {
					return err
				}
				affected = tag.RowsAffected()
			}
			if affected == 0 && action != "approve-all-clear" {
				return pgx.ErrNoRows
			}
			return tx.QueryRow(r.Context(), `INSERT INTO audit_log (shop_id, actor, action, record_id) VALUES ($1,$2,$3,$4) RETURNING id`,
				req.ShopID, req.Actor.UserID, action, rid).Scan(&auditID)
		})
		if err != nil {
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "NOT_FOUND", "message": "not found"}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "affected": affected, "auditId": auditID})
	}))
	t.Cleanup(recSrv.Close)

	anSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Internal-Token") != tok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"content":  "রমেশ ₹500 বাকি।",
			"language": "bn-IN",
			"sources":  []map[string]any{{"kind": "KHATA", "id": "kh-ramesh-500"}},
		})
	}))
	t.Cleanup(anSrv.Close)

	return recSrv.URL, anSrv.URL
}

// TestIntegration_AuthJudgeAgentAndSessionLiveness ports the monolith auth/judge/agent/session
// tests onto api-gateway backed by real Postgres 16 under the galla_gateway role.
func TestIntegration_AuthJudgeAgentAndSessionLiveness(t *testing.T) {
	pool := scratchPool(t)
	auth.Secret = []byte("test-secret-32-chars-minimum-1234")
	ctx := context.Background()

	idp := identitytest.New("galla-test")
	verifier := &identity.Verifier{ProjectID: "galla-test", Keys: idp}
	svc := &Service{
		DB:       pool,
		Identity: verifier,
		Judge:    config.Judge{UID: "judge-uid-1", Email: "judge@example.com"},
		Role:     "galla_gateway",
		Now:      time.Now,
	}
	h := svc.Routes()

	// 1. Empty DB has no accounts; login refused.
	if code := gqlErrCode(gqlCall(t, h, "", `mutation{login(email:"nobody@x.com",password:"pw"){token}}`, nil)); code != "UNAUTHENTICATED" {
		t.Fatalf("empty db login code = %q, want UNAUTHENTICATED", code)
	}

	// 2. Production waits for the legacy import. Staging can provision its own judge shop.
	svc.RequireImportedJudge = true
	if shop, err := svc.EnsureJudge(ctx); err != nil || shop != "" {
		t.Fatalf("production judge should wait for the import: shop=%q err=%v", shop, err)
	}
	svc.RequireImportedJudge = false
	judgeShop1, err := svc.EnsureJudge(ctx)
	if err != nil || judgeShop1 == "" {
		t.Fatalf("EnsureJudge: shop=%q err=%v", judgeShop1, err)
	}
	judgeShop2, err := svc.EnsureJudge(ctx)
	if err != nil || judgeShop2 != judgeShop1 {
		t.Fatalf("EnsureJudge second run: shop=%q want %q err=%v", judgeShop2, judgeShop1, err)
	}
	pwClaims := idp.Claims("judge-uid-1", "judge@example.com", "Demo Owner")
	pwClaims["firebase"] = map[string]any{"sign_in_provider": "password"}
	judgeIDTok := idp.Token(pwClaims)
	pwResp := gqlCall(t, h, "", `mutation($t:String!){signInWithPassword(idToken:$t){token shop{id name}}}`, map[string]any{"t": judgeIDTok})
	if code := gqlErrCode(pwResp); code != "" {
		t.Fatalf("signInWithPassword failed: %+v", pwResp)
	}
	judgeJWT := pwResp["data"].(map[string]any)["signInWithPassword"].(map[string]any)["token"].(string)
	if me := gqlCall(t, h, judgeJWT, `query{me{id shopId role}}`, nil); gqlErrCode(me) != "" {
		t.Fatalf("judge me failed: %+v", me)
	}

	// 3. Google sign-in -> NEEDS_REGISTRATION -> registerShop (idempotent) -> SIGNED_IN.
	gTok := idp.IDToken("google-uid-1", "owner@example.com", "Ramesh")
	si1 := gqlCall(t, h, "", `mutation($t:String!){signInWithGoogle(idToken:$t){status email}}`, map[string]any{"t": gTok})
	if si1["data"].(map[string]any)["signInWithGoogle"].(map[string]any)["status"] != "NEEDS_REGISTRATION" {
		t.Fatalf("expected NEEDS_REGISTRATION, got %+v", si1)
	}
	regVars := map[string]any{
		"t":     gTok,
		"input": map[string]any{"shopName": "Owner Kirana", "ownerName": "Ramesh", "preferredLanguage": "hi-IN"},
	}
	reg1 := gqlCall(t, h, "", `mutation($t:String!,$input:RegisterShopInput!){registerShop(idToken:$t,input:$input){token shop{id name}}}`, regVars)
	if code := gqlErrCode(reg1); code != "" {
		t.Fatalf("registerShop failed: %+v", reg1)
	}
	ownerShopID := reg1["data"].(map[string]any)["registerShop"].(map[string]any)["shop"].(map[string]any)["id"].(string)
	ownerJWT := reg1["data"].(map[string]any)["registerShop"].(map[string]any)["token"].(string)

	// Second registerShop is idempotent (same shop ID).
	reg2 := gqlCall(t, h, "", `mutation($t:String!,$input:RegisterShopInput!){registerShop(idToken:$t,input:$input){shop{id}}}`, regVars)
	if reg2["data"].(map[string]any)["registerShop"].(map[string]any)["shop"].(map[string]any)["id"] != ownerShopID {
		t.Fatalf("registerShop not idempotent: %+v", reg2)
	}
	si2 := gqlCall(t, h, "", `mutation($t:String!){signInWithGoogle(idToken:$t){status auth{token}}}`, map[string]any{"t": gTok})
	if si2["data"].(map[string]any)["signInWithGoogle"].(map[string]any)["status"] != "SIGNED_IN" {
		t.Fatalf("expected SIGNED_IN, got %+v", si2)
	}

	// 4. Agent account provisioning, login, read-only enforcement, and session revocation on disable.
	svc.Agent = config.Agent{Email: "agent@example.com", Password: "agent-secret-password-2026", ShopID: ownerShopID}
	st, err := svc.EnsureAgent(ctx)
	if err != nil || st != "created" {
		t.Fatalf("EnsureAgent = %q err=%v", st, err)
	}
	agLogin := gqlCall(t, h, "", `mutation{login(email:"agent@example.com",password:"agent-secret-password-2026"){token shop{id}}}`, nil)
	if code := gqlErrCode(agLogin); code != "" {
		t.Fatalf("agent login failed: %+v", agLogin)
	}
	agentJWT := agLogin["data"].(map[string]any)["login"].(map[string]any)["token"].(string)

	// Agent CAN read.
	if me := gqlCall(t, h, agentJWT, `query{me{role shopId}}`, nil); gqlErrCode(me) != "" ||
		me["data"].(map[string]any)["me"].(map[string]any)["role"] != "AGENT" {
		t.Fatalf("agent me: %+v", me)
	}
	// Agent gets FORBIDDEN on every v3 & v4 mutation (g12).
	for _, mut := range []string{
		`mutation{approveAllClear(shopId:"` + ownerShopID + `")}`,
		`mutation{selectCustomer(entryId:"k1",customerId:"c1"){id}}`,
		`mutation{addCustomer(shopId:"` + ownerShopID + `",name:"X"){id}}`,
		`mutation{addCustomerLabel(customerId:"c1",label:"L"){id}}`,
		`mutation{triggerProcessing(shopId:"` + ownerShopID + `",date:"2026-12-06"){id}}`,
		`mutation{sendChatMessage(shopId:"` + ownerShopID + `",message:"hi"){id}}`,
		`mutation{registerDevice(shopId:"` + ownerShopID + `",label:"d"){id}}`,
		`mutation{updateShopSettings(shopId:"` + ownerShopID + `",input:{name:"X"}){id}}`,
	} {
		resp := gqlCall(t, h, agentJWT, mut, nil)
		if code := gqlErrCode(resp); code != "FORBIDDEN" {
			t.Errorf("agent mutation %s got code %q, want FORBIDDEN", mut, code)
		}
	}

	// Changing AGENT_SHOP_ID to judgeShop1 immediately invalidates old ownerShopID agent JWT
	// AND logs new agent logins into judgeShop1 (not the old shop).
	svc.Agent = config.Agent{Email: "agent@example.com", Password: "agent-secret-password-2026", ShopID: judgeShop1}
	if _, err := svc.EnsureAgent(ctx); err != nil {
		t.Fatal(err)
	}
	if code := gqlErrCode(gqlCall(t, h, agentJWT, `query{me{id}}`, nil)); code != "UNAUTHENTICATED" {
		t.Fatalf("old-shop agent JWT still accepted after AGENT_SHOP_ID switch: code=%q", code)
	}
	agLogin2 := gqlCall(t, h, "", `mutation{login(email:"agent@example.com",password:"agent-secret-password-2026"){token shop{id}}}`, nil)
	if gqlErrCode(agLogin2) != "" || agLogin2["data"].(map[string]any)["login"].(map[string]any)["shop"].(map[string]any)["id"] != judgeShop1 {
		t.Fatalf("new agent login did not bind to new shop %s: %+v", judgeShop1, agLogin2)
	}
	agentJWT2 := agLogin2["data"].(map[string]any)["login"].(map[string]any)["token"].(string)

	// Disabling agent immediately invalidates existing agent JWT (sessions end with account).
	svc.Agent = config.Agent{}
	if _, err := svc.EnsureAgent(ctx); err != nil {
		t.Fatal(err)
	}
	if code := gqlErrCode(gqlCall(t, h, agentJWT2, `query{me{id}}`, nil)); code != "UNAUTHENTICATED" {
		t.Fatalf("revoked agent token still accepted: code=%q", code)
	}

	// Owner token still live; cross-shop access to judgeShop1 refused with FORBIDDEN.
	if code := gqlErrCode(gqlCall(t, h, ownerJWT, `query($s:ID!){customers(shopId:$s){id}}`, map[string]any{"s": judgeShop1})); code != "FORBIDDEN" {
		t.Fatalf("cross-shop query got code %q, want FORBIDDEN", code)
	}
}

type failUploadPublication struct {
	*pubsub.Fake
	blocked bool
}

func (p *failUploadPublication) Publish(ctx context.Context, topic string, body []byte, attributes map[string]string) (string, error) {
	if p.blocked {
		return "", errors.New("test broker unavailable")
	}
	return p.Fake.Publish(ctx, topic, body, attributes)
}

// TestIntegration_UploadsV4AndLegacy_AndContractSchemas exercises r01–r09 + legacy /api/upload/chunk
// against real Postgres 16 under galla_gateway RLS and validates every response against P15 schemas.
func TestIntegration_UploadsV4AndLegacy_AndContractSchemas(t *testing.T) {
	pool := scratchPool(t)
	auth.Secret = []byte("test-secret-32-chars-minimum-1234")
	ctx := context.Background()

	// Seed two shops, owners, agent, and devices.
	passHash := auth.HashPassword("agent-secret-password-2026")
	for _, q := range []string{
		`INSERT INTO shops (id, name, preferred_language, timezone) VALUES ('shop-demo01','Demo','bn-IN','Asia/Kolkata'), ('shop-other','Other','hi-IN','Asia/Kolkata')`,
		`INSERT INTO users (id, email, identity_subject, provider) VALUES ('usr-1','o1@x.com','g1','google'), ('usr-2','o2@x.com','g2','google')`,
		`INSERT INTO users (id, email, identity_subject, provider, pass_hash) VALUES ('usr-ag','ag@x.com',NULL,'agent','` + passHash + `')`,
		`INSERT INTO shop_members (shop_id, user_id, role) VALUES ('shop-demo01','usr-1','OWNER'), ('shop-demo01','usr-ag','AGENT'), ('shop-other','usr-2','OWNER')`,
		`INSERT INTO devices (id, shop_id, label) VALUES ('dev-01','shop-demo01','Counter'), ('dev-other','shop-other','Other')`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}

	st := gcs.NewFake()
	ps := &failUploadPublication{Fake: pubsub.NewFake()}
	ps.Subscribe("voice", events.TopicAudioUploaded, events.DLQTopic("voice"), events.MaxDeliveryAttempts)

	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	svc := &Service{
		DB:           pool,
		GCS:          st,
		Signer:       fakeSigner{email: "galla-gw@build-with-gemini-516904.iam.gserviceaccount.com"},
		PubSub:       ps,
		Bucket:       "galla-data",
		UploadURLTTL: 15 * time.Minute,
		Now:          func() time.Time { return now },
		Role:         "galla_gateway",
	}
	h := svc.Routes()
	ownerTok, _ := auth.Sign(auth.Claims{Sub: "usr-1", Email: "o1@x.com", ShopID: "shop-demo01", Role: auth.RoleOwner})
	agentTok, _ := auth.Sign(auth.Claims{Sub: "usr-ag", Email: "ag@x.com", ShopID: "shop-demo01", Role: auth.RoleAgent})

	mp3Bytes := append([]byte{0xFF, 0xFB, 0x90, 0xC4}, make([]byte, 128)...)
	sumArr := sha256.Sum256(mp3Bytes)
	mp3Sum := hex.EncodeToString(sumArr[:])

	postJSON := func(path, tok string, body any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	baseReq := func() map[string]any {
		return map[string]any{
			"shopId":        "shop-demo01",
			"deviceId":      "dev-01",
			"chunkSeq":      0,
			"clientChunkId": "dev-01-0000",
			"startedAt":     "2026-12-05T04:40:00Z",
			"durationSec":   42.5,
			"sampleRate":    44100,
			"codec":         "audio/mpeg",
			"checksum":      mp3Sum,
			"sizeBytes":     len(mp3Bytes),
		}
	}

	// r07: agent forbidden (403)
	rec := postJSON("/v1/uploads", agentTok, baseReq())
	if rec.Code != http.StatusForbidden {
		t.Fatalf("r07 status = %d body=%s", rec.Code, rec.Body.String())
	}
	if probs := contractv4.Validate("rest/error.response.json", rec.Body.Bytes()); len(probs) > 0 {
		t.Fatalf("r07 schema: %v", probs)
	}

	// r08: bad codec (415)
	badCodec := baseReq()
	badCodec["codec"] = "video/mp4"
	rec = postJSON("/v1/uploads", ownerTok, badCodec)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("r08 status = %d body=%s", rec.Code, rec.Body.String())
	}
	if probs := contractv4.Validate("rest/error.response.json", rec.Body.Bytes()); len(probs) > 0 {
		t.Fatalf("r08 schema: %v", probs)
	}

	// r09: too large (413)
	tooLarge := baseReq()
	tooLarge["sizeBytes"] = 60000000
	rec = postJSON("/v1/uploads", ownerTok, tooLarge)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("r09 status = %d body=%s", rec.Code, rec.Body.String())
	}
	if probs := contractv4.Validate("rest/error.response.json", rec.Body.Bytes()); len(probs) > 0 {
		t.Fatalf("r09 schema: %v", probs)
	}

	// Wrong shop (403) & wrong device (403)
	wrongShop := baseReq()
	wrongShop["shopId"] = "shop-other"
	if r := postJSON("/v1/uploads", ownerTok, wrongShop); r.Code != http.StatusForbidden {
		t.Fatalf("wrong shop status = %d, want 403", r.Code)
	}
	wrongDev := baseReq()
	wrongDev["deviceId"] = "dev-other"
	if r := postJSON("/v1/uploads", ownerTok, wrongDev); r.Code != http.StatusForbidden {
		t.Fatalf("wrong device status = %d, want 403", r.Code)
	}

	// r01: create upload (201) -> validate against rest/create-upload.response.json
	rec = postJSON("/v1/uploads", ownerTok, baseReq())
	if rec.Code != http.StatusCreated {
		t.Fatalf("r01 status = %d body=%s", rec.Code, rec.Body.String())
	}
	if probs := contractv4.Validate("rest/create-upload.response.json", rec.Body.Bytes()); len(probs) > 0 {
		t.Fatalf("r01 schema: %v (%s)", probs, rec.Body.String())
	}
	var createResp struct {
		UploadID string `json:"uploadId"`
		URL      string `json:"url"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &createResp)

	// Extract object path from intent in DB to simulate client PUT to GCS.
	var objPath string
	_ = pool.QueryRow(ctx, `SELECT object FROM upload_intents WHERE id = $1`, createResp.UploadID).Scan(&objPath)

	// r04: checksum mismatch -> 409 and object deleted from GCS.
	_ = st.Put(ctx, objPath, "audio/mpeg", bytes.Repeat([]byte("X"), len(mp3Bytes)))
	rec = postJSON("/v1/uploads/"+createResp.UploadID+"/complete", ownerTok, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("r04 status = %d body=%s", rec.Code, rec.Body.String())
	}
	if probs := contractv4.Validate("rest/error.response.json", rec.Body.Bytes()); len(probs) > 0 {
		t.Fatalf("r04 schema: %v", probs)
	}
	if _, err := st.Stat(ctx, objPath); err == nil {
		t.Fatal("r04: mismatched object was not deleted from GCS")
	}

	// A second intent can exist for the same bytes before the first completion.
	alternate := baseReq()
	alternate["clientChunkId"] = "parallel-intent"
	rec = postJSON("/v1/uploads", ownerTok, alternate)
	if rec.Code != http.StatusCreated {
		t.Fatalf("alternate create: got %d body=%s", rec.Code, rec.Body.String())
	}
	var secondIntent struct {
		UploadID string `json:"uploadId"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &secondIntent); err != nil {
		t.Fatal(err)
	}
	var secondObject string
	if err := pool.QueryRow(ctx, "SELECT object FROM upload_intents WHERE id = $1", secondIntent.UploadID).Scan(&secondObject); err != nil {
		t.Fatal(err)
	}
	_ = st.Put(ctx, secondObject, "audio/mpeg", mp3Bytes)

	// A lost publication leaves a row but must also leave the client responsible for retrying.
	_ = st.Put(ctx, objPath, "audio/mpeg", mp3Bytes)
	ps.blocked = true
	rec = postJSON("/v1/uploads/"+createResp.UploadID+"/complete", ownerTok, nil)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("complete while broker unavailable: got %d", rec.Code)
	}
	resumed := baseReq()
	resumed["startedAt"] = "2026-12-06T09:00:00Z"
	resumed["clientChunkId"] = "device-restarted"
	rec = postJSON("/v1/uploads", ownerTok, resumed)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("duplicate while broker unavailable: got %d, want 502 before local audio is removed", rec.Code)
	}
	ps.blocked = false
	rec = postJSON("/v1/uploads", ownerTok, resumed)
	if rec.Code != http.StatusOK {
		t.Fatalf("recovered duplicate: got %d body=%s", rec.Code, rec.Body.String())
	}

	// r03: the original completion persists its acknowledgement across repeated requests.
	rec = postJSON("/v1/uploads/"+createResp.UploadID+"/complete", ownerTok, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("r03 status = %d body=%s", rec.Code, rec.Body.String())
	}
	if probs := contractv4.Validate("rest/complete-upload.response.json", rec.Body.Bytes()); len(probs) > 0 {
		t.Fatalf("r03 schema: %v", probs)
	}
	secondPath := "/v1/uploads/" + secondIntent.UploadID + "/complete"
	if r := postJSON(secondPath, ownerTok, nil); r.Code != http.StatusCreated {
		t.Fatalf("alternate complete: got %d body=%s", r.Code, r.Body.String())
	}
	initialNow := now
	now = now.Add(16 * time.Minute)
	if r := postJSON(secondPath, ownerTok, nil); r.Code != http.StatusCreated {
		t.Fatalf("acknowledged alternate should replay after expiry: got %d body=%s", r.Code, r.Body.String())
	}
	now = initialNow

	msgs, _ := ps.Pull(ctx, "voice", 5)
	if len(msgs) != 1 {
		t.Fatalf("expected 1 audio.uploaded event, got %d", len(msgs))
	}
	if probs := contractv4.Validate("events/audio.uploaded.json", msgs[0].Data); len(probs) > 0 {
		t.Fatalf("audio.uploaded schema: %v", probs)
	}
	recovered, err := events.Decode[events.AudioUploaded](msgs[0].Data)
	if err != nil || recovered.Object != objPath || recovered.ShopDate != "2026-12-05" ||
		recovered.Codec != "audio/mpeg" || recovered.StartedAt.Format(time.RFC3339) != "2026-12-05T04:40:00Z" {
		t.Fatalf("event should keep the original upload metadata: %+v, err=%v", recovered, err)
	}

	// r02: duplicate upload (same device + checksum) -> 200 duplicate.
	rec = postJSON("/v1/uploads", ownerTok, baseReq())
	if rec.Code != http.StatusOK {
		t.Fatalf("r02 status = %d body=%s", rec.Code, rec.Body.String())
	}
	if probs := contractv4.Validate("rest/duplicate-upload.response.json", rec.Body.Bytes()); len(probs) > 0 {
		t.Fatalf("r02 schema: %v", probs)
	}

	// r05: bad audio (plain text with matching checksum) -> 415 BAD_AUDIO and quarantined.
	badBytes := []byte("this is definitely not an audio file at all")
	badSumArr := sha256.Sum256(badBytes)
	badReq := baseReq()
	badReq["chunkSeq"] = 1
	badReq["clientChunkId"] = "dev-01-0001"
	badReq["checksum"] = hex.EncodeToString(badSumArr[:])
	badReq["sizeBytes"] = len(badBytes)
	rec = postJSON("/v1/uploads", ownerTok, badReq)
	var badCreate struct {
		UploadID string `json:"uploadId"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &badCreate)
	var badObj string
	_ = pool.QueryRow(ctx, `SELECT object FROM upload_intents WHERE id = $1`, badCreate.UploadID).Scan(&badObj)
	_ = st.Put(ctx, badObj, "audio/mpeg", badBytes)
	rec = postJSON("/v1/uploads/"+badCreate.UploadID+"/complete", ownerTok, nil)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("r05 status = %d body=%s", rec.Code, rec.Body.String())
	}
	if probs := contractv4.Validate("rest/error.response.json", rec.Body.Bytes()); len(probs) > 0 {
		t.Fatalf("r05 schema: %v", probs)
	}
	qObj := "quarantine/" + strings.TrimPrefix(badObj, "audio/raw/")
	if _, err := st.Stat(ctx, qObj); err != nil {
		t.Fatalf("r05: bad audio was not quarantined at %s", qObj)
	}

	// r06: expired upload intent -> 410 EXPIRED.
	expReq := baseReq()
	expReq["chunkSeq"] = 2
	expReq["clientChunkId"] = "dev-01-0002"
	expBytes := append([]byte{0xFF, 0xFB, 0x90, 0xC4}, bytes.Repeat([]byte{0x11}, 64)...)
	expSum := sha256.Sum256(expBytes)
	expReq["checksum"] = hex.EncodeToString(expSum[:])
	expReq["sizeBytes"] = len(expBytes)
	rec = postJSON("/v1/uploads", ownerTok, expReq)
	var expCreate struct {
		UploadID string `json:"uploadId"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &expCreate)
	now = now.Add(20 * time.Minute) // advance past 15-min TTL
	rec = postJSON("/v1/uploads/"+expCreate.UploadID+"/complete", ownerTok, nil)
	if rec.Code != http.StatusGone {
		t.Fatalf("r06 status = %d body=%s", rec.Code, rec.Body.String())
	}
	if probs := contractv4.Validate("rest/error.response.json", rec.Body.Bytes()); len(probs) > 0 {
		t.Fatalf("r06 schema: %v", probs)
	}

	// Legacy POST /api/upload/chunk (201 new, 200 duplicate).
	legacyBytes := []byte("FIXTURE:bn-credit-ramesh")
	legSumArr := sha256.Sum256(legacyBytes)
	legSum := hex.EncodeToString(legSumArr[:])
	sendLegacy := func() *httptest.ResponseRecorder {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("file", "chunk.webm")
		_, _ = io.Copy(fw, bytes.NewReader(legacyBytes))
		_ = mw.WriteField("shopId", "shop-demo01")
		_ = mw.WriteField("deviceId", "dev-01")
		_ = mw.WriteField("chunkSeq", "5")
		_ = mw.WriteField("clientChunkId", "legacy-5")
		_ = mw.WriteField("startedAt", "2026-12-05T10:00:00+05:30")
		_ = mw.WriteField("durationSec", "30")
		_ = mw.WriteField("sampleRate", "16000")
		_ = mw.WriteField("codec", "audio/webm")
		_ = mw.WriteField("checksum", legSum)
		_ = mw.Close()
		req := httptest.NewRequest(http.MethodPost, "/api/upload/chunk", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+ownerTok)
		r := httptest.NewRecorder()
		h.ServeHTTP(r, req)
		return r
	}
	if r := sendLegacy(); r.Code != http.StatusCreated {
		t.Fatalf("legacy upload 1 status = %d body=%s", r.Code, r.Body.String())
	}
	if r := sendLegacy(); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `"duplicate":true`) {
		t.Fatalf("legacy upload 2 status = %d body=%s", r.Code, r.Body.String())
	}
}

// TestIntegration_GraphQLV4_RLSBarrier_AndDecisions verifies all v4 GraphQL queries/mutations
// (g01–g11), evidence.audioUrl redaction rules, galla_gateway write refusal, and RLS as a second barrier.
func TestIntegration_GraphQLV4_RLSBarrier_AndDecisions(t *testing.T) {
	pool := scratchPool(t)
	auth.Secret = []byte("test-secret-32-chars-minimum-1234")
	ctx := context.Background()
	intTok := strings.Repeat("i", 32)
	recURL, anURL := startMockInternalServices(t, pool, intTok)

	// Seed shop-demo01 and shop-other with customers, khata (clear + SAME_NAME + redacted line),
	// demand, feedback, heatmap, daily summary, session, and chunk.
	sumA := strings.Repeat("a", 64)
	for _, q := range []string{
		`INSERT INTO shops (id, name, preferred_language, timezone) VALUES ('shop-demo01','Demo','bn-IN','Asia/Kolkata'), ('shop-other','Other','hi-IN','Asia/Kolkata')`,
		`INSERT INTO users (id, email, identity_subject, provider) VALUES ('usr-1','o1@x.com','g1','google'), ('usr-2','o2@x.com','g2','google')`,
		`INSERT INTO shop_members (shop_id, user_id, role) VALUES ('shop-demo01','usr-1','OWNER'), ('shop-other','usr-2','OWNER')`,
		`INSERT INTO devices (id, shop_id, label) VALUES ('dev-01','shop-demo01','Counter')`,
		`INSERT INTO sessions (id, shop_id, shop_date, device_id, started_at, languages, clean_transcript_path, status) VALUES
		   ('ses-1','shop-demo01','2026-12-05','dev-01','2026-12-05T05:00:00Z',ARRAY['bn-IN'],'transcripts/clean/shop-demo01/2026-12-05/ch-1.json','DONE')`,
		`INSERT INTO audio_chunks (id, shop_id, device_id, session_id, chunk_seq, started_at, shop_date, duration_sec, sample_rate, codec, checksum, size_bytes, storage_path, status) VALUES
		   ('ch-1','shop-demo01','dev-01','ses-1',0,'2026-12-05T05:00:00Z','2026-12-05',30,16000,'audio/mpeg','` + sumA + `',1000,'audio/raw/shop-demo01/2026-12-05/ch-1.mp3','CLEANED'),
		   ('ch-2','shop-demo01','dev-01',NULL,1,'2026-12-01T03:40:00Z','2026-12-01',30,16000,'audio/mpeg','` + strings.Repeat("b", 64) + `',1000,'audio/raw/shop-demo01/2026-12-01/ch-2.mp3','CLEANED')`,
		`INSERT INTO customers (id, shop_id, name, alternative_names) VALUES
		   ('cus-ramesh','shop-demo01','রমেশ',ARRAY[]::text[]),
		   ('cus-shyam-b4','shop-demo01','শ্যাম',ARRAY['Building 4']),
		   ('cus-other','shop-other','Other Shop Customer',ARRAY[]::text[])`,
		`INSERT INTO khata_entries (id, shop_id, customer_id, spoken_name, session_id, type, amount_paise, evidence, confidence, review_reasons, candidates, status) VALUES
		   ('kh-clear','shop-demo01','cus-ramesh','রমেশ','ses-1','CREDIT',50000,'{"session_id":"ses-1","line_ids":["L0006"],"words":"রমেশ 500","start_sec":21,"end_sec":24.6}',0.95,ARRAY[]::text[],'[]'::jsonb,'PENDING'),
		   ('kh-shyam','shop-demo01',NULL,'শ্যাম','ses-1','CREDIT',30000,'{"session_id":"ses-1","line_ids":["L0004"],"words":"redacted","start_sec":1,"end_sec":3}',0.90,ARRAY['SAME_NAME'],'[{"customer_id":"cus-shyam-b4","balance_paise":0,"reason":"name"}]'::jsonb,'PENDING'),
		   ('kh-other','shop-other','cus-other','Other','NULL'::text,'CREDIT',99900,'{"words":"secret"}',0.95,ARRAY[]::text[],'[]'::jsonb,'APPROVED')`,
		`INSERT INTO demand_signals (id, shop_id, item_name, normalized_item, count, refused, session_id, evidence, confidence, status, first_seen_at, last_seen_at) VALUES
		   ('dem-1','shop-demo01','Pepsodent','pepsodent',2,true,'ses-1','{"words":"Pepsodent নেই"}',0.92,'OPEN',now(),now())`,
		`INSERT INTO feedback_entries (id, shop_id, category, sentiment, text, session_id, evidence, confidence, status) VALUES
		   ('fb-1','shop-demo01','QUALITY','NEGATIVE','Sugar quality complaint','ses-1','{"words":"চিনি ভালো না"}',0.88,'PENDING')`,
		`INSERT INTO demand_heatmap (shop_id, normalized_item, day_of_week, hour, period, requests, refused) VALUES
		   ('shop-demo01','pepsodent',1,18,'all',1,1),
		   ('shop-demo01','pepsodent',1,18,'2026-W49',1,1)`,
		`INSERT INTO daily_summaries (id, shop_id, shop_date, summary_text, language, model_version) VALUES
		   ('sum-1','shop-demo01','2026-12-05','আজ মিত্রবাবু ৫০০ টাকা দিয়েছেন।','bn-IN','gemini-3.5-flash')`,
	} {
		// Fix literal 'NULL'::text on kh-other
		q = strings.ReplaceAll(q, "'NULL'::text", "NULL")
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}

	st := gcs.NewFake()
	ct := evidence.CleanTranscript{
		SessionID: "ses-1", ChunkID: "ch-1", ShopID: "shop-demo01", ShopDate: "2026-12-05", Language: "bn-IN",
		Lines: []evidence.CleanLine{
			{ID: "L0004", Speaker: "B", Role: "customer", Text: "[personal, removed]", Label: "NOT_BUSINESS", Redacted: true, Labeler: "fallback"},
			{ID: "L0005", Speaker: "A", Role: "shopkeeper", Text: "ভালো আছি কাকা", Label: "NOT_SURE", Redacted: false, Labeler: "fallback"},
			{ID: "L0006", Speaker: "A", Role: "shopkeeper", Text: "রমেশ 500 টাকা", Label: "BUSINESS", Redacted: false, Labeler: "fallback"},
		},
	}
	ctBytes, _ := json.Marshal(ct)
	_ = st.Put(ctx, "transcripts/clean/shop-demo01/2026-12-05/ch-1.json", "application/json", ctBytes)
	_ = st.Put(ctx, "audio/clean/shop-demo01/2026-12-05/ch-1.wav", "audio/wav", []byte("RIFF\x24\x00\x00\x00WAVEfmt "))

	ps := pubsub.NewFake()
	ps.Subscribe("record-day", events.TopicDayClose, events.DLQTopic("record-day"), events.MaxDeliveryAttempts)

	svc := &Service{
		DB:                 pool,
		GCS:                st,
		Signer:             fakeSigner{email: "galla-gw@proj.iam.gserviceaccount.com"},
		PubSub:             ps,
		Bucket:             "galla-data",
		AudioURLTTL:        10 * time.Minute,
		InternalToken:      intTok,
		RecordServiceURL:   recURL,
		AnalysisServiceURL: anURL,
		Now:                func() time.Time { return time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC) },
		Role:               "galla_gateway",
	}
	h := svc.Routes()
	tok, _ := auth.Sign(auth.Claims{Sub: "usr-1", Email: "o1@x.com", ShopID: "shop-demo01", Role: auth.RoleOwner})

	report := gqlCall(t, h, tok, `query{report(shopId:"shop-demo01",period:WEEKLY,date:"2026-12-07"){payload}}`, nil)
	if code := gqlErrCode(report); code != "" {
		t.Fatalf("recording hours report: %v", report)
	}
	payload := report["data"].(map[string]any)["report"].(map[string]any)["payload"].(map[string]any)
	got, marshalErr := json.Marshal(payload["recordingHours"])
	want := `[{"count":1,"dayOfWeek":2,"hour":9},{"count":1,"dayOfWeek":6,"hour":10}]`
	if marshalErr != nil || string(got) != want {
		t.Fatalf("recording hours = %s (%v), want %s", got, marshalErr, want)
	}

	// g01 + g02: triggerProcessing -> RUNNING + publishes day.close; processingStatus returns it.
	r01 := gqlCall(t, h, tok, `mutation($shopId:ID!,$date:Date!){triggerProcessing(shopId:$shopId,date:$date){id state stage totalChunks}}`, map[string]any{"shopId": "shop-demo01", "date": "2026-12-05"})
	if gqlErrCode(r01) != "" || r01["data"].(map[string]any)["triggerProcessing"].(map[string]any)["state"] != "RUNNING" {
		t.Fatalf("g01 failed: %+v", r01)
	}
	dcMsgs, _ := ps.Pull(ctx, "record-day", 5)
	if len(dcMsgs) != 1 {
		t.Fatalf("expected 1 day.close message, got %d", len(dcMsgs))
	}
	if probs := contractv4.Validate("events/day.close.json", dcMsgs[0].Data); len(probs) > 0 {
		t.Fatalf("day.close schema: %v", probs)
	}
	r02 := gqlCall(t, h, tok, `query($shopId:ID!,$date:Date!){processingStatus(shopId:$shopId,date:$date){id state stage stageCounts{stage count}}}`, map[string]any{"shopId": "shop-demo01", "date": "2026-12-05"})
	if gqlErrCode(r02) != "" || r02["data"].(map[string]any)["processingStatus"] == nil {
		t.Fatalf("g02 failed: %+v", r02)
	}

	// g03: needsReview -> kh-clear gets signed audioUrl (BUSINESS line L0006), kh-shyam gets customer=null AND audioUrl=null (redacted line L0004).
	r03 := gqlCall(t, h, tok, `query($shopId:ID!){needsReview(shopId:$shopId){id customer{id} reviewReasons candidates{customer{id name labels} balance reason} evidence{lineIds audioUrl}}}`, map[string]any{"shopId": "shop-demo01"})
	nr := r03["data"].(map[string]any)["needsReview"].([]any)
	if len(nr) != 2 {
		t.Fatalf("needsReview len = %d, want 2", len(nr))
	}
	for _, item := range nr {
		m := item.(map[string]any)
		ev := m["evidence"].(map[string]any)
		if m["id"] == "kh-clear" {
			u, _ := ev["audioUrl"].(string)
			if !strings.Contains(u, "X-Goog-Signature=") {
				t.Fatalf("kh-clear expected signed audioUrl, got %v", ev["audioUrl"])
			}
		}
		if m["id"] == "kh-shyam" {
			if m["customer"] != nil {
				t.Fatalf("kh-shyam customer should be null while SAME_NAME open, got %v", m["customer"])
			}
			if ev["audioUrl"] != nil {
				t.Fatalf("kh-shyam cites redacted line L0004 so audioUrl must be nil, got %v", ev["audioUrl"])
			}
		}
	}

	// g04: transcripts with per-line labels & redaction.
	r04 := gqlCall(t, h, tok, `query($shopId:ID!,$date:Date!){transcripts(shopId:$shopId,date:$date){id lines{id label redacted}}}`, map[string]any{"shopId": "shop-demo01", "date": "2026-12-05"})
	trs := r04["data"].(map[string]any)["transcripts"].([]any)
	if len(trs) != 1 || len(trs[0].(map[string]any)["lines"].([]any)) != 3 {
		t.Fatalf("g04 transcripts: %+v", r04)
	}

	// g05, g06, g07: customers, heatmap, dailySummaries.
	if r := gqlCall(t, h, tok, `query($s:ID!){customers(shopId:$s){id name labels totalDue}}`, map[string]any{"s": "shop-demo01"}); len(r["data"].(map[string]any)["customers"].([]any)) != 2 {
		t.Fatalf("g05 customers: %+v", r)
	}
	if r := gqlCall(t, h, tok, `query($s:ID!,$f:Date!,$t:Date!){heatmap(shopId:$s,from:$f,to:$t){item requests refused}}`, map[string]any{"s": "shop-demo01", "f": "2026-11-30", "t": "2026-12-06"}); len(r["data"].(map[string]any)["heatmap"].([]any)) != 1 {
		t.Fatalf("g06 heatmap: %+v", r)
	}
	if r := gqlCall(t, h, tok, `query($s:ID!,$f:Date!,$t:Date!){dailySummaries(shopId:$s,from:$f,to:$t){date summaryText}}`, map[string]any{"s": "shop-demo01", "f": "2026-11-30", "t": "2026-12-06"}); len(r["data"].(map[string]any)["dailySummaries"].([]any)) != 1 {
		t.Fatalf("g07 dailySummaries: %+v", r)
	}

	// g08: approveAllClear approves kh-clear (1) and skips kh-shyam (SAME_NAME).
	r08 := gqlCall(t, h, tok, `mutation($s:ID!){approveAllClear(shopId:$s)}`, map[string]any{"s": "shop-demo01"})
	if r08["data"].(map[string]any)["approveAllClear"].(float64) != 1 {
		t.Fatalf("g08 approveAllClear: %+v", r08)
	}

	// g09: selectCustomer resolves SAME_NAME on kh-shyam.
	r09 := gqlCall(t, h, tok, `mutation($e:ID!,$c:ID!){selectCustomer(entryId:$e,customerId:$c){id reviewReasons customer{id name}}}`, map[string]any{"e": "kh-shyam", "c": "cus-shyam-b4"})
	if gqlErrCode(r09) != "" || r09["data"].(map[string]any)["selectCustomer"].(map[string]any)["customer"].(map[string]any)["id"] != "cus-shyam-b4" {
		t.Fatalf("g09 selectCustomer: %+v", r09)
	}

	// g10 & g11: addCustomer + addCustomerLabel.
	r10 := gqlCall(t, h, tok, `mutation($s:ID!,$n:String!,$l:String){addCustomer(shopId:$s,name:$n,label:$l){id name labels}}`, map[string]any{"s": "shop-demo01", "n": "নতুন কাস্টমার", "l": "Milk"})
	if gqlErrCode(r10) != "" {
		t.Fatalf("g10 addCustomer: %+v", r10)
	}
	newCID := r10["data"].(map[string]any)["addCustomer"].(map[string]any)["id"].(string)
	r11 := gqlCall(t, h, tok, `mutation($c:ID!,$l:String!){addCustomerLabel(customerId:$c,label:$l){id labels}}`, map[string]any{"c": newCID, "l": "Gate 2"})
	if gqlErrCode(r11) != "" || len(r11["data"].(map[string]any)["addCustomerLabel"].(map[string]any)["labels"].([]any)) != 2 {
		t.Fatalf("g11 addCustomerLabel: %+v", r11)
	}

	// sendChatMessage -> calls analysis-service & stores user+assistant rows in chat_messages.
	rChat := gqlCall(t, h, tok, `mutation($s:ID!,$m:String!){sendChatMessage(shopId:$s,message:$m){id role content language citedSessionIds}}`, map[string]any{"s": "shop-demo01", "m": "কার কাছে টাকা পাব?"})
	if gqlErrCode(rChat) != "" || rChat["data"].(map[string]any)["sendChatMessage"].(map[string]any)["language"] != "bn-IN" {
		t.Fatalf("sendChatMessage: %+v", rChat)
	}
	rHist := gqlCall(t, h, tok, `query($s:ID!){chatHistory(shopId:$s){role content}}`, map[string]any{"s": "shop-demo01"})
	if len(rHist["data"].(map[string]any)["chatHistory"].([]any)) != 2 {
		t.Fatalf("chatHistory expected 2 messages, got %+v", rHist)
	}

	// RLS AS A SECOND BARRIER: unfiltered SELECT without WHERE shop_id still returns ONLY shop-demo01 rows.
	var seenIDs []string
	err := db.WithScope(ctx, pool, db.Scope{ShopID: "shop-demo01", Role: "galla_gateway"}, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id FROM khata_entries ORDER BY id`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return err
			}
			seenIDs = append(seenIDs, id)
		}
		return rows.Err()
	})
	if err != nil {
		t.Fatalf("RLS query failed: %v", err)
	}
	for _, id := range seenIDs {
		if id == "kh-other" {
			t.Fatalf("RLS barrier broken: shop-demo01 saw shop-other row %q", id)
		}
	}
	if len(seenIDs) != 2 {
		t.Fatalf("expected 2 rows for shop-demo01, got %v", seenIDs)
	}

	// Write barrier: galla_gateway must NOT be able to write business tables directly.
	for _, badSQL := range []string{
		`INSERT INTO khata_entries (id, shop_id, spoken_name, type, evidence, confidence) VALUES ('bad','shop-demo01','x','CREDIT','{}',0.5)`,
		`UPDATE customers SET name='hacked' WHERE id='cus-ramesh'`,
		`DELETE FROM demand_signals WHERE id='dem-1'`,
	} {
		err := db.WithScope(ctx, pool, db.Scope{ShopID: "shop-demo01", Role: "galla_gateway"}, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, badSQL)
			return err
		})
		if err == nil {
			t.Errorf("galla_gateway was allowed to execute business write: %s", badSQL)
		}
	}

	// Regression checks from independent verification:
	// 1. Raw-only session (clean_transcript_path IS NULL) NEVER leaks raw transcript lines.
	rawOnlyCT, _ := json.Marshal(evidence.CleanTranscript{
		SessionID: "ses-raw", ChunkID: "ch-raw", ShopID: "shop-demo01", ShopDate: "2026-12-05",
		Lines: []evidence.CleanLine{{ID: "L0001", Text: "PRIVATE SECRET TALK"}},
	})
	_ = st.Put(ctx, "transcripts/raw/shop-demo01/2026-12-05/ch-raw.json", "application/json", rawOnlyCT)
	if _, err := pool.Exec(ctx, `INSERT INTO sessions (id, shop_id, shop_date, device_id, raw_transcript_path, status) VALUES ('ses-raw','shop-demo01','2026-12-05','dev-01','transcripts/raw/shop-demo01/2026-12-05/ch-raw.json','TRANSCRIBED')`); err != nil {
		t.Fatal(err)
	}
	rRaw := gqlCall(t, h, tok, `query($id:ID!){session(id:$id){id transcript lines{id text}}}`, map[string]any{"id": "ses-raw"})
	rawSess := rRaw["data"].(map[string]any)["session"].(map[string]any)
	if rawSess["transcript"] != nil || len(rawSess["lines"].([]any)) != 0 {
		t.Fatalf("raw unredacted transcript leaked: %+v", rawSess)
	}

	// 2. processingStatus.stageCounts stays populated even when record-service writes chunk-status keys into counts.
	if _, err := pool.Exec(ctx, `UPDATE processing_runs SET counts = '{"CLEANED": 1}'::jsonb WHERE shop_id = 'shop-demo01'`); err != nil {
		t.Fatal(err)
	}
	rPS := gqlCall(t, h, tok, `query($s:ID!,$d:Date!){processingStatus(shopId:$s,date:$d){stageCounts{stage count}}}`, map[string]any{"s": "shop-demo01", "d": "2026-12-05"})
	sc := rPS["data"].(map[string]any)["processingStatus"].(map[string]any)["stageCounts"].([]any)
	if len(sc) == 0 {
		t.Fatalf("stageCounts unexpectedly empty after record-service counts update: %+v", rPS)
	}

	// 3. createUploadSession rejects another shop's or revoked device.
	if _, err := pool.Exec(ctx, `INSERT INTO devices (id, shop_id, label, status) VALUES ('dev-other-2','shop-other','Other','ACTIVE'), ('dev-rev','shop-demo01','Revoked','REVOKED')`); err != nil {
		t.Fatal(err)
	}
	for _, badDev := range []string{"dev-other-2", "dev-rev"} {
		if code := gqlErrCode(gqlCall(t, h, tok, `mutation($d:ID!){createUploadSession(deviceId:$d)}`, map[string]any{"d": badDev})); code != "FORBIDDEN" {
			t.Errorf("createUploadSession(%s) got code %q, want FORBIDDEN", badDev, code)
		}
	}

	// 4. demandBoard and feedbackBoard filter by period/date (old rows from 2025 excluded).
	if _, err := pool.Exec(ctx, `
		INSERT INTO sessions (id, shop_id, shop_date, device_id, status) VALUES ('ses-old','shop-demo01','2025-01-01','dev-01','DONE');
		INSERT INTO demand_signals (id, shop_id, item_name, normalized_item, count, refused, session_id, evidence, confidence, status, first_seen_at, last_seen_at)
		  VALUES ('dem-old','shop-demo01','OldItem','olditem',1,false,'ses-old','{"words":"old"}',0.9,'OPEN','2025-01-01T00:00:00Z','2025-01-01T00:00:00Z');
		INSERT INTO feedback_entries (id, shop_id, category, sentiment, text, session_id, evidence, confidence, status, created_at)
		  VALUES ('fb-old','shop-demo01','OTHER','NEUTRAL','Old fb','ses-old','{"words":"old"}',0.9,'APPROVED','2025-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	rDem := gqlCall(t, h, tok, `query($s:ID!,$d:Date!){demandBoard(shopId:$s,period:DAILY,date:$d){id itemName}}`, map[string]any{"s": "shop-demo01", "d": "2026-12-05"})
	if bytes.Contains([]byte(mustJSON(rDem)), []byte("OldItem")) {
		t.Fatalf("demandBoard leaked out-of-window row: %+v", rDem)
	}
	rFb := gqlCall(t, h, tok, `query($s:ID!,$d:Date!){feedbackBoard(shopId:$s,period:DAILY,date:$d){id text}}`, map[string]any{"s": "shop-demo01", "d": "2026-12-05"})
	if bytes.Contains([]byte(mustJSON(rFb)), []byte("Old fb")) {
		t.Fatalf("feedbackBoard leaked out-of-window row: %+v", rFb)
	}

	// 5. v3 contract operations parity check (healthz, customerDues, khataLedger, demandBoard,
	// feedbackBoard, dashboard, confirmExtraction, dismissExtraction, updateKhataEntry, markKhataPaid, setDemandStatus).
	recHealth := httptest.NewRecorder()
	h.ServeHTTP(recHealth, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if recHealth.Code != http.StatusOK || !strings.Contains(recHealth.Body.String(), `"status":"ok"`) {
		t.Fatalf("v3 01-healthz failed: %d %s", recHealth.Code, recHealth.Body.String())
	}
	for _, op := range []struct {
		name string
		q    string
		vars map[string]any
	}{
		{"08-customer-dues", `query($s:ID!){customerDues(shopId:$s){customer{id name} totalDue entryCount}}`, map[string]any{"s": "shop-demo01"}},
		{"09-khata-ledger", `query($s:ID!){khataLedger(shopId:$s){id type amount confirmed needsReview excerpt}}`, map[string]any{"s": "shop-demo01"}},
		{"10-demand-board", `query($s:ID!,$d:Date!){demandBoard(shopId:$s,period:DAILY,date:$d){id itemName count status}}`, map[string]any{"s": "shop-demo01", "d": "2026-12-05"}},
		{"11-feedback-board", `query($s:ID!,$d:Date!){feedbackBoard(shopId:$s,period:DAILY,date:$d){id category sentiment text}}`, map[string]any{"s": "shop-demo01", "d": "2026-12-05"}},
		{"12-dashboard", `query($s:ID!,$d:Date!){dashboard(shopId:$s,date:$d){shopId date totalKhataGivenToday totalRecoveredToday openDuesCount needsReviewCount improvementScore}}`, map[string]any{"s": "shop-demo01", "d": "2026-12-05"}},
		{"07-confirm-extraction", `mutation($id:ID!){confirmExtraction(id:$id,kind:FEEDBACK)}`, map[string]any{"id": "fb-1"}},
		{"13-dismiss-extraction", `mutation($id:ID!){dismissExtraction(id:$id,kind:DEMAND)}`, map[string]any{"id": "dem-1"}},
		{"update-khata", `mutation($id:ID!){updateKhataEntry(id:$id,amount:350,dueHint:"Friday"){id amount dueHint}}`, map[string]any{"id": "kh-shyam"}},
		{"mark-paid", `mutation($id:ID!){markKhataPaid(khataEntryId:$id,amount:200){id paidAmount}}`, map[string]any{"id": "kh-clear"}},
	} {
		resp := gqlCall(t, h, tok, op.q, op.vars)
		if code := gqlErrCode(resp); code != "" {
			t.Errorf("v3 op %s failed with %q: %+v", op.name, code, resp)
		}
	}
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
