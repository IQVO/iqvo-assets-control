---
id: 0002-sources-and-derivation-rules
slug: /adr/0002-sources-and-derivation-rules
title: "2. Sources and derivation rules"
sidebar_label: "2. Sources and derivation"
sidebar_position: 2
description: "Which files an import reads, how domains, applications, assets, event types and the
  three kinds of relation are derived from them, and which findings are computed."
---

# 0002. Sources and derivation rules

## Status

Accepted (2026-11-28). Amended 2026-11-29: the CloudEvents type shape accepts the fleet
standard's breaking-version suffix (`.v2`, `.v3`, ...), which the fleet had started to publish
(network-fulfillment ADR 0016) and which the first shape silently dropped.
Amended 2026-12-03: a new source, owned by this registry rather than read from GitHub: the journeys of
`config/journeys/<id>.yaml`, embedded in the binary and released with it like `config/applications.yaml`
([ADR 0012](0012-journeys.md)). Their hand-offs are proven from the derived flows; structural errors are build-time
errors, and `JOURNEY_UNKNOWN_FLOW` / `JOURNEY_BROKEN_HANDOFF` join the fleet findings.
Amended 2026-12-12: a bundle no longer overrides an application's domain (section 3). The domain
comes from the catalog (a context's `subdomain`) or the registry (any other application); a
bundle's `subdomain` block fills it in only for an application neither source knows.

## Context

The landscape must be reproducible from versioned files and comparable with the fleet's own
sensors (the ecosystem orphan sensor in particular), or nobody will trust it. GitHub's REST API is
rate limited (60 requests per hour without a token), so the importer has to be frugal and must
record exactly which commit it read.

## Decision

Every source is read from GitHub over HTTPS and resolved to a commit SHA that is recorded in the
snapshot. `GITHUB_TOKEN` is optional; without it a small run works and a full fleet run may hit the
rate limit, in which case the import fails with that reason (it never completes half a landscape).

### 1. Ecosystem (`ECOSYSTEM_REPOSITORY`, default `IQVO/ecosystem`, ref `ECOSYSTEM_REF`, default `develop`)

One commit lookup plus one tarball download. From it:

- `catalog.contexts.mjs` is EVALUATED with a pure-Go JavaScript engine (goja) after stripping the
  `export` keywords; `SUBDOMAINS` and `CONTEXTS` are read back as JSON. The module is never
  regex-parsed.
- `specs/<ctx>/asyncapi.yaml` (AsyncAPI 2.6 and 3.0) and `specs/<ctx>/openapi*.yaml`.
- `specs/no-consumer-reasons.yaml` (type -> reason allowlist).

Event rules mirror `scripts/check-orphan-events.mjs` exactly:

- The channel name is the AsyncAPI 3 `address` when it is a string, else the channel key.
- CloudEvents types are read from STRUCTURAL positions only (`type` literal, `type.const`,
  `type.enum` matching `^com\.(warehouse|retailnetwork)\.[a-z-]+\.[a-z-]+\.[a-zA-Z]+\.[A-Z][A-Za-z0-9]+(\.v[0-9]+)?$`),
  never from `description`, `summary` or `title`, with local `$ref`s resolved once. A versioned
  type (`...networkorder.NetworkOrderAcknowledged.v2`, a breaking change published as a new type
  per the fleet CloudEvents standard) is its own event, keyed by its full type; its event name
  is the part before the suffix, which is how the catalog files it (the unsuffixed page).
- A channel's OWNER is the context whose `topics` list it. A type declared on an owned channel is
  produced by the owner only when its context segment (4th dot segment; `work-planning` maps to
  `wes-work-planning`) is the owner; a foreign type quoted on an owned channel is ignored.
- A type declared on a channel the context does NOT own is a consumer declaration. When the type
  is produced, it yields a `derived` subscription producer -> consumer; when no context produces it,
  it yields a `DANGLING_SUBSCRIPTION` finding.
- The no-consumer reason is, in priority order: the message's `x-no-consumer-reason`, the owned
  channel's `x-no-consumer-reason`, the allowlist entry.
- Only types with an `.events` channel take part in the orphan rules; `.analytics` channels are
  recorded (stream `analytics`) but never produce orphan findings.

### 2. Application set

Ecosystem `CONTEXTS` (kind bounded-context) + `config/applications.yaml` (non-context applications,
each verified against `gh repo list IQVO` and its README) + any repository whose ref carries a
`system/` folder or a pushed bundle.

Every registry entry (domain or application) names its `owners`: the catalog's user or team ids,
the ones EventCatalog's `OWNERS` carry. The fleet model resolves them the way it resolves a
bundle's owners (`declared`, an unknown id being a user named by its id), so a registry entry is
never an `UNOWNED_RESOURCE`; a bundle, or the catalog's entry for a domain it defines too,
overrides them.

The same registry carries the journeys of `config/journeys/` (amended 2026-12-03, ADR 0012): editorial
end-to-end stories over the derived flows, parsed strictly at boot; they derive no application and
no relation, only the journey resources and their findings.

### 3. System bundles

For every non-archived repository of `GITHUB_ORG` the importer lists `system/` at the resolved
commit and picks the highest SemVer folder; it reads `application.yaml`, `system-assets.yaml`,
`interactions.yaml` and every asset document `system-assets.yaml` lists. A bundle OVERRIDES the
catalog facts of its application (standard P-4: name, kind, classification, tier, purpose,
publishes, tags, owners) and REPLACES its catalog-derived assets. Its interactions and
subscriptions become `declared` relations with their business facets.

It never overrides the DOMAIN (amended 2026-12-12). A context's domain is its ecosystem
`subdomain`, any other application's is its registry entry, and a bundle's own `subdomain` block
is bootstrapped from that same catalog entry (standard 0.3): a bundle that names another domain
is stale, not deciding. Until this amendment a stale bundle kept a context in the domain it had
left, so a domain change in the catalog only reached the registry after every bundle was rebuilt
(the WCS contexts moved from `wes` to `wcs`, three release bundles behind). The block names the
domain only for an application neither the catalog nor the registry knows (a pushed bundle).

`POST /v1/system-bundles` accepts a pushed bundle (stored, used by the next import). A GitHub
bundle of the same or a higher version wins over a pushed one.

Event types and `derived` relations are always computed from the ecosystem copies, so the counts
stay comparable with the orphan sensor; bundles add declared edges and business facets.

### 4. Pinned contracts

`contracts/pinned.json` at the resolved commit (`{pins:[{local, repo, path, ref}]}`). A pin whose
`repo` is another application yields a `pinned` relation: an `openapi*` path is `rest` (pinning
repo -> producer), an `asyncapi*` path is an event subscription (producer -> pinning repo).
Self-pins and pins of non-applications are ignored.

### 5. Findings (domain package `internal/domain/finding`, one table-driven rule each)

| code | severity | rule |
|---|---|---|
| `ORPHAN_EVENT` | warning | an `.events` type with no consumer and no reason |
| `ORPHAN_EVENT_REASONED` | info | an `.events` type with no consumer and a written reason |
| `DANGLING_SUBSCRIPTION` | warning | a consumer declares a type nobody produces |
| `CROSS_ORG_EVENT` | error | a `retailnetwork` application consumes a `warehouse.*` channel or vice versa |
| `MISSING_BUNDLE` | info | an application has no `system/<version>/` bundle |
| `UNDECLARED_DEPENDENCY` | info | a pinned REST dependency of an application WITH a bundle has no declared `rest` interaction to that provider |
| `UNRESOLVED_INTERACTION` | warning | a declared relation targets an asset or operation that is not in the landscape |
| `FORBIDDEN_SIBLING_CALL` | error | a rest/mcp/a2a relation FROM process-path-management or labor-performance (standard C-5) |

These are the landscape's rules. The fleet model adds three of its own over the landscape and the
catalog's front matter: `CATALOG_KIND_MISMATCH`, `CATALOG_DRIFT` and `UNOWNED_RESOURCE`
(`internal/domain/fleet/findings.go`); ADR 0004 defines them.

## Consequences

- ORPHAN counts are directly comparable with `node scripts/check-orphan-events.mjs --json`.
- A repo without a token-friendly layout costs two API calls (commit + `system/` listing); file
  contents come from `raw.githubusercontent.com` at the commit and do not count against the API
  limit. Repeated imports send `If-None-Match` and a 304 is free.
- Channel declarations themselves are not persisted: they only feed relations and findings at
  import time.
