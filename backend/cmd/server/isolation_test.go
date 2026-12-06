package main

// Shop isolation and upload safety (contract §11.2 rules 6 and 8).

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"voice-book-keeper/backend/internal/auth"
	"voice-book-keeper/backend/internal/store"
)

// twoShopApp seeds shop-1 (demo) and shop-2 with one khata each and returns tokens for both.
func twoShopApp(t *testing.T) (*httptest.Server, string, string) {
	t.Helper()
	app, api, _ := newFakeBackedApp(t)
	app.S.Shops["shop-2"] = &store.Shop{ID: "shop-2", Name: "Other", CreatedAt: time.Now()}
	// Tokens are sessions only for live accounts: shop-2 needs its owner (shop-1's is seeded).
	app.S.Users["u2"] = &store.User{ID: "user-2", Email: "owner2@x", ShopID: "shop-2", Role: auth.RoleOwner}
	app.S.Khata["k1"] = &store.Khata{ID: "k1", ShopID: "shop-1", CustomerName: "A", Type: "CREDIT", NeedsReview: true}
	app.S.Khata["k2"] = &store.Khata{ID: "k2", ShopID: "shop-2", CustomerName: "B", Type: "CREDIT", NeedsReview: true}
	t1, _ := auth.Sign(auth.Claims{Sub: "user-1", ShopID: "shop-1"})
	t2, _ := auth.Sign(auth.Claims{Sub: "user-2", ShopID: "shop-2"})
	return api, t1, t2
}

func gql(t *testing.T, base, tok, query string, vars map[string]any) map[string]any {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"query": query, "variables": vars})
	req, _ := http.NewRequest("POST", base+"/graphql", bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return out
}

func errCode(out map[string]any) string {
	errs, _ := out["errors"].([]any)
	if len(errs) == 0 {
		return ""
	}
	c, _ := dig(errs[0], "extensions", "code").(string)
	return c
}

// A token for shop-1 cannot query shop-2 by shopId.
func TestIsolation_QueryOtherShopIsForbidden(t *testing.T) {
	api, t1, _ := twoShopApp(t)
	for _, q := range []string{
		`query($shopId: ID!){ needsReview(shopId: $shopId){ id } }`,
		`query($shopId: ID!){ customerDues(shopId: $shopId){ totalDue } }`,
		`mutation($shopId: ID!){ triggerProcessing(shopId: $shopId, date: "2026-12-04"){ state } }`,
	} {
		if c := errCode(gql(t, api.URL, t1, q, map[string]any{"shopId": "shop-2"})); c != "FORBIDDEN" {
			t.Fatalf("%s: code %q, want FORBIDDEN", q, c)
		}
	}
	if c := errCode(gql(t, api.URL, t1, `query($id: ID!){ shop(id: $id){ id } }`, map[string]any{"id": "shop-2"})); c != "FORBIDDEN" {
		t.Fatalf("shop(id) of other shop: %q", c)
	}
}

// Mutations by record id cannot touch another shop's record, and do not reveal it exists.
func TestIsolation_MutationOnOtherShopRecordIsNotFound(t *testing.T) {
	api, t1, t2 := twoShopApp(t)
	for _, q := range []string{
		`mutation($id: ID!){ confirmExtraction(id: $id, kind: KHATA) }`,
		`mutation($id: ID!){ dismissExtraction(id: $id, kind: KHATA) }`,
		`mutation($id: ID!){ updateKhataEntry(id: $id, amount: 1){ id } }`,
		`mutation($id: ID!){ markKhataPaid(khataEntryId: $id){ id } }`,
	} {
		if c := errCode(gql(t, api.URL, t1, q, map[string]any{"id": "k2"})); c != "NOT_FOUND" {
			t.Fatalf("%s on other shop: code %q, want NOT_FOUND", q, c)
		}
	}
	// The owner of shop-2 can still approve its own record.
	if out := gql(t, api.URL, t2, `mutation($id: ID!){ confirmExtraction(id: $id, kind: KHATA) }`, map[string]any{"id": "k2"}); errCode(out) != "" {
		t.Fatalf("own record: %v", out)
	}
}

// upload posts one chunk and returns the HTTP status.
func upload(t *testing.T, base, tok string, fields map[string]string, file []byte) int {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	fw, _ := mw.CreateFormFile("file", "c.webm")
	_, _ = fw.Write(file)
	_ = mw.Close()
	req, _ := http.NewRequest("POST", base+"/api/upload/chunk", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func chunkFields(seq string, file []byte) map[string]string {
	return map[string]string{"shopId": "shop-1", "deviceId": "device-1", "chunkSeq": seq,
		"startedAt": "2026-12-04T10:00:00+05:30", "durationSec": "30", "sampleRate": "16000",
		"codec": "audio/webm", "checksum": Checksum(file)}
}

func TestUpload_SafetyRules(t *testing.T) {
	api, t1, _ := twoShopApp(t)
	a, b := []byte("FIXTURE:hi-credit-suresh"), []byte("FIXTURE:bn-credit-ramesh")
	if c := upload(t, api.URL, t1, chunkFields("0", a), a); c != 201 {
		t.Fatalf("first upload: %d", c)
	}
	// Same bytes again: duplicate acknowledgement (client may delete its copy).
	if c := upload(t, api.URL, t1, chunkFields("0", a), a); c != 200 {
		t.Fatalf("same chunk again: %d, want 200 duplicate", c)
	}
	// Same seq, different bytes: must NOT be acknowledged, or audio is lost.
	if c := upload(t, api.URL, t1, chunkFields("0", b), b); c != 409 {
		t.Fatalf("seq reuse with other audio: %d, want 409", c)
	}
	// Bad chunkSeq must not silently become 0.
	for _, seq := range []string{"", "abc", "-1", "1.5"} {
		if c := upload(t, api.URL, t1, chunkFields(seq, b), b); c != 400 {
			t.Fatalf("chunkSeq %q: %d, want 400", seq, c)
		}
	}
	// durationSec must be a positive number (contract §5.4).
	for _, d := range []string{"", "0", "-3", "abc", "NaN", "Inf"} {
		f := chunkFields("5", b)
		f["durationSec"] = d
		if c := upload(t, api.URL, t1, f, b); c != 400 {
			t.Fatalf("durationSec %q: %d, want 400", d, c)
		}
	}
	// Missing deviceId is rejected, not registered as device "".
	f := chunkFields("1", b)
	f["deviceId"] = "  "
	if c := upload(t, api.URL, t1, f, b); c != 400 {
		t.Fatalf("blank deviceId: %d, want 400", c)
	}
	// Uploading into another shop is forbidden.
	f = chunkFields("2", b)
	f["shopId"] = "shop-2"
	if c := upload(t, api.URL, t1, f, b); c != 403 {
		t.Fatalf("other shop upload: %d, want 403", c)
	}
}
