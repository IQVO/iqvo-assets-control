# iqvo-assets-control — web UI

The browser map of the IQVO fleet at design time, structured as EventCatalog is: domains, systems and
their services, messages (events, commands, queries) with producers and consumers, channels, flows,
entities, owners, the architecture graph with its lenses, impact analysis, drift findings and the
snapshot history with diff. React 19 + TypeScript + Vite; the architecture graph renders in WebGL with
sigma.js v3 + graphology, flow diagrams with Cytoscape.js. It calls the REST API of
`cmd/api` only, and codes against its contract: `src/api/types.ts` is GENERATED from
`../apis/openapi.yaml` (OpenAPI 3.0.3), never hand-written.

## Run

```sh
npm ci
npm run dev:mock      # http://localhost:5180 — mock API (MSW) over recorded fixtures, no backend needed
npm run dev           # real API: /api is proxied to Kong (http://localhost:8000, override with API_PROXY)
                      # and /api/a2a to the Agent Router (http://localhost:8010, override with A2A_PROXY;
                      # A2A_STRIP=1 for a local cmd/a2a: A2A_PROXY=http://localhost:18093)
npm run preview       # the production bundle on http://localhost:5180
npm run preview:mock  # the mock build + the production CSP header + the mock API (port 5181)
```

`npm run lint · typecheck · test · build · verify:base` is what CI's `web` job runs, after
`npm run check:types`, followed by `npm run build:mock` and `npm run e2e`.

## Browser tests (`npm run e2e`)

```sh
npm run build:mock && npm run e2e                               # the mock build, in headless Chromium
E2E_BASE_URL=http://localhost:8088/assets-control/ npm run e2e  # the same checks against a running stack
```

`scripts/e2e.mjs` (Playwright, no test runner) builds nothing: it serves a copy of `dist-mock` the
way the image's nginx does (SPA fallback, `index.html` no-store, the production CSP with a fresh style
nonce, `/assets/` 404s) and opens every screen twice, on a fresh load and by in-app navigation from
one document (sidebar and spec-tab clicks, otherwise history). Each must reach its heading and key
content (graph canvas, table, the spec viewer or the "no document" state, ...) with no error boundary,
no `role=alert` in `<main>`, no console error, no CSP violation and no failed (>= 400) request; after
in-app navigation the heading must equal the fresh load's.

The stale-release scenario (mock only) opens a system page, removes the `SystemSpecs-*.js` chunk from
the served copy as a release does, and clicks the OpenAPI tab: the tab must reload exactly once
(`sessionStorage` key `iac:stale-chunk-reload`) and render the spec page once the chunk is back; with
the chunk still missing it must show "A new version of Assets Control is available" with a Reload
button inside the shell, with no reload loop and no developer error page.

`E2E_ONLY=spec,graph` filters routes by name, `E2E_CONCURRENCY` (default 4) sets the parallel fresh
loads, `PW_EXECUTABLE` points at a Chromium when Playwright's pinned one is not installed
(`npx playwright install chromium`).

## The contract

```sh
npm run gen:types     # openapi-typescript ../apis/openapi.yaml -> src/api/types.ts
npm run check:types   # fails when src/api/types.ts differs from what apis/openapi.yaml generates (CI)
```

Change `apis/openapi.yaml` first, regenerate, then fix the views. The backend validates every REST
answer against the same file, so a view and the API can only disagree through a deliberate spec change.

## Screens

| Route | Screen |
|---|---|
| `/` | Overview: the snapshot's id, age and sources, the domains, the most depended-on systems, the findings that need attention |
| `/graph` | Architecture graph: lenses `all`, `domains`, `systems`, `services`, `teams`, `message-flow`; `detail`; `focus` + `depth` + `rest=fade`; legend filters `hide=` (types) and `kinds=` (edge kinds) |
| `/domains`, `/domains/:id` | Domains and subdomains, their systems |
| `/systems`, `/systems/:id` | Systems (internal / external) and their detail page: services, entities, owners, dependencies, `catalogUrl` |
| `/systems/:id/openapi`, `/asyncapi`, `/mcp`, `/agents` | A system's specification documents ([ADR 0008](../docs/adr/0008-specification-documents.md)): OpenAPI in Redoc, AsyncAPI in the official AsyncAPI React component, MCP server card + primitives (native view), the A2A agent card in the ORD a2a-editor's read-only card view; rendered or raw, bundle or ecosystem copy, integrity against SHA256SUMS. Each viewer is a lazy chunk |
| `/services`, `/services/:id` | Services: the messages they send and receive, the channels they own |
| `/events`, `/commands`, `/queries` and `/:id` | Messages with producers, consumers, schema and evidence |
| `/channels`, `/channels/:id` | Kafka channels and the messages they transport |
| `/flows`, `/flows/:id` | Business flows and their steps |
| `/entities`, `/owners` and `/:id` | Entities; users and teams |
| `/journeys`, `/journeys/:id` | Journeys ([ADR 0012](../docs/adr/0012-journeys.md)): end-to-end business stories as ordered stages over the flows, each hand-off proven (a system tells the next stage), manual (a person or agent starts it) or broken (no link in the contracts), with the journey's findings |
| `/impact` | What breaks when a contract changes (`target`, `depth`) |
| `/findings` | The drift findings of the snapshot, by severity and code |
| `/snapshots` | History, status, diff between two snapshots |
| `/agents`, `/agents/:id` | Agent console ([ADR 0014](../docs/adr/0014-agent-console.md), section Live): every A2A agent with whether it answers in this deployment, and a conversation with one over A2A from the browser (`@a2a-js/sdk`); L3, L4 and undeclared skills ask for a confirmation |

