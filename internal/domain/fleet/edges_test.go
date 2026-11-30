package fleet

import (
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/domain/finding"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// edgeModel is the fixture plus two agents (one answering requests, one a worker that pins
// alpha's REST API), a catalog service no application backs, and an unnamed one.
func edgeModel() Model {
	in := fixtureInputs()
	in.Registry.Applications = append(in.Registry.Applications,
		landscape.RegisteredApplication{ID: "agent-a", Kind: landscape.KindAgent, DomainID: "wms", Purpose: "answers"},
		landscape.RegisteredApplication{ID: "agent-b", Kind: landscape.KindAgent, DomainID: "wms", Purpose: "works"})
	in.Ecosystem.Entries = append(in.Ecosystem.Entries,
		entry(landscape.EntryService, "domains/wms/services/agent-a/index.mdx", "wms", "", "", landscape.Doc{"id": "agent-a",
			"receives": []any{"x"}}),
		entry(landscape.EntryService, "domains/wms/services/agent-b/index.mdx", "wms", "", "", landscape.Doc{"id": "agent-b"}),
		entry(landscape.EntryService, "domains/wms/services/lonely-api/index.mdx", "wms", "", "", landscape.Doc{"id": "lonely-api"}),
		entry(landscape.EntryService, "domains/wes/services/orphan/index.mdx", "wes", "", "", landscape.Doc{"id": "orphan", "name": "Orphan"}),
		entry(landscape.EntryEvent, "domains/wes/services/orphan/events/orphan-Thing/index.mdx", "wes", "orphan", "",
			landscape.Doc{"id": "orphan-Thing"}),
		entry(landscape.EntryEvent, "domains/wes/services/orphan/events/alpha-Unknown/index.mdx", "wes", "orphan", "",
			landscape.Doc{"id": "alpha-Unknown", "version": "1.0.0"}),
	)
	in.Pins = append(in.Pins, landscape.PinSet{Application: "agent-b", Repository: "IQVO/agent-b", Commit: "ab",
		Pins: []landscape.Pin{{Local: "contracts/alpha.yaml", Repo: "IQVO/alpha", Path: "apis/openapi.yaml"}}})
	l := landscape.Build(in)
	l.Findings = finding.Evaluate(&l)
	return Build(&l, in)
}

func TestEdgeCasesOfTheCatalog(t *testing.T) {
	m := edgeModel()
	ix := NewIndex(&m)
	kinds := map[string]string{}
	for _, s := range m.Services {
		kinds[s.ID] = s.Kind + "@" + s.System.ID
	}
	same(t, "agent services", []string{kinds["agent-a"], kinds["agent-b"], kinds["lonely-api"], kinds["orphan"], kinds["console"]},
		[]string{"api@agent-a", "worker@agent-b", "api@lonely-api", "events@orphan", "web@console"})
	orphan, ok := ix.System("orphan")
	if !ok || orphan.Scope != ScopeInternal || orphan.Domain.ID != "wes" {
		t.Fatalf("a catalogued service without an application is an internal system of its domain: %+v", orphan)
	}
	thing, _ := ix.Message("orphan-Thing")
	same(t, "catalog-only event", []string{thing.Kind, thing.System.ID, thing.Service.ID, thing.Name}, []string{TypeEvent, "orphan", "orphan", "orphan-Thing"})
	unknown, _ := ix.Message("alpha-Unknown")
	same(t, "a consumer's copy of a foreign event belongs to its producer", []string{unknown.System.ID, unknown.Service.ID},
		[]string{"alpha", "alpha"})
	agentB, _ := ix.System("agent-b")
	if len(agentB.DependsOn) != 1 || agentB.DependsOn[0].System.ID != "alpha" || agentB.DependsOn[0].Provenance[0] != ProvenancePinned {
		t.Fatalf("a pin is a dependency of the pinner on the producer: %+v", agentB.DependsOn)
	}
}

func TestCallerServiceFallsBackToAWorker(t *testing.T) {
	b := &builder{systems: map[string]*System{"s": {ID: "s", Name: "S", Domain: Ref{Type: TypeDomain, ID: "d"}}},
		services: map[string]*Service{"z-svc": {ID: "z-svc", System: Ref{ID: "other"}}}}
	same(t, "worker", b.callerService("s").ID, "s-worker")
	b.services["b-svc"] = &Service{ID: "b-svc", System: Ref{ID: "s"}}
	b.services["a-svc"] = &Service{ID: "a-svc", System: Ref{ID: "s"}}
	delete(b.services, "s-worker")
	same(t, "smallest catalog service", b.callerService("s").ID, "a-svc")
}

func TestHelpers(t *testing.T) {
	same(t, "str", []string{str(" a "), str(nil), str(3)}, []string{"a", "", "3"})
	same(t, "strs", strs([]any{"a", landscape.Doc{"id": "b"}, landscape.Doc{"x": 1}, " "}), []string{"a", "b"})
	same(t, "strs of a non-list", len(strs("a")), 0)
	same(t, "pointers", pointers([]any{"a", landscape.Doc{"id": "b", "version": "1", "to": []any{"c"}}, 7}, "to"),
		[]pointer{{ID: "a"}, {ID: "b", Version: "1", Channels: []string{"c"}}, {ID: "7"}})
	same(t, "titleCase", titleCase("work-planning_x.y"), "Work Planning X Y")
	same(t, "catalogURL", []string{catalogURL("services", "a", ""), catalogURL("events", "b", "1.0.0")},
		[]string{"/catalog/docs/services/a", "/catalog/docs/events/b/1.0.0"})
	same(t, "methods", []string{kindOfMethod("get"), kindOfMethod("HEAD"), kindOfMethod("options"), kindOfMethod("PATCH"), kindOfMethod("")},
		[]string{TypeQuery, TypeQuery, TypeQuery, TypeCommand, TypeCommand})
	same(t, "effects", []string{kindOfEffect("read"), kindOfEffect("write"), kindOfEffect("")}, []string{TypeQuery, TypeCommand, TypeCommand})
	same(t, "serviceID", []string{serviceID("a", ServiceEvents), serviceID("a", ServiceAPI)}, []string{"a", "a-api"})
	same(t, "sortRefs nil", sortRefs(nil), []Ref{})
	same(t, "sortRefs", sortRefs([]Ref{{Type: "b", ID: "1"}, {Type: "a", ID: "2"}, {Type: "a", ID: "1"}}),
		[]Ref{{Type: "a", ID: "1"}, {Type: "a", ID: "2"}, {Type: "b", ID: "1"}})
	same(t, "addString", addString(addString([]string{"a"}, ""), "a"), []string{"a"})
	same(t, "sortPointers nil", sortPointers(nil), []MessagePointer{})
	same(t, "sortSystemRels nil", sortSystemRels(nil), []SystemRelationship{})
	same(t, "stableID", len(stableID("p-", "a")), 18)
	if stableID("p-", "a", "b") == stableID("p-", "ab") {
		t.Fatal("stableID must separate its parts")
	}
	s := &FlowStep{ID: "s", Next: []FlowNext{}}
	link(s, "t", "x")
	link(s, "t", "y")
	same(t, "link once", s.Next, []FlowNext{{StepID: "t", Label: "x"}})
}

func TestUnownedAndKindMismatchFindings(t *testing.T) {
	m := fixture()
	byCode := map[string][]string{}
	for _, f := range m.Findings {
		byCode[f.Code] = append(byCode[f.Code], f.Subject.Key())
	}
	same(t, "kind mismatch once per service", byCode[CatalogKindMismatch], []string{"service:alpha"})
	same(t, "drift per system with contracts (console has none)", byCode[CatalogDrift], []string{"system:alpha"})
	for _, k := range byCode[UnownedResource] {
		if k == "domain:wms" || k == "system:alpha" || k == "service:alpha" ||
			k == "domain:operator-experience" || k == "system:console" || k == "service:console" { // the registry declares their owner
			t.Fatalf("%s has an owner", k)
		}
	}
	if len(byCode[UnownedResource]) != 8 {
		t.Fatalf("unowned: %v", byCode[UnownedResource])
	}
	if m.Findings[0].Severity != SeverityError || m.Findings[len(m.Findings)-1].Severity != SeverityInfo {
		t.Fatal("findings are ordered by severity")
	}
}

func TestEventEndingInPrefersTheLongestNameThenTheSmallestType(t *testing.T) {
	b := &builder{systems: map[string]*System{"p": {ID: "p", Name: "P"}, "other": {ID: "other", Name: "Other"}},
		messages: map[string]*Message{}, events: map[string][]*Message{}}
	b.newMessage("t.b.Created", TypeEvent, "Created", "", "p", nil)
	b.newMessage("t.a.Created", TypeEvent, "Created", "", "p", nil)
	b.newMessage("t.c.Created", TypeEvent, "Created", "", "p", nil)
	b.newMessage("t.ItemCreated", TypeEvent, "ItemCreated", "", "p", nil)
	b.newMessage("q", TypeQuery, "BigItemCreated", "", "p", nil)
	b.newMessage("o", TypeEvent, "BigItemCreated", "", "other", nil)
	same(t, "longest", b.eventEndingIn("p", "BigItemCreated").ID, "t.ItemCreated")
	same(t, "smallest type among equals", b.eventEndingIn("p", "XCreated").ID, "t.a.Created")
	if b.eventEndingIn("p", "Removed") != nil {
		t.Fatal("no event ends in Removed")
	}
	same(t, "candidates", nameCandidates(landscape.CatalogEntry{Front: landscape.Doc{"name": "p ItemCreated (consumed) x"}}, "ItemCreatedAnalytics"),
		[]string{"ItemCreatedAnalytics", "ItemCreated", "ItemCreatedAnalytics", "ItemCreatedAnalytics", "ItemCreated"})
}
