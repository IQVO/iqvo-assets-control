package finding

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

func app(id, domain, level string) landscape.Application {
	return landscape.Application{ID: id, DomainID: domain, Standard: landscape.Standard{Level: level}}
}

func base() *landscape.Landscape {
	return &landscape.Landscape{
		Domains: []landscape.Domain{{ID: "wms", TypeOrg: "warehouse"}, {ID: "rn", TypeOrg: "retailnetwork"}, {ID: "ox"}},
		Applications: []landscape.Application{app("alpha", "wms", landscape.LevelCatalog), app("beta", "wms", landscape.LevelBundle),
			app("gamma", "rn", landscape.LevelCatalog), app("process-path-management", "wms", landscape.LevelCatalog),
			app("console", "ox", landscape.LevelCatalog)},
	}
}

func codes(fs []landscape.Finding, code string) []landscape.Finding {
	var out []landscape.Finding
	for _, f := range fs {
		if f.Code == code {
			out = append(out, f)
		}
	}
	return out
}

func TestOrphans(t *testing.T) {
	l := base()
	l.EventTypes = []landscape.EventType{
		{Type: "t.orphan", ProducerID: "alpha", Channel: "warehouse.alpha.events", Channels: []string{"warehouse.alpha.events"}},
		{Type: "t.reasoned", ProducerID: "alpha", Channel: "warehouse.alpha.events", Channels: []string{"warehouse.alpha.analytics", "warehouse.alpha.events"}, NoConsumerReason: "audit"},
		{Type: "t.consumed", ProducerID: "alpha", Channels: []string{"warehouse.alpha.events"}, ConsumerIDs: []string{"beta"}},
		{Type: "t.analytics", ProducerID: "alpha", Channels: []string{"warehouse.alpha.analytics"}},
	}
	fs := Evaluate(l)
	o := codes(fs, OrphanEvent)
	if len(o) != 1 || o[0].SubjectID != "t.orphan" || o[0].SubjectType != SubjectEvent || o[0].ApplicationID != "alpha" || o[0].Severity != Warning ||
		o[0].Message != "t.orphan is published by alpha on warehouse.alpha.events and no application consumes it" {
		t.Fatalf("orphans = %+v", o)
	}
	r := codes(fs, OrphanEventReasoned)
	if len(r) != 1 || r[0].SubjectID != "t.reasoned" || r[0].Severity != Info || !strings.HasSuffix(r[0].Message, "; reason: audit") {
		t.Fatalf("reasoned = %+v", r)
	}
}

func TestDangling(t *testing.T) {
	l := base()
	ev := landscape.Evidence{Repository: "IQVO/ecosystem", Path: "specs/beta/asyncapi.yaml"}
	l.EventTypes = []landscape.EventType{{Type: "t.known", ProducerID: "alpha"}}
	l.Declarations = []landscape.Declaration{
		{ApplicationID: "beta", Channel: "warehouse.alpha.events", Owner: "alpha", EventTypes: []string{"t.known", "t.gone"}, Evidence: ev},
		{ApplicationID: "beta", Channel: "warehouse.nobody.events", EventTypes: []string{"t.gone"}, Evidence: ev},
		{ApplicationID: "console", Channel: "warehouse.nobody.events", EventTypes: []string{"t.lost"}, Evidence: ev},
	}
	d := codes(Evaluate(l), DanglingSubscription)
	if len(d) != 2 {
		t.Fatalf("dangling = %+v (the same type declared twice by one application is one finding)", d)
	}
	if d[0].SubjectID != "t.gone" || d[0].ApplicationID != "beta" || len(d[0].Evidence) != 2 ||
		d[0].Message != "beta declares t.gone on warehouse.alpha.events (owned by alpha), but no application publishes that type" {
		t.Fatalf("dangling[0] = %+v", d[0])
	}
	if !strings.Contains(d[1].Message, "(owned by no application)") || d[1].Severity != Warning {
		t.Fatalf("dangling[1] = %+v", d[1])
	}
}

