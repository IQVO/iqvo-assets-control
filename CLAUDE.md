# CLAUDE.md — iqvo-assets-control

`iqvo-assets-control` is a platform application of the `warehouse-systems` fleet (GitHub org `IQVO`, Go module
github.com/IQVO/iqvo-assets-control, scaffolded from warehouse-harness-template; `application.kind: platform`,
domain `platform`, a Generic subdomain). It answers one question: **what does the fleet look like at design
time** -- which systems and services exist, which messages (events, commands, queries) they send and receive on
which channels, who depends on whom and why, what breaks when a contract changes, and where the published design
drifts, in EventCatalog's vocabulary (ADR 0004). It imports the ecosystem
catalog and spec copies, every repo's System Assets bundle and `contracts/pinned.json` from GitHub into immutable
**Snapshots** (ADR 0001-0004). It does NOT own any of those contracts (it is a Conformist to every one of them),
does not watch runtime traffic and publishes no events. The richest models are `internal/domain/fleet` (served) and
`internal/domain/landscape` (the derivation it is built from);
three binaries: `cmd/api` (REST API + import worker), `cmd/mcp` (the MCP server: read parity with REST + one L3 write, ADR 0005 amended by ADR 0007) and `cmd/a2a` (read-only A2A agent `:8093`, ADR 0010: skills `find_capability`, `assess_change_impact`; ADR 0015 adds `explain_element`, `trace_connection`, `plan_integration`, `search_catalog`).

## Hard rules (each one cost an incident or is fitness-tested)

1. **Hexagonal dependency rule.** The domain layer (internal/domain) depends on nothing internal but domain;
   the application layer only on domain and application; inbound and outbound adapters never depend on each
   other; only cmd/ wires layers. No JSON tags, SQL or HTTP types in the domain. `make arch-test` enforces it
   (`internal/architecture/architecture_test.go`).
2. **Real infrastructure at runtime.** A cmd/ binary never imports the in-memory adapters (test doubles only;
   the fleet runs on real Postgres and Kafka): `TestRuntimeBinaryHasNoInMemoryAdapters`. No `.go` file at the
   module root (`TestNoGoFilesAtRepoRoot`); the godog runner lives in features/.
3. **No auth layer on REST, MCP or A2A** (fleet-wide revert 2026-09-11): never add bearer/JWT/API-key middleware
   (`TestNoAuthMiddlewareReintroduced`). Agent authority is declared per MCP tool / A2A skill instead
   (`.claude/rules/fleet/agent-authority.md`).
4. **No outbound calls to sibling contexts without an ADR.** Cross-context data arrives as events kept in
   local copies (`.claude/rules/fleet/context-boundaries.md`).
5. **An ADR comes first** for a new cross-context contract or any auth.
6. **PostgreSQL only, no Kafka in v1** (ADR 0001, 0003). There is no apis/asyncapi.yaml, no CloudEvents
   helper and no outbox; the event fitness tests skip because there is no AsyncAPI. `DATABASE_URL` is
   required and the binary refuses to boot without it.
7. **Read sources by evaluating or decoding them, never by regex.** `catalog.contexts.mjs` is evaluated with
   goja (`github.EvaluateCatalog`, 5 s timeout); YAML/JSON specs are decoded. Event derivation mirrors the
   ecosystem repository's orphan sensor, check-orphan-events.mjs (ADR 0002): change both together. A write operation's `x-no-event-reason` (or `x-retired`/`deprecated`) silences the `no-outcome` hot spot (ADR 0013); it never adds a trigger.
8. **A snapshot is immutable once completed.** An import writes its whole fleet model in ONE transaction
   (`SaveCompleted`); reads always name a snapshot (`?snapshot=`, default `latest`).
9. **apis/openapi.yaml is the contract the web UI is built against.** Every REST answer is validated against
   it in `internal/adapters/inbound/http` tests (kin-openapi); change the spec and the views together.
10. **cmd/mcp reads, plus ONE write** (ADR 0005, amended by ADR 0007). Read tools call the `usecases.Reader`
   methods REST reads through, on `postgres.NewReadOnlyPool` (every statement READ ONLY). The only write is
   `request_snapshot_refresh` (L3) through `usecases.SnapshotRequester` on the import queue's own read-write
   pool (`cmd/mcp/refresh.go`). `agent_readonly_config_test.go` allowlists READ identifiers plus that one
   write and `mcp_single_write_fitness_test.go` fails on a second: a second write needs a new ADR. A tool change is a reviewed diff of
   `internal/adapters/inbound/mcp/testdata/tool_registry.golden.json` (`-run TestToolRegistryGolden -update`).
