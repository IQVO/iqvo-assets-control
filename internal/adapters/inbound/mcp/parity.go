package mcp

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// Read parity with REST (ADR 0007): every REST read that had no tool is reachable through a few
// well-typed tools instead of thirty near-duplicates. list_resources and get_resource address any
// collection, list_related any sub-collection or the relationships of one item, and three views keep
// their own tool: get_context_map, get_graph_summary and diff_snapshots. Each pages and fails exactly
// like its REST twin (the same use cases, PageRequest and error slugs).

type pageArgs struct {
	Limit  int    `json:"limit,omitempty" jsonschema:"optional: page size 1 to 500; omitted (with no cursor) answers the whole collection"`
	Cursor string `json:"cursor,omitempty" jsonschema:"optional: the nextCursor of the previous page, to continue (the page size then defaults to 100)"`
}

type listResourcesInput struct {
	Collection string `json:"collection" jsonschema:"the collection: domains, systems, services, containers, messages, channels, flows, entities, owners, findings or snapshots"`
	Domain     string `json:"domain,omitempty" jsonschema:"optional filter (systems, services, messages): a domain or subdomain id"`
	System     string `json:"system,omitempty" jsonschema:"optional filter (services, containers, messages, findings): a system id"`
	Service    string `json:"service,omitempty" jsonschema:"optional filter (containers, messages): a service id"`
	Channel    string `json:"channel,omitempty" jsonschema:"optional filter (messages): a channel id"`
	Scope      string `json:"scope,omitempty" jsonschema:"optional filter (systems): internal or external"`
	Kind       string `json:"kind,omitempty" jsonschema:"optional filter: a service kind (services: context, api, events, mcp, a2a, web, worker), a container kind (containers: application, worker, frontend, agent, database, cache) or a message kind (messages: event, command, query)"`
	Severity   string `json:"severity,omitempty" jsonschema:"optional filter (findings): error, warning or info"`
	Code       string `json:"code,omitempty" jsonschema:"optional filter (findings): a finding code such as ORPHAN_EVENT"`
	Rule       string `json:"rule,omitempty" jsonschema:"optional filter (findings): a rule id or a prefix of one, such as agent-, a2a- or context- (the agent-surface governance findings)"`
	Q          string `json:"q,omitempty" jsonschema:"optional filter (systems, messages): text in the id, name or summary"`
	pageArgs
	Snapshot string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

type getResourceInput struct {
	Collection string `json:"collection" jsonschema:"the collection: domains, systems, services, containers, messages, channels, flows, entities, owners or snapshots"`
	ID         string `json:"id" jsonschema:"the item id, e.g. inventory-storage for a system, a CloudEvents type for an event, a snapshot id"`
	Version    string `json:"version,omitempty" jsonschema:"optional (messages only): a version the message must carry"`
	Snapshot   string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

type listRelatedInput struct {
	Collection string `json:"collection" jsonschema:"the parent's collection: domains, systems, services, messages, channels, flows, entities or owners"`
	ID         string `json:"id" jsonschema:"the parent's id"`
	Relation   string `json:"relation" jsonschema:"relationships (any collection), services or findings (systems), containers or interfaces (services), systems (domains, owners), messages (channels), versions, producers or consumers (messages)"`
	Kind       string `json:"kind,omitempty" jsonschema:"optional filter (systems/services, channels/messages): a service or message kind"`
	Severity   string `json:"severity,omitempty" jsonschema:"optional filter (systems/findings): error, warning or info"`
	Code       string `json:"code,omitempty" jsonschema:"optional filter (systems/findings): a finding code"`
	Rule       string `json:"rule,omitempty" jsonschema:"optional filter (systems/findings): a rule id or a prefix of one, such as agent-, a2a- or context-"`
	Scope      string `json:"scope,omitempty" jsonschema:"optional filter (domains/systems): internal or external"`
	Q          string `json:"q,omitempty" jsonschema:"optional filter (domains/systems): text in the id, name or summary"`
	pageArgs
	Snapshot string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

type contextMapInput struct {
	SystemID string `json:"system_id" jsonschema:"the system id, e.g. inventory-storage"`
	Snapshot string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

type graphSummaryInput struct {
	Lens       string   `json:"lens,omitempty" jsonschema:"optional: all, domains, systems (default), services, teams or message-flow"`
	Focus      string   `json:"focus,omitempty" jsonschema:"optional: a resource <type>:<id> to centre on"`
	Depth      int      `json:"depth,omitempty" jsonschema:"optional: hops around the focus, 1 to 3"`
	Detail     string   `json:"detail,omitempty" jsonschema:"optional: layers shown, 1 to 4 or all (default per lens), or containers (the lens default plus the containers of its services)"`
	Types      []string `json:"types,omitempty" jsonschema:"optional: the resource types to show"`
	Provenance []string `json:"provenance,omitempty" jsonschema:"optional: the provenances of the relationships to draw (catalog, declared, derived, pinned)"`
	Streams    []string `json:"streams,omitempty" jsonschema:"optional: the streams of the events and channels to show (events, analytics)"`
	Top        int      `json:"top,omitempty" jsonschema:"optional: how many of the most connected nodes to list, 1 to 50 (default 15)"`
	Snapshot   string   `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

type diffInput struct {
	SnapshotID string `json:"snapshot_id" jsonschema:"the snapshot to diff (a completed snapshot id)"`
	Against    string `json:"against,omitempty" jsonschema:"optional: the baseline snapshot id, or previous (default)"`
}

// resourcePage answers list_resources: one page (or all) of a collection.
type resourcePage struct {
	Collection string                `json:"collection"`
	Snapshot   *usecases.SnapshotRef `json:"snapshot,omitempty"`
	Items      []any                 `json:"items"`
	NextCursor string                `json:"nextCursor,omitempty"`
	Page       *usecases.PageInfo    `json:"page,omitempty"`
}

// resourcePayload answers get_resource.
type resourcePayload struct {
	Collection string `json:"collection"`
	Resource   any    `json:"resource"`
}

// relatedPage answers list_related: one page (or all) of a sub-collection of one item.
type relatedPage struct {
	Collection string                `json:"collection"`
	ID         string                `json:"id"`
	Relation   string                `json:"relation"`
	Of         *fleet.Ref            `json:"of,omitempty"`
	Snapshot   *usecases.SnapshotRef `json:"snapshot,omitempty"`
	Items      []any                 `json:"items"`
	NextCursor string                `json:"nextCursor,omitempty"`
	Page       *usecases.PageInfo    `json:"page,omitempty"`
}

// graphSummary answers get_graph_summary: the shape of a graph projection, not its thousands of
// nodes (an agent reads one node's neighbourhood with get_resource / list_related).
type graphSummary struct {
	Snapshot   usecases.SnapshotRef `json:"snapshot"`
	Lens       string               `json:"lens"`
	Focus      *fleet.Ref           `json:"focus,omitempty"`
	Breadcrumb []fleet.Ref          `json:"breadcrumb,omitempty"`
	Nodes      int                  `json:"nodes"`
	Edges      int                  `json:"edges"`
	NodeTypes  map[string]int       `json:"nodeTypes"`
	EdgeTypes  map[string]int       `json:"edgeTypes"`
	Technology map[string]int       `json:"technologies"`
	Top        []graphTopNode       `json:"top"`
}

type graphTopNode struct {
	Ref      fleet.Ref `json:"ref"`
	Inbound  int       `json:"inbound"`
	Outbound int       `json:"outbound"`
	Rank     int       `json:"rank"`
	Findings int       `json:"findings"`
}

// registerParityTools adds the six read-parity tools, each read-only, idempotent, closed-world, L1.
func (d Deps) registerParityTools(server *mcp.Server) {
	closedWorld := false
	addTool(server, &mcp.Tool{Name: "list_resources",
		Description: "List one collection of the registry (domains, systems, services, messages, channels, flows, entities, " +
			"owners, findings or snapshots), with the same filters as REST (domain, system, service, channel, scope, kind, " +
			"severity, code, q; a filter the collection does not take is invalid-parameter) and opt-in pagination: limit " +
			"1-500 answers one page and a nextCursor to pass back as cursor. Messages omit their schemas. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.listResources)
	addTool(server, &mcp.Tool{Name: "get_resource",
		Description: "Read one item of a collection (domains, systems, services, messages, channels, flows, entities, owners " +
			"or snapshots) by id: what GET /v1/{collection}/{id} answers. A message is also found by its EventCatalog id " +
			"and a channel by its address. An unknown id fails with <resource>-not-found. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.getResource)
	addTool(server, &mcp.Tool{Name: "list_related",
		Description: "List what hangs off one item: its relationships (any collection: the EventCatalog Resources table), a " +
			"system's services or findings, a domain's or an owner's systems, a channel's messages, a message's versions, " +
			"producers or consumers. Same filters and pagination as list_resources. An unknown parent fails with " +
			"<resource>-not-found, never an empty list. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.listRelated)
	addTool(server, &mcp.Tool{Name: "get_context_map",
		Description: "Read the system context diagram (C4 level 1) of one system: its actors, the systems it depends on " +
			"(upstream) and those that depend on it (downstream), each with label, technologies and provenance. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.getContextMap)
	addTool(server, &mcp.Tool{Name: "get_graph_summary",
		Description: "Summarise the architecture graph through a lens (all, domains, systems, services, teams, message-flow), " +
			"optionally focused on one <type>:<id> at depth 1-3: node and edge counts by type and technology and the " +
			"most connected nodes (inbound + outbound edges), instead of the whole graph. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.getGraphSummary)
	addTool(server, &mcp.Tool{Name: "diff_snapshots",
		Description: "What changed from a baseline (a snapshot id, or previous) to a completed snapshot: domains, systems, " +
			"services, messages, channels and flows added, removed and changed, relationships added and removed, findings " +
			"opened and resolved. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.diffSnapshots)
}
