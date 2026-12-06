---
id: 0015-architecture-explorer
slug: /adr/0015-architecture-explorer
title: "15. Architecture explorer: briefing, connection paths and integration options"
sidebar_label: "15. Architecture explorer"
sidebar_position: 15
description: "Three deterministic reads an architect asks an architecture assistant (explain this element, how is A connected
  to B, how do I integrate with B), each one use case exposed on REST, MCP and A2A, plus an A2A search skill. The
  \"AI\" entry point of the UI is the registry's own A2A agent answering grounded skills; no language model is added."
---

# 0015. Architecture explorer: briefing, connection paths and integration options

## Status

Accepted (2026-12-05). Extends ADR 0007 (read parity), ADR 0010 (the registry's A2A agent) and ADR 0014 (the browser is
the A2A client). Nothing is replaced.

## Context

The owner asked for features on MCP and the agent that help architects explore the ecosystem, with an "AI" entry point
on every element of the UI, after checking what architecture assistants offer. What they offer:

- **EventCatalog** (Assistant / "Ask", the built-in MCP server, and the scoped MCP servers of 4.3.0): a per-domain or
  per-system scope reachable from a "Connect" button on each page, and per-resource question sets.
- **Ardoq Omnipresent AI Assistant**: context-aware, it "follows you" and prioritises the asset being viewed; typical
  questions are "how are the components in this viewpoint connected to X", impact and dependency questions.
- **SAP LeanIX EA Assistant / MCP**: summarise dependencies, surface hidden insights.

The recurring use cases:

1. "What is this and how does it fit?": a context-aware briefing of the element being viewed (owner, domain, what it
   offers, what it depends on, who depends on it, health, where it appears in business flows).
2. "Who produces / consumes X?" and "what does a service publish / consume?".
3. "What is the blast radius if I change X?" (exists: impact, `assess_change_impact`, ADR 0010).
4. "How is A connected to B?": the dependency path between two elements, with what each hop carries.
5. "I am building a feature: what already exists?": find existing messages, services, capabilities (search,
   `find_capability`).
6. "I need data or behaviour from system B: how do I integrate?": B's published events (and who already consumes them),
   its REST operations, its agent surfaces, and whether A already depends on B.
7. "Find the gaps": the findings and hot spots of the element.
8. "Who owns what?".

The registry is design-time and deterministic (ADR 0001, 0003): every answer is computed from one immutable snapshot,
never from runtime traffic. 2, 3, 5 (partly), 7 and 8 already have reads; 1, 4 and 6 do not, and nothing answers them
in one call.

## Decision

