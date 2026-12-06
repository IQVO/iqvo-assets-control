package http

import (
	"net/http"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
)

// ADR 0015: the architecture explorer reads — the briefing of one element, the connection paths
// between two and the integration options of a system — cacheable like every snapshot read.

// exploreRoutes are the routes of the explorer reads.
func (h *Handler) exploreRoutes() map[string]http.HandlerFunc {
	svc := h.svc
	return map[string]http.HandlerFunc{
		"GET /v1/resources/{type}/{resourceId}/briefing": h.read(func(r *http.Request) (any, error) {
			return svc.Briefing(r.Context(), snapshotParam(r), r.PathValue("type"), r.PathValue("resourceId"))
		}),
		"GET /v1/paths": h.read(func(r *http.Request) (any, error) {
			maxHops, err := boundedInt(r, "maxHops", 1, 6)
			if err != nil {
				return nil, err
			}
			return svc.Paths(r.Context(), snapshotParam(r), q(r, "from"), q(r, "to"), maxHops)
		}),
		"GET /v1/systems/{systemId}/integration-options": h.read(func(r *http.Request) (any, error) {
			if r.URL.Query().Has("consumer") && q(r, "consumer") == "" {
				return nil, &usecases.InvalidParameterError{Name: "consumer", Reason: "must not be empty"}
			}
			return svc.IntegrationOptions(r.Context(), snapshotParam(r), r.PathValue("systemId"), q(r, "consumer"))
		}),
	}
}
