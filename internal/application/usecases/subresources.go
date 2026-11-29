package usecases

import (
	"context"
	"slices"

	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

// The sub-resources of ADR 0006: resource-oriented successors of the RPC-style reads
// (/v1/impact, /v1/context-map?system=, /v1/resources/{type}/{id}) and the sub-collections v1 was
// missing. Each resolves the snapshot ONCE, answers <resource>-not-found for an unknown parent
// (never an empty list) and accepts every id the parent's own GET accepts (a message's catalog id,
// a channel's address).

// Collections are the REST collections whose items have sub-resources.
const (
	CollectionDomains  = "domains"
	CollectionSystems  = "systems"
	CollectionServices = "services"
	CollectionMessages = "messages"
	CollectionChannels = "channels"
	CollectionFlows    = "flows"
	CollectionEntities = "entities"
	CollectionOwners   = "owners"
)

// collectionTypes are the resource types an item of a collection can be, in resolution order.
var collectionTypes = map[string][]string{
	CollectionDomains:  {fleet.TypeDomain, fleet.TypeSubdomain},
	CollectionSystems:  {fleet.TypeSystem},
	CollectionServices: {fleet.TypeService},
	CollectionMessages: {"message"},
	CollectionChannels: {fleet.TypeChannel},
	CollectionFlows:    {fleet.TypeFlow},
	CollectionEntities: {fleet.TypeEntity},
	CollectionOwners:   {fleet.TypeUser, fleet.TypeTeam},
}

// resourceNames are the not-found names of each collection's items.
var resourceNames = map[string]string{CollectionDomains: "domain", CollectionSystems: "system",
	CollectionServices: "service", CollectionMessages: "message", CollectionChannels: "channel", CollectionFlows: "flow",
	CollectionEntities: "entity", CollectionOwners: "owner"}

// resolveItem finds the item id names in a collection.
func resolveItem(ix *fleet.Index, collection, id string) (fleet.Ref, error) {
	types, ok := collectionTypes[collection]
	if !ok {
		return fleet.Ref{}, &InvalidParameterError{Name: "collection", Reason: "has no sub-resources"}
	}
	id = canonicalID(ix, collection, id)
	for _, typ := range types {
		if r, ok := ix.Resolve(typ, id); ok {
			return r, nil
		}
	}
	return fleet.Ref{}, notFound(resourceNames[collection], id)
}

// canonicalID maps the aliases a collection's GET accepts onto the id: a message's catalog id and
// a channel's address.
func canonicalID(ix *fleet.Index, collection, id string) string {
	switch collection {
	case CollectionMessages:
		if _, ok := ix.Message(id); !ok {
			if mid, found := catalogMessage(ix, id); found {
				return mid
			}
		}
	case CollectionChannels:
		if _, ok := ix.Channel(id); !ok {
			for i := range ix.M.Channels {
				if ix.M.Channels[i].Address == id {
					return ix.M.Channels[i].ID
				}
			}
		}
	}
	return id
}

// item resolves the snapshot and one item of a collection.
func (s *Reader) item(ctx context.Context, sel, collection, id string) (*snapshot.Snapshot, *fleet.Index, fleet.Ref, error) {
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return nil, nil, fleet.Ref{}, err
	}
	r, err := resolveItem(ix, collection, id)
	return snap, ix, r, err
}

// Relationships answers the Resources table of one item of a collection (the successor of
// /v1/resources/{type}/{id}).
func (s *Reader) Relationships(ctx context.Context, sel, collection, id string) (ResourcesView, error) {
	snap, ix, r, err := s.item(ctx, sel, collection, id)
	if err != nil {
		return ResourcesView{}, err
	}
	return ResourcesView{Snapshot: refOf(snap), Resource: r, Items: ix.Resources(r)}, nil
}

// ImpactOf answers who depends on one system, service, message or channel (the successor of
// /v1/impact?target=).
func (s *Reader) ImpactOf(ctx context.Context, sel, collection, id string, depth int) (ImpactView, error) {
	switch collection {
	case CollectionSystems, CollectionServices, CollectionMessages, CollectionChannels:
	default:
		return ImpactView{}, &InvalidParameterError{Name: "collection", Reason: "has no impact"}
	}
	snap, _, r, err := s.item(ctx, sel, collection, id)
	if err != nil {
		return ImpactView{}, err
	}
	return s.Impact(ctx, snap.ID(), r.Key(), depth)
}

