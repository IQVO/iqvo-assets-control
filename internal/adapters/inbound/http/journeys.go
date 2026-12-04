package http

import (
	"net/http"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// ADR 0012: the journeys, read-only like every collection.

var journeySelf = byID(usecases.CollectionJourneys, func(x *fleet.Journey) string { return x.ID })

// journeyRoutes are the routes of the journeys.
func (h *Handler) journeyRoutes() map[string]http.HandlerFunc {
	svc := h.svc
	return map[string]http.HandlerFunc{
		"GET /v1/journeys": listRoute(h, func(r *http.Request) (usecases.List[fleet.Journey], error) {
			return svc.ListJourneys(r.Context(), snapshotParam(r))
		}, journeySelf),
		"GET /v1/journeys/{journeyId}": h.read(func(r *http.Request) (any, error) {
			return svc.GetJourney(r.Context(), snapshotParam(r), r.PathValue("journeyId"))
		}),
	}
}
