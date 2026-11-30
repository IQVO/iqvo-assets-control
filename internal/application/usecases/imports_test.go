package usecases_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/bundle"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

var ctx = context.Background()

func TestNewRequiresEveryDependency(t *testing.T) {
	w := newWorld()
	if _, err := usecases.New(usecases.DefaultConfig(), usecases.Deps{}); err == nil {
		t.Fatal("missing dependencies accepted")
	}
	cfg := usecases.DefaultConfig()
	cfg.Retention = 0
	if _, err := usecases.New(cfg, usecases.Deps{Snapshots: w.store, Models: w.store, Fetcher: w.fetch, Registry: w.reg,
		Bundles: w.bundles, Decoder: jsonDecoder{}, Clock: w.clock, IDs: &ids{}}); err == nil {
		t.Fatal("retention 0 accepted")
	}
	if d := usecases.DefaultConfig(); d.Retention != 50 || d.StaleAfter != 30*time.Minute || d.RetryBackoff != 15*time.Minute || d.ImportTimeout != 15*time.Minute {
		t.Fatalf("defaults = %+v", d)
	}
}

func TestImportCompletes(t *testing.T) {
	w := newWorld()
	b, err := bundle.New("gamma", "0.1.0", map[string]string{"application.yaml": `{"application":{"kind":"agent"},"subdomain":{"id":"wes"}}`,
		"system-assets.yaml": `{"assets":[]}`}, t0, "")
	same(t, "bundle", err, nil)
	_, _, err = w.bundles.Save(ctx, b)
	same(t, "save", err, nil)
	id := w.imported()
	v, err := w.svc.GetSnapshot(ctx, id)
	same(t, "snapshot", []any{err, v.Status, v.StartedAt != nil, v.CompletedAt != nil, v.FailureReason}, []any{nil, "completed", true, true, ""})
	same(t, "stats", *v.Stats, snapshot.Stats{Domains: 3, Systems: 4, Services: 2, Containers: 2, Messages: 4, Channels: 2, Flows: 1, Entities: 2, Owners: 2, Relationships: 21, Findings: 15})
	kinds := map[string]int{}
	for _, s := range v.Sources {
		kinds[s.Kind]++
	}
	same(t, "sources", kinds, map[string]int{snapshot.SourceEcosystem: 1, snapshot.SourceSystemBundle: 1, snapshot.SourcePinnedContracts: 1,
		snapshot.SourcePushedBundle: 1, snapshot.SourceHelmChart: 3, snapshot.SourcePlatformValues: 1})
	same(t, "ecosystem source", v.Sources[0], snapshot.Source{Kind: snapshot.SourceEcosystem, Repository: "IQVO/ecosystem", Ref: "develop", Commit: "ec0"})
	claimed, err := w.svc.RunNextImport(ctx)
	same(t, "nothing left to claim", []any{claimed, err}, []any{false, nil})
	app, err := w.svc.GetSystem(ctx, "latest", "gamma")
	same(t, "the pushed bundle is imported", []any{err, app.Standard}, []any{nil, landscape.Standard{Level: "bundle", BundleVersion: "0.1.0"}})
}

func TestRequestImportCoalescesAndReplays(t *testing.T) {
	w := newWorld()
	first, again, err := w.svc.RequestImport(ctx, "key-1")
	if err != nil || again || first.Status != "pending" || len(first.Sources) != 0 || first.Sources == nil {
		t.Fatalf("first = %+v %v %v", first, again, err)
	}
	replay, again, _ := w.svc.RequestImport(ctx, "key-1")
	if !again || replay.ID != first.ID {
		t.Fatalf("the same key answers the same snapshot: %+v %v", replay, again)
	}
	other, again, _ := w.svc.RequestImport(ctx, "key-2")
	if again || other.ID != first.ID {
		t.Fatalf("a pending import is answered instead of queueing another: %+v", other)
	}
	all, _ := w.svc.ListSnapshots(ctx)
	if len(all) != 1 {
		t.Fatalf("snapshots = %d", len(all))
	}
}

func TestImportFailures(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*world)
		want  string
	}{
		{"ecosystem", func(w *world) { w.fetch.ecoErr = errors.New("tarball 502") }, "fetch ecosystem: tarball 502"},
		{"repositories", func(w *world) { w.fetch.repoErr = errors.New("rate limited") }, "fetch repositories: rate limited"},
		{"registry", func(w *world) { w.reg.err = errors.New("bad yaml") }, "read application registry: bad yaml"},
		{"write", func(w *world) { w.store.saveErr = errors.New("disk full") }, "disk full"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld()
			tc.setup(w)
			v, _, _ := w.svc.RequestImport(ctx, "")
			claimed, err := w.svc.RunNextImport(ctx)
			if !claimed || err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), v.ID) {
				t.Fatalf("claimed=%v err=%v", claimed, err)
			}
			got, _ := w.svc.GetSnapshot(ctx, v.ID)
			if got.Status != "failed" || !strings.Contains(got.FailureReason, tc.want) || got.Stats != nil || len(got.Sources) != 0 {
				t.Fatalf("snapshot = %+v", got)
			}
		})
	}
}

func TestImportFailureThatCannotBeRecorded(t *testing.T) {
	w := newWorld()
	w.fetch.ecoErr = errors.New("down")
	w.store.failedErr = errors.New("db down too")
	_, _, _ = w.svc.RequestImport(ctx, "")
	_, err := w.svc.RunNextImport(ctx)
	if err == nil || !strings.Contains(err.Error(), "down") || !strings.Contains(err.Error(), "db down too") {
		t.Fatalf("err = %v", err)
	}
}

