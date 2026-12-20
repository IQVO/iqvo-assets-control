# SPEC.md — iqvo-assets-control

The agent entry point is `CLAUDE.md` (`AGENTS.md` is a symlink to it). This file is the longer description of
what iqvo-assets-control is and does, as built on `develop`. The wire contracts are `apis/openapi.yaml` (REST) and
`apis/mcp/server-card.json` (the MCP server card); the decisions are `docs/adr/0001`-`0005`. When this file and a
contract or an ADR disagree, the contract or ADR wins and this file is fixed. The repository has no documentation
site of its own; the fleet documentation is warehouse-docs (<https://iqvo.github.io/warehouse-docs/>).

## Role

iqvo-assets-control is the design-time architecture registry and map of the IQVO `warehouse-systems` fleet: a
"Kiali for design time". Kiali draws the mesh from live traffic; this draws the fleet from its CONTRACTS. It is a
platform application (`application.kind: platform`, EventCatalog domain `platform`, a Generic subdomain; ADR 0001) with two binaries, `cmd/api`
(REST API + import worker) and `cmd/mcp` (read-only MCP server, ADR 0005), and a static web UI (`web/`).

It **owns** the immutable **Snapshots** of the fleet (one per import, kept with their history and diff), the
derivation rules that turn published contracts into the fleet model, the finding rules that show where the design
drifts from itself, and the impact and search queries over one snapshot.

It **does not own** any contract it reads (it is a Conformist to the ecosystem catalog and to every repository's
System Assets bundle and `contracts/pinned.json`), it does not observe the running cluster, and it publishes and
consumes no events (no Kafka in v1, ADR 0001).

## The model (ADR 0004, EventCatalog's primitives)

Two layers. `internal/domain/landscape` derives the facts of ADR 0002 (catalog and spec copies, bundles, pins)
and `internal/domain/finding` holds the landscape's rules. `internal/domain/fleet` projects one landscape plus the
catalog's YAML front matter into the **fleet model** every read answers from:

- **Domain**: an EventCatalog domain or subdomain (wms, wes, retail-network, storefront, operator-experience,
  platform), or one `config/applications.yaml` declares; a subdomain is a Domain with a `parent`.
- **System**: one application / repository / bounded context (id = repo name), scope `internal` or `external`,
  with its classification, tier, standard level (`bundle` or `catalog`), owners, actors, services and entities.
- **Service**: ONE per system (id = the system id, ADR 0009), kind `context` for a bounded context. Its
  **interfaces** (`rest`, `events`, `mcp`, `a2a`, `web`, `worker`) keep the former per-interface service ids:
  the catalog pair `<ctx>` / `<ctx>-api` is service `<ctx>` with interfaces `<ctx>` (events) and `<ctx>-api`
  (rest). A former id answers `301` to the service until 2027-06-01.
- **Agent surface** (ADR 0010): one MCP tool or A2A skill of a system's bundle (id `<system>:<kind>:<name>`,
  kind `mcp-tool` | `a2a-skill`) with the authority level it declares (L1 read, L2 recommend, L3 act on
  approval, L4 act within an envelope, else `unknown`; never inferred), its release and the endpoint its card
  declares. It is what the registry answers "which agent can do this, at what authority" from.
- **Container** (C4): what runs a service (`application`, `worker`, `frontend`, `agent`) or a data store it owns
  (`database`, `cache`), derived from the application's Helm chart rendered in-process with warehouse-infra's
  `helm-values/` (`_platform.yaml`, `<app>.yaml`, `kind-resources/<app>.yaml`) or declared by the bundle's
  `application.yaml` `containers:`; each names the interfaces it serves.
