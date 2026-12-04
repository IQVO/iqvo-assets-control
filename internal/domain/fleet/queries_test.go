package fleet

import (
	"errors"
	"slices"
	"strings"

	"testing"
)

func index(t *testing.T) *Index {
	t.Helper()
	m := fixture()
	return NewIndex(&m)
}

// shape is a graph reduced to what a reader sees: node ids (with parents) and edges.
func shape(g Graph) map[string]any {
	nodes := []string{}
	for _, n := range g.Nodes {
		s := n.ID
		if n.Parent != "" {
			s += " in " + n.Parent
		}
		nodes = append(nodes, s)
	}
	edges := []string{}
	for _, e := range g.Edges {
		edges = append(edges, e.From+" -"+e.Type+"/"+e.Technology+"-> "+e.To)
	}
	slices.Sort(edges)
	return map[string]any{"nodes": nodes, "edges": edges, "focus": g.Focus, "breadcrumb": g.Breadcrumb}
}

func TestGraphLenses(t *testing.T) {
	ix := index(t)
	queries := map[string]GraphQuery{
		"default":            {},
		"systems-detail-1":   {Lens: LensSystems, Detail: 1},
		"systems-all":        {Lens: LensSystems, Detail: -1},
		"domains":            {Lens: LensDomains},
		"services":           {Lens: LensServices},
		"teams":              {Lens: LensTeams},
		"message-flow":       {Lens: LensMessageFlow},
		"all":                {Lens: LensAll},
		"declared-only":      {Lens: LensSystems, Provenances: []string{ProvenanceDeclared}},
		"analytics-only":     {Lens: LensMessageFlow, Streams: []string{"analytics"}},
		"types":              {Lens: LensAll, Types: []string{TypeSystem, TypeChannel}},
		"focus-event":        {Lens: LensMessageFlow, Focus: "event:com.warehouse.wms.alpha.item.ItemCreated"},
		"focus-system-depth": {Lens: LensSystems, Detail: 1, Focus: "system:beta", Depth: 2},
	}
	got := map[string]any{}
	for name, q := range queries {
		g, err := ix.Graph(q)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got[name] = shape(g)
	}
	golden(t, "graphs", got)
}

func TestGraphNodesCarryMetricsAndOwners(t *testing.T) {
	g, err := index(t).Graph(GraphQuery{Lens: LensSystems, Detail: 1})
	if err != nil {
		t.Fatal(err)
	}
	if g.Lens != LensSystems || g.Focus != nil || g.Breadcrumb != nil {
		t.Fatalf("unexpected header %+v", g)
	}
	byID := map[string]GraphNode{}
	for _, n := range g.Nodes {
		byID[n.ID] = n
	}
	alpha := byID["system:alpha"]
	// alpha's 7 findings: CATALOG_DRIFT, MISSING_BUNDLE, ORPHAN_EVENT, two ORPHAN_EVENT_REASONED
	// and, since the versioned type is derived, a third one for ItemShipped.v2
	same(t, "alpha", []any{alpha.DomainID, alpha.SystemID, alpha.Parent, alpha.Metrics, alpha.Findings},
		[]any{"wms", "alpha", "domain:wms", GraphMetrics{Inbound: 5, Outbound: 3, Rank: 1}, 7})
	same(t, "first node", g.Nodes[0].Ref.Type, TypeDomain)
	for _, e := range g.Edges {
		if e.Weight != len(e.RelationshipIDs) || e.ID == "" {
			t.Fatalf("edge %+v: weight must count its relationships", e)
		}
	}
}

func TestGraphFocusBreadcrumb(t *testing.T) {
	g, err := index(t).Graph(GraphQuery{Lens: LensServices, Focus: "query:alpha-api-listItems"})
	if err != nil {
		t.Fatal(err)
	}
	crumbs := []string{}
	for _, r := range g.Breadcrumb {
		crumbs = append(crumbs, r.Key())
	}
	same(t, "breadcrumb", crumbs, []string{"domain:wms", "system:alpha", "service:alpha"})
	same(t, "focus", g.Focus.Key(), "query:alpha-api-listItems")
}

func TestGraphErrors(t *testing.T) {
	ix := index(t)
	if _, err := ix.Graph(GraphQuery{Lens: "nope"}); !errors.Is(err, ErrInvalidLens) {
		t.Fatalf("lens: %v", err)
	}
	if _, err := ix.Graph(GraphQuery{Focus: "system:nope"}); !errors.Is(err, ErrUnknownFocus) {
		t.Fatalf("focus: %v", err)
	}
}

func affected(im Impact) []string {
	out := []string{}
	for _, a := range im.Affected {
		path := []string{}
		for _, p := range a.Path {
			path = append(path, p.ID)
		}
		out = append(out, a.Resource.ID+"@"+string(rune('0'+a.Distance))+" via "+strings.Join(a.Technologies, ",")+
			" ["+strings.Join(path, ">")+"]")
	}
	return out
}

