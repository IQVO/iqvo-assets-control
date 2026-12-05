package fleet

import (
	"slices"
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/domain/finding"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

const (
	betaAsync   = "asyncapi: 2.6.0\ninfo:\n  title: Beta\n  version: '0.9.0'\n"
	betaCard    = `{"name":"beta"}`
	betaPrims   = `{"tools":[]}`
	betaAgent   = `{"skills":[]}`
	alphaAPIDoc = "# the REST API\nopenapi: 3.0.3\ninfo:\n  title: Alpha\n  contact:\n    version: nested-not-this\n  version: \"1.2.0\" # current\npaths: {}\n"
)

// specInputs gives beta's bundle the bytes of its documents and a SHA256SUMS that verifies the
// AsyncAPI, carries another digest for the server card and does not list the primitives; the
// ecosystem has copies next to alpha-api, alpha and a service no system has.
func specInputs(sums string) landscape.Inputs {
	in := fixtureInputs()
	b := &in.Bundles[0]
	b.Raw = map[string][]byte{"asyncapi/asyncapi.yaml": []byte(betaAsync), "mcp/server-card.json": []byte(betaCard),
		"mcp/primitives.json": []byte(betaPrims), "a2a/agent-card.json": []byte(betaAgent)}
	if sums != "" {
		b.Raw[landscape.BundleSumsFile] = []byte(sums)
	}
	in.Ecosystem.ServiceSpecs = []landscape.ServiceSpec{
		{ServiceID: "alpha-api", Path: "domains/wms/services/alpha-api/openapi.yaml", Raw: []byte(alphaAPIDoc)},
		{ServiceID: "alpha", Path: "domains/wms/services/alpha/asyncapi.yaml", Raw: []byte(betaAsync)},
		{ServiceID: "ghost", Path: "domains/wms/services/ghost/openapi.yaml", Raw: []byte("openapi: 3.0.3\n")},
	}
	return in
}

func buildSpecs(in landscape.Inputs) Model {
	l := landscape.Build(in)
	l.Findings = finding.Evaluate(&l)
	return Build(&l, in)
}

func sumsOf(lines ...string) string { return strings.Join(lines, "\n") + "\n" }

func TestBundleDocumentsAreStoredAndVerifiedAgainstSHA256SUMS(t *testing.T) {
	sums := sumsOf(Digest([]byte(betaAsync))+"  asyncapi/asyncapi.yaml", strings.Repeat("0", 64)+" *./mcp/server-card.json",
		Digest([]byte(betaAgent))+"  a2a/agent-card.json", "not a line")
	m := buildSpecs(specInputs(sums))
	got := map[string]string{}
	for _, r := range m.Specifications {
		got[r.Source+" "+r.Path] = r.Kind + " " + r.Integrity + " " + r.Service + "/" + r.Interface + " " + r.Version + " " + r.SpecVersion + " " + r.MediaType
	}
	same(t, "references", got, map[string]string{
		"bundle system/1.4.0/asyncapi/asyncapi.yaml":            "asyncapi verified beta/beta 0.9.0 2.6.0 application/vnd.aai.asyncapi+yaml",
		"bundle system/1.4.0/mcp/server-card.json":              "mcp-server-card mismatch beta/beta-mcp   application/json",
		"bundle system/1.4.0/mcp/primitives.json":               "mcp-primitives unlisted beta/beta-mcp   application/json",
		"bundle system/1.4.0/a2a/agent-card.json":               "a2a-agent-card verified beta/beta-a2a   application/json",
		"ecosystem domains/wms/services/alpha-api/openapi.yaml": "openapi unchecked alpha/alpha-api 1.2.0 3.0.3 application/vnd.oai.openapi",
		"ecosystem domains/wms/services/alpha/asyncapi.yaml":    "asyncapi unchecked alpha/alpha 0.9.0 2.6.0 application/vnd.aai.asyncapi+yaml",
	})
	if first := m.Specifications[0]; first.System != "alpha" || first.Source != SourceEcosystem {
		t.Fatalf("references are ordered by system, source and path: first %+v", first)
	}
	// betaAsync is stored once although two references carry it
	if len(m.Documents) != 5 {
		t.Fatalf("documents = %d, want 5 distinct digests", len(m.Documents))
	}
	for i := 1; i < len(m.Documents); i++ {
		if m.Documents[i-1].SHA256 >= m.Documents[i].SHA256 {
			t.Fatal("documents are ordered by digest")
		}
	}
	var msgs []string
	for _, f := range m.Findings {
		if f.Code == SpecificationDigestMismatch {
			msgs = append(msgs, f.Message+" | "+f.Evidence[0].Note)
			if f.Severity != SeverityError || f.System == nil || f.System.ID != "beta" || f.Evidence[0].Path != "system/1.4.0/SHA256SUMS" {
				t.Fatalf("finding %+v", f)
			}
		}
	}
	slices.Sort(msgs)
	same(t, "digest findings", msgs, []string{
		"system/1.4.0/mcp/primitives.json is not listed in SHA256SUMS: its bytes are unverified | sha256 " + Digest([]byte(betaPrims)),
		"system/1.4.0/mcp/server-card.json does not match its SHA256SUMS digest: the bundle was changed after it was sealed | sha256 " +
			Digest([]byte(betaCard)) + ", SHA256SUMS " + strings.Repeat("0", 64),
	})
}

func TestABundleWithoutSHA256SUMSIsOneFinding(t *testing.T) {
	m := buildSpecs(specInputs(""))
	n := 0
	for _, f := range m.Findings {
		if f.Code == SpecificationDigestMismatch {
			n++
			if !strings.Contains(f.Message, "beta 1.4.0 publishes no SHA256SUMS") {
				t.Fatalf("message %q", f.Message)
			}
		}
	}
	for _, r := range m.Specifications {
		if r.Source == SourceBundle && r.Integrity != IntegrityUnchecked {
			t.Fatalf("%s integrity %s, want unchecked", r.Path, r.Integrity)
		}
	}
	if n != 1 {
		t.Fatalf("findings = %d, want 1", n)
	}
}

func TestABundleOfNoSystemAndAMissingDocumentStoreNothing(t *testing.T) {
	in := specInputs("")
	in.Bundles[0].Raw = map[string][]byte{} // every document failed to read: nothing stored, nothing to verify
	in.Ecosystem.ServiceSpecs = nil
	m := buildSpecs(in)
	if len(m.Specifications) != 0 || len(m.Documents) != 0 {
		t.Fatalf("specifications %v", m.Specifications)
	}
	for _, f := range m.Findings {
		if f.Code == SpecificationDigestMismatch {
			t.Fatalf("unexpected %s", f.Message)
		}
	}
}

// TestMessagesCarryTheirSpecification: an event maps to the producer's AsyncAPI, a REST
// operation to the OpenAPI it was read from, an MCP tool to the primitives document and an A2A
// skill to the agent card; the bundle's declared document wins over the ecosystem copy, and a
// system with no stored document keeps the path the message was read from.
func TestMessagesCarryTheirSpecification(t *testing.T) {
	m := buildSpecs(specInputs(""))
	ix := NewIndex(&m)
	specs := map[string]MessageSpec{}
	for _, id := range []string{tCreated, "alpha-api-listItems", "alpha-api-purgeItems", tDone, "beta-mcp-get_task", "beta-a2a-plan"} {
		msg, ok := ix.Message(id)
		if !ok || msg.Spec == nil {
			t.Fatalf("message %s has no spec", id)
		}
		specs[id] = *msg.Spec
	}
	same(t, "message specs", specs, map[string]MessageSpec{
		tCreated:              {Kind: SpecAsyncAPI, Source: SourceEcosystem, Path: "domains/wms/services/alpha/asyncapi.yaml", Repository: "IQVO/ecosystem"},
		"alpha-api-listItems": {Kind: SpecOpenAPI, Source: SourceEcosystem, Path: "domains/wms/services/alpha-api/openapi.yaml", Repository: "IQVO/ecosystem"},
		// purgeItems is catalog-only: no path hint, still resolves to the ecosystem copy
		"alpha-api-purgeItems": {Kind: SpecOpenAPI, Source: SourceEcosystem, Path: "domains/wms/services/alpha-api/openapi.yaml", Repository: "IQVO/ecosystem"},
		// beta is onboarded: the bundle's declared (and verified) documents win
		tDone:               {Kind: SpecAsyncAPI, Source: SourceBundle, Path: "system/1.4.0/asyncapi/asyncapi.yaml", Repository: "IQVO/beta"},
		"beta-mcp-get_task": {Kind: SpecMCPPrimitives, Source: SourceBundle, Path: "system/1.4.0/mcp/primitives.json", Repository: "IQVO/beta"},
		"beta-a2a-plan":     {Kind: SpecA2AAgentCard, Source: SourceBundle, Path: "system/1.4.0/a2a/agent-card.json", Repository: "IQVO/beta"},
	})
}

// TestMessageSpecHintKeptWithoutADocument: no stored document of the kind -> the message keeps
// the ecosystem path it was read from.
func TestMessageSpecHintKeptWithoutADocument(t *testing.T) {
	m := fixture()
	ix := NewIndex(&m)
	msg, ok := ix.Message(tCreated)
	if !ok || msg.Spec == nil {
		t.Fatalf("event %s has no spec", tCreated)
	}
	same(t, "hint", *msg.Spec, MessageSpec{Kind: SpecAsyncAPI, Source: SourceEcosystem, Path: "specs/alpha/asyncapi.yaml", Repository: "IQVO/ecosystem"})
}

func TestMediaTypeByKindAndExtension(t *testing.T) {
	cases := map[[2]string]string{
		{SpecOpenAPI, "a.yaml"}: "application/vnd.oai.openapi", {SpecOpenAPI, "a.JSON"}: "application/vnd.oai.openapi+json",
		{SpecAsyncAPI, "a.yml"}: "application/vnd.aai.asyncapi+yaml", {SpecAsyncAPI, "a.json"}: "application/vnd.aai.asyncapi+json",
		{SpecA2AAgentCard, "c.json"}: "application/json", {SpecMCPPrimitives, "p.yaml"}: "application/yaml",
	}
	for in, want := range cases {
		if got := MediaType(in[0], in[1]); got != want {
			t.Errorf("MediaType(%v) = %s, want %s", in, got, want)
		}
	}
}

func TestDocumentHeaderReadsTheTopLevelVersions(t *testing.T) {
	spec, version := documentHeader([]byte(alphaAPIDoc))
	if spec != "3.0.3" || version != "1.2.0" {
		t.Fatalf("header = %q %q", spec, version)
	}
	spec, version = documentHeader([]byte("info:\n    title: x\nasyncapi: '3.0.0'\nservers:\n  version: 9\n"))
	if spec != "3.0.0" || version != "" {
		t.Fatalf("header = %q %q", spec, version)
	}
}
