package memory

import (
	"context"

	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// ListSpecifications returns the specification references of a system in a stored model
// (ports.SpecificationReader).
func (s *Store) ListSpecifications(_ context.Context, snapshotID, systemID string) ([]fleet.SpecificationRef, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []fleet.SpecificationRef{}
	for _, r := range s.models[snapshotID].Specifications {
		if r.System == systemID {
			out = append(out, r)
		}
	}
	return out, nil
}

// ReadDocument returns the stored document with the digest from any stored model.
func (s *Store) ReadDocument(_ context.Context, sha256 string) (fleet.SpecificationDocument, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.models {
		for _, d := range m.Documents {
			if d.SHA256 == sha256 {
				return d, true, nil
			}
		}
	}
	return fleet.SpecificationDocument{}, false, nil
}
