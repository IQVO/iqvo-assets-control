package fleet

import (
	"errors"
	"strings"
	"testing"
)

// The architecture explorer (ADR 0015) over the fixture: alpha is depended on by beta (event,
// mcp, rest) and gamma (event); beta depends on carrier-x (rest) and wes-work-planning (event);
// console stands alone.

func TestBriefingOfASystem(t *testing.T) {
	ix := index(t)
	b, err := ix.BriefingOf(TypeSystem, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if b.Subject.Key() != "system:alpha" || b.System == nil || b.System.ID != "alpha" || b.Domain == nil || b.Domain.ID != "wms" {
		t.Fatalf("subject = %+v system %+v domain %+v", b.Subject, b.System, b.Domain)
	}
	contains(t, b.Summary, "Alpha is an internal system", "owned by", "publishes", "2 systems depend on it")
	if len(b.Upstream) != 0 || len(b.Downstream) != 2 || b.Downstream[0].System.ID != "beta" {
		t.Fatalf("upstream %+v downstream %+v", b.Upstream, b.Downstream)
	}
	if b.Impact != (BriefingImpact{Dependents: 2, Depth: 2}) {
		t.Fatalf("impact = %+v", b.Impact)
	}
	if b.Findings.Warning+b.Findings.Info+b.Findings.Error == 0 || len(b.Findings.Top) > 5 {
		t.Fatalf("findings = %+v", b.Findings)
	}
	checkSuggestions(t, b)
}

func contains(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%q lacks %q", text, want)
		}
	}
}

func checkSuggestions(t *testing.T, b Briefing) {
	t.Helper()
	skills := []string{}
	for _, s := range b.Suggestions {
		skills = append(skills, s.Skill)
	}
	if strings.Join(skills, ",") != "assess_change_impact,plan_integration,trace_connection,find_capability,search_catalog" {
		t.Fatalf("suggestions = %v", skills)
	}
	if b.Suggestions[2].Arguments["to"] != "system:beta" {
		t.Fatalf("trace suggestion = %+v", b.Suggestions[2])
	}
}

func TestBriefingOfAMessageListsProducersAndConsumers(t *testing.T) {
	ix := index(t)
	b, err := ix.BriefingOf("message", tCreated)
	if err != nil {
		t.Fatal(err)
	}
	if b.Subject.Type != TypeEvent || len(b.Upstream) != 1 || b.Upstream[0].System.ID != "alpha" {
		t.Fatalf("upstream = %+v", b.Upstream)
	}
	if got := len(b.Downstream); got != 3 { // alpha, beta and gamma consume it
		t.Fatalf("downstream = %+v", b.Downstream)
	}
	if !strings.Contains(b.Summary, "is an event of Alpha") || !strings.Contains(b.Summary, "consumed by 3 systems") {
		t.Fatalf("summary = %q", b.Summary)
	}
	if b.Suggestions[2].Skill != SkillTraceConnection || b.Suggestions[2].Arguments["from"] != "system:alpha" {
		t.Fatalf("trace suggestion = %+v", b.Suggestions)
	}
}

