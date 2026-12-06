package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"voice-book-keeper/backend/internal/db"
	"voice-book-keeper/backend/internal/gcs"
	"voice-book-keeper/backend/internal/gemini"
)

func main() {
	if err := run(context.Background(), os.Args[1:], os.Getenv, os.ReadFile, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, lookup func(string) string, readFile func(string) ([]byte, error), out io.Writer) error {
	cmd := "up"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd = args[0]
		args = args[1:]
	}
	switch cmd {
	case "up":
		fs := flag.NewFlagSet("up", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		project := fs.String("cloud-sql-project", "", "Google Cloud project of the workload database users")
		if err := fs.Parse(args); err != nil {
			return err
		}
		cfg, err := DBConfigFromEnv(lookup, readFile)
		if err != nil {
			return err
		}
		pool, err := db.Open(ctx, cfg)
		if err != nil {
			return err
		}
		defer pool.Close()
		applied, err := db.Migrate(ctx, pool)
		if err != nil {
			return err
		}
		if *project != "" {
			if err := grantCloudSQLRoles(ctx, pool, *project); err != nil {
				return err
			}
		}
		if len(applied) == 0 {
			fmt.Fprintln(out, "migrate up: up to date")
		} else {
			fmt.Fprintf(out, "migrate up: applied %s\n", strings.Join(applied, ", "))
		}
		return nil

	case "import-store":
		fs := flag.NewFlagSet("import-store", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		object := fs.String("object", "", "gs://bucket/store.json or local path")
		dryRun := fs.Bool("dry-run", false, "validate and print counts without touching the database")
		if err := fs.Parse(args); err != nil {
			return err
		}
		if strings.TrimSpace(*object) == "" {
			return fmt.Errorf("migrate import-store: --object is required")
		}
		endpoint := strings.TrimSpace(lookup("STORAGE_ENDPOINT"))
		raw, err := ReadStoreBytes(ctx, *object, func(bucket, obj string) (io.ReadCloser, error) {
			c := newGCSClient(bucket, endpoint)
			return c.Open(ctx, obj)
		})
		if err != nil {
			return err
		}
		ms, err := ParseStoreJSON(raw)
		if err != nil {
			return err
		}
		if *dryRun {
			_, counts, err := PrepareImport(ms)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "dry-run: shops=%d users=%d shop_members=%d devices=%d\n",
				counts.Shops, counts.Users, counts.ShopMembers, counts.Devices)
			return nil
		}
		cfg, err := DBConfigFromEnv(lookup, readFile)
		if err != nil {
			return err
		}
		pool, err := db.Open(ctx, cfg)
		if err != nil {
			return err
		}
		defer pool.Close()
		counts, err := ImportStore(ctx, pool, ms)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "import-store: shops=%d users=%d shop_members=%d devices=%d\n",
			counts.Shops, counts.Users, counts.ShopMembers, counts.Devices)
		return nil

	case "demo-reset":
		fs := flag.NewFlagSet("demo-reset", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		shop := fs.String("shop", "", "shop id to reset")
		confirm := fs.String("confirm", "", "must match --shop")
		if err := fs.Parse(args); err != nil {
			return err
		}
		if strings.TrimSpace(*shop) == "" || *confirm != *shop {
			return fmt.Errorf("migrate demo-reset: --shop and matching --confirm are required")
		}
		cfg, err := DBConfigFromEnv(lookup, readFile)
		if err != nil {
			return err
		}
		pool, err := db.Open(ctx, cfg)
		if err != nil {
			return err
		}
		defer pool.Close()
		var cleaner ObjectCleaner
		if bucket := strings.TrimSpace(lookup("DATA_BUCKET")); bucket != "" {
			cleaner = gcsCleaner{Client: newGCSClient(bucket, strings.TrimSpace(lookup("STORAGE_ENDPOINT")))}
		}
		counts, err := DemoReset(ctx, pool, cleaner, *shop, *confirm)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "demo-reset: shop=%s db_rows=%d objects=%d\n", *shop, counts.DBRows, counts.Objects)
		return nil

	default:
		return fmt.Errorf("migrate: unknown command %q (want up, import-store, or demo-reset)", cmd)
	}
}

func newGCSClient(bucket, endpoint string) *gcs.Client {
	hc := &http.Client{Timeout: 30 * time.Second}
	var toks gcs.TokenSource
	if endpoint == "" {
		toks = gemini.NewCachedTokenSource(gemini.MetadataTokenSource{HTTP: hc}, time.Now)
	}
	return &gcs.Client{
		Bucket:   bucket,
		Endpoint: endpoint,
		HTTP:     hc,
		Tokens:   toks,
	}
}
