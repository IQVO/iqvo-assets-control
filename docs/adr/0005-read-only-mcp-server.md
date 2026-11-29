---
id: 0005-read-only-mcp-server
slug: /adr/0005-read-only-mcp-server
title: "5. The read-only MCP server"
sidebar_label: "5. Read-only MCP server"
sidebar_position: 5
description: "cmd/mcp serves thirteen read-only L1 tools over the same read use cases as REST, stateless
  Streamable HTTP, on a pool whose every statement runs READ ONLY, with a server card and no auth."
---

# 0005. The read-only MCP server

## Status

Accepted (2026-11-28). Superseded in part by [ADR 0007](0007-mcp-read-parity-and-snapshot-refresh.md)
(2026-11-29): the tool set grows to read parity with REST plus ONE write, `request_snapshot_refresh` (L3),
so "requesting an import stays REST-only" and the read-only wiring of `cmd/mcp` no longer hold. Pushing a
bundle stays REST-only.

## Context

Agents (the ops agent, coding agents planning a change) ask the same questions people ask the web UI:
who produces and consumes a message, what depends on a system, what drifted. Plan section 6 and the
EventCatalog brief (section 3) fix the surface: read-only, every tool authority L1 with readOnlyHint,
an MCP Server Card at the well-known path (fleet standard A.3.1, bex.co / SEP-2127, MC-1..MC-6), the
official MCP Go SDK, the same use cases as REST. The fleet runs every MCP server unauthenticated
behind the Agent Router (decision 2026-09-11).

## Decision

- **A second inbound adapter, a second binary.** `internal/adapters/inbound/mcp` over a `Reads` seam
  that `usecases.Reader` implements: the read half of `usecases.Service` (which embeds it), so REST and
  MCP answer from the SAME methods. `cmd/mcp` wires a Reader alone: no fetcher, registry, bundle store,
  clock or id source exists in that binary.
- **Tools** (all L1, read-only, idempotent, closed-world; each takes an optional `snapshot`, default the
  latest completed one): `list_domains`, `list_systems` (domain, scope, q), `get_system`, `get_service`,
  `get_message` (id, version), `list_channels`, `get_flow`, `find_producers(message_id)`,
  `find_consumers(message_id)`, `get_resources(type, id)`, `get_impact(target, depth)`,
  `list_findings` (severity, code, system), `search(q)`. Plus one resource template
  (`iqvo-assets-control://systems/{systemId}`) and one prompt (`assess_change_impact`), which the fleet's
  agent surface rule (AS-3) requires of every server.
- **Errors** carry the REST vocabulary: `snapshot-not-found`, `<resource>-not-found`,
  `invalid-parameter`, `internal-error` (no infrastructure detail reaches the model). A filter naming an
  unknown domain or system is a not-found, never an empty list; unknown enum values are refused.
- **Transport.** Streamable HTTP, stateless (no `Mcp-Session-Id`), at `/mcp` and `/` on `MCP_ADDR`
  (:8090), with `/healthz` and `GET /.well-known/mcp-server-card`. The card is
  `com.iqvo.platform/iqvo-assets-control`, its version is `MCP_SERVER_VERSION` (also `serverInfo.version`),
  it lists no tools, resources or prompts, and `apis/mcp/server-card.json` is its committed copy.
- **Read-only in code.** `postgres.NewReadOnlyPool` registers its pool; every statement a repository
  runs on it is a `BEGIN READ ONLY` transaction (PgBouncer's transaction pooling may refuse a
  `default_transaction_read_only` startup parameter). Migrations run on `MIGRATIONS_DATABASE_URL`, the
  pool on `DATABASE_URL`. The binary refuses to boot without `MCP_SERVER_VERSION` or `DATABASE_URL`.
- **Sensors.** `agent_readonly_{fitness,methods_fitness}_test.go` (verbatim from the template) and
  `agent_readonly_config_test.go` refuse any non-read identifier, write method or raw driver in the
  adapter and `cmd/mcp`; `mcp_authority_fitness_test.go` and `mcp_optional_inputs_test.go` check every
  tool; `testdata/tool_registry.golden.json` pins the whole advertised registry.

## Consequences

- A new read is added to REST and MCP by the same use case; an MCP tool never gets a read REST lacks.
- Requesting an import and pushing a bundle stay REST-only (Idempotency-Key, the import queue).
- The chart's mcp component (default off) renders exactly the four variables cmd/mcp reads
  (`charts/iqvo-assets-control/tests/render_test.sh` scans them from the code).
