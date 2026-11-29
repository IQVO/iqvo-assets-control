---
id: 0007-mcp-read-parity-and-snapshot-refresh
slug: /adr/0007-mcp-read-parity-and-snapshot-refresh
title: "7. MCP read parity and the snapshot refresh"
sidebar_label: "7. MCP parity + refresh"
sidebar_position: 7
description: "The MCP server reaches every REST read through six well-typed tools with REST's pagination and
  errors, and gains ONE write, request_snapshot_refresh at authority L3, on a read-write pool used by the
  import queue only. Supersedes ADR 0005's read-only charter."
---

# 0007. MCP read parity and the snapshot refresh

## Status

Accepted (2026-11-29). Supersedes the "read-only" parts of [ADR 0005](0005-read-only-mcp-server.md)
(the tool set, "requesting an import stays REST-only", the read-only wiring of `cmd/mcp`); the rest of
ADR 0005 (transport, server card, error vocabulary, no auth) stands.

## Context

The owner's decision (2026-11-29): MCP gets full READ parity with REST, plus ONE write, "request a snapshot
refresh", at authority L3; pushing a System Assets bundle stays REST-only. ADR 0005's thirteen tools left
most of v1 unreachable for an agent: services, messages, flows, entities and owners as lists, channels,
entities and owners by id, the snapshot history and diff, the context map, the graph, and every
sub-collection ADR 0006 added. An agent that found drift also had no way to ask for a fresh import
without a person calling `POST /v1/snapshots`.

## Decision

### Read parity: six tools, not thirty

Thirty near-duplicate tools (`list_services`, `list_entities`, `get_owner`, ...) would flood an agent's
tool list and drift from one another. Instead every REST read is reachable through a few well-typed
tools, each read-only, idempotent, closed-world and authority L1, over the SAME use cases (the `Reads`
seam that `usecases.Reader` implements):

| Tool | REST twin |
|---|---|
| `list_resources(collection, filters, limit, cursor, snapshot)` | `GET /v1/{domains,systems,services,messages,channels,flows,entities,owners,findings,snapshots}` |
| `get_resource(collection, id, version, snapshot)` | `GET /v1/{collection}/{id}`, `GET /v1/snapshots/{id}` |
| `list_related(collection, id, relation, filters, limit, cursor, snapshot)` | `GET /v1/{collection}/{id}/{relationships,services,findings,systems,messages,versions,producers,consumers}` |
| `get_context_map(system_id, snapshot)` | `GET /v1/systems/{id}/context-map` |
| `get_graph_summary(lens, focus, depth, detail, types, provenance, streams, top, snapshot)` | `GET /v1/graph`, summarised |
| `diff_snapshots(snapshot_id, against)` | `GET /v1/snapshots/{id}/diff` |

- `collection` and `relation` are closed enumerations named in each tool's schema; a filter the
  collection or relation does not take is `invalid-parameter` naming it (REST would ignore an unknown
  query parameter, but an agent that passes one has misunderstood the tool).
- Pagination is REST's: `limit` 1-500 answers one page with `nextCursor` and `page {limit}`; the cursor
  is the same opaque, snapshot-bound value (`usecases.PageList`, `PageResources`, `PageSnapshots`), so an
  agent and a REST client fail the same way (`invalid-parameter`, `parameter: cursor`). Without `limit`
  the whole collection is answered, as REST does.
- The graph is summarised (counts by node type, relationship type and technology, the most connected
  nodes) instead of returned whole: the systems lens alone is thousands of nodes and edges at detail
  `all`, far beyond a useful tool result; an agent drills in with `get_resource` and `list_related`.
- The thirteen tools of ADR 0005 stay unchanged, so agents already using them keep working.
- Specification documents (`list_specifications`, `get_specification`) are ADR 0008's.

### One write: `request_snapshot_refresh`

- Authority **L3** (it changes state; the caller is accountable), `readOnlyHint: false`,
  `destructiveHint: false` (it only queues an import; a completed snapshot never changes),
  `idempotentHint: true` through a REQUIRED `idempotency_key` (REST's rule: 1-128 printable ASCII). A
  repeated key answers the same snapshot with `replayed: true`; while an import is pending or running
  the request answers that one, like `POST /v1/snapshots`. The answer carries the snapshot and its
  REST `location`.
- Optional `initiated_by` (Agentic Standard v2 attribution): the agent the caller acts for, recorded on
  the snapshot request as `initiatedBy {name, via: mcp}` (migration 0004 adds `initiated_by` and
  `initiated_via` to `snapshots`; REST shows it on the snapshot). REST, the schedule and the boot import
  never stamp it. A request that joins a running import records nothing (the running one keeps its own).
- **The same use case.** `usecases.SnapshotRequester.RequestImportInitiatedBy` is what
  `Service.RequestImport` (REST) calls with no initiator. It needs a `ports.ImportQueue` (find by key,
  the active import, enqueue), a clock and an id source, nothing of the importer.
- **One write path in `cmd/mcp`.** `buildRefresh` opens a second pool with `postgres.NewPool`, used only
  by `postgres.NewImportQueue`; every other statement of the binary still runs on the READ ONLY pool.
  No new environment variable: both pools use `DATABASE_URL`.

### Sensors

- `agent_readonly_config_test.go` adds the requester's write verb (`RequestImportInitiatedBy`) to the write
  verbs and allows exactly ONE selector of it, `d.Refresh.RequestImportInitiatedBy` (the template
  sensors stay verbatim copies).
- `mcp_single_write_fitness_test.go`: exactly one allowance, selected exactly once in the surface; a
  second write use case, the verb on another receiver, or the unattributed `RequestImport` is red; the
  read-write pool is opened once and feeds `NewImportQueue` only (red when it feeds a repository or a
  second pool appears).
- `governance_test.go`: the tool list is exactly the twenty curated tools; every read is read-only and
  L1; exactly one tool writes and it is `request_snapshot_refresh`, L3, not destructive; the write-verb
  name sensor allows that one name only and catches `request_import`, `push_bundle`, `prune`.
- `mcp_authority_fitness_test.go` (write => L3) and `testdata/tool_registry.golden.json` (now with the
  authority of every tool in its `_meta`) are unchanged in shape.

## Consequences

- An agent can answer every question the REST API answers and can refresh the registry after a fix, with
  its attribution on the snapshot.
- `cmd/mcp` holds a write seam: the import queue's three statements. The sensors above keep it at exactly
  one; a second write needs a new ADR.
- Migration 0004 numbers after ADR 0008's 0003 (specification documents): merge 0003 first so a database
  never records 0004 before 0003.
