package fleet

import (
	"slices"
	"strings"
	"testing"
)

// Unit rules of the builder the fixture exercises only on its happy path.

// A flow's service steps and resources point at the merged service; any other resource, even one with
// the same id, is left alone, and a resource listed twice after the merge is kept once.
func TestAMergedFlowPointsOnlyItsServicesAtTheMergedService(t *testing.T) {
	merged := Ref{Type: TypeService, ID: "alpha", Name: "Alpha"}
	mg := merger{alias: map[string]Ref{"alpha-api": merged}}
	api := Ref{Type: TypeService, ID: "alpha-api"}
	same := Ref{Type: TypeEvent, ID: "alpha-api"}
	f := Flow{Steps: []FlowStep{{ID: "s1", Resource: &api}, {ID: "s2", Resource: &same}, {ID: "s3"}},
		Resources: []Ref{api, same, merged}}
	mg.flow(&f)
	if f.Steps[0].Resource.Key() != "service:alpha" || f.Steps[1].Resource.Key() != "event:alpha-api" || f.Steps[2].Resource != nil {
		t.Fatalf("steps = %+v %+v %+v", f.Steps[0].Resource, f.Steps[1].Resource, f.Steps[2].Resource)
	}
	keys := []string{}
	for _, r := range f.Resources {
		keys = append(keys, r.Key())
	}
	if strings.Join(keys, ",") != "service:alpha,event:alpha-api" {
		t.Fatalf("resources = %v", keys)
	}
}

// A model stored before ADR 0009 reads back with empty, never null, interface and container lists; the
// lists it has are kept.
func TestEnsureServiceListsFillsOnlyTheMissingLists(t *testing.T) {
	m := Model{Services: []Service{{ID: "old"}, {ID: "new", Interfaces: []Interface{{ID: "new-api"}}, Containers: []Container{{ID: "new"}}}}}
	m.EnsureServiceLists()
	if m.Services[0].Interfaces == nil || len(m.Services[0].Interfaces) != 0 || m.Services[0].Containers == nil || len(m.Services[0].Containers) != 0 {
		t.Fatalf("old = %+v", m.Services[0])
	}
	if len(m.Services[1].Interfaces) != 1 || len(m.Services[1].Containers) != 1 {
		t.Fatalf("new = %+v", m.Services[1])
	}
}

// The technology of a call: rest for an HTTP operation whatever serves it, else the kind of the
// offering service, else the fallback.
func TestACallsTechnology(t *testing.T) {
	b := &builder{messages: map[string]*Message{
		"http-on-mcp": {ID: "http-on-mcp", HTTP: &HTTPOperation{Method: "GET", Path: "/x"}, Service: Ref{ID: "mcp"}},
		"tool":        {ID: "tool", Service: Ref{ID: "mcp"}},
		"skill":       {ID: "skill", Service: Ref{ID: "a2a"}},
		"op":          {ID: "op", Service: Ref{ID: "api"}},
		"orphan":      {ID: "orphan", Service: Ref{ID: "gone"}},
	}, services: map[string]*Service{"mcp": {ID: "mcp", Kind: ServiceMCP}, "a2a": {ID: "a2a", Kind: ServiceA2A}, "api": {ID: "api", Kind: ServiceAPI}}}
	for mid, want := range map[string]string{"http-on-mcp": "rest", "tool": "mcp", "skill": "a2a", "op": "rest", "orphan": "event", "unknown": "event"} {
		if got := b.callTechnology(mid, "event"); got != want {
			t.Errorf("callTechnology(%s) = %q, want %q", mid, got, want)
		}
	}
}

// The first word of a tool or skill name; none for a name of separators only.
func TestTheFirstTokenOfAName(t *testing.T) {
	for name, want := range map[string]string{"close_task": "close", "Get-Task": "get", "a.b": "a", "": "", "__-.": ""} {
		if got := firstToken(name); got != want {
			t.Errorf("firstToken(%q) = %q, want %q", name, got, want)
		}
	}
}