func TestImpact(t *testing.T) {
	ix := index(t)
	cases := []struct {
		typ, id string
		depth   int
		want    []string
	}{
		{TypeSystem, "alpha", 0, []string{"beta@1 via event,mcp,rest [alpha>beta]", "gamma@1 via event [alpha>gamma]"}},
		{TypeSystem, "alpha", 1, []string{"beta@1 via event,mcp,rest [alpha>beta]", "gamma@1 via event [alpha>gamma]"}},
		{TypeSystem, "wes-work-planning", 3, []string{"beta@1 via event [wes-work-planning>beta]"}},
		{TypeSystem, "carrier-x", 3, []string{"beta@1 via rest [carrier-x>beta]"}},
		{TypeEvent, "com.warehouse.wms.alpha.item.ItemCreated", 3, []string{
			"beta@1 via event [com.warehouse.wms.alpha.item.ItemCreated>beta]", "gamma@1 via event [com.warehouse.wms.alpha.item.ItemCreated>gamma]"}},
		{"message", "com.warehouse.wes.beta.task.TaskDone", 3, []string{"console@1 via event [com.warehouse.wes.beta.task.TaskDone>console]"}},
		{TypeCommand, "alpha-api-createItem", 3, []string{"beta@1 via rest [alpha-api-createItem>beta]"}},
		{TypeChannel, "alphaEvents", 3, []string{"beta@1 via event [alphaEvents>beta]", "gamma@1 via event [alphaEvents>gamma]"}},
		{TypeService, "alpha", 3, []string{"beta@1 via event,rest [alpha>beta]", "gamma@1 via event [alpha>gamma]"}},
		// an interface id answers its service (ADR 0009)
		{TypeService, "alpha-api", 3, []string{"beta@1 via event,rest [alpha>beta]", "gamma@1 via event [alpha>gamma]"}},
		{TypeQuery, "alpha-api-listItems", 3, []string{}},
	}
	for _, c := range cases {
		im, err := ix.ImpactOf(c.typ, c.id, c.depth)
		if err != nil {
			t.Fatalf("%s:%s: %v", c.typ, c.id, err)
		}
		same(t, c.typ+":"+c.id, affected(im), c.want)
		ids := map[string]bool{}
		for _, r := range im.Relationships {
			ids[r.ID] = true
		}
		for _, a := range im.Affected {
			for _, id := range a.RelationshipIDs {
				if !ids[id] {
					t.Fatalf("%s: relationship %s of %s is not answered", c.id, id, a.Resource.ID)
				}
			}
		}
	}
}

func TestImpactIsTransitive(t *testing.T) {
	m := fixture()
	// console depends on beta: alpha -> beta -> console
	m.Relationships = append(m.Relationships, Relationship{ID: "rsh-x", Type: RelDependsOn, Technology: "rest",
		From: Ref{Type: TypeSystem, ID: "console"}, To: Ref{Type: TypeSystem, ID: "beta"}, Provenance: []string{ProvenancePinned}})
	ix := NewIndex(&m)
	im, err := ix.ImpactOf(TypeSystem, "alpha", 3)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "transitive", affected(im), []string{"beta@1 via event,mcp,rest [alpha>beta]", "gamma@1 via event [alpha>gamma]",
		"console@2 via rest [alpha>beta>console]"})
	im, _ = ix.ImpactOf(TypeSystem, "alpha", 2)
	same(t, "depth 2 reaches the second hop", affected(im), []string{"beta@1 via event,mcp,rest [alpha>beta]",
		"gamma@1 via event [alpha>gamma]", "console@2 via rest [alpha>beta>console]"})
	im, _ = ix.ImpactOf(TypeSystem, "alpha", 1)
	same(t, "depth 1", len(im.Affected), 2)
}

func TestImpactErrors(t *testing.T) {
	ix := index(t)
	if _, err := ix.ImpactOf(TypeFlow, "intake", 1); !errors.Is(err, ErrInvalidTarget) {
		t.Fatalf("flow: %v", err)
	}
	if _, err := ix.ImpactOf(TypeSystem, "nope", 1); !errors.Is(err, ErrUnknownTarget) {
		t.Fatalf("unknown: %v", err)
	}
	if _, err := ix.ImpactOf("message", "nope", 1); !errors.Is(err, ErrUnknownTarget) {
		t.Fatalf("unknown message: %v", err)
	}
}

func rows(rs []ResourcesRow) []string {
	out := []string{}
	for _, r := range rs {
		out = append(out, r.Relationship+" "+r.Direction+" "+r.Resource.Key()+" "+strings.Join(r.Provenance, "+"))
	}
	return out
}

