package mcp

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// registerTools adds the tools: the thirteen reads of ADR 0005, the two specification reads of ADR 0008,
// the six read-parity tools of ADR 0007, the two agent-registry reads of ADR 0010, the two decision-record reads of ADR 0016, the two journey reads of
// ADR 0012 and the three explorer reads of ADR 0015, each annotated read-only,
// idempotent, closed-world, authority L1 (the literal inlined per tool so the static authority sensor proves ReadOnlyHint), and
// the ONE write, request_snapshot_refresh (L3). TestToolRegistryGolden pins the whole registry.
func (d Deps) registerTools(server *mcp.Server) {
	d.registerResourceTools(server)
	d.registerRelationTools(server)
	d.registerSpecificationTools(server)
	d.registerParityTools(server)
	d.registerAgentSurfaceTools(server)
	d.registerDecisionTools(server)
	d.registerJourneyTools(server)
	d.registerExploreTools(server)
	d.registerRefreshTool(server)
}

// registerResourceTools adds the tools that read one kind of resource: domains, systems, services,
// messages, channels and flows.
func (d Deps) registerResourceTools(server *mcp.Server) {
	closedWorld := false
	addTool(server, &mcp.Tool{Name: "list_domains",
		Description: "List every domain and subdomain of the fleet (wms, wes, retail-network, storefront, operator-experience, " +
			"platform, ...) with its owners, subdomains and counts of systems, services, events, commands, queries, " +
			"channels, flows and findings. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.listDomains)
	addTool(server, &mcp.Tool{Name: "list_systems",
		Description: "List the systems (one per application / repository / bounded context, plus the external systems they talk " +
			"to) with their domain, scope, classification, owners, services and the systems they depend on. Filters: " +
			"domain, scope (internal or external), q. An unknown domain fails with domain-not-found. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.listSystems)
	addTool(server, &mcp.Tool{Name: "get_system",
		Description: "Read one system: domain and subdomain, scope, classification and tier, standard level (bundle or " +
			"catalog), owners, actors, services, entities, and the systems it depends on and that depend on it, each " +
			"with label, technologies (rest, event, mcp, a2a) and provenance (catalog, declared, derived, pinned). An " +
			"unknown id fails with system-not-found. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.getSystem)
	addTool(server, &mcp.Tool{Name: "get_service",
		Description: "Read one service: the bounded context of a system (kind context; a system with no context keeps the " +
			"kind of its one service: api, events, mcp, a2a, web or worker) with its interfaces (rest, events, mcp, a2a: " +
			"exposure, specifications, the containers serving each), containers, owners, the messages it sends and " +
			"receives (with channel, interface and provenance) and its EventCatalog page. An interface id (the former " +
			"per-interface service id, e.g. inventory-storage-api) reads its service. An unknown id fails with " +
			"service-not-found. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.getService)
	addTool(server, &mcp.Tool{Name: "list_containers",
		Description: "List the containers (C4): what runs each service, the workloads derived from its rendered Helm chart " +
			"or declared by its System Assets bundle (application, worker, frontend, agent) and the data stores it owns " +
			"(database, cache), each with runtime, image, ports, the interfaces it serves and provenance. Filters: " +
			"system, service, kind. An invalid kind fails with invalid-parameter. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.listContainers)
	addTool(server, &mcp.Tool{Name: "get_container",
		Description: "Read one container: kind, runtime, image, technology, ports, its service and system, the interfaces " +
			"it serves, provenance (derived from the chart, declared by the bundle) and the chart evidence. An unknown id " +
			"fails with container-not-found. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.getContainer)
	addTool(server, &mcp.Tool{Name: "get_message",
		Description: "Read one message (an event, command or query): kind, versions, summary, owning system and service, " +
			"entity, channels, stream, HTTP operation, schema, producers, consumers, the messages it triggers and is " +
			"triggered by, flows and owners. An event is found by its CloudEvents type or its EventCatalog id. An " +
			"unknown id, or a version it does not carry, fails with message-not-found. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.getMessage)
	addTool(server, &mcp.Tool{Name: "list_channels",
		Description: "List every channel (Kafka topic): address, stream (events or analytics), owning system, the messages it " +
			"transports, and its producers and consumers. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.listChannels)
	addTool(server, &mcp.Tool{Name: "get_flow",
		Description: "Read one business flow: its ordered steps (actor, message or service, next steps with labels), the " +
			"domains, systems and resources it touches, its source (derived from the bundles or authored in the " +
			"catalog) and owners. An unknown id fails with flow-not-found. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.getFlow)
}

// registerRelationTools adds the tools that follow relationships: producers, consumers, the
// Resources table, impact, findings and search.
func (d Deps) registerRelationTools(server *mcp.Server) {
	closedWorld := false
	addTool(server, &mcp.Tool{Name: "find_producers",
		Description: "Find the services that produce (send) a message: an event's publishers, or the callers of a query or " +
			"command. Answers the message and its producers. An unknown message fails with message-not-found. " +
			"Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.findProducers)
	addTool(server, &mcp.Tool{Name: "find_consumers",
		Description: "Find the services that consume (receive) a message: an event's subscribers, or the API service that " +
			"serves a query or command. Answers the message and its consumers. An unknown message fails with " +
			"message-not-found. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.findConsumers)
	addTool(server, &mcp.Tool{Name: "get_resources",
		Description: "Read the Resources table of one resource (EventCatalog's Resources page): every relationship it has, each " +
			"row with the other resource, the relationship (Produces, Consumes, Transports, Contains, Owns, Depends " +
			"on, ...), the direction (inbound or outbound) and the provenance. An unknown type is invalid-parameter; " +
			"an unknown id fails with <type>-not-found. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.getResources)
	addTool(server, &mcp.Tool{Name: "get_impact",
		Description: "Analyse the impact of changing a target (<type>:<id> of a system, service, event, command, query, message " +
			"or channel): the systems that depend on it, directly or transitively up to depth hops, with distance, " +
			"path, technologies and the relationships that prove it. Read-only: nothing is changed.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.getImpact)
	addTool(server, &mcp.Tool{Name: "list_findings",
		Description: "List the drift findings of the snapshot (ORPHAN_EVENT, DANGLING_SUBSCRIPTION, UNDECLARED_DEPENDENCY, " +
			"CATALOG_DRIFT, CATALOG_KIND_MISMATCH, UNOWNED_RESOURCE, ... and the agent-surface governance rules, ADR 0011), most " +
			"severe first, each with its subject, system, message and evidence (descriptor path and field). Filters: severity, " +
			"code, system, rule (a rule id or a prefix: agent-, a2a-, context-). An unknown system fails with " +
			"system-not-found. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.listFindings)
	addTool(server, &mcp.Tool{Name: "search",
		Description: "Search the fleet: resources (domains, systems, services, messages, channels, flows, owners) whose id or " +
			"name contains q, exact matches first, then prefixes, at most 50. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.search)
}