1. **Three new L1 reads, one use case each, on every surface** (ADR 0007's read parity). They are pure functions of the
   selected snapshot's `fleet.Index` (`internal/domain/fleet/briefing.go`, `paths.go`, `integration.go`), on
   `usecases.Reader` (the seam `cmd/api`, `cmd/mcp` and `cmd/a2a` share), take `snapshot` like every read and target
   resources with the impact syntax `<type>:<id>`:

   | Read | REST | MCP tool | A2A skill |
   |---|---|---|---|
   | Briefing | `GET /v1/resources/{type}/{id}/briefing` | `get_briefing` | `explain_element` |
   | Connection paths | `GET /v1/paths?from=&to=&maxHops=` | `find_path` | `trace_connection` |
   | Integration options | `GET /v1/systems/{id}/integration-options?consumer=` | `get_integration_options` | `plan_integration` |

   - **Briefing**: a 1-3 sentence summary in business language built from fixed templates over counts ("Product Master
     is an internal system in the Catalog domain owned by team-catalog. It publishes 12 events consumed by 9 systems and
     offers 40 REST operations. It depends on 2 systems and 14 systems depend on it."), its domain, system and owners,
     keyed facts, upstream and downstream (system level; for a message its producers and consumers; for a domain or an
     owner the dependencies of its systems that cross its boundary), the dependents within 2 hops, its findings (counts
     per severity, the five most severe), the flows (first ten) and journeys it appears in, the specification kinds of
     its system, and follow-up suggestions as A2A skill calls with their arguments.
   - **Connection paths**: both ends resolve to their systems (a message to the system that owns it, a channel to its
     owner; a domain, owner, flow, journey, entity or agent surface is `invalid-parameter`). A breadth-first search
     first looks for **dependency chains** (`kind: dependency`): from depends on ... depends on to, or to depends on
     ... depends on from (read back from the from side); the shorter direction wins. Only when no chain exists within
     `maxHops` (1..6, default 4) does it fall back to the dependency graph read undirected (`kind: related`: shared
     neighbours, mixed directions), and the summary says so ("No dependency chain links Checkout and Product Master
     within 6 hops; they are related through ..."). An undirected-only search answered chains such as "Checkout
     depends on Customer Ordering; Customer Ordering is depended on by Customer Returns; ..." as if they were a
     dependency, which misleads an architect. Up to three shortest paths, in id order; each hop states its direction
     (`depends-on`, `depended-on-by`), technologies and up to five messages it carries.
   - **Integration options**: the provider's events (most consumed first), its commands and queries over rest, mcp or
     a2a (queries first), its MCP tools and A2A skills with their authority, fixed recommendations, and with a
     `consumer` what that system already uses of the provider.
2. **The A2A agent grows to six skills, all L1**: `find_capability` and `assess_change_impact` unchanged, plus
   `explain_element`, `trace_connection`, `plan_integration` and `search_catalog` (`Reader.Search`, filtered by `type`,
   `limit` 1..50 default 10). Same envelope `{skill, data | problem}` + a text summary, strict camelCase arguments. The
   explorer skills answer the REST read model of their read (`data.briefing`, `data.paths`, `data.integration`), so a
   client renders an agent answer and a REST answer with one renderer.
3. **MCP grows to 31 tools** (`get_briefing`, `find_path` with `max_hops`, `get_integration_options`, all L1) and one
   prompt, `explore_element(type, id)`: get_briefing, then get_impact, then find_path to the top dependency, then
   summarise.
4. **The "AI" entry point is the registry's own A2A agent, not a language model.** The UI's "Ask" icon on every element
   opens a panel that calls `explain_element` for that element through the browser's A2A client (ADR 0014) and offers
   question chips (the briefing's suggestions plus a static set per type) that run the other skills. Free text runs
   `search_catalog`, and the placeholder says so.
   - **The UI** (`web/`): a sparkle "Ask" icon (`components/AskButton.tsx`, never amber) on the header of every
     resource page, each catalog list row (on hover or keyboard focus, always on touch screens), the graph's focused
     node, the search dialog's results, the findings' subjects and a journey's stage flows (not on the event-storming
     wall's stickies: it would clutter the SVG wall). It sets `?ask=<type>:<id>`; the Shell mounts the panel
     (`components/AskPanel.tsx`, a lazy chunk with the SDK) as a modal right-side drawer, a full-screen sheet on
     phones, so it is linkable and survives a reload. The chips per type (`lib/ask.ts`): "Who produces and consumes
     it?" (messages: `explain_element`), "What breaks if it changes?" (`assess_change_impact`, depth 3: systems,
     services, messages, channels), "How do I integrate with it?" and "How would my system integrate with it?" with
     a consumer picker (`plan_integration`, systems), "How is it connected to…?" with a typeahead over `/v1/search`
     (`trace_connection`, up to 6 hops), "Find similar elements" (`search_catalog`) and "Which agent tools touch it?"
     (`find_capability`), then the briefing's suggestions not already offered. The free-text box ("Search the
     architecture…") runs `search_catalog`. Each answer renders as linked content (briefing, hop chain with
     direction arrows and message pills, the three integration sections plus recommendations, impact by distance,
     search hits, capability matches) with its JSON behind "Show data"; the Agent console reuses the renderers. No
     icon and no panel when `a2aBaseUrl` is empty (the console is off).
   - Considered: **an LLM chat** over these reads. Rejected for now: its answers are not grounded in the evidence the
     registry can prove, the fleet runs no model, and it needs a provider and keys (and an auth story the fleet does not
     have). The skills are shaped so an LLM agent can call them later through MCP or A2A without a change here.

## Consequences

- Every explorer answer is reproducible: the same snapshot gives byte-identical bodies (ETag, immutable caching with
  `?snapshot=`); goldens in `internal/domain/fleet/testdata/{briefings,paths,integration}.golden.json` pin them.
- REST changes are additive (three new operations, new schemas); `web/src/api/types.ts` is regenerated.
- Every place that pins the MCP tool set moves to 31 (registry, governance test, `cmd/mcp` test, `features/mcp.feature`,
  the read-only agent allowlists, the golden), and the A2A agent's Reads seam grows to six methods
  (`agent_readonly_config_test.go`).
- The summaries are templates over counts, not prose: they read as business sentences but never say more than the
  model holds ("no message named" where a dependency names none). A wording change is a golden diff.
- `search_catalog` filters the best 50 matches of `Reader.Search`; its `total` counts within those.
