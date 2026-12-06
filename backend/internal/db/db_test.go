package db

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestDSN_QuotesValues_AndNeedsNameAndUser(t *testing.T) {
	dsn, err := Config{Name: "galla", User: "galla-record@p.iam"}.DSN()
	if err != nil || dsn != "host='127.0.0.1' port=5432 dbname='galla' user='galla-record@p.iam' sslmode='disable'" {
		t.Fatalf("%q %v", dsn, err)
	}
	dsn, _ = Config{Name: "g", User: "u", Password: "a' host=evil"}.DSN()
	if !strings.Contains(dsn, `password='a\' host=evil'`) {
		t.Fatalf("password not quoted: %q", dsn)
	}
	if _, err := (Config{Name: "g"}).DSN(); err == nil {
		t.Fatal("missing user accepted")
	}
}

type noBegin struct{ called bool }

func (n *noBegin) Begin(context.Context) (pgx.Tx, error) {
	n.called = true
	return nil, errors.New("must not be called")
}

func TestWithScope_RefusesBadScopesBeforeOpeningATransaction(t *testing.T) {
	ctx := context.Background()
	for name, s := range map[string]Scope{
		"empty":    {},
		"bad shop": {ShopID: "shop'; DROP TABLE shops; --"},
		"bad user": {UserID: "a b"},
		"bad role": {ShopID: "s", Role: "postgres"},
		"role sql": {ShopID: "s", Role: "galla_record; RESET ROLE"},
	} {
		b := &noBegin{}
		err := WithScope(ctx, b, s, func(pgx.Tx) error { return nil })
		if err == nil || b.called {
			t.Errorf("%s: err %v, began %v", name, err, b.called)
		}
	}
	if err := WithShop(ctx, &noBegin{}, "", nil); !errors.Is(err, ErrNoScope) {
		t.Fatalf("empty shop: %v", err)
	}
}

func TestMigrations_EveryShopTableHasForcedRowLevelSecurity(t *testing.T) {
	ms, err := Migrations()
	if err != nil || len(ms) == 0 || ms[0].Version != "0001_init" {
		t.Fatalf("%v %v", ms, err)
	}
	sql := ms[0].SQL
	tables := regexp.MustCompile(`(?s)CREATE TABLE (\w+) \((.*?)\n\);`).FindAllStringSubmatch(sql, -1)
	if len(tables) < 20 {
		t.Fatalf("found only %d tables", len(tables))
	}
	// Bookkeeping tables span shops and hold IDs only (ADR-016); users has no shop_id.
	exempt := map[string]bool{"processed_messages": true, "failed_messages": true, "users": true}
	rlsList := regexp.MustCompile(`(?s)FOREACH t IN ARRAY ARRAY\[(.*?)\] LOOP`).FindStringSubmatch(sql)
	if rlsList == nil {
		t.Fatal("RLS loop not found")
	}
	for _, tb := range tables {
		name, body := tb[1], tb[2]
		hasShop := strings.Contains(body, "shop_id ") || name == "shops"
		if !hasShop || exempt[name] {
			continue
		}
		inLoop := strings.Contains(rlsList[1], "'"+name+"'")
		explicit := strings.Contains(sql, "ALTER TABLE "+name+" FORCE ROW LEVEL SECURITY")
		if !inLoop && !explicit {
			t.Errorf("table %s has shop_id but no forced RLS", name)
		}
	}
	for _, must := range []string{"amount_paise       bigint", "CREATE TABLE processing_runs", "CREATE TABLE upload_intents",
		"current_setting('app.shop_id', true)", "TO galla_record"} {
		if !strings.Contains(sql, must) {
			t.Errorf("schema lacks %q", must)
		}
	}
	// analysis-service is read-only and nobody may rewrite the audit log.
	if regexp.MustCompile(`GRANT[^;]*(INSERT|UPDATE|DELETE)[^;]*TO galla_analysis`).MatchString(sql) {
		t.Error("galla_analysis has a write grant")
	}
	if regexp.MustCompile(`GRANT[^;]*(UPDATE|DELETE)[^;]*\baudit_log\b[^;]*;`).MatchString(sql) {
		t.Error("audit_log is not append-only")
	}
}
