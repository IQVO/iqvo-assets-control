package landscape

import (
	"cmp"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Graph granularities and node types.
const (
	GranularityDomain      = "domain"
	GranularityApplication = "application"
	GranularityEvent       = "event"

	NodeDomain      = "domain"
	NodeApplication = "application"
	NodeEvent       = "event"
)

// GraphQuery selects a projection. Empty sets mean "all".
type GraphQuery struct {
	Granularity  string
	Technologies []string
	Domains      []string
	Provenances  []string
	Streams      []string
	Focus        string
	Depth        int
}

// GraphMetrics are the Kiali-style node metrics: edge counts and rank by inbound edges.
type GraphMetrics struct {
	Inbound  int `json:"inbound"`
	Outbound int `json:"outbound"`
	Rank     int `json:"rank"`
}

// GraphNode is one node of a projection.
type GraphNode struct {
	ID             string       `json:"id"`
	Type           string       `json:"type"`
	Label          string       `json:"label"`
	Parent         string       `json:"parent,omitempty"`
	DomainID       string       `json:"domainId,omitempty"`
	Kind           string       `json:"kind,omitempty"`
	Classification string       `json:"classification,omitempty"`
	Metrics        GraphMetrics `json:"metrics"`
	Findings       int          `json:"findings"`
}

// GraphEdge is one merged edge: every relation of the same endpoints and technology.
type GraphEdge struct {
	ID          string   `json:"id"`
	From        string   `json:"from"`
	To          string   `json:"to"`
	Technology  string   `json:"technology"`
	Provenance  []string `json:"provenance"`
	Weight      int      `json:"weight"`
	RelationIDs []string `json:"relationIds"`
	Label       string   `json:"label,omitempty"`
	eventTypes  map[string]bool
	operations  map[string]bool
}

// Graph is a projection of the landscape.
type Graph struct {
	Nodes []GraphNode `json:"nodes"`
	Edges []GraphEdge `json:"edges"`
}

// DomainNodeID and EventNodeID are the node ids of domain and event nodes; application nodes use
// the application id.
func DomainNodeID(id string) string { return "domain:" + id }

// EventNodeID is the node id of an event type node.
func EventNodeID(t string) string { return "event:" + t }

// StreamOf is the stream of a channel: analytics for `*.analytics`, events otherwise.
func StreamOf(channel string) string {
	if strings.HasSuffix(channel, ".analytics") {
		return StreamAnalytics
	}
	return StreamEvents
}

func allowed(set []string, v string) bool { return len(set) == 0 || contains(set, v) }

// selectRelations keeps the relations of the query between two known, distinct applications.
func (l *Landscape) selectRelations(q GraphQuery, apps map[string]*Application) []Relation {
	var out []Relation
	for _, r := range l.Relations {
		from, okF := apps[r.From]
		to, okT := apps[r.To]
		if !okF || !okT || r.From == r.To || !allowed(q.Technologies, r.Technology) || !allowed(q.Provenances, r.Provenance) {
			continue
		}
		if r.Technology == TechEvent && r.Operation.Channel != "" && !allowed(q.Streams, StreamOf(r.Operation.Channel)) {
			continue
		}
		if len(q.Domains) > 0 && !contains(q.Domains, from.DomainID) && !contains(q.Domains, to.DomainID) {
			continue
		}
		out = append(out, r)
	}
	return out
}

// reach is every application within depth hops of focus over rels, ignoring direction.
func reach(focus string, depth int, rels []Relation) map[string]bool {
	adj := map[string][]string{}
	for _, r := range rels {
		adj[r.From] = append(adj[r.From], r.To)
		adj[r.To] = append(adj[r.To], r.From)
	}
	seen := map[string]bool{focus: true}
	frontier := []string{focus}
	for d := 0; d < depth; d++ {
		var next []string
		for _, n := range frontier {
			for _, m := range adj[n] {
				if !seen[m] {
					seen[m] = true
					next = append(next, m)
				}
			}
		}
		frontier = next
	}
	return seen
}

// Graph projects the landscape for q (granularity domain | application | event).
func (l *Landscape) Graph(q GraphQuery) Graph {
	apps := map[string]*Application{}
	for i := range l.Applications {
		apps[l.Applications[i].ID] = &l.Applications[i]
	}
	rels := l.selectRelations(q, apps)
	included := map[string]bool{}
	if q.Focus != "" {
		included = reach(q.Focus, max(q.Depth, 1), rels)
		var kept []Relation
		for _, r := range rels {
			if included[r.From] && included[r.To] {
				kept = append(kept, r)
			}
		}
		rels = kept
	} else {
		for id, a := range apps {
			if allowed(q.Domains, a.DomainID) {
				included[id] = true
			}
		}
		for _, r := range rels {
			included[r.From], included[r.To] = true, true
		}
	}
	b := newGraphBuilder(l, apps)
	switch q.Granularity {
	case GranularityDomain:
		b.domainView(included, rels)
	case GranularityEvent:
		b.applicationView(included, rels, true, q)
	default:
		b.applicationView(included, rels, false, q)
	}
	return b.finish()
}

type graphBuilder struct {
	l     *Landscape
	apps  map[string]*Application
	nodes map[string]*GraphNode
	edges map[string]*GraphEdge
}

func newGraphBuilder(l *Landscape, apps map[string]*Application) *graphBuilder {
	return &graphBuilder{l: l, apps: apps, nodes: map[string]*GraphNode{}, edges: map[string]*GraphEdge{}}
}

func (b *graphBuilder) domainNode(id string) {
	nid := DomainNodeID(id)
	if _, ok := b.nodes[nid]; ok {
		return
	}
	label := id
	if d, ok := b.l.Domain(id); ok && d.Name != "" {
		label = d.Name
	}
	n := 0
	for _, f := range b.l.Findings {
		if a, ok := b.apps[f.ApplicationID]; ok && a.DomainID == id {
			n++
		}
	}
	b.nodes[nid] = &GraphNode{ID: nid, Type: NodeDomain, Label: label, DomainID: id, Findings: n}
}

func (b *graphBuilder) appNode(id string) {
	a := b.apps[id]
	n := 0
	for _, f := range b.l.Findings {
		if f.ApplicationID == id {
			n++
		}
	}
	b.nodes[id] = &GraphNode{ID: id, Type: NodeApplication, Label: a.Name, Parent: DomainNodeID(a.DomainID),
		DomainID: a.DomainID, Kind: a.Kind, Classification: a.Classification, Findings: n}
	b.domainNode(a.DomainID)
}

func (b *graphBuilder) eventNode(e EventType) string {
	nid := EventNodeID(e.Type)
	if _, ok := b.nodes[nid]; !ok {
		n := 0
		for _, f := range b.l.Findings {
			if f.SubjectType == "event" && f.SubjectID == e.Type {
				n++
			}
		}
		b.nodes[nid] = &GraphNode{ID: nid, Type: NodeEvent, Label: e.Name, DomainID: e.DomainID, Kind: e.Stream, Findings: n}
	}
	return nid
}

// edge merges one relation (or a producer -> event link when r is nil) into the from/to edge.
func (b *graphBuilder) edge(from, to, tech string, r *Relation, provenance string) *GraphEdge {
	key := fmt.Sprintf("%s|%s|%s", from, to, tech)
	e, ok := b.edges[key]
	if !ok {
		e = &GraphEdge{ID: stableID("edge-", from, to, tech), From: from, To: to, Technology: tech,
			Provenance: []string{}, RelationIDs: []string{}, eventTypes: map[string]bool{}, operations: map[string]bool{}}
		b.edges[key] = e
	}
	if !contains(e.Provenance, provenance) {
		e.Provenance = append(e.Provenance, provenance)
	}
	if r != nil && !contains(e.RelationIDs, r.ID) {
		e.RelationIDs = append(e.RelationIDs, r.ID)
		e.Weight++
		for _, t := range r.Operation.EventTypes {
			e.eventTypes[t] = true
		}
		if r.Operation.OperationID != "" {
			e.operations[r.Operation.OperationID] = true
		}
	}
	return e
}

func (b *graphBuilder) applicationView(included map[string]bool, rels []Relation, events bool, q GraphQuery) {
	for id := range included {
		if _, ok := b.apps[id]; ok {
			b.appNode(id)
		}
	}
	for i := range rels {
		r := &rels[i]
		if !events || r.Technology != TechEvent || len(r.Operation.EventTypes) == 0 {
			b.edge(r.From, r.To, r.Technology, r, r.Provenance)
			continue
		}
		for _, t := range r.Operation.EventTypes {
			if e, ok := b.l.EventType(t); ok {
				nid := b.eventNode(e)
				b.edge(r.From, nid, TechEvent, r, r.Provenance)
				b.edge(nid, r.To, TechEvent, r, r.Provenance)
			}
		}
	}
	if events {
		b.producerLinks(q)
	}
}

// producerLinks links every producer node to its event types, so types nobody consumes show too.
func (b *graphBuilder) producerLinks(q GraphQuery) {
	if !allowed(q.Technologies, TechEvent) || !allowed(q.Provenances, ProvenanceDerived) {
		return
	}
	for _, e := range b.l.EventTypes {
		if _, ok := b.nodes[e.ProducerID]; ok && allowed(q.Streams, e.Stream) && (q.Focus == "" || e.ProducerID == q.Focus) {
			b.edge(e.ProducerID, b.eventNode(e), TechEvent, nil, ProvenanceDerived)
		}
	}
}

func (b *graphBuilder) domainView(included map[string]bool, rels []Relation) {
	for id := range included {
		if a, ok := b.apps[id]; ok {
			b.domainNode(a.DomainID)
		}
	}
	for i := range rels {
		r := &rels[i]
		from, to := b.apps[r.From].DomainID, b.apps[r.To].DomainID
		if from != to {
			b.edge(DomainNodeID(from), DomainNodeID(to), r.Technology, r, r.Provenance)
		}
	}
}

var provenanceOrder = map[string]int{ProvenanceDeclared: 0, ProvenanceDerived: 1, ProvenancePinned: 2}
var nodeOrder = map[string]int{NodeDomain: 0, NodeApplication: 1, NodeEvent: 2}

func (b *graphBuilder) finish() Graph {
	g := Graph{Nodes: []GraphNode{}, Edges: []GraphEdge{}}
	for _, e := range b.edges {
		slices.SortFunc(e.Provenance, func(a, b string) int { return cmp.Compare(provenanceOrder[a], provenanceOrder[b]) })
		sort.Strings(e.RelationIDs)
		e.Label = edgeLabel(e)
		b.nodes[e.From].Metrics.Outbound++
		b.nodes[e.To].Metrics.Inbound++
		g.Edges = append(g.Edges, *e)
	}
	for _, n := range b.nodes {
		g.Nodes = append(g.Nodes, *n)
	}
	slices.SortFunc(g.Edges, func(a, b GraphEdge) int { return cmp.Compare(a.ID, b.ID) })
	// nodes of one type in rank order: most inbound edges first, then id
	slices.SortFunc(g.Nodes, func(a, c GraphNode) int {
		return cmp.Or(cmp.Compare(nodeOrder[a.Type], nodeOrder[c.Type]), cmp.Compare(c.Metrics.Inbound, a.Metrics.Inbound), cmp.Compare(a.ID, c.ID))
	})
	rank := map[string]int{}
	for i := range g.Nodes {
		rank[g.Nodes[i].Type]++
		g.Nodes[i].Metrics.Rank = rank[g.Nodes[i].Type]
	}
	return g
}

// edgeLabel names the one event type or operation an edge carries, or counts them.
func edgeLabel(e *GraphEdge) string {
	if types := setToSorted(e.eventTypes); len(types) > 1 {
		return fmt.Sprintf("%d event types", len(types))
	} else if len(types) == 1 {
		_, _, name, _ := TypeParts(types[0])
		return name
	}
	if ops := setToSorted(e.operations); len(ops) > 1 {
		return fmt.Sprintf("%d operations", len(ops))
	} else if len(ops) == 1 {
		return ops[0]
	}
	return ""
}
