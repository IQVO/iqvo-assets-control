package usecases

import (
	"errors"
	"fmt"
	"sync"

	"github.com/IQVO/iqvo-assets-control/internal/application/ports"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// Reader answers every read of a completed snapshot: the REST API reads through the Service that
// embeds it, and the read-only MCP server (cmd/mcp) through a Reader alone, so both surfaces serve
// the SAME use cases. A Reader holds no write port: it cannot import, push or prune.
type Reader struct {
	snaps  ports.SnapshotReader
	models ports.ModelReader
	// specs serves the specification documents: the model reader, when it implements the port.
	specs ports.SpecificationReader
	mu    sync.Mutex
	cache map[string]*fleet.Index
	order []string
}

// NewReader builds the read side over the snapshot reads and the model reader.
func NewReader(snaps ports.SnapshotReader, models ports.ModelReader) (*Reader, error) {
	if snaps == nil || models == nil {
		return nil, errors.New("usecases: the reader needs the snapshot reads and the model reader")
	}
	return newReader(snaps, models), nil
}

func newReader(snaps ports.SnapshotReader, models ports.ModelReader) *Reader {
	r := &Reader{snaps: snaps, models: models, cache: map[string]*fleet.Index{}}
	r.specs, _ = models.(ports.SpecificationReader)
	return r
}

// cacheSize is how many immutable models the service keeps in memory.
const cacheSize = 4

// cached returns the indexed model of a completed snapshot, loading it once.
func (s *Reader) cached(id string, load func() (*fleet.Model, error)) (*fleet.Index, error) {
	s.mu.Lock()
	if ix, ok := s.cache[id]; ok {
		s.mu.Unlock()
		return ix, nil
	}
	s.mu.Unlock()
	m, err := load()
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, fmt.Errorf("the model of snapshot %s is missing", id)
	}
	ix := fleet.NewIndex(m)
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
