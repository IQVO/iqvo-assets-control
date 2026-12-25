package usecases

import (
	"context"
	"errors"
	"fmt"
	"path"
	"time"

	"github.com/IQVO/iqvo-assets-control/internal/domain/bundle"
	"github.com/IQVO/iqvo-assets-control/internal/domain/finding"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

// RequestImport queues an import (POST /v1/snapshots): the SnapshotRequester's use case, the same
// one request_snapshot_refresh runs. With a key already used, it answers that snapshot (replayed);
// while an import is pending or running it answers that one instead of queueing another.
func (s *Service) RequestImport(ctx context.Context, idempotencyKey string) (SnapshotView, bool, error) {
	return s.requests.RequestImport(ctx, idempotencyKey)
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
	s.d.Observer.ImportsAbandoned(ctx, len(stale))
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
	ctx, done := s.d.Observer.ImportStarted(ctx)
	reason, err := s.runImport(ctx, snap)
	if err != nil {
		s.d.Log.ErrorContext(ctx, "import attempt failed", "snapshot", snap.ID(), "reason", reason, "error", err)
		done(outcomeFailed, reason, err)
		return true, err
	}
	done(outcomeCompleted, "", nil)
	if _, err := s.d.Snapshots.Prune(ctx, s.cfg.Retention); err != nil {
		s.d.Log.ErrorContext(ctx, "prune snapshots failed", "reason", reasonPrune, "error", err)
		return true, fmt.Errorf("prune snapshots: %w", err)
	}
	return true, nil
}

// runImport fetches, completes and persists a claimed snapshot; a failure is recorded on the
// snapshot and answered with the stage it happened in.
func (s *Service) runImport(ctx context.Context, snap *snapshot.Snapshot) (string, error) {
	ictx, cancel := context.WithTimeout(ctx, s.cfg.ImportTimeout)
	defer cancel()
	reason := reasonFetch
	m, sources, err := s.collect(ictx)
	if err == nil {
		err = snap.Complete(s.d.Clock.Now(), sources, statsOf(&m))
	}
	if err == nil {
		reason = reasonPersist
		err = s.d.Snapshots.SaveCompleted(ctx, snap, &m)
	}
	if err != nil {
		if snap.Status() == snapshot.Completed { // the write failed: record a failed attempt instead
			snap = snapshot.Rehydrate(failedState(snap))
		}
		if ferr := snap.Fail(s.d.Clock.Now(), err.Error()); ferr == nil {
			if serr := s.d.Snapshots.SaveFailed(ctx, snap); serr != nil {
				return reason, errors.Join(err, serr)
			}
		}
		return reason, fmt.Errorf("import %s: %w", snap.ID(), err)
	}
	stats := snap.Stats()
	s.d.Log.InfoContext(ctx, "import completed", "snapshot", snap.ID(), "systems", stats.Systems, "services", stats.Services, "containers", stats.Containers,
		"messages", stats.Messages, "relationships", stats.Relationships, "findings", stats.Findings)
	return "", nil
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
	deployments, charts := s.deployments(ctx, bundles)
	sources = append(sources, charts...)
	in := landscape.Inputs{Ecosystem: eco, Registry: registry, Bundles: bundles, Pins: pins, Deployments: deployments,
		Decisions: s.decisions(ctx)}
	l := landscape.Build(in)
	l.Findings = finding.Evaluate(&l)
	return fleet.Build(&l, in), sources, nil
}

// deployments renders the chart of every application (at the release of its GitHub bundle, ADR
// 0009) and answers them with the sources they were read from. Reading or rendering a chart never
// fails the import: a failed chart is a deployment with an error (a finding), and when the charts
// cannot be listed at all the import goes on without containers.
func (s *Service) deployments(ctx context.Context, bundles []landscape.Bundle) ([]landscape.Deployment, []snapshot.Source) {
	if s.d.Charts == nil || s.d.Renderer == nil {
		return nil, nil
	}
	releases := map[string]string{}
	for _, b := range bundles {
		if !b.Pushed {
			releases[b.Application] = b.Version
		}
	}
	charts, err := s.d.Charts.FetchCharts(ctx, releases)
	if err != nil {
		s.d.Log.WarnContext(ctx, "the charts could not be read: the snapshot derives no containers", "error", err)
		return nil, nil
	}
	var out []landscape.Deployment
	var sources []snapshot.Source
	values := map[snapshot.Source]bool{}
	for _, c := range charts {
		var manifests []landscape.Manifest
		var rerr error
		if c.Error == "" {
			manifests, rerr = s.d.Renderer.Render(c)
		}
		out = append(out, landscape.DeploymentOf(c, manifests, rerr))
		sources = append(sources, snapshot.Source{Kind: snapshot.SourceHelmChart, Repository: c.Repository, Ref: c.Ref,
			Commit: c.Commit, Path: c.Path})
		for _, v := range c.Values {
			src := snapshot.Source{Kind: snapshot.SourcePlatformValues, Repository: v.Repository, Ref: v.Ref, Commit: v.Commit,
				Path: path.Dir(v.Path)}
			if !values[src] {
				values[src] = true
				sources = append(sources, src)
			}
		}
	}
	return out, sources
}

// decisions reads the decision records of the repositories (ADR 0016). Reading them never fails
// the import: the records that could be read are kept and the repositories that could not are
// logged.
func (s *Service) decisions(ctx context.Context) []landscape.DecisionFile {
	if s.d.Decisions == nil {
		return nil
	}
	files, err := s.d.Decisions.FetchDecisions(ctx)
	if err != nil {
		s.d.Log.WarnContext(ctx, "some decision records could not be read: the snapshot lacks them", "error", err)
	}
	return files
}

func statsOf(m *fleet.Model) snapshot.Stats {
	return snapshot.Stats{Domains: len(m.Domains), Systems: len(m.Systems), Services: len(m.Services), Containers: len(m.Containers),
		Messages: len(m.Messages), Channels: len(m.Channels), Flows: len(m.Flows), Entities: len(m.Entities),
		Owners: len(m.Owners), Relationships: len(m.Relationships), Findings: len(m.Findings)}
}

// PushBundle validates and stores a pushed bundle. The same key answers the stored bundle
// (replayed) unless the body differs (ErrIdempotencyKeyReused); the same version with another
// content is ErrBundleVersionExists.
func (s *Service) PushBundle(ctx context.Context, application, version string, files map[string]string,
	idempotencyKey string) (BundleReceipt, bool, error) {
	receipt, outcome, reason, err := s.pushBundle(ctx, application, version, files, idempotencyKey)
	s.d.Observer.BundlePushed(ctx, outcome, reason)
	return receipt, outcome == outcomeReplayed, err
}

// pushBundle is PushBundle, answering the outcome and reason it is counted under.
func (s *Service) pushBundle(ctx context.Context, application, version string, files map[string]string,
	idempotencyKey string) (BundleReceipt, string, string, error) {
	b, err := bundle.New(application, version, files, s.d.Clock.Now(), idempotencyKey)
	if err != nil {
		return BundleReceipt{}, outcomeRejected, reasonInvalidBundle, err
	}
	if _, err := b.Decode(s.d.Decoder.Decode); err != nil {
		return BundleReceipt{}, outcomeRejected, reasonInvalidBundle, err
	}
	if idempotencyKey != "" {
		prev, ok, err := s.d.Bundles.FindByIdempotencyKey(ctx, idempotencyKey)
		if err != nil {
			return BundleReceipt{}, outcomeFailed, reasonStore, err
		}
		if ok {
			if prev.Application != b.Application || prev.Version != b.Version || prev.SHA256 != b.SHA256 {
				return BundleReceipt{}, outcomeRejected, reasonKeyReused, ErrIdempotencyKeyReused
			}
			return receiptOf(prev), outcomeReplayed, "", nil
		}
	}
	stored, existed, err := s.d.Bundles.Save(ctx, b)
	if err != nil {
		return BundleReceipt{}, outcomeFailed, reasonStore, err
	}
	if existed && stored.SHA256 != b.SHA256 {
		return BundleReceipt{}, outcomeRejected, reasonVersionExists, ErrBundleVersionExists
	}
	if existed {
		return receiptOf(stored), outcomeUnchanged, "", nil
	}
	return receiptOf(stored), outcomeStored, "", nil
}

func receiptOf(b bundle.Pushed) BundleReceipt {
	return BundleReceipt{Application: b.Application, Version: b.Version, SHA256: b.SHA256, ReceivedAt: b.ReceivedAt}
}
