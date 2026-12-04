---
id: 0012-journeys
slug: /adr/0012-journeys
title: "12. Journeys"
sidebar_label: "12. Journeys"
sidebar_position: 12
description: "End-to-end business stories over the flows: authored as the registry's own config (config/journeys),
  every hand-off between adjacent stages proven from the flow graph or reported broken, two findings, a journey
  resource with REST and MCP read parity."
---

# 0012. Journeys

## Status

Accepted (2026-12-03). Amends ADR 0002 (a new source, owned by this registry) and extends the fleet model of ADR 0004
with one resource type. Nothing else of ADR 0002, 0004, 0006 or 0007 is replaced.

## Context

The registry derives one Flow per `business.process` of the System Assets bundles (`flows_derived.go`). On 2026-12-03
the fleet has 387 of them and only 8 span more than one bounded context: a flow is a per-context fragment. An IT team
cannot read "what happens when a shopper orders" from that list; it has to know which processes follow which, across
contexts, and nothing in the bundles says so. The story is editorial knowledge, while the links between its steps are
facts the contracts already prove (an event one context publishes and another handles, an operation one calls on
another). The registry's rule since ADR 0002 is to derive from contracts and never invent a link.

## Decision

### A journey is authored, its hand-offs are proven

A **journey** is an end-to-end business story told as an ordered list of **stages**; each stage names existing flows
(their ids, which are the derived process ids). The story (name, summary, actor, outcome, owners, stages) is written by
people. The links between adjacent stages are **computed** at import and never authored.

### Source: the registry's own config, released with it

Journeys are the registry's editorial configuration, like `config/applications.yaml`: one file per journey,
`config/journeys/<id>.yaml`, in THIS repository (nothing about journeys lives in the ecosystem repository). The folder is
embedded in the binary (`config/config.go`, `go:embed`) and parsed by the outbound config adapter
(`internal/adapters/outbound/appconfig/journeys.go`), strictly: unknown keys are refused, the id is kebab-case and equals
the file name, a name is required, the actor (optional) is `human:<role>`, `agent:<name>` or `system:<id>`, there are
at least two stages, each with a unique kebab-case id, a name and at least one flow id, and no journey id repeats. Only
`*.yaml` files directly in the folder are journeys; `config/journeys/README.md` documents the format.

A structurally invalid file is therefore a **build-time** error: the parser's unit test parses every committed file, and
`cmd/api` refuses to boot on an invalid one, exactly like `applications.yaml`. There is no `JOURNEY_INVALID` finding.
The consequence is that a journey is versioned and released with the registry: adding or changing one needs a release
(and a deploy) of iqvo-assets-control. The journeys reach the import through the application registry port
(`landscape.Registry.Journeys`), so the import reads no new external source.

### The hand-off proof rule

For each pair of adjacent stages S -> T, a hand-off is **proven** by every message m such that:

1. **event**: a flow of S has a step "X publishes m" and a flow of T has a step "Y handles m" (X the producer, Y the
   consumer); or
2. **command or query** (rest, mcp, a2a): a flow of S has a step "X calls m on P", X a system and m an operation of the
   provider system P, and a flow of T has a step whose system is P (the provider's work continues in T).

Where no system tells the next stage, a person or an agent often does: a returns inspector inspects a line, a
floor associate runs the weigh check. Such a hand-off is real work the contracts do show, so it is not reported as a
gap. A **starter** of stage T is an actor step of a flow of T (a person's or an agent's step) that sends a **command**
(a query only reads and starts nothing) to a provider system that performs a step of T. A hand-off with no proof but at
least one starter is **manual**; with neither it is **broken**. Starters are listed on every hand-off, whatever its
status, so a reader sees who acts. The verbs come from the flow builder, never from the step titles: every step the
builder creates now carries `kind` (`publish`, `handle`, `call`, `run`, `actor`), and the builder keeps, for each step,
the CloudEvents type of a publish or handle step (known even when no catalog page names the event) and the provider and
technology of a call step. Steps the catalog authors have no kind and prove nothing. A call to an operation no contract
names (the step's resource is the provider system itself) proves nothing either. Proofs are deduplicated per message,
technology and the system and flow of each side, and sorted.

### Findings (warning; never an import failure)

- `JOURNEY_UNKNOWN_FLOW`: a stage names a flow id no flow of the snapshot has (one finding per stage and id). The stage
  keeps it in `missingFlows`.
- `JOURNEY_BROKEN_HANDOFF`: no proof and no starter between stage S and stage T (a manual hand-off is no finding); the message names both stages and the systems of
  each side.

Both have the journey as subject, no system, and the journey file (`IQVO/iqvo-assets-control`,
`config/journeys/<id>.yaml`) as evidence; their ids are stable like every finding's (code, subject, message).

### The resource

`Journey` (type `journey`, `source: config`, `path: config/journeys/<id>.yaml`): id, name, summary, actor {kind, name},
outcome, owners, domains and systems (the union of its flows'), stages [{id, name, summary, flows (refs), missingFlows,
systems}], handoffs [{fromStage, toStage, status proven|manual|broken, proofs [{message, technology event|rest|mcp|a2a,
from {system, flow}, to {system, flow}}], starters [{actor {kind, name}, message, technology, system, flow}]}] and
health {stages, flows, missingFlows, handoffs, proven, manual, broken}.
Every Flow gains `journeys` (refs back); `DomainCounts` gains `journeys`; the Resources table shows `Includes` (journey
-> flow) and `Part of journey` (flow -> journey) rows with provenance `config`; journeys are searchable and part of the
snapshot diff (`journeys` changes). Journeys are stored as `resources` rows of type `journey` (migration 0007);
snapshots completed before load with no journeys and every flow's `journeys` empty, never null.

### REST and MCP parity

REST: `GET /v1/journeys` (same snapshot selection, opt-in pagination, ETag and problem conventions as `/v1/flows`) and
`GET /v1/journeys/{journeyId}` (`404 journey-not-found`); `journey` in `/v1/resources/{type}/{id}` and `/v1/search`.
MCP: `list_journeys` and `get_journey`, authority L1, read-only, idempotent, through the same `usecases.Reader` methods
REST reads through (ADR 0007). The MCP server has 28 tools.

## Consequences

- An IT team reads a cross-context story with every link backed by a contract, sees where people (not systems) carry the
  work forward (manual hand-offs), and the gaps (broken hand-offs, flows
  that do not exist) are findings a team can fix in its bundle.
- Journeys change only with a release of the registry: editorial changes are reviewed like code, at the cost of a
  release per change.
- A journey never invents a link: a story whose stages the contracts cannot connect shows broken hand-offs instead of
  arrows.
- `FlowStep.kind` and `Flow.journeys` are additive REST fields; the web UI gets a Journeys page under Analysis.
