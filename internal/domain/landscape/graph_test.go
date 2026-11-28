package landscape

import (
	"reflect"
	"sort"
	"testing"
)

func edgeKeys(g Graph) map[string]GraphEdge {
	out := map[string]GraphEdge{}
	for _, e := range g.Edges {
		out[e.From+">"+e.To+":"+e.Technology] = e
	}
	return out
}

func nodeIDs(g Graph, typ string) []string {
	var out []string
	for _, n := range g.Nodes {
		if n.Type == typ {
			out = append(out, n.ID)
		}
	}
	sort.Strings(out)
	return out
}

func node(g Graph, id string) GraphNode {
	for _, n := range g.Nodes {
		if n.ID == id {
			return n
		}
	}
	return GraphNode{}
}

func TestApplicationGraph(t *testing.T) {
	l := fixture()
	l.Findings = []Finding{{ApplicationID: "alpha"}, {ApplicationID: "alpha"}, {ApplicationID: "alpha"}, {ApplicationID: "console"},
		{SubjectType: "event", SubjectID: tCreated}}
	g := l.Graph(GraphQuery{})
	same(t, "application nodes", nodeIDs(g, NodeApplication), []string{"alpha", "beta", "console", "gamma", "wes-work-planning"})
	same(t, "domain nodes", nodeIDs(g, NodeDomain), []string{"domain:operator-experience", "domain:retail-network", "domain:wes", "domain:wms"})
	edges := edgeKeys(g)
	same(t, "edge count", len(edges), 5)
	ab := edges["alpha>beta:event"]
	same(t, "alpha>beta", []any{ab.Weight, ab.Provenance, ab.Label, len(ab.RelationIDs), ab.RelationIDs[0] < ab.RelationIDs[1], ab.ID},
		[]any{2, []string{ProvenanceDeclared, ProvenanceDerived}, "ItemCreated", 2, true, stableID("edge-", "alpha", "beta", TechEvent)})
	ag := edges["alpha>gamma:event"]
	same(t, "alpha>gamma", []any{ag.Weight, ag.Provenance}, []any{2, []string{ProvenanceDerived, ProvenancePinned}})
	ba := edges["beta>alpha:rest"]
	same(t, "beta>alpha rest", []any{ba.Weight, ba.Label, ba.Provenance}, []any{3, "2 operations", []string{ProvenanceDeclared, ProvenancePinned}})
	mcp := edges["beta>alpha:mcp"]
	same(t, "beta>alpha mcp", []any{mcp.Label, mcp.Weight}, []any{"nothing", 1})
	_, self := edges["beta>beta:event"]
	same(t, "a self relation is never an edge", self, false)
	alpha := node(g, "alpha")
	same(t, "alpha node", alpha, GraphNode{ID: "alpha", Type: NodeApplication, Label: "Alpha", Parent: "domain:wms", DomainID: "wms",
		Kind: KindBoundedContext, Classification: "Core", Metrics: GraphMetrics{Inbound: 2, Outbound: 2, Rank: 1}, Findings: 3})
	ranks := map[string]int{}
	for _, n := range g.Nodes {
		ranks[n.ID] = n.Metrics.Rank
	}
	same(t, "ranks", ranks, map[string]int{"alpha": 1, "beta": 2, "gamma": 3, "console": 4, "wes-work-planning": 5,
		"domain:operator-experience": 1, "domain:retail-network": 2, "domain:wes": 3, "domain:wms": 4})
	wms := node(g, "domain:wms")
	same(t, "a domain node counts its applications' findings", []any{wms.Findings, wms.Label, wms.DomainID}, []any{3, "WMS", "wms"})
	same(t, "operator-experience findings", node(g, "domain:operator-experience").Findings, 1)
	same(t, "nodes are ordered domain, application, event", []string{g.Nodes[0].Type, g.Nodes[len(g.Nodes)-1].Type},
		[]string{NodeDomain, NodeApplication})
}

