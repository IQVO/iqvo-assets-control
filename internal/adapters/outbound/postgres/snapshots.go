package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

// Snapshots implements ports.SnapshotRepository and ports.LandscapeReader.
type Snapshots struct{ db dbtx }

// NewSnapshots builds the repository.
func NewSnapshots(pool *pgxpool.Pool) *Snapshots { return &Snapshots{db: dbFor(pool)} }

const snapshotCols = `id, status, requested_at, started_at, completed_at, failure_reason, stats, COALESCE(idempotency_key, '')`

type rowScanner interface{ Scan(dest ...any) error }

func scanState(row rowScanner) (snapshot.State, error) {
	var st snapshot.State
	var status string
	var started, completed *time.Time
	var stats []byte
	if err := row.Scan(&st.ID, &status, &st.RequestedAt, &started, &completed, &st.FailureReason, &stats, &st.IdempotencyKey); err != nil {
		return st, err
	}
	st.Status = snapshot.Status(status)
	st.RequestedAt = st.RequestedAt.UTC()
	if started != nil {
		st.StartedAt = started.UTC()
	}
	if completed != nil {
		st.CompletedAt = completed.UTC()
	}
	if stats != nil {
		st.Stats = &snapshot.Stats{}
		if err := json.Unmarshal(stats, st.Stats); err != nil {
			return st, err
		}
	}
	return st, nil
}

func nullTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func nullString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// one returns the single snapshot of a query (with its sources), or nil.
func (r *Snapshots) one(ctx context.Context, sql string, args ...any) (*snapshot.Snapshot, error) {
	st, err := scanState(r.db.QueryRow(ctx, sql, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	all, err := r.withSources(ctx, []snapshot.State{st})
	if err != nil {
		return nil, err
	}
	return all[0], nil
}

// many returns the snapshots of a query (with their sources), in query order.
func (r *Snapshots) many(ctx context.Context, sql string, args ...any) ([]*snapshot.Snapshot, error) {
	rows, err := r.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	var states []snapshot.State
	for rows.Next() {
		st, err := scanState(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		states = append(states, st)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return r.withSources(ctx, states)
}

func (r *Snapshots) withSources(ctx context.Context, states []snapshot.State) ([]*snapshot.Snapshot, error) {
	ids := make([]string, len(states))
	for i, st := range states {
		ids[i] = st.ID
	}
	rows, err := r.db.Query(ctx, `SELECT snapshot_id, kind, repository, ref, commit_sha, path, version
		FROM snapshot_sources WHERE snapshot_id = ANY($1) ORDER BY snapshot_id, ordinal`, ids)
	if err != nil {
		return nil, err
	}
	sources := map[string][]snapshot.Source{}
	for rows.Next() {
		var id string
		var s snapshot.Source
		if err := rows.Scan(&id, &s.Kind, &s.Repository, &s.Ref, &s.Commit, &s.Path, &s.Version); err != nil {
			rows.Close()
			return nil, err
		}
		sources[id] = append(sources[id], s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]*snapshot.Snapshot, len(states))
	for i, st := range states {
		st.Sources = sources[st.ID]
		out[i] = snapshot.Rehydrate(st)
	}
	return out, nil
}

// Enqueue stores a pending snapshot.
func (r *Snapshots) Enqueue(ctx context.Context, s *snapshot.Snapshot) error {
	st := s.State()
	_, err := r.db.Exec(ctx, `INSERT INTO snapshots (id, status, requested_at, idempotency_key) VALUES ($1, $2, $3, $4)`,
		st.ID, string(st.Status), st.RequestedAt, nullString(st.IdempotencyKey))
	return err
}

// FindByIdempotencyKey returns the snapshot requested with key, or nil.
func (r *Snapshots) FindByIdempotencyKey(ctx context.Context, key string) (*snapshot.Snapshot, error) {
	return r.one(ctx, `SELECT `+snapshotCols+` FROM snapshots WHERE idempotency_key = $1`, key)
}

// Active returns the oldest pending or importing snapshot, or nil.
func (r *Snapshots) Active(ctx context.Context) (*snapshot.Snapshot, error) {
	return r.one(ctx, `SELECT `+snapshotCols+` FROM snapshots WHERE status IN ('pending', 'importing')
		ORDER BY requested_at, seq LIMIT 1`)
}

// ClaimNext locks the oldest pending snapshot with FOR UPDATE SKIP LOCKED (so concurrent
// replicas never claim the same one), applies start and persists it.
func (r *Snapshots) ClaimNext(ctx context.Context, start func(*snapshot.Snapshot) error) (*snapshot.Snapshot, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	st, err := scanState(tx.QueryRow(ctx, `SELECT `+snapshotCols+` FROM snapshots WHERE status = 'pending'
		ORDER BY requested_at, seq LIMIT 1 FOR UPDATE SKIP LOCKED`))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s := snapshot.Rehydrate(st)
	if err := start(s); err != nil {
		return nil, err
	}
	next := s.State()
	if _, err := tx.Exec(ctx, `UPDATE snapshots SET status = $2, started_at = $3 WHERE id = $1`,
		next.ID, string(next.Status), nullTime(next.StartedAt)); err != nil {
		return nil, err
	}
	return s, tx.Commit(ctx)
}

// SaveFailed persists a failed snapshot.
func (r *Snapshots) SaveFailed(ctx context.Context, s *snapshot.Snapshot) error {
	st := s.State()
	tag, err := r.db.Exec(ctx, `UPDATE snapshots SET status = $2, completed_at = $3, failure_reason = $4
		WHERE id = $1 AND status IN ('pending', 'importing')`, st.ID, string(st.Status), nullTime(st.CompletedAt), st.FailureReason)
	if err == nil && tag.RowsAffected() != 1 {
		err = fmt.Errorf("snapshot %s is not pending or importing", st.ID)
	}
	return err
}

// Get returns the snapshot with id, or nil.
func (r *Snapshots) Get(ctx context.Context, id string) (*snapshot.Snapshot, error) {
	return r.one(ctx, `SELECT `+snapshotCols+` FROM snapshots WHERE id = $1`, id)
}

// List returns every retained snapshot, newest request first.
func (r *Snapshots) List(ctx context.Context) ([]*snapshot.Snapshot, error) {
	return r.many(ctx, `SELECT `+snapshotCols+` FROM snapshots ORDER BY requested_at DESC, seq DESC`)
}

// LatestCompleted returns the newest completed snapshot, or nil.
func (r *Snapshots) LatestCompleted(ctx context.Context) (*snapshot.Snapshot, error) {
	return r.one(ctx, `SELECT `+snapshotCols+` FROM snapshots WHERE status = 'completed'
		ORDER BY completed_at DESC, seq DESC LIMIT 1`)
}

// PreviousCompleted returns the newest completed snapshot completed before the one with id.
func (r *Snapshots) PreviousCompleted(ctx context.Context, id string) (*snapshot.Snapshot, error) {
	return r.one(ctx, `SELECT `+snapshotCols+` FROM snapshots s WHERE status = 'completed'
		AND (s.completed_at, s.seq) < (SELECT completed_at, seq FROM snapshots WHERE id = $1)
		ORDER BY completed_at DESC, seq DESC LIMIT 1`, id)
}

// StaleImporting returns the importing snapshots started before the instant.
func (r *Snapshots) StaleImporting(ctx context.Context, before time.Time) ([]*snapshot.Snapshot, error) {
	return r.many(ctx, `SELECT `+snapshotCols+` FROM snapshots WHERE status = 'importing' AND started_at < $1
		ORDER BY started_at`, before)
}

// Prune keeps the newest keep completed snapshots and removes older completed and failed ones
// (their fleet models go with them, ON DELETE CASCADE), then the specification documents no
// retained snapshot references (ADR 0008).
func (r *Snapshots) Prune(ctx context.Context, keep int) (int, error) {
	tag, err := r.db.Exec(ctx, `WITH kept AS (
			SELECT id, completed_at FROM snapshots WHERE status = 'completed' ORDER BY completed_at DESC, seq DESC LIMIT $1
		), oldest AS (SELECT min(completed_at) AS t, count(*) AS n FROM kept)
		DELETE FROM snapshots s USING oldest
		WHERE oldest.n >= $1 AND s.status IN ('completed', 'failed') AND s.completed_at < oldest.t
		AND s.id NOT IN (SELECT id FROM kept)`, keep)
	if err != nil {
		return 0, err
	}
	if tag.RowsAffected() > 0 { // the dropped snapshots' references went with them (ON DELETE CASCADE)
		if err := r.pruneDocuments(ctx); err != nil {
			return int(tag.RowsAffected()), err
		}
	}
	return int(tag.RowsAffected()), nil
}
