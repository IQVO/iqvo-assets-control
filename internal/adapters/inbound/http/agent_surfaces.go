package http

import (
	"net/http"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// ADR 0010: the agent surfaces (MCP tools and A2A skills of the release bundles, with their
// authority level), read-only like every collection.

var agentSurfaceSelf = byID(usecases.CollectionAgentSurfaces, func(x *fleet.AgentSurface) string { return x.ID })

func surfaceFilter(r *http.Request) usecases.SurfaceFilter {
	return usecases.SurfaceFilter{System: q(r, "system"), Domain: q(r, "domain"), Kind: q(r, "kind"), Authority: q(r, "authority"), Q: q(r, "q")}
}

// agentSurfaceRoutes are the routes of the agent surfaces.
func (h *Handler) agentSurfaceRoutes() map[string]http.HandlerFunc {
	svc := h.svc
	return map[string]http.HandlerFunc{
		"GET /v1/agent-surfaces": listRoute(h, func(r *http.Request) (usecases.List[fleet.AgentSurface], error) {
			return svc.ListAgentSurfaces(r.Context(), snapshotParam(r), surfaceFilter(r))
		}, agentSurfaceSelf),
		"GET /v1/agent-surfaces/{surfaceId}": h.read(func(r *http.Request) (any, error) {
			return svc.GetAgentSurface(r.Context(), snapshotParam(r), r.PathValue("surfaceId"))
		}),
	}
}
