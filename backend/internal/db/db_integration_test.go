//go:build integration

package db

// Integration tests against a real PostgreSQL 16 (docker compose --profile test run --rm
// backend-integration). GALLA_TEST_DATABASE_URL is a superuser URL of a scratch server; each run
// creates and drops its own database. Roles are cluster-wide, so they are created once.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func scratchDB(t *testing.T) *pgxpool.Pool {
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
	name := "galla_it_" + hex.EncodeToString(b)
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
	return pool
}

func TestIntegration_MigrateAppliesOnce(t *testing.T) {
	pool := scratchDB(t)
	ctx := context.Background()
	got, err := Migrate(ctx, pool)
	if err != nil || len(got) != 1 || got[0] != "0001_init" {
		t.Fatalf("first run %v %v", got, err)
	}
	again, err := Migrate(ctx, pool)
	if err != nil || len(again) != 0 {
		t.Fatalf("second run %v %v", again, err)
	}
}

// seed writes two shops' data as the owner (superuser bypasses RLS).
func seed(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	if _, err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	sum := strings.Repeat("a", 64)
	sum2 := strings.Repeat("b", 64)
	for _, q := range []string{
		`INSERT INTO shops (id, name) VALUES ('shop-a','A'), ('shop-b','B')`,
		`INSERT INTO users (id, email, identity_subject, provider) VALUES ('u-a','a@x','uid-a','google'), ('u-b','b@x','uid-b','google')`,
		`INSERT INTO shop_members VALUES ('shop-a','u-a','OWNER'), ('shop-b','u-b','OWNER')`,
		`INSERT INTO devices (id, shop_id) VALUES ('d-a','shop-a'), ('d-b','shop-b')`,
		`INSERT INTO customers (id, shop_id, name) VALUES ('c-a','shop-a','Ramesh'), ('c-b','shop-b','Shyam')`,
		`INSERT INTO audio_chunks (id, shop_id, device_id, chunk_seq, started_at, shop_date, duration_sec, sample_rate, codec, checksum, size_bytes, storage_path)
		 VALUES ('ch-a','shop-a','d-a',0,now(),'2026-12-05',30,16000,'audio/mpeg','` + sum + `',10,'audio/raw/shop-a/x'),
		        ('ch-b','shop-b','d-b',0,now(),'2026-12-05',30,16000,'audio/mpeg','` + sum2 + `',10,'audio/raw/shop-b/x')`,
		`INSERT INTO khata_entries (id, shop_id, customer_id, spoken_name, type, amount_paise, evidence, confidence)
		 VALUES ('k-a','shop-a','c-a','Ramesh','CREDIT',50000,'{}',0.9), ('k-b','shop-b','c-b','Shyam','CREDIT',30000,'{}',0.9)`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("seed: %v\n%s", err, q)
		}
	}
}

