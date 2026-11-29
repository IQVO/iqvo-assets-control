---
id: 0003-snapshot-persistence-and-import-queue
slug: /adr/0003-snapshot-persistence-and-import-queue
title: "3. Snapshot persistence and the import queue"
sidebar_label: "3. Persistence and queue"
sidebar_position: 3
description: "PostgreSQL only: snapshot-scoped normalized tables written in one transaction, an
  import queue claimed with FOR UPDATE SKIP LOCKED, and count-based retention."
---

# 0003. Snapshot persistence and the import queue

## Status

Accepted (2026-11-28). Amended the same day by ADR 0004: the **Schema** bullet below is superseded.
Migration `0002_fleet_model` dropped the landscape tables it names and created `resources`,
`relationships` and `findings` (the fleet model, every row scoped by `snapshot_id`); `snapshots`,
`snapshot_sources` and `pushed_bundles`, the one-transaction rule, the queue, the claim and the
retention below are unchanged.

## Context

The owner requires PostgreSQL. Several API replicas may run behind Kong, the database is reached
through PgBouncer in transaction pooling mode, and an import takes seconds to minutes (dozens of
GitHub requests). Reads must never see half an import.

Alternatives considered: one JSONB document per snapshot (simple, but every filter becomes a
document scan and the UI's per-relation queries cannot be indexed); an external queue (Kafka or a
job runner) for imports (rejected: ADR 0001 keeps Kafka out of v1 and the queue is tiny).

## Decision

- **Schema.** Normalized, snapshot-scoped tables (`snapshots`, `snapshot_sources`, `domains`,
  `applications`, `assets`, `operations`, `event_types`, `relations`, `relation_evidence`,
  `findings`), every key prefixed by `snapshot_id`, every child `ON DELETE CASCADE`. JSONB only for
  opaque payloads: event payload schema, business facets, finding evidence, stats. Pushed bundles
  live in `pushed_bundles` (application, version, sha256, files).
- **One transaction per import.** The fleet model and its findings are written with `COPY` inside the
  same transaction that moves the snapshot to `completed`; readers only ever select completed
  snapshots, so a crash leaves nothing visible. (Written "the landscape" when this ADR was first
  accepted; ADR 0004 renamed what the import writes, not how.)
- **Queue.** An import request is a `snapshots` row in `pending`. The worker goroutine inside
  `cmd/api` claims the oldest pending row with `SELECT ... FOR UPDATE SKIP LOCKED`, applies the
  aggregate's `Start` transition and commits (`importing`), so any number of replicas is safe.
  A request while one is pending returns that pending snapshot instead of queueing another.
  An `importing` row older than the stale timeout is failed (`abandoned`) so a crashed replica
  never blocks the queue.
- **Schedule.** `IMPORT_INTERVAL` (default `1h`; `0` = only on request) enqueues an import when the
  newest completed snapshot is older than the interval; at boot one is enqueued when no completed
  snapshot exists.
- **Retention.** After each import only the newest `SNAPSHOT_RETENTION` (default 50) completed
  snapshots are kept; failed snapshots older than the oldest kept one are removed too.
- **Migrations.** golang-migrate over embedded SQL in `migrations/`, run against
  `MIGRATIONS_DATABASE_URL` (a direct session connection) falling back to `DATABASE_URL`.
- **No in-memory runtime adapter.** `cmd/api` refuses to boot without `DATABASE_URL`; the memory
  adapters exist for unit and BDD tests only (fitness test `TestRuntimeBinaryHasNoInMemoryAdapters`).
- **Idempotency.** `POST /v1/snapshots` and `POST /v1/system-bundles` accept an optional
  `Idempotency-Key`; a replay with the same key answers the stored resource with
  `Idempotency-Replayed: true`, a reuse with a different bundle body answers 409.

## Consequences

- Reads load a whole snapshot (tens of applications, a few hundred event types and relations) and
  project it in the domain; the immutable snapshot is cached per process.
- Integration tests run on testcontainers PostgreSQL only.
