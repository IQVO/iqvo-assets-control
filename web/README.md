# iqvo-assets-control — web UI

The design-time "Kiali for the IQVO fleet": domains, applications, their assets
(OpenAPI / AsyncAPI / MCP / A2A), CloudEvents types with producer and consumers,
relations with provenance and business facets, impact analysis, drift findings
and snapshot history. React 19 + TypeScript + Vite + Cytoscape.js; codes against
the REST contract in `src/api/types.ts` (plan section 5, verbatim).

## Run

```sh
npm ci
npm run dev:mock      # http://localhost:5180 — mock API (MSW) with realistic fixtures, no backend needed
npm run dev           # real API: /api is proxied to Kong (http://localhost:8000, override with API_PROXY)
npm run preview:mock  # production-like bundle + the production CSP header + mock API (port 5181)
```

`npm run lint · typecheck · test · build · verify:base` is what CI's `web` job runs.

## Runtime config

The SPA fetches `${BASE_URL}config.json` before it mounts (`{"apiBaseUrl": "/api/iqvo-assets-control"}`)
and calls `${apiBaseUrl}/v1/...`. One image serves every environment: mount a ConfigMap over
`/usr/share/nginx/html/config.json`.

## Served under a path prefix

`VITE_BASE` sets Vite's `base` and the router basename at build time (default `/`). The cluster
image is built with `--build-arg VITE_BASE=/assets-control/` (the web gateway routes
`/assets-control/` to the pod). `nginx.conf` answers both `/assets-control/...` and stripped
paths, so it works whether or not the gateway strips the prefix. `npm run verify:base` builds
with the prefix and proves assets, `config.json`, lazy chunks and dotted deep links
(`/events/com.warehouse...`) all resolve under it.

## Mock mode (dev / QA only)

`--mode mock` starts MSW in the browser (`src/mocks/browser.ts`) with an in-memory implementation
of the contract (`src/mocks/landscape.ts`: graph projection, ranking, focus/depth, impact, diff,
search) over `src/mocks/fixtures.json`. `?mock=empty|error|slow|normal` switches scenarios.
`main.tsx` reaches the mocks only through `import.meta.env.MODE === "mock"`, which Vite replaces
statically: a production build contains neither MSW, the worker nor the fixtures.

Fixtures are generated from the REAL fleet, never hand-written:

```sh
npm run fixtures   # ECOSYSTEM_DIR=~/warehouse-systems/ecosystem FLEET_DIR=~/warehouse-systems REF=origin/develop
```

`scripts/build-fixtures.mjs` evaluates `catalog.contexts.mjs`, walks every
`specs/<ctx>/asyncapi.yaml` + `openapi*.yaml` with the ecosystem orphan sensor's extraction
rules, reads every checkout's `contracts/pinned.json`, `cmd/mcp` / `cmd/a2a`, and
warehouse-planning's `system/2.0.5` bundle. Modelled parts are flagged in `Evidence.note`
with `fixture:` (ops-agent MCP/A2A calls from its configmap, console MFE calls, snapshot history).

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
`public/fonts/`). Edge colours: REST blue-hi, event mint, MCP amber, A2A teal; provenance:
declared solid, derived dashed, pinned dotted. Amber otherwise only ever means "attention"
(warning / error findings). Strict CSP (`style-src 'self'`, no inline styles in markup; Cytoscape
styles are JS objects on a canvas; its injected `<style>` is pre-empted, see `CytoGraph.tsx`).
