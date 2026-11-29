package usecases_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/application/ports"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

const (
	alphaOpenAPI = "openapi: 3.0.3\ninfo:\n  title: Alpha <API>\n  version: 1.0.0\npaths:\n  /v1/items:\n    get:\n      responses:\n        200:\n          description: ok & fine\n"
	alphaReports = "openapi: 3.0.3\ninfo:\n  version: 0.1.0\n"
)

// specWorld is the world with ecosystem copies next to the alpha service.
func specWorld() *world {
	w := newWorld()
	w.fetch.eco.ServiceSpecs = []landscape.ServiceSpec{
		{ServiceID: "alpha", Path: "domains/wms/services/alpha/openapi-reports.yaml", Raw: []byte(alphaReports)},
		{ServiceID: "alpha", Path: "domains/wms/services/alpha/openapi.yaml", Raw: []byte(alphaOpenAPI)},
	}
	return w
}

func TestListSpecificationsOfASystem(t *testing.T) {
	w := specWorld()
	if _, err := w.svc.ListSpecifications(ctx, "", "alpha"); !errors.Is(err, usecases.ErrSnapshotNotFound) {
		t.Fatalf("no snapshot yet: %v", err)
	}
	id := w.imported()
	list, err := w.svc.ListSpecifications(ctx, "", "alpha")
	if err != nil || list.Snapshot.ID != id {
		t.Fatalf("list = %+v %v", list, err)
	}
	same(t, "paths", idsOf(list.Items, func(r fleet.SpecificationRef) string { return r.Path }),
		[]string{"domains/wms/services/alpha/openapi-reports.yaml", "domains/wms/services/alpha/openapi.yaml"})
	empty, err := w.svc.ListSpecifications(ctx, id, "beta")
	if err != nil || len(empty.Items) != 0 || empty.Items == nil {
		t.Fatalf("a system without documents lists none: %+v %v", empty, err)
	}
	var nf *usecases.NotFoundError
	if _, err := w.svc.ListSpecifications(ctx, "", "nope"); !errors.As(err, &nf) || nf.Resource != "system" {
		t.Fatalf("unknown system: %v", err)
	}
}

func TestGetSpecificationPicksThePrimaryDocument(t *testing.T) {
	w := specWorld()
	id := w.imported()
	doc, err := w.svc.GetSpecification(ctx, "", "alpha", usecases.SpecificationQuery{Kind: fleet.SpecOpenAPI})
	if err != nil || doc.Ref.Path != "domains/wms/services/alpha/openapi.yaml" || string(doc.Content) != alphaOpenAPI || doc.Pinned {
		t.Fatalf("primary = %+v %v", doc.Ref, err)
	}
	doc, err = w.svc.GetSpecification(ctx, id, "alpha", usecases.SpecificationQuery{Kind: fleet.SpecOpenAPI,
		Source: fleet.SourceEcosystem, Path: "domains/wms/services/alpha/openapi-reports.yaml"})
	if err != nil || string(doc.Content) != alphaReports || !doc.Pinned || doc.Snapshot.ID != id || doc.Ref.Version != "0.1.0" {
		t.Fatalf("by path, pinned = %+v %v", doc.Ref, err)
	}
}

func TestGetSpecificationOfWhatIsNotThere(t *testing.T) {
	w := specWorld()
	w.imported()
	var nf *usecases.NotFoundError
	_, err := w.svc.GetSpecification(ctx, "", "alpha", usecases.SpecificationQuery{Kind: fleet.SpecOpenAPI, Source: fleet.SourceBundle})
	if !errors.As(err, &nf) || nf.Resource != "specification" || nf.ID != "alpha/openapi?source=bundle" {
		t.Fatalf("no bundle document: %v", err)
	}
	if _, err := w.svc.GetSpecification(ctx, "", "alpha", usecases.SpecificationQuery{Kind: fleet.SpecAsyncAPI}); !errors.As(err, &nf) || nf.ID != "alpha/asyncapi" {
		t.Fatalf("no asyncapi: %v", err)
	}
	if _, err := w.svc.GetSpecification(ctx, "", "nope", usecases.SpecificationQuery{Kind: fleet.SpecOpenAPI}); !errors.As(err, &nf) || nf.Resource != "system" {
		t.Fatalf("unknown system: %v", err)
	}
}

func TestGetSpecificationRefusesUnknownKindsAndSources(t *testing.T) {
	w := specWorld()
	w.imported()
	var ip *usecases.InvalidParameterError
	for _, q := range []usecases.SpecificationQuery{{Kind: "wsdl"}, {Kind: ""}, {Kind: fleet.SpecOpenAPI, Source: "git"}} {
		_, err := w.svc.GetSpecification(ctx, "", "alpha", q)
		want := "kind"
		if q.Source != "" {
			want = "source"
		}
		if !errors.As(err, &ip) || ip.Name != want || !strings.Contains(ip.Reason, "must be one of") {
			t.Fatalf("%+v: %v", q, err)
		}
	}
}

// loadOnly is a model reader that serves no specification documents.
type loadOnly struct{ ports.ModelReader }

