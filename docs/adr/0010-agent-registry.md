---
id: 0010-agent-registry
slug: /adr/0010-agent-registry
title: "10. The estate's agent registry"
sidebar_label: "10. Agent registry"
sidebar_position: 10
description: "iqvo-assets-control answers 'who can do this, at what authority, behind which address': the MCP tools
  and A2A skills of the release bundles become agent-surface resources with their declared authority level,
  readable over REST, two L1 MCP tools (find_capability, list_agent_surfaces) and a read-only A2A agent
  (find_capability, assess_change_impact)."
---

# 0010. The estate's agent registry

## Status

Accepted (2026-12-02). Extends ADR 0005 and 0007 (the MCP surface), ADR 0006 (the REST resource model),
ADR 0008 (specification documents) and ADR 0009 (services, interfaces and containers). Nothing of them is
replaced. Fleet decision 5a of the agentic-gap plan: this service is the agent registry of the estate.

## Context

Every context now publishes an MCP server card and primitives (`mcp/server-card.json`,
`mcp/primitives.json`) and, where it has one, an A2A Agent Card (`a2a/agent-card.json`) in its System
Assets bundle. This registry already imported those documents (ADR 0008) and drew an `mcp` or `a2a`
interface per service (ADR 0009), but it answered neither question an agent actually asks:

- "Which agent can reschedule a dock appointment?", and
- "At what authority does it act, and behind which address?"

The fleet's authority levels are L1 read, L2 recommend (no state change), L3 act on human approval and L4
act within an envelope. Each MCP tool declares its level in `_meta` under `com.warehouse/authority`, each
A2A skill as an `authority:Lx` tag (or an equivalent metadata key). Nobody could list them across
contexts, and an agent had to read thirty cards to find a counterpart.

Constraints:

- Design-time and Git-only (ADR 0002): no outbound call to a live agent, no cluster access. Declared vs live
  drift is a later decision with its own ADR (AC-F3).
- REST v1 stays additive; the existing 24 MCP tools and the single L3 write are unchanged.
- The A2A surface follows the fleet rule: at most two goal-shaped skills, a write skill only if the MCP
  surface has that exact write, a read-only MCP charter means a read-only agent.
- No auth of any kind (fleet decision 2026-09-11).

## Decision

### AC-F1: an agent surface is a registry resource

An **agent surface** is one MCP tool or one A2A skill of one system's bundle:
`{id, system, service, domain, kind: mcp-tool | a2a-skill, name, description, authority: L1 | L2 | L3 | L4 |
unknown, release, endpoint, tags, provenance}`.

- Its id is `<system>:<kind>:<name>` (`warehouse-planning:mcp-tool:publish_capacity_plan`).
- It is read from the bundle documents the importer already stores. **Authority is read, never inferred**: a
  surface that declares none has authority `unknown`, which AC-F2 will turn into a governance finding.
- `endpoint` is the address the card declares (`mcp/server-card.json` `remotes[].url`, or the A2A card's
  `supportedInterfaces[].url`), as declared, empty when none.
- It is a new resource type stored in the `resources` table (migration `0006`, which widens the `type`
  check), so older snapshots load unchanged and carry no surfaces.
- REST: `GET /v1/agent-surfaces` (filters `system`, `domain`, `kind`, `authority`, `q`; opt-in pagination;
  ETag) and `GET /v1/agent-surfaces/{surfaceId}`, problem+json like every route.

### AC-M1: two L1 MCP tools

- `find_capability(q, kind?, max_authority?, limit?, snapshot?)` ranks the surfaces for a free-text
  question: a name token beats a description word, ties break by id, so the same question gives the same
  order. `max_authority` is the most powerful level the caller accepts: a surface that declares none is left
  out rather than guessed at.
- `list_agent_surfaces(context?, kind?, authority?, ...)` filters and pages the surfaces.

Both are read-only, idempotent and closed-world, call the same `usecases.Reader` as REST, and the registry
golden lists them. `request_snapshot_refresh` stays the only write (L3).

### AC-A1: a read-only A2A agent

`cmd/a2a` serves Agent2Agent JSON-RPC (a2a-go v2.7.0, as the other contexts) on `:8093`, the card at
`/.well-known/agent-card.json`, `/healthz`, the handler at `/` and `/a2a`. Two skills, both L1:

| Skill | Question | Use case |
|---|---|---|
| `find_capability` | which agent or tool can do X, at what authority, behind which address | `FindCapability` (shared with the MCP tool) |
| `assess_change_impact` | which systems depend on a target, how far, by what proof | `Impact` (shared with MCP `get_impact`) |

- A skill call is a data part `{skill, arguments}` (or a text part holding the same JSON); the answer is an
  envelope `{skill, data | problem}` plus a one-line text part. A rejection is a problem answered in-band with
  the REST classification and `type` URIs; an infrastructure error is `internal-error` with the text withheld.
- Arguments are camelCase (`maxAuthority`) and strictly decoded; the snake_case names of REST and MCP are
  refused, and no answer teaches them.
- **Read-only charter**: the adapter's `Reads` seam has two methods; there is no write use case, publisher or
  import queue, and `cmd/a2a` opens a READ ONLY pool (`postgres.NewReadOnlyPool`). The MCP write is not a
  skill. `TestAgentSurfacesAreReadOnly` and the read-only config sensors cover both agents; `TestA2AAdapterDependencyRule` keeps the adapter
  depending on application and domain only and nothing but `cmd/a2a` depending on it;
  `TestNoOutboundA2AClient` forbids production use of the SDK client.
- `A2A_AGENT_URL` is mandatory and an absolute http(s) URL (the card advertises it); so are `SERVICE_VERSION`
  and `DATABASE_URL`. A bad value is one JSON log line naming it, exit 1, before the listener binds.

### Chart

`a2a.enabled` (default off) renders `<release>-a2a` (Deployment, Service). `a2a.route.enabled` renders the
Agent Router route `/api/a2a/iqvo-assets-control` (prefix rewritten to `/`, `timeouts.request: "0s"`), with
no `konghq.com` annotation; its `parentRefs` come from warehouse-infra's `_platform.yaml` (`a2a.route.parentRefs`)
and the chart refuses an enabled route without them, never falling back to Kong's `gatewayApi.parentRefs`.
`A2A_AGENT_URL` defaults to the release's in-cluster Service address; infra sets the Agent Router address.
The one Go image already carries `/app/a2a` (the Dockerfile builds every `cmd/*`).

## Consequences

- An agent asks one place which counterpart to call and at which authority, over REST, MCP or A2A, always
  from the same ranking.
- The registry is only as good as the cards: untagged surfaces show as `unknown` and are excluded by any
  `max_authority` filter. AC-F2 adds the finding; AC-F3 (declared vs live) and an `ai-catalog.json`
  publication are later, each with its own ADR.
- The domain model gains a resource type and a migration; the web UI is unchanged (it can list surfaces
  through the generated types).
- A third deployable (default off) shares the image and the database of the other two.

## Alternatives considered

- **Infer authority** from tool annotations (`readOnlyHint`): rejected; a registry that guesses authority is
  worse than one that says `unknown`.
- **A write skill for `request_snapshot_refresh`**: rejected; the registry's value is discovery, and a
  refresh is an operator action with its own MCP write and REST route.
- **Fetch live cards now**: rejected; it breaks the Git-only boundary (ADR 0002) and is AC-F3's decision.
