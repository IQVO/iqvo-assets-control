package http

import (
	"net/http"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
)

// reader answers one read from a request.
type reader func(r *http.Request) (any, error)

// read serves a reader as JSON (or its problem).
func (h *Handler) read(fn reader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v, err := fn(r)
		h.answer(w, r, v, err)
	}
}

// collectionRoutes are the list and detail routes of every resource collection.
func (h *Handler) collectionRoutes() map[string]http.HandlerFunc {
	svc := h.svc
	q := func(r *http.Request, name string) string { return r.URL.Query().Get(name) }
	return map[string]http.HandlerFunc{
		"GET /v1/domains": h.read(func(r *http.Request) (any, error) { return svc.ListDomains(r.Context(), snapshotParam(r)) }),
		"GET /v1/domains/{domainId}": h.read(func(r *http.Request) (any, error) {
			return svc.GetDomain(r.Context(), snapshotParam(r), r.PathValue("domainId"))
		}),
		"GET /v1/systems": h.read(func(r *http.Request) (any, error) {
			return svc.ListSystems(r.Context(), snapshotParam(r), usecases.SystemFilter{Domain: q(r, "domain"), Scope: q(r, "scope"), Q: q(r, "q")})
		}),
		"GET /v1/systems/{systemId}": h.read(func(r *http.Request) (any, error) {
			return svc.GetSystem(r.Context(), snapshotParam(r), r.PathValue("systemId"))
		}),
		"GET /v1/services": h.read(func(r *http.Request) (any, error) {
			return svc.ListServices(r.Context(), snapshotParam(r), usecases.ServiceFilter{System: q(r, "system"), Domain: q(r, "domain"),
				Kind: q(r, "kind")})
		}),
		"GET /v1/services/{serviceId}": h.read(func(r *http.Request) (any, error) {
			return svc.GetService(r.Context(), snapshotParam(r), r.PathValue("serviceId"))
		}),
		"GET /v1/messages": h.read(func(r *http.Request) (any, error) {
			return svc.ListMessages(r.Context(), snapshotParam(r), usecases.MessageFilter{Kind: q(r, "kind"), Domain: q(r, "domain"),
				System: q(r, "system"), Service: q(r, "service"), Channel: q(r, "channel"), Q: q(r, "q")})
		}),
		"GET /v1/messages/{messageId}": h.read(func(r *http.Request) (any, error) {
			return svc.GetMessage(r.Context(), snapshotParam(r), r.PathValue("messageId"), q(r, "version"))
		}),
		"GET /v1/channels": h.read(func(r *http.Request) (any, error) { return svc.ListChannels(r.Context(), snapshotParam(r)) }),
		"GET /v1/channels/{channelId}": h.read(func(r *http.Request) (any, error) {
			return svc.GetChannel(r.Context(), snapshotParam(r), r.PathValue("channelId"))
		}),
		"GET /v1/flows": h.read(func(r *http.Request) (any, error) { return svc.ListFlows(r.Context(), snapshotParam(r)) }),
		"GET /v1/flows/{flowId}": h.read(func(r *http.Request) (any, error) {
			return svc.GetFlow(r.Context(), snapshotParam(r), r.PathValue("flowId"))
		}),
		"GET /v1/entities": h.read(func(r *http.Request) (any, error) { return svc.ListEntities(r.Context(), snapshotParam(r)) }),
		"GET /v1/entities/{entityId}": h.read(func(r *http.Request) (any, error) {
			return svc.GetEntity(r.Context(), snapshotParam(r), r.PathValue("entityId"))
		}),
		"GET /v1/owners": h.read(func(r *http.Request) (any, error) { return svc.ListOwners(r.Context(), snapshotParam(r)) }),
		"GET /v1/owners/{ownerId}": h.read(func(r *http.Request) (any, error) {
			return svc.GetOwner(r.Context(), snapshotParam(r), r.PathValue("ownerId"))
		}),
	}
}

func (h *Handler) resources(r *http.Request) (any, error) {
	return h.svc.Resources(r.Context(), snapshotParam(r), r.PathValue("type"), r.PathValue("resourceId"))
}

func (h *Handler) graph(r *http.Request) (any, error) {
	depth, err := intParam(r, "depth")
	if err != nil {
		return nil, err
	}
	q := r.URL.Query()
	return h.svc.Graph(r.Context(), snapshotParam(r), usecases.GraphParams{Lens: q.Get("lens"), Focus: q.Get("focus"),
		Detail: q.Get("detail"), Depth: depth, Types: csv(r, "types"), Provenances: csv(r, "provenance"), Streams: csv(r, "streams")})
}

func (h *Handler) contextMap(r *http.Request) (any, error) {
	return h.svc.ContextMap(r.Context(), snapshotParam(r), r.URL.Query().Get("system"))
}

func (h *Handler) impact(r *http.Request) (any, error) {
	depth, err := intParam(r, "depth")
	if err != nil {
		return nil, err
	}
	return h.svc.Impact(r.Context(), snapshotParam(r), r.URL.Query().Get("target"), depth)
}

func (h *Handler) listFindings(r *http.Request) (any, error) {
	q := r.URL.Query()
	return h.svc.ListFindings(r.Context(), snapshotParam(r), usecases.FindingFilter{Severity: q.Get("severity"),
		Code: q.Get("code"), System: q.Get("system")})
}

func (h *Handler) search(r *http.Request) (any, error) {
	return h.svc.Search(r.Context(), snapshotParam(r), r.URL.Query().Get("q"))
}
