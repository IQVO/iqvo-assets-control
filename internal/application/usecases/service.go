// Package usecases holds the application services of iqvo-assets-control: the import pipeline
// (request, claim, fetch, build, evaluate, persist in one transaction, prune), pushed bundles and
// every read the REST API and the MCP server serve.
package usecases

import (
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/IQVO/iqvo-assets-control/internal/application/ports"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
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
	Snapshots  ports.SnapshotRepository
	Landscapes ports.LandscapeReader
	Fetcher    ports.SourceFetcher
	Registry   ports.ApplicationRegistry
	Bundles    ports.BundleStore
	Decoder    ports.DocumentDecoder
	Clock      ports.Clock
	IDs        ports.IDs
	Log        *slog.Logger
}

// Service is the application service.
type Service struct {
	cfg   Config
	d     Deps
	mu    sync.Mutex
	cache map[string]*indexed
	order []string
}

// cacheSize is how many immutable landscapes the service keeps in memory.
const cacheSize = 4

// New builds the service.
func New(cfg Config, d Deps) (*Service, error) {
	if d.Snapshots == nil || d.Landscapes == nil || d.Fetcher == nil || d.Registry == nil || d.Bundles == nil ||
		d.Decoder == nil || d.Clock == nil || d.IDs == nil {
		return nil, errors.New("usecases: every dependency is required")
	}
	if cfg.Retention < 1 {
		return nil, errors.New("usecases: retention must keep at least one snapshot")
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	return &Service{cfg: cfg, d: d, cache: map[string]*indexed{}}, nil
}

// cached returns the indexed landscape of a completed snapshot, loading it once.
func (s *Service) cached(id string, load func() (*landscape.Landscape, error)) (*indexed, error) {
	s.mu.Lock()
	if ix, ok := s.cache[id]; ok {
		s.mu.Unlock()
		return ix, nil
	}
	s.mu.Unlock()
	l, err := load()
	if err != nil {
		return nil, err
	}
	if l == nil {
		return nil, fmt.Errorf("the landscape of snapshot %s is missing", id)
	}
	ix := newIndexed(l)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.cache[id]; !ok {
		s.cache[id] = ix
		s.order = append(s.order, id)
		if len(s.order) > cacheSize {
			delete(s.cache, s.order[0])
			s.order = s.order[1:]
		}
	}
	return s.cache[id], nil
}
