package http

import (
	"net/http"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// reader answers one read from a request.
type reader func(r *http.Request) (any, error)

// read serves a reader as a cacheable JSON representation (or its problem).
func (h *Handler) read(fn reader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v, err := fn(r)
		if err != nil {
			h.answer(w, r, nil, err)
			return
		}
		h.represent(w, r, v)
	}
}

// listRoute serves a snapshot-scoped list: opt-in cursor pagination (limit, cursor), self links on
// its items and on the page.
func listRoute[T any](h *Handler, list func(*http.Request) (usecases.List[T], error), self selfOf[T]) http.HandlerFunc {
	return h.read(func(r *http.Request) (any, error) {
		p, err := pageRequest(r)
		if err != nil {
			return nil, err
		}
		l, err := list(r)
		if err != nil {
			return nil, err
		}
		if l, err = usecases.PageList(l, p); err != nil {
			return nil, err
		}
		return linkList(r, l, self), nil
	})
}

func q(r *http.Request, name string) string { return r.URL.Query().Get(name) }

// The self links of the collections' items.
var (
	domainSelf  = byID(usecases.CollectionDomains, func(x *fleet.Domain) string { return x.ID })
	systemSelf  = byID(usecases.CollectionSystems, func(x *fleet.System) string { return x.ID })
	serviceSelf = byID(usecases.CollectionServices, func(x *fleet.Service) string { return x.ID })
	messageSelf = byID(usecases.CollectionMessages, func(x *fleet.Message) string { return x.ID })
	channelSelf = byID(usecases.CollectionChannels, func(x *fleet.Channel) string { return x.ID })
	flowSelf    = byID(usecases.CollectionFlows, func(x *fleet.Flow) string { return x.ID })
	entitySelf  = byID(usecases.CollectionEntities, func(x *fleet.Entity) string { return x.ID })
	ownerSelf   = byID(usecases.CollectionOwners, func(x *fleet.Owner) string { return x.ID })
	refSelf     = func(r *http.Request, x *fleet.Ref) string { return refPath(r, x.Type, x.ID) }
)

func systemFilter(r *http.Request) usecases.SystemFilter {
	return usecases.SystemFilter{Domain: q(r, "domain"), Scope: q(r, "scope"), Q: q(r, "q")}
}

func findingFilter(r *http.Request) usecases.FindingFilter {
	return usecases.FindingFilter{Severity: q(r, "severity"), Code: q(r, "code"), System: q(r, "system"), Rule: q(r, "rule")}
}

