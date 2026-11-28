package usecases

import (
	"context"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

// Latest is the snapshot selector of the newest completed snapshot.
const Latest = "latest"

// resolve returns the completed snapshot a read targets and its indexed landscape.
func (s *Service) resolve(ctx context.Context, selector string) (*snapshot.Snapshot, *indexed, error) {
	var snap *snapshot.Snapshot
	var err error
	if selector == "" || selector == Latest {
		snap, err = s.d.Snapshots.LatestCompleted(ctx)
	} else {
		snap, err = s.d.Snapshots.Get(ctx, selector)
	}
	if err != nil {
		return nil, nil, err
	}
	if snap == nil || snap.Status() != snapshot.Completed {
		return nil, nil, ErrSnapshotNotFound
	}
	ix, err := s.cached(snap.ID(), func() (*landscape.Landscape, error) { return s.d.Landscapes.Load(ctx, snap.ID()) })
	if err != nil {
		return nil, nil, err
	}
	return snap, ix, nil
}

// ListSnapshots answers every retained snapshot, newest request first.
func (s *Service) ListSnapshots(ctx context.Context) ([]SnapshotView, error) {
	all, err := s.d.Snapshots.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]SnapshotView, 0, len(all))
	for _, snap := range all {
		out = append(out, ViewOf(snap))
	}
	return out, nil
}

// GetSnapshot answers one snapshot of any status.
func (s *Service) GetSnapshot(ctx context.Context, id string) (SnapshotView, error) {
	snap, err := s.d.Snapshots.Get(ctx, id)
	if err != nil {
		return SnapshotView{}, err
	}
	if snap == nil {
		return SnapshotView{}, ErrSnapshotNotFound
	}
	return ViewOf(snap), nil
}

// Diff answers what changed from against (`previous` or a snapshot id) to the snapshot id.
func (s *Service) Diff(ctx context.Context, id, against string) (DiffView, error) {
	to, err := s.completed(ctx, id)
	if err != nil {
		return DiffView{}, err
	}
	var from *snapshot.Snapshot
	if against == "" || against == "previous" {
		from, err = s.d.Snapshots.PreviousCompleted(ctx, id)
		if err == nil && from == nil {
			err = ErrSnapshotNotFound
		}
	} else {
		from, err = s.completed(ctx, against)
	}
	if err != nil {
		return DiffView{}, err
	}
	_, toIx, err := s.resolve(ctx, to.ID())
	if err != nil {
		return DiffView{}, err
	}
	_, fromIx, err := s.resolve(ctx, from.ID())
	if err != nil {
		return DiffView{}, err
	}
	c := landscape.Diff(fromIx.l, toIx.l)
	return DiffView{From: refOf(from), To: refOf(to), Applications: c.Applications, EventTypes: c.EventTypes,
		Relations: c.Relations, Findings: c.Findings}, nil
}

func (s *Service) completed(ctx context.Context, id string) (*snapshot.Snapshot, error) {
	snap, err := s.d.Snapshots.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if snap == nil {
		return nil, ErrSnapshotNotFound
	}
	if snap.Status() != snapshot.Completed {
		return nil, ErrSnapshotNotCompleted
	}
	return snap, nil
}
