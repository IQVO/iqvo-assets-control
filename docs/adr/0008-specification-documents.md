---
id: 0008-specification-documents
slug: /adr/0008-specification-documents
title: "8. Specification documents per system"
sidebar_label: "8. Specification documents"
sidebar_position: 8
description: "Every snapshot stores each system's OpenAPI, AsyncAPI, MCP server card and primitives and A2A agent
  card, content-addressed and checked against SHA256SUMS. REST and two L1 MCP tools serve them, and the UI
  renders them with Redoc, the AsyncAPI React component and the ORD A2A card view under a nonce-based CSP."
---

# 0008. Specification documents per system

## Status

Accepted (2026-11-29)

## Context

The registry derives its model (services, messages, channels, sends/receives) from the specifications the
fleet publishes, but it showed none of the documents themselves. The owner put it this way: "i can't see any
page to see the openapi, asyncapi, mcp and agents; each system must have a page to see it". A design-time
registry has to answer "what is the contract of this system, at this snapshot, and can I trust these bytes?"
for people (the UI) and for agents (MCP) alike.

There are two sources for a document (ADR 0002):

- **The System Assets bundle** of a repository: `system/<version>/openapi/openapi.yaml`,
  `asyncapi/asyncapi.yaml`, `mcp/server-card.json`, `mcp/primitives.json` and `a2a/agent-card.json`, listed
  in the bundle's `SHA256SUMS`.
- **The ecosystem's EventCatalog**, which carries an `openapi.yaml` or `asyncapi.yaml` next to a catalog
  service: a copy, with nothing to verify it against.

The constraints were:

- v1 REST changes stay additive (v0.1.0 is released, oasdiff gates `main`).
- MCP stays read-only L1 (ADR 0005).
- The production web CSP is `style-src 'self'; script-src 'self'`, with no `unsafe-inline` and no
  `unsafe-eval`.
- Amber is reserved for findings.

## Decision

### Storage: content-addressed, per snapshot

Migration `0003_specifications` adds two tables:

- **`specification_documents`** (`sha256` PK, `size`, `content BYTEA`) holds each distinct document once.
- **`specifications`** holds one reference per snapshot and document. It records the system, the service,
  the kind (`openapi`, `asyncapi`, `mcp-server-card`, `mcp-primitives`, `a2a-agent-card`), the source
  (`bundle` | `ecosystem`), the path, the bundle version, the spec version, the media type, the `sha256`,
  the size, the integrity, the repository and the commit.

References are removed with their snapshot (`ON DELETE CASCADE`). The prune that drops a snapshot also
deletes the documents no snapshot references any more. Unchanged documents are therefore shared by every
retained snapshot.

Evidence from two live imports of the fleet into a scratch database:

| | First import | Second import |
|---|---|---|
| References | 180 | 360 (two snapshots) |
| Distinct documents stored | 180 (26,413,253 bytes) | 180 (26,413,253 bytes), unchanged |

### Integrity against SHA256SUMS

Each bundle document gets an `integrity` value:

- `verified`: `SHA256SUMS` lists it with the digest of its bytes.
- `mismatch`: `SHA256SUMS` lists it with another digest.
- `unlisted`: the bundle has a `SHA256SUMS` that does not list it.
- `unchecked`: there is nothing to check against (an ecosystem copy, or a bundle without `SHA256SUMS`).

`mismatch` and `unlisted` raise the finding `SPECIFICATION_DIGEST_MISMATCH` on the system. The document is
still stored and shown, with its integrity marked in amber (a finding).

Live import (53 systems, 180 documents):

- 88 `verified`, 92 `unchecked` (ecosystem copies), 0 mismatches.
- Systems publishing each kind:

| Kind | Systems | From the bundle | From the ecosystem copy |
|---|---|---|---|
| OpenAPI | 42 | 18 | 42 |
| AsyncAPI | 42 | 18 | 42 |
| MCP server card and primitives | 16 | 16 | 0 |
| A2A agent card | 16 | 16 | 0 |

### REST (additive)

**`GET /v1/systems/{systemId}/specifications`** lists the system's documents. Each item carries
`links.self`; the snapshot ref comes first.

**`GET /v1/systems/{systemId}/specifications/{kind}?source=&path=`** returns one document:

- **Bytes:** byte for byte as stored, or converted.
- **Content negotiation on `Accept`:** the stored media type, `application/yaml`, `application/json` (YAML
  converted) or `text/plain`. Nothing acceptable is 406 `not-acceptable`.
