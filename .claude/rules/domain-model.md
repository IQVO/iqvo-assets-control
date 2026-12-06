# Domain model: ubiquitous language, aggregates, events, use cases

Decisions behind this model: docs/adr/0001 (bounded context), 0002 (sources and derivation rules),
0003 (snapshot persistence and import queue), 0004 (the fleet in EventCatalog's primitives).

## Ubiquitous Language (EventCatalog's names, plus Snapshot, Provenance, Finding, Impact)

- **Snapshot**: one import of every source. States `pending -> importing -> completed | failed`;
  carries the Sources (repo, ref, resolved commit, path, bundle version) and the Stats (domains,
  systems, services, messages, channels, flows, entities, owners, relationships, findings). `latest`
  = the newest completed snapshot.
- **Source**: one fetched input: `ecosystem`, `system-bundle` (a repo's highest-SemVer `system/<v>/`),
  `pinned-contracts` (`contracts/pinned.json`) or `pushed-bundle` (POST /v1/system-bundles).
- **Landscape** (`internal/domain/landscape`): the derivation layer (ADR 0002): applications, assets,
  operations, CloudEvents types and relations, built by `landscape.Build` from the Inputs. It feeds
  the fleet model and is not served.
- **Fleet model** (`internal/domain/fleet`, `fleet.Build`): what every read answers from.
  - **Domain**: a business boundary (wms, wes, retail-network, storefront, operator-experience,
    platform); a **subdomain** is a Domain with a `parent`.
  - **System**: one application / repository / bounded context (id = repo name), scope `internal`, or
    `external` (outside the fleet, named by an interaction). Classification, tier, standard level
    (`bundle` with its version, or `catalog`), owners, actors, services, entities, dependsOn.
  - **Service**: one per system (ADR 0009; id = system id), kind `context` for a bounded context (a
    non-context system keeps its one kind: `api`, `web`, ...). Its **Interfaces** (`rest`, `events`, `mcp`,
    `a2a`, `web`, `worker`) keep the former per-interface ids (`<ctx>` events, `<ctx>-api`, `<ctx>-mcp`,
    `<ctx>-a2a`) and list the containers serving them (`servedBy`). Messages carry their `interface`;
    message pointers and relationships carry `via`.
  - **Container** (C4): a workload (`application`, `worker`, `frontend`, `agent`; runtime `deployment`,
    `statefulset`, `daemonset`, `cronjob`, `job`) or a `managed` data store (`database`, `cache`); id = the k8s
    name (a database: its DSN secret name), image without tag, ports, `serves` (interface ids). `derived` from
    the app's chart rendered with warehouse-infra helm-values, or `declared` by a v0.5 bundle's `containers:`.
    Relationship `runs` (service -> container).
  - **Message**: `event` (id = CloudEvents type, `catalogId` = the catalog's id), `command` or
    `query`. REST by HTTP method (GET/HEAD/OPTIONS = query), MCP/A2A by effect (read = query);
    `catalogKind` when the catalog files it otherwise.
  - **Channel**: a Kafka topic (address, stream events | analytics, owner system) and the messages it
    transports.
  - **Flow**: a business workflow of steps (kind publish|handle|call|run|actor, actor, resource, next with
    labels), `derived` from the bundles' `business.process` or authored in the catalog; `journeys` lists
    the journeys it is part of.
  - **Journey** (ADR 0012): an end-to-end story authored in `config/journeys/<id>.yaml` (source `config`):
    ordered stages naming flows, hand-offs between adjacent stages proven (event published -> handled,
    or operation called -> provider working in the next stage) or broken, and a health summary.
  - **Entity**: `<system>.<entity>` from the CloudEvents type's entity segment.
  - **Owner**: a user or team of the catalog. **Actor**: `human:<role>` or `agent:<name>` from the
    bundles' triggers.
  - **Relationship**: `sends`, `receives`, `transports`, `contains`, `owns`, `triggers`, `dependsOn`
    (system -> system per technology). ONE relationship per fact, with every **Provenance** that
    proves it (`catalog`, `declared`, `derived`, `pinned`) and the **Evidence** (repository, commit,
    path, note) of each.
- **Finding**: a drift fact (code, severity info|warning|error, subject Ref, system, message,
  evidence) computed at the end of an import and stored with the snapshot.
- **Impact**: the systems that depend on a target (system, service, event, command, query, channel),
  with distance, path, technologies and the relationships that reach them.
- **Lens**: a projection of the architecture graph: `all`, `domains`, `systems` (default),
  `services`, `teams`, `message-flow`; `detail` = how many layers out from the lens hubs.

## Aggregates

- **Snapshot** (`internal/domain/snapshot`): the only aggregate. It guards its lifecycle (a completed
  or failed snapshot never changes state again), requires sources and stats to complete and a reason to
  fail, and normalises every instant to UTC microseconds (PostgreSQL precision).
- **Fleet model** is a value built in one pass and persisted with its snapshot; it is never edited,
  so it needs no aggregate boundary of its own. Its pure services over a `fleet.Index`: `Graph`,
  `Resources`, `ContextMapOf`, `ImpactOf`, `Search`, and `DiffOf` between two models.
- **Agent surface** (resource type `agent-surface`, ADR 0010, migration 0006): one MCP tool or one A2A skill of a
  system, id `<system>:<kind>:<name>` with kind `mcp-tool|a2a-skill`, read from the bundle descriptors; `authority`
  is `L1`-`L4` as the descriptor declares it, else `unknown` (never inferred).
- **Pushed bundle** (`internal/domain/bundle`): a validated, immutable `(application, version)` bundle
  with its sha256; one version is never replaced.

## Domain events

None. The service publishes and consumes no events in v1 (ADR 0001, no Kafka).

## Finding rules

- Landscape (`internal/domain/finding`, table-driven, ADR 0002): ORPHAN_EVENT, ORPHAN_EVENT_REASONED,
  DANGLING_SUBSCRIPTION, CROSS_ORG_EVENT, MISSING_BUNDLE, UNDECLARED_DEPENDENCY,
  UNRESOLVED_INTERACTION, FORBIDDEN_SIBLING_CALL.
- Fleet (`internal/domain/fleet/findings.go`, ADR 0004): CATALOG_KIND_MISMATCH (once per service),
  CATALOG_DRIFT (once per catalogued system with contracts), UNOWNED_RESOURCE; containers (ADR 0009, warning):
  CHART_RENDER_FAILED, CONTAINER_DRIFT (declared vs derived), INTERFACE_UNSERVED.
- Agent surfaces (ADR 0011, report-only, warning or info, never fail an import; each carries a kebab-case
  `rule` beside `code`): `agent-surface-no-authority`, `agent-write-below-l3`, `a2a-too-many-skills`,
  `a2a-skill-without-mcp-write`, `context-mcp-without-agent` (exemptions: `agentGovernance.mcpOnly` in
  `config/applications.yaml`).
- Journeys (`internal/domain/fleet/journeys.go`, ADR 0012, warning): JOURNEY_UNKNOWN_FLOW,
  JOURNEY_BROKEN_HANDOFF. A structurally invalid journey file is a build/boot error, never a finding.

## Key use cases (internal/application/usecases)

- `RequestImport` / `ScheduleImport`: queue a snapshot (idempotent on Idempotency-Key; one active
  import at a time; the periodic one when IMPORT_INTERVAL elapsed). Port: SnapshotRepository.
- `RunNextImport`: claim the oldest pending snapshot (FOR UPDATE SKIP LOCKED), fetch every source
  (SourceFetcher, BundleStore, ApplicationRegistry), build the landscape, evaluate its findings,
  project the fleet model and persist all of it in ONE transaction (`SaveCompleted`); prune beyond
  retention. A fetch error fails the snapshot and keeps the previous one as `latest`.
- `FailStale`: fail imports a crashed replica left `importing` for longer than StaleAfter (30m).
- `PushBundle`: validate and store a System Assets bundle (BundleStore), idempotent on its key.
- Reads, all over one named snapshot through ModelReader (indexed and cached per snapshot id):
  `ListSnapshots`, `GetSnapshot`, `Diff`, `ListDomains`/`GetDomain`, `ListSystems`/`GetSystem`,
  `ListServices`/`GetService`, `ListMessages`/`GetMessage`, `ListChannels`/`GetChannel`,
  `ListFlows`/`GetFlow`, `ListJourneys`/`GetJourney`, `ListEntities`/`GetEntity`, `ListOwners`/`GetOwner`, `Resources`,
  `Graph`, `ContextMap`, `Impact`, `ListFindings`, `Search`, and the architecture explorer (ADR 0015) `Briefing`,
  `Paths`, `IntegrationOptions` (`internal/domain/fleet/briefing.go`, `paths.go`, `integration.go`).
