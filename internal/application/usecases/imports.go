package usecases

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/IQVO/iqvo-assets-control/internal/domain/bundle"
	"github.com/IQVO/iqvo-assets-control/internal/domain/finding"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

// RequestImport queues an import. With a key already used, it answers that snapshot (replayed);
// while an import is pending or running it answers that one instead of queueing another.
func (s *Service) RequestImport(ctx context.Context, idempotencyKey string) (SnapshotView, bool, error) {
	if idempotencyKey != "" {
		found, err := s.d.Snapshots.FindByIdempotencyKey(ctx, idempotencyKey)
		if err != nil {
			return SnapshotView{}, false, err
		}
		if found != nil {
			return ViewOf(found), true, nil
		}
	}
	active, err := s.d.Snapshots.Active(ctx)
	if err != nil {
		return SnapshotView{}, false, err
	}
	if active != nil {
		return ViewOf(active), false, nil
	}
	snap, err := snapshot.Request(s.d.IDs.NewID(), s.d.Clock.Now(), idempotencyKey)
	if err != nil {
		return SnapshotView{}, false, err
	}
	if err := s.d.Snapshots.Enqueue(ctx, snap); err != nil {
		return SnapshotView{}, false, err
	}
	return ViewOf(snap), false, nil
}

// ScheduleImport enqueues an import when interval > 0 (0 = imports run only on request), none is
// pending or running, and either no snapshot is completed yet or the newest completed one is older
// than interval. A recent failure backs the schedule off by RetryBackoff.
func (s *Service) ScheduleImport(ctx context.Context, interval time.Duration) (bool, error) {
	if interval <= 0 { // IMPORT_INTERVAL=0: imports run only on request, even the first one
		return false, nil
	}
	active, err := s.d.Snapshots.Active(ctx)
	if err != nil || active != nil {
		return false, err
	}
	now := s.d.Clock.Now()
	latest, err := s.d.Snapshots.LatestCompleted(ctx)
	if err != nil {
		return false, err
	}
	if latest != nil && now.Sub(latest.CompletedAt()) < interval {
		return false, nil
	}
	all, err := s.d.Snapshots.List(ctx)
	if err != nil {
		return false, err
	}
	if len(all) > 0 && all[0].Status() == snapshot.Failed && now.Sub(all[0].CompletedAt()) < s.cfg.RetryBackoff {
		return false, nil
	}
	snap, err := snapshot.Request(s.d.IDs.NewID(), now, "")
	if err != nil {
		return false, err
	}
	return true, s.d.Snapshots.Enqueue(ctx, snap)
}

// FailStale fails the imports a crashed worker left importing for longer than StaleAfter.
func (s *Service) FailStale(ctx context.Context) (int, error) {
	now := s.d.Clock.Now()
	stale, err := s.d.Snapshots.StaleImporting(ctx, now.Add(-s.cfg.StaleAfter))
	if err != nil {
		return 0, err
	}
	for _, snap := range stale {
		if err := snap.Fail(now, "abandoned: the import did not finish within "+s.cfg.StaleAfter.String()); err != nil {
			return 0, err
		}
		if err := s.d.Snapshots.SaveFailed(ctx, snap); err != nil {
			return 0, err
		}
	}
	return len(stale), nil
}

// RunNextImport claims the oldest pending snapshot and imports it: it fetches every source,
// builds the landscape, evaluates the finding rules and persists the completed snapshot with its
// landscape in one transaction, then prunes old snapshots. It reports whether it claimed one.
func (s *Service) RunNextImport(ctx context.Context) (bool, error) {
	snap, err := s.d.Snapshots.ClaimNext(ctx, func(sn *snapshot.Snapshot) error { return sn.Start(s.d.Clock.Now()) })
	if err != nil || snap == nil {
		return false, err
	}
	ictx, cancel := context.WithTimeout(ctx, s.cfg.ImportTimeout)
	defer cancel()
	m, sources, err := s.collect(ictx)
	if err == nil {
		err = snap.Complete(s.d.Clock.Now(), sources, statsOf(&m))
	}
	if err == nil {
		err = s.d.Snapshots.SaveCompleted(ctx, snap, &m)
	}
	if err != nil {
		if snap.Status() == snapshot.Completed { // the write failed: record a failed attempt instead
			snap = snapshot.Rehydrate(failedState(snap))
		}
		if ferr := snap.Fail(s.d.Clock.Now(), err.Error()); ferr == nil {
			if serr := s.d.Snapshots.SaveFailed(ctx, snap); serr != nil {
				return true, errors.Join(err, serr)
			}
		}
		return true, fmt.Errorf("import %s: %w", snap.ID(), err)
	}
	stats := snap.Stats()
	s.d.Log.InfoContext(ctx, "import completed", "snapshot", snap.ID(), "systems", stats.Systems, "services", stats.Services,
		"messages", stats.Messages, "relationships", stats.Relationships, "findings", stats.Findings)
	if _, err := s.d.Snapshots.Prune(ctx, s.cfg.Retention); err != nil {
		return true, fmt.Errorf("prune snapshots: %w", err)
	}
	return true, nil
}

