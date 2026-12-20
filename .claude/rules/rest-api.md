---
paths:
  - "internal/adapters/inbound/http/**"
  - "apis/openapi*.yaml"
  - "apis/openapi/**"
---

# REST API (inbound adapter)

Route -> use case, kept in sync with apis/openapi.yaml (the contract the web UI is built against;
every answer is validated against it in `internal/adapters/inbound/http/*_test.go`). Kong serves it
under `/api/iqvo-assets-control/...`; CORS is Kong's job, not this adapter's. Shapes: ADR 0004.

- `GET /healthz` -> liveness (no use case); `GET /readyz` -> database ping
- `GET /v1/snapshots` -> `ListSnapshots`
- `POST /v1/snapshots` -> `RequestImport` (202, `Location: snapshots/{id}`, Idempotency-Key)
- `GET /v1/snapshots/{snapshotId}` -> `GetSnapshot`
- `GET /v1/snapshots/{snapshotId}/diff?against=` -> `Diff` (default: the previous completed one)
- `POST /v1/system-bundles` -> `PushBundle` (201, Idempotency-Key)
- `GET /v1/domains`, `GET /v1/domains/{domainId}` -> `ListDomains`, `GetDomain`
- `GET /v1/systems?domain&scope&q`, `GET /v1/systems/{systemId}` -> `ListSystems`, `GetSystem`
- `GET /v1/systems/{systemId}/specifications`, `GET /v1/systems/{systemId}/specifications/{kind}?source=` ->
  `ListSpecifications`, `GetSpecification` (kind openapi | asyncapi | mcp-server-card | mcp-primitives |
  a2a-agent-card; source bundle (default) | ecosystem; the document as stored or as JSON per Accept)
- `GET /v1/services?system&domain&kind`, `GET /v1/services/{serviceId}` -> `ListServices`, `GetService`
  (one per system, ADR 0009; a former per-interface id answers 301 to the system's service, keeping the
  sub-path and query, with Deprecation, Sunset 2027-06-01, Link successor-version, X-Forwarded-Prefix honoured)
- `GET /v1/services/{id}/containers`, `GET /v1/services/{id}/interfaces` -> `ServiceContainers`, `ServiceInterfaces`
- `GET /v1/containers?system&service&kind`, `GET /v1/containers/{containerId}` -> `ListContainers`, `GetContainer`
- `GET /v1/messages?kind&domain&system&service&channel&q`, `GET /v1/messages/{messageId}?version=` ->
  `ListMessages` (without schemas), `GetMessage` (a CloudEvents type, a message id or a catalog id)
- `GET /v1/channels`, `GET /v1/channels/{channelId}` -> `ListChannels`, `GetChannel` (id or address)
- `GET /v1/agent-surfaces?system&domain&kind&authority&q`, `GET /v1/agent-surfaces/{surfaceId}` -> `ListAgentSurfaces`, `GetAgentSurface`
- `GET /v1/decisions?system&collection&scope&status&q`, `GET /v1/decisions/{decisionId}`, `GET /v1/decisions/{decisionId}/text` -> `ListDecisions`, `GetDecision`, `GetDecisionText` (ADR 0016; the text is `text/markdown`, ETag = sha256)
- `GET /v1/flows`, `GET /v1/flows/{flowId}` -> `ListFlows`, `GetFlow`
- `GET /v1/journeys`, `GET /v1/journeys/{journeyId}` -> `ListJourneys`, `GetJourney` (ADR 0012)
- `GET /v1/entities`, `GET /v1/entities/{entityId}` -> `ListEntities`, `GetEntity`
- `GET /v1/owners`, `GET /v1/owners/{ownerId}` -> `ListOwners`, `GetOwner`
- Sub-collections: `GET /v1/systems/{id}/{services,findings}`, `/v1/domains/{id}/systems`,
  `/v1/owners/{id}/systems`, `/v1/channels/{id}/messages`, `/v1/messages/{id}/{versions,producers,consumers}`
- Relationships and impact of one resource: `GET /v1/{collection}/{id}/relationships` -> `Resources`,
  `GET /v1/{systems|services|messages|channels}/{id}/impact?depth` -> `Impact`,
  `GET /v1/systems/{id}/context-map` -> `ContextMap`
- DEPRECATED (ADR 0006; `Deprecation`, `Sunset: 2027-06-01`, `Link rel=successor-version`; bodies frozen):
  `GET /v1/resources/{type}/{resourceId}`, `GET /v1/context-map?system`, `GET /v1/impact?target` (the
  successors above). `GET /v1/context-map` without `system` (the fleet map) is not deprecated.
- `GET /v1/graph?lens&focus&depth&detail&types&provenance&streams` -> `Graph`
- `GET /v1/context-map` -> `ContextMap` (the fleet map)
- `GET /v1/findings?severity&code&rule&system` -> `ListFindings` (`rule` is an id or a prefix such as `agent-`)
- `GET /v1/search?q` -> `Search` (best 50)
- The architecture explorer (ADR 0015): `GET /v1/resources/{type}/{resourceId}/briefing` -> `Briefing`,
  `GET /v1/paths?from&to&maxHops` -> `Paths` (maxHops 1..6, default 4; a domain/owner/flow end is invalid-parameter),
  `GET /v1/systems/{systemId}/integration-options?consumer` -> `IntegrationOptions` (consumer must differ from the
  provider); an unknown element is `<type>-not-found` (`message-not-found` for any message kind).

Every read takes `?snapshot=<id>|latest` (default `latest`) and answers the snapshot it read
(`snapshot: {id, completedAt, sources}`).

## Conventions

- Error shape: RFC 9457 `application/problem+json` with `type`
  (`https://errors.iqvo-assets-control.iqvo.dev/<code>`), `title`, `status`, `detail`, `instance` and
  `code`. Codes: bad-request, invalid-parameter, idempotency-key-invalid, idempotency-key-reused (409),
  invalid-bundle (422), bundle-version-exists (409), snapshot-not-found, snapshot-not-completed (409),
  `<resource>-not-found` (domain, system, service, message, channel, flow, journey, entity, owner, focus, and
  the type of a Resources or impact target), not-found, dependency-unavailable (503), internal-error.
- Idempotency: POST takes an optional `Idempotency-Key` (1-128 printable ASCII); a replay answers the
  stored result with `Idempotency-Replayed: true`; the same key with a different request is 409.
- Lists answer `{snapshot, items: [...]}` and page opt-in: `?limit=1..500&cursor=` answers `nextCursor`,
  `page {self, limit, next}` and `Link rel=next` (pinned to the snapshot); without `limit` the whole
  collection (v1 compatibility, ADR 0006).
- Caching: a strong ETag on every GET (If-None-Match -> 304); `Cache-Control: public, max-age=31536000,
  immutable` for a pinned `?snapshot=<id>`, `no-cache` otherwise. Links are absolute and
  X-Forwarded-Prefix-aware; POST /v1/snapshots answers `Location: /v1/snapshots/{id}` + `Retry-After: 10`.
- Auth: none. Unauthenticated like every fleet REST/MCP endpoint (fleet revert 2026-09-11,
  `TestNoAuthMiddlewareReintroduced`).
