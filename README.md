# iqvo-assets-control

`iqvo-assets-control` is the design-time architecture registry and map of the IQVO
[warehouse-systems](https://github.com/IQVO) fleet: a "Kiali for design time". It imports every
published contract from GitHub (the ecosystem catalog and its OpenAPI/AsyncAPI copies, each repository's
System Assets bundle `system/<version>/`, and each consumer's `contracts/pinned.json`) into immutable
**Snapshots** of the fleet in [EventCatalog](https://www.eventcatalog.dev)'s primitives: domains,
systems, services, messages (events, commands, queries), channels, flows, entities and owners, the
relationships between them (each with every provenance that proves it and its evidence), and the
drift findings over them.
It owns the snapshots, the derivation rules and the finding rules. It does **not** own any contract it
reads (it is a Conformist to the ecosystem catalog and to every repository's published contracts), it
does not observe runtime traffic, and it publishes and consumes no events. Strategic classification:
Generic; `application.kind: platform`, domain `platform`.

## Disclaimer

This project is a domain-driven design study. It is not associated with, endorsed by or affiliated with any company, and it uses no company's code, data, logos or trademarks. All names, figures and examples are illustrative or synthetic.

## Documentation

This repository has no docs site of its own yet; the fleet documentation lives in warehouse-docs
(<https://iqvo.github.io/warehouse-docs/>).

| Page | Where |
|---|---|
| Bounded context, ubiquitous language, context map | [ADR 0001](docs/adr/0001-iqvo-assets-control-bounded-context.md) |
| Sources and derivation rules, finding rules | [ADR 0002](docs/adr/0002-sources-and-derivation-rules.md) |
| Snapshot persistence and import queue | [ADR 0003](docs/adr/0003-snapshot-persistence-and-import-queue.md) |
| The fleet in EventCatalog's primitives | [ADR 0004](docs/adr/0004-eventcatalog-model.md) |
| Domain model for agents | [.claude/rules/domain-model.md](.claude/rules/domain-model.md) |
| REST routes and errors | [.claude/rules/rest-api.md](.claude/rules/rest-api.md), [apis/openapi.yaml](apis/openapi.yaml) |
| REST resource model: sub-resources, pagination, caching, deprecation | [ADR 0006](docs/adr/0006-rest-resource-model.md) |
| The MCP server | [ADR 0005](docs/adr/0005-read-only-mcp-server.md), [ADR 0007](docs/adr/0007-mcp-read-parity-and-snapshot-refresh.md), [MCP server](#mcp-server) |
| Specification documents per system (storage, REST, MCP, viewer pages, CSP nonce) | [ADR 0008](docs/adr/0008-specification-documents.md) |
| One service per bounded context, its interfaces, and its containers rendered from Helm charts | [ADR 0009](docs/adr/0009-services-and-containers.md) |
| The estate's agent registry: agent surfaces, `find_capability`, the read-only A2A agent | [ADR 0010](docs/adr/0010-agent-registry.md), [A2A agent](#a2a-agent) |
| Agent-surface governance findings (no authority, write below L3, too many skills, A2A write without MCP write, MCP without agent), report-only | [ADR 0011](docs/adr/0011-agent-surface-governance-findings.md) |
| The Agent console: the browser talks A2A to the fleet's agents through the deployment's agent edge | [ADR 0014](docs/adr/0014-agent-console.md), [Agent console](#agent-console) |
| The architecture explorer: briefing, connection paths, integration options (REST, MCP, A2A) | [ADR 0015](docs/adr/0015-architecture-explorer.md), [API](#api) |
| The longer description (role, model, guarantees, both binaries) | [SPEC.md](SPEC.md) |
| Operations: deploy, probes, imports, rollback | [docs/operations/runbook.md](docs/operations/runbook.md) |
| Packaging record that gates the first release | [docs/before-first-release.md](docs/before-first-release.md) |
| The web UI | [web/README.md](web/README.md), [Web UI](#web-ui) |
| Harness sensors | [HARNESS.md](HARNESS.md) |
| What the harness evals measured, and on which repository | [EVALS.md](EVALS.md) |
| Incident log (fleet-shared, one file for every repository) | [INCIDENTS.md](INCIDENTS.md) |

## Architecture

Hexagonal, enforced by `internal/architecture/architecture_test.go` (`make arch-test`):

```
cmd/api                          wiring: REST server + import worker
cmd/mcp                          wiring: the read-only MCP server (Streamable HTTP, stateless, :8090)
cmd/a2a                          wiring: the read-only A2A agent (JSON-RPC over HTTP, stateless, :8093)
internal/domain/landscape        derivation layer (catalog + specs, bundles, pins): apps, assets, relations
internal/domain/fleet            the EventCatalog model, lenses, Resources, context map, impact, diff, search
internal/domain/snapshot         the Snapshot aggregate (pending -> importing -> completed | failed)
internal/domain/finding          table-driven finding rules
internal/domain/bundle           pushed System Assets bundles (validated, immutable)
internal/application/ports       SnapshotRepository, ModelReader, SourceFetcher, BundleStore, Clock, IDs
internal/application/usecases    import, push, and every read
internal/adapters/inbound/http   REST (net/http ServeMux, problem+json)
internal/adapters/inbound/mcp    MCP tools, resource, prompt and server card (official MCP Go SDK)
internal/adapters/inbound/a2a    the A2A agent: Agent Card and the two L1 skills (a2a-go v2)
internal/adapters/outbound/github    ecosystem tarball (catalog front matter streamed), goja catalog, bundles, pins
internal/adapters/outbound/postgres  pgx v5, golang-migrate migrations/, SKIP LOCKED job claim, retention,
                                     the READ ONLY pool of cmd/mcp and cmd/a2a
internal/adapters/outbound/appconfig config/applications.yaml: the non-context applications and domains, owners included;
                                     config/journeys/*.yaml: the journeys (ADR 0012), parsed strictly
web/                             the web UI (React, Vite, sigma.js WebGL graph); src/api/types.ts is GENERATED from apis/openapi.yaml
apis/                            openapi.yaml (REST v1), mcp/server-card.json
migrations/                      golang-migrate SQL, run at boot by every binary
charts/iqvo-assets-control/      the Helm chart: api, optional mcp, a2a, web (see Helm chart)
```

A cmd/ binary never imports the in-memory test double (`TestRuntimeBinaryHasNoInMemoryAdapters`).

## Integration

No Kafka in v1: no topic, no CloudEvents published or consumed (ADR 0001). The service reads GitHub
over HTTPS only:

| Source | What | Becomes |
|---|---|---|
| `IQVO/ecosystem` tarball at `ECOSYSTEM_REF` | `catalog.contexts.mjs` (evaluated with goja), `specs/<ctx>/asyncapi.yaml`, `openapi*.yaml`, `specs/no-consumer-reasons.yaml` | domains, systems, event types, `derived` relationships |
| the same tarball | the YAML front matter of `domains/**/index.mdx`, services, events/queries/commands (with `versioned/`), `channels/`, `users/`, `teams/`, `flows/` | services, catalog ids and versions, owners, channels, catalog flows, `catalog` relationships |
| every `IQVO/<repo>` | highest-SemVer `system/<version>/` bundle | the system's services and messages, derived flows, actors, `declared` relationships |
| every `IQVO/<repo>` | `contracts/pinned.json` | `pinned` relationships |
| every `IQVO/<repo>` with `charts/<repo>/` (at the bundle's release tag) + `PLATFORM_REPOSITORY` `helm-values/` at `PLATFORM_REF` | the chart rendered in-process with `_platform.yaml`, `<repo>.yaml`, `kind-resources/<repo>.yaml` | the service's containers, `derived` (ADR 0009) |
| `POST /v1/system-bundles` | a pushed bundle | outranks the GitHub bundle of the same application when newer |

The CloudEvents type rule mirrors the ecosystem orphan sensor: in
`com.warehouse.wms.product-master.product.ProductClassified` the segment after the org names the
producing context, and a type is produced by the owner of the channel it is declared on.

## Running it

### Docker Compose (the whole application)

`docker-compose.yml` runs everything on one machine: Postgres, `api`, `mcp`, `a2a`, the `web` UI, and an
`edge` nginx that stands in for the cluster's web gateway, Kong and the Agent Router on one origin
(`deploy/compose/edge.conf`).

```bash
GITHUB_TOKEN=$(gh auth token) docker compose up -d --wait           # released images (IAC_VERSION, default v0.1.14)
GITHUB_TOKEN=$(gh auth token) IAC_VERSION=local docker compose up -d --wait --build   # built from this checkout
open http://localhost:8088/assets-control/                         # UI; the first import runs at boot
curl localhost:8088/api/iqvo-assets-control/v1/snapshots           # REST, as Kong exposes it
curl localhost:8090/.well-known/mcp-server-card                    # MCP (Streamable HTTP at /mcp)
curl localhost:8088/api/a2a/iqvo-assets-control/.well-known/agent-card.json   # A2A, as the Agent Router exposes it
docker compose down        # add -v to drop the database volume
```

| Port (localhost only) | What |
|---|---|
| 8088 (`IAC_PORT`) | edge: `/assets-control/` UI, `/api/iqvo-assets-control/` REST, `/api/a2a/iqvo-assets-control` A2A |
| 8090 | MCP server |
| 18080 | api, direct |
| 5434 | Postgres (`iqvo`/`iqvo`, database `iqvo_assets_control`) |

`GITHUB_TOKEN` is optional but one import needs more than GitHub's 60 anonymous calls per hour. Other knobs:
`IMPORT_INTERVAL`, `ECOSYSTEM_REPOSITORY`, `ECOSYSTEM_REF`, `GITHUB_ORG`, `SNAPSHOT_RETENTION`, `MCP_SERVER_VERSION`.
The cluster deployment is the Helm chart in `charts/iqvo-assets-control/` (k3s, via warehouse-infra); see
[Helm chart](#helm-chart).

### From source (api only)

```bash
docker run -d --rm --name iac-pg -e POSTGRES_PASSWORD=pg -p 55432:5432 postgres:17
DATABASE_URL=postgres://postgres:pg@localhost:55432/postgres?sslmode=disable \
  GITHUB_TOKEN=$(gh auth token) IMPORT_INTERVAL=0 HTTP_ADDR=:18080 go run ./cmd/api
curl -XPOST localhost:18080/v1/snapshots
docker stop iac-pg
```

### Configuration (`cmd/api`)

| Variable | Default | Meaning |
|---|---|---|
| `DATABASE_URL` | (required) | PostgreSQL; the binary refuses to boot without it |
| `MIGRATIONS_DATABASE_URL` | `DATABASE_URL` | the role that runs migrations/ at boot |
| `HTTP_ADDR` | `:8080` | REST listen address |
| `IMPORT_INTERVAL` | `1h` | periodic import; `0` = only on request |
| `IMPORT_POLL_INTERVAL` | `5s` | how often the worker looks for queued imports |
| `SNAPSHOT_RETENTION` | `50` | completed snapshots kept |
| `ECOSYSTEM_REPOSITORY` | `IQVO/ecosystem` | the catalog repository |
| `ECOSYSTEM_REF` | `develop` | its branch |
| `PLATFORM_REPOSITORY` | `<GITHUB_ORG>/warehouse-infra` | the platform repository whose `helm-values/` the charts render with (ADR 0009) |
| `PLATFORM_REF` | `develop` | its branch |
| `GITHUB_ORG` | `IQVO` | the organisation scanned for bundles and pins |
| `GITHUB_TOKEN` | (none) | optional; raises the GitHub rate limit (60/h unauthenticated is too few for a full import) |
| `GITHUB_API_URL`, `GITHUB_RAW_URL` | GitHub | overridden only by tests |

### Configuration (`cmd/mcp`)

| Variable | Default | Meaning |
|---|---|---|
| `MCP_ADDR` | `:8090` | MCP listen address |
| `MCP_SERVER_VERSION` | (required) | `serverInfo.version` and the server card's version (the chart version) |
| `DATABASE_URL` | (required) | PostgreSQL: every read through a pool whose every statement is READ ONLY, and `request_snapshot_refresh` through a second, read-write pool used only by the import queue |
| `MIGRATIONS_DATABASE_URL` | `DATABASE_URL` | the role that runs migrations/ at boot |

## MCP server

`cmd/mcp` ([ADR 0005](docs/adr/0005-read-only-mcp-server.md), amended by
[ADR 0007](docs/adr/0007-mcp-read-parity-and-snapshot-refresh.md)) serves the registry to agents over
Streamable HTTP (stateless, no session) at `/mcp` (and `/`), with `/healthz` and the MCP Server Card at
`GET /.well-known/mcp-server-card` (`com.iqvo.platform/iqvo-assets-control`, committed copy
[apis/mcp/server-card.json](apis/mcp/server-card.json); it lists no tools, those come from `tools/list`).
Every read tool is read-only, authority L1, answers from the latest completed snapshot unless `snapshot`
names another, and calls the same use case as the REST route beside it; lists page with `limit` +
`cursor` like REST. The ONE write is `request_snapshot_refresh` (L3):

| Tool | Arguments | Use case (REST) |
|---|---|---|
| `list_domains` | `snapshot?` | `ListDomains` (`GET /v1/domains`) |
| `list_systems` | `domain?`, `scope?`, `q?`, `snapshot?` | `ListSystems` (`GET /v1/systems`) |
| `get_system` | `id`, `snapshot?` | `GetSystem` (`GET /v1/systems/{id}`) |
| `get_service` | `id`, `snapshot?` | `GetService` (`GET /v1/services/{id}`) |
| `get_message` | `id`, `version?`, `snapshot?` | `GetMessage` (`GET /v1/messages/{id}`) |
| `list_channels` | `snapshot?` | `ListChannels` (`GET /v1/channels`) |
| `get_flow` | `id`, `snapshot?` | `GetFlow` (`GET /v1/flows/{id}`) |
| `find_producers` | `message_id`, `snapshot?` | `GetMessage` -> its producers |
| `find_consumers` | `message_id`, `snapshot?` | `GetMessage` -> its consumers |
| `get_resources` | `type`, `id`, `snapshot?` | `Resources` (`GET /v1/resources/{type}/{id}`) |
| `get_impact` | `target`, `depth?`, `snapshot?` | `Impact` (`GET /v1/impact`) |
| `list_findings` | `severity?`, `code?`, `system?`, `snapshot?` | `ListFindings` (`GET /v1/findings`) |
| `search` | `q`, `snapshot?` | `Search` (`GET /v1/search`) |
| `list_resources` | `collection`, filters (`domain?`, `system?`, `service?`, `channel?`, `scope?`, `kind?`, `severity?`, `code?`, `q?`), `limit?`, `cursor?`, `snapshot?` | `List*` / `ListSnapshots` (`GET /v1/{collection}`) |
| `get_resource` | `collection`, `id`, `version?`, `snapshot?` | `Get*` / `GetSnapshot` (`GET /v1/{collection}/{id}`) |
| `list_related` | `collection`, `id`, `relation`, filters, `limit?`, `cursor?`, `snapshot?` | `Relationships`, `SystemServices`, `SystemFindings`, `DomainSystems`, `OwnerSystems`, `ChannelMessages`, `ServiceContainers`, `ServiceInterfaces`, `MessageVersions` / `Producers` / `Consumers` (`GET /v1/{collection}/{id}/{relation}`) |
| `get_context_map` | `system_id`, `snapshot?` | `ContextMap` (`GET /v1/systems/{id}/context-map`) |
| `get_graph_summary` | `lens?`, `focus?`, `depth?`, `detail?`, `types?`, `provenance?`, `streams?`, `top?`, `snapshot?` | `Graph` (`GET /v1/graph`), summarised |
| `diff_snapshots` | `snapshot_id`, `against?` | `Diff` (`GET /v1/snapshots/{id}/diff`) |
| `request_snapshot_refresh` (L3, write) | `idempotency_key`, `initiated_by?` | `SnapshotRequester.RequestImportInitiatedBy` (`POST /v1/snapshots`) |
| `list_specifications` | `system_id`, `snapshot?` | `ListSpecifications` (`GET /v1/systems/{id}/specifications`) |
| `get_specification` | `system_id`, `kind`, `source?`, `path?`, `snapshot?` | `GetSpecification` (`GET /v1/systems/{id}/specifications/{kind}`; JSON text, capped at 128 KiB) |
| `list_containers` | `system?`, `service?`, `kind?`, `snapshot?` | `ListContainers` (`GET /v1/containers`, ADR 0009) |
| `get_container` | `id`, `snapshot?` | `GetContainer` (`GET /v1/containers/{id}`) |
| `find_capability` | `q`, `kind?`, `max_authority?`, `limit?`, `snapshot?` | `FindCapability` (ranked agent surfaces, ADR 0010) |
| `list_agent_surfaces` | `context?`, `kind?`, `authority?`, `system?`, `q?`, `limit?`, `cursor?`, `snapshot?` | `ListAgentSurfaces` (`GET /v1/agent-surfaces`, ADR 0010) |
| `list_decisions` | `system?`, `collection?`, `scope?`, `status?`, `q?`, `limit?`, `cursor?`, `snapshot?` | `ListDecisions` (`GET /v1/decisions`, ADR 0016) |
| `get_decision` | `id`, `snapshot?` | `GetDecisionText` (`GET /v1/decisions/{id}` and `/text`; Markdown capped at 128 KiB) |
| `list_journeys` | `limit?`, `cursor?`, `snapshot?` | `ListJourneys` (`GET /v1/journeys`, ADR 0012) |
| `get_journey` | `id`, `snapshot?` | `GetJourney` (`GET /v1/journeys/{id}`, ADR 0012) |
| `get_briefing` | `type`, `id`, `snapshot?` | `Briefing` (`GET /v1/resources/{type}/{id}/briefing`, ADR 0015) |
| `find_path` | `from`, `to` (`<type>:<id>`), `max_hops?`, `snapshot?` | `Paths` (`GET /v1/paths`, ADR 0015) |
| `get_integration_options` | `provider`, `consumer?`, `snapshot?` | `IntegrationOptions` (`GET /v1/systems/{id}/integration-options`, ADR 0015) |

Resource templates `iqvo-assets-control://systems/{systemId}` and `iqvo-assets-control://systems/{systemId}/specifications/{kind}`; prompts `assess_change_impact(target)` and `explore_element(type, id)` (ADR 0015).
Errors use the REST codes (`system-not-found`, `snapshot-not-found`, `invalid-parameter`, ...). The
registry is pinned by `internal/adapters/inbound/mcp/testdata/tool_registry.golden.json`. No auth, like
every fleet endpoint; the chart's mcp component is off by default and routed through the Agent Router
([MCP deployment](#mcp-deployment)).

## A2A agent

`cmd/a2a` ([ADR 0010](docs/adr/0010-agent-registry.md)) is the registry's read-only Agent2Agent agent (JSON-RPC over
HTTP, stateless) at `/` and `/a2a` on `:8093`, with `/healthz` and the Agent Card at
`GET /.well-known/agent-card.json`. Six L1 skills (ADR 0010, [ADR 0015](docs/adr/0015-architecture-explorer.md)),
called with a data part `{"skill": ..., "arguments": {...}}` (camelCase arguments, unknown ones refused) and answered
with `{skill, data | problem}` plus a one-line text summary. Every answer is computed from the snapshot (no language model):

| Skill | Arguments | Use case |
|---|---|---|
| `find_capability` | `q`, `kind?`, `maxAuthority?`, `limit?`, `snapshot?` | `FindCapability`: which MCP tool or A2A skill can do it, at what declared authority, behind which address |
| `assess_change_impact` | `target` (`<type>:<id>`), `depth?`, `snapshot?` | `Impact`: the dependents of a target, with distance and proof |
| `explain_element` | `target` (`<type>:<id>`), `snapshot?` | `Briefing`: what the element is and how it fits (summary, facts, upstream, downstream, impact, findings, flows, suggested follow-ups); `data.briefing` |
| `trace_connection` | `from`, `to` (`<type>:<id>`), `maxHops?`, `snapshot?` | `Paths`: up to 3 shortest paths between their systems, dependency chains first (`kind: dependency`), else shared-neighbour paths (`kind: related`), hop by hop with direction and messages; `data.paths` |
| `plan_integration` | `provider`, `consumer?`, `snapshot?` | `IntegrationOptions`: the provider's events, operations and agent surfaces, what the consumer already uses, recommendations; `data.integration` |
| `search_catalog` | `q`, `type?`, `limit?` (1-50, default 10), `snapshot?` | `Search`: elements whose id or name contains q, best first; `data.search` |

It has no write use case, no publisher and no import queue, and reads through a READ ONLY pool. No auth, like
every fleet endpoint.

### Configuration (`cmd/a2a`)

| Variable | Default | Meaning |
|---|---|---|
| `A2A_ADDR` | `:8093` | A2A listen address |
| `A2A_AGENT_URL` | (required) | the absolute http(s) URL of the agent's JSON-RPC endpoint, advertised on the Agent Card |
| `SERVICE_VERSION` | (required) | the Agent Card's version (the chart version) |
| `DATABASE_URL` | (required) | PostgreSQL, every statement READ ONLY |
| `MIGRATIONS_DATABASE_URL` | `DATABASE_URL` | the role that runs migrations/ at boot |

## Agent console

`/agents` in the web UI ([ADR 0014](docs/adr/0014-agent-console.md), sidebar section Live) lists every A2A agent of
the snapshot plus this registry's own, with whether it answers in this deployment, and opens a conversation with
one: the browser sends A2A 1.0 JSON-RPC messages with the official `@a2a-js/sdk` to `<a2aBaseUrl>/<system>`, the
deployment's agent edge, never to the in-cluster address a card advertises. A skill pre-fills its card example; a
skill that declares L3, L4 or no authority asks for a confirmation before the message leaves (the fleet has no
auth, so that confirmation is the human approval). No backend relays the calls.

| Deployment | `a2aBaseUrl` | Edge |
|---|---|---|
| Docker Compose (and the public VPS copy) | `/api/a2a` (the image's `config.json`) | the Compose `edge`, same origin: only this registry's agent runs there |
| k3s | `http://localhost:8010/api/a2a` (chart `web.config.a2aBaseUrl`) | the Agent Router; it grants CORS to the UI origin, the chart adds the origin to `connect-src` |

## Web UI

`web/` is the browser map of one snapshot, structured as EventCatalog is: Overview, Architecture graph
(sigma.js WebGL, the graph lenses), Domains, Systems, Services, Events / Commands / Queries, Channels, Flows,
Entities, Owners, Impact, Findings, Snapshots (history and diff). It is a static single-page application
(React, Vite) that calls only the REST API above; its TypeScript types are generated from
`apis/openapi.yaml` (`npm run gen:types`; CI fails when `src/api/types.ts` differs from the spec). It
ships as its own image, `ghcr.io/iqvo/iqvo-assets-control-web` (nginx-unprivileged, security headers,
a `/healthz`), is configured at start-up by a `/config.json` (`apiBaseUrl`, optional `catalogOrigin`),
and is served by warehouse-infra's web gateway under `/assets-control/`, never through Kong. Commands,
the mock mode and the design notes: [web/README.md](web/README.md).

Every element carries a sparkle **Ask** icon ([ADR 0015](docs/adr/0015-architecture-explorer.md)): resource page
headers, catalog list rows, the graph's focused node, search results and findings. It opens the Ask panel
(`?ask=<type>:<id>`, linkable): the browser asks this registry's own A2A agent for the element's briefing, then
offers question chips per element type (impact, how to integrate, how it is connected to a picked element, who
produces and consumes it, similar elements, the agent tools that touch it); free text runs a catalog search. Every
answer is computed from the snapshot and rendered as links; there is no language model. The icon is absent when the
deployment names no agent edge (`a2aBaseUrl`).

## Observability

The fleet standard v2 ([ADR 0017](docs/adr/0017-fleet-observability-standard-v2.md)): all three binaries
export traces and metrics over OTLP/gRPC and write slog JSON with `trace_id`/`span_id` at `LOG_LEVEL`. HTTP
requests (probes excluded), GitHub calls, PostgreSQL statements (never bound values), each import
(`snapshot.import`), MCP tool calls and A2A skills are spans. Business counters:
`assets_control.snapshot.imports` and `assets_control.bundle.pushes` (`outcome`, `reason`). Configure with
`OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_SERVICE_NAME`, `OTEL_TRACES_SAMPLER`, `SERVICE_VERSION`, `ENVIRONMENT`
(chart: `otel.*`, `environment`, `logLevel`). `/healthz` is liveness, `/readyz` pings PostgreSQL. The web pod
(static nginx) emits no telemetry. The chart's `kongPlugins` (`prometheus`, `opentelemetry`, `cors`) are off by
default and warehouse-infra's values switch them on for the REST route.

## API

Spec: [apis/openapi.yaml](apis/openapi.yaml) (OpenAPI 3.0.3, linted with the fleet REST guideline
ruleset). Routes: snapshots (list, request, get, diff), system-bundles (push), domains, systems,
services, messages, channels, flows, entities, owners, resources (the Resources table), graph (lenses),
context-map, impact, findings, search, agent-surfaces (the MCP tools and A2A skills of the bundles with their
declared authority, `GET /v1/agent-surfaces`, ADR 0010), decisions (the `docs/adr` records of every repository with their
status and text, `GET /v1/decisions`, [ADR 0016](docs/adr/0016-decision-records.md)), journeys (end-to-end stories over the flows with their
hand-offs proven, `GET /v1/journeys`, [ADR 0012](docs/adr/0012-journeys.md); authored in
[config/journeys/](config/journeys/README.md)), and the architecture explorer
([ADR 0015](docs/adr/0015-architecture-explorer.md)): `GET /v1/resources/{type}/{id}/briefing` (what an element is
and how it fits), `GET /v1/paths?from=<type>:<id>&to=<type>:<id>&maxHops=` (how two elements are connected) and
`GET /v1/systems/{id}/integration-options?consumer=` (how to integrate with a system); every read takes `?snapshot=`
(default `latest`).
Each system's specification documents (OpenAPI, AsyncAPI, MCP server card and primitives, A2A agent card;
stored per snapshot, content-addressed, checked against the bundle's SHA256SUMS) are
`GET /v1/systems/{id}/specifications` and `.../specifications/{kind}` ([ADR 0008](docs/adr/0008-specification-documents.md)).
A service is one bounded context with its interfaces (`GET /v1/services/{id}/interfaces`: rest, events, mcp,
a2a) and its containers (`GET /v1/containers`, `/v1/containers/{id}`, `/v1/services/{id}/containers`), derived
from each application's Helm chart rendered in-process with warehouse-infra's values; a former per-interface
service id (`<ctx>-api`, `-mcp`, `-a2a`) answers `301` to its service until the Sunset, 2027-06-01
([ADR 0009](docs/adr/0009-services-and-containers.md)).
Errors are RFC 9457 problem+json; POSTs honour `Idempotency-Key`. Unauthenticated, like every fleet
endpoint. The full route -> use case table: [.claude/rules/rest-api.md](.claude/rules/rest-api.md).

## Helm chart

`charts/iqvo-assets-control/` renders the api Deployment (REST plus the import worker; more than one
replica is safe because the worker claims imports with `FOR UPDATE SKIP LOCKED`), its Service, a
ConfigMap, a Secret for the database and the default-off Gateway API route. PostgreSQL is mandatory: the
chart refuses to render without a database. In the cluster `DATABASE_URL`, `MIGRATIONS_DATABASE_URL` and
`GITHUB_TOKEN` are read from Secrets (`database.existingSecret`, `github.existingSecret`), as
warehouse-infra's values set them; the `database.url` literal is for a throwaway cluster. The pod runs
as a non-root user with a read-only root filesystem, no privilege escalation and no capabilities; the
termination grace period is 45 s (HTTP drains for 20 s, then the worker's current pass; the chart
refuses less than 30). The images are `ghcr.io/iqvo/iqvo-assets-control` (one image, every binary) and
`ghcr.io/iqvo/iqvo-assets-control-web`; CI tags both `latest`, `<short sha>` and, per release, `v<version>`
(the release notes name them). The chart's default `image.tag` (empty) is `v` + its `appVersion`, i.e. the
released image: `ghcr.io/iqvo/iqvo-assets-control:0.1.0` (no `v`) is the Helm chart itself, which the
`release` job pushes to `oci://ghcr.io/iqvo` under the same name, so the bare `<version>` tag must never be
deployed; warehouse-infra pins a short-SHA tag instead.

| Route | Gateway | Path | To |
|---|---|---|---|
| REST | Kong | `/api/iqvo-assets-control` (prefix stripped) | api `:8080` |
| MCP | Agent Router | `/api/mcp/iqvo-assets-control` (rewritten to `/mcp`) | mcp `:8090` |
| A2A | Agent Router | `/api/a2a/iqvo-assets-control` (rewritten to `/`) | a2a `:8093` |
| Web UI | web gateway (warehouse-infra, outside the chart) | `/assets-control/` | web `:80` -> `:8080` |

`gatewayApi.enabled` needs `gatewayApi.parentRefs` (the Kong Gateway of the cluster). The Kong plugins
(`cors`, `opentelemetry`, `prometheus`) are namespace-scoped KongPlugins attached to the REST route only;
the chart refuses an enabled `cors` without an exact origin and an enabled `opentelemetry` without a
traces endpoint. `helm lint` and the chart tests (`charts/iqvo-assets-control/tests/`: render, service
selectors, Kong configuration) run in CI as `helm-lint` and `chart-tests`.

### MCP deployment

`mcp.enabled` adds the `cmd/mcp` Deployment (default off). `mcp.serverVersion` is `MCP_SERVER_VERSION`,
required by the binary; empty means the chart's `appVersion`. `mcp.route.enabled` adds the Agent Router
route; no Kong annotation, no credential plugin. The pod's probes are `GET /healthz`. Like every fleet
MCP server it is read-only (authority L1) and unauthenticated.

### A2A deployment

`a2a.enabled` adds the `cmd/a2a` Deployment and Service `<release>-a2a` (default off). `a2a.agentUrl` is
`A2A_AGENT_URL` (empty: the release's in-cluster Service address); `a2a.serverVersion` is `SERVICE_VERSION`
(empty: `appVersion`). `a2a.route.enabled` adds the Agent Router route with `timeouts.request: "0s"`, no Kong
annotation and `a2a.route.parentRefs` from warehouse-infra's `_platform.yaml` (the chart refuses an enabled
route without them; it never falls back to Kong's). Read-only and unauthenticated like the MCP server.

### Web UI deployment

`web.enabled` adds the web Deployment and a ClusterIP Service `<release>-iqvo-assets-control-frontend`
(default off). `web.config.apiBaseUrl` is rendered into the `config.json` ConfigMap the pod mounts; when
it is an absolute URL its origin is added to the UI's Content-Security-Policy `connect-src`. The chart
renders no route for it: warehouse-infra's web gateway proxies `/assets-control/` to the Service.

## Local development / quality gate

`make check` (fmt-check, vet, build, lint, test) runs on lefthook pre-push; `make check-all` adds
coverage (90% gate over internal/domain and internal/application), arch-test and bdd.
`make integration` needs only Docker (testcontainers). `make mutation` runs gremlins once
per leg of the CI `mutation-fast` gate: each package of the Makefile's `MUTATION_FAST_PKGS` (internal/domain/landscape,
internal/domain/snapshot), and internal/domain/fleet as the 3 file groups of `.gremlins-groups.json`, each gated on its
own (the gate runs the legs in parallel, `make mutation-pkg PKG=<pkg> [GROUP=<n>]`; `scripts/test_mutation_groups.py`
fails when a fleet source file is in no group or in two) and `make mutation-full` on internal/domain (the scheduled `mutation` job), both with the
thresholds in `.gremlins.yaml`. The model-based tests those runs measure (`TestSnapshotModelProp`,
`TestImportServiceModelProp`) are listed in `PBT.md` ("Model-based coverage"); `make prop` runs every property test
at 1000 checks per property, and `MUTATION.md` has the per-package mutation numbers.

## Tests

- Unit: `internal/domain/...`, `internal/application/...`, the GitHub adapter against an httptest fake
  serving real ecosystem fixture copies (`internal/testkit/fakegithub`), and the REST adapter, whose
  every answer is validated against apis/openapi.yaml.
- Golden: `internal/domain/fleet/testdata/*.golden.json` pin the whole model, every lens and the
  Resources tables the fixture builds (`go test ./internal/domain/fleet -update` rewrites them).
- BDD: `features/fleet.feature` (godog, `TestFeatures`): import, services folding into systems, REST
  queries and commands by method, multi-provenance relationships, the Resources table, lenses, the
  context map, impact, derived flows, findings, pushed bundles, diff, failure. `features/mcp.feature`:
  the MCP tool surface, producers and consumers, impact, MCP equals REST, refusals.
- MCP: every tool through an in-memory MCP client over a Reader on the memory store (fed by one import
  of the fixture fleet), the stateless HTTP handler, spans, the registry golden, the server card.
- Integration (`-tags=integration`, testcontainers PostgreSQL): the postgres adapter round trip, the
  SKIP LOCKED claim, retention, bundles, the READ ONLY pool (every write path fails with SQLSTATE
  25006), `cmd/api` end to end, and `cmd/mcp` end to end (tools/list equals the golden set, reads,
  isError, card, the pool on DATABASE_URL, every table's md5 unchanged).
- Web (`web/`): vitest over the app shell, the graph page, the client-side logic, the runtime
  configuration and the mock's projections; oxlint and `tsc`; `check:types` (the generated types equal
  `apis/openapi.yaml`) and `verify:base` (the build works under the `/assets-control/` prefix). The CI
  job `web` runs all of them.
- CI jobs (`.github/workflows/ci.yml`, 24): lint, guide-lint, complexity, file-length, test, bdd,
  integration, mutation-fast-plan + mutation-fast-shard (one leg per `MUTATION_FAST_PKGS` package, fleet as 3 file groups) + mutation-fast
  (their verdict, the required check), mutation (scheduled), drift, api-lint, web, pinned-contracts, vuln,
  helm-lint, chart-tests, arch-test, spec-breaking, trivy-scan (pull requests: builds both images
  locally and scans them), docker-publish, docker-publish-web, release (the last three on `main`).
  Required on develop: lint, test, bdd, integration, mutation-fast, vuln, api-lint, arch-test,
  file-length.

## Architecture Decision Records

9 ADRs in [docs/adr](docs/adr):

1. [0001 iqvo-assets-control: a design-time architecture registry](docs/adr/0001-iqvo-assets-control-bounded-context.md)
2. [0002 Sources and derivation rules](docs/adr/0002-sources-and-derivation-rules.md)
3. [0003 Snapshot persistence and the import queue](docs/adr/0003-snapshot-persistence-and-import-queue.md)
4. [0004 The fleet in EventCatalog's primitives](docs/adr/0004-eventcatalog-model.md)
5. [0005 The read-only MCP server](docs/adr/0005-read-only-mcp-server.md)
6. [0006 The REST resource model](docs/adr/0006-rest-resource-model.md)
7. [0007 MCP read parity and the snapshot refresh](docs/adr/0007-mcp-read-parity-and-snapshot-refresh.md)
8. [0008 Specification documents per system](docs/adr/0008-specification-documents.md)
9. [0009 Services and containers](docs/adr/0009-services-and-containers.md)
10. [0010 The estate's agent registry](docs/adr/0010-agent-registry.md)
11. [0011 Agent-surface governance findings](docs/adr/0011-agent-surface-governance-findings.md)
12. [0017 Fleet observability standard v2](docs/adr/0017-fleet-observability-standard-v2.md)

## License

MIT, see [LICENSE](LICENSE).