// A message's specification document: the exact path first, then a document of the same name, then
// the bundle's, then one of the hinted source; the first of equals; none of another system or kind.
func TestTheSpecificationOfAMessage(t *testing.T) {
	ref := func(sys, kind, source, path string) SpecificationRef {
		return SpecificationRef{System: sys, Kind: kind, Source: source, Path: path}
	}
	cases := []struct {
		name string
		hint MessageSpec
		refs []SpecificationRef
		want string // the chosen path, "" for none
	}{
		{"the exact path beats the bundle's document of the same name", MessageSpec{Kind: SpecAsyncAPI, Source: SourceEcosystem, Path: "contracts/a.yaml"},
			[]SpecificationRef{ref("s", SpecAsyncAPI, SourceBundle, "z/a.yaml"), ref("s", SpecAsyncAPI, SourceEcosystem, "contracts/a.yaml")}, "contracts/a.yaml"},
		{"the same name beats the bundle", MessageSpec{Kind: SpecAsyncAPI, Source: SourceEcosystem, Path: "contracts/a.yaml"},
			[]SpecificationRef{ref("s", SpecAsyncAPI, SourceBundle, "q/other.yaml"), ref("s", SpecAsyncAPI, SourceEcosystem, "z/a.yaml")}, "z/a.yaml"},
		{"no hint: the bundle beats the hinted source", MessageSpec{Kind: SpecAsyncAPI, Source: SourceEcosystem},
			[]SpecificationRef{ref("s", SpecAsyncAPI, SourceEcosystem, ""), ref("s", SpecAsyncAPI, SourceBundle, "b.yaml")}, "b.yaml"},
		{"the hinted source beats another", MessageSpec{Kind: SpecAsyncAPI, Source: SourceEcosystem},
			[]SpecificationRef{ref("s", SpecAsyncAPI, "mirror", "m.yaml"), ref("s", SpecAsyncAPI, SourceEcosystem, "e.yaml")}, "e.yaml"},
		{"the first of equals", MessageSpec{Kind: SpecAsyncAPI, Source: SourceEcosystem},
			[]SpecificationRef{ref("s", SpecAsyncAPI, SourceEcosystem, "first.yaml"), ref("s", SpecAsyncAPI, SourceEcosystem, "second.yaml")}, "first.yaml"},
		{"another system or kind is never the message's", MessageSpec{Kind: SpecAsyncAPI, Source: SourceBundle, Path: "a.yaml"},
			[]SpecificationRef{ref("t", SpecAsyncAPI, SourceBundle, "a.yaml"), ref("s", SpecOpenAPI, SourceBundle, "a.yaml")}, ""},
	}
	for _, c := range cases {
		b := &builder{specs: &specs{refs: c.refs}}
		got := b.specRefFor(&Message{System: Ref{Type: TypeSystem, ID: "s"}, Spec: &c.hint})
		gotPath := ""
		if got != nil {
			gotPath = got.Path
		}
		if gotPath != c.want || (got == nil) != (c.want == "") {
			t.Errorf("%s: chose %q, want %q", c.name, gotPath, c.want)
		}
	}
}

// A journey's resources include the flows its own stages name, a flow's are the journeys whose stages
// name it: exactly those, each with its stage, never another journey's or another flow's.
func TestJourneyAndFlowResourcesAreTheirOwnStages(t *testing.T) {
	ix := index(t)
	journeyRows := func(r Ref) []string {
		var out []string
		for _, row := range ix.Resources(r) {
			if row.Relationship == "Includes" || row.Relationship == "Part of journey" {
				out = append(out, row.Relationship+" "+row.Resource.Key()+" "+row.RelationshipID)
			}
		}
		slices.Sort(out)
		return out
	}
	wantFlow := map[string][]string{}
	for _, j := range ix.M.Journeys {
		var want []string
		for _, st := range j.Stages {
			for _, f := range st.Flows {
				want = append(want, "Includes "+f.Key()+" "+j.ID+"/"+st.ID)
				wantFlow[f.ID] = append(wantFlow[f.ID], "Part of journey "+j.Ref().Key()+" "+j.ID+"/"+st.ID)
			}
		}
		slices.Sort(want)
		if got := journeyRows(j.Ref()); strings.Join(got, "|") != strings.Join(want, "|") || len(want) == 0 {
			t.Errorf("journey %s rows = %v, want %v", j.ID, got, want)
		}
	}
	for _, f := range ix.M.Flows {
		slices.Sort(wantFlow[f.ID])
		if got := journeyRows(Ref{Type: TypeFlow, ID: f.ID}); strings.Join(got, "|") != strings.Join(wantFlow[f.ID], "|") {
			t.Errorf("flow %s rows = %v, want %v", f.ID, got, wantFlow[f.ID])
		}
	}
	if len(ix.M.Journeys) < 2 || len(wantFlow) < 2 {
		t.Fatalf("the fixture needs two journeys and two staged flows: %d, %d", len(ix.M.Journeys), len(wantFlow))
	}
}
