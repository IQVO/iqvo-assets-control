// Package usecases holds the application services of iqvo-assets-control: the import pipeline
// (request, claim, fetch, build, evaluate, persist in one transaction, prune), pushed bundles and
// every read the REST API and the MCP server serve.
package usecases

import (
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/IQVO/iqvo-assets-control/internal/application/ports"
)

// Errors the inbound adapters map to problems.
var (
	ErrSnapshotNotFound     = errors.New("snapshot not found")
	ErrSnapshotNotCompleted = errors.New("snapshot is not completed")
	ErrBundleVersionExists  = errors.New("bundle version already stored with another content")
	ErrIdempotencyKeyReused = errors.New("idempotency key was already used with another request")
)

// NotFoundError is a resource missing from the snapshot.
type NotFoundError struct {
	Resource string
	ID       string
}

func (e *NotFoundError) Error() string { return fmt.Sprintf("%s %q not found", e.Resource, e.ID) }

// InvalidParameterError is a malformed query parameter.
type InvalidParameterError struct {
	Name   string
	Reason string
}

func (e *InvalidParameterError) Error() string { return e.Name + ": " + e.Reason }

// Config tunes the service.
type Config struct {
	// Retention is how many completed snapshots are kept (SNAPSHOT_RETENTION).
	Retention int
	// StaleAfter fails an importing snapshot that started longer ago (a crashed worker).
	StaleAfter time.Duration
	// RetryBackoff is the minimum wait after a failed import before a scheduled retry.
	RetryBackoff time.Duration
	// ImportTimeout bounds one import.
	ImportTimeout time.Duration
}

// DefaultConfig is the configuration of ADR 0003.
func DefaultConfig() Config {
	return Config{Retention: 50, StaleAfter: 30 * time.Minute, RetryBackoff: 15 * time.Minute, ImportTimeout: 15 * time.Minute}
}

// Deps are the ports the service drives.
type Deps struct {
	Snapshots ports.SnapshotRepository
	Models    ports.ModelReader
	Fetcher   ports.SourceFetcher
	// Charts and Renderer derive the containers of the services from their Helm charts (ADR
	// 0009); without both an import derives none.
	Charts   ports.ChartFetcher
	Renderer ports.ChartRenderer
	// Decisions reads the decision records (ADR 0016); without it a snapshot holds none. A failed
	// read never fails the import.
	Decisions ports.DecisionFetcher
	Registry  ports.ApplicationRegistry
	Bundles   ports.BundleStore
	Decoder   ports.DocumentDecoder
	Clock     ports.Clock
	IDs       ports.IDs
	Log       *slog.Logger
	// Observer records import and push telemetry; nil records nothing.
	Observer ports.ImportObserver
}

// Service is the application service: the import pipeline and pushed bundles, plus every read
// (its Reader).
type Service struct {
	*Reader
	cfg      Config
	d        Deps
	requests *SnapshotRequester
}

// New builds the service.
func New(cfg Config, d Deps) (*Service, error) {
	if d.Snapshots == nil || d.Models == nil || d.Fetcher == nil || d.Registry == nil || d.Bundles == nil ||
		d.Decoder == nil || d.Clock == nil || d.IDs == nil {
		return nil, errors.New("usecases: every dependency is required")
	}
	if cfg.Retention < 1 {
		return nil, errors.New("usecases: retention must keep at least one snapshot")
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.Observer == nil {
		d.Observer = noObserver{}
	}
	return &Service{Reader: newReader(d.Snapshots, d.Models), cfg: cfg, d: d,
		requests: &SnapshotRequester{queue: d.Snapshots, clock: d.Clock, ids: d.IDs}}, nil
}