- **Errors:** an unknown kind or source is 400 `invalid-parameter` (with `parameter`). A missing document is
  404 `specification-not-found`.
- **Integrity header:** `Repr-Digest` (RFC 9530) on unconverted answers.

Both operations use ADR 0006's shared caching:

- The list is an ordinary JSON read (`read` → `represent`): strong ETag, `Vary: Accept`, 304.
- The document's ETag is its `sha256` (`"<sha256>+json"` when converted).
- `Cache-Control` and the If-None-Match evaluation come from the same helpers (`cacheControl`,
  `notModified`): `immutable` for a pinned `?snapshot=`, `no-cache` for latest.

The list is `x-pagination-exempt: view`: at most a handful of documents per system. oasdiff against
develop and against v0.1.0 reports "No breaking changes".

### MCP (L1, read-only)

**`list_specifications(system_id, snapshot?)`** lists the document references.

**`get_specification(system_id, kind, source?, path?, snapshot?)`** returns one document as JSON text (YAML
converted):

- Capped at 128 KiB, with `truncated` and `notice` (the REST link to the whole document), because a model's
  context is not the place for a 200 KB OpenAPI document.
- Integrity and digest are reported.

There is also a resource template, `iqvo-assets-control://systems/{systemId}/specifications/{kind}`. The
curated registry golden pins the 15 tools.

### UI: established viewers, lazy, under the production CSP

**Pages.** `/systems/:id/openapi | asyncapi | mcp | agents`. They are linked from the system page header
(ResourcePage `nav` slot, one link per page with document counts, muted when empty) and from a service's
quick reference. Each page shows:

- **A header per document:** source, version, spec version, integrity, digest, size, path, commit.
- **A Rendered / Raw switch.** Raw is highlighted text with copy and download.
- **A source picker** (bundle or ecosystem copy) when both exist.

**Viewers.**

- **OpenAPI: Redoc** (`redoc` 2.5, `RedocStandalone`). Themed from the landing-page tokens through
  `theme`: the tokens are read from `:root` at runtime, because Redoc derives shades with polished and
  needs concrete colours. Redoc's warning colour is navy, not amber. Search is disabled because its index
  runs in a `blob:` worker.
- **AsyncAPI: `@asyncapi/react-component`**, its parser-less build. Its stylesheet (`styles/default.min.css`)
  is bundled, with no CDN, and restyled to the tokens; no orange or purple survives.
- **Agents: `@open-resource-discovery/a2a-editor/card-view`** (`AgentCardView`, `readOnly`,
  `showConnection={false}`) plus `/styles`, re-themed through its `--ord-*` variables. It is never the
  playground, the Monaco editor or the chat: at design time nothing calls an agent. The theme is forced to
  light because the registry is light only.
- **MCP: a native view.** We looked for an embeddable design-time MCP viewer and found none. The MCP
  Inspector is an application that connects to a live server; there is no component that renders a server
  card plus `primitives.json` offline. The view shows:
  - the server card (name, version, transports and protocol versions, repository);
  - the tools, each with its authority (`_meta["com.warehouse/authority"]`, else derived from
    `readOnlyHint` and marked "from hints"), its behaviour hints, and its input and output schemas in an
    expandable JSON-schema tree;
  - resources, resource templates and prompts.

**Lazy loading.** Every viewer is a dynamic import inside the lazily loaded `SystemSpecs` route chunk, so
the graph and catalog pages never download them. Measured with `VITE_BASE=/assets-control/ vite build`:

| Chunk | develop (c9cfe29) | this change |
|---|---|---|
| Eager JS+CSS (index, react-vendor, runtime) | 516.8 kB (149.3 kB gz) | 521.1 kB (150.6 kB gz) |
| `SystemSpecs` (page, MCP view, raw view) | none | 19.6 kB (6.3 kB gz) + 11.0 kB CSS |
| `RedocViewer` | none | 1,087 kB (320.5 kB gz) |
| `AsyncApiViewer` | none | 233 kB (59.5 kB gz) + 24.3 kB CSS |
| `A2AViewer` | none | 812 kB (244.6 kB gz) + 93.6 kB CSS |

The react-vendor rule now matches only React, ReactDOM, the router and the scheduler. The old
`node_modules/react` prefix would have pulled the viewers' `react-*` dependencies into the eager chunk.

### CSP: a per-response style nonce, nothing else relaxed

Each viewer was verified in Chromium against the built `dist` served by `web/nginx.conf` and
`web/security-headers.conf` (nginx-unprivileged 1.31), behind `deploy/compose/edge.conf` (only its upstream
host names changed). That is the Compose topology, not the vite dev server. `web/scripts/spec-shots.mjs`
records `securitypolicyviolation` events and console errors.

