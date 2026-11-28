---
paths:
  - "internal/adapters/inbound/http/**"
  - "apis/openapi*.yaml"
  - "apis/openapi/**"
---

# REST API (inbound adapter)

Route -> use case, kept in sync with apis/openapi.yaml (the contract the web UI is built against;
every answer is validated against it in `internal/adapters/inbound/http/*_test.go`). Kong serves it
under `/api/iqvo-assets-control/...`; CORS is Kong's job, not this adapter's.

- `GET /healthz` -> liveness (no use case); `GET /readyz` -> database ping
- `GET /v1/snapshots` -> `ListSnapshots`
- `POST /v1/snapshots` -> `RequestImport` (202, `Location: snapshots/{id}`, Idempotency-Key)
- `GET /v1/snapshots/{snapshotId}` -> `GetSnapshot`
- `GET /v1/snapshots/{snapshotId}/diff?against=` -> `Diff` (default: the previous completed one)
- `POST /v1/system-bundles` -> `PushBundle` (201, Idempotency-Key)
- `GET /v1/domains`, `GET /v1/domains/{domainId}` -> `ListDomains`, `GetDomain`
- `GET /v1/applications?domain&kind&q`, `GET /v1/applications/{applicationId}` -> `ListApplications`,
  `GetApplication`
- `GET /v1/events?domain&producer&consumer&stream&q`, `GET /v1/events/{eventType}` -> `ListEvents`,
  `GetEvent`
- `GET /v1/relations?from&to&technology&provenance` -> `ListRelations`
- `GET /v1/graph?granularity&technology&domain&provenance&streams&focus&depth` -> `Graph`
- `GET /v1/impact?target=application:<id>|event:<type>|operation:<assetId>#<operationId>&depth` ->
  `Impact`
- `GET /v1/findings?severity&code&application` -> `ListFindings`
- `GET /v1/search?q` -> `Search`

Every read takes `?snapshot=<id>|latest` (default `latest`) and answers the snapshot it read
(`snapshot: {id, completedAt, sources}`).

## Conventions

- Error shape: RFC 9457 `application/problem+json` with `type`
  (`https://errors.iqvo-assets-control.iqvo.dev/<code>`), `title`, `status`, `detail`, `instance` and
  `code`. Codes: bad-request, invalid-parameter, idempotency-key-invalid, idempotency-key-reused (409),
  invalid-bundle (422), bundle-version-exists (409), snapshot-not-found, snapshot-not-completed (409),
  domain-not-found, application-not-found, event-type-not-found, not-found, dependency-unavailable
  (503), internal-error.
- Idempotency: POST takes an optional `Idempotency-Key` (1-128 printable ASCII); a replay answers the
  stored result with `Idempotency-Replayed: true`; the same key with a different request is 409.
- Lists answer `{items: [...]}` and are `x-pagination-exempt` (one snapshot is bounded: about 60
  applications, a few hundred event types and relations).
- Auth: none. Unauthenticated like every fleet REST/MCP endpoint (fleet revert 2026-09-11,
  `TestNoAuthMiddlewareReintroduced`).
