package github_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/github"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/fakegithub"
)

var ctx = context.Background()

func client(fake *fakegithub.Server, token string) *github.Client {
	return github.New(github.Config{APIBaseURL: fake.URL, RawBaseURL: fake.RawURL(), Token: token, Org: "IQVO"})
}

func TestEvaluateCatalogReadsTheRealCatalog(t *testing.T) {
	fake := fakegithub.New(fakegithub.Dir())
	defer fake.Close()
	eco, err := client(fake, "").FetchEcosystem(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := []any{eco.Repository, eco.Ref, eco.Commit, len(eco.Catalog.Contexts)}
	if want := []any{"IQVO/ecosystem", "develop", fakegithub.Commit("IQVO/ecosystem"), 42}; !reflect.DeepEqual(got, want) {
		t.Fatalf("provenance and contexts = %v, want %v", got, want)
	}
	var domains []string
	for _, d := range eco.Catalog.Domains {
		domains = append(domains, d.ID)
	}
	if !reflect.DeepEqual(domains, []string{"retail-network", "storefront", "wcs", "wes", "wms"}) {
		t.Fatalf("domains = %v", domains)
	}
	// The WCS is its own domain while its contexts keep the `wes` CloudEvents segment (the domain is not the
	// wire label).
	if mfc := contextByID(eco.Catalog.Contexts, "material-flow-control"); mfc.Subdomain != "wcs" || mfc.CESegment != "wes" {
		t.Fatalf("material-flow-control = %+v", mfc)
	}
	pm := contextByID(eco.Catalog.Contexts, "product-master")
	if pm.Subdomain != "wms" || pm.Classification != "Supporting" || len(pm.Topics) != 2 || pm.Purpose == "" {
		t.Fatalf("product-master = %+v", pm)
	}
	if len(eco.AsyncAPI) != 7 || len(eco.OpenAPI["product-master"]) != 1 || eco.AsyncAPI["pricing"].Doc["asyncapi"] != "3.0.0" ||
		eco.AsyncAPI["facility-layout"].Path != "specs/facility-layout/asyncapi.yaml" {
		t.Fatalf("specs = %d asyncapi, %v", len(eco.AsyncAPI), eco.OpenAPI)
	}
}

// TestTheEcosystemKeepsTheServiceSpecificationBytes: the documents next to a catalog service's
// current version are kept byte for byte (ADR 0008).
func TestTheEcosystemKeepsTheServiceSpecificationBytes(t *testing.T) {
	fake := fakegithub.New(fakegithub.Dir())
	defer fake.Close()
	eco, err := client(fake, "").FetchEcosystem(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var specs []string
	for _, s := range eco.ServiceSpecs {
		specs = append(specs, s.ServiceID+" "+s.Path)
		if len(s.Raw) < 1000 {
			t.Fatalf("%s holds %d bytes", s.Path, len(s.Raw))
		}
	}
	if !reflect.DeepEqual(specs, []string{"product-master-api domains/wms/services/product-master-api/openapi.yaml",
		"product-master domains/wms/services/product-master/asyncapi.yaml"}) {
		t.Fatalf("service specs = %v", specs)
	}
}

func contextByID(cs []landscape.CatalogContext, id string) landscape.CatalogContext {
	for _, c := range cs {
		if c.ID == id {
			return c
		}
	}
	return landscape.CatalogContext{}
}

func TestEvaluateCatalogErrors(t *testing.T) {
	cases := map[string]string{
		"syntax":      "export const CONTEXTS = {",
		"no contexts": "export const SUBDOMAINS = {}; export const CONTEXTS = {};",
		"undefined":   "export const SUBDOMAINS = {};",
		"bad shape":   "export const SUBDOMAINS = 1; export const CONTEXTS = {a: {topics: 'x'}};",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := github.EvaluateCatalog([]byte(src)); err == nil {
				t.Fatal("accepted")
			}
		})
	}
	if _, err := github.EvaluateCatalog([]byte("export const SUBDOMAINS = {};\nexport const CONTEXTS = {a: {subdomain: 'wms', topics: ['t']}};\nwhile (true) {}\n")); err == nil ||
		!strings.Contains(err.Error(), "timed out") {
		t.Fatalf("an endless module is interrupted: %v", err)
	}
}