Every screen keeps the selected snapshot in the URL (`?snapshot=`); the sidebar switches it.

**Ask (any screen, `?ask=<type>:<id>`)** ([ADR 0015](../docs/adr/0015-architecture-explorer.md)): the sparkle
"Ask" icon sits on every element: the header of every resource page (domains, systems, services, containers,
messages, channels, flows, entities, owners, journeys), each row of the catalog lists (shown on row hover or
keyboard focus, always on touch screens), the systems of a domain page, a journey's stage flows, the architecture
graph's focus pill and "You are here" card, the search dialog's results (`ctrl`/`⌘` + `enter` asks about the
active one) and the findings' subjects. It opens the Ask panel (`components/AskPanel.tsx`, a lazy chunk): a
right-side drawer (a full-screen sheet up to 640 px; a modal dialog, focus kept inside, `Esc` closes, the URL keeps
it, so it is linkable and survives a reload) that talks A2A from the browser to this registry's own agent
(`<a2aBaseUrl>/iqvo-assets-control`, ADR 0014; no relay). It opens with the element's briefing
(`explain_element`) and offers question chips per element type (`lib/ask.ts`: what breaks if it changes, how to
integrate with it, as a picked consumer, how it is connected to a picked element, who produces and consumes it,
similar elements, the agent tools that touch it) plus the briefing's own suggestions. The free-text box runs a
catalog search (`search_catalog`) and says so: there is no language model. Answers render as linked content
(`components/AskAnswers.tsx`: briefing, hop chain with direction and message pills, integration options, impact
by distance, search hits, capability matches; raw JSON behind "Show data"; problems in plain language), and the
Agent console renders the registry agent's answers with the same renderers. No icon and no panel when
`a2aBaseUrl` is empty. The event-storming wall's stickies have no icon (an SVG wall, it would clutter): their
resource pages do. Screenshots: [docs/images/architecture-explorer/](../docs/images/architecture-explorer/).

## Runtime config

The SPA fetches `${BASE_URL}config.json` before it mounts and calls `${apiBaseUrl}/v1/...`:

```json
{ "apiBaseUrl": "/api/iqvo-assets-control", "catalogOrigin": "https://catalog.example/", "a2aBaseUrl": "/api/a2a" }
```

