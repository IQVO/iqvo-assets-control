// REST contract of iqvo-assets-control (plan section 5), verbatim. The UI codes
// against exactly these shapes; apis/openapi.yaml in the backend is the source
// of truth once it lands. Do not widen or rename fields here without changing
// the contract first.

export type SnapshotRef = { id: string; completedAt: string; sources: Source[] };
export type Source = { kind: "ecosystem" | "system-bundle" | "pinned-contracts" | "pushed-bundle"; repository: string; ref?: string; commit?: string; path?: string; version?: string };
export type Snapshot = SnapshotRef & { status: "pending" | "importing" | "completed" | "failed"; requestedAt: string; startedAt?: string; completedAt?: string; failureReason?: string;
  stats?: { domains: number; applications: number; assets: number; operations: number; eventTypes: number; relations: number; findings: number } };
export type Domain = { id: string; name: string; summary: string; description?: string; typeOrg?: "warehouse" | "retailnetwork"; applicationCount: number; eventTypeCount: number };
export type DomainDetail = Domain & { applications: ApplicationSummary[]; inbound: number; outbound: number };
export type ApplicationSummary = { id: string; name: string; kind: "bounded-context" | "experience" | "agent" | "platform" | "test-double"; domainId: string;
  classification?: "Core" | "Supporting" | "Generic"; tier?: string; purpose?: string; repository: string; tags: string[];
  assetKinds: ("openapi" | "asyncapi" | "mcp" | "a2a")[]; standard: { level: "bundle" | "catalog"; bundleVersion?: string };
  counts: { publishes: number; consumes: number; inbound: number; outbound: number; findings: number } };
export type Operation = { id: string; kind: "http" | "event-send" | "event-receive" | "mcp-tool" | "mcp-resource" | "mcp-prompt" | "a2a-skill";
  summary?: string; method?: string; path?: string; channel?: string; eventTypes?: string[]; effect?: "read" | "write"; authority?: string };
export type Asset = { id: string; kind: "openapi" | "asyncapi" | "mcp" | "a2a"; version?: string; specVersion?: string; exposure?: string; documents: string[]; operations: Operation[] };
export type Business = { capability?: string; process?: string; useCase?: string; useCases?: string[]; projection?: string; purpose?: string; criticality?: string; onFailure?: string;
  triggers?: { kind: string; via?: string; ref: string; actor: string }[] };
export type Evidence = { repository: string; commit?: string; path: string; note?: string };
export type Relation = { id: string; kind: "interaction" | "subscription"; technology: "rest" | "event" | "mcp" | "a2a"; from: string; to: string;
  operation: { assetId: string; operationId?: string; method?: string; path?: string; channel?: string; eventTypes?: string[] };
  provenance: "declared" | "derived" | "pinned"; business?: Business; evidence: Evidence[] };
export type ApplicationDetail = ApplicationSummary & { description?: string; owners: string[]; publishes: string[]; assets: Asset[];
  outbound: Relation[]; inbound: Relation[]; eventsPublished: EventSummary[]; eventsConsumed: EventSummary[]; findings: Finding[] };
export type EventSummary = { type: string; name: string; entity: string; domainId: string; producerId: string; channel: string; stream: "events" | "analytics";
  consumerIds: string[]; noConsumerReason?: string; summary?: string };
export type EventDetail = EventSummary & { version?: string; description?: string; schema?: object; subscriptions: Relation[] };
export type GraphNode = { id: string; type: "domain" | "application" | "event"; label: string; parent?: string; domainId?: string; kind?: string; classification?: string;
  metrics: { inbound: number; outbound: number; rank: number }; findings: number };
export type GraphEdge = { id: string; from: string; to: string; technology: "rest" | "event" | "mcp" | "a2a"; provenance: ("declared" | "derived" | "pinned")[];
  weight: number; relationIds: string[]; label?: string };
export type Graph = { snapshot: SnapshotRef; nodes: GraphNode[]; edges: GraphEdge[] };
export type Impact = { snapshot: SnapshotRef; target: { type: "application" | "event" | "operation"; id: string };
  affected: { applicationId: string; distance: number; path: string[]; technologies: string[]; relationIds: string[] }[]; relations: Relation[] };
export type Finding = { id: string; code: string; severity: "info" | "warning" | "error"; subjectType: "application" | "event" | "relation" | "channel";
  subjectId: string; applicationId?: string; message: string; evidence: Evidence[] };
export type SnapshotDiff = { from: SnapshotRef; to: SnapshotRef;
  applications: { added: string[]; removed: string[]; changed: string[] }; eventTypes: { added: string[]; removed: string[] };
  relations: { added: Relation[]; removed: Relation[] }; findings: { opened: Finding[]; resolved: Finding[] } };

// --- Envelopes and helpers derived from the contract text (section 5) -------

/** Lists return `{ "snapshot": SnapshotRef, "items": [...] }`. */
export type List<T> = { snapshot: SnapshotRef; items: T[] };

/** `GET /v1/search?q=` items. */
export type SearchItem = { type: "domain" | "application" | "event" | "operation"; id: string; label: string; domainId?: string };

/** RFC 9457 problem+json. */
export type Problem = { type?: string; title: string; status?: number; detail?: string; instance?: string };

export type Technology = Relation["technology"];
export type Provenance = Relation["provenance"];
export type Granularity = "domain" | "application" | "event";
export type Stream = EventSummary["stream"];