The first run found these violations:

1. **Redoc / styled-components** insert `<style>` elements, which `style-src 'self'` refuses.
2. **Redoc's style-loader** injects perfect-scrollbar's CSS while the module loads, before
   `RedocStandalone` applies its `nonce` option.
3. **Redoc's sidebar** shows an `<img>` from `https://cdn.redoc.ly` (`img-src 'self' data:`).
4. **zod** (in the A2A card view) probes `new Function("")`. The refusal is caught, but it is still a
   reported `script-src` violation.
5. **The AsyncAPI component** constructs the full `@asyncapi/parser` (Spectral and Ajv) when its helpers load.
   Ajv compiles validators with `new Function`, and the bundle was 2.3 MB.

Fixes, in the preferred order of the brief:

- **Nonce.** `security-headers.conf` sends `style-src 'self' 'nonce-$request_id'`. `$request_id` is 128
  random bits per request. It also carries `sub_filter '__CSP_NONCE__' '$request_id'; sub_filter_once off;`,
  which writes the same value into `index.html`'s `<meta name="sc-nonce" content="__CSP_NONCE__">`.
  - styled-components reads that meta; Redoc gets it through its `nonce` option (`lib/cspNonce.ts`).
  - `index.html` (and the SPA fallback) is `Cache-Control: no-store`, so a stored page can never carry a
    stale nonce.
  - The chart's `web-configmap.yaml` renders the same directives. `tests/render_test.sh` asserts the nonce,
    the `sub_filter`, the absence of `unsafe-*`, and equality with the image's copy apart from
    `connect-src`.
  - `vite preview` mimics nginx with a fresh nonce per navigation. `verify:base` asserts that the
    placeholder is in `index.html` exactly once.
- **Redoc's two leftovers** are fixed by a build-time patch of `redoc.browser.lib.js` (the `iqvo-redoc-csp`
  Vite plugin):
  - style-loader's nonce falls back to the same meta;
  - the CDN logo becomes a 1×1 `data:` SVG, hidden by CSS.

  A missing patch target fails the build, so a Redoc upgrade is re-checked rather than silently regressing.
- **zod** is set to `config({ jitless: true })` in a module imported before the a2a-editor.
- **AsyncAPI without eval.** The viewer gets a document built by `asyncapiDocument.ts`. That module
  dereferences local `$ref`s into one object graph (recursive schemas become cycles) and then runs the
  parser's own non-validating steps on the parser's own models: `applyUniqueIds`, `createAsyncAPIDocument`,
  the parsed markers, `checkCircularRefs`, `applyTraits` and `anonymousNaming`.
  - Vite aliases `@asyncapi/parser`, `@asyncapi/{avro,openapi,protobuf}-schema-parser` and
    `@asyncapi/specs` to small shims inside the viewer chunk. No Spectral, Ajv or JSON-Schema corpus ships;
    the chunk went from 2.3 MB to 233 kB.
  - The registry shows published documents and does not validate them; the producing repository's CI does.

After these fixes, every page was clean at 1920, 1440, 1024 and 390 px (system overview, OpenAPI, AsyncAPI,
MCP, Agents):

- 0 CSP violations and 0 console errors;
- every `<style>` element carries the nonce (Redoc: 2 of 2);
- the header nonce equals the meta nonce;
- no horizontal overflow.

`'unsafe-inline'` and `'unsafe-eval'` appear nowhere.

## Consequences

- Snapshots are larger: the fleet's documents are about 25 MiB per distinct set, shared across retained
  snapshots. `MaxFileBytes` (4 MiB per bundle file) bounds a single document.
- The web image's CSP now has one per-response element. Any other nginx in front of the UI must pass
  `index.html` through untouched (the Compose edge and the cluster's web gateway proxy it as is) and must
  not cache it.
- Redoc is patched at build time. An upgrade that moves the patched code fails the build and must be
  re-verified with `scripts/spec-shots.mjs`.
- The AsyncAPI viewer depends on `@asyncapi/parser` internals (`esm/` deep imports). Upgrades are pinned in
  the lockfile and covered by `src/lib/spec.test.ts`, which builds both a 2.x and a 3.x document.
- The A2A card view's "Validation" tab runs its rulesets locally (zod, jitless). It makes no network call:
  no URL loading, and the connection card is off.
- Snapshots completed before migration 0003 have no specification references. Their pages show the
  empty state until the next import.