// noDocuments lists the references but has lost the bytes.
type noDocuments struct{ *failingStore }

func (noDocuments) ReadDocument(context.Context, string) (fleet.SpecificationDocument, bool, error) {
	return fleet.SpecificationDocument{}, false, nil
}

type brokenDocuments struct{ *failingStore }

var errDocs = errors.New("documents down")

func (brokenDocuments) ReadDocument(context.Context, string) (fleet.SpecificationDocument, bool, error) {
	return fleet.SpecificationDocument{}, false, errDocs
}

func (brokenDocuments) ListSpecifications(context.Context, string, string) ([]fleet.SpecificationRef, error) {
	return nil, nil
}

func TestSpecificationReadsNeedTheDocumentPort(t *testing.T) {
	w := specWorld()
	w.imported()
	r, _ := usecases.NewReader(w.store, loadOnly{w.store})
	if _, err := r.ListSpecifications(ctx, "", "alpha"); !errors.Is(err, usecases.ErrSpecificationsUnavailable) {
		t.Fatalf("no port: %v", err)
	}
	r, _ = usecases.NewReader(w.store, noDocuments{w.store})
	if _, err := r.GetSpecification(ctx, "", "alpha", usecases.SpecificationQuery{Kind: fleet.SpecOpenAPI}); err == nil ||
		!strings.Contains(err.Error(), "missing from the store") {
		t.Fatalf("lost bytes: %v", err)
	}
	r, _ = usecases.NewReader(w.store, brokenDocuments{w.store})
	list, err := r.ListSpecifications(ctx, "", "alpha")
	if err != nil || list.Items == nil {
		t.Fatalf("a nil list is empty: %+v %v", list, err)
	}
	if _, err := r.GetSpecification(ctx, "", "alpha", usecases.SpecificationQuery{Kind: fleet.SpecOpenAPI}); !errors.As(err, new(*usecases.NotFoundError)) {
		t.Fatalf("nothing listed is not found: %v", err)
	}
}

func TestSelectSpecificationPrefersTheBundleThenThePrimaryFile(t *testing.T) {
	refs := []fleet.SpecificationRef{
		{Kind: fleet.SpecOpenAPI, Source: fleet.SourceEcosystem, Path: "domains/x/openapi.yaml"},
		{Kind: fleet.SpecOpenAPI, Source: fleet.SourceBundle, Path: "system/1.0.0/openapi/openapi-admin.yaml"},
		{Kind: fleet.SpecOpenAPI, Source: fleet.SourceBundle, Path: "system/1.0.0/openapi/openapi.yaml"},
		{Kind: fleet.SpecA2AAgentCard, Source: fleet.SourceBundle, Path: "system/1.0.0/a2a/z.json"},
		{Kind: fleet.SpecA2AAgentCard, Source: fleet.SourceBundle, Path: "system/1.0.0/a2a/agent-card.json"},
	}
	for q, want := range map[usecases.SpecificationQuery]string{
		{Kind: fleet.SpecOpenAPI}:                                 "system/1.0.0/openapi/openapi.yaml",
		{Kind: fleet.SpecOpenAPI, Source: fleet.SourceEcosystem}:  "domains/x/openapi.yaml",
		{Kind: fleet.SpecA2AAgentCard}:                            "system/1.0.0/a2a/agent-card.json",
		{Kind: fleet.SpecOpenAPI, Path: "domains/x/openapi.yaml"}: "domains/x/openapi.yaml",
	} {
		if got, ok := usecases.SelectSpecification(refs, q); !ok || got.Path != want {
			t.Errorf("%+v = %s, want %s", q, got.Path, want)
		}
	}
	if _, ok := usecases.SelectSpecification(refs, usecases.SpecificationQuery{Kind: fleet.SpecAsyncAPI}); ok {
		t.Fatal("no asyncapi")
	}
}

func TestSpecificationJSONConvertsYAML(t *testing.T) {
	got, err := usecases.SpecificationJSON([]byte(alphaOpenAPI), "application/vnd.oai.openapi")
	want := `{"info":{"title":"Alpha <API>","version":"1.0.0"},"openapi":"3.0.3","paths":{"/v1/items":{"get":{"responses":{"200":{"description":"ok & fine"}}}}}}`
	if err != nil || string(got) != want {
		t.Fatalf("json = %s %v", got, err)
	}
	card := []byte(`{"name": "x"}`)
	if got, err := usecases.SpecificationJSON(card, "application/json"); err != nil || string(got) != string(card) {
		t.Fatalf("a JSON document is served as stored: %s %v", got, err)
	}
	if _, err := usecases.SpecificationJSON([]byte(`{"name"`), "application/json"); err == nil {
		t.Fatal("invalid JSON")
	}
	if _, err := usecases.SpecificationJSON([]byte("a: [b"), "application/yaml"); err == nil {
		t.Fatal("invalid YAML")
	}
	if got, err := usecases.SpecificationJSON([]byte("- 1\n- {2: [x]}\n"), "application/yaml"); err != nil || string(got) != `[1,{"2":["x"]}]` {
		t.Fatalf("lists and integer keys: %s %v", got, err)
	}
}
