//go:build integration

package postgres_test

import (
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/postgres"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/system"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/pgtest"
)

// TestTheImportQueueRecordsAnAttributedRequest: cmd/mcp's one write path (ADR 0007). The
// requester over the import queue on a read-write pool stores the attribution, a replay of the
// key answers the same snapshot, the snapshot repository reads the attribution back, and the same
// queue over a READ ONLY pool refuses the write (25006).
func TestTheImportQueueRecordsAnAttributedRequest(t *testing.T) {
	url := pgtest.URL(t)
	rw, err := postgres.NewPool(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer rw.Close()
	requests, err := usecases.NewSnapshotRequester(postgres.NewImportQueue(rw), system.Clock{}, system.IDs{})
	if err != nil {
		t.Fatal(err)
	}
	by := snapshot.Initiator{Name: "agent:ops-agent", Via: snapshot.ViaMCP}
	v, replayed, err := requests.RequestImportInitiatedBy(ctx, "refresh-1", by)
	if err != nil || replayed || v.Status != "pending" || v.InitiatedBy == nil || *v.InitiatedBy != by {
		t.Fatalf("request = %+v %v %v", v, replayed, err)
	}
	again, replayed, err := requests.RequestImportInitiatedBy(ctx, "refresh-1", snapshot.Initiator{Name: "someone-else", Via: snapshot.ViaMCP})
	if err != nil || !replayed || again.ID != v.ID || *again.InitiatedBy != by {
		t.Fatalf("replay = %+v %v %v", again, replayed, err)
	}
	joined, replayed, err := requests.RequestImport(ctx, "")
	if err != nil || replayed || joined.ID != v.ID {
		t.Fatalf("a request while one is pending joins it: %+v %v %v", joined, replayed, err)
	}
	stored, err := postgres.NewSnapshots(rw).Get(ctx, v.ID)
	if err != nil || stored.InitiatedBy() != by || stored.IdempotencyKey() != "refresh-1" {
		t.Fatalf("stored = %+v %v", stored, err)
	}

	ro, err := postgres.NewReadOnlyPool(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer closeWithin(t, ro.Close)
	next, _ := snapshot.RequestBy("ro-queue-1", t0, "", by)
	if err := postgres.NewImportQueue(ro).Enqueue(ctx, next); !readOnlyViolation(err) {
		t.Fatalf("an import queue over the read-only pool wrote: %v", err)
	}
}