func ids(t *testing.T, tx pgx.Tx, q string) []string {
	t.Helper()
	rows, err := tx.Query(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func pgCode(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

func TestIntegration_RLS_QueryWithoutShopFilterSeesOnlyItsShop(t *testing.T) {
	pool := scratchDB(t)
	seed(t, pool)
	ctx := context.Background()
	for _, role := range []string{"galla_gateway", "galla_record", "galla_analysis"} {
		err := WithScope(ctx, pool, Scope{ShopID: "shop-a", Role: role}, func(tx pgx.Tx) error {
			// No WHERE shop_id: RLS is the second barrier.
			if got := ids(t, tx, "SELECT id FROM khata_entries"); len(got) != 1 || got[0] != "k-a" {
				t.Errorf("%s khata: %v", role, got)
			}
			if got := ids(t, tx, "SELECT id FROM customers"); len(got) != 1 || got[0] != "c-a" {
				t.Errorf("%s customers: %v", role, got)
			}
			if got := ids(t, tx, "SELECT id FROM shops"); len(got) != 1 || got[0] != "shop-a" {
				t.Errorf("%s shops: %v", role, got)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("%s: %v", role, err)
		}
	}
	// A scope with no shop (user only) sees no business rows at all, but the user's memberships.
	WithScope(ctx, pool, Scope{UserID: "u-b", Role: "galla_gateway"}, func(tx pgx.Tx) error {
		if got := ids(t, tx, "SELECT id FROM khata_entries"); len(got) != 0 {
			t.Errorf("no-shop scope saw %v", got)
		}
		if got := ids(t, tx, "SELECT shop_id FROM shop_members"); len(got) != 1 || got[0] != "shop-b" {
			t.Errorf("memberships %v", got)
		}
		return nil
	})
}

func TestIntegration_RLS_RefusesWritesIntoAnotherShop(t *testing.T) {
	pool := scratchDB(t)
	seed(t, pool)
	ctx := context.Background()
	err := WithScope(ctx, pool, Scope{ShopID: "shop-a", Role: "galla_record"}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO customers (id, shop_id, name) VALUES ('c-x','shop-b','Intruder')`)
		return err
	})
	if pgCode(err) != "42501" { // insufficient_privilege: new row violates row-level security policy
		t.Fatalf("cross-shop insert: %v", err)
	}
	// Updating another shop's row silently matches nothing.
	WithScope(ctx, pool, Scope{ShopID: "shop-a", Role: "galla_record"}, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE khata_entries SET status = 'REJECTED' WHERE id = 'k-b'`)
		if err != nil || tag.RowsAffected() != 0 {
			t.Errorf("cross-shop update: %v %v", tag, err)
		}
		return nil
	})
}

func TestIntegration_Grants_OnlyRecordServiceWritesRecords(t *testing.T) {
	pool := scratchDB(t)
	seed(t, pool)
	ctx := context.Background()
	write := `INSERT INTO khata_entries (id, shop_id, spoken_name, type, evidence, confidence) VALUES ('k-new','shop-a','X','CREDIT','{}',0.5)`
	for _, role := range []string{"galla_gateway", "galla_analysis", "galla_dlq"} {
		err := WithScope(ctx, pool, Scope{ShopID: "shop-a", Role: role}, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, write)
			return err
		})
		if pgCode(err) != "42501" {
			t.Errorf("%s wrote a khata entry: %v", role, err)
		}
	}
	if err := WithScope(ctx, pool, Scope{ShopID: "shop-a", Role: "galla_record"}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, write)
		return err
	}); err != nil {
		t.Fatalf("record-service write: %v", err)
	}
	// The audit log is append-only, even for record-service.
	err := WithScope(ctx, pool, Scope{ShopID: "shop-a", Role: "galla_record"}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO audit_log (shop_id, actor, action) VALUES ('shop-a','u-a','approve')`); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE audit_log SET action = 'x'`)
		return err
	})
	if pgCode(err) != "42501" {
		t.Fatalf("audit update: %v", err)
	}
	// An approved entry needs a customer and an amount.
	err = WithScope(ctx, pool, Scope{ShopID: "shop-a", Role: "galla_record"}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE khata_entries SET status = 'APPROVED' WHERE id = 'k-new'`)
		return err
	})
	if pgCode(err) != "23514" { // check_violation
		t.Fatalf("approve without amount: %v", err)
	}
}

func TestIntegration_AllShops_OnlyForTheRolesThatNeedIt(t *testing.T) {
	pool := scratchDB(t)
	seed(t, pool)
	ctx := context.Background()
	WithScope(ctx, pool, Scope{AllShops: true, Role: "galla_record"}, func(tx pgx.Tx) error {
		if got := ids(t, tx, "SELECT id FROM audio_chunks ORDER BY id"); len(got) != 2 {
			t.Errorf("record day close sees %v", got)
		}
		if got := ids(t, tx, "SELECT id FROM khata_entries"); len(got) != 0 {
			t.Errorf("all_shops opened khata entries: %v", got)
		}
		return nil
	})
	WithScope(ctx, pool, Scope{AllShops: true, Role: "galla_gateway"}, func(tx pgx.Tx) error {
		if got := ids(t, tx, "SELECT id FROM audio_chunks"); len(got) != 0 {
			t.Errorf("gateway used all_shops: %v", got)
		}
		return nil
	})
	if err := WithScope(ctx, pool, Scope{AllShops: true, Role: "galla_dlq"}, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE audio_chunks SET status = 'FAILED_WAITING' WHERE id IN ('ch-a','ch-b')`)
		if err == nil && tag.RowsAffected() != 2 {
			t.Errorf("dlq updated %d chunks", tag.RowsAffected())
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestIntegration_RollbackOnError(t *testing.T) {
	pool := scratchDB(t)
	seed(t, pool)
	ctx := context.Background()
	boom := errors.New("boom")
	err := WithShop(ctx, pool, "shop-a", func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO customers (id, shop_id, name) VALUES ('c-tmp','shop-a','Temp')`); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatal(err)
	}
	var n int
	pool.QueryRow(ctx, `SELECT count(*) FROM customers WHERE id = 'c-tmp'`).Scan(&n)
	if n != 0 {
		t.Fatal("rolled-back row persisted")
	}
}