func TestResources(t *testing.T) {
	ix := index(t)
	got := map[string][]string{}
	for _, key := range []string{"service:alpha-api", "event:com.warehouse.wms.alpha.item.ItemCreated", "flow:intake-flow",
		"channel:alphaEvents", "system:beta", "user:claudioed", "subdomain:storage"} {
		typ, id, _ := ParseTarget(key)
		r, ok := ix.Resolve(typ, id)
		if !ok {
			t.Fatalf("%s does not resolve", key)
		}
		got[key] = rows(ix.Resources(r))
	}
	golden(t, "resources", got)
	if !slices.Contains(got["flow:intake-flow"], "Appears in outbound command:alpha-api-createItem catalog") {
		t.Fatalf("a flow lists what appears in it: %v", got["flow:intake-flow"])
	}
	if !slices.Contains(got["event:com.warehouse.wms.alpha.item.ItemCreated"], "Appears in inbound flow:intake declared") {
		t.Fatalf("a message lists the flows it appears in: %v", got["event:com.warehouse.wms.alpha.item.ItemCreated"])
	}
}

func TestMergeProduceConsume(t *testing.T) {
	msg := Ref{Type: TypeEvent, ID: "e"}
	other := Ref{Type: TypeEvent, ID: "f"}
	in := []ResourcesRow{
		{Resource: msg, Relationship: "Produces", Direction: Outbound, Provenance: []string{"derived"}, RelationshipID: "r1"},
		{Resource: other, Relationship: "Consumes", Direction: Inbound, Provenance: []string{"catalog"}, RelationshipID: "r3"},
		{Resource: msg, Relationship: "Consumes", Direction: Outbound, Provenance: []string{"catalog", "derived"}, RelationshipID: "r2"},
		{Resource: msg, Relationship: "Consumes", Direction: Inbound, Provenance: []string{"pinned"}, RelationshipID: "r4"},
	}
	same(t, "merged", rows(mergeProduceConsume(in)), []string{"Produces & consumes outbound event:e derived+catalog",
		"Consumes inbound event:f catalog", "Consumes inbound event:e pinned"})
}

func TestContextMap(t *testing.T) {
	ix := index(t)
	cm, ok := ix.ContextMapOf("beta")
	if !ok {
		t.Fatal("beta has a context map")
	}
	up := []string{}
	for _, r := range cm.Upstream {
		up = append(up, r.System.ID+": "+r.Label)
	}
	same(t, "upstream", up, []string{"alpha: consumes events from, uses MCP tools of, calls via REST", "carrier-x: calls via REST",
		"wes-work-planning: consumes events from"})
	same(t, "actors", []string{cm.Actors[0].ID, cm.Actors[1].ID}, []string{"agent:helper", "human:planner"})
	same(t, "downstream", len(cm.Downstream), 0)
	cm, _ = ix.ContextMapOf("alpha")
	same(t, "alpha downstream", []string{cm.Downstream[0].System.ID, cm.Downstream[1].System.ID}, []string{"beta", "gamma"})
	if _, ok := ix.ContextMapOf("nope"); ok {
		t.Fatal("an unknown system has no context map")
	}
}

func TestSearch(t *testing.T) {
	ix := index(t)
	hits := ix.Search("  ALPHA ")
	keys := []string{}
	for _, h := range hits {
		keys = append(keys, h.Type+":"+h.ID+"@"+h.DomainID+"/"+h.SystemID)
	}
	same(t, "first", keys[:3], []string{"system:alpha@wms/alpha", "service:alpha@wms/alpha", "container:alpha@wms/alpha"})
	for _, k := range keys {
		if strings.HasPrefix(k, "entity:") || strings.HasPrefix(k, "actor:") {
			t.Fatalf("entities and actors are not searched: %s", k)
		}
	}
	same(t, "label", hits[0].Label, "Alpha")
	same(t, "by name", len(ix.Search("warehouse management")), 1)
	same(t, "none", len(ix.Search("zzz")), 0)
	exact := ix.Search("intake")
	same(t, "exact first", exact[0].Type+":"+exact[0].ID, "flow:intake")
}

