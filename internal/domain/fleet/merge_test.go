package fleet

import (
	"slices"
	"testing"
)

// ADR 0009: one service per system, its former per-interface services as interfaces.

func interfaceIDs(s *Service) []string {
	out := []string{}
	for _, i := range s.Interfaces {
		out = append(out, i.ID+":"+i.Kind)
	}
	return out
}

func TestEverySystemHasOneServiceNamedAfterIt(t *testing.T) {
	m := fixture()
	ids := []string{}
	for _, s := range m.Services {
		ids = append(ids, s.ID+":"+s.Kind)
	}
	same(t, "services", ids, []string{"alpha:context", "beta:context", "console:web", "gamma:context",
		"wes-work-planning:context"})
	ix := NewIndex(&m)
	alpha, _ := ix.Service("alpha")
	same(t, "alpha interfaces", interfaceIDs(alpha), []string{"alpha:events", "alpha-api:rest"})
	beta, _ := ix.Service("beta")
	same(t, "beta interfaces", interfaceIDs(beta), []string{"beta:events", "beta-api:rest", "beta-mcp:mcp", "beta-a2a:a2a"})
	console, _ := ix.Service("console")
	same(t, "console interfaces", interfaceIDs(console), []string{"console:web"})
	if alpha.Name != "Alpha" || alpha.Exposure != "" || alpha.CatalogURL != "/catalog/docs/services/alpha/1.2.0" {
		t.Fatalf("alpha = %q exposure %q catalog %q", alpha.Name, alpha.Exposure, alpha.CatalogURL)
	}
	api := alpha.Interfaces[1]
	if api.Exposure != "kong" || api.CatalogURL != "/catalog/docs/services/alpha-api/0.3.0" || api.Name != "Alpha API" ||
		len(api.Specifications) != 2 || api.Specifications[0].Type != "openapi" {
		t.Fatalf("alpha-api interface = %+v", api)
	}
	same(t, "alpha-api provenance", api.Provenance, []string{ProvenanceCatalog})
	same(t, "beta-mcp provenance", beta.Interfaces[2].Provenance, []string{ProvenanceDeclared})
	if len(alpha.Specifications) != 4 {
		t.Fatalf("alpha keeps every specification of its interfaces: %+v", alpha.Specifications)
	}
}

func TestNoRelationshipNamesAnInterfaceAsAService(t *testing.T) {
	m := fixture()
	services := map[string]bool{}
	for _, s := range m.Services {
		services[s.ID] = true
	}
	ids := map[string]bool{}
	for _, r := range m.Relationships {
		for _, end := range []Ref{r.From, r.To} {
			if end.Type == TypeService && !services[end.ID] {
				t.Fatalf("%s %s names service %s", r.ID, r.Type, end.ID)
			}
		}
		if ids[r.ID] {
			t.Fatalf("duplicate relationship id %s", r.ID)
		}
		ids[r.ID] = true
	}
}

func TestMessagesKeepTheInterfaceThatCarriesThem(t *testing.T) {
	m := fixture()
	ix := NewIndex(&m)
	q, _ := ix.Message("alpha-api-listItems")
	if q.Service.ID != "alpha" || q.Interface != "alpha-api" {
		t.Fatalf("listItems service %s interface %s", q.Service.ID, q.Interface)
	}
	e, _ := ix.Message(tCreated)
	if e.Service.ID != "alpha" || e.Interface != "alpha" {
		t.Fatalf("ItemCreated service %s interface %s", e.Service.ID, e.Interface)
	}
	vias := map[string]string{}
	for _, r := range m.Relationships {
		vias[r.Type+" "+r.From.ID+">"+r.To.ID] = r.Via + "/" + r.Technology
	}
	same(t, "via", []string{vias["receives alpha-api-listItems>alpha"], vias["sends alpha>"+tCreated],
		vias["sends beta>alpha-api-createItem"]}, []string{"alpha-api/rest", "alpha/event", "/rest"})
	alpha, _ := ix.Service("alpha")
	if !slices.ContainsFunc(alpha.Receives, func(p MessagePointer) bool { return p.Message.ID == "alpha-api-listItems" && p.Via == "alpha-api" }) {
		t.Fatalf("alpha receives listItems via alpha-api: %+v", alpha.Receives)
	}
}

func TestAnEventRelationshipKeepsItsID(t *testing.T) {
	m := fixture()
	want := stableID("rsh-", RelSends+"|service:alpha|event:"+tCreated)
	if !slices.ContainsFunc(m.Relationships, func(r Relationship) bool { return r.ID == want }) {
		t.Fatalf("the events relationship lost its id %s", want)
	}
}

func TestAnInterfaceIDResolvesToItsService(t *testing.T) {
	m := fixture()
	ix := NewIndex(&m)
	if id, ok := ix.ServiceOfInterface("alpha-api"); !ok || id != "alpha" {
		t.Fatalf("alpha-api -> %q %v", id, ok)
	}
	if _, ok := ix.ServiceOfInterface("alpha"); ok {
		t.Fatal("a service id is not an alias")
	}
	if _, ok := ix.ServiceOfInterface("nope"); ok {
		t.Fatal("unknown id")
	}
	if r, ok := ix.Resolve(TypeService, "beta-mcp"); !ok || r.ID != "beta" {
		t.Fatalf("resolve service:beta-mcp = %+v %v", r, ok)
	}
	sys, _ := ix.System("alpha")
	same(t, "alpha services", sys.Services, []Ref{{Type: TypeService, ID: "alpha", Version: "1.2.0", Name: "Alpha"}})
}
