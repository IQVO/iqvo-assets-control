package mcp

import (
	"context"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// relationFilters are the relations list_related answers per parent collection and the filters
// each takes (the REST sub-collections' query parameters). Every collection answers relationships.
var relationFilters = map[string]map[string][]string{
	usecases.CollectionSystems:    {"services": {"kind"}, "findings": {"severity", "code", "rule"}},
	usecases.CollectionDomains:    {"systems": {"scope", "q"}},
	usecases.CollectionOwners:     {"systems": {}},
	usecases.CollectionChannels:   {"messages": {"kind"}},
	usecases.CollectionMessages:   {"versions": {}, "producers": {}, "consumers": {}},
	usecases.CollectionServices:   {"containers": {"kind"}, "interfaces": {}},
	usecases.CollectionContainers: {}, usecases.CollectionFlows: {}, usecases.CollectionEntities: {},
}

// relatedArgs is a validated list_related call.
type relatedArgs struct {
	collection, id, relation, sel string
	f                             map[string]string
	p                             usecases.PageRequest
}

func (d Deps) listRelated(ctx context.Context, in listRelatedInput) (relatedPage, error) {
	a, err := relatedCall(in)
	if err != nil {
		return relatedPage{}, err
	}
	out, err := d.readRelated(ctx, a)
	if err != nil {
		return relatedPage{}, mapError(ctx, err)
	}
	out.Collection, out.ID, out.Relation = a.collection, a.id, a.relation
	return out, nil
}

// relatedCall validates a list_related call: the collection, the relation it has, the filters that
// relation takes, the ids and the page.
func relatedCall(in listRelatedInput) (relatedArgs, error) {
	a := relatedArgs{collection: strings.TrimSpace(in.Collection), relation: strings.TrimSpace(in.Relation)}
	relations, ok := relationFilters[a.collection]
	if !ok {
		return a, invalid("collection", "must be one of "+strings.Join(sortedKeys(relationFilters), ", "))
	}
	allowed, ok := relations[a.relation]
	if !ok && a.relation != "relationships" {
		names := append(sortedKeys(relations), "relationships")
		return a, invalid("relation", a.collection+" has "+strings.Join(names, ", "))
	}
	var err error
	if a.sel, a.id, err = selectorAndID(in.Snapshot, "id", in.ID); err != nil {
		return a, err
	}
	a.f = map[string]string{"kind": strings.TrimSpace(in.Kind), "severity": strings.TrimSpace(in.Severity),
		"code": strings.TrimSpace(in.Code), "rule": strings.TrimSpace(in.Rule), "scope": strings.TrimSpace(in.Scope), "q": strings.TrimSpace(in.Q)}
	if err := onlyFilters(a.collection+"/"+a.relation, allowed, a.f); err != nil {
		return a, err
	}
	if a.p, err = pageRequest(in.pageArgs); err != nil {
		return a, mapError(context.Background(), err)
	}
	return a, nil
}

// relatedList pages a sub-collection into a relatedPage.
func relatedList[T any](of *fleet.Ref, l usecases.List[T], err error, p usecases.PageRequest) (relatedPage, error) {
	if err == nil {
		l, err = usecases.PageList(l, p)
	}
	if err != nil {
		return relatedPage{}, err
	}
	return relatedPage{Of: of, Snapshot: &l.Snapshot, Items: asItems(l.Items), NextCursor: l.NextCursor, Page: l.Page}, nil
}

func (d Deps) readRelated(ctx context.Context, a relatedArgs) (relatedPage, error) {
	r, f := d.Reads, a.f
	switch a.collection + "/" + a.relation {
	case "systems/services":
		l, err := r.SystemServices(ctx, a.sel, a.id, usecases.ServiceFilter{Kind: f["kind"]})
		return relatedList(nil, l, err, a.p)
	case "systems/findings":
		l, err := r.SystemFindings(ctx, a.sel, a.id, usecases.FindingFilter{Severity: f["severity"], Code: f["code"], Rule: f["rule"]})
		return relatedList(nil, l, err, a.p)
	case "domains/systems":
		l, err := r.DomainSystems(ctx, a.sel, a.id, usecases.SystemFilter{Scope: f["scope"], Q: f["q"]})
		return relatedList(nil, l, err, a.p)
	case "owners/systems":
		l, err := r.OwnerSystems(ctx, a.sel, a.id)
		return relatedList(nil, l, err, a.p)
	case "channels/messages":
		l, err := r.ChannelMessages(ctx, a.sel, a.id, f["kind"])
		return relatedList(nil, l, err, a.p)
	case "services/containers":
		l, err := r.ServiceContainers(ctx, a.sel, a.id, usecases.ContainerFilter{Kind: f["kind"]})
		return relatedList(nil, l, err, a.p)
	case "services/interfaces":
		v, err := r.ServiceInterfaces(ctx, a.sel, a.id)
		return relatedList(&v.Service, v.List, err, a.p)
	case "messages/versions":
		v, err := r.MessageVersions(ctx, a.sel, a.id)
		return relatedList(&v.Message, v.List, err, a.p)
	case "messages/producers":
		v, err := r.MessageProducers(ctx, a.sel, a.id)
		return relatedList(&v.Message, v.List, err, a.p)
	case "messages/consumers":
		v, err := r.MessageConsumers(ctx, a.sel, a.id)
		return relatedList(&v.Message, v.List, err, a.p)
	}
	return d.relationships(ctx, a)
}

// relationships pages the Resources table of one item.
func (d Deps) relationships(ctx context.Context, a relatedArgs) (relatedPage, error) {
	v, err := d.Reads.Relationships(ctx, a.sel, a.collection, a.id)
	if err == nil {
		v, err = usecases.PageResources(v, a.p)
	}
	if err != nil {
		return relatedPage{}, err
	}
	return relatedPage{Of: &v.Resource, Snapshot: &v.Snapshot, Items: asItems(v.Items), NextCursor: v.NextCursor, Page: v.Page}, nil
}
