package fleet

import (
	"fmt"
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

const (
	fE1    = "com.warehouse.wms.prod.thing.E1"
	fE2    = "com.warehouse.wms.prod.thing.E2"
	fE3    = "com.warehouse.wms.quiet.thing.E3"
	fOut   = "com.warehouse.wes.cons.case.Opened"
	fAsked = "com.warehouse.wes.cons.case.Asked"
	fGhost = "com.warehouse.wms.ghost.g.Ghost"
)

// flowBuilder is a builder with a handful of systems, messages and declared relations: prod
// publishes E1 and E2, quiet publishes E3, cons consumes them and opens cases, calls prov and an
// unknown carrier, and k calls cons.
func flowBuilder() *builder {
	b := &builder{systems: map[string]*System{}, messages: map[string]*Message{}, services: map[string]*Service{},
		rels: map[string]*Relationship{}, relMessages: map[string]string{}, l: &landscape.Landscape{}}
	sys := func(id, name, domain string, owners ...Ref) {
		b.systems[id] = &System{ID: id, Name: name, Domain: Ref{Type: TypeDomain, ID: domain, Name: strings.ToUpper(domain)}, Owners: owners}
	}
	sys("prod", "Producer", "wms", Ref{Type: TypeUser, ID: "ann", Name: "Ann"})
	sys("quiet", "Quiet", "wms")
	sys("cons", "Consumer", "wes", Ref{Type: TypeTeam, ID: "ops", Name: "Ops"}, Ref{Type: TypeUser, ID: "ann", Name: "Ann"})
	sys("prov", "Provider", "wes")
	sys("k", "Kaller", "wes")
	msg := func(id, kind, name, summary, system string) {
		b.messages[id] = &Message{ID: id, Kind: kind, Name: name, Version: "1", Summary: summary, System: Ref{Type: TypeSystem, ID: system}}
	}
	msg(fE1, TypeEvent, "E1", "", "prod")
	msg(fE2, TypeEvent, "E2", "", "prod")
	msg(fE3, TypeEvent, "E3", "", "quiet")
	msg(fOut, TypeEvent, "Opened", "", "cons")
	msg("prov-api-doIt", TypeCommand, "doIt", "Do it now. More.", "prov")
	msg("cons-api-start", TypeCommand, "start", "(internal) start", "cons")
	msg("cons-mcp-look", TypeQuery, "look", "Look at things, carefully", "cons")
	msg("cons-api-askMe", TypeCommand, "askMe", "", "cons")
	msg("cons-api-lonely", TypeCommand, "lonely", "Lonely op", "cons")
	b.services["k-api"] = &Service{ID: "k-api", System: Ref{Type: TypeSystem, ID: "k"}}
	b.services["cons"] = &Service{ID: "cons", System: Ref{Type: TypeSystem, ID: "cons"}}
	b.rels["a"] = &Relationship{Type: RelSends, From: Ref{Type: TypeService, ID: "k-api"}, To: Ref{Type: TypeCommand, ID: "cons-api-askMe"}}
	b.rels["b"] = &Relationship{Type: RelReceives, From: Ref{Type: TypeService, ID: "cons"}, To: Ref{Type: TypeCommand, ID: "cons-api-lonely"}}
	b.rels["c"] = &Relationship{Type: RelSends, From: Ref{Type: TypeChannel, ID: "nowhere"}, To: Ref{Type: TypeCommand, ID: "cons-api-lonely"}}
	b.relMessages["r4"], b.relMessages["r6"] = "prov-api-doIt", "cons-api-askMe"
	ev := func(id, from, to string, types []string, bz *landscape.Business) landscape.Relation {
		return landscape.Relation{ID: id, Kind: landscape.RelationInteraction, Technology: landscape.TechEvent, From: from, To: to,
			Operation: landscape.OperationRef{EventTypes: types}, Provenance: landscape.ProvenanceDeclared, Business: bz}
	}
	call := func(id, from, to, op string, bz *landscape.Business) landscape.Relation {
		return landscape.Relation{ID: id, Kind: landscape.RelationInteraction, Technology: landscape.TechREST, From: from, To: to,
			Operation: landscape.OperationRef{OperationID: op}, Provenance: landscape.ProvenanceDeclared, Business: bz}
	}
	sub := ev("r1", "prod", "cons", []string{fE1, fE2}, &landscape.Business{Process: "p", UseCases: []string{"ConsumeFact", "Open"}})
	sub.Kind = landscape.RelationSubscription
	event := func(ref string) landscape.Trigger { return landscape.Trigger{Kind: "event", Ref: ref, Actor: "system"} }
	derived := ev("r9", "prod", "cons", []string{fE1}, &landscape.Business{Process: "q9"})
	derived.Provenance = landscape.ProvenanceDerived
	b.l.Relations = []landscape.Relation{
		sub,
		ev("r2", "cons", "cons", []string{fOut}, &landscape.Business{Process: "p", Capability: "case.intake", UseCase: "Open",
			Triggers: []landscape.Trigger{event(fE1), event(fE3), event(fGhost)}}),
		ev("r3", "cons", "cons", []string{fOut}, &landscape.Business{Process: "p", Capability: "later", UseCase: "Open", Triggers: []landscape.Trigger{event(fE2)}}),
		call("r4", "cons", "prov", "doIt", &landscape.Business{Process: "p", UseCase: "Do", UseCases: []string{"Ignored"}, Triggers: []landscape.Trigger{
			{Kind: "api", Via: "rest", Ref: "start", Actor: "human:floor-lead"},
			{Kind: "agent", Ref: "look", Actor: "agent:bot-x"},
			{Kind: "schedule", Ref: "nightly", Actor: "system"},
		}}),
		call("r5", "cons", "carrier", "ship", &landscape.Business{Process: "p", UseCases: []string{"Ship", "Track"}}),
		call("r6", "k", "cons", "askMe", &landscape.Business{Process: "p", UseCase: "Ask"}),
		ev("r7", "cons", "cons", []string{fAsked}, &landscape.Business{Process: "p", UseCase: "Answer", Triggers: []landscape.Trigger{
			{Kind: "api", Via: "rest", Ref: "askMe", Actor: "system"},
			{Kind: "api", Via: "rest", Ref: "lonely", Actor: "system"},
		}}),
		derived,
		ev("r10", "prod", "cons", []string{fE1}, nil),
		ev("r11", "prod", "cons", []string{fE1}, &landscape.Business{}),
		ev("r12", "prod", "prod", []string{fE1}, &landscape.Business{Process: "p2"}),
	}
	return b
}

// describe renders a flow's steps in order: title [use case] actor @system res -> next titles.
func describe(f Flow) []string {
	titles := map[string]string{}
	for _, s := range f.Steps {
		titles[s.ID] = s.Title
	}
	out := make([]string, len(f.Steps))
	for i, s := range f.Steps {
		line := s.Title + " [" + s.UseCase + "]"
		if s.Actor != nil {
			line += " " + s.Actor.Kind + ":" + s.Actor.Name
		}
		if s.System != nil {
			line += " @" + s.System.ID + "/" + s.System.Name
		}
		if s.Resource != nil {
			line += " " + s.Resource.Type + ":" + s.Resource.ID
		}
		var next []string
		for _, n := range s.Next {
			next = append(next, titles[n.StepID]+n.Label)
		}
		out[i] = line + " -> " + strings.Join(next, " | ")
	}
	return out
}

func derivedFlows(t *testing.T) map[string]Flow {
	t.Helper()
	b := flowBuilder()
	b.buildFlows()
	out := map[string]Flow{}
	for _, f := range b.flows {
		out[f.ID] = f
	}
	return out
}

// TestDerivedFlowReadsInBusinessLanguage: one step per fact (the same event published on two
// channels, or named by a subscription and a trigger, is one step), titled "<System> publishes
// E", "<System> handles E (<use case>)", "<System> calls <operation> on <System>" or "<Role> calls
// ...", with the real actor, ordered entry points first.
func TestDerivedFlowReadsInBusinessLanguage(t *testing.T) {
	flows := derivedFlows(t)
	same(t, "flows", len(flows), 2)
	f := flows["p"]
	same(t, "steps", describe(f), []string{
		"A client calls lonely op on Consumer [Answer] command:cons-api-lonely -> Consumer publishes Asked",
		"Bot x agent calls look at things on Consumer [Do] agent:bot-x query:cons-mcp-look -> Consumer calls do it now on Provider",
		"Consumer calls ship on Carrier [Ship, Track] system:Consumer @cons/Consumer system:carrier -> ",
		"Consumer handles Ghost (Open) [Open] system:Consumer @cons/Consumer -> Consumer publishes Opened",
		"Consumer runs schedule nightly [Do] system:Consumer @cons/Consumer -> Consumer calls do it now on Provider",
		"Floor lead calls start on Consumer [Do] human:floor-lead command:cons-api-start -> Consumer calls do it now on Provider",
		"Kaller calls askMe on Consumer [Ask, Answer] system:Kaller @k/Kaller command:cons-api-askMe -> Consumer publishes Asked",
		"Producer publishes E1 [] system:Producer @prod/Producer event:" + fE1 + " -> Consumer handles E1 (ConsumeFact, Open)",
		"Producer publishes E2 [] system:Producer @prod/Producer event:" + fE2 + " -> Consumer handles E2 (ConsumeFact, Open)",
		"Quiet publishes E3 [] system:Quiet @quiet/Quiet event:" + fE3 + " -> Consumer handles E3 (Open)",
		"Consumer calls do it now on Provider [Do] system:Consumer @cons/Consumer command:prov-api-doIt -> ",
		"Consumer handles E1 (ConsumeFact, Open) [ConsumeFact, Open] system:Consumer @cons/Consumer event:" + fE1 + " -> Consumer publishes Opened",
		"Consumer handles E2 (ConsumeFact, Open) [ConsumeFact, Open] system:Consumer @cons/Consumer event:" + fE2 + " -> Consumer publishes Opened",
		"Consumer handles E3 (Open) [Open] system:Consumer @cons/Consumer event:" + fE3 + " -> Consumer publishes Opened",
		"Consumer publishes Asked [Answer] system:Consumer @cons/Consumer -> ",
		"Consumer publishes Opened [Open] system:Consumer @cons/Consumer event:" + fOut + " -> ",
	})
	same(t, "name", f.Name+"|"+f.Source+"|"+f.Process+"|"+f.Capability, "P|derived|p|case.intake")
	same(t, "systems", f.Systems, []Ref{{Type: TypeSystem, ID: "carrier", Name: "Carrier"}, {Type: TypeSystem, ID: "cons", Name: "Consumer"},
		{Type: TypeSystem, ID: "k", Name: "Kaller"}, {Type: TypeSystem, ID: "prod", Name: "Producer"},
		{Type: TypeSystem, ID: "prov", Name: "Provider"}, {Type: TypeSystem, ID: "quiet", Name: "Quiet"}})
	same(t, "domains", f.Domains, []Ref{{Type: TypeDomain, ID: "wes", Name: "WES"}, {Type: TypeDomain, ID: "wms", Name: "WMS"}})
	same(t, "owners", f.Owners, []Ref{{Type: TypeTeam, ID: "ops", Name: "Ops"}, {Type: TypeUser, ID: "ann", Name: "Ann"}})
	var res []string
	for _, r := range f.Resources {
		res = append(res, r.Type+":"+r.ID)
	}
	same(t, "resources", res, []string{"command:cons-api-askMe", "command:cons-api-lonely", "command:cons-api-start", "command:prov-api-doIt",
		"event:" + fOut, "event:" + fE1, "event:" + fE2, "event:" + fE3, "query:cons-mcp-look", "system:carrier"})
	same(t, "p2", describe(flows["p2"]), []string{"Producer publishes E1 [] system:Producer @prod/Producer event:" + fE1 + " -> "})
}

func TestTitleUseCases(t *testing.T) {
	for _, c := range []struct {
		uc   []string
		want string
	}{
		{nil, ""},
		{[]string{"A"}, " (A)"},
		{[]string{"A", "B"}, " (A, B)"},
		{[]string{"ApplyE1", "Other"}, " (ApplyE1)"},
		{[]string{"ApplyE1", "ApplyE2", "Other"}, " (ApplyE1)"},
		{[]string{"ApplyX", "ApplyE1", "ApplyE1Again"}, " (ApplyE1, ApplyE1Again)"},
		{[]string{"X", "Y", "Z"}, ""},
	} {
		same(t, fmt.Sprint(c.uc), titleUseCases("E1", c.uc), c.want)
	}
}

func TestOrderStepsRanksThenTitles(t *testing.T) {
	steps := map[string]*FlowStep{
		"a": {ID: "a", Title: "same", Next: []FlowNext{{StepID: "c"}, {StepID: "gone"}}},
		"b": {ID: "b", Title: "same", Next: []FlowNext{{StepID: "c"}}},
		"c": {ID: "c", Title: "A late", Next: []FlowNext{{StepID: "d"}}},
		"d": {ID: "d", Title: "Z"},
		"x": {ID: "x", Title: "cycle 2", Next: []FlowNext{{StepID: "y"}}},
		"y": {ID: "y", Title: "cycle 1", Next: []FlowNext{{StepID: "x"}}},
		"z": {ID: "z", Title: "after the cycle"},
	}
	steps["y"].Next = append(steps["y"].Next, FlowNext{StepID: "z"})
	var got []string
	for _, s := range orderSteps(steps) {
		got = append(got, s.ID)
	}
	same(t, "order", got, []string{"a", "b", "c", "d", "z", "y", "x"})
	same(t, "empty", orderSteps(map[string]*FlowStep{}), []FlowStep{})
}

func TestOperationLabelAndClip(t *testing.T) {
	b := flowBuilder()
	b.messages["long"] = &Message{Name: "long", Summary: "Revise an Active process path's matchPrefix/requiredCapabilities/cycleTimeP95 now"}
	b.messages["dot"] = &Message{Name: "dot", Summary: " List items."}
	for mid, want := range map[string]string{
		"unknown": "fallback", "prov-api-doIt": "do it now", "cons-api-start": "start", "cons-mcp-look": "look at things",
		"cons-api-askMe": "askMe", "dot": "list items", "long": "revise an Active process path's…",
	} {
		same(t, mid, b.operationLabel(mid, "fallback"), want)
	}
	same(t, "fits", clip("abcde", 5), "abcde")
	same(t, "word", clip("ab cd ef", 7), "ab cd…")
	same(t, "no space", clip("abcdefgh", 4), "abcd…")
	same(t, "leading space", clip(" abcdefgh", 4), " abc…")
	same(t, "event names", []string{b.eventName(fE1), b.eventName(fGhost), b.eventName("Plain")}, []string{"E1", "Ghost", "Plain"})
}