func TestCrossOrg(t *testing.T) {
	l := base()
	l.Declarations = []landscape.Declaration{
		{ApplicationID: "gamma", Channel: "warehouse.alpha.events"},
		{ApplicationID: "alpha", Channel: "retailnetwork.gamma.events"},
		{ApplicationID: "beta", Channel: "warehouse.alpha.events"},
		{ApplicationID: "gamma", Channel: "retailnetwork.x.events"},
		{ApplicationID: "console", Channel: "warehouse.alpha.events"},
		{ApplicationID: "ghost", Channel: "warehouse.alpha.events"},
		{ApplicationID: "gamma", Channel: "legacy.topic"},
	}
	c := codes(Evaluate(l), CrossOrgEvent)
	got := map[string]string{}
	for _, f := range c {
		got[f.ApplicationID] = f.SubjectID
		if f.Severity != Error || f.SubjectType != SubjectChannel {
			t.Fatalf("finding = %+v", f)
		}
	}
	if !reflect.DeepEqual(got, map[string]string{"gamma": "warehouse.alpha.events", "alpha": "retailnetwork.gamma.events"}) {
		t.Fatalf("cross-org = %v", got)
	}
	if !strings.Contains(c[0].Message, "organisation) consumes") {
		t.Fatalf("message = %q", c[0].Message)
	}
}

func TestMissingBundle(t *testing.T) {
	m := codes(Evaluate(base()), MissingBundle)
	var ids []string
	for _, f := range m {
		ids = append(ids, f.SubjectID)
		if f.Severity != Info || f.SubjectType != SubjectApplication || f.ApplicationID != f.SubjectID {
			t.Fatalf("finding = %+v", f)
		}
	}
	sort.Strings(ids)
	if !reflect.DeepEqual(ids, []string{"alpha", "console", "gamma", "process-path-management"}) {
		t.Fatalf("missing bundle = %v", ids)
	}
}

func rel(id, prov, tech, kind, from, to, asset, op string) landscape.Relation {
	return landscape.Relation{ID: id, Provenance: prov, Technology: tech, Kind: kind, From: from, To: to,
		Operation: landscape.OperationRef{AssetID: asset, OperationID: op}, Evidence: []landscape.Evidence{{Repository: "r", Path: "p"}}}
}

func TestUndeclaredDependency(t *testing.T) {
	l := base()
	l.Relations = []landscape.Relation{
		rel("r1", landscape.ProvenancePinned, landscape.TechREST, landscape.RelationInteraction, "beta", "alpha", "alpha/openapi", ""),
		rel("r2", landscape.ProvenancePinned, landscape.TechREST, landscape.RelationInteraction, "beta", "gamma", "gamma/openapi", ""),
		rel("r3", landscape.ProvenanceDeclared, landscape.TechREST, landscape.RelationInteraction, "beta", "gamma", "gamma/openapi", "x"),
		rel("r4", landscape.ProvenancePinned, landscape.TechREST, landscape.RelationInteraction, "alpha", "gamma", "gamma/openapi", ""),
		rel("r5", landscape.ProvenancePinned, landscape.TechEvent, landscape.RelationSubscription, "alpha", "beta", "alpha/asyncapi", ""),
		rel("r6", landscape.ProvenanceDeclared, landscape.TechMCP, landscape.RelationInteraction, "beta", "alpha", "alpha/mcp", ""),
	}
	u := codes(Evaluate(l), UndeclaredDependency)
	if len(u) != 1 || u[0].SubjectID != "r1" || u[0].ApplicationID != "beta" || u[0].SubjectType != SubjectRelation ||
		u[0].Message != "beta pins alpha/openapi but its bundle declares no rest interaction with alpha" || len(u[0].Evidence) != 1 {
		t.Fatalf("undeclared = %+v (only callers WITH a bundle, only rest)", u)
	}
}