func TestGraphFilters(t *testing.T) {
	l := fixture()
	cases := []struct {
		name  string
		q     GraphQuery
		edges []string
		apps  []string
	}{
		{"technology", GraphQuery{Technologies: []string{TechREST}}, []string{"beta>alpha:rest"},
			[]string{"alpha", "beta", "console", "gamma", "wes-work-planning"}},
		{"provenance", GraphQuery{Provenances: []string{ProvenancePinned}}, []string{"alpha>gamma:event", "beta>alpha:rest"}, nil},
		{"streams", GraphQuery{Streams: []string{StreamAnalytics}}, []string{"alpha>gamma:event", "beta>alpha:mcp", "beta>alpha:rest"}, nil},
		{"domain", GraphQuery{Domains: []string{"wes"}}, []string{"alpha>beta:event", "beta>alpha:mcp", "beta>alpha:rest", "wes-work-planning>beta:event"},
			[]string{"alpha", "beta", "wes-work-planning"}},
		{"focus depth 1", GraphQuery{Focus: "gamma", Depth: 1}, []string{"alpha>gamma:event"}, []string{"alpha", "gamma"}},
		{"focus default depth", GraphQuery{Focus: "gamma"}, []string{"alpha>gamma:event"}, []string{"alpha", "gamma"}},
		{"focus depth 2", GraphQuery{Focus: "gamma", Depth: 2},
			[]string{"alpha>beta:event", "alpha>gamma:event", "beta>alpha:mcp", "beta>alpha:rest"}, []string{"alpha", "beta", "gamma"}},
		{"focus isolated", GraphQuery{Focus: "console", Depth: 4}, nil, []string{"console"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := l.Graph(tc.q)
			var got []string
			for k := range edgeKeys(g) {
				got = append(got, k)
			}
			sort.Strings(got)
			if !reflect.DeepEqual(got, tc.edges) {
				t.Fatalf("edges = %v, want %v", got, tc.edges)
			}
			if tc.apps != nil && !reflect.DeepEqual(nodeIDs(g, NodeApplication), tc.apps) {
				t.Fatalf("apps = %v, want %v", nodeIDs(g, NodeApplication), tc.apps)
			}
		})
	}
}

func TestDomainGraph(t *testing.T) {
	l := fixture()
	g := l.Graph(GraphQuery{Granularity: GranularityDomain})
	if doms := nodeIDs(g, NodeDomain); len(doms) != 4 || len(nodeIDs(g, NodeApplication)) != 0 {
		t.Fatalf("nodes = %+v", g.Nodes)
	}
	edges := edgeKeys(g)
	want := map[string]int{"domain:wms>domain:wes:event": 2, "domain:wms>domain:retail-network:event": 2,
		"domain:wes>domain:wms:rest": 3, "domain:wes>domain:wms:mcp": 1}
	got := map[string]int{}
	for k, e := range edges {
		got[k] = e.Weight
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("domain edges = %v (intra-domain edges are dropped)", got)
	}
	if wms := node(g, "domain:wms"); wms.Metrics.Inbound != 2 || wms.Metrics.Outbound != 2 || wms.Metrics.Rank != 1 {
		t.Fatalf("wms = %+v", wms)
	}
}

