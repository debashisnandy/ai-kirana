// Package db opens the Cloud SQL (PostgreSQL) pool, runs every query inside a shop-scoped
// transaction, and applies the embedded schema migrations.
//
// Responsibility: WithShop / WithScope are the only way services touch business tables. They
// open a transaction and SET LOCAL app.shop_id (and, when asked, app.user_id, app.all_shops and a
// role), so row-level security (migrations/0001_init.sql) limits every statement to one shop even
// if a query forgets its WHERE clause.
//
// It never builds SQL from caller strings except through bind parameters, and never logs
// arguments (they can hold names and amounts).
package db

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// Config says how to reach the database. On GKE the Cloud SQL Auth Proxy sidecar listens on
// 127.0.0.1 and does IAM authentication (--auto-iam-authn), so no password is ever set there.
type Config struct {
	Host     string // default 127.0.0.1
	Port     int    // default 5432
	Name     string // database, e.g. galla or galla_staging
	User     string // Cloud SQL IAM user, e.g. galla-record@<project>.iam
	Password string // local stack and tests only
	SSLMode  string // default disable (the proxy encrypts)
	MaxConns int32  // default 4
}

// DSN returns the connection string. Values are quoted so spaces cannot inject options.
func (c Config) DSN() (string, error) {
	if c.Name == "" || c.User == "" {
		return "", errors.New("db: DB_NAME and DB_IAM_USER are required")
	}
	host, port, ssl := c.Host, c.Port, c.SSLMode
	if host == "" {
		host = "127.0.0.1"
	}
	if port == 0 {
		port = 5432
	}
	if ssl == "" {
		ssl = "disable"
	}
	q := func(s string) string { return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'" }
	dsn := fmt.Sprintf("host=%s port=%d dbname=%s user=%s sslmode=%s", q(host), port, q(c.Name), q(c.User), q(ssl))
	if c.Password != "" {
		dsn += " password=" + q(c.Password)
	}
	return dsn, nil
}

// Open returns a pgx pool. The caller closes it.
func Open(ctx context.Context, c Config) (*pgxpool.Pool, error) {
	dsn, err := c.DSN()
	if err != nil {
		return nil, err
	}
	pc, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("db: config: %w", err)
	}
	pc.MaxConns = 4
	if c.MaxConns > 0 {
		pc.MaxConns = c.MaxConns
	}
	return pgxpool.NewWithConfig(ctx, pc)
}

// Beginner is satisfied by *pgxpool.Pool and *pgx.Conn.
type Beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Scope selects what a transaction may see.
type Scope struct {
	// ShopID limits every shop table to this shop (required unless AllShops).
	ShopID string
	// UserID opens the user's shop_members rows (sign-in, before a shop is chosen).
	UserID string
	// AllShops opts in to the role-bound cross-shop policies (record-service day close,
	// dlq-handler status updates). Other roles gain nothing from it.
	AllShops bool
	// Role, when set, runs the transaction as that group role (SET LOCAL ROLE). Used by tests
	// and the migrate tool; services connect as their own IAM user instead.
	Role string
}

var (
	idRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$`)
	roleRe = regexp.MustCompile(`^galla_[a-z]+$`)
)

// ErrNoScope is returned when neither a shop, a user nor AllShops is given.
var ErrNoScope = errors.New("db: transaction has no shop scope")

// WithShop runs fn in a transaction limited to shopID. fn's error rolls back; nil commits.
func WithShop(ctx context.Context, b Beginner, shopID string, fn func(pgx.Tx) error) error {
	return WithScope(ctx, b, Scope{ShopID: shopID}, fn)
}

// WithScope runs fn in a transaction with the given scope.
func WithScope(ctx context.Context, b Beginner, s Scope, fn func(pgx.Tx) error) (err error) {
	if s.ShopID == "" && s.UserID == "" && !s.AllShops {
		return ErrNoScope
	}
	for _, v := range []string{s.ShopID, s.UserID} {
		if v != "" && !idRe.MatchString(v) {
			return fmt.Errorf("db: invalid scope id %q", v)
		}
	}
	if s.Role != "" && !roleRe.MatchString(s.Role) {
		return fmt.Errorf("db: invalid role %q", s.Role)
	}
	tx, err := b.Begin(ctx)
	if err != nil {
		return fmt.Errorf("db: begin: %w", err)
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback(ctx)
			panic(p)
		}
		if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()
	if s.Role != "" {
		// Role names cannot be bound; roleRe allows only galla_<letters>.
		if _, err = tx.Exec(ctx, "SET LOCAL ROLE "+s.Role); err != nil {
			return fmt.Errorf("db: set role: %w", err)
		}
	}
	all := "off"
	if s.AllShops {
		all = "on"
	}
	if _, err = tx.Exec(ctx,
		"SELECT set_config('app.shop_id', $1, true), set_config('app.user_id', $2, true), set_config('app.all_shops', $3, true)",
		s.ShopID, s.UserID, all); err != nil {
		return fmt.Errorf("db: set scope: %w", err)
	}
	if err = fn(tx); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("db: commit: %w", err)
	}
	return nil
}

// Migration is one embedded schema file.
type Migration struct {
	Version string // file name without .sql, e.g. 0001_init
	SQL     string
}

// Migrations returns the embedded files in version order.
func Migrations() ([]Migration, error) {
	entries, err := fs.ReadDir(migrationFS, "migrations")
	if err != nil {
		return nil, err
	}
	var out []Migration
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		raw, err := migrationFS.ReadFile("migrations/" + e.Name())
		if err != nil {
			return nil, err
		}
		out = append(out, Migration{Version: strings.TrimSuffix(e.Name(), ".sql"), SQL: string(raw)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out, nil
}

// migrateLock is the advisory lock key, so two migrate Jobs never run at once.
const migrateLock = 7_105_151 // "galla" on a phone keypad, roughly

// Migrate applies every embedded migration not yet recorded in schema_migrations. Each file runs
// in its own transaction (all or nothing). It returns the versions it applied; a second run
// applies none. Run it as the database owner (galla_migrator), never as a service role.
func Migrate(ctx context.Context, b Beginner) ([]string, error) {
	ms, err := Migrations()
	if err != nil {
		return nil, err
	}
	var applied []string
	for _, m := range ms {
		done, err := applyOne(ctx, b, m)
		if err != nil {
			return applied, fmt.Errorf("db: migration %s: %w", m.Version, err)
		}
		if done {
			applied = append(applied, m.Version)
		}
	}
	return applied, nil
}

func applyOne(ctx context.Context, b Beginner, m Migration) (applied bool, err error) {
	tx, err := b.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", migrateLock); err != nil {
		return false, err
	}
	if _, err = tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return false, err
	}
	var exists bool
	if err = tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)", m.Version).Scan(&exists); err != nil {
		return false, err
	}
	if exists {
		return false, tx.Commit(ctx)
	}
	// No bind arguments: pgx uses the simple protocol, which runs a multi-statement file.
	if _, err = tx.Exec(ctx, m.SQL); err != nil {
		return false, err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO schema_migrations (version) VALUES ($1)", m.Version); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}
