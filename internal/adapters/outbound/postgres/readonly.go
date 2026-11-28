package postgres

import (
	"context"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// dbtx is what the repositories run their statements on: a pool, or the read-only view of a pool
// NewReadOnlyPool opened.
type dbtx interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Begin(ctx context.Context) (pgx.Tx, error)
}

// readOnlyPools holds every pool NewReadOnlyPool opened. A registry, not a wrapper type: every
// repository constructor keeps taking the *pgxpool.Pool.
var readOnlyPools sync.Map

// NewReadOnlyPool opens a pool whose every statement runs in a READ ONLY transaction (cmd/mcp's
// pool). Read-only is enforced here, in code, not by a DSN option: PgBouncer's transaction pooling
// can refuse a default_transaction_read_only startup parameter, and a session SET may land on
// another server connection. A write through a repository over this pool fails with SQLSTATE 25006.
func NewReadOnlyPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	pool, err := NewPool(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	readOnlyPools.Store(pool, struct{}{})
	return pool, nil
}

// dbFor is the pool, or its read-only view when NewReadOnlyPool opened it.
func dbFor(pool *pgxpool.Pool) dbtx {
	if _, ok := readOnlyPools.Load(pool); ok {
		return readOnly{pool: pool}
	}
	return pool
}

// readOnly runs every statement in its own READ ONLY transaction, rolled back when the statement's
// result is consumed (a read-only transaction has nothing to commit).
type readOnly struct{ pool *pgxpool.Pool }

var readOnlyTx = pgx.TxOptions{IsoLevel: pgx.ReadCommitted, AccessMode: pgx.ReadOnly}

func (r readOnly) Begin(ctx context.Context) (pgx.Tx, error) { return r.pool.BeginTx(ctx, readOnlyTx) }

func (r readOnly) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	tx, err := r.Begin(ctx)
	if err != nil {
		return pgconn.CommandTag{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	return tx.Exec(ctx, sql, args...)
}

func (r readOnly) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	tx, err := r.Begin(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		_ = tx.Rollback(ctx)
		return nil, err
	}
	return &readOnlyRows{Rows: rows, tx: tx, ctx: ctx}, nil
}

func (r readOnly) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	tx, err := r.Begin(ctx)
	if err != nil {
		return errRow{err: err}
	}
	return readOnlyRow{row: tx.QueryRow(ctx, sql, args...), tx: tx, ctx: ctx}
}

// readOnlyRows ends its transaction when the rows are closed (once, however often Close is called).
type readOnlyRows struct {
	pgx.Rows
	tx   pgx.Tx
	ctx  context.Context // the statement's context: Close ends its transaction with it
	once sync.Once
}

func (r *readOnlyRows) Close() {
	r.Rows.Close()
	r.once.Do(func() { _ = r.tx.Rollback(r.ctx) })
}

// readOnlyRow ends its transaction once scanned.
type readOnlyRow struct {
	row pgx.Row
	tx  pgx.Tx
	ctx context.Context // the statement's context: Scan ends its transaction with it
}

func (r readOnlyRow) Scan(dest ...any) error {
	err := r.row.Scan(dest...)
	_ = r.tx.Rollback(r.ctx)
	return err
}

// errRow is a row whose statement never ran.
type errRow struct{ err error }

func (r errRow) Scan(...any) error { return r.err }