func TestEventGraph(t *testing.T) {
	l := fixture()
	l.Findings = []Finding{{SubjectType: "event", SubjectID: tLost}, {SubjectType: "event", SubjectID: tLost}, {SubjectType: "application", SubjectID: tLost}}
	g := l.Graph(GraphQuery{Granularity: GranularityEvent})
	same(t, "every produced type is a node, consumed or not", len(nodeIDs(g, NodeEvent)), 8)
	edges := edgeKeys(g)
	for _, k := range []string{"alpha>event:" + tCreated + ":event", "event:" + tCreated + ">beta:event", "event:" + tCreated + ">gamma:event",
		"wes-work-planning>event:" + tWave + ":event", "event:" + tWave + ">beta:event", "alpha>event:" + tLost + ":event",
		"alpha>gamma:event", "beta>alpha:rest", "beta>alpha:mcp"} {
		_, ok := edges[k]
		same(t, "edge "+k, ok, true)
	}
	same(t, "edges", len(edges), 14)
	created := edges["alpha>event:"+tCreated+":event"]
	same(t, "producer link", []any{created.Weight, created.Provenance, created.Label}, []any{3, []string{ProvenanceDeclared, ProvenanceDerived}, "ItemCreated"})
	lost := edges["alpha>event:"+tLost+":event"]
	same(t, "an unconsumed type is linked from its producer", []any{lost.Weight, lost.RelationIDs, lost.Provenance},
		[]any{0, []string{}, []string{ProvenanceDerived}})
	same(t, "event node", node(g, "event:"+tLost), GraphNode{ID: "event:" + tLost, Type: NodeEvent, Label: "ItemLost", DomainID: "wms",
		Kind: StreamEvents, Findings: 2, Metrics: node(g, "event:"+tLost).Metrics})
	c := node(g, "event:"+tCreated)
	same(t, "ItemCreated metrics", []int{c.Metrics.Inbound, c.Metrics.Outbound}, []int{1, 2})
	same(t, "streams=events hides the analytics-only type",
		len(nodeIDs(l.Graph(GraphQuery{Granularity: GranularityEvent, Streams: []string{StreamEvents}}), NodeEvent)), 7)
	same(t, "focus keeps the focused producer's types only",
		nodeIDs(l.Graph(GraphQuery{Granularity: GranularityEvent, Focus: "wes-work-planning"}), NodeEvent), []string{"event:" + tWave})
	same(t, "producer links are derived facts",
		len(nodeIDs(l.Graph(GraphQuery{Granularity: GranularityEvent, Provenances: []string{ProvenancePinned}}), NodeEvent)), 0)
	same(t, "no event nodes without the event technology",
		len(nodeIDs(l.Graph(GraphQuery{Granularity: GranularityEvent, Technologies: []string{TechREST}}), NodeEvent)), 0)
}

func TestGraphSkipsUnknownEndpoints(t *testing.T) {
	l := fixture()
	l.Relations = append(l.Relations, Relation{ID: "rel-x", From: "beta", To: "ghost", Technology: TechREST, Provenance: ProvenanceDeclared})
	if _, ok := edgeKeys(l.Graph(GraphQuery{}))["beta>ghost:rest"]; ok {
		t.Fatal("an edge to an unknown application")
	}
	l.Relations = append(l.Relations, Relation{ID: "rel-y", From: "alpha", To: "beta", Technology: TechEvent, Provenance: ProvenanceDeclared,
		Operation: OperationRef{EventTypes: []string{"com.warehouse.wms.alpha.item.Unknown"}}})
	if _, ok := edgeKeys(l.Graph(GraphQuery{Granularity: GranularityEvent}))["alpha>event:com.warehouse.wms.alpha.item.Unknown:event"]; ok {
		t.Fatal("an unknown type has no event node")
	}
}

func TestEdgeLabel(t *testing.T) {
	cases := []struct {
		e    GraphEdge
		want string
	}{
		{GraphEdge{eventTypes: map[string]bool{tCreated: true, tLost: true}}, "2 event types"},
		{GraphEdge{eventTypes: map[string]bool{tCreated: true}, operations: map[string]bool{"x": true}}, "ItemCreated"},
		{GraphEdge{operations: map[string]bool{"x": true}}, "x"},
		{GraphEdge{operations: map[string]bool{"x": true, "y": true}}, "2 operations"},
		{GraphEdge{}, ""},
	}
	for _, tc := range cases {
		if got := edgeLabel(&tc.e); got != tc.want {
			t.Fatalf("edgeLabel = %q, want %q", got, tc.want)
		}
	}
}

func TestStreamOfAndNodeIDs(t *testing.T) {
	if StreamOf("a.analytics") != StreamAnalytics || StreamOf("a.events") != StreamEvents || StreamOf("a.dlq") != StreamEvents {
		t.Fatal("StreamOf")
	}
	if DomainNodeID("wms") != "domain:wms" || EventNodeID("t") != "event:t" {
		t.Fatal("node ids")
	}
	if !allowed(nil, "x") || !allowed([]string{"x"}, "x") || allowed([]string{"y"}, "x") {
		t.Fatal("allowed")
	}
}