`apiBaseUrl` (required) is the REST API as Kong exposes it; `catalogOrigin` (optional) prefixes every
`catalogUrl` so a resource links into the deployed EventCatalog; `a2aBaseUrl` (optional) is the agent edge the
Agent console calls, `<a2aBaseUrl>/<system>` (absent = the console is off). The image's own `config.json` carries
`/api/a2a`, the Docker Compose edge. One image serves every environment:
mount a ConfigMap over `/usr/share/nginx/html/config.json` (the chart's `web.config`).

## Served under a path prefix

`VITE_BASE` sets Vite's `base` and the router basename at build time (default `/`). The cluster
image is built with `--build-arg VITE_BASE=/assets-control/` (the web gateway routes
`/assets-control/` to the pod; the UI never goes through Kong). `nginx.conf` answers both
`/assets-control/...` and stripped paths, so it works whether or not the gateway strips the prefix.
`npm run verify:base` builds with the prefix and proves assets, `config.json`, lazy chunks and dotted
deep links (`/events/com.warehouse...`) all resolve under it.

## Mock mode (dev / QA only)

`--mode mock` starts MSW in the browser (`src/mocks/browser.ts`) with an in-memory implementation of
the contract (`src/mocks/landscape.ts`: lens projection, focus and depth, Resources tables, impact,
diff, search) over `src/mocks/fixtures.json`. `?mock=empty|error|slow|normal` switches scenarios.
`main.tsx` reaches the mocks only through `import.meta.env.MODE === "mock"`, which Vite replaces
statically: a production build contains neither MSW, the worker nor the fixtures.

The fixtures are RECORDED from the real API, never hand-written:

```sh
# 1. run cmd/api against a local Postgres with the real sources (README, "From source"), on :18081
# 2. curl -XPOST localhost:18081/v1/snapshots      # wait for the import to complete
API_URL=http://localhost:18081 npm run fixtures    # SCHEMAS=<n> limits how many message schemas are kept
```

`scripts/build-fixtures.mjs` stores the backend's own answers for every list, the full relationship
graph (`lens=all`), a sample of message schemas, the snapshot history and the real diff;
`src/mocks/landscape.test.ts` proves the mock's projections equal the recorded answers.

The Agent console's mock agents (`src/mocks/agents.ts`) answer from `src/mocks/agents.json`: the snapshot's A2A
skills, each agent's released card and this registry's live card, recorded with
`API_URL=http://localhost:18081 A2A_URL=http://localhost:18093 node scripts/build-agent-fixtures.mjs` (cmd/api and
cmd/a2a on the same database). An agent without a recorded card answers 404, as on Docker Compose. The same script
records the registry agent's answers to the Ask panel's questions for a few elements (system `product-master`,
`checkout`, `inbound-receiving`, `pick-face-replenishment`, the event `ProductClassified`, domain `wms`: the
briefing and every chip that needs no picker, plus a few picked traces, an integration with a consumer and the
search "dock"), keyed by `lib/ask.ts` `questionKey`; the script imports `lib/ask.ts` (Node strips its types), so a
chip and its recording carry the same arguments. Any other question answers "not recorded in the mock".

## Visual QA

```sh
npm run preview:mock &
PW_EXECUTABLE=<chromium> BASE_URL=http://localhost:5181 OUT=shots npm run shots
```

Screenshots every screen at 1440 / 1024 / 390 and reports horizontal overflow, console errors
and CSP violations.

The specification viewers inject styles (Redoc via styled-components) and must run under the
production CSP with its per-response style nonce (ADR 0008), which only nginx (or `vite preview`) sets.
Check them against the built bundle behind `web/nginx.conf` + `security-headers.conf`, not the dev server:

```sh
BASE_URL=http://localhost:8088/assets-control OUT=../shots SYSTEM=inventory-storage node scripts/spec-shots.mjs
```

It fails on any CSP violation, console error, `<style>` without the nonce or horizontal overflow, at
1920 / 1440 / 1024 / 390.

## Design notes

Visual identity = the IQVO landing page: ink shell, paper panes, dark graph canvas with the
landing's dotted grid, Bricolage / JetBrains Mono / Instrument Serif (self-hosted, OFL texts in
`public/fonts/`). One hue per resource type (`src/lib/theme.ts`): domain navy, system blue, service
blue-hi, event mint, query teal, channel deep, flow on-dark with a mint outline, entity and actors
muted, owners grey. Amber only ever means "attention" (warning / error findings: a small amber badge
on a graph node). Strict CSP (`style-src 'self'`, no inline styles in markup; the graph is WebGL
plus 2D canvas layers, its pictograms are `Path2D`s, its layout worker a same-origin module).

### Architecture graph

![Focus on Inventory Storage, depth 2: dashed event edges, solid REST / other edges](../docs/img/graph-v2/focus-depth2.webp)
![Systems lens: domains as hulls](../docs/img/graph-v2/systems-map.webp)

- Renderer: sigma.js v3 over a graphology graph (WebGL); the whole fleet (1,600 nodes, 4,500
  relationships on `lens=all`) is drawn, no node cap (a 4,000 safety cap with a notice remains).
- Edges say how systems talk (owner rule, `src/lib/edgeProgram.ts`, a custom WebGL edge program):
  asynchronous events DASHED; synchronous REST, MCP and A2A SOLID; colour per kind (event mint,
  REST blue-hi, MCP on-dark, A2A light blue, other grey, owns faint); an arrowhead along the call
  or the flow (an event dependency is drawn producer -> consumer). A pair with event AND REST
  links keeps two edges; parallel edges curve apart. Provenance = line weight and brightness
  (declared bold, catalog normal, derived / pinned only faint).
- Layout: domains are translucent hulls; each domain lays out its members (ForceAtlas2 +
  noverlap, in a Web Worker), then the domain disks are packed (`src/lib/layout.ts`). A focus
  re-lays out radially: focus centred, one ring per BFS depth; the rest of the lens hidden or
  faded (`rest=fade`).
- Motion: nodes tween to their new places on every change (~500 ms), the camera glides to the
  new frame, hover lights the neighbours and fades the rest, focused edges flow (dashes march,
  solid edges carry a pulse); `prefers-reduced-motion` = instant and static.
- Responsiveness check: `npm run perf:graph` (`scripts/graph-perf.mjs`) records every main-thread
  long task while loading each lens / detail / focus and while walking through them in one page;
  it fails above 200 ms.

## Image

`Dockerfile` builds the bundle (`node`, `VITE_BASE`) and serves it with nginx-unprivileged on 8080
(`nginx.conf`, `security-headers.conf`, `dist/healthz`). Published as
`ghcr.io/iqvo/iqvo-assets-control-web` by CI's `docker-publish-web`; the chart renders it when
`web.enabled` is on. `docker compose up` (repository root) builds it locally behind the `edge` nginx.
