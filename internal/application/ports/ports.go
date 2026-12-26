// Package ports declares the outbound ports of the application layer. It holds interfaces only
// (fitness test "ports package only contains interfaces").
package ports

import (
	"context"
	"time"

	"github.com/IQVO/iqvo-assets-control/internal/domain/bundle"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

// SnapshotReader reads snapshots: the whole port the read side (usecases.Reader) needs.
type SnapshotReader interface {
	// Get returns the snapshot with the id, or nil.
	Get(ctx context.Context, id string) (*snapshot.Snapshot, error)
	// List returns every retained snapshot, newest request first.
	List(ctx context.Context) ([]*snapshot.Snapshot, error)
	// LatestCompleted returns the newest completed snapshot, or nil.
	LatestCompleted(ctx context.Context) (*snapshot.Snapshot, error)
	// PreviousCompleted returns the newest completed snapshot completed before the one with id, or nil.
	PreviousCompleted(ctx context.Context, id string) (*snapshot.Snapshot, error)
}

// SnapshotRepository persists snapshots, the import queue and the fleet models of completed ones.
type SnapshotRepository interface {
	SnapshotReader
	// Enqueue stores a new pending snapshot.
	Enqueue(ctx context.Context, s *snapshot.Snapshot) error
	// FindByIdempotencyKey returns the snapshot requested with key, or nil.
	FindByIdempotencyKey(ctx context.Context, key string) (*snapshot.Snapshot, error)
	// Active returns the oldest pending or importing snapshot, or nil.
	Active(ctx context.Context) (*snapshot.Snapshot, error)
	// ClaimNext locks the oldest pending snapshot (FOR UPDATE SKIP LOCKED), applies start to it and
	// persists the result. It returns nil when no snapshot is pending.
	ClaimNext(ctx context.Context, start func(*snapshot.Snapshot) error) (*snapshot.Snapshot, error)
	// SaveCompleted writes the completed snapshot and its fleet model (resources, relationships
	// and findings) in ONE transaction.
	SaveCompleted(ctx context.Context, s *snapshot.Snapshot, m *fleet.Model) error
	// SaveFailed persists a failed snapshot.
	SaveFailed(ctx context.Context, s *snapshot.Snapshot) error
	// StaleImporting returns the importing snapshots started before the instant.
	StaleImporting(ctx context.Context, before time.Time) ([]*snapshot.Snapshot, error)
	// Prune keeps the newest keep completed snapshots and drops older failed ones; it returns how
	// many snapshots it removed.
	Prune(ctx context.Context, keep int) (int, error)
}

// SpecificationReader reads the specification documents of a completed snapshot (ADR 0008). A
// ModelReader that also implements it serves the specification reads of usecases.Reader.
type SpecificationReader interface {
	// ListSpecifications returns the specification references of one system in the snapshot, in
	// the model's order (system, source, path).
	ListSpecifications(ctx context.Context, snapshotID, systemID string) ([]fleet.SpecificationRef, error)
	// ReadDocument returns the stored bytes with the sha256, found = false when none are stored.
	ReadDocument(ctx context.Context, sha256 string) (doc fleet.SpecificationDocument, found bool, err error)
}

// DecisionFetcher reads the decision records (`docs/adr/*.md`) of every repository of the
// organisation (ADR 0016). A repository that cannot be read is skipped and named in the error,
// next to the records of the others.
type DecisionFetcher interface {
	FetchDecisions(ctx context.Context) ([]landscape.DecisionFile, error)
}

// ModelReader loads the fleet model (with findings) of a completed snapshot.
type ModelReader interface {
	Load(ctx context.Context, snapshotID string) (*fleet.Model, error)
}

// SourceFetcher reads the import sources from GitHub.
type SourceFetcher interface {
	// FetchEcosystem reads the ecosystem repository at its configured ref, resolved to a commit.
	FetchEcosystem(ctx context.Context) (landscape.Ecosystem, error)
	// FetchRepositories reads every application repository's highest SemVer system/ bundle and its
	// contracts/pinned.json, resolved to a commit.
	FetchRepositories(ctx context.Context) ([]landscape.Bundle, []landscape.PinSet, error)
}

// ChartFetcher reads the Helm chart of every application repository with the platform value
// files it is deployed with (ADR 0009). A chart that cannot be read is answered with its Error set.
type ChartFetcher interface {
	// FetchCharts reads each application's chart at its release tag when releases names one (the
	// version of its System Assets bundle), at the configured ref otherwise.
	FetchCharts(ctx context.Context, releases map[string]string) ([]landscape.Chart, error)
}

// ChartRenderer renders a chart with its value files, in-process (no cluster, no helm binary).
type ChartRenderer interface {
	Render(c landscape.Chart) ([]landscape.Manifest, error)
}

// ApplicationRegistry reads config/applications.yaml (non-context applications and domains).
type ApplicationRegistry interface {
	Registry(ctx context.Context) (landscape.Registry, error)
}

// BundleStore persists pushed System Assets bundles.
type BundleStore interface {
	// Save stores a pushed bundle. When the application and version already exist it stores
	// nothing and returns the stored bundle with existed = true.
	Save(ctx context.Context, b bundle.Pushed) (stored bundle.Pushed, existed bool, err error)
	// FindByIdempotencyKey returns the bundle pushed with key.
	FindByIdempotencyKey(ctx context.Context, key string) (bundle.Pushed, bool, error)
	// Latest returns the newest pushed version of every application.
	Latest(ctx context.Context) ([]bundle.Pushed, error)
}

// DocumentDecoder decodes a YAML or JSON file of a bundle.
type DocumentDecoder interface {
	Decode(name string, content []byte) (landscape.Doc, error)
}

// Clock tells the time.
type Clock interface {
	Now() time.Time
}

// IDs mints new identifiers.
type IDs interface {
	NewID() string
}

// ImportObserver records what the import pipeline does: one span per import run and the business
// counters assets_control.snapshot.imports and assets_control.bundle.pushes.
type ImportObserver interface {
	// ImportStarted opens the observation of one claimed import; done closes it with its
	// outcome (completed or failed), the reason of a failure and the error.
	ImportStarted(ctx context.Context) (run context.Context, done func(outcome, reason string, err error))
	// ImportsAbandoned counts the imports failed because their worker stopped.
	ImportsAbandoned(ctx context.Context, n int)
	// BundlePushed counts one pushed bundle by outcome (stored, unchanged, replayed, rejected,
	// failed) and, for the last two, reason.
	BundlePushed(ctx context.Context, outcome, reason string)
}
