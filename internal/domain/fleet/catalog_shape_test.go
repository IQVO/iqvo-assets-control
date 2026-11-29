package fleet

import (
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/domain/finding"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// oneServiceCatalog is the fixture catalog in the ecosystem's newer shape (ADR 0009): ONE catalog
// service per context (`alpha`) carrying both specifications, its REST operations filed under it
// with their `<ctx>-api-<operationId>` ids, and no `alpha-api` folder.
func oneServiceCatalog() []landscape.CatalogEntry {
	var out []landscape.CatalogEntry
	for _, e := range catalogEntries() {
		if e.ServiceID == "alpha-api" {
			e.ServiceID = "alpha"
			e.Path = strings.Replace(e.Path, "services/alpha-api/", "services/alpha/", 1)
		}
		if id := str(e.Front["id"]); e.Kind == landscape.EntryService && id == "alpha-api" {
			continue
		}
		if id := str(e.Front["id"]); e.Kind == landscape.EntryService && id == "alpha" && e.Versioned == "" {
			f := landscape.Doc{}
			for k, v := range e.Front {
				f[k] = v
			}
			f["specifications"] = []any{landscape.Doc{"type": "asyncapi", "path": "asyncapi.yaml"}, landscape.Doc{"type": "openapi", "path": "openapi.yaml"}}
			f["receives"] = []any{landscape.Doc{"id": "alpha-ItemCreated"}, "alpha-api-listItems", landscape.Doc{"id": "alpha-api-purgeItems"}}
			e.Front = f
		}
		out = append(out, e)
	}
	return out
}

func TestTheOneServicePerContextCatalogShapeFoldsTheSame(t *testing.T) {
	in := fixtureInputs()
	in.Ecosystem.Entries = oneServiceCatalog()
	l := landscape.Build(in)
	l.Findings = finding.Evaluate(&l)
	m := Build(&l, in)
	ix := NewIndex(&m)
	alpha, _ := ix.Service("alpha")
	same(t, "interfaces", interfaceIDs(alpha), []string{"alpha:events", "alpha-api:rest"})
	specs := []string{}
	for _, s := range alpha.Interfaces[1].Specifications {
		specs = append(specs, s.Type+" "+s.Path)
	}
	same(t, "the catalog's openapi file is the REST interface's", specs, []string{"openapi domains/wms/services/alpha/openapi.yaml",
		"openapi specs/alpha/openapi.yaml"})
	same(t, "events specifications", len(alpha.Interfaces[0].Specifications), 2)
	purge, _ := ix.Message("alpha-api-purgeItems")
	if purge.Interface != "alpha-api" || purge.Kind != TypeCommand {
		t.Fatalf("a catalog-only REST operation belongs to the REST interface: %+v", purge)
	}
	found := map[string]string{}
	for _, r := range m.Relationships {
		if r.Type == RelReceives && r.To.ID == "alpha" && strings.HasPrefix(r.From.ID, "alpha-api-") {
			found[r.From.ID] = r.Via + " " + r.Technology + " " + strings.Join(r.Provenance, "+")
		}
	}
	same(t, "REST receives", found["alpha-api-listItems"], "alpha-api rest catalog+derived")
	same(t, "catalog-only REST receive", found["alpha-api-purgeItems"], "alpha-api rest catalog")
}
