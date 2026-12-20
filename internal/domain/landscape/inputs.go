package landscape

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"
)

// CatalogDomain is one SUBDOMAINS entry of the ecosystem catalog.
type CatalogDomain struct {
	ID          string
	Name        string
	Summary     string
	Description string
	TypeOrg     string
}

// CatalogContext is one CONTEXTS entry of the ecosystem catalog.
type CatalogContext struct {
	ID             string
	Subdomain      string
	CESegment      string
	Classification string
	Tier           string
	Purpose        string
	Topics         []string
}

// Catalog is the evaluated ecosystem catalog.contexts.mjs.
type Catalog struct {
	Domains  []CatalogDomain
	Contexts []CatalogContext
}

// SpecFile is one decoded spec copy of the ecosystem (`specs/<ctx>/<name>.yaml`).
type SpecFile struct {
	Path string
	Doc  Doc
}

// Ecosystem is everything the importer read from the ecosystem repository at one commit.
type Ecosystem struct {
	Repository string
	Ref        string
	Commit     string
	Catalog    Catalog
	// AsyncAPI maps a spec directory (context id) to its decoded asyncapi.yaml.
	AsyncAPI map[string]SpecFile
	// OpenAPI maps a spec directory to its decoded openapi*.yaml files.
	OpenAPI map[string][]SpecFile
	// NoConsumerReasons is specs/no-consumer-reasons.yaml (CloudEvents type -> reason).
	NoConsumerReasons map[string]string
	// Entries is the YAML front matter of every EventCatalog resource file of the ecosystem
	// (domains, services, messages with their versioned/ copies, channels, users, teams, flows,
	// entities); the Markdown bodies are never read.
	Entries []CatalogEntry
	// ServiceSpecs are the specification documents next to the current version of a catalog
	// service (`domains/**/services/<id>/openapi*.yaml|asyncapi*.yaml`), as read (ADR 0008).
	ServiceSpecs []ServiceSpec
}

// ServiceSpec is one specification document of a catalog service folder, its bytes as read.
type ServiceSpec struct {
	// ServiceID is the services/<id>/ folder the document sits in.
	ServiceID string
	Path      string
	Raw       []byte
}

// Org is the GitHub organisation of the ecosystem repository (`IQVO/ecosystem` -> `IQVO`).
func (e Ecosystem) Org() string {
	if i := strings.Index(e.Repository, "/"); i > 0 {
		return e.Repository[:i]
	}
	return "IQVO"
}

// Kinds of EventCatalog resource files.
const (
	EntryDomain    = "domain"
	EntrySubdomain = "subdomain"
	EntryService   = "service"
	EntryEvent     = "event"
	EntryQuery     = "query"
	EntryCommand   = "command"
	EntryChannel   = "channel"
	EntryUser      = "user"
	EntryTeam      = "team"
	EntryFlow      = "flow"
	EntryEntity    = "entity"
)

// CatalogEntry is the YAML front matter of one EventCatalog resource file of the ecosystem.
type CatalogEntry struct {
	Kind string
	Path string
	// DomainID is the domains/<d>/ folder the file sits under ("" when none); for a subdomain it
	// is the parent domain.
	DomainID string
	// ServiceID is the services/<s>/ folder the file sits under ("" when none).
	ServiceID string
	// Versioned is the version folder of a versioned/<v>/ copy; "" for the current version.
	Versioned string
	Front     Doc
}

// RegisteredApplication is a non-context application of config/applications.yaml. Its Owners are
// the ids of the catalog's users or teams that own it; a bundle overrides them (P-4).
type RegisteredApplication struct {
	ID         string
	Name       string
	Kind       string
	DomainID   string
	Purpose    string
	Repository string
	Tags       []string
	Owners     []string
}

// Registry is config/applications.yaml: the domains the catalog lacks (each with its Owners, the
// catalog's user or team ids) and the non-context applications.
type Registry struct {
	Domains      []Domain
	Applications []RegisteredApplication
	// MCPOnly are the systems that intentionally have an MCP server and no A2A agent (ADR 0011):
	// they never raise context-mcp-without-agent.
	MCPOnly []MCPOnly
	// Journeys are the end-to-end business stories of config/journeys/<id>.yaml (ADR 0012): the
	// registry's own editorial config, released with it. Their hand-offs are never authored;
	// the fleet model proves them from the flows.
	Journeys []Journey
}

