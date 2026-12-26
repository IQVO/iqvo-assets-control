// Package postgres is the PostgreSQL outbound adapter (ADR 0003): a pgx v5 pool, the embedded
// golang-migrate migrations, the snapshot repository with its FOR UPDATE SKIP LOCKED import
// queue, the one-transaction fleet model writer, the model reader and the pushed bundle store.
package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/exaring/otelpgx"
	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5" // the pgx5:// driver
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/pgtrace"
	"github.com/IQVO/iqvo-assets-control/migrations"
)

// Environment variables naming the database. DDL needs a direct (session) connection, so the
// migrations read MIGRATIONS_DATABASE_URL and fall back to DATABASE_URL (which may go through
// PgBouncer in transaction pooling mode).
const (
	EnvDatabaseURL           = "DATABASE_URL"
	EnvMigrationsDatabaseURL = "MIGRATIONS_DATABASE_URL"
)

// MaxConns is this adapter's per-process connection ceiling.
const MaxConns = 10

// MigrationsURL returns MIGRATIONS_DATABASE_URL when set, else DATABASE_URL.
func MigrationsURL(getenv func(string) string) string {
	if url := getenv(EnvMigrationsDatabaseURL); url != "" {
		return url
	}
	return getenv(EnvDatabaseURL)
}

// RunMigrations applies every pending embedded migration; running it again is a no-op.
func RunMigrations(databaseURL string) error {
	src, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return fmt.Errorf("open embedded migrations: %w", err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", src, pgx5URL(databaseURL))
	if err != nil {
		return fmt.Errorf("open migrations database: %w", err)
	}
	defer func() { _, _ = m.Close() }()
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}

// pgx5URL rewrites a postgres:// URL to the pgx5:// scheme of the golang-migrate pgx driver.
func pgx5URL(url string) string {
	for _, prefix := range []string{"postgres://", "postgresql://"} {
		if len(url) > len(prefix) && url[:len(prefix)] == prefix {
			return "pgx5://" + url[len(prefix):]
		}
	}
	return url
}

// NewPool opens a connection pool. Statements run in exec mode (no named prepared statements),
// which PgBouncer's transaction pooling requires. The pool is traced by otelpgx (statement text,
// never bound argument values) and reports its statistics on the global MeterProvider.
func NewPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = MaxConns
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	cfg.ConnConfig.Tracer = pgtrace.New()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := otelpgx.RecordStats(pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres: record pool stats: %w", err)
	}
	return pool, nil
}
