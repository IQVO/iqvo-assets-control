package fleet

import (
	"cmp"
	"slices"
	"strings"
)

// Graph projects the model through a lens (default systems).
func (ix *Index) Graph(q GraphQuery) (Graph, error) {
	if q.Lens == "" {
		q.Lens = LensSystems
	}
	if lensLayers[q.Lens] == nil {
		return Graph{}, ErrInvalidLens
	}
	shown := ix.candidates(q)
	types := includedTypes(q)
	g := Graph{Lens: q.Lens, Nodes: []GraphNode{}, Edges: []GraphEdge{}}
	if q.Focus != "" {
		typ, id, _ := ParseTarget(q.Focus)
		focus, ok := ix.Resolve(typ, id)
		if !ok {
			return Graph{}, ErrUnknownFocus
		}
		g.Focus = &focus
		for p, ok := ix.Parent(focus); ok; p, ok = ix.Parent(p) {
			g.Breadcrumb = append([]Ref{p}, g.Breadcrumb...)
		}
		shown[focus.Key()] = true
		shown = ix.neighbourhood(focus.Key(), max(q.Depth, 1), ix.edges(q, shown, types), shown)
	}
	edges := ix.edges(q, shown, types)
	for key := range shown {
		ref := ix.refs[key]
		n := GraphNode{ID: key, Ref: ref, Findings: ix.Findings(ref)}
		if p, ok := ix.Parent(ref); ok {
			if lifted, ok := ix.lift(p, shown, nil); ok {
				n.Parent = lifted.Key()
			}
		}
		n.DomainID, n.SystemID = ix.owningDomainAndSystem(ref)
		g.Nodes = append(g.Nodes, n)
	}
	for _, e := range edges {
		g.Edges = append(g.Edges, *e)
	}
	rankNodes(g.Nodes, g.Edges)
	sortBy(g.Edges, func(x GraphEdge) string { return x.ID })
	return g, nil
}

// owningDomainAndSystem walks the parents of a resource up to its system and domain.
func (ix *Index) owningDomainAndSystem(r Ref) (domain, system string) {
	for range 6 {
		switch r.Type {
		case TypeSystem:
			system = r.ID
		case TypeDomain, TypeSubdomain:
			if domain == "" {
				domain = r.ID
			}
		}
		p, ok := ix.Parent(r)
		if !ok {
			return domain, system
		}
		r = p
	}
	return domain, system
}

// edges merges the relationships between shown nodes (lifted to the nearest shown ancestor).
func (ix *Index) edges(q GraphQuery, shown, types map[string]bool) map[string]*GraphEdge {
	out := map[string]*GraphEdge{}
	for i := range ix.M.Relationships {
		r := &ix.M.Relationships[i]
		if !drawn(q, r, shown) {
			continue
		}
		from, to := ends(q, r, shown)
		f, okf := ix.lift(from, shown, types)
		t, okt := ix.lift(to, shown, types)
		if !okf || !okt || f.Key() == t.Key() {
			continue
		}
		key := f.Key() + "|" + t.Key() + "|" + r.Type + "|" + r.Technology
		e, ok := out[key]
		if !ok {
			e = &GraphEdge{ID: stableID("edge-", key), From: f.Key(), To: t.Key(), Type: r.Type, Technology: r.Technology,
				Provenance: []string{}, RelationshipIDs: []string{}, Label: r.Label}
			out[key] = e
		}
		e.Weight++
		e.RelationshipIDs = append(e.RelationshipIDs, r.ID)
		for _, p := range r.Provenance {
			e.Provenance = addString(e.Provenance, p)
		}
		sortProvenance(e.Provenance)
	}
	return out
}

// drawn tells whether a relationship is an edge of the query: containment is the nesting, not an
// edge; ownership is drawn on the teams and all lenses; a channel's edges never lift (a channel is
// owned by a system, not contained in it); the provenance filter keeps a relationship seen by one.
func drawn(q GraphQuery, r *Relationship, shown map[string]bool) bool {
	if r.Type == RelContains {
		return false
	}
	if r.Type == RelOwns && q.Lens != LensTeams && q.Lens != LensAll {
		return false
	}
	if r.Type == RelTransports && !shown[r.From.Key()] {
		return false
	}
	return len(q.Provenances) == 0 || slices.ContainsFunc(r.Provenance, func(p string) bool { return slices.Contains(q.Provenances, p) })
}

// ends are the endpoints of a relationship's edge: the message-flow lens reads service ->
// message -> channel -> service.
func ends(q GraphQuery, r *Relationship, shown map[string]bool) (from, to Ref) {
	from, to = r.From, r.To
	if q.Lens != LensMessageFlow {
		return from, to
	}
	if r.Type == RelTransports {
		return r.To, r.From
	}
	if r.Type == RelReceives && r.Channel != nil && shown[r.Channel.Key()] {
		from = *r.Channel
	}
	return from, to
}

// neighbourhood keeps the nodes within depth hops of focus (either direction) and their shown
// ancestors, so the boxes they sit in are drawn.
func (ix *Index) neighbourhood(focus string, depth int, edges map[string]*GraphEdge, shown map[string]bool) map[string]bool {
	adj := map[string][]string{}
	for _, e := range edges {
		adj[e.From] = append(adj[e.From], e.To)
		adj[e.To] = append(adj[e.To], e.From)
	}
	keep := map[string]bool{focus: true}
	frontier := []string{focus}
	for d := 0; d < depth; d++ {
		var next []string
		for _, n := range frontier {
			for _, m := range adj[n] {
				if !keep[m] {
					keep[m] = true
					next = append(next, m)
				}
			}
		}
		frontier = next
	}
	for key := range keep {
		for p, ok := ix.Parent(ix.refs[key]); ok; p, ok = ix.Parent(p) {
			if shown[p.Key()] {
				keep[p.Key()] = true
			}
		}
	}
	return keep
}

// typeOrder orders the nodes of a graph.
var typeOrder = map[string]int{TypeDomain: 0, TypeSubdomain: 1, TypeSystem: 2, TypeService: 3, TypeEvent: 4, TypeCommand: 5,
	TypeQuery: 6, TypeChannel: 7, TypeUser: 8, TypeTeam: 9, TypeContainer: 10, TypeFlow: 11, TypeJourney: 12}

// rankNodes counts each node's edges and ranks the nodes of one type by inbound edges.
func rankNodes(nodes []GraphNode, edges []GraphEdge) {
	in, out := map[string]int{}, map[string]int{}
	for _, e := range edges {
		out[e.From]++
		in[e.To]++
	}
	for i := range nodes {
		nodes[i].Metrics.Inbound, nodes[i].Metrics.Outbound = in[nodes[i].ID], out[nodes[i].ID]
	}
	slices.SortFunc(nodes, func(a, b GraphNode) int {
		return cmp.Or(cmp.Compare(typeOrder[a.Ref.Type], typeOrder[b.Ref.Type]), cmp.Compare(b.Metrics.Inbound, a.Metrics.Inbound),
			strings.Compare(a.ID, b.ID))
	})
	rank := map[string]int{}
	for i := range nodes {
		rank[nodes[i].Ref.Type]++
		nodes[i].Metrics.Rank = rank[nodes[i].Ref.Type]
	}
}
