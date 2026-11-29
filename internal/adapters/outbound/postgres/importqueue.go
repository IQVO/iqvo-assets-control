package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

// ImportQueue implements ports.ImportQueue: the write half of the import queue and nothing more
// (find a request by its idempotency key, the active import, enqueue a request). It is cmd/mcp's ONE
// write path (ADR 0007), on a read-write pool that nothing else in that binary uses; every other
// statement of cmd/mcp runs on the READ ONLY pool.
type ImportQueue struct{ snaps *Snapshots }

// NewImportQueue builds the import queue over a read-write pool.
func NewImportQueue(pool *pgxpool.Pool) *ImportQueue {
	return &ImportQueue{snaps: &Snapshots{db: dbFor(pool)}}
}

// FindByIdempotencyKey returns the snapshot requested with key, or nil.
func (q *ImportQueue) FindByIdempotencyKey(ctx context.Context, key string) (*snapshot.Snapshot, error) {
	return q.snaps.FindByIdempotencyKey(ctx, key)
}

// Active returns the oldest pending or importing snapshot, or nil.
func (q *ImportQueue) Active(ctx context.Context) (*snapshot.Snapshot, error) {
	return q.snaps.Active(ctx)
}

// Enqueue stores a pending snapshot with its attribution.
func (q *ImportQueue) Enqueue(ctx context.Context, s *snapshot.Snapshot) error {
	return enqueue(ctx, q.snaps.db, s)
}

// enqueue is the one INSERT of a requested snapshot (both repositories run it).
func enqueue(ctx context.Context, db dbtx, s *snapshot.Snapshot) error {
	st := s.State()
	_, err := db.Exec(ctx, `INSERT INTO snapshots (id, status, requested_at, idempotency_key, initiated_by, initiated_via)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		st.ID, string(st.Status), st.RequestedAt, nullString(st.IdempotencyKey), st.InitiatedBy.Name, st.InitiatedBy.Via)
	return err
}
