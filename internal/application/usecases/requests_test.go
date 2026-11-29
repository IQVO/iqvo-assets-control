package usecases_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

// queue is an import queue whose every method can fail.
type queue struct {
	stored                  []*snapshot.Snapshot
	findErr, activeErr, err error
}

func (q *queue) FindByIdempotencyKey(_ context.Context, key string) (*snapshot.Snapshot, error) {
	for _, s := range q.stored {
		if s.IdempotencyKey() == key {
			return s, q.findErr
		}
	}
	return nil, q.findErr
}

func (q *queue) Active(context.Context) (*snapshot.Snapshot, error) {
	for _, s := range q.stored {
		if s.Status() == snapshot.Pending {
			return s, q.activeErr
		}
	}
	return nil, q.activeErr
}

func (q *queue) Enqueue(_ context.Context, s *snapshot.Snapshot) error {
	if q.err == nil {
		q.stored = append(q.stored, s)
	}
	return q.err
}

type fixedIDs string

func (f fixedIDs) NewID() string { return string(f) }

func TestNewSnapshotRequesterNeedsItsPorts(t *testing.T) {
	c := &clock{now: time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)}
	if _, err := usecases.NewSnapshotRequester(nil, c, fixedIDs("x")); err == nil {
		t.Fatal("built without a queue")
	}
	if _, err := usecases.NewSnapshotRequester(&queue{}, nil, fixedIDs("x")); err == nil {
		t.Fatal("built without a clock")
	}
	if _, err := usecases.NewSnapshotRequester(&queue{}, c, nil); err == nil {
		t.Fatal("built without an id source")
	}
}

func TestRequestImportInitiatedBy(t *testing.T) {
	q := &queue{}
	r, err := usecases.NewSnapshotRequester(q, &clock{now: time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)}, fixedIDs("s1"))
	if err != nil {
		t.Fatal(err)
	}
	by := snapshot.Initiator{Name: "agent:ops-agent", Via: snapshot.ViaMCP}
	v, replayed, err := r.RequestImportInitiatedBy(ctx, "k1", by)
	same(t, "queued", []any{err, replayed, v.ID, v.Status, *v.InitiatedBy, len(q.stored)}, []any{nil, false, "s1", "pending", by, 1})
	v, replayed, err = r.RequestImportInitiatedBy(ctx, "k1", snapshot.Initiator{Name: "other"})
	same(t, "replayed", []any{err, replayed, v.ID, *v.InitiatedBy, len(q.stored)}, []any{nil, true, "s1", by, 1})
	v, replayed, err = r.RequestImport(ctx, "")
	same(t, "joins the pending one", []any{err, replayed, v.ID, len(q.stored)}, []any{nil, false, "s1", 1})

	plain := &queue{}
	pr, _ := usecases.NewSnapshotRequester(plain, &clock{now: time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)}, fixedIDs("p1"))
	v, _, err = pr.RequestImport(ctx, "")
	same(t, "unattributed", []any{err, v.InitiatedBy == nil, plain.stored[0].InitiatedBy().IsZero()}, []any{nil, true, true})
}

func TestRequestImportFailures(t *testing.T) {
	boom := errors.New("boom")
	now := &clock{now: time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)}
	for name, c := range map[string]struct {
		q   *queue
		ids fixedIDs
		key string
	}{
		"find":    {&queue{findErr: boom}, "s", "k"},
		"active":  {&queue{activeErr: boom}, "s", ""},
		"enqueue": {&queue{err: boom}, "s", ""},
		"no id":   {&queue{}, " ", ""},
	} {
		r, _ := usecases.NewSnapshotRequester(c.q, now, c.ids)
		if _, _, err := r.RequestImportInitiatedBy(ctx, c.key, snapshot.Initiator{}); err == nil {
			t.Fatalf("%s: no error", name)
		}
	}
}
