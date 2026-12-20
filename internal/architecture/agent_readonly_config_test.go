// The repo's half of the read-only agent sensor (agent_readonly_fitness_test.go and
// agent_readonly_methods_fitness_test.go are verbatim copies of
// templates/architecture/agent_readonly_{fitness,methods_fitness}_test.go.tmpl). Adopted because the
// MCP charter was READ-ONLY (ADR 0005); ADR 0007 amends it with exactly ONE write,
// request_snapshot_refresh (L3), and this config narrows the sensor to that one write: its write
// verb (RequestImportInitiatedBy) is on agentRepoWriteVerbs like every other write method, and the
// ONE selector that calls it is the ONLY entry of agentWriteVerbAllowances
// (mcp_single_write_fitness_test.go proves a second one goes red).
//
// The allowlists hold READ identifiers, plus the one write's wiring: the snapshot requester
// constructor, the import queue on its own read-write pool, and the clock and id source a request
// mints its snapshot with. Never another write use case (PushBundle, RunNextImport, ...), the import
// worker's ports or the bundle store.
package architecture

// agentSurfaces is every read-only agent surface of the service: the MCP server and the A2A agent
// (ADR 0010, read-only: its Reads seam is six of the MCP reads, the write of the MCP surface is not a skill).
var agentSurfaces = []agentSurface{
	{name: "mcp", adapterDir: "../adapters/inbound/mcp", cmdDir: "../../cmd/mcp", reads: agentReads, forbidSibling: "/internal/adapters/inbound/a2a"},
	{name: "a2a", adapterDir: "../adapters/inbound/a2a", cmdDir: "../../cmd/a2a", reads: a2aReads, forbidSibling: "/internal/adapters/inbound/mcp"},
}

// a2aReads is the exact method set of the A2A adapter's Reads seam (inbound/a2a/server.go): the use cases
// of find_capability and assess_change_impact (ADR 0010) and of explain_element, trace_connection,
// plan_integration and search_catalog (ADR 0015), nothing else.
var a2aReads = []string{"FindCapability", "Impact", "Briefing", "Paths", "IntegrationOptions", "Search"}

// agentReads is the exact method set of the MCP adapter's Reads seam (inbound/mcp/tools.go).
var agentReads = []string{"GetDomain", "GetFlow", "GetMessage", "GetService", "GetSystem", "Impact", "ListChannels",
	"ListDomains", "ListFindings", "ListSystems", "Resources", "Search",
	// read parity with REST (ADR 0007)
	"ListServices", "ListMessages", "ListFlows", "ListEntities", "ListOwners", "GetChannel", "GetEntity", "GetOwner",
	"ListSnapshots", "GetSnapshot", "Diff", "ContextMap", "Graph", "Relationships", "SystemServices", "SystemFindings",
	"DomainSystems", "OwnerSystems", "ChannelMessages", "MessageVersions", "MessageProducers", "MessageConsumers",
	"GetSpecification", "ListSpecifications", // the specification reads (inbound/mcp/specifications.go, ADR 0008)
	"ListContainers", "GetContainer", "ServiceContainers", "ServiceInterfaces", // the containers (inbound/mcp/containers.go, ADR 0009)
	"ListAgentSurfaces", "FindCapability", // the agent registry (inbound/mcp/agent_surfaces.go, ADR 0010)
	"ListDecisions", "GetDecisionText", // the decision records (inbound/mcp/decisions.go, ADR 0016)
	"ListJourneys", "GetJourney", // the journeys (inbound/mcp/journeys.go, ADR 0012)
	"Briefing", "Paths", "IntegrationOptions"} // the architecture explorer (inbound/mcp/explore.go, ADR 0015)

// agentGuardedPackages maps the import-path SUFFIX of each guarded package to its allowlist key.
var agentGuardedPackages = map[string]string{
	"/internal/application/usecases":       "usecases",
	"/internal/application/ports":          "ports",
	"/internal/adapters/outbound/postgres": "postgres",
	"/internal/adapters/outbound/system":   "system",
}

// agentAllowedSelectors maps an allowlist key to the identifiers agent sources may reference through it.
var agentAllowedSelectors = map[string][]string{
	"usecases": {"NewReader", "Reader", "Latest", "List", "SystemFilter", "FindingFilter", "ResourcesView", "ImpactView",
		"NotFoundError", "InvalidParameterError", "ErrSnapshotNotFound", "ErrSnapshotNotCompleted",
		// read parity (ADR 0007): read models, filters, pagination and the collection names
		"ServiceFilter", "MessageFilter", "GraphParams", "GraphView", "ContextMapView", "DiffView", "SnapshotView",
		"SnapshotRef", "SpecificationQuery", "SpecificationDocument", "SpecificationJSON", // ADR 0008
		"MessageVersions", "MessageParties", "PageRequest", "PageInfo", "NewPageRequest", "PageList",
		"PageResources", "PageSnapshots", "CollectionDomains", "CollectionSystems", "CollectionServices",
		"CollectionMessages", "CollectionChannels", "CollectionFlows", "CollectionEntities", "CollectionOwners",
		"ContainerFilter", "InterfaceList", "CollectionContainers", // ADR 0009
		"SurfaceFilter", "CapabilityQuery", "CapabilityMatches", "CollectionAgentSurfaces", // ADR 0010
		"DecisionFilter", "DecisionText", "CollectionDecisions", // ADR 0016
		"CollectionJourneys",                           // ADR 0012
		"BriefingView", "PathsView", "IntegrationView", // ADR 0015
		// the ONE write's wiring (ADR 0007): the requester; its method is guarded by agentRepoWriteVerbs
		"NewSnapshotRequester", "SnapshotRequester"},
	"ports": {},
	// NewPool + NewImportQueue: the import queue on its own read-write pool (cmd/mcp/refresh.go only,
	// mcp_single_write_fitness_test.go)
	"postgres": {"RunMigrations", "NewReadOnlyPool", "NewSnapshots", "NewPool", "NewImportQueue"},
	// the clock and id source a snapshot request is minted with
	"system": {"Clock", "IDs"},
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
}

// agentRepoWriteVerbs are this service's write METHODS: the import and bundle use cases of
// usecases.Service and the write half of the snapshot repository.
var agentRepoWriteVerbs = []string{"RequestImport", "RequestImportInitiatedBy", "ScheduleImport", "FailStale",
	"RunNextImport", "PushBundle", "ClaimNext", "SaveCompleted", "SaveFailed", "Prune"}

// agentWriteVerbAllowances maps an exact selector expression to why it is allowed. Exactly ONE entry:
// the one write of ADR 0007 (mcp_single_write_fitness_test.go fails on a second).
var agentWriteVerbAllowances = map[string]string{
	"d.Refresh.RequestImportInitiatedBy": "request_snapshot_refresh, the ONE write of the MCP surface (ADR 0007): " +
		"it queues an import through the same use case as POST /v1/snapshots",
}
