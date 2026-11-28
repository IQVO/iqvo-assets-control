// Package memory holds in-memory test doubles of the persistence ports, for unit and BDD tests
// only: the shipped binary never imports it (TestRuntimeBinaryHasNoInMemoryAdapters).
package memory

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/IQVO/iqvo-assets-control/internal/domain/bundle"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

// Store implements ports.SnapshotRepository and ports.LandscapeReader.
type Store struct {
	mu         sync.Mutex
	snapshots  map[string]snapshot.State
	landscapes map[string]landscape.Landscape
	seq        map[string]int
	next       int
}

// NewStore returns an empty store.
func NewStore() *Store {
	return &Store{snapshots: map[string]snapshot.State{}, landscapes: map[string]landscape.Landscape{}, seq: map[string]int{}}
}

func (s *Store) put(st snapshot.State) {
	if _, ok := s.seq[st.ID]; !ok {
		s.next++
		s.seq[st.ID] = s.next
	}
	s.snapshots[st.ID] = st
}

// sorted returns the states newest request first.
func (s *Store) sorted() []snapshot.State {
	out := make([]snapshot.State, 0, len(s.snapshots))
	for _, st := range s.snapshots {
		out = append(out, st)
	}
	sort.Slice(out, func(i, j int) bool { return s.seq[out[i].ID] > s.seq[out[j].ID] })
	return out
}

// Enqueue stores a pending snapshot.
func (s *Store) Enqueue(_ context.Context, sn *snapshot.Snapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.put(sn.State())
	return nil
}

// FindByIdempotencyKey returns the snapshot requested with key.
func (s *Store) FindByIdempotencyKey(_ context.Context, key string) (*snapshot.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, st := range s.snapshots {
		if st.IdempotencyKey == key {
			return snapshot.Rehydrate(st), nil
		}
	}
	return nil, nil
}

// Active returns the oldest pending or importing snapshot.
func (s *Store) Active(context.Context) (*snapshot.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := s.sorted()
	for i := len(all) - 1; i >= 0; i-- {
		if all[i].Status == snapshot.Pending || all[i].Status == snapshot.Importing {
			return snapshot.Rehydrate(all[i]), nil
		}
	}
	return nil, nil
}

// ClaimNext starts the oldest pending snapshot.
func (s *Store) ClaimNext(_ context.Context, start func(*snapshot.Snapshot) error) (*snapshot.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := s.sorted()
	for i := len(all) - 1; i >= 0; i-- {
		if all[i].Status != snapshot.Pending {
			continue
		}
		sn := snapshot.Rehydrate(all[i])
		if err := start(sn); err != nil {
			return nil, err
		}
		s.put(sn.State())
		return sn, nil
	}
	return nil, nil
}

// SaveCompleted stores the completed snapshot and its landscape.
func (s *Store) SaveCompleted(_ context.Context, sn *snapshot.Snapshot, l *landscape.Landscape) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.put(sn.State())
	cp := *l
	cp.Declarations = nil // not persisted (ADR 0002)
	s.landscapes[sn.ID()] = cp
	return nil
}

// SaveFailed stores a failed snapshot.
func (s *Store) SaveFailed(_ context.Context, sn *snapshot.Snapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.put(sn.State())
	return nil
}

// Get returns the snapshot with id.
func (s *Store) Get(_ context.Context, id string) (*snapshot.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.snapshots[id]; ok {
		return snapshot.Rehydrate(st), nil
	}
	return nil, nil
}

// List returns every snapshot, newest request first.
func (s *Store) List(context.Context) ([]*snapshot.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*snapshot.Snapshot
	for _, st := range s.sorted() {
		out = append(out, snapshot.Rehydrate(st))
	}
	return out, nil
}

func (s *Store) completed() []snapshot.State {
	var out []snapshot.State
	for _, st := range s.sorted() {
		if st.Status == snapshot.Completed {
			out = append(out, st)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CompletedAt.After(out[j].CompletedAt) })
	return out
}

// LatestCompleted returns the newest completed snapshot.
func (s *Store) LatestCompleted(context.Context) (*snapshot.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.completed(); len(c) > 0 {
		return snapshot.Rehydrate(c[0]), nil
	}
	return nil, nil
}

// PreviousCompleted returns the completed snapshot completed before id.
func (s *Store) PreviousCompleted(_ context.Context, id string) (*snapshot.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.completed()
	for i, st := range c {
		if st.ID == id && i+1 < len(c) {
			return snapshot.Rehydrate(c[i+1]), nil
		}
	}
	return nil, nil
}

// StaleImporting returns the importing snapshots started before the instant.
func (s *Store) StaleImporting(_ context.Context, before time.Time) ([]*snapshot.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*snapshot.Snapshot
	for _, st := range s.sorted() {
		if st.Status == snapshot.Importing && st.StartedAt.Before(before) {
			out = append(out, snapshot.Rehydrate(st))
		}
	}
	return out, nil
}

// Prune keeps the newest keep completed snapshots and the failed ones not older than them.
func (s *Store) Prune(_ context.Context, keep int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.completed()
	if len(c) <= keep {
		return 0, nil
	}
	oldestKept := c[keep-1].CompletedAt
	removed := 0
	for id, st := range s.snapshots {
		old := st.Status == snapshot.Completed && st.CompletedAt.Before(oldestKept)
		oldFailed := st.Status == snapshot.Failed && st.CompletedAt.Before(oldestKept)
		if old || oldFailed {
			delete(s.snapshots, id)
			delete(s.landscapes, id)
			removed++
		}
	}
	return removed, nil
}

// Load returns the landscape of a completed snapshot.
func (s *Store) Load(_ context.Context, id string) (*landscape.Landscape, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.landscapes[id]
	if !ok {
		return nil, nil
	}
	return &l, nil
}

// Bundles implements ports.BundleStore.
type Bundles struct {
	mu  sync.Mutex
	all []bundle.Pushed
}

// Save stores a pushed bundle unless its application and version exist.
func (b *Bundles) Save(_ context.Context, p bundle.Pushed) (bundle.Pushed, bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, x := range b.all {
		if x.Application == p.Application && x.Version == p.Version {
			return x, true, nil
		}
	}
	b.all = append(b.all, p)
	return p, false, nil
}

// FindByIdempotencyKey returns the bundle pushed with key.
func (b *Bundles) FindByIdempotencyKey(_ context.Context, key string) (bundle.Pushed, bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, x := range b.all {
		if x.IdempotencyKey == key {
			return x, true, nil
		}
	}
	return bundle.Pushed{}, false, nil
}

// Latest returns the newest version of every application.
func (b *Bundles) Latest(context.Context) ([]bundle.Pushed, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	best := map[string]bundle.Pushed{}
	for _, x := range b.all {
		if cur, ok := best[x.Application]; !ok || landscape.CompareVersions(x.Version, cur.Version) > 0 {
			best[x.Application] = x
		}
	}
	out := make([]bundle.Pushed, 0, len(best))
	for _, x := range best {
		out = append(out, x)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Application < out[j].Application })
	return out, nil
}
