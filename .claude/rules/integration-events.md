---
paths:
  - "internal/adapters/**/kafka/**"
  - "internal/adapters/outbound/events/**"
  - "apis/asyncapi*"
---

# Integration events

iqvo-assets-control publishes and consumes NO events in v1 (ADR 0001: PostgreSQL only, no Kafka). There
is no apis/asyncapi.yaml, no CloudEvents helper, no outbox and no Kafka adapter; the event fitness tests
in internal/architecture skip because there is no AsyncAPI contract.

Adding the first event (for example a "landscape changed" fact once a consumer exists) is a new
cross-context contract: write the ADR first, then follow the fleet CloudEvents 1.0 rule and the
`how-to-add-an-integration-event` skill (structured mode, `com.<org>.platform.iqvo-assets-control.<entity>.<Event>`
type, transactional outbox, apis/asyncapi.yaml).

The CloudEvents types this service READS from other contracts are parsed by
`internal/domain/landscape` (events.go), mirroring the ecosystem orphan sensor (ADR 0002).
