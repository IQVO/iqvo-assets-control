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
	// InitiatedBy is who an attributed request came from (request_snapshot_refresh, ADR 0007).
	InitiatedBy *snapshot.Initiator `json:"initiatedBy,omitempty"`
}

// List is a snapshot-scoped list. NextCursor and Page are set only when the request asked for a
// page (ADR 0006), so an unpaged list keeps its v1 body byte for byte.
type List[T any] struct {
	Snapshot   SnapshotRef `json:"snapshot"`
	Items      []T         `json:"items"`
	NextCursor string      `json:"nextCursor,omitempty"`
	Page       *PageInfo   `json:"page,omitempty"`
}

// SnapshotList is every retained snapshot, newest request first (not snapshot-scoped).
type SnapshotList struct {
	Items      []SnapshotView `json:"items"`
	NextCursor string         `json:"nextCursor,omitempty"`
	Page       *PageInfo      `json:"page,omitempty"`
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
	Snapshot   SnapshotRef          `json:"snapshot"`
	Resource   fleet.Ref            `json:"resource"`
	Items      []fleet.ResourcesRow `json:"items"`
	NextCursor string               `json:"nextCursor,omitempty"`
	Page       *PageInfo            `json:"page,omitempty"`
}

// MessageVersion is one version a message carries.
type MessageVersion struct {
	Version string `json:"version"`
	Latest  bool   `json:"latest"`
}

// MessageVersions is the versions sub-collection of one message.
type MessageVersions struct {
	Message fleet.Ref `json:"message"`
	List[MessageVersion]
}

// MessageParties is the producers (or the consumers) sub-collection of one message.
type MessageParties struct {
	Message fleet.Ref `json:"message"`
	List[fleet.Ref]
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
	if by := s.InitiatedBy(); !by.IsZero() {
		v.InitiatedBy = &by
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
