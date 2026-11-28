# Domain model: ubiquitous language, aggregates, events, use cases

Decisions behind this model: docs/adr/0001 (bounded context), 0002 (sources and derivation rules),
0003 (snapshot persistence and import queue).

## Ubiquitous Language (use these exact names)

- **Landscape**: the whole design-time architecture as of one Snapshot. Built only by
  `landscape.Build` from the Inputs; immutable once its snapshot completed.
- **Snapshot**: one import of every source. States `pending -> importing -> completed | failed`;
  carries the Sources (repo, ref, resolved commit, path, bundle version) and the Stats. `latest` = the
  newest completed snapshot.
- **Source**: one fetched input: `ecosystem`, `system-bundle` (a repo's highest-SemVer `system/<v>/`),
  `pinned-contracts` (`contracts/pinned.json`) or `pushed-bundle` (POST /v1/system-bundles).
- **Domain**: an EventCatalog subdomain (wms, wes, retail-network, storefront) or a registry domain
  (operator-experience, platform); carries its CloudEvents type org (warehouse | retailnetwork).
- **Application**: id == repo name; kind bounded-context | experience | agent | platform | test-double.
  Standard level `bundle` (described by a System Assets bundle, version recorded) or `catalog`.
  Classification is always one of Core, Supporting, Generic (`landscape.Classification`).
- **Asset**: `<app>/<kind>` (openapi, openapi-<name>, asyncapi, mcp, a2a) with version, spec version and
  exposure (kong | kafka | agent-router). A bundle replaces the catalogue's assets of its application.
- **Operation**: something invocable on an asset: http, event-send, event-receive, mcp-tool,
  mcp-resource, mcp-prompt, a2a-skill; effect read|write and authority L1..L4 where declared.
- **EventType**: a CloudEvents `type`; its producer owns the channel it is declared on (AsyncAPI 3
  `address ?? key`, the ecosystem orphan sensor's rule); stream events | analytics.
- **Relation**: one directed edge, `from -> to` in FLOW direction (caller -> provider; producer ->
  consumer); kind `interaction` or `subscription`; technology rest | event | mcp | a2a.
- **Provenance**: `declared` (a bundle's interactions.yaml), `derived` (the ecosystem AsyncAPI copies),
  `pinned` (a consumer's contracts/pinned.json). Relations of different provenance stay separate; the
  graph merges them into one edge carrying every provenance.
- **Evidence**: the repository, commit, path (and note) that prove a relation or a finding.
- **Finding**: a drift fact (code, severity info|warning|error, subject, message, evidence) computed by
  `finding.Evaluate` at the end of an import and stored with the snapshot.
- **Impact**: who depends on a target (application, event type, operation), with distance and path:
  request edges are walked backwards (a provider change hits its callers), event edges forwards.

## Aggregates

- **Snapshot** (`internal/domain/snapshot`): the only aggregate. It guards its lifecycle (a completed
  or failed snapshot never changes state again), requires sources and stats to complete and a reason to
  fail, and normalises every instant to UTC microseconds (PostgreSQL precision).
- **Landscape** (`internal/domain/landscape`) is a value built in one pass and persisted with its
  snapshot; it is never edited, so it needs no aggregate boundary of its own. Its pure services:
  `Build` (derivation), `Graph` (projection: granularity, filters, focus, depth, rank), `Impact`,
  `Diff`.
- **Pushed bundle** (`internal/domain/bundle`): a validated, immutable `(application, version)` bundle
  with its sha256; one version is never replaced.

## Domain events

None. The service publishes and consumes no events in v1 (ADR 0001, no Kafka).

## Finding rules (`internal/domain/finding`, table-driven)

ORPHAN_EVENT, ORPHAN_EVENT_REASONED, DANGLING_SUBSCRIPTION, CROSS_ORG_EVENT, MISSING_BUNDLE,
UNDECLARED_DEPENDENCY, UNRESOLVED_INTERACTION, FORBIDDEN_SIBLING_CALL. Each rule's trigger and
severity: ADR 0002.

## Key use cases (internal/application/usecases)

- `RequestImport` / `ScheduleImport`: queue a snapshot (idempotent on Idempotency-Key; one active
  import at a time; the periodic one when IMPORT_INTERVAL elapsed). Port: SnapshotRepository.
- `RunNextImport`: claim the oldest pending snapshot (FOR UPDATE SKIP LOCKED), fetch every source
  (SourceFetcher, BundleStore, ApplicationRegistry), build the landscape, evaluate the findings and
  persist all of it in ONE transaction (`SaveCompleted`); prune beyond retention. A fetch error fails the
  snapshot and keeps the previous one as `latest`.
- `FailStale`: fail imports a crashed replica left `importing` for longer than StaleAfter (30m).
- `PushBundle`: validate and store a System Assets bundle (BundleStore), idempotent on its key.
- Reads, all over one named snapshot through LandscapeReader (cached per snapshot id):
  `ListSnapshots`, `GetSnapshot`, `Diff`, `ListDomains`, `GetDomain`, `ListApplications`,
  `GetApplication`, `ListEvents`, `GetEvent`, `ListRelations`, `Graph`, `Impact`, `ListFindings`,
  `Search`.
