// Package snapshot holds the Snapshot aggregate: one import of the sources, with the lifecycle
// pending -> importing -> completed | failed (ADR 0003). A completed snapshot never changes.
package snapshot

import (
	"errors"
	"strings"
	"time"
)

// Status is the lifecycle state of a snapshot.
type Status string

// The snapshot states.
const (
	Pending   Status = "pending"
	Importing Status = "importing"
	Completed Status = "completed"
	Failed    Status = "failed"
)

// Source kinds.
const (
	SourceEcosystem       = "ecosystem"
	SourceSystemBundle    = "system-bundle"
	SourcePinnedContracts = "pinned-contracts"
	SourcePushedBundle    = "pushed-bundle"
	// SourceHelmChart is an application's chart and SourcePlatformValues the platform value files
	// it was rendered with (ADR 0009).
	SourceHelmChart      = "helm-chart"
	SourcePlatformValues = "platform-values"
)

// Errors of the aggregate's invariants.
var (
	ErrInvalidTransition = errors.New("snapshot: transition not allowed from its current status")
	ErrMissingID         = errors.New("snapshot: id is required")
	ErrNoSources         = errors.New("snapshot: a completed snapshot records at least the ecosystem source")
	ErrNoReason          = errors.New("snapshot: a failed snapshot records why")
	ErrClockSkew         = errors.New("snapshot: a transition cannot happen before the previous one")
)

// Source is one file set an import read, resolved to a commit.
type Source struct {
	Kind       string `json:"kind"`
	Repository string `json:"repository"`
	Ref        string `json:"ref,omitempty"`
	Commit     string `json:"commit,omitempty"`
	Path       string `json:"path,omitempty"`
	Version    string `json:"version,omitempty"`
}

// Stats counts what a completed snapshot holds.
type Stats struct {
	Domains       int `json:"domains"`
	Systems       int `json:"systems"`
	Services      int `json:"services"`
	Containers    int `json:"containers"`
	Messages      int `json:"messages"`
	Channels      int `json:"channels"`
	Flows         int `json:"flows"`
	Entities      int `json:"entities"`
	Owners        int `json:"owners"`
	Relationships int `json:"relationships"`
	Findings      int `json:"findings"`
}

// Snapshot is the aggregate root.
type Snapshot struct {
	id             string
	status         Status
	requestedAt    time.Time
	startedAt      time.Time
	completedAt    time.Time
	failureReason  string
	sources        []Source
	stats          *Stats
	idempotencyKey string
	initiatedBy    Initiator
}

// Request creates a pending snapshot.
func Request(id string, now time.Time, idempotencyKey string) (*Snapshot, error) {
	if strings.TrimSpace(id) == "" {
		return nil, ErrMissingID
	}
	return &Snapshot{id: id, status: Pending, requestedAt: now.UTC(), idempotencyKey: idempotencyKey}, nil
}

// State is the persisted form of a snapshot (for repositories).
type State struct {
	ID             string
	Status         Status
	RequestedAt    time.Time
	StartedAt      time.Time
	CompletedAt    time.Time
	FailureReason  string
	Sources        []Source
	Stats          *Stats
	IdempotencyKey string
	InitiatedBy    Initiator
}

// Rehydrate rebuilds a snapshot from its persisted state.
func Rehydrate(s State) *Snapshot {
	return &Snapshot{id: s.ID, status: s.Status, requestedAt: s.RequestedAt, startedAt: s.StartedAt,
		completedAt: s.CompletedAt, failureReason: s.FailureReason, sources: s.Sources, stats: s.Stats,
		idempotencyKey: s.IdempotencyKey, initiatedBy: s.InitiatedBy}
}

// State returns the persisted form.
func (s *Snapshot) State() State {
	return State{ID: s.id, Status: s.status, RequestedAt: s.requestedAt, StartedAt: s.startedAt,
		CompletedAt: s.completedAt, FailureReason: s.failureReason, Sources: append([]Source(nil), s.sources...),
		Stats: s.stats, IdempotencyKey: s.idempotencyKey, InitiatedBy: s.initiatedBy}
}

// Start moves a pending snapshot to importing.
func (s *Snapshot) Start(now time.Time) error {
	if s.status != Pending {
		return ErrInvalidTransition
	}
	if now.Before(s.requestedAt) {
		return ErrClockSkew
	}
	s.status, s.startedAt = Importing, now.UTC()
	return nil
}

// Complete moves an importing snapshot to completed with what it read and holds.
func (s *Snapshot) Complete(now time.Time, sources []Source, stats Stats) error {
	if s.status != Importing {
		return ErrInvalidTransition
	}
	if !hasEcosystem(sources) {
		return ErrNoSources
	}
	if now.Before(s.startedAt) {
		return ErrClockSkew
	}
	s.status, s.completedAt, s.sources, s.stats = Completed, now.UTC(), append([]Source(nil), sources...), &stats
	return nil
}

// Fail moves a pending or importing snapshot to failed.
func (s *Snapshot) Fail(now time.Time, reason string) error {
	if s.status != Pending && s.status != Importing {
		return ErrInvalidTransition
	}
	if strings.TrimSpace(reason) == "" {
		return ErrNoReason
	}
	if now.Before(s.requestedAt) {
		return ErrClockSkew
	}
	s.status, s.completedAt, s.failureReason = Failed, now.UTC(), reason
	return nil
}

func hasEcosystem(sources []Source) bool {
	for _, src := range sources {
		if src.Kind == SourceEcosystem && src.Repository != "" {
			return true
		}
	}
	return false
}

// ID is the snapshot id.
func (s *Snapshot) ID() string { return s.id }

// Status is the lifecycle state.
func (s *Snapshot) Status() Status { return s.status }

// RequestedAt is when the import was requested.
func (s *Snapshot) RequestedAt() time.Time { return s.requestedAt }

// StartedAt is when the import started (zero while pending).
func (s *Snapshot) StartedAt() time.Time { return s.startedAt }

// CompletedAt is when the import completed or failed (zero before).
func (s *Snapshot) CompletedAt() time.Time { return s.completedAt }

// FailureReason is why a failed import failed.
func (s *Snapshot) FailureReason() string { return s.failureReason }

// Sources are the sources a completed import read.
func (s *Snapshot) Sources() []Source { return append([]Source(nil), s.sources...) }

// Stats are the counts of a completed snapshot (nil before).
func (s *Snapshot) Stats() *Stats { return s.stats }

// IdempotencyKey is the key the request carried ("" when none).
func (s *Snapshot) IdempotencyKey() string { return s.idempotencyKey }
