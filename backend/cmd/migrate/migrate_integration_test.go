//go:build integration

package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"voice-book-keeper/backend/internal/db"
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
	name := "galla_mig_" + hex.EncodeToString(b)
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

type fakeCleaner struct {
	objs    map[string]bool
	deleted []string
}

func (f *fakeCleaner) ListPrefix(_ context.Context, prefix string) ([]string, error) {
	var out []string
	for o := range f.objs {
		if strings.HasPrefix(o, prefix) {
			out = append(out, o)
		}
	}
	return out, nil
}

func (f *fakeCleaner) Delete(_ context.Context, obj string) error {
	delete(f.objs, obj)
	f.deleted = append(f.deleted, obj)
	return nil
}

func TestIntegration_ImportStore_IdempotentAndNoRecords(t *testing.T) {
	pool := scratchPool(t)
	ctx := context.Background()
	ms := syntheticStore()

	c1, err := ImportStore(ctx, pool, ms)
	if err != nil {
		t.Fatal(err)
	}
	if c1.Shops != 1 || c1.Users != 1 || c1.ShopMembers != 1 || c1.Devices != 1 {
		t.Fatalf("first import counts: %+v", c1)
	}
	// Running a second time is idempotent and changes nothing.
	c2, err := ImportStore(ctx, pool, ms)
	if err != nil {
		t.Fatal(err)
	}
	if c2 != c1 {
		t.Fatalf("second import counts: %+v", c2)
	}
	var khataCount int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM khata_entries").Scan(&khataCount); err != nil {
		t.Fatal(err)
	}
	if khataCount != 0 {
		t.Fatalf("import-store copied %d khata rows", khataCount)
	}
	var uid string
	if err := pool.QueryRow(ctx, "SELECT identity_subject FROM users WHERE id = 'usr-1'").Scan(&uid); err != nil {
		t.Fatal(err)
	}
	if uid != "galla-demo-judge" {
		t.Fatalf("identity_subject = %q", uid)
	}
}

func TestIntegration_CloudSQLWorkloadsInheritOnlyTheirRoles(t *testing.T) {
	pool := scratchPool(t)
	ctx := context.Background()
	random := make([]byte, 4)
	if _, err := rand.Read(random); err != nil {
		t.Fatal(err)
	}
	project := "migration-" + hex.EncodeToString(random)
	workloads := map[string]string{
		"galla-gw": "galla_gateway", "galla-record": "galla_record",
		"galla-analysis": "galla_analysis", "galla-dlq": "galla_dlq",
	}
	for account := range workloads {
		login := pgx.Identifier{account + "@" + project + ".iam"}.Sanitize()
		if _, err := pool.Exec(ctx, "CREATE ROLE "+login); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := pool.Exec(ctx, "DROP ROLE "+login); err != nil {
				t.Error(err)
			}
		})
	}
	for range 2 {
		if err := grantCloudSQLRoles(ctx, pool, project); err != nil {
			t.Fatal(err)
		}
	}
	for account, expected := range workloads {
		for _, role := range workloads {
			login := account + "@" + project + ".iam"
			var inherited bool
			if err := pool.QueryRow(ctx, "SELECT pg_has_role($1::name, $2::name, 'USAGE')", login, role).Scan(&inherited); err != nil {
				t.Fatal(err)
			}
			if inherited != (role == expected) {
				t.Errorf("%s inherited %s = %t, wants %s only", login, role, inherited, expected)
			}
		}
	}
}

func TestIntegration_DemoReset_OnlyTargetShop(t *testing.T) {
	pool := scratchPool(t)
	ctx := context.Background()

	// Seed two shops with business data.
	for _, q := range []string{
		`INSERT INTO shops (id, name) VALUES ('shop-a','A'), ('shop-b','B')`,
		`INSERT INTO devices (id, shop_id) VALUES ('d-a','shop-a'), ('d-b','shop-b')`,
		`INSERT INTO customers (id, shop_id, name) VALUES ('c-a','shop-a','Ramesh'), ('c-b','shop-b','Shyam')`,
		`INSERT INTO khata_entries (id, shop_id, customer_id, spoken_name, type, amount_paise, evidence, confidence)
		 VALUES ('k-a','shop-a','c-a','Ramesh','CREDIT',50000,'{}',0.9), ('k-b','shop-b','c-b','Shyam','CREDIT',30000,'{}',0.9)`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	cleaner := &fakeCleaner{objs: map[string]bool{
		"audio/raw/shop-a/2026-12-06/ch1.mp3":        true,
		"transcripts/clean/shop-a/2026-12-06/c.json": true,
		"audio/raw/shop-b/2026-12-06/ch2.mp3":        true,
	}}

	res, err := DemoReset(ctx, pool, cleaner, "shop-a", "shop-a")
	if err != nil {
		t.Fatal(err)
	}
	if res.DBRows < 2 || res.Objects != 2 {
		t.Fatalf("unexpected reset counts: %+v", res)
	}
	// shop-a accounts/devices survive, business rows gone; shop-b untouched.
	var shopAExists, shopAKhata, shopBKhata int
	pool.QueryRow(ctx, "SELECT count(*) FROM shops WHERE id = 'shop-a'").Scan(&shopAExists)
	pool.QueryRow(ctx, "SELECT count(*) FROM khata_entries WHERE shop_id = 'shop-a'").Scan(&shopAKhata)
	pool.QueryRow(ctx, "SELECT count(*) FROM khata_entries WHERE shop_id = 'shop-b'").Scan(&shopBKhata)
	if shopAExists != 1 || shopAKhata != 0 || shopBKhata != 1 {
		t.Fatalf("post-reset state: shopAExists=%d shopAKhata=%d shopBKhata=%d", shopAExists, shopAKhata, shopBKhata)
	}
	if !cleaner.objs["audio/raw/shop-b/2026-12-06/ch2.mp3"] {
		t.Fatal("shop-b storage object was deleted")
	}
}
