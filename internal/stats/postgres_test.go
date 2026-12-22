package stats

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresStatistics(t *testing.T) {
	dsn := os.Getenv("PALETICA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("PALETICA_TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("paletica_stats_test_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(context.Background(), "DROP SCHEMA "+quoted+" CASCADE")
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	database, err := Open(ctx, parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if err = database.Check(ctx); !errors.Is(err, ErrNotMigrated) {
		t.Fatalf("before migration: %v", err)
	}
	if err = database.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err = database.Migrate(ctx); err != nil {
		t.Fatal("migration must be idempotent", err)
	}
	if err = database.Check(ctx); err != nil {
		t.Fatal(err)
	}
	b, err := Decode(strings.NewReader(example(t)))
	if err != nil {
		t.Fatal(err)
	}
	count := func(want int) {
		t.Helper()
		var n int
		if err := database.pool.QueryRow(ctx, `SELECT count(*) FROM events`).Scan(&n); err != nil || n != want {
			t.Fatalf("events=%d want=%d err=%v", n, want, err)
		}
	}
	if err = database.Insert(ctx, b); err != nil {
		t.Fatal(err)
	}
	count(5)
	var score string
	var stars int
	if err = database.pool.QueryRow(ctx, `SELECT score::text,stars FROM events WHERE type='level_check'`).Scan(&score, &stars); err != nil || score != "98.41" || stars != 2 {
		t.Fatalf("numeric result: %q %d %v", score, stars, err)
	}
	var wg sync.WaitGroup
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := database.Insert(ctx, b); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	count(5)
	bad := b
	bad.Events = append([]Event(nil), b.Events[:2]...)
	bad.Events[0].ID = "11111111-1111-4111-8111-111111111111"
	bad.Events[1].ID = "invalid-uuid"
	if err = database.Insert(ctx, bad); err == nil {
		t.Fatal("database accepted invalid insert")
	}
	count(5)
	var rawIPColumns int
	if err = database.pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns WHERE table_schema=$1 AND table_name='events' AND column_name ILIKE '%ip%address%'`, schema).Scan(&rawIPColumns); err != nil || rawIPColumns != 0 {
		t.Fatal("unexpected address storage", err)
	}
	if err = database.Delete(ctx, "unknown-player"); err != nil {
		t.Fatal(err)
	}
	count(5)
	if err = database.Delete(ctx, b.PlayerID); err != nil {
		t.Fatal(err)
	}
	count(0)
	if err = database.Delete(ctx, b.PlayerID); err != nil {
		t.Fatal(err)
	}
	b.PlayerID = strings.Repeat("a", 64)
	if err = database.Insert(ctx, b); err != nil {
		t.Fatal("Android hash/reset", err)
	}
	count(5)
	if err = database.Delete(ctx, b.PlayerID); err != nil {
		t.Fatal(err)
	}
	count(0)
	// The base writer also works after an additive future migration.
	if _, err = database.pool.Exec(ctx, `ALTER TABLE events ADD COLUMN future_optional text`); err != nil {
		t.Fatal(err)
	}
	if err = database.Insert(ctx, b); err != nil {
		t.Fatal("additive schema compatibility", err)
	}
	count(5)
}