func TestFetchRepositoriesFindsBundlesAndPins(t *testing.T) {
	fake := fakegithub.New(fakegithub.Dir())
	defer fake.Close()
	c := client(fake, "secret")
	bundles, pins, err := c.FetchRepositories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(bundles) != 1 {
		t.Fatalf("bundles = %d", len(bundles))
	}
	b := bundles[0]
	if b.Application != "warehouse-planning" || b.Version != "2.0.5" || b.Path != "system/2.0.5" || b.Repository != "IQVO/warehouse-planning" ||
		b.Commit != fakegithub.Commit("IQVO/warehouse-planning") || b.Ref != "develop" || b.Pushed {
		t.Fatalf("bundle = %+v", b)
	}
	var missing []string
	for _, f := range []string{"application.yaml", "system-assets.yaml", "interactions.yaml", "openapi/openapi.yaml", "asyncapi/asyncapi.yaml",
		"mcp/primitives.json", "mcp/server-card.json", "a2a/agent-card.json"} {
		if b.Files[f] == nil {
			missing = append(missing, f)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("bundle files missing: %v", missing)
	}
	checkPins(t, pins)
	// a second scan resolves every commit with If-None-Match: the fake answers 304
	before := fake.Hits("/repos/")
	if _, _, err := c.FetchRepositories(ctx); err != nil {
		t.Fatal(err)
	}
	if fake.Hits("/repos/") != 2*before {
		t.Fatalf("hits = %d then %d", before, fake.Hits("/repos/"))
	}
}

func checkPins(t *testing.T, pins []landscape.PinSet) {
	t.Helper()
	got := map[string]int{}
	for _, p := range pins {
		got[p.Application] = len(p.Pins)
		if p.Commit != fakegithub.Commit(p.Repository) || p.Ref != "develop" {
			t.Fatalf("pin set = %+v", p)
		}
	}
	if !reflect.DeepEqual(got, map[string]int{"slotting-optimization": 5, "product-discovery": 3}) {
		t.Fatalf("pins = %v", got)
	}
}

func TestABundleKeepsEveryFileAndItsSHA256SUMS(t *testing.T) {
	fake := fakegithub.New(fakegithub.Dir())
	defer fake.Close()
	bundles, _, err := client(fake, "").FetchRepositories(ctx)
	if err != nil || len(bundles) != 1 {
		t.Fatalf("bundles = %d %v", len(bundles), err)
	}
	b := bundles[0]
	if len(b.Raw) != 9 || !strings.Contains(string(b.Raw["SHA256SUMS"]), "  openapi/openapi.yaml") || len(b.Raw["openapi/openapi.yaml"]) == 0 {
		t.Fatalf("the bundle keeps every file's bytes and its SHA256SUMS: %d files", len(b.Raw))
	}
}

func TestRateLimitIsReported(t *testing.T) {
	fake := fakegithub.New(fakegithub.Dir())
	defer fake.Close()
	fake.RateLimited = true
	c := client(fake, "")
	if _, err := c.FetchEcosystem(ctx); !errors.Is(err, github.ErrRateLimited) {
		t.Fatalf("ecosystem err = %v", err)
	}
	if _, _, err := c.FetchRepositories(ctx); !errors.Is(err, github.ErrRateLimited) {
		t.Fatalf("repositories err = %v", err)
	}
}

func TestUnexpectedAnswers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/orgs/"):
			_, _ = w.Write([]byte(`[{"name":"empty","default_branch":"main"},{"name":"broken"},{"name":"gone","archived":true}]`))
		case strings.Contains(r.URL.Path, "/empty/commits/"):
			http.Error(w, "empty repository", http.StatusConflict)
		case strings.Contains(r.URL.Path, "/broken/commits/"):
			http.Error(w, "boom", http.StatusInternalServerError)
		case strings.Contains(r.URL.Path, "/ecosystem/commits/"):
			_, _ = w.Write([]byte("abc"))
		default:
			http.Error(w, "x", http.StatusTeapot)
		}
	}))
	defer srv.Close()
	c := github.New(github.Config{APIBaseURL: srv.URL + "/", RawBaseURL: srv.URL})
	if _, err := c.FetchEcosystem(ctx); err == nil || !strings.Contains(err.Error(), "not a commit") {
		t.Fatalf("short sha = %v", err)
	}
	_, _, err := c.FetchRepositories(ctx)
	if err == nil || !strings.Contains(err.Error(), "resolve IQVO/broken") || strings.Contains(err.Error(), "empty") {
		t.Fatalf("an empty repository is skipped, a broken one reported: %v", err)
	}
}