// failedState is the importing state of a snapshot whose completed write failed.
func failedState(snap *snapshot.Snapshot) snapshot.State {
	st := snap.State()
	st.Status, st.Sources, st.Stats = snapshot.Importing, nil, nil
	st.CompletedAt = st.StartedAt
	return st
}

// collect fetches every source, builds the landscape, evaluates its findings and projects it
// into the fleet model.
func (s *Service) collect(ctx context.Context) (fleet.Model, []snapshot.Source, error) {
	eco, err := s.d.Fetcher.FetchEcosystem(ctx)
	if err != nil {
		return fleet.Model{}, nil, fmt.Errorf("fetch ecosystem: %w", err)
	}
	registry, err := s.d.Registry.Registry(ctx)
	if err != nil {
		return fleet.Model{}, nil, fmt.Errorf("read application registry: %w", err)
	}
	bundles, pins, err := s.d.Fetcher.FetchRepositories(ctx)
	if err != nil {
		return fleet.Model{}, nil, fmt.Errorf("fetch repositories: %w", err)
	}
	pushed, err := s.d.Bundles.Latest(ctx)
	if err != nil {
		return fleet.Model{}, nil, fmt.Errorf("read pushed bundles: %w", err)
	}
	sources := []snapshot.Source{{Kind: snapshot.SourceEcosystem, Repository: eco.Repository, Ref: eco.Ref, Commit: eco.Commit}}
	for _, b := range bundles {
		sources = append(sources, snapshot.Source{Kind: snapshot.SourceSystemBundle, Repository: b.Repository, Ref: b.Ref,
			Commit: b.Commit, Path: b.Path, Version: b.Version})
	}
	for _, p := range pushed {
		decoded, err := p.Decode(s.d.Decoder.Decode)
		if err != nil {
			return fleet.Model{}, nil, fmt.Errorf("decode pushed bundle %s %s: %w", p.Application, p.Version, err)
		}
		bundles = append(bundles, decoded)
		sources = append(sources, snapshot.Source{Kind: snapshot.SourcePushedBundle, Repository: p.Application,
			Commit: p.SHA256, Path: decoded.Path, Version: p.Version})
	}
	for _, p := range pins {
		sources = append(sources, snapshot.Source{Kind: snapshot.SourcePinnedContracts, Repository: p.Repository, Ref: p.Ref,
			Commit: p.Commit, Path: landscape.PinnedFile})
	}
	in := landscape.Inputs{Ecosystem: eco, Registry: registry, Bundles: bundles, Pins: pins}
	l := landscape.Build(in)
	l.Findings = finding.Evaluate(&l)
	return fleet.Build(&l, in), sources, nil
}

func statsOf(m *fleet.Model) snapshot.Stats {
	return snapshot.Stats{Domains: len(m.Domains), Systems: len(m.Systems), Services: len(m.Services),
		Messages: len(m.Messages), Channels: len(m.Channels), Flows: len(m.Flows), Entities: len(m.Entities),
		Owners: len(m.Owners), Relationships: len(m.Relationships), Findings: len(m.Findings)}
}

// PushBundle validates and stores a pushed bundle. The same key answers the stored bundle
// (replayed) unless the body differs (ErrIdempotencyKeyReused); the same version with another
// content is ErrBundleVersionExists.
func (s *Service) PushBundle(ctx context.Context, application, version string, files map[string]string,
	idempotencyKey string) (BundleReceipt, bool, error) {
	b, err := bundle.New(application, version, files, s.d.Clock.Now(), idempotencyKey)
	if err != nil {
		return BundleReceipt{}, false, err
	}
	if _, err := b.Decode(s.d.Decoder.Decode); err != nil {
		return BundleReceipt{}, false, err
	}
	if idempotencyKey != "" {
		prev, ok, err := s.d.Bundles.FindByIdempotencyKey(ctx, idempotencyKey)
		if err != nil {
			return BundleReceipt{}, false, err
		}
		if ok {
			if prev.Application != b.Application || prev.Version != b.Version || prev.SHA256 != b.SHA256 {
				return BundleReceipt{}, false, ErrIdempotencyKeyReused
			}
			return receiptOf(prev), true, nil
		}
	}
	stored, existed, err := s.d.Bundles.Save(ctx, b)
	if err != nil {
		return BundleReceipt{}, false, err
	}
	if existed && stored.SHA256 != b.SHA256 {
		return BundleReceipt{}, false, ErrBundleVersionExists
	}
	return receiptOf(stored), false, nil
}

func receiptOf(b bundle.Pushed) BundleReceipt {
	return BundleReceipt{Application: b.Application, Version: b.Version, SHA256: b.SHA256, ReceivedAt: b.ReceivedAt}
}
