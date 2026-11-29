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
| The read-only MCP server | [ADR 0005](docs/adr/0005-read-only-mcp-server.md), [MCP server](#mcp-server) |
| Harness sensors | [HARNESS.md](HARNESS.md) |

## Architecture

Hexagonal, enforced by `internal/architecture/architecture_test.go` (`make arch-test`):

```
cmd/api                          wiring: REST server + import worker
cmd/mcp                          wiring: the read-only MCP server (Streamable HTTP, stateless, :8090)
internal/domain/landscape        derivation layer (catalog + specs, bundles, pins): apps, assets, relations
internal/domain/fleet            the EventCatalog model, lenses, Resources, context map, impact, diff, search
internal/domain/snapshot         the Snapshot aggregate (pending -> importing -> completed | failed)
internal/domain/finding          table-driven finding rules
internal/domain/bundle           pushed System Assets bundles (validated, immutable)
internal/application/ports       SnapshotRepository, ModelReader, SourceFetcher, BundleStore, Clock, IDs
internal/application/usecases    import, push, and every read
internal/adapters/inbound/http   REST (net/http ServeMux, problem+json)
internal/adapters/inbound/mcp    MCP tools, resource, prompt and server card (official MCP Go SDK)
internal/adapters/outbound/github    ecosystem tarball (catalog front matter streamed), goja catalog, bundles, pins
internal/adapters/outbound/postgres  pgx v5, golang-migrate migrations/, SKIP LOCKED job claim, retention,
                                     the READ ONLY pool of cmd/mcp
internal/adapters/outbound/appconfig config/applications.yaml: the non-context applications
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
| `POST /v1/system-bundles` | a pushed bundle | outranks the GitHub bundle of the same application when newer |

The CloudEvents type rule mirrors the ecosystem orphan sensor: in
`com.warehouse.wms.product-master.product.ProductClassified` the segment after the org names the
producing context, and a type is produced by the owner of the channel it is declared on.

## Running it

### Docker Compose (the whole application)

`docker-compose.yml` runs everything on one machine: Postgres, `api`, `mcp`, the `web` UI, and an
`edge` nginx that stands in for the cluster's web gateway and Kong on one origin
(`deploy/compose/edge.conf`).

```bash
GITHUB_TOKEN=$(gh auth token) docker compose up -d --wait           # released images (IAC_VERSION, default v0.1.0)
GITHUB_TOKEN=$(gh auth token) IAC_VERSION=local docker compose up -d --wait --build   # built from this checkout
open http://localhost:8088/assets-control/                         # UI; the first import runs at boot
curl localhost:8088/api/iqvo-assets-control/v1/snapshots           # REST, as Kong exposes it
curl localhost:8090/.well-known/mcp-server-card                    # MCP (Streamable HTTP at /mcp)
docker compose down        # add -v to drop the database volume
```

| Port (localhost only) | What |
|---|---|
| 8088 (`IAC_PORT`) | edge: `/assets-control/` UI, `/api/iqvo-assets-control/` REST |
| 8090 | MCP server |
| 18080 | api, direct |
| 5434 | Postgres (`iqvo`/`iqvo`, database `iqvo_assets_control`) |

`GITHUB_TOKEN` is optional but one import needs more than GitHub's 60 anonymous calls per hour. Other knobs:
`IMPORT_INTERVAL`, `ECOSYSTEM_REPOSITORY`, `ECOSYSTEM_REF`, `GITHUB_ORG`, `SNAPSHOT_RETENTION`, `MCP_SERVER_VERSION`.
The cluster deployment is the Helm chart in `charts/iqvo-assets-control/` (k3s, via warehouse-infra).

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
| `GITHUB_ORG` | `IQVO` | the organisation scanned for bundles and pins |
| `GITHUB_TOKEN` | (none) | optional; raises the GitHub rate limit (60/h unauthenticated is too few for a full import) |
| `GITHUB_API_URL`, `GITHUB_RAW_URL` | GitHub | overridden only by tests |

### Configuration (`cmd/mcp`)

| Variable | Default | Meaning |
|---|---|---|
| `MCP_ADDR` | `:8090` | MCP listen address |
| `MCP_SERVER_VERSION` | (required) | `serverInfo.version` and the server card's version (the chart version) |
| `DATABASE_URL` | (required) | PostgreSQL, read through a pool whose every statement is READ ONLY |
| `MIGRATIONS_DATABASE_URL` | `DATABASE_URL` | the role that runs migrations/ at boot |

## MCP server

`cmd/mcp` ([ADR 0005](docs/adr/0005-read-only-mcp-server.md)) serves the registry to agents over
Streamable HTTP (stateless, no session) at `/mcp` (and `/`), with `/healthz` and the MCP Server Card at
`GET /.well-known/mcp-server-card` (`com.iqvo.platform/iqvo-assets-control`, committed copy
[apis/mcp/server-card.json](apis/mcp/server-card.json); it lists no tools, those come from `tools/list`).
Every tool is read-only, authority L1, answers from the latest completed snapshot unless `snapshot`
names another, and calls the same use case as the REST route beside it:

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

Resource template `iqvo-assets-control://systems/{systemId}`; prompt `assess_change_impact(target)`.
Errors use the REST codes (`system-not-found`, `snapshot-not-found`, `invalid-parameter`, ...). The
registry is pinned by `internal/adapters/inbound/mcp/testdata/tool_registry.golden.json`. No auth, like
every fleet endpoint; the chart's mcp component is off by default and routed through the Agent Router.

## Observability

Structured JSON logs (`log/slog`) for every import (snapshot id, counts, failure reason) and every
5xx. `/healthz` is liveness, `/readyz` pings PostgreSQL. No OpenTelemetry exporter is wired in v1.

## API

Spec: [apis/openapi.yaml](apis/openapi.yaml) (OpenAPI 3.0.3, linted with the fleet REST guideline
ruleset). Routes: snapshots (list, request, get, diff), system-bundles (push), domains, systems,
services, messages, channels, flows, entities, owners, resources (the Resources table), graph (lenses),
context-map, impact, findings, search; every read takes `?snapshot=` (default `latest`).
Errors are RFC 9457 problem+json; POSTs honour `Idempotency-Key`. Unauthenticated, like every fleet
endpoint. The full route -> use case table: [.claude/rules/rest-api.md](.claude/rules/rest-api.md).

## Local development / quality gate

`make check` (fmt-check, vet, build, lint, test) runs on lefthook pre-push; `make check-all` adds
coverage (90% gate over internal/domain and internal/application), arch-test and bdd.
`make integration` needs only Docker (testcontainers). `make mutation` runs gremlins on
internal/domain/landscape (the CI `mutation-fast` gate) and `make mutation-full` on internal/domain
(the scheduled `mutation` job), both with the thresholds in `.gremlins.yaml`.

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
- CI jobs (`.github/workflows/ci.yml`): lint, guide-lint, complexity, file-length, test, bdd,
  integration, mutation-fast, mutation (scheduled), drift, api-lint, pinned-contracts, vuln, chart-tests,
  arch-test, spec-breaking, docker-publish, release. Required on develop: lint, test, bdd, integration,
  mutation-fast, vuln, api-lint, arch-test, file-length.

## Architecture Decision Records

5 ADRs in [docs/adr](docs/adr):

1. [0001 iqvo-assets-control: a design-time architecture registry](docs/adr/0001-iqvo-assets-control-bounded-context.md)
2. [0002 Sources and derivation rules](docs/adr/0002-sources-and-derivation-rules.md)
3. [0003 Snapshot persistence and the import queue](docs/adr/0003-snapshot-persistence-and-import-queue.md)
4. [0004 The fleet in EventCatalog's primitives](docs/adr/0004-eventcatalog-model.md)
5. [0005 The read-only MCP server](docs/adr/0005-read-only-mcp-server.md)

## License

MIT, see [LICENSE](LICENSE).
