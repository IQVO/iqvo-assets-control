// The repo's half of the read-only agent sensor (agent_readonly_fitness_test.go and
// agent_readonly_methods_fitness_test.go are verbatim copies of
// templates/architecture/agent_readonly_{fitness,methods_fitness}_test.go.tmpl). Adopted because the
// MCP charter is READ-ONLY (plan section 6: every tool authority L1, readOnlyHint true).
//
// The allowlists hold READ identifiers only: the reader constructor and its read models, the
// not-found and invalid-parameter errors, the migrations and the read-only pool. Never a write use
// case (RequestImport, PushBundle, ...), the import worker's ports or the bundle store.
package architecture

// agentSurfaces is every read-only agent surface of the service: the MCP server (no A2A agent here).
var agentSurfaces = []agentSurface{
	{name: "mcp", adapterDir: "../adapters/inbound/mcp", cmdDir: "../../cmd/mcp", reads: agentReads, forbidSibling: "/internal/adapters/inbound/a2a"},
}

// agentReads is the exact method set of the MCP adapter's Reads seam (inbound/mcp/tools.go).
var agentReads = []string{"GetDomain", "GetFlow", "GetMessage", "GetService", "GetSystem", "Impact", "ListChannels",
	"ListDomains", "ListFindings", "ListSystems", "Resources", "Search",
	"GetSpecification", "ListSpecifications"} // the specification reads (inbound/mcp/specifications.go, ADR 0008)

// agentGuardedPackages maps the import-path SUFFIX of each guarded package to its allowlist key.
var agentGuardedPackages = map[string]string{
	"/internal/application/usecases":       "usecases",
	"/internal/application/ports":          "ports",
	"/internal/adapters/outbound/postgres": "postgres",
}

// agentAllowedSelectors maps an allowlist key to the identifiers agent sources may reference through it.
var agentAllowedSelectors = map[string][]string{
	"usecases": {"NewReader", "Reader", "Latest", "List", "SystemFilter", "FindingFilter", "ResourcesView", "ImpactView",
		"NotFoundError", "InvalidParameterError", "ErrSnapshotNotFound", "ErrSnapshotNotCompleted",
		"SnapshotRef", "SpecificationQuery", "SpecificationDocument", "SpecificationJSON"}, // ADR 0008: read models and a pure conversion
	"ports":    {},
	"postgres": {"RunMigrations", "NewReadOnlyPool", "NewSnapshots"},
}

// agentForbiddenImports are import-path fragments no agent source may use, and why. The fleet
// entries, plus this service's importer side: the GitHub fetcher, the application registry and the
// clock / id source only an import needs.
var agentForbiddenImports = map[string]string{
	"a2a-go/v2/a2aclient":                   "an outbound A2A client (the agent only answers)",
	"github.com/segmentio/kafka-go":         "Kafka: a read-only surface never dials Kafka",
	"/internal/adapters/outbound/kafka":     "Kafka: a read-only surface publishes no fact",
	"/internal/adapters/inbound/kafka":      "the fact consumers: only cmd/api consumes",
	"/internal/adapters/outbound/outbox":    "the outbox relay: a read-only surface never publishes",
	"/internal/adapters/outbound/memory":    "the in-memory test doubles (real Postgres only at runtime)",
	"/internal/adapters/inbound/http":       "the REST adapter (the inbound adapters are siblings)",
	"/internal/adapters/outbound/github":    "the import's GitHub fetcher: only cmd/api imports",
	"/internal/adapters/outbound/appconfig": "the import's application registry: only cmd/api imports",
	"/internal/adapters/outbound/system":    "the import's clock and id source: a read mints nothing",
}

// agentRepoWriteVerbs are this service's write METHODS: the import and bundle use cases of
// usecases.Service and the write half of the snapshot repository.
var agentRepoWriteVerbs = []string{"RequestImport", "ScheduleImport", "FailStale", "RunNextImport", "PushBundle",
	"ClaimNext", "SaveCompleted", "SaveFailed", "Prune"}

// agentWriteVerbAllowances maps an exact selector expression to why it is not a write. Empty.
var agentWriteVerbAllowances = map[string]string{}