// Journey is one authored journey: an ordered list of stages, each naming the flows (derived
// process ids) it is made of.
type Journey struct {
	ID      string
	Name    string
	Summary string
	// Actor is who starts the journey: human:<role>, agent:<name> or system:<id> ("" when none).
	Actor   string
	Outcome string
	// Owners are the catalog's user or team ids.
	Owners []string
	// Path is the file the journey was read from (config/journeys/<id>.yaml).
	Path   string
	Stages []JourneyStage
}

// JourneyStage is one stage of a journey.
type JourneyStage struct {
	ID      string
	Name    string
	Summary string
	Flows   []string
}

// MCPOnly is one system exempt from context-mcp-without-agent, with the reason (an ADR) it is.
type MCPOnly struct {
	ID     string
	Reason string
}

// Bundle is one decoded `system/<version>/` folder (from GitHub or pushed).
type Bundle struct {
	Application string
	Version     string
	Repository  string
	Ref         string
	Commit      string
	// Path is the folder inside the repository, e.g. `system/2.0.5`.
	Path   string
	Pushed bool
	// Files maps a path relative to the version folder to its decoded document.
	Files map[string]Doc
	// Raw maps a path relative to the version folder to the bytes as read, SHA256SUMS included
	// (ADR 0008: the specification documents are stored and verified byte for byte).
	Raw map[string][]byte
}

// Pin is one entry of a contracts/pinned.json.
type Pin struct {
	Local string
	Repo  string
	Path  string
	Ref   string
}

// PinSet is the contracts/pinned.json of one application repository.
type PinSet struct {
	Application string
	Repository  string
	Ref         string
	Commit      string
	Pins        []Pin
}

// Inputs are every source of one import.
type Inputs struct {
	Ecosystem Ecosystem
	Registry  Registry
	Bundles   []Bundle
	Pins      []PinSet
	// Deployments are the rendered charts of the applications (ADR 0009).
	Deployments []Deployment
	// Decisions are the decision records of the repositories (ADR 0016), as read.
	Decisions []DecisionFile
}

// DecisionFile is one decision record (`docs/adr/NNNN-<slug>.md`) of a repository, its bytes as
// read at the commit the import resolved.
type DecisionFile struct {
	Repository string
	Ref        string
	Commit     string
	Path       string
	Raw        []byte
}

// stableID derives a short deterministic id from its parts, so the same fact gets the same id in
// every snapshot (diffs match on it).
func stableID(prefix string, parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return prefix + hex.EncodeToString(sum[:8])
}

// CompareVersions compares two SemVer strings (MAJOR.MINOR.PATCH, optional -pre): negative when
// a < b, zero when equal, positive when a > b. A release sorts above its pre-releases.
func CompareVersions(a, b string) int {
	ac, ap := splitPre(a)
	bc, bp := splitPre(b)
	for i := 0; i < 3; i++ {
		if d := ac[i] - bc[i]; d != 0 {
			return d
		}
	}
	if ap == "" || bp == "" { // a release sorts above its pre-releases
		return cmp.Compare(len(bp), len(ap))
	}
	return cmp.Compare(ap, bp)
}

// IsVersion reports whether v is a MAJOR.MINOR.PATCH SemVer (optional -pre).
func IsVersion(v string) bool {
	core, _, _ := strings.Cut(strings.TrimPrefix(v, "v"), "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return false
	}
	for _, p := range parts {
		if _, err := strconv.Atoi(p); err != nil || p == "" {
			return false
		}
	}
	return true
}

func splitPre(v string) ([3]int, string) {
	core, pre, _ := strings.Cut(strings.TrimPrefix(v, "v"), "-")
	var out [3]int
	for i, p := range strings.SplitN(core, ".", 3) {
		n, _ := strconv.Atoi(p)
		out[i] = n
	}
	return out, pre
}

// titleCase turns a kebab id into a display name (`inventory-storage` -> `Inventory Storage`).
func titleCase(id string) string {
	words := strings.Split(id, "-")
	for i, w := range words {
		if w != "" {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

// decisionPathRE matches a decision record's path: `docs/adr/` (or `docs/docs/adr/`, a Docusaurus
// site's docs folder) under any folder, a four-digit number and a slug.
var decisionPathRE = regexp.MustCompile(`^(?:(.*?)/)??docs/(?:docs/)?adr/(\d{4})-([^/]+)\.md$`)

// DecisionPath splits a repository path of a decision record into the folder above its `docs/adr`
// ("" at the root), its four-digit number and its slug; ok is false for any other path.
func DecisionPath(p string) (folder, number, slug string, ok bool) {
	m := decisionPathRE.FindStringSubmatch(p)
	if m == nil {
		return "", "", "", false
	}
	return m[1], m[2], m[3], true
}
