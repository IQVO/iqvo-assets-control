---
id: 0006-rest-resource-model
slug: /adr/0006-rest-resource-model
title: "6. The REST resource model"
sidebar_label: "6. REST resource model"
sidebar_position: 6
description: "v1 grows additively into a resource model: resource-oriented successors and sub-collections,
  opt-in cursor pagination, strict 400s, strong ETags with immutable caching of pinned reads, absolute
  links, and a Deprecation/Sunset policy for the three RPC-style reads."
---

# 0006. The REST resource model

## Status

Accepted (2026-11-29)

## Context

v0.1.0 is released and `spec-breaking` (oasdiff) is a required check on `main`, so v1 may only grow.
An audit of the live v1 API (2026-11-29) found:

- no pagination: `GET /v1/messages` answers 1.75 MB in one response, with no `Link` header;
- invalid query values accepted silently (`/v1/systems?scope=bogus` answered 200 with an empty list);
- no `ETag` or `Cache-Control`, although a completed snapshot never changes;
- three RPC-style reads that name the resource in a query parameter: `/v1/impact?target=&depth=`,
  `/v1/context-map?system=`, and `/v1/resources/{type}/{id}` (relationships under a generic name);
- missing sub-collections: the producers and consumers of a message existed in MCP only, and there was no
  `/v1/systems/{id}/services`, `/v1/domains/{id}/systems`, `/v1/messages/{id}/versions`,
  `/v1/channels/{id}/messages`, `/v1/owners/{id}/systems` or `/v1/systems/{id}/findings`;
- `POST /v1/snapshots` answered 202 with a relative `Location` (`snapshots/<id>`).

## Decision

### Resources and sub-resources

- Every resource is `/v1/{collection}/{id}` (domains, systems, services, messages, channels, flows,
  entities, owners, snapshots). What hangs off one resource is below it: a **sub-resource**
  (`/relationships`, `/impact`, `/context-map`) or a **sub-collection**. A sub-resource accepts every id
  its parent's own GET accepts (a message's catalog id, a channel's address) and answers
  `<resource>-not-found` for an unknown parent, never an empty list.
- Successors of the RPC-style reads: `GET /v1/{domains|systems|services|messages|channels|flows|entities|owners}/{id}/relationships`,
  `GET /v1/{systems|services|messages|channels}/{id}/impact?depth=` and
  `GET /v1/systems/{id}/context-map`. They call the same use cases and answer the same bodies.
- New sub-collections: `/v1/systems/{id}/services` (kind), `/v1/systems/{id}/findings` (severity, code),
  `/v1/domains/{id}/systems` (scope, q), `/v1/owners/{id}/systems` (direct owners),
  `/v1/channels/{id}/messages` (kind), `/v1/messages/{id}/versions` (each with `latest`),
  `/v1/messages/{id}/producers` and `/v1/messages/{id}/consumers`.
- `/v1/graph`, `/v1/search` and `/v1/snapshots/{id}/diff` stay as they are: they are views or results
  over the snapshot, not resources (`x-pagination-exempt: view`), and so are `/impact` and
  `/context-map`.
- Actors have no collection in v1, so `/v1/resources/actor/{id}` has no successor yet; its answer carries
  Deprecation and Sunset but no successor Link. An actors collection is a later, additive change.

### Pagination (opt-in)

- Every list and sub-collection takes `limit` (1-500) and `cursor`. Without either the whole collection is
  answered exactly as before (v1 compatibility); a cursor alone pages by 100.
- A paged answer adds `nextCursor` (the fleet guideline's R7 envelope `{items, nextCursor}`) and
  `page: {self, limit, next}`, plus `Link: <next>; rel="next"`. The order is the snapshot's stable order.
- The cursor is opaque (base64url of the snapshot id, the offset and the key of the last item). It is
  refused with `400 invalid-parameter` (`parameter: cursor`) when it is malformed, belongs to another
  snapshot, or its item is gone; when the item moved, the walk resumes after it. The `next` link pins
  `snapshot=<id>`, so one walk reads one snapshot even when a newer import completes mid-walk, and every
  page after the first is immutable-cacheable.
- The pagination lives in the application layer (`usecases.PageList`, `PageResources`,
  `PageSnapshots`), so the MCP adapter pages with the same rules and the same error vocabulary.

### Strict validation

Every enum or integer value a read takes is checked in the use case (`scope`, `kind`, `severity`,
`types`, `provenance`, `streams`, `focus`, `type`) or by the adapter's bounded integer parser (`depth`,
`limit`). A bad value answers `400 invalid-parameter` whose `detail` starts with the parameter and whose
new `parameter` member names it. MCP refuses the same values with the same slug.

### Caching

- Every GET representation carries a strong `ETag`: the first 128 bits of the SHA-256 of the exact body
  bytes, quoted. Every snapshot-scoped body names its snapshot, so the tag is in effect a hash of the
  snapshot id and the canonical body; a resource that is byte-identical in two snapshots keeps its tag,
  which is what a strong validator means (RFC 9110 8.8.1). `If-None-Match` (weak comparison, `*` too)
  answers `304` with the validators and no body.
- `Cache-Control: public, max-age=31536000, immutable` when `?snapshot=<id>` pins a snapshot, `no-cache`
  for `latest` (it moves at the next import) and for the snapshot history (statuses move). `Vary: Accept`
  on every GET. Problems carry no validator.

### Links

Every link (the 202 `Location`, `self` on list items and pages, `next`, the successor Link) is an
absolute path. Behind a gateway that strips a prefix (Kong, the Compose edge) the path carries the
gateway's `X-Forwarded-Prefix`, accepted only when it is a plain path (at most eight `/segment`s of
unreserved characters) and otherwise ignored, so a client cannot inject a header or an open redirect
through it. The 202 also carries `Retry-After: 10`.

### Deprecation policy

- `/v1/impact`, `/v1/context-map` and `/v1/resources/{type}/{id}` are `deprecated: true` with
  `x-sunset: 2027-06-01` in the spec. They keep their exact v1 bodies until the Sunset, so the released
  UI keeps working. Every answer (problems too) carries `Deprecation: @1795910400` (RFC 9745,
  2026-11-29), `Sunset: Tue, 01 Jun 2027 00:00:00 GMT` (RFC 8594) and, when the request names a resource,
  `Link: <successor>; rel="successor-version"` with the shared query parameters (`depth`, `snapshot`).
- `/v1/context-map` exists only with `?system=` (without it, it has always answered 400): the fleet-level
  view is `/v1/graph?lens=systems`, so the whole operation is deprecated.
- After the Sunset a deprecated operation may answer `410 Gone`, in a v1 minor release whose notes name
  it. Removing it from the spec is the only breaking step, and it is taken only after the web UI and
  every pinning consumer read the successors.

## Consequences

- Every change is additive: oasdiff reports no breaking change against v0.1.0 (new paths, optional
  parameters, optional response properties, response headers and the 304 status).
- Lists now carry `self` on every item (a few bytes per item); an unpaged list is otherwise unchanged.
- The web UI moves onto the successors in a later change (it is pinned to the deprecated reads today).
- MCP list tools' output schemas gain the optional `nextCursor` and `page`; ADR 0007 gives the tools the
  same pagination.