func TestBriefingOfEveryType(t *testing.T) {
	ix := index(t)
	targets := [][2]string{{TypeService, "beta"}, {TypeContainer, "beta-worker"}, {TypeCommand, "alpha-api-createItem"},
		{TypeChannel, "alphaEvents"}, {TypeChannel, "warehouse.alpha.events"}, {TypeFlow, "intake"}, {TypeJourney, "item-intake"},
		{TypeOwner, "claudioed"}, {TypeTeam, "platform"}, {TypeDomain, "wes"}, {TypeSubdomain, "storage"},
		{TypeAgentSurface, "beta:mcp-tool:close_task"}, {TypeEntity, ix.M.Entities[0].ID}}
	for _, tg := range targets {
		b, err := ix.BriefingOf(tg[0], tg[1])
		if err != nil {
			t.Fatalf("%v: %v", tg, err)
		}
		if b.Summary == "" || len(b.Facts) == 0 || b.Suggestions == nil || b.Specifications == nil {
			t.Fatalf("%v: briefing = %+v", tg, b)
		}
		seen := map[string]bool{}
		for _, f := range b.Facts {
			if seen[f.Key] {
				t.Fatalf("%v: fact key %q repeated: %+v", tg, f.Key, b.Facts)
			}
			seen[f.Key] = true
		}
	}
	golden(t, "briefings", map[string]any{"system": must(ix.BriefingOf(TypeSystem, "beta")),
		"domain": must(ix.BriefingOf(TypeDomain, "wes")), "command": must(ix.BriefingOf(TypeCommand, "alpha-api-createItem")),
		"surface": must(ix.BriefingOf(TypeAgentSurface, "beta:mcp-tool:close_task"))})
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestBriefingErrors(t *testing.T) {
	ix := index(t)
	if _, err := ix.BriefingOf("galaxy", "x"); !errors.Is(err, ErrInvalidExploreType) {
		t.Fatalf("unknown type: %v", err)
	}
	if _, err := ix.BriefingOf(TypeSystem, "nope"); !errors.Is(err, ErrUnknownTarget) {
		t.Fatalf("unknown system: %v", err)
	}
	if _, err := ix.BriefingOf(TypeQuery, "alpha-api-createItem"); !errors.Is(err, ErrUnknownTarget) {
		t.Fatalf("a command read as a query: %v", err)
	}
}

func paths(t *testing.T, ix *Index, from, to string, maxHops int) ConnectionPaths {
	t.Helper()
	ft, fid, _ := ParseTarget(from)
	tt, tid, _ := ParseTarget(to)
	fr, fs, err := ix.PathEnd(ft, fid)
	if err != nil {
		t.Fatal(err)
	}
	tr, ts, err := ix.PathEnd(tt, tid)
	if err != nil {
		t.Fatal(err)
	}
	return ix.PathsBetween(fr, fs, tr, ts, maxHops)
}

func TestPathsDirect(t *testing.T) {
	p := paths(t, index(t), "system:beta", "system:alpha", 0)
	if !p.Connected || !p.Direct || len(p.Paths) != 1 || p.Paths[0].Hops[0].Direction != HopDependsOn || p.Paths[0].Kind != PathDependency {
		t.Fatalf("paths = %+v", p)
	}
	if !strings.HasPrefix(p.Summary, "Beta Service depends on Alpha directly over event, mcp and rest") {
		t.Fatalf("summary = %q", p.Summary)
	}
	back := paths(t, index(t), "system:alpha", "system:beta", 0)
	if back.Paths[0].Hops[0].Direction != HopDependedOnBy || back.Paths[0].Hops[0].MessageCount == 0 || back.Paths[0].Kind != PathDependency {
		t.Fatalf("reverse = %+v", back.Paths[0].Hops[0])
	}
}

// gamma and wes-work-planning share no dependency chain (gamma -> alpha <- beta -> wes-work-planning): the
// answer falls back to the undirected graph and says they are only related.
func TestPathsRelatedWhenNoChainExists(t *testing.T) {
	p := paths(t, index(t), "system:gamma", "event:"+tWave, 0)
	if !p.Connected || p.Direct || p.ToSystem.ID != "wes-work-planning" || len(p.Paths) != 1 || p.Paths[0].Length != 3 ||
		p.Paths[0].Kind != PathRelated {
		t.Fatalf("paths = %+v", p)
	}
	hops := []string{}
	for _, h := range p.Paths[0].Hops {
		hops = append(hops, h.From.ID+">"+h.Direction+">"+h.To.ID)
	}
	if strings.Join(hops, " ") != "gamma>depends-on>alpha alpha>depended-on-by>beta beta>depends-on>wes-work-planning" {
		t.Fatalf("hops = %v", hops)
	}
	contains(t, p.Summary, "WaveReleased belongs to Wes Work Planning",
		"No dependency chain links Gamma and Wes Work Planning within 4 hops; they are related through Alpha and Beta Service")
	golden(t, "paths", p)
}

func TestPathsUnconnectedAndSame(t *testing.T) {
	ix := index(t)
	if short := paths(t, ix, "system:gamma", "system:wes-work-planning", 2); short.Connected || len(short.Paths) != 0 {
		t.Fatalf("within 2 hops = %+v", short)
	} else {
		contains(t, short.Summary, "not connected within 2 hops", "Look up to 6 hops")
	}
	if lone := paths(t, ix, "system:console", "system:alpha", 6); lone.Connected || strings.Contains(lone.Summary, "Look up to") {
		t.Fatalf("console = %+v", lone)
	}
	same := paths(t, ix, "service:alpha", "system:alpha", 0)
	if !same.Connected || len(same.Paths) != 0 {
		t.Fatalf("same = %+v", same)
	}
	contains(t, same.Summary, "same system")
}

func TestPathEndErrors(t *testing.T) {
	ix := index(t)
	if _, _, err := ix.PathEnd(TypeDomain, "wms"); !errors.Is(err, ErrNotTraceable) {
		t.Fatalf("domain: %v", err)
	}
	if _, _, err := ix.PathEnd("galaxy", "x"); !errors.Is(err, ErrInvalidExploreType) {
		t.Fatalf("galaxy: %v", err)
	}
	if _, _, err := ix.PathEnd(TypeSystem, "nope"); !errors.Is(err, ErrUnknownTarget) {
		t.Fatalf("nope: %v", err)
	}
}

// A dependency chain wins over a shorter related path, and a chain against the asked direction is read
// back from the from side.
func TestDependencyChainsComeFirst(t *testing.T) {
	m := &Model{Systems: []System{
		{ID: "a", Name: "A", DependsOn: []SystemRelationship{{System: Ref{Type: TypeSystem, ID: "b"}}, {System: Ref{Type: TypeSystem, ID: "x"}}}},
		{ID: "b", Name: "B", DependsOn: []SystemRelationship{{System: Ref{Type: TypeSystem, ID: "c"}}}},
		{ID: "c", Name: "C", DependsOn: []SystemRelationship{{System: Ref{Type: TypeSystem, ID: "z"}}}},
		{ID: "x", Name: "X"}, {ID: "z", Name: "Z", DependsOn: []SystemRelationship{{System: Ref{Type: TypeSystem, ID: "x"}}}}}}
	ix := NewIndex(m)
	ref := func(id string) Ref { return ix.systems[id].ref() }
	p := ix.PathsBetween(ref("a"), ref("a"), ref("z"), ref("z"), 4)
	if len(p.Paths) != 1 || p.Paths[0].Kind != PathDependency || p.Paths[0].Length != 3 {
		t.Fatalf("a -> z = %+v", p.Paths)
	}
	contains(t, p.Summary, "A dependency chain of 3 hops links A and Z: A depends on B")
	back := ix.PathsBetween(ref("z"), ref("z"), ref("a"), ref("a"), 4)
	if len(back.Paths) != 1 || back.Paths[0].Kind != PathDependency || back.Paths[0].Hops[0].From.ID != "z" ||
		back.Paths[0].Hops[0].Direction != HopDependedOnBy {
		t.Fatalf("z -> a = %+v", back.Paths)
	}
	// the related path a - x - z is shorter, but it is answered only where no chain fits
	// a chain through systems that depend on each other keeps one direction on every hop
	mutual := &Model{Systems: []System{
		{ID: "p", Name: "P"},
		{ID: "q", Name: "Q", DependsOn: []SystemRelationship{{System: Ref{Type: TypeSystem, ID: "p"}}, {System: Ref{Type: TypeSystem, ID: "r"}}}},
		{ID: "r", Name: "R", DependsOn: []SystemRelationship{{System: Ref{Type: TypeSystem, ID: "q"}}}}}}
	mx := NewIndex(mutual)
	mp := mx.PathsBetween(mx.systems["p"].ref(), mx.systems["p"].ref(), mx.systems["r"].ref(), mx.systems["r"].ref(), 4)
	if len(mp.Paths) != 1 || mp.Paths[0].Hops[0].Direction != HopDependedOnBy || mp.Paths[0].Hops[1].Direction != HopDependedOnBy {
		t.Fatalf("p -> r through mutual q, r = %+v", mp.Paths)
	}
	if short := ix.PathsBetween(ref("a"), ref("a"), ref("z"), ref("z"), 2); len(short.Paths) != 1 || short.Paths[0].Kind != PathRelated {
		t.Fatalf("within 2 hops = %+v", short.Paths)
	}
}

func TestShortestPathsAreCappedAndOrdered(t *testing.T) {
	adj := map[string][]string{"a": {"b", "c", "d", "e"}, "b": {"a", "z"}, "c": {"a", "z"}, "d": {"a", "z"}, "e": {"a", "z"},
		"z": {"b", "c", "d", "e"}}
	got := shortestPaths(adj, "a", "z", 2, bfs(adj, "z", 4))
	if len(got) != 3 || strings.Join(got[0], "") != "abz" || strings.Join(got[2], "") != "adz" {
		t.Fatalf("paths = %v", got)
	}
}

func TestIntegrationOptions(t *testing.T) {
	ix := index(t)
	o, ok := ix.IntegrationOptionsOf("alpha", "beta")
	if !ok {
		t.Fatal("alpha/beta not found")
	}
	if o.Existing == nil || o.Existing.MessageCount == 0 || o.Consumer == nil || o.Consumer.ID != "beta" {
		t.Fatalf("existing = %+v", o.Existing)
	}
	if len(o.Events) == 0 || o.Events[0].Message.ID != tCreated || o.Events[0].Consumers != 2 || !o.Events[0].ConsumedByConsumer {
		t.Fatalf("events = %+v", o.Events)
	}
	if len(o.Operations) == 0 || o.Operations[0].Message.Type != TypeQuery || !usesCreateItem(o.Operations) {
		t.Fatalf("operations = %+v", o.Operations)
	}
	contains(t, o.Recommendations[0], "Already integrated: Beta Service consumes 1 event and calls 1 operation of Alpha")
	contains(t, o.Summary, "Beta Service already depends on it")
	golden(t, "integration", o)
}

func usesCreateItem(ops []IntegrationOperation) bool {
	for _, x := range ops {
		if x.Message.ID == "alpha-api-createItem" {
			return x.UsedByConsumer && x.Technology == "rest"
		}
	}
	return false
}

func TestIntegrationOptionsWithoutConsumerOrContract(t *testing.T) {
	ix := index(t)
	b, _ := ix.IntegrationOptionsOf("beta", "")
	if len(b.AgentSurfaces) != 3 || b.Consumer != nil || b.Existing != nil {
		t.Fatalf("beta = %+v", b)
	}
	if _, ok := ix.IntegrationOptionsOf("nope", ""); ok {
		t.Fatal("unknown provider found")
	}
	if _, ok := ix.IntegrationOptionsOf("alpha", "nope"); ok {
		t.Fatal("unknown consumer found")
	}
	lone, _ := ix.IntegrationOptionsOf("carrier-x", "console")
	contains(t, strings.Join(lone.Recommendations, " "), "publishes no contract")
	contains(t, lone.Summary, "Console does not depend on it yet")
}

func TestSpecificationKindsOf(t *testing.T) {
	got := SpecificationKindsOf([]SpecificationRef{{Kind: SpecA2AAgentCard}, {Kind: SpecMCPPrimitives}, {Kind: SpecMCPServerCard},
		{Kind: SpecOpenAPI}})
	if strings.Join(got, ",") != "openapi,mcp,a2a" {
		t.Fatalf("kinds = %v", got)
	}
	if got := SpecificationKindsOf(nil); got == nil || len(got) != 0 {
		t.Fatalf("none = %v", got)
	}
}

func TestExploreWords(t *testing.T) {
	if plural(1, "query", "queries") != "1 query" || plural(2, "query", "queries") != "2 queries" || plural(0, "hop", "") != "0 hops" {
		t.Fatal("plural")
	}
	if joinWords([]string{"a", "b", "c"}) != "a, b and c" || joinWords(nil) != "" || article("event") != "an" || article("system") != "a" {
		t.Fatal("words")
	}
	if carried([]string{"event"}, 2) != "2 events" || carried([]string{"rest"}, 1) != "1 operation" ||
		carried([]string{"event", "rest"}, 3) != "3 messages" || carried(nil, 0) != "no message named" {
		t.Fatal("carried")
	}
}
