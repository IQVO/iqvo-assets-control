package usecases

import (
	"context"

	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// ADR 0012: the journeys, end-to-end stories over the flows with their hand-offs proven, read
// like every collection (REST and MCP through these same methods).

// CollectionJourneys is the REST collection of the journeys.
const CollectionJourneys = "journeys"

// ListJourneys answers every journey, in id order.
func (s *Reader) ListJourneys(ctx context.Context, sel string) (List[fleet.Journey], error) {
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return List[fleet.Journey]{}, err
	}
	return List[fleet.Journey]{Snapshot: refOf(snap), Items: filter(ix.M.Journeys, func(*fleet.Journey) bool { return true })}, nil
}

// GetJourney answers one journey.
func (s *Reader) GetJourney(ctx context.Context, sel, id string) (fleet.Journey, error) {
	_, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return fleet.Journey{}, err
	}
	if j, ok := ix.Journey(id); ok {
		return *j, nil
	}
	return fleet.Journey{}, notFound("journey", id)
}