// collectionRoutes are the list and detail routes of every resource collection.
func (h *Handler) collectionRoutes() map[string]http.HandlerFunc {
	svc := h.svc
	return map[string]http.HandlerFunc{
		"GET /v1/domains": listRoute(h, func(r *http.Request) (usecases.List[fleet.Domain], error) {
			return svc.ListDomains(r.Context(), snapshotParam(r))
		}, domainSelf),
		"GET /v1/domains/{domainId}": h.read(func(r *http.Request) (any, error) {
			return svc.GetDomain(r.Context(), snapshotParam(r), r.PathValue("domainId"))
		}),
		"GET /v1/systems": listRoute(h, func(r *http.Request) (usecases.List[fleet.System], error) {
			return svc.ListSystems(r.Context(), snapshotParam(r), systemFilter(r))
		}, systemSelf),
		"GET /v1/systems/{systemId}": h.read(func(r *http.Request) (any, error) {
			return svc.GetSystem(r.Context(), snapshotParam(r), r.PathValue("systemId"))
		}),
		"GET /v1/services": listRoute(h, func(r *http.Request) (usecases.List[fleet.Service], error) {
			return svc.ListServices(r.Context(), snapshotParam(r), usecases.ServiceFilter{System: q(r, "system"),
				Domain: q(r, "domain"), Kind: q(r, "kind")})
		}, serviceSelf),
		"GET /v1/services/{serviceId}": h.read(func(r *http.Request) (any, error) {
			return svc.GetService(r.Context(), snapshotParam(r), r.PathValue("serviceId"))
		}),
		"GET /v1/messages": listRoute(h, func(r *http.Request) (usecases.List[fleet.Message], error) {
			return svc.ListMessages(r.Context(), snapshotParam(r), usecases.MessageFilter{Kind: q(r, "kind"), Domain: q(r, "domain"),
				System: q(r, "system"), Service: q(r, "service"), Channel: q(r, "channel"), Q: q(r, "q")})
		}, messageSelf),
		"GET /v1/messages/{messageId}": h.read(func(r *http.Request) (any, error) {
			return svc.GetMessage(r.Context(), snapshotParam(r), r.PathValue("messageId"), q(r, "version"))
		}),
		"GET /v1/channels": listRoute(h, func(r *http.Request) (usecases.List[fleet.Channel], error) {
			return svc.ListChannels(r.Context(), snapshotParam(r))
		}, channelSelf),
		"GET /v1/channels/{channelId}": h.read(func(r *http.Request) (any, error) {
			return svc.GetChannel(r.Context(), snapshotParam(r), r.PathValue("channelId"))
		}),
		"GET /v1/flows": listRoute(h, func(r *http.Request) (usecases.List[fleet.Flow], error) {
			return svc.ListFlows(r.Context(), snapshotParam(r))
		}, flowSelf),
		"GET /v1/flows/{flowId}": h.read(func(r *http.Request) (any, error) {
			return svc.GetFlow(r.Context(), snapshotParam(r), r.PathValue("flowId"))
		}),
		"GET /v1/entities": listRoute(h, func(r *http.Request) (usecases.List[fleet.Entity], error) {
			return svc.ListEntities(r.Context(), snapshotParam(r))
		}, entitySelf),
		"GET /v1/entities/{entityId}": h.read(func(r *http.Request) (any, error) {
			return svc.GetEntity(r.Context(), snapshotParam(r), r.PathValue("entityId"))
		}),
		"GET /v1/owners": listRoute(h, func(r *http.Request) (usecases.List[fleet.Owner], error) {
			return svc.ListOwners(r.Context(), snapshotParam(r))
		}, ownerSelf),
		"GET /v1/owners/{ownerId}": h.read(func(r *http.Request) (any, error) {
			return svc.GetOwner(r.Context(), snapshotParam(r), r.PathValue("ownerId"))
		}),
		"GET /v1/findings": listRoute(h, func(r *http.Request) (usecases.List[fleet.Finding], error) {
			return svc.ListFindings(r.Context(), snapshotParam(r), findingFilter(r))
		}, nil),
	}
}

func (h *Handler) resources(r *http.Request) (any, error) {
	return h.svc.Resources(r.Context(), snapshotParam(r), r.PathValue("type"), r.PathValue("resourceId"))
}

func (h *Handler) graph(r *http.Request) (any, error) {
	depth, err := boundedInt(r, "depth", 1, 3)
	if err != nil {
		return nil, err
	}
	return h.svc.Graph(r.Context(), snapshotParam(r), usecases.GraphParams{Lens: q(r, "lens"), Focus: q(r, "focus"),
		Detail: q(r, "detail"), Depth: depth, Types: csv(r, "types"), Provenances: csv(r, "provenance"), Streams: csv(r, "streams")})
}

func (h *Handler) contextMap(r *http.Request) (any, error) {
	return h.svc.ContextMap(r.Context(), snapshotParam(r), q(r, "system"))
}

func (h *Handler) impact(r *http.Request) (any, error) {
	depth, err := boundedInt(r, "depth", 1, 6)
	if err != nil {
		return nil, err
	}
	return h.svc.Impact(r.Context(), snapshotParam(r), q(r, "target"), depth)
}

func (h *Handler) search(r *http.Request) (any, error) {
	return h.svc.Search(r.Context(), snapshotParam(r), q(r, "q"))
}