func TestBrokenTarball(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/commits/") {
			_, _ = w.Write([]byte("0123456789abcdef"))
			return
		}
		if strings.Contains(r.URL.Path, "/tarball/") && r.URL.Query().Get("fail") == "" {
			http.Error(w, "x", http.StatusBadGateway)
		}
	}))
	defer srv.Close()
	c := github.New(github.Config{APIBaseURL: srv.URL})
	if _, err := c.FetchEcosystem(ctx); err == nil || !strings.Contains(err.Error(), "unexpected status 502") {
		t.Fatalf("err = %v", err)
	}
}

func TestReadEcosystem(t *testing.T) {
	tarball := func(files map[string]string) *bytes.Reader {
		dir := t.TempDir()
		for name, body := range files {
			writeFile(t, dir, name, body)
		}
		b, err := fakegithub.Tarball(dir, "IQVO-ecosystem-abc")
		if err != nil {
			t.Fatal(err)
		}
		return bytes.NewReader(b)
	}
	catalog := "export const SUBDOMAINS = {wms: {name: 'WMS'}};\nexport const CONTEXTS = {a: {subdomain: 'wms', topics: ['t']}};\n"
	if _, err := github.ReadEcosystem(tarball(map[string]string{"README.md": "x"}), "r", "d", "c"); !errors.Is(err, github.ErrNoCatalog) {
		t.Fatalf("no catalog = %v", err)
	}
	if _, err := github.ReadEcosystem(bytes.NewReader([]byte("not gzip")), "r", "d", "c"); err == nil {
		t.Fatal("not a tarball accepted")
	}
	if _, err := github.ReadEcosystem(tarball(map[string]string{"catalog.contexts.mjs": catalog, "specs/a/asyncapi.yaml": "a: [b"}), "r", "d", "c"); err == nil {
		t.Fatal("a broken spec is reported")
	}
	if _, err := github.ReadEcosystem(tarball(map[string]string{"catalog.contexts.mjs": catalog, "specs/no-consumer-reasons.yaml": "a: [b"}), "r", "d", "c"); err == nil {
		t.Fatal("a broken allowlist is reported")
	}
	eco, err := github.ReadEcosystem(tarball(map[string]string{"catalog.contexts.mjs": catalog,
		"specs/no-consumer-reasons.yaml": "# comment\ncom.warehouse.wms.a.b.C: ' why '\ncom.warehouse.wms.a.b.D: ''\n",
		"specs/a/openapi.yaml":           "openapi: 3.0.3", "specs/a/openapi-reports.yaml": "openapi: 3.0.3", "specs/a/notes.md": "x",
		"specs/b/asyncapi.yml": "asyncapi: 2.6.0"}), "r", "d", "c")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(eco.NoConsumerReasons, map[string]string{"com.warehouse.wms.a.b.C": "why"}) || len(eco.AsyncAPI) != 1 ||
		eco.OpenAPI["a"][0].Path != "specs/a/openapi-reports.yaml" || eco.OpenAPI["a"][1].Path != "specs/a/openapi.yaml" {
		t.Fatalf("eco = %+v", eco)
	}
	empty, err := github.ReadEcosystem(tarball(map[string]string{"catalog.contexts.mjs": catalog, "specs/no-consumer-reasons.yaml": "# only comments\n\n"}), "r", "d", "c")
	if err != nil || len(empty.NoConsumerReasons) != 0 {
		t.Fatalf("a comments-only allowlist = %v %v", empty.NoConsumerReasons, err)
	}
}

func TestDecoder(t *testing.T) {
	d := github.Decoder{}
	doc, err := d.Decode("x.json", []byte(`{"a": 1, "b": 1.5, "c": [{"d": 2}]}`))
	if err != nil || doc["a"] != int64(1) || doc["b"] != 1.5 || doc["c"].([]any)[0].(map[string]any)["d"] != int64(2) {
		t.Fatalf("json = %#v %v", doc, err)
	}
	doc, err = d.Decode("x.yaml", []byte("responses:\n  200: {description: ok}\nlist: [{k: v}]\n"))
	if err != nil || doc["responses"].(map[string]any)["200"] == nil || doc["list"].([]any)[0].(map[string]any)["k"] != "v" {
		t.Fatalf("yaml = %#v %v", doc, err)
	}
	for name, body := range map[string]string{"a.json": "{", "a.yaml": "a: [", "b.yaml": "- 1", "c.json": "[1]"} {
		if _, err := d.Decode(name, []byte(body)); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}

func writeFile(t *testing.T, dir, name, body string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}
