package http

import (
	"context"
	"net/http"
	"net/url"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// The resource-oriented sub-resources of ADR 0006: successors of the RPC-style reads, and the
// sub-collections v1 was missing. Each item URL is /v1/{collection}/{id}; its relationships, impact
// and context map hang below it, like its sub-collections.

// relationshipCollections are the collections whose items answer /relationships.
var relationshipCollections = []string{usecases.CollectionDomains, usecases.CollectionSystems,
	usecases.CollectionServices, usecases.CollectionMessages, usecases.CollectionChannels, usecases.CollectionFlows,
	usecases.CollectionEntities, usecases.CollectionOwners}

// impactCollections are the collections whose items answer /impact.
var impactCollections = []string{usecases.CollectionSystems, usecases.CollectionServices,
	usecases.CollectionMessages, usecases.CollectionChannels}

// itemParams are the path parameter names of each collection's item.
var itemParams = map[string]string{usecases.CollectionDomains: "domainId", usecases.CollectionSystems: "systemId",
	usecases.CollectionServices: "serviceId", usecases.CollectionMessages: "messageId",
	usecases.CollectionChannels: "channelId", usecases.CollectionFlows: "flowId", usecases.CollectionEntities: "entityId",
	usecases.CollectionOwners: "ownerId"}

// resourcesPage is a paged Resources table.
type resourcesPage struct{ usecases.ResourcesView }

func (p resourcesPage) nextLink() string {
	if p.Page == nil {
		return ""
	}
	return p.Page.Next
}

// messagePage is a message's sub-collection (versions, producers or consumers) with its links.
type messagePage[T any] struct {
	Message fleet.Ref `json:"message"`
	listPage[T]
}

// subresourceRoutes are the routes of every sub-resource.
func (h *Handler) subresourceRoutes() map[string]http.HandlerFunc {
	routes := map[string]http.HandlerFunc{}
	for _, c := range relationshipCollections {
		routes["GET /v1/"+c+"/{"+itemParams[c]+"}/relationships"] = h.relationships(c)
	}
	for _, c := range impactCollections {
		routes["GET /v1/"+c+"/{"+itemParams[c]+"}/impact"] = h.itemImpact(c)
	}
	svc := h.svc
	routes["GET /v1/systems/{systemId}/context-map"] = h.read(func(r *http.Request) (any, error) {
		return svc.ContextMap(r.Context(), snapshotParam(r), r.PathValue("systemId"))
	})
	routes["GET /v1/systems/{systemId}/services"] = listRoute(h, func(r *http.Request) (usecases.List[fleet.Service], error) {
		return svc.SystemServices(r.Context(), snapshotParam(r), r.PathValue("systemId"), usecases.ServiceFilter{Kind: q(r, "kind")})
	}, serviceSelf)
	routes["GET /v1/systems/{systemId}/findings"] = listRoute(h, func(r *http.Request) (usecases.List[fleet.Finding], error) {
		return svc.SystemFindings(r.Context(), snapshotParam(r), r.PathValue("systemId"), usecases.FindingFilter{
			Severity: q(r, "severity"), Code: q(r, "code"), Rule: q(r, "rule")})
	}, nil)
	routes["GET /v1/domains/{domainId}/systems"] = listRoute(h, func(r *http.Request) (usecases.List[fleet.System], error) {
		return svc.DomainSystems(r.Context(), snapshotParam(r), r.PathValue("domainId"), usecases.SystemFilter{
			Scope: q(r, "scope"), Q: q(r, "q")})
	}, systemSelf)
	routes["GET /v1/owners/{ownerId}/systems"] = listRoute(h, func(r *http.Request) (usecases.List[fleet.System], error) {
		return svc.OwnerSystems(r.Context(), snapshotParam(r), r.PathValue("ownerId"))
	}, systemSelf)
	routes["GET /v1/channels/{channelId}/messages"] = listRoute(h, func(r *http.Request) (usecases.List[fleet.Message], error) {
		return svc.ChannelMessages(r.Context(), snapshotParam(r), r.PathValue("channelId"), q(r, "kind"))
	}, messageSelf)
	routes["GET /v1/messages/{messageId}/versions"] = h.read(h.messageVersions)
	routes["GET /v1/messages/{messageId}/producers"] = h.read(h.messageParties(func(ctx context.Context, sel, id string) (usecases.MessageParties, error) {
		return svc.MessageProducers(ctx, sel, id)
	}))
	routes["GET /v1/messages/{messageId}/consumers"] = h.read(h.messageParties(func(ctx context.Context, sel, id string) (usecases.MessageParties, error) {
		return svc.MessageConsumers(ctx, sel, id)
	}))
	return routes
}

func (h *Handler) relationships(collection string) http.HandlerFunc {
	return h.read(func(r *http.Request) (any, error) {
		p, err := pageRequest(r)
		if err != nil {
			return nil, err
		}
		v, err := h.svc.Relationships(r.Context(), snapshotParam(r), collection, r.PathValue(itemParams[collection]))
		if err != nil {
			return nil, err
		}
		if v, err = usecases.PageResources(v, p); err != nil {
			return nil, err
		}
		v.Page = pageLinks(r, v.Page, v.NextCursor, v.Snapshot.ID)
		return resourcesPage{v}, nil
	})
}

func (h *Handler) itemImpact(collection string) http.HandlerFunc {
	return h.read(func(r *http.Request) (any, error) {
		depth, err := boundedInt(r, "depth", 1, 6)
		if err != nil {
			return nil, err
		}
		return h.svc.ImpactOf(r.Context(), snapshotParam(r), collection, r.PathValue(itemParams[collection]), depth)
	})
}

func (h *Handler) messageVersions(r *http.Request) (any, error) {
	p, err := pageRequest(r)
	if err != nil {
		return nil, err
	}
	v, err := h.svc.MessageVersions(r.Context(), snapshotParam(r), r.PathValue("messageId"))
	if err != nil {
		return nil, err
	}
	if v.List, err = usecases.PageList(v.List, p); err != nil {
		return nil, err
	}
	self := func(r *http.Request, x *usecases.MessageVersion) string {
		return itemPath(r, usecases.CollectionMessages, v.Message.ID) + "?version=" + url.QueryEscape(x.Version)
	}
	return messagePage[usecases.MessageVersion]{Message: v.Message, listPage: linkList(r, v.List, self)}, nil
}

type partiesRead func(ctx context.Context, sel, id string) (usecases.MessageParties, error)

func (h *Handler) messageParties(read partiesRead) reader {
	return func(r *http.Request) (any, error) {
		p, err := pageRequest(r)
		if err != nil {
			return nil, err
		}
		v, err := read(r.Context(), snapshotParam(r), r.PathValue("messageId"))
		if err != nil {
			return nil, err
		}
		if v.List, err = usecases.PageList(v.List, p); err != nil {
			return nil, err
		}
		return messagePage[fleet.Ref]{Message: v.Message, listPage: linkList(r, v.List, refSelf)}, nil
	}
}