func TestDiff(t *testing.T) {
	from := fixture()
	to := fixture()
	same(t, "self", DiffOf(&from, &to), Diff{
		Domains: Changes{Added: []string{}, Removed: []string{}, Changed: []string{}}, Systems: Changes{Added: []string{}, Removed: []string{}, Changed: []string{}},
		Services: Changes{Added: []string{}, Removed: []string{}, Changed: []string{}}, Messages: Changes{Added: []string{}, Removed: []string{}, Changed: []string{}},
		Channels: Changes{Added: []string{}, Removed: []string{}, Changed: []string{}}, Flows: Changes{Added: []string{}, Removed: []string{}, Changed: []string{}},
		Journeys:      Changes{Added: []string{}, Removed: []string{}, Changed: []string{}},
		Relationships: RelationshipChanges{Added: []Relationship{}, Removed: []Relationship{}},
		Findings:      FindingChanges{Opened: []Finding{}, Resolved: []Finding{}}})
	to.Systems[0].Summary = "changed"
	to.Domains = to.Domains[1:]
	to.Services = append(to.Services, Service{ID: "new"})
	to.Messages[0].Version = "9"
	to.Channels = to.Channels[1:]
	to.Flows = append(to.Flows, Flow{ID: "f2"})
	to.Journeys = append(to.Journeys[1:], Journey{ID: "j2"})
	to.Journeys[0].Summary = "changed"
	removed := to.Relationships[0]
	to.Relationships = append(to.Relationships[1:], Relationship{ID: "rsh-new"})
	resolved := to.Findings[0]
	to.Findings = append(to.Findings[1:], Finding{ID: "fnd-new"})
	d := DiffOf(&from, &to)
	same(t, "changes", []Changes{d.Domains, d.Systems, d.Services, d.Messages, d.Channels, d.Flows, d.Journeys}, []Changes{
		{Added: []string{}, Removed: []string{"operator-experience"}, Changed: []string{}},
		{Added: []string{}, Removed: []string{}, Changed: []string{"alpha"}},
		{Added: []string{"new"}, Removed: []string{}, Changed: []string{}},
		{Added: []string{}, Removed: []string{}, Changed: []string{"alpha-ItemGhost"}},
		{Added: []string{}, Removed: []string{"alphaEvents"}, Changed: []string{}},
		{Added: []string{"f2"}, Removed: []string{}, Changed: []string{}},
		{Added: []string{"j2"}, Removed: []string{"item-intake"}, Changed: []string{"reverse"}},
	})
	same(t, "relationships", []string{d.Relationships.Added[0].ID, d.Relationships.Removed[0].ID}, []string{"rsh-new", removed.ID})
	same(t, "findings", []string{d.Findings.Opened[0].ID, d.Findings.Resolved[0].ID}, []string{"fnd-new", resolved.ID})
}

func TestIndexLookups(t *testing.T) {
	ix := index(t)
	for _, c := range []struct {
		ok   bool
		name string
	}{
		{func() bool { _, ok := ix.System("alpha"); return ok }(), "system"},
		{func() bool { _, ok := ix.Service("alpha"); return ok }(), "service"},
		{func() bool { _, ok := ix.Message("alpha-api-listItems"); return ok }(), "message"},
		{func() bool { _, ok := ix.Channel("alphaEvents"); return ok }(), "channel"},
		{func() bool { _, ok := ix.Flow("intake"); return ok }(), "flow"},
		{func() bool { _, ok := ix.Entity("alpha.item"); return ok }(), "entity"},
		{func() bool { _, ok := ix.Owner("platform"); return ok }(), "owner"},
		{func() bool { _, ok := ix.Domain("storage"); return ok }(), "domain"},
	} {
		if !c.ok {
			t.Fatalf("%s lookup failed", c.name)
		}
	}
	if _, ok := ix.System("nope"); ok {
		t.Fatal("unknown system found")
	}
	for key, parent := range map[string]string{
		"subdomain:storage": "domain:wms", "domain:storage": "", "system:alpha": "domain:wms", "service:alpha": "system:alpha",
		"query:alpha-api-listItems": "service:alpha", "channel:alphaEvents": "system:alpha", "entity:alpha.item": "system:alpha",
		"actor:human:planner": "", "flow:intake": "", "team:platform": "",
	} {
		typ, id, _ := ParseTarget(key)
		r, ok := ix.Resolve(typ, id)
		if !ok {
			t.Fatalf("%s does not resolve", key)
		}
		p, ok := ix.Parent(r)
		if parent == "" {
			if ok && typ != TypeDomain {
				t.Fatalf("%s has parent %s", key, p.Key())
			}
			continue
		}
		same(t, key+" parent", p.Key(), parent)
	}
	same(t, "findings of alpha", ix.Findings(Ref{Type: TypeSystem, ID: "alpha"}), 7) // see TestGraphNodesCarryMetricsAndOwners
	if _, ok := ix.Resolve("message", "nope"); ok {
		t.Fatal("unknown message resolved")
	}
}

func TestParseTarget(t *testing.T) {
	for in, want := range map[string][3]any{
		"system:alpha":     {"system", "alpha", true},
		"event:a:b":        {"event", "a:b", true},
		"system:":          {"system", "", false},
		":x":               {"", "x", false},
		"no-colon":         {"no-colon", "", false},
		"actor:human:role": {"actor", "human:role", true},
	} {
		typ, id, ok := ParseTarget(in)
		same(t, in, [3]any{typ, id, ok}, want)
	}
}
