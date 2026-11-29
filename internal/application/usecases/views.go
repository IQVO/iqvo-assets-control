package usecases

import (
	"time"

	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

// The read models below are the published language of the REST API and the MCP server
// (apis/openapi.yaml): field names and optionality match it exactly. The resources themselves
// (fleet.Domain, fleet.System, ...) carry their own JSON shape.

// SnapshotRef identifies the completed snapshot a read answered from.
type SnapshotRef struct {
	ID          string            `json:"id"`
	CompletedAt time.Time         `json:"completedAt"`
	Sources     []snapshot.Source `json:"sources"`
}

// SnapshotView is a snapshot of any status.
type SnapshotView struct {
	ID            string            `json:"id"`
	Sources       []snapshot.Source `json:"sources"`
	Status        string            `json:"status"`
	RequestedAt   time.Time         `json:"requestedAt"`
	StartedAt     *time.Time        `json:"startedAt,omitempty"`
	CompletedAt   *time.Time        `json:"completedAt,omitempty"`
	FailureReason string            `json:"failureReason,omitempty"`
	Stats         *snapshot.Stats   `json:"stats,omitempty"`
}

// List is a snapshot-scoped list.
type List[T any] struct {
	Snapshot SnapshotRef `json:"snapshot"`
	Items    []T         `json:"items"`
}

// GraphView is a graph projection with its snapshot.
type GraphView struct {
	Snapshot SnapshotRef `json:"snapshot"`
	fleet.Graph
}

// ImpactView is an impact analysis with its snapshot.
type ImpactView struct {
	Snapshot SnapshotRef `json:"snapshot"`
	fleet.Impact
}

// ResourcesView is the Resources table of one resource.
type ResourcesView struct {
	Snapshot SnapshotRef          `json:"snapshot"`
	Resource fleet.Ref            `json:"resource"`
	Items    []fleet.ResourcesRow `json:"items"`
}

// ContextMapView is the system context diagram of one system.
type ContextMapView struct {
	Snapshot SnapshotRef `json:"snapshot"`
	fleet.ContextMap
}

// DiffView is what changed between two completed snapshots.
type DiffView struct {
	From SnapshotRef `json:"from"`
	To   SnapshotRef `json:"to"`
	fleet.Diff
}

// BundleReceipt answers a pushed bundle.
type BundleReceipt struct {
	Application string    `json:"application"`
	Version     string    `json:"version"`
	SHA256      string    `json:"sha256"`
	ReceivedAt  time.Time `json:"receivedAt"`
}

// ViewOf maps a snapshot to its view.
func ViewOf(s *snapshot.Snapshot) SnapshotView {
	v := SnapshotView{ID: s.ID(), Sources: s.Sources(), Status: string(s.Status()), RequestedAt: s.RequestedAt(),
		FailureReason: s.FailureReason(), Stats: s.Stats()}
	if v.Sources == nil {
		v.Sources = []snapshot.Source{}
	}
	if t := s.StartedAt(); !t.IsZero() {
		v.StartedAt = &t
	}
	if t := s.CompletedAt(); !t.IsZero() {
		v.CompletedAt = &t
	}
	return v
}

func refOf(s *snapshot.Snapshot) SnapshotRef {
	src := s.Sources()
	if src == nil {
		src = []snapshot.Source{}
	}
	return SnapshotRef{ID: s.ID(), CompletedAt: s.CompletedAt(), Sources: src}
}