11. **Specification documents** (ADR 0008): stored per snapshot content-addressed (migration 0003), checked
   against the bundle's SHA256SUMS (a mismatch is a finding). The UI renders them with Redoc, the AsyncAPI
   React component (without-parser build) and the ORD A2A viewer, each a lazy chunk; MCP stays native.
   CSP: never 'unsafe-eval', never 'unsafe-inline'; injected styles carry the per-response nonce
   (`style-src 'self' 'nonce-$request_id'`, nginx `sub_filter` into index.html, which is no-store). Change
   `web/security-headers.conf` and the chart's copy together; QA with `web/scripts/spec-shots.mjs`.
   Every new route or screen gets an entry (with a key-content selector) in the ROUTES list of
   `web/scripts/e2e.mjs`; lazy chunks rely on `lib/staleChunk.ts` + the `RouteError` errorElement to survive releases.
12. **One service per bounded context, plus Containers** (ADR 0009, supersedes ADR 0004's service-per-interface
   rule): a context's REST/events/MCP/A2A are `interfaces[]` of ONE service (id = system id); the former
   per-interface ids (`<ctx>-api|-mcp|-a2a`) answer 301 to it (Deprecation, Sunset 2027-06-01, Link
   successor-version, honouring X-Forwarded-Prefix). Containers (C4: workloads + managed databases) are
   `derived` by rendering each app's chart in-process (`internal/adapters/outbound/helm`, a lean engine kept
   byte-equal with the Helm SDK engine by an equivalence test) with warehouse-infra helm-values
   `_platform` -> `<app>` -> `kind-resources/<app>`, or `declared` by a v0.5 bundle's `containers:`. A chart
   that fails to render is a CHART_RENDER_FAILED finding, never an import failure. MCP has 33 tools (ADR 0016 adds `list_decisions` and `get_decision`, ADR 0010 adds `find_capability` and `list_agent_surfaces`, ADR 0012 `list_journeys` and `get_journey`, ADR 0015 `get_briefing`, `find_path`, `get_integration_options`); MCP tools and A2A skills are `agent-surface` resources `<system>:<kind>:<name>` with their declared authority (`unknown` when undeclared, never inferred; `GET /v1/agent-surfaces`).
13. **Journeys are the registry's own config** (ADR 0012): `config/journeys/<id>.yaml`, embedded, parsed strictly (an invalid
   file refuses the boot); hand-offs are PROVEN from the builder's step kinds/facts, never titles (else `JOURNEY_BROKEN_HANDOFF`).
