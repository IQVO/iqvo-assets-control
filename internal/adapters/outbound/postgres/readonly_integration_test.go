//go:build integration

package postgres_test

import (
	"errors"
	"testing"
	"time"

	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/memory"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/postgres"
	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/fakegithub"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/pgtest"
)

// readOnlyViolation tells SQLSTATE 25006 (read_only_sql_transaction) without importing the driver.
func readOnlyViolation(err error) bool {
	var coded interface{ SQLState() string }
	return errors.As(err, &coded) && coded.SQLState() == "25006"
}

// TestAReadOnlyPoolReadsAndRefusesEveryWrite: cmd/mcp's pool answers every read of a completed
// import, and every write path of the repository over it (autocommit statements and the
// transactions it begins) fails with 25006 and changes nothing.
func TestAReadOnlyPoolReadsAndRefusesEveryWrite(t *testing.T) {
	url := pgtest.URL(t)
	rw, err := postgres.NewPool(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer rw.Close()
	fake := fakegithub.New(fakegithub.Dir())
	defer fake.Close()
	id := importOnce(t, service(t, postgres.NewSnapshots(rw), &memory.Bundles{}, fake))

	ro, err := postgres.NewReadOnlyPool(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer closeWithin(t, ro.Close)
	repo := postgres.NewSnapshots(ro)
	latest, err := repo.LatestCompleted(ctx)
	if err != nil || latest == nil || latest.ID() != id {
		t.Fatalf("latest = %v %v", latest, err)
	}
	if all, err := repo.List(ctx); err != nil || len(all) != 1 {
		t.Fatalf("list = %v %v", all, err)
	}
	if m, err := repo.Load(ctx, id); err != nil || len(m.Systems) == 0 {
		t.Fatalf("load = %v", err)
	}

	pending, err := snapshot.Request("ro-1", t0, "")
	if err != nil {
		t.Fatal(err)
	}
	checks := map[string]error{
		"Enqueue (autocommit)": repo.Enqueue(ctx, pending),
		"SaveFailed":           repo.SaveFailed(ctx, latest),
	}
	_, checks["ClaimNext (transaction)"] = repo.ClaimNext(ctx, func(*snapshot.Snapshot) error { return nil })
	_, checks["Prune"] = repo.Prune(ctx, 1)
	_, checks["raw Exec"] = postgres.DBFor(ro).Exec(ctx, `DELETE FROM snapshots`)
	for name, err := range checks {
		if !readOnlyViolation(err) {
			t.Errorf("%s through the read-only pool = %v, want SQLSTATE 25006", name, err)
		}
	}
	if all, _ := postgres.NewSnapshots(rw).List(ctx); len(all) != 1 {
		t.Fatalf("the read-only pool changed the snapshots: %d", len(all))
	}
	if stat := ro.Stat(); stat.AcquiredConns() != 0 {
		t.Fatalf("a read-only statement leaked a connection: %d acquired", stat.AcquiredConns())
	}
}

// TestOnlyTheReadOnlyPoolIsReadOnly: SHOW transaction_read_only is on through the read-only view and
// off through a plain pool (cmd/api's), so a registry mix-up cannot make the writer read-only.
func TestOnlyTheReadOnlyPoolIsReadOnly(t *testing.T) {
	url := pgtest.URL(t)
	ro, err := postgres.NewReadOnlyPool(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer closeWithin(t, ro.Close)
	rw, err := postgres.NewPool(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer rw.Close()
	for pool, want := range map[string]string{"read-only": "on", "plain": "off"} {
		p := rw
		if pool == "read-only" {
			p = ro
		}
		var got string
		if err := postgres.DBFor(p).QueryRow(ctx, `SHOW transaction_read_only`).Scan(&got); err != nil || got != want {
			t.Errorf("%s pool: transaction_read_only = %q (%v), want %s", pool, got, err, want)
		}
	}
	// many reads and failed writes in a row never exhaust the pool
	for i := range 3 * postgres.MaxConns {
		rows, err := postgres.DBFor(ro).Query(ctx, `SELECT id FROM snapshots`)
		if err != nil {
			t.Fatalf("read %d: %v", i, err)
		}
		rows.Close()
		rows.Close() // twice: the transaction ends once
		if _, err := postgres.DBFor(ro).Exec(ctx, `INSERT INTO snapshots (id, status, requested_at) VALUES ('x', 'pending', now())`); !readOnlyViolation(err) {
			t.Fatalf("write %d = %v", i, err)
		}
		bad, err := postgres.DBFor(ro).Query(ctx, `SELECT nope FROM snapshots`)
		if err == nil { // pgx reports a statement error on the rows
			bad.Close()
			err = bad.Err()
		}
		if err == nil {
			t.Fatal("a failing query must fail")
		}
	}
	if stat := ro.Stat(); stat.AcquiredConns() != 0 {
		t.Fatalf("leaked %d connections", stat.AcquiredConns())
	}
}

// closeWithin closes a pool, failing the test (instead of hanging it) when a leaked connection
// blocks the close.
func closeWithin(t *testing.T, closeFn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { closeFn(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Error("the pool did not close within 5s: a connection leaked")
	}
}
