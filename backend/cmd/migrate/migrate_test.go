package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"voice-book-keeper/backend/internal/store"
)

func syntheticStore() *store.MemStore {
	m := store.New()
	m.Shops["shop-c57d64faaf61"] = &store.Shop{
		ID:                "shop-c57d64faaf61",
		Name:              "Demo Kirana",
		OwnerName:         "Demo Judge",
		PreferredLanguage: "hi-IN",
		Timezone:          "Asia/Kolkata",
		CreatedAt:         time.Date(2026, 12, 6, 10, 9, 40, 0, time.UTC),
	}
	m.Users["usr-1"] = &store.User{
		ID:          "usr-1",
		Email:       "judge@demo.galla.app",
		ShopID:      "shop-c57d64faaf61",
		PasswordUID: "galla-demo-judge",
		Role:        "OWNER",
	}
	m.Devices["dev-1"] = &store.Device{
		ID:     "dev-1",
		ShopID: "shop-c57d64faaf61",
		Label:  "Counter",
	}
	// Records must NOT be copied by import-store.
	amt := 500.0
	m.Khata["k-1"] = &store.Khata{ID: "k-1", ShopID: "shop-c57d64faaf61", CustomerName: "Ramesh", Amount: &amt}
	return m
}

func TestPrepareImport_SyntheticStore(t *testing.T) {
	m := syntheticStore()
	prep, counts, err := PrepareImport(m)
	if err != nil {
		t.Fatal(err)
	}
	if counts.Shops != 1 || counts.Users != 1 || counts.ShopMembers != 1 || counts.Devices != 1 {
		t.Fatalf("unexpected counts: %+v", counts)
	}
	if prep.Shops[0].ID != "shop-c57d64faaf61" {
		t.Fatalf("shop id: %s", prep.Shops[0].ID)
	}
	if prep.Users[0].Provider != "password" || prep.Users[0].IdentitySubject == nil || *prep.Users[0].IdentitySubject != "galla-demo-judge" {
		t.Fatalf("user: %+v", prep.Users[0])
	}
	if prep.Users[0].PassHash != nil {
		t.Fatalf("owner must not have pass_hash")
	}
}

func TestPrepareImport_GoogleAndAgentUsers(t *testing.T) {
	m := syntheticStore()
	m.Users["usr-google"] = &store.User{ID: "usr-google", Email: "owner@example.com", ShopID: "shop-c57d64faaf61", GoogleUID: "goog-uid-1"}
	m.Users["usr-agent"] = &store.User{ID: "usr-agent", Email: "agent@galla.app", ShopID: "shop-c57d64faaf61", Role: "AGENT", PassHash: "$2a$12$fakehash"}
	prep, counts, err := PrepareImport(m)
	if err != nil {
		t.Fatal(err)
	}
	if counts.Users != 3 || counts.ShopMembers != 3 {
		t.Fatalf("counts: %+v", counts)
	}
	byID := map[string]preparedUser{}
	for _, u := range prep.Users {
		byID[u.ID] = u
	}
	if byID["usr-google"].Provider != "google" || *byID["usr-google"].IdentitySubject != "goog-uid-1" {
		t.Fatalf("google user: %+v", byID["usr-google"])
	}
	if byID["usr-agent"].Provider != "agent" || byID["usr-agent"].IdentitySubject != nil || byID["usr-agent"].PassHash == nil {
		t.Fatalf("agent user: %+v", byID["usr-agent"])
	}
}

func TestRun_ImportStoreDryRun(t *testing.T) {
	raw, err := json.Marshal(syntheticStore())
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "store.json")
	if err := os.WriteFile(p, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := run(context.Background(), []string{"import-store", "--object", p, "--dry-run"}, func(string) string { return "" }, os.ReadFile, &buf); err != nil {
		t.Fatal(err)
	}
	got := strings.TrimSpace(buf.String())
	want := "dry-run: shops=1 users=1 shop_members=1 devices=1"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestDBConfigFromEnv_PasswordFile(t *testing.T) {
	env := map[string]string{
		"DB_NAME":          "galla",
		"DB_USER":          "galla_migrator",
		"DB_PASSWORD_FILE": "/secrets/migrator-password/value",
	}
	cfg, err := DBConfigFromEnv(
		func(k string) string { return env[k] },
		func(path string) ([]byte, error) { return []byte("secret-pass\n"), nil },
	)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.User != "galla_migrator" || cfg.Password != "secret-pass" || cfg.Host != "127.0.0.1" {
		t.Fatalf("cfg: %+v", cfg)
	}

	// Setting both DB_PASSWORD and DB_PASSWORD_FILE is refused.
	env["DB_PASSWORD"] = "x"
	if _, err := DBConfigFromEnv(func(k string) string { return env[k] }, func(string) ([]byte, error) { return []byte("y"), nil }); err == nil {
		t.Fatal("expected error when both DB_PASSWORD and DB_PASSWORD_FILE are set")
	}

	// Missing password file fails without leaking path content.
	delete(env, "DB_PASSWORD")
	if _, err := DBConfigFromEnv(func(k string) string { return env[k] }, func(string) ([]byte, error) { return nil, errors.New("no such file") }); err == nil {
		t.Fatal("expected error for unreadable password file")
	}
}

func TestDemoReset_RequiresMatchingConfirm(t *testing.T) {
	if _, err := DemoReset(context.Background(), nil, nil, "shop-1", "shop-2"); err == nil {
		t.Fatal("expected mismatched confirm to be refused")
	}
	if _, err := DemoReset(context.Background(), nil, nil, "", ""); err == nil {
		t.Fatal("expected empty shop to be refused")
	}
}

func TestParseGSURL(t *testing.T) {
	b, o, ok := ParseGSURL("gs://my-bucket/data/store.json")
	if !ok || b != "my-bucket" || o != "data/store.json" {
		t.Fatalf("got %q %q %v", b, o, ok)
	}
	if _, _, ok := ParseGSURL("gs://bucketonly"); ok {
		t.Fatal("expected bucket-only gs url to fail")
	}
}