14. **The Agent console's browser is the A2A client** (ADR 0014): `@a2a-js/sdk` to `<a2aBaseUrl>/<system>` (the deployment's agent edge, never a card's in-cluster address); no backend relays it; L3/L4/undeclared skills need the in-page confirmation. The Ask panel on every element (ADR 0015, `?ask=<type>:<id>`) is the same client talking to the registry's own agent; never an LLM. Decision records (ADR 0016: `docs/adr` of every repo, read at the import's commit, never live) render through `web/src/lib/markdown.tsx`, which builds elements and never HTML strings.

<!-- harness:system-assets:start (generated by tools/migrate_v4.py in warehouse-harness-template; do not hand-edit) -->
## System assets: every contract change produces a new asset

A change to a REST API, an event (channel, type, payload), an MCP tool, an A2A skill, or a call this context makes or an event it consumes is only done when the release that carries it has its folder `system/<version>/` on develop. Order: merge the change, release, deploy, then build the folder with the `system-assets-release` skill and PR it. Update `system/interactions.overlay.yaml` in the SAME PR as the integration change. The fleet `harness-health` report flags a release without its folder.
<!-- harness:system-assets:end -->

## Commands

```bash
make check-fast   # fmt-check + vet + arch-test: run before saying "done"
make check        # fmt-check vet build lint test
make check-all    # check + coverage + arch-test + bdd (the full local gate)
make integration  # real PostgreSQL via testcontainers (needs Docker; this service has no Kafka)
make mutation     # gremlins per mutation-fast leg: landscape, snapshot, fleet as 3 file groups (.gremlins-groups.json); thresholds in .gremlins.yaml
make mutation-full # gremlins on ./internal/domain/..., one worker (the weekly CI job)
make guide-lint   # these guides: skills load, references resolve, context budget
# web/ (CI job `web`): npm run lint, typecheck, test, check:types, build, verify:base, then
#   npm run build:mock && npm run e2e   # real-browser routes + stale-release recovery (scripts/e2e.mjs)
# E2E_BASE_URL=http://localhost:8088/assets-control/ npm run e2e   # read-only live check of a running stack
make harness-test # unit-test the agent hooks
```

Run `cmd/api` locally against a throwaway Postgres (never a shared one):

```bash
docker run -d --rm --name iac-pg -e POSTGRES_PASSWORD=pg -p 55432:5432 postgres:17
DATABASE_URL=postgres://postgres:pg@localhost:55432/postgres?sslmode=disable \
  GITHUB_TOKEN=$(gh auth token) IMPORT_INTERVAL=0 HTTP_ADDR=:18080 go run ./cmd/api
curl -XPOST localhost:18080/v1/snapshots   # queue an import; GET /v1/snapshots shows its progress
docker stop iac-pg
```

Run `cmd/mcp` against the same database (it reads the latest completed snapshot):

```bash
DATABASE_URL=postgres://postgres:***@localhost:55432/postgres?sslmode=disable \
  MCP_SERVER_VERSION=0.1.0 MCP_ADDR=:18090 go run ./cmd/mcp
curl -s localhost:18090/.well-known/mcp-server-card
```

`cmd/mcp` reads exactly `MCP_ADDR` (:8090), `MCP_SERVER_VERSION` (required), `DATABASE_URL` (required) and
`MIGRATIONS_DATABASE_URL` (defaults to DATABASE_URL), plus telemetry; the render test diffs it.
Telemetry (ADR 0017), all three binaries: `LOG_LEVEL`, `ENVIRONMENT`, `SERVICE_VERSION`, `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_SERVICE_NAME`, `OTEL_TRACES_SAMPLER`. Request paths log with the `*Context` calls.
Env (`cmd/api/config.go`): `DATABASE_URL` (required), `MIGRATIONS_DATABASE_URL` (defaults to DATABASE_URL),
`HTTP_ADDR` (:8080), `IMPORT_INTERVAL` (1h; 0 = on request only), `IMPORT_POLL_INTERVAL` (5s),
`SNAPSHOT_RETENTION` (50), `ECOSYSTEM_REPOSITORY` (IQVO/ecosystem), `ECOSYSTEM_REF` (develop), `GITHUB_ORG`
(IQVO), `GITHUB_TOKEN` (optional; unauthenticated GitHub allows 60 requests/hour, too few for a full import),
`GITHUB_API_URL` / `GITHUB_RAW_URL` (tests point them at a fake), `PLATFORM_REPOSITORY` / `PLATFORM_REF`
(the warehouse-infra repo and ref whose helm-values render the charts; chart `config.platformRepository/platformRef`).

## Where things are written down (read before editing the matching area)

- `.claude/rules/domain-model.md`: ubiquitous language, aggregates, events, use cases.
  `.claude/rules/rest-api.md`: endpoints and error slugs.
  `.claude/rules/integration-events.md`: this repo publishes and consumes no events (v1).
- `.claude/rules/fleet/`: fleet-wide rules copied from the harness template; never edit them here
  (their canonical copies live in warehouse-docs, agents/fleet).
- `HARNESS.md`: what each sensor runs and why. `INCIDENTS.md`: the fleet incident log (template-managed,
  byte-identical in every repo; add a row in warehouse-harness-template first).
  `.claude/memory/MEMORY.md`: this repo's own durable heuristics.
- `docs/before-first-release.md`: the pre-release checklist with the evidence for each row (v0.1.0 was
  released 2026-11-29). `SPEC.md`: the service as built (role, model, guarantees, both processes, packaging).
  ADRs: docs/adr (0001 bounded context, 0002 sources and derivation rules, 0003 persistence and import queue,
  0004 the EventCatalog model, 0005 the MCP server, 0006 the REST resource model, 0007 MCP read parity
  and the snapshot refresh, 0008 specification documents, 0009 services and containers, 0010 the agent registry,
  0011 agent-surface governance findings, 0012 journeys, 0015 architecture explorer, 0016 decision records).
- `docs/operations/runbook.md`: deploy, imports, rollback, the mcp pod, releasing (the version is declared:
  `scripts/bump-version.sh <next>` on develop sets Chart.yaml and the docker-compose.yml defaults; the release job
  tags exactly `v<appVersion>`). `web/README.md`: the web UI.
  `charts/iqvo-assets-control/values.yaml`: every chart knob with its default.

harness-template: v4

<!-- harness:scoped-rules:start (generated by tools/migrate_v3.py in warehouse-harness-template; do not hand-edit) -->
## Scoped rules and harness

Claude Code loads each rule below automatically when you touch the matching paths. OpenCode and Codex do NOT: read the rule BEFORE editing matching files.

| When touching | Read |
|---|---|
| `internal/adapters/**/kafka/**`, `internal/adapters/outbound/events/**`, `apis/asyncapi*` | `.claude/rules/integration-events.md` |
| `internal/adapters/inbound/http/**`, `apis/openapi*.yaml`, `apis/openapi/**` | `.claude/rules/rest-api.md` |

Hooks (`scripts/harness/hook.py`, wired for Claude Code, Codex and OpenCode) block pushes to develop/main, `--no-verify`, bare `rm -rf`, and edits to generated files, and feed gofmt/vet findings back after each edit. Before saying "done" run `make check-fast`; the full gate is `make check-all`. `HARNESS_OFF=1` disables the hooks when debugging the harness itself.
<!-- harness:scoped-rules:end -->
