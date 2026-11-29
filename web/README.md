# iqvo-assets-control — web UI

The browser map of the IQVO fleet at design time, structured as EventCatalog is: domains, systems and
their services, messages (events, commands, queries) with producers and consumers, channels, flows,
entities, owners, the architecture graph with its lenses, impact analysis, drift findings and the
snapshot history with diff. React 19 + TypeScript + Vite + Cytoscape.js. It calls the REST API of
`cmd/api` only, and codes against its contract: `src/api/types.ts` is GENERATED from
`../apis/openapi.yaml` (OpenAPI 3.0.3), never hand-written.

## Run

```sh
npm ci
npm run dev:mock      # http://localhost:5180 — mock API (MSW) over recorded fixtures, no backend needed
npm run dev           # real API: /api is proxied to Kong (http://localhost:8000, override with API_PROXY)
npm run preview       # the production bundle on http://localhost:5180
npm run preview:mock  # the mock build + the production CSP header + the mock API (port 5181)
```

`npm run lint · typecheck · test · build · verify:base` is what CI's `web` job runs, after
`npm run check:types`.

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
| `/graph` | Architecture graph: lenses `all`, `domains`, `systems`, `services`, `teams`, `message-flow`; `focus` + `depth` |
| `/domains`, `/domains/:id` | Domains and subdomains, their systems |
| `/systems`, `/systems/:id` | Systems (internal / external) and their detail page: services, entities, owners, dependencies, `catalogUrl` |
| `/services`, `/services/:id` | Services: the messages they send and receive, the channels they own |
| `/events`, `/commands`, `/queries` and `/:id` | Messages with producers, consumers, schema and evidence |
| `/channels`, `/channels/:id` | Kafka channels and the messages they transport |
| `/flows`, `/flows/:id` | Business flows and their steps |
| `/entities`, `/owners` and `/:id` | Entities; users and teams |
| `/impact` | What breaks when a contract changes (`target`, `depth`) |
| `/findings` | The drift findings of the snapshot, by severity and code |
| `/snapshots` | History, status, diff between two snapshots |

Every screen keeps the selected snapshot in the URL (`?snapshot=`); the sidebar switches it.

## Runtime config

The SPA fetches `${BASE_URL}config.json` before it mounts and calls `${apiBaseUrl}/v1/...`:

```json
{ "apiBaseUrl": "/api/iqvo-assets-control", "catalogOrigin": "https://catalog.example/" }
```

`apiBaseUrl` (required) is the REST API as Kong exposes it; `catalogOrigin` (optional) prefixes every
`catalogUrl` so a resource links into the deployed EventCatalog. One image serves every environment:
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

## Visual QA

```sh
npm run preview:mock &
PW_EXECUTABLE=<chromium> BASE_URL=http://localhost:5181 OUT=shots npm run shots
```

Screenshots every screen at 1440 / 1024 / 390 and reports horizontal overflow, console errors
and CSP violations.

## Design notes

Visual identity = the IQVO landing page: ink shell, paper panes, dark graph canvas with the
landing's dotted grid, Bricolage / JetBrains Mono / Instrument Serif (self-hosted, OFL texts in
`public/fonts/`). One hue per resource type (`src/lib/theme.ts`): domain navy, system blue, service
blue-hi, event mint, query teal, channel deep, flow on-dark with a mint outline, entity and actors
muted, owners grey; commands are drawn with an amber OUTLINE only. Edge colour = what travels on
it: REST blue-hi, event mint, MCP light blue, A2A teal. Line = the strongest provenance: declared
solid and thicker, catalog solid, derived dashed, pinned dotted (`lineOf` in `src/lib/graphModel.ts`).
Amber otherwise only ever means "attention" (warning / error findings). Strict CSP (`style-src
'self'`, no inline styles in markup; Cytoscape styles are JS objects on a canvas; its injected
`<style>` is pre-empted, see `GraphCanvas.tsx`).

## Image

`Dockerfile` builds the bundle (`node`, `VITE_BASE`) and serves it with nginx-unprivileged on 8080
(`nginx.conf`, `security-headers.conf`, `dist/healthz`). Published as
`ghcr.io/iqvo/iqvo-assets-control-web` by CI's `docker-publish-web`; the chart renders it when
`web.enabled` is on. `docker compose up` (repository root) builds it locally behind the `edge` nginx.
