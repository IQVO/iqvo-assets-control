---
id: 0001-iqvo-assets-control-bounded-context
slug: /adr/0001-iqvo-assets-control-bounded-context
title: "1. iqvo-assets-control: a design-time architecture registry"
sidebar_label: "1. Bounded context"
sidebar_position: 1
description: "Why iqvo-assets-control exists, its ubiquitous language, the three relation provenances,
  why it has no Kafka in v1, why its MCP surface is read-only, and its context map."
---

# 0001. iqvo-assets-control: a design-time architecture registry

## Status

Accepted (2026-11-28). Amended the same day by ADR 0004: the ubiquitous language below (Landscape,
Application, Asset, Operation, Relation) is superseded by the fleet model in EventCatalog's primitives
(Domain, System, Service, Message, Channel, Flow, Entity, Owner, Relationship); the landscape is now
only the derivation layer that ADR 0002 describes. The context's boundaries, its sources, the
no-Kafka decision, the Conformist relationships and the context map below are unchanged.

## Context

The IQVO fleet has more than forty bounded contexts plus experience, agent, platform and
test-double applications. Each one publishes its contracts (OpenAPI, AsyncAPI, MCP primitives, A2A
agent cards) and the ecosystem repository (EventCatalog) copies them into `specs/`. Nobody can
answer quickly which application depends on which, who consumes a CloudEvents type, what breaks
when a contract changes, or where the declared design drifts from itself. The System Assets &
Interaction Standard (warehouse-harness-template `tools/system-assets/STANDARD.md`) adds a per
release `system/<version>/` folder with business facets, but only one repo has built one so far.

We considered three options:

1. Read the running cluster (a service mesh view such as Kiali). Rejected: it shows traffic, not
   design. An event nobody consumes yet, an unreleased contract or a forbidden call that never
   fires are invisible to traffic.
2. Generate a static site from the ecosystem repo. Rejected: it cannot keep history, cannot diff
   two points in time and cannot answer impact queries for agents.
3. A small service that imports every versioned contract into immutable snapshots and serves
   queries over them. Chosen.

## Decision

`iqvo-assets-control` is a platform application (`application.kind: platform`, EventCatalog domain
`platform`, a new domain whose registration in the ecosystem is a follow-up). It reads ONLY files
in git (through GitHub over HTTPS) and never the running cluster.

### Ubiquitous language

- **Snapshot** (aggregate root): one import of the sources, `pending -> importing -> completed |
  failed`. A completed snapshot is immutable; `latest` is the newest completed one. It records every
  Source (repository, ref, resolved commit SHA, path, bundle version) and its Stats.
- **Landscape**: the whole architecture as of one snapshot: domains, applications, assets,
  operations, event types, relations and findings.
- **Domain**: an EventCatalog domain or subdomain (wms, wes, retail-network, storefront,
  operator-experience, platform) with its CloudEvents type org (`warehouse` | `retailnetwork`).
- **Application**: one repository (`id` == repo name, standard P-1) of kind bounded-context,
  experience, agent, platform or test-double. Its standard level is `bundle` (it publishes a
  `system/<version>/` folder) or `catalog` (described only by the ecosystem catalog).
- **Asset**: `<application>/<kind>` with kind openapi | asyncapi | mcp | a2a.
- **Operation**: an invocable element of an asset (http, event-send, event-receive, mcp-tool,
  mcp-resource, mcp-prompt, a2a-skill).
- **EventType**: a CloudEvents `type`, its producer (the owner of the channel it is declared on),
  channel, stream (`events` | `analytics`) and consumers.
- **Relation**: one directed edge between two applications in FLOW direction (rest/mcp/a2a: caller
  -> provider; event: producer -> consumer), of kind `interaction` or `subscription`.
- **Finding**: a drift or consistency fact (code, severity, subject, message, evidence).
- **Impact**: who depends on a target (application, event type or operation), directly and
  transitively.

### The three provenances

Every relation carries one provenance and the evidence (files) that proves it:

- `declared`: from a `system/<version>/interactions.yaml` (Part B of the standard; business facets).
- `derived`: from the ecosystem AsyncAPI copies (topic ownership plus consumer channel declarations).
- `pinned`: from a consumer repo's `contracts/pinned.json` (the consumer pinned a producer contract).

Relations of different provenance are stored separately and merged only in the graph projection,
so the map never hides which source asserted an edge.

### No Kafka in v1

The service publishes no events and consumes none: it reads contracts, not traffic. It therefore
has no `apis/asyncapi.yaml`, no CloudEvents helper, no outbox and no CloudEvents ADR. The fleet
event sensors in `internal/architecture` skip themselves when there is no AsyncAPI contract and
stay in the tree. A "landscape changed" fact is reconsidered when a consumer for it exists.

### Surfaces

- REST API behind Kong at `/api/iqvo-assets-control` (`apis/openapi.yaml`), unauthenticated like
  every fleet REST endpoint.
- A READ-ONLY MCP server (`cmd/mcp`, ADR 0005), authority L1 on every tool, `readOnlyHint: true`,
  reading through the same application use cases as REST. No A2A in v1.
- A static web UI (nginx, not through Kong).

### Context map

- **Conformist** to the ecosystem catalog (`IQVO/ecosystem`: `catalog.contexts.mjs`, `specs/`,
  `specs/no-consumer-reasons.yaml`): its domains, contexts, topic ownership and spec copies are
  taken as published, and the event derivation mirrors `scripts/check-orphan-events.mjs`.
- **Conformist** to every application repo's published contracts (`system/<version>/`,
  `contracts/pinned.json`): the System Assets standard is the published language.
- Customers: the web UI, the MCP server and humans reviewing design.

## Consequences

- The map is only as good as the contracts; drift is surfaced as findings, never repaired here.
- Imports are pull-based on a schedule (`IMPORT_INTERVAL`) or on request; nothing in the fleet has
  to change to be mapped.
- Adding Kafka later needs a new ADR, an `apis/asyncapi.yaml` and the CloudEvents catalogue ADR
  that the catalogue fitness test then requires.
