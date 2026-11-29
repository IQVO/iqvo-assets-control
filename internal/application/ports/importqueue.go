package ports

import (
	"context"

	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

// ImportQueue is the write half of the import queue a snapshot request needs, and nothing else: the
// whole port the MCP server's one write (request_snapshot_refresh, ADR 0007) is wired with.
// SnapshotRepository holds the same three methods, so cmd/api's repository is an ImportQueue too.
type ImportQueue interface {
	// FindByIdempotencyKey returns the snapshot requested with key, or nil.
	FindByIdempotencyKey(ctx context.Context, key string) (*snapshot.Snapshot, error)
	// Active returns the oldest pending or importing snapshot, or nil.
	Active(ctx context.Context) (*snapshot.Snapshot, error)
	// Enqueue stores a new pending snapshot.
	Enqueue(ctx context.Context, s *snapshot.Snapshot) error
}
