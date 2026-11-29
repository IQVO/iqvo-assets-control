package usecases

import (
	"context"
	"errors"

	"github.com/IQVO/iqvo-assets-control/internal/application/ports"
	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

// SnapshotRequester queues imports: the ONE use case behind POST /v1/snapshots and the MCP tool
// request_snapshot_refresh (ADR 0007). It holds the import queue, a clock and an id source only, so
// cmd/mcp can wire it without the importer (fetcher, registry, bundle store).
type SnapshotRequester struct {
	queue ports.ImportQueue
	clock ports.Clock
	ids   ports.IDs
}

// NewSnapshotRequester builds the requester.
func NewSnapshotRequester(queue ports.ImportQueue, clock ports.Clock, ids ports.IDs) (*SnapshotRequester, error) {
	if queue == nil || clock == nil || ids == nil {
		return nil, errors.New("usecases: the snapshot requester needs the import queue, a clock and an id source")
	}
	return &SnapshotRequester{queue: queue, clock: clock, ids: ids}, nil
}

// RequestImport queues an unattributed import (REST, the schedule).
func (r *SnapshotRequester) RequestImport(ctx context.Context, idempotencyKey string) (SnapshotView, bool, error) {
	return r.RequestImportInitiatedBy(ctx, idempotencyKey, snapshot.Initiator{})
}

// RequestImportInitiatedBy queues an import attributed to by. With a key already used, it answers
// that snapshot (replayed); while an import is pending or running it answers that one instead of
// queueing another (so the attribution of a request that joined a running import is not recorded).
func (r *SnapshotRequester) RequestImportInitiatedBy(ctx context.Context, idempotencyKey string, by snapshot.Initiator) (SnapshotView, bool, error) {
	if idempotencyKey != "" {
		found, err := r.queue.FindByIdempotencyKey(ctx, idempotencyKey)
		if err != nil {
			return SnapshotView{}, false, err
		}
		if found != nil {
			return ViewOf(found), true, nil
		}
	}
	active, err := r.queue.Active(ctx)
	if err != nil {
		return SnapshotView{}, false, err
	}
	if active != nil {
		return ViewOf(active), false, nil
	}
	snap, err := snapshot.RequestBy(r.ids.NewID(), r.clock.Now(), idempotencyKey, by)
	if err != nil {
		return SnapshotView{}, false, err
	}
	if err := r.queue.Enqueue(ctx, snap); err != nil {
		return SnapshotView{}, false, err
	}
	return ViewOf(snap), false, nil
}