func TestUnresolvedInteraction(t *testing.T) {
	l := base()
	l.Applications[0].Assets = []landscape.Asset{{ID: "alpha/openapi", Operations: []landscape.Operation{{ID: "getX"}}}, {ID: "alpha/asyncapi"}}
	l.Relations = []landscape.Relation{
		rel("ok", landscape.ProvenanceDeclared, landscape.TechREST, landscape.RelationInteraction, "beta", "alpha", "alpha/openapi", "getX"),
		rel("no-asset", landscape.ProvenanceDeclared, landscape.TechMCP, landscape.RelationInteraction, "beta", "alpha", "alpha/mcp", "t"),
		rel("no-op", landscape.ProvenanceDeclared, landscape.TechREST, landscape.RelationInteraction, "beta", "alpha", "alpha/openapi", "nope"),
		rel("whole", landscape.ProvenanceDeclared, landscape.TechREST, landscape.RelationInteraction, "beta", "alpha", "alpha/openapi", ""),
		rel("no-ops-listed", landscape.ProvenanceDeclared, landscape.TechEvent, landscape.RelationSubscription, "alpha", "beta", "alpha/asyncapi", "x"),
		rel("sub-missing", landscape.ProvenanceDeclared, landscape.TechEvent, landscape.RelationSubscription, "zeta", "beta", "zeta/asyncapi", "x"),
		rel("pinned", landscape.ProvenancePinned, landscape.TechREST, landscape.RelationInteraction, "beta", "zeta", "zeta/openapi", ""),
	}
	got := map[string]string{}
	for _, f := range codes(Evaluate(l), UnresolvedInteract) {
		got[f.SubjectID] = f.ApplicationID + ": " + f.Message
		if f.Severity != Warning || f.SubjectType != SubjectRelation || len(f.Evidence) != 1 {
			t.Fatalf("finding = %+v", f)
		}
	}
	want := map[string]string{
		"no-asset":    "beta: declared interaction of beta: asset alpha/mcp is not in the landscape",
		"no-op":       "beta: declared interaction of beta: operation nope is not an operation of alpha/openapi",
		"sub-missing": "beta: declared subscription of beta: asset zeta/asyncapi is not in the landscape",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unresolved = %v", got)
	}
}

func TestForbiddenSiblingCall(t *testing.T) {
	l := base()
	l.Relations = []landscape.Relation{
		rel("r1", landscape.ProvenancePinned, landscape.TechREST, landscape.RelationInteraction, "process-path-management", "alpha", "alpha/openapi", ""),
		rel("r2", landscape.ProvenancePinned, landscape.TechEvent, landscape.RelationSubscription, "process-path-management", "alpha", "x", ""),
		rel("r3", landscape.ProvenanceDeclared, landscape.TechMCP, landscape.RelationInteraction, "process-path-management", "process-path-management", "x", ""),
		rel("r4", landscape.ProvenancePinned, landscape.TechREST, landscape.RelationInteraction, "beta", "alpha", "alpha/openapi", ""),
		rel("r5", landscape.ProvenanceDeclared, landscape.TechA2A, landscape.RelationInteraction, "labor-performance", "alpha", "alpha/a2a", ""),
	}
	f := codes(Evaluate(l), ForbiddenSiblingCall)
	if len(f) != 2 || f[0].Severity != Error {
		t.Fatalf("forbidden = %+v", f)
	}
	got := map[string]string{}
	for _, x := range f {
		got[x.SubjectID] = x.Message
	}
	if got["r1"] != "process-path-management makes a rest call to alpha, but its hard rules forbid sibling calls (standard C-5)" || got["r5"] == "" {
		t.Fatalf("forbidden = %v", got)
	}
}

func TestEvaluateOrderAndIDs(t *testing.T) {
	l := base()
	l.EventTypes = []landscape.EventType{{Type: "t.o", ProducerID: "alpha", Channels: []string{"x.events"}}}
	l.Declarations = []landscape.Declaration{{ApplicationID: "gamma", Channel: "warehouse.alpha.events"}}
	fs := Evaluate(l)
	var sev []string
	for _, f := range fs {
		sev = append(sev, f.Severity)
		if !strings.HasPrefix(f.ID, "fnd-") || len(f.ID) != 20 || f.Evidence == nil {
			t.Fatalf("finding = %+v", f)
		}
	}
	if sev[0] != Error || sev[1] != Warning || sev[len(sev)-1] != Info {
		t.Fatalf("severity order = %v", sev)
	}
	again := Evaluate(l)
	if !reflect.DeepEqual(fs, again) {
		t.Fatal("evaluation is deterministic")
	}
	a := landscape.Finding{Code: "C", SubjectType: "s", SubjectID: "x", ApplicationID: "a"}
	b := a
	b.ApplicationID = "b"
	if id(a) == id(b) || id(a) != id(landscape.Finding{Code: "C", SubjectType: "s", SubjectID: "x", ApplicationID: "a"}) {
		t.Fatal("ids are stable and subject-sensitive")
	}
	info := codes(fs, MissingBundle)
	for i := 1; i < len(info); i++ {
		if info[i-1].SubjectID > info[i].SubjectID {
			t.Fatalf("same code sorted by subject: %v", info)
		}
	}
	if len(Rules) != 8 {
		t.Fatalf("rules = %d", len(Rules))
	}
}