func TestPushedBundleThatNoLongerDecodes(t *testing.T) {
	w := newWorld()
	b, _ := bundle.New("gamma", "0.1.0", map[string]string{"application.yaml": "{", "system-assets.yaml": "{}"}, t0, "")
	_, _, _ = w.bundles.Save(ctx, b)
	_, _, _ = w.svc.RequestImport(ctx, "")
	if _, err := w.svc.RunNextImport(ctx); err == nil || !strings.Contains(err.Error(), "decode pushed bundle gamma 0.1.0") {
		t.Fatalf("err = %v", err)
	}
}

func TestScheduleImport(t *testing.T) {
	w := newWorld()
	if queued, err := w.svc.ScheduleImport(ctx, 0); err != nil || queued {
		t.Fatalf("interval 0 = only on request, even the first import: %v %v", queued, err)
	}
	queued, err := w.svc.ScheduleImport(ctx, time.Hour)
	if err != nil || !queued {
		t.Fatalf("the first import is due at once: %v %v", queued, err)
	}
	if queued, _ := w.svc.ScheduleImport(ctx, time.Hour); queued {
		t.Fatal("never while one is pending")
	}
	_, _ = w.svc.RunNextImport(ctx)
	if queued, _ := w.svc.ScheduleImport(ctx, time.Hour); queued {
		t.Fatal("not before the interval")
	}
	w.clock.Advance(time.Hour)
	if queued, _ := w.svc.ScheduleImport(ctx, time.Hour); !queued {
		t.Fatal("due after the interval")
	}
	w.fetch.ecoErr = errors.New("boom")
	_, _ = w.svc.RunNextImport(ctx)
	w.clock.Advance(2 * time.Hour)
	w.clock.Advance(-2*time.Hour + 10*time.Minute)
	if queued, _ := w.svc.ScheduleImport(ctx, time.Minute); queued {
		t.Fatal("a recent failure backs the schedule off")
	}
	w.clock.Advance(6 * time.Minute)
	if queued, _ := w.svc.ScheduleImport(ctx, time.Minute); !queued {
		t.Fatal("retried after the backoff")
	}
}

func TestFailStale(t *testing.T) {
	w := newWorld()
	v, _, _ := w.svc.RequestImport(ctx, "")
	_, _ = w.store.ClaimNext(ctx, func(s *snapshot.Snapshot) error { return s.Start(w.clock.Now()) })
	if n, err := w.svc.FailStale(ctx); n != 0 || err != nil {
		t.Fatalf("a fresh import is not stale: %d %v", n, err)
	}
	w.clock.Advance(31 * time.Minute)
	if n, err := w.svc.FailStale(ctx); n != 1 || err != nil {
		t.Fatalf("stale = %d %v", n, err)
	}
	got, _ := w.svc.GetSnapshot(ctx, v.ID)
	if got.Status != "failed" || got.FailureReason != "abandoned: the import did not finish within 30m0s" {
		t.Fatalf("snapshot = %+v", got)
	}
	w.store.failedErr = errors.New("x")
	_, _, _ = w.svc.RequestImport(ctx, "")
	_, _ = w.store.ClaimNext(ctx, func(s *snapshot.Snapshot) error { return s.Start(w.clock.Now()) })
	w.clock.Advance(time.Hour)
	if _, err := w.svc.FailStale(ctx); err == nil {
		t.Fatal("a failed write is reported")
	}
}

func TestRetention(t *testing.T) {
	w := newWorld()
	first := w.imported()
	w.imported()
	w.imported()
	if _, err := w.svc.GetSnapshot(ctx, first); !errors.Is(err, usecases.ErrSnapshotNotFound) {
		t.Fatalf("the oldest snapshot beyond retention 2 is pruned: %v", err)
	}
	all, _ := w.svc.ListSnapshots(ctx)
	if len(all) != 2 {
		t.Fatalf("snapshots = %d", len(all))
	}
}

func TestPushBundle(t *testing.T) {
	w := newWorld()
	files := map[string]string{"application.yaml": `{"application":{"id":"gamma"}}`, "system-assets.yaml": `{"assets":[]}`}
	r, again, err := w.svc.PushBundle(ctx, "gamma", "1.0.0", files, "k1")
	same(t, "receipt", []any{err, again, r.Application, r.Version, len(r.SHA256), r.ReceivedAt}, []any{nil, false, "gamma", "1.0.0", 64, t0})
	r2, again, err := w.svc.PushBundle(ctx, "gamma", "1.0.0", files, "k1")
	same(t, "replay", []any{err, again, r2}, []any{nil, true, r})
	_, _, err = w.svc.PushBundle(ctx, "gamma", "1.0.1", files, "k1")
	same(t, "key reuse", errors.Is(err, usecases.ErrIdempotencyKeyReused), true)
	w.clock.Advance(time.Minute)
	r3, again, err := w.svc.PushBundle(ctx, "gamma", "1.0.0", files, "")
	same(t, "the same content again answers the stored receipt", []any{err, again, r3}, []any{nil, false, r})
	other := map[string]string{"application.yaml": `{"application":{"id":"gamma2"}}`, "system-assets.yaml": `{}`}
	_, _, err = w.svc.PushBundle(ctx, "gamma", "1.0.0", other, "")
	same(t, "an immutable version", errors.Is(err, usecases.ErrBundleVersionExists), true)
	_, _, err = w.svc.PushBundle(ctx, "gamma", "x", files, "")
	same(t, "invalid", errors.Is(err, bundle.ErrInvalid), true)
	_, _, err = w.svc.PushBundle(ctx, "gamma", "2.0.0", map[string]string{"application.yaml": "{", "system-assets.yaml": "{}"}, "")
	same(t, "undecodable", errors.Is(err, bundle.ErrInvalid), true)
}
