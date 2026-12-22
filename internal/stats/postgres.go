package stats

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

var ErrUnavailable = errors.New("statistics database unavailable")
var ErrNotMigrated = errors.New("statistics database migration required")

type Postgres struct{ pool *pgxpool.Pool }

// Open creates a lazy pool. An outage must not bring down the site or level API.
func Open(ctx context.Context, url string) (*Postgres, error) {
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, errors.New("invalid PALETICA_DATABASE_URL")
	}
	config.MaxConns = 8
	config.MinConns = 0
	config.MaxConnLifetime = 30 * time.Minute
	config.ConnConfig.ConnectTimeout = 5 * time.Second
	config.ConnConfig.RuntimeParams["timezone"] = "UTC"
	config.ConnConfig.RuntimeParams["statement_timeout"] = "10000"
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, ErrUnavailable
	}
	return &Postgres{pool}, nil
}
func (s *Postgres) Close() { s.pool.Close() }
func (s *Postgres) Check(ctx context.Context) error {
	var ready bool
	err := s.pool.QueryRow(ctx, `SELECT to_regclass('events') IS NOT NULL AND to_regclass('paletica_schema_migrations') IS NOT NULL`).Scan(&ready)
	if err != nil {
		return ErrUnavailable
	}
	if !ready {
		return ErrNotMigrated
	}
	var version int
	if err = s.pool.QueryRow(ctx, `SELECT coalesce(max(version),0) FROM paletica_schema_migrations`).Scan(&version); err != nil {
		return ErrUnavailable
	}
	if version < 1 {
		return ErrNotMigrated
	}
	return nil
}

// Migrate applies additive migrations explicitly, serialized within this DB.
func (s *Postgres) Migrate(ctx context.Context) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ErrUnavailable
	}
	defer tx.Rollback(context.Background())
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7061666574696361)`); err != nil {
		return ErrUnavailable
	}
	if _, err = tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS paletica_schema_migrations(version integer PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return ErrUnavailable
	}
	entries, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		version, err := strconv.Atoi(strings.SplitN(entry.Name(), "_", 2)[0])
		if err != nil {
			return errors.New("invalid embedded migration")
		}
		var exists bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM paletica_schema_migrations WHERE version=$1)`, version).Scan(&exists); err != nil {
			return ErrUnavailable
		}
		if exists {
			continue
		}
		sql, err := migrationFiles.ReadFile("migrations/" + entry.Name())
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, string(sql)); err != nil {
			return fmt.Errorf("statistics migration %d failed; check role permissions and existing tables", version)
		}
		if _, err = tx.Exec(ctx, `INSERT INTO paletica_schema_migrations(version) VALUES($1)`, version); err != nil {
			return ErrUnavailable
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return ErrUnavailable
	}
	return nil
}
func (s *Postgres) Insert(ctx context.Context, b Batch) error {
	if len(b.Events) == 0 {
		return nil
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ErrUnavailable
	}
	defer tx.Rollback(context.Background())
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 1))`, b.PlayerID); err != nil {
		return ErrUnavailable
	}
	var queries pgx.Batch
	for _, e := range b.Events {
		queries.Queue(`INSERT INTO events(id,player_id,type,at,sent_at,platform,app_version,level,level_id,part_id,parts,replay,score,stars,seconds,stage,code,message)
   VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18) ON CONFLICT(id) DO NOTHING`,
			e.ID, b.PlayerID, e.Type, e.At, b.SentAt, b.Platform, b.AppVersion, e.Level, e.LevelID, e.PartID, e.Parts, e.Replay, e.Score, e.Stars, e.Seconds, e.Stage, e.Code, e.Message)
	}
	results := tx.SendBatch(ctx, &queries)
	for range b.Events {
		if _, err = results.Exec(); err != nil {
			results.Close()
			return ErrUnavailable
		}
	}
	if err = results.Close(); err != nil {
		return ErrUnavailable
	}
	if err = tx.Commit(ctx); err != nil {
		return ErrUnavailable
	}
	return nil
}
func (s *Postgres) Delete(ctx context.Context, player string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ErrUnavailable
	}
	defer tx.Rollback(context.Background())
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 1))`, player); err != nil {
		return ErrUnavailable
	}
	if _, err = tx.Exec(ctx, `DELETE FROM events WHERE player_id=$1`, player); err != nil {
		return ErrUnavailable
	}
	if err = tx.Commit(ctx); err != nil {
		return ErrUnavailable
	}
	return nil
}
