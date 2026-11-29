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
- `GET /v1/messages?kind&domain&system&service&channel&q`, `GET /v1/messages/{messageId}?version=` ->
  `ListMessages` (without schemas), `GetMessage` (a CloudEvents type, a message id or a catalog id)
- `GET /v1/channels`, `GET /v1/channels/{channelId}` -> `ListChannels`, `GetChannel` (id or address)
- `GET /v1/flows`, `GET /v1/flows/{flowId}` -> `ListFlows`, `GetFlow`
- `GET /v1/entities`, `GET /v1/entities/{entityId}` -> `ListEntities`, `GetEntity`
- `GET /v1/owners`, `GET /v1/owners/{ownerId}` -> `ListOwners`, `GetOwner`
- `GET /v1/resources/{type}/{resourceId}` -> `Resources` (`message` matches any message kind)
- `GET /v1/graph?lens&focus&depth&detail&types&provenance&streams` -> `Graph`
- `GET /v1/context-map?system` -> `ContextMap`
- `GET /v1/impact?target=<type>:<id>&depth` -> `Impact` (system, service, event, command, query,
  message, channel)
- `GET /v1/findings?severity&code&system` -> `ListFindings`
- `GET /v1/search?q` -> `Search` (best 50)

Every read takes `?snapshot=<id>|latest` (default `latest`) and answers the snapshot it read
(`snapshot: {id, completedAt, sources}`).

## Conventions

- Error shape: RFC 9457 `application/problem+json` with `type`
  (`https://errors.iqvo-assets-control.iqvo.dev/<code>`), `title`, `status`, `detail`, `instance` and
  `code`. Codes: bad-request, invalid-parameter, idempotency-key-invalid, idempotency-key-reused (409),
  invalid-bundle (422), bundle-version-exists (409), snapshot-not-found, snapshot-not-completed (409),
  `<resource>-not-found` (domain, system, service, message, channel, flow, entity, owner, focus, and
  the type of a Resources or impact target), not-found, dependency-unavailable (503), internal-error.
- Idempotency: POST takes an optional `Idempotency-Key` (1-128 printable ASCII); a replay answers the
  stored result with `Idempotency-Replayed: true`; the same key with a different request is 409.
- Lists answer `{snapshot, items: [...]}` and are `x-pagination-exempt: view` (one snapshot is
  bounded: about 50 systems, 160 services, 1,300 messages).
- Auth: none. Unauthenticated like every fleet REST/MCP endpoint (fleet revert 2026-09-11,
  `TestNoAuthMiddlewareReintroduced`).
