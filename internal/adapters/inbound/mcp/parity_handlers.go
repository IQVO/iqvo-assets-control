package mcp

import (
	"cmp"
	"context"
	"slices"
	"sort"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// The collections list_resources reads and the filters each one takes (REST's query parameters).
var collectionFilters = map[string][]string{
	usecases.CollectionDomains: {}, usecases.CollectionSystems: {"domain", "scope", "q"},
	usecases.CollectionServices: {"system", "domain", "kind"}, usecases.CollectionContainers: {"system", "service", "kind"},
	usecases.CollectionMessages: {"kind", "domain", "system", "service", "channel", "q"},
	usecases.CollectionChannels: {}, usecases.CollectionFlows: {}, usecases.CollectionEntities: {},
	usecases.CollectionOwners: {}, "findings": {"severity", "code", "system", "rule"}, "snapshots": {},
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// onlyFilters refuses a filter the collection (or relation) does not take, and any bad argument.
func onlyFilters(of string, allowed []string, given map[string]string) error {
	for _, name := range sortedKeys(given) {
		v := given[name]
		if err := optionalID(name, v); err != nil {
			return err
		}
		if v != "" && !slices.Contains(allowed, name) {
			return invalid(name, "does not filter "+of)
		}
	}
	return nil
}

// pageRequest validates limit and cursor.
func pageRequest(p pageArgs) (usecases.PageRequest, error) {
	if err := optionalID("cursor", p.Cursor); err != nil {
		return usecases.PageRequest{}, err
	}
	return usecases.NewPageRequest(p.Limit, strings.TrimSpace(p.Cursor))
}

// asItems widens a page of T into the tool's item list.
func asItems[T any](items []T) []any {
	out := make([]any, len(items))
	for i := range items {
		out[i] = items[i]
	}
	return out
}

// listPage pages a snapshot-scoped list into a resourcePage.
func listPage[T any](collection string, l usecases.List[T], err error, p usecases.PageRequest) (resourcePage, error) {
	if err == nil {
		l, err = usecases.PageList(l, p)
	}
	if err != nil {
		return resourcePage{}, err
	}
	return resourcePage{Collection: collection, Snapshot: &l.Snapshot, Items: asItems(l.Items), NextCursor: l.NextCursor, Page: l.Page}, nil
}

func (d Deps) listResources(ctx context.Context, in listResourcesInput) (resourcePage, error) {
	c := strings.TrimSpace(in.Collection)
	allowed, ok := collectionFilters[c]
	if !ok {
		return resourcePage{}, invalid("collection", "must be one of "+strings.Join(sortedKeys(collectionFilters), ", "))
	}
	sel, err := snapshotOf(in.Snapshot)
	if err != nil {
		return resourcePage{}, err
	}
	f := map[string]string{"domain": in.Domain, "system": in.System, "service": in.Service, "channel": in.Channel,
		"scope": in.Scope, "kind": in.Kind, "severity": in.Severity, "code": in.Code, "rule": in.Rule, "q": in.Q}
	for k, v := range f {
		f[k] = strings.TrimSpace(v)
	}
	if err := onlyFilters(c, allowed, f); err != nil {
		return resourcePage{}, err
	}
	p, err := pageRequest(in.pageArgs)
	if err != nil {
		return resourcePage{}, mapError(ctx, err)
	}
	out, err := d.readCollection(ctx, c, sel, f, p)
	if err != nil {
		return resourcePage{}, mapError(ctx, err)
	}
	return out, nil
}

// readCollection reads one page of a collection with its filters.
func (d Deps) readCollection(ctx context.Context, c, sel string, f map[string]string, p usecases.PageRequest) (resourcePage, error) {
	r := d.Reads
	switch c {
	case usecases.CollectionDomains:
		l, err := r.ListDomains(ctx, sel)
		return listPage(c, l, err, p)
	case usecases.CollectionSystems:
		l, err := r.ListSystems(ctx, sel, usecases.SystemFilter{Domain: f["domain"], Scope: f["scope"], Q: f["q"]})
		return listPage(c, l, err, p)
	case usecases.CollectionServices:
		l, err := r.ListServices(ctx, sel, usecases.ServiceFilter{System: f["system"], Domain: f["domain"], Kind: f["kind"]})
		return listPage(c, l, err, p)
	case usecases.CollectionContainers:
		l, err := r.ListContainers(ctx, sel, usecases.ContainerFilter{System: f["system"], Service: f["service"], Kind: f["kind"]})
		return listPage(c, l, err, p)
	case usecases.CollectionMessages:
		l, err := r.ListMessages(ctx, sel, usecases.MessageFilter{Kind: f["kind"], Domain: f["domain"], System: f["system"],
			Service: f["service"], Channel: f["channel"], Q: f["q"]})
		return listPage(c, l, err, p)
	case usecases.CollectionChannels:
		l, err := r.ListChannels(ctx, sel)
		return listPage(c, l, err, p)
	case usecases.CollectionFlows:
		l, err := r.ListFlows(ctx, sel)
		return listPage(c, l, err, p)
	case usecases.CollectionEntities:
		l, err := r.ListEntities(ctx, sel)
		return listPage(c, l, err, p)
	case usecases.CollectionOwners:
		l, err := r.ListOwners(ctx, sel)
		return listPage(c, l, err, p)
	case "findings":
		l, err := r.ListFindings(ctx, sel, usecases.FindingFilter{Severity: f["severity"], Code: f["code"], System: f["system"], Rule: f["rule"]})
		return listPage(c, l, err, p)
	}
	return d.snapshotPage(ctx, p)
}

func (d Deps) snapshotPage(ctx context.Context, p usecases.PageRequest) (resourcePage, error) {
	all, err := d.Reads.ListSnapshots(ctx)
	if err != nil {
		return resourcePage{}, err
	}
	l, err := usecases.PageSnapshots(all, p)
	if err != nil {
		return resourcePage{}, err
	}
	return resourcePage{Collection: "snapshots", Items: asItems(l.Items), NextCursor: l.NextCursor, Page: l.Page}, nil
}

// itemCollections are the collections get_resource reads.
var itemCollections = []string{usecases.CollectionDomains, usecases.CollectionSystems, usecases.CollectionServices,
	usecases.CollectionContainers, usecases.CollectionMessages, usecases.CollectionChannels, usecases.CollectionFlows, usecases.CollectionEntities,
	usecases.CollectionOwners, "snapshots"}

func (d Deps) getResource(ctx context.Context, in getResourceInput) (resourcePayload, error) {
	c := strings.TrimSpace(in.Collection)
	if !slices.Contains(itemCollections, c) {
		return resourcePayload{}, invalid("collection", "must be one of "+strings.Join(itemCollections, ", "))
	}
	sel, id, err := selectorAndID(in.Snapshot, "id", in.ID)
	if err != nil {
		return resourcePayload{}, err
	}
	version := strings.TrimSpace(in.Version)
	if err := optionalID("version", version); err != nil {
		return resourcePayload{}, err
	}
	if version != "" && c != usecases.CollectionMessages {
		return resourcePayload{}, invalid("version", "does not filter "+c)
	}
	v, err := d.readItem(ctx, c, sel, id, version)
	if err != nil {
		return resourcePayload{}, mapError(ctx, err)
	}
	return resourcePayload{Collection: c, Resource: v}, nil
}

func (d Deps) readItem(ctx context.Context, c, sel, id, version string) (any, error) {
	r := d.Reads
	switch c {
	case usecases.CollectionDomains:
		return r.GetDomain(ctx, sel, id)
	case usecases.CollectionSystems:
		return r.GetSystem(ctx, sel, id)
	case usecases.CollectionServices:
		return r.GetService(ctx, sel, id)
	case usecases.CollectionContainers:
		return r.GetContainer(ctx, sel, id)
	case usecases.CollectionMessages:
		return r.GetMessage(ctx, sel, id, version)
	case usecases.CollectionChannels:
		return r.GetChannel(ctx, sel, id)
	case usecases.CollectionFlows:
		return r.GetFlow(ctx, sel, id)
	case usecases.CollectionEntities:
		return r.GetEntity(ctx, sel, id)
	case usecases.CollectionOwners:
		return r.GetOwner(ctx, sel, id)
	}
	return r.GetSnapshot(ctx, id)
}

func (d Deps) getContextMap(ctx context.Context, in contextMapInput) (usecases.ContextMapView, error) {
	sel, id, err := selectorAndID(in.Snapshot, "system_id", in.SystemID)
	if err != nil {
		return usecases.ContextMapView{}, err
	}
	return answer(d.Reads.ContextMap(ctx, sel, id))(ctx)
}

func (d Deps) diffSnapshots(ctx context.Context, in diffInput) (usecases.DiffView, error) {
	id, err := requiredArg("snapshot_id", in.SnapshotID)
	if err != nil {
		return usecases.DiffView{}, err
	}
	against := strings.TrimSpace(in.Against)
	if err := optionalID("against", against); err != nil {
		return usecases.DiffView{}, err
	}
	return answer(d.Reads.Diff(ctx, id, against))(ctx)
}

func (d Deps) getGraphSummary(ctx context.Context, in graphSummaryInput) (graphSummary, error) {
	sel, err := snapshotOf(in.Snapshot)
	if err != nil {
		return graphSummary{}, err
	}
	if in.Top < 0 || in.Top > 50 {
		return graphSummary{}, invalid("top", "must be between 1 and 50")
	}
	if in.Depth < 0 || in.Depth > 3 {
		return graphSummary{}, invalid("depth", "must be between 1 and 3")
	}
	for name, v := range map[string]string{"lens": in.Lens, "focus": in.Focus, "detail": in.Detail} {
		if err := optionalID(name, v); err != nil {
			return graphSummary{}, err
		}
	}
	g, err := d.Reads.Graph(ctx, sel, usecases.GraphParams{Lens: strings.TrimSpace(in.Lens), Focus: strings.TrimSpace(in.Focus),
		Depth: in.Depth, Detail: strings.TrimSpace(in.Detail), Types: in.Types, Provenances: in.Provenance, Streams: in.Streams})
	if err != nil {
		return graphSummary{}, mapError(ctx, err)
	}
	return summarise(g, max(in.Top, 0)), nil
}

// summarise counts a graph by type and technology and lists its most connected nodes.
func summarise(g usecases.GraphView, top int) graphSummary {
	if top == 0 {
		top = 15
	}
	s := graphSummary{Snapshot: g.Snapshot, Lens: g.Lens, Focus: g.Focus, Breadcrumb: g.Breadcrumb, Nodes: len(g.Nodes),
		Edges: len(g.Edges), NodeTypes: map[string]int{}, EdgeTypes: map[string]int{}, Technology: map[string]int{}, Top: []graphTopNode{}}
	for _, n := range g.Nodes {
		s.NodeTypes[n.Ref.Type]++
	}
	for _, e := range g.Edges {
		s.EdgeTypes[e.Type]++
		if e.Technology != "" {
			s.Technology[e.Technology]++
		}
	}
	nodes := slices.Clone(g.Nodes)
	slices.SortFunc(nodes, func(a, b fleet.GraphNode) int {
		return cmp.Or(cmp.Compare(b.Metrics.Inbound+b.Metrics.Outbound, a.Metrics.Inbound+a.Metrics.Outbound), strings.Compare(a.ID, b.ID))
	})
	for _, n := range nodes[:min(top, len(nodes))] {
		s.Top = append(s.Top, graphTopNode{Ref: n.Ref, Inbound: n.Metrics.Inbound, Outbound: n.Metrics.Outbound, Rank: n.Metrics.Rank,
			Findings: n.Findings})
	}
	return s
}