// SystemServices answers the services of one system.
func (s *Reader) SystemServices(ctx context.Context, sel, id string, f ServiceFilter) (List[fleet.Service], error) {
	snap, _, r, err := s.item(ctx, sel, CollectionSystems, id)
	if err != nil {
		return List[fleet.Service]{}, err
	}
	f.System = r.ID
	return s.ListServices(ctx, snap.ID(), f)
}

// SystemFindings answers the findings about one system.
func (s *Reader) SystemFindings(ctx context.Context, sel, id string, f FindingFilter) (List[fleet.Finding], error) {
	snap, _, r, err := s.item(ctx, sel, CollectionSystems, id)
	if err != nil {
		return List[fleet.Finding]{}, err
	}
	f.System = r.ID
	return s.ListFindings(ctx, snap.ID(), f)
}

// DomainSystems answers the systems of one domain or subdomain.
func (s *Reader) DomainSystems(ctx context.Context, sel, id string, f SystemFilter) (List[fleet.System], error) {
	snap, _, r, err := s.item(ctx, sel, CollectionDomains, id)
	if err != nil {
		return List[fleet.System]{}, err
	}
	f.Domain = r.ID
	return s.ListSystems(ctx, snap.ID(), f)
}

// OwnerSystems answers the systems a user or team owns directly.
func (s *Reader) OwnerSystems(ctx context.Context, sel, id string) (List[fleet.System], error) {
	snap, ix, r, err := s.item(ctx, sel, CollectionOwners, id)
	if err != nil {
		return List[fleet.System]{}, err
	}
	items := filter(ix.M.Systems, func(x *fleet.System) bool {
		return slices.ContainsFunc(x.Owners, func(o fleet.Ref) bool { return o.ID == r.ID })
	})
	return List[fleet.System]{Snapshot: refOf(snap), Items: items}, nil
}

// ChannelMessages answers the messages one channel transports (by kind, optionally).
func (s *Reader) ChannelMessages(ctx context.Context, sel, id, kind string) (List[fleet.Message], error) {
	if err := oneOf("kind", kind, messageKinds...); err != nil {
		return List[fleet.Message]{}, err
	}
	snap, _, r, err := s.item(ctx, sel, CollectionChannels, id)
	if err != nil {
		return List[fleet.Message]{}, err
	}
	return s.ListMessages(ctx, snap.ID(), MessageFilter{Channel: r.ID, Kind: kind})
}

// message resolves the snapshot and one message (by id or catalog id).
func (s *Reader) message(ctx context.Context, sel, id string) (*snapshot.Snapshot, *fleet.Message, error) {
	snap, ix, r, err := s.item(ctx, sel, CollectionMessages, id)
	if err != nil {
		return nil, nil, err
	}
	m, _ := ix.Message(r.ID)
	return snap, m, nil
}

// MessageVersions answers the versions one message carries, the current one marked latest.
func (s *Reader) MessageVersions(ctx context.Context, sel, id string) (MessageVersions, error) {
	snap, m, err := s.message(ctx, sel, id)
	if err != nil {
		return MessageVersions{}, err
	}
	items := make([]MessageVersion, 0, len(m.Versions))
	for _, v := range m.Versions { // a message's versions always hold its own version (fleet.newMessage)
		items = append(items, MessageVersion{Version: v, Latest: v == m.Version})
	}
	return MessageVersions{Message: m.Ref(), List: List[MessageVersion]{Snapshot: refOf(snap), Items: items}}, nil
}

// MessageProducers answers the services that send one message.
func (s *Reader) MessageProducers(ctx context.Context, sel, id string) (MessageParties, error) {
	return s.parties(ctx, sel, id, func(m *fleet.Message) []fleet.Ref { return m.Producers })
}

// MessageConsumers answers the services that receive one message.
func (s *Reader) MessageConsumers(ctx context.Context, sel, id string) (MessageParties, error) {
	return s.parties(ctx, sel, id, func(m *fleet.Message) []fleet.Ref { return m.Consumers })
}

func (s *Reader) parties(ctx context.Context, sel, id string, of func(*fleet.Message) []fleet.Ref) (MessageParties, error) {
	snap, m, err := s.message(ctx, sel, id)
	if err != nil {
		return MessageParties{}, err
	}
	items := append([]fleet.Ref{}, of(m)...)
	return MessageParties{Message: m.Ref(), List: List[fleet.Ref]{Snapshot: refOf(snap), Items: items}}, nil
}