- **Message**: `event` (id = the CloudEvents type, `catalogId` = the catalog's id), `command` or `query`. A REST
  operation is a query when its method is GET, HEAD or OPTIONS and a command otherwise; an MCP tool or A2A skill
  is a query when read-only. `catalogKind` keeps the catalog's kind when it differs.
- **Channel**: a Kafka topic (address, stream `events` | `analytics`, owner system) and the messages it transports.
- **Journey** (ADR 0012): an end-to-end business story authored in `config/journeys/<id>.yaml` (the registry's
  own config, released with it): ordered stages naming flows; every hand-off between adjacent stages is proven
  from the flows (an event one stage publishes and the next handles, or an operation one stage calls on a
  provider working in the next) or reported broken, with a health summary. Every flow lists its journeys.
- **Flow**: a business workflow of steps, derived from the bundles: interactions and subscriptions grouped by
  `business.process`, chained by their triggers.
- **Entity**: `<system>.<entity>` from the CloudEvents type's entity segment. **Owner**: a user or team of the
  catalog, named by the catalog's front matter or by the `owners` of a `config/applications.yaml` entry (resolved
  as `declared`, the way a bundle's owners are). **Actor**: a `human:<role>` or `agent:<name>` trigger of a bundle.
- **Relationship** (directed): `sends` (service -> message, optionally on a channel), `receives` (message ->
  service), `transports` (channel -> message), `contains`, `owns`, `runs` (service -> container), `triggers`
  (message -> message) and
  `dependsOn` (system -> system, one per technology). One fact found in several sources is ONE relationship whose
  `provenance` lists every source (`catalog`, `declared`, `derived`, `pinned`, in that order) and whose
  `evidence` lists every file. A system's `dependsOn` / `dependedOnBy` entries aggregate those per system pair
  and list the `messages` each carries (the events the dependent consumes from the provider, the commands and
  queries it sends the provider), derived from the `sends` / `receives` relationships whose ends name the same
  technology; the loader re-derives them, so snapshots stored before the field have them too.

On top of EventCatalog: **Snapshot** (history and diff), **Provenance** and **Evidence** on every relationship,
**Finding** (drift) and **Impact**. Graph lenses (`all`, `domains`, `systems`, `services`, `teams`,
`message-flow`), the Resources table, the context map, impact, diff and search are pure functions over an
`Index` of one model.

## Guarantees

1. A completed snapshot never changes; every read names a snapshot (`?snapshot=`, default `latest` = the newest
   completed one) and answers the snapshot it read.
2. An import writes the whole fleet model and its findings in ONE transaction (`SaveCompleted`); a reader never
   sees half an import, and a failed import leaves the previous snapshot as `latest`.
3. Every source is resolved to a commit SHA recorded in the snapshot; the map is reproducible from versioned files.
4. Sources are read by evaluating or decoding them, never by regex: `catalog.contexts.mjs` with goja, YAML and
   JSON with decoders, catalog Markdown by its front matter only.
5. Event derivation mirrors the ecosystem's orphan sensor `scripts/check-orphan-events.mjs`, so ORPHAN counts are
   comparable with `node scripts/check-orphan-events.mjs --json`.
6. `cmd/mcp` is read-only: every tool is authority L1, calls the same use case as the REST route beside it, and
   runs on a pool whose every statement is READ ONLY.

## Findings

Landscape (`internal/domain/finding`, ADR 0002): `ORPHAN_EVENT` (warning), `ORPHAN_EVENT_REASONED` (info),
`DANGLING_SUBSCRIPTION` (warning), `CROSS_ORG_EVENT` (error), `MISSING_BUNDLE` (info),
`UNDECLARED_DEPENDENCY` (info), `UNRESOLVED_INTERACTION` (warning), `FORBIDDEN_SIBLING_CALL` (error).
Fleet (`internal/domain/fleet/findings.go`, ADR 0004): `CATALOG_KIND_MISMATCH` (info, once per service),
`CATALOG_DRIFT` (warning, once per catalogued system with contracts), `UNOWNED_RESOURCE` (info).
Containers (`internal/domain/fleet/containers.go`, ADR 0009): `CHART_RENDER_FAILED` (warning, a chart that
cannot be fetched or rendered; the import completes), `CONTAINER_DRIFT` (warning, declared vs derived),
`INTERFACE_UNSERVED` (warning, an interface no known container serves).
Agent surfaces (`internal/domain/fleet/agent_findings*.go`, ADR 0011, report-only, each carries a kebab-case `rule`):
`AGENT_SURFACE_NO_AUTHORITY` (warning), `AGENT_WRITE_BELOW_L3` (warning, info on a name-only signal),
`A2A_TOO_MANY_SKILLS` (warning), `A2A_SKILL_WITHOUT_MCP_WRITE` (warning, info on an undeclared name pairing),
`CONTEXT_MCP_WITHOUT_AGENT` (info; `agentGovernance.mcpOnly` in `config/applications.yaml` exempts the MCP-only contexts).
Filter by `rule` (an id or a prefix: `agent-`, `a2a-`, `context-`) on REST and MCP.
Journeys (`internal/domain/fleet/journeys.go`, ADR 0012, warning): `JOURNEY_UNKNOWN_FLOW` (a stage names a flow
the snapshot lacks), `JOURNEY_BROKEN_HANDOFF` (no proof between two adjacent stages). A structurally invalid
journey file is not a finding: it fails the parser's unit test and refuses the boot.

## Process

`cmd/api`: load the configuration (refuses to boot without `DATABASE_URL`), run the migrations, open the pool,
serve REST on `HTTP_ADDR`, and run the import worker until SIGINT/SIGTERM. The worker wakes every
`IMPORT_POLL_INTERVAL`: it fails imports left `importing` for longer than 30 minutes, queues the periodic import
when no import is active and the newest completed snapshot is older than `IMPORT_INTERVAL` (at boot when none
exists; a failed import is retried after a 15-minute backoff), then runs every queued import (claim with
`FOR UPDATE SKIP LOCKED`, so several replicas are safe; one import at a time; a 15-minute timeout per import).
SIGTERM drains HTTP for at most 20 s, then waits for the worker's current pass. `/healthz` is liveness,
`/readyz` pings the pool. It also parses the embedded `config/applications.yaml` and `config/journeys/*.yaml`
(ADR 0012) and refuses to boot on an invalid file.

`cmd/mcp`: load the configuration (refuses to boot without `MCP_SERVER_VERSION` or `DATABASE_URL`), run the
migrations, open a READ ONLY pool, and serve Streamable HTTP (stateless) at `/mcp` and `/` with `/healthz` and
`GET /.well-known/mcp-server-card`. Twenty-eight tools, resource templates
(`iqvo-assets-control://systems/{systemId}`, `.../specifications/{kind}`) and one prompt (`assess_change_impact`); the table is in `README.md`.

| Variable (`cmd/api`) | Default | Meaning |
| --- | --- | --- |
| `DATABASE_URL` | required | PostgreSQL DSN; the binary never falls back to an in-memory store |
| `MIGRATIONS_DATABASE_URL` | `DATABASE_URL` | the role that runs `migrations/` at boot |
| `HTTP_ADDR` | `:8080` | REST listen address |
| `IMPORT_INTERVAL` | `1h` | periodic import; `0` = only on request, even the first one |
| `IMPORT_POLL_INTERVAL` | `5s` | how often the worker looks for queued imports |
| `SNAPSHOT_RETENTION` | `50` | completed snapshots kept |
| `ECOSYSTEM_REPOSITORY` / `ECOSYSTEM_REF` | `IQVO/ecosystem` / `develop` | the catalog repository and its ref |
| `GITHUB_ORG` | `IQVO` | the organisation scanned for bundles and pins |
| `GITHUB_TOKEN` | none | optional; raises the GitHub API rate limit |
| `GITHUB_API_URL` / `GITHUB_RAW_URL` | GitHub | overridden only by tests |

| Variable (`cmd/mcp`) | Default | Meaning |
| --- | --- | --- |
| `MCP_ADDR` | `:8090` | MCP listen address |
| `MCP_SERVER_VERSION` | required | `serverInfo.version` and the server card's version |
| `DATABASE_URL` | required | PostgreSQL, read through a READ ONLY pool |
| `MIGRATIONS_DATABASE_URL` | `DATABASE_URL` | the role that runs `migrations/` at boot |

## Surfaces

- **REST v1** (`apis/openapi.yaml`, OpenAPI 3.0.3): snapshots (list, request, get, diff), system-bundles (push),
  domains, systems, services, messages, channels, flows, journeys, entities, owners, resources, graph (lenses),
  context-map, impact, findings, search. RFC 9457 problems; `Idempotency-Key` on both POSTs. Kong serves it at
  `/api/iqvo-assets-control`. The route -> use case table is `.claude/rules/rest-api.md`. Resource model
  (ADR 0006): sub-resources under `/v1/{collection}/{id}` (relationships, impact, context-map and the
  sub-collections), opt-in cursor pagination (`limit` + `cursor`), strict `400 invalid-parameter`, strong
  ETags with immutable caching of pinned reads, absolute links; `/v1/impact`, `/v1/context-map` and
  `/v1/resources/{type}/{id}` are deprecated (Sunset 2027-06-01) with a `successor-version` Link.
- **MCP** (`cmd/mcp`, ADR 0005, amended by ADR 0007): read parity with REST (every read tool authority L1)
  plus ONE write, `request_snapshot_refresh` (L3, the same use case as `POST /v1/snapshots`, attributed with
  `initiated_by`); no auth, behind the Agent Router at `/api/mcp/iqvo-assets-control` (rewritten to `/mcp`).
- **A2A** (`cmd/a2a`, ADR 0010): the registry as a read-only agent, two L1 skills (`find_capability`,
  `assess_change_impact`) over the same use cases; MCP adds `find_capability` and `list_agent_surfaces`
  (L1), REST `GET /v1/agent-surfaces`. No auth, behind the Agent Router at `/api/a2a/iqvo-assets-control`.
- **Decision records** (ADR 0016): the `docs/adr` of every repository, read at the import's commits and filed under its
  system or the fleet; REST `GET /v1/decisions[/{id}[/text]]`, MCP `list_decisions` and `get_decision`, and in the UI a
  Decisions tab and section on the system and service pages, `/decisions`, and the record page beside the system's
  OpenAPI, AsyncAPI, MCP and A2A pages.
- **Web UI** (`web/`, React + Vite; sigma.js WebGL for the architecture graph, Cytoscape for flow diagrams): the EventCatalog-structured screens over the REST contract; its
  types are generated from `apis/openapi.yaml`. nginx, served by the web gateway at `/assets-control/`, never
  through Kong. `web/README.md`.

## Packaging

One Go image builds every `cmd/*` (api, mcp and a2a); the web image is built from `web/Dockerfile`. The chart
`charts/iqvo-assets-control/` renders the api, optional mcp and a2a Deployments and an optional web Deployment (all
default off) with their Gateway API routes (Kong for the api, the Agent Router for mcp and a2a, none for the UI).
`docker-compose.yml` runs the whole application on one machine. Operations: `docs/operations/runbook.md`.
The packaging record for the first release is `docs/before-first-release.md`.

## Disclaimer

This project is a domain-driven design study. It is not associated with, endorsed by or affiliated with any company,
and it uses no company's code, data, logos or trademarks. All names, figures and examples are illustrative or
synthetic.
