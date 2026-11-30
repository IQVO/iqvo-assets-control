---
id: 0004-eventcatalog-model
slug: /adr/0004-eventcatalog-model
title: "4. The fleet in EventCatalog's primitives"
sidebar_label: "4. EventCatalog model"
sidebar_position: 4
description: "Domains, systems, services, messages (event, command, query), channels, flows, entities,
  owners and actors with multi-provenance relationships, imported from the catalog's front matter; REST
  v1 reshaped in place."
---

# 0004. The fleet in EventCatalog's primitives

## Status

Accepted (2026-11-28). Supersedes the ubiquitous language of ADR 0001 (Application, Asset,
Operation, EventType, Relation) and the landscape tables of ADR 0003; the sources (ADR 0002), the
snapshot lifecycle and the import queue (ADR 0003) are unchanged.

## Context

The owner decided (2026-11-28) that iqvo-assets-control models the fleet the way the ecosystem's
EventCatalog (`@eventcatalog/core` 5) does, and keeps on top of it what EventCatalog lacks: snapshots
with history and diff, a provenance and evidence on every relationship, drift findings and impact.
The ecosystem catalog (IQVO/ecosystem, develop) is generated from the same specs the landscape
derivation reads: `domains/<d>/index.mdx`, `domains/<d>/services/<svc>/index.mdx` (a bounded context
appears twice: `<ctx>` for its events and `<ctx>-api` for REST),
`.../{events,queries,commands}/<msg>/index.mdx` with `versioned/<v>/` copies, `channels/<id>/index.mdx`
and `users/<id>.mdx`. On e313121 it holds 5 domains, 86 services, 1,281 message folders and 83
channels; its OpenAPI generator files every REST operation as a query, writes included. Nothing is
released, so the v1 API is reshaped in place, without a compatibility layer.

## Decision

- **Two layers.** `internal/domain/landscape` stays the derivation of ADR 0002 (catalog + specs,
  bundles, pins) and `internal/domain/finding` its rules. `internal/domain/fleet` projects one
  landscape plus the catalog's front matter into the **fleet model**: Domain (a subdomain is a
  Domain with a `parent`), System (`internal` = a fleet repository, `external` = a system an
  interaction names outside the fleet), Service (`api`, `events`, `mcp`, `a2a`, `web`, `worker`),
  Message (`event`, `command`, `query`), Channel, Flow, Entity, Owner (user | team), Actor and
  Relationship. Graph (lenses), Resources, ContextMap, Impact, Diff and Search answer over an
  `Index` of one model. Pure Go, no I/O.
- **Services fold into systems.** The catalog pair `<ctx>` / `<ctx>-api` is system `<ctx>` with
  services `<ctx>` (events) and `<ctx>-api` (api); a bundle asset adds `<ctx>-mcp`, `<ctx>-a2a`
  (superseded by [ADR 0009](0009-services-and-containers.md): these are now the interfaces of ONE service
  per bounded context, and what runs it are its containers). A
  catalog service no application backs becomes an internal system of its own. Catalog ids are kept,
  and `catalogUrl` deep-links into the catalog site (`/catalog/docs/<collection>/<id>/<version>`).
- **Messages.** An event's id is its CloudEvents type (`catalogId` keeps the catalog's id; the
  `<Name>Analytics`, `<Name>Inbound`, `<Name>Integration` twins and a consumer's renamed copy, which
  names the type in its front matter `name`, are the same message). A REST operation is a query when
  its method is GET, HEAD or OPTIONS and a command otherwise, whatever the catalog files it as;
  `catalogKind` keeps the catalog's kind when it differs. An MCP tool or A2A skill is a query when
  read-only. Catalog files generated from an OpenAPI path-item key that is not an operation (badged
  `SERVERS`, `PARAMETERS`) are skipped.
- **Relationships** are directed: `sends` (service -> message, optionally on a channel), `receives`
  (message -> service), `transports` (channel -> message), `contains`, `owns`, `triggers` (message ->
  message, from bundle trigger chains) and `dependsOn` (system -> system, one per technology,
  labelled "calls via REST", "consumes events from", "uses MCP tools of", "delegates via A2A to").
  One fact found in several sources is ONE relationship whose `provenance` lists every source
  (`catalog`, `declared`, `derived`, `pinned`, in that order) and whose `evidence` lists every file.
  A catalog page's `sends` pointer to an event is sent by the service the page names; to a REST
  operation, by the system's caller service, the one the derivation gives the bundle's calls too
  ([ADR 0009](0009-services-and-containers.md): the page of a one-service catalog context carries
  its REST sends, sourced from its System Assets bundle), so the page and the bundle prove one call.
- **Flows** are derived from the bundles: interactions and subscriptions grouped by
  `business.process`, chained by their triggers. A derived flow is a graph of business steps, ONE
  per fact, titled the way EventCatalog flow steps read: "<System> publishes <Event>", "<System>
  handles <Event> (<UseCase>)", "<System> calls <operation summary> on <System>", "<Role> calls
  <operation summary> on <System>" (a `human:`/`agent:` trigger), "<System> runs schedule <job>".
  The actor is the real one (the system, the person's role, the agent), the step's `system` is who
  performs it, and the use case and the message id are secondary fields (`useCase`, `resource`),
  not the title. An event published on two channels, or named by a subscription and a trigger, is
  one step: fan-in and fan-out live in `next`. A call by another system resolves to the systems
  that send the operation (the same step as their own call interaction). Steps are listed rank by
  rank from the entry points. Flows authored in the catalog's `flows/` are imported with their
  steps and branches.
- **Findings** add, after the landscape's: `CATALOG_KIND_MISMATCH` (info, once per service, the
  catalog files its operations under another kind), `CATALOG_DRIFT` (warning, once per system with
  a catalog page that publishes contracts: the catalog's sends/receives disagree with the specs or
  bundle, for the messages the catalog pages, events and REST operations (a bundle's MCP tools
  and A2A calls have no page, so they are not compared); a catalog receive of a system's own event
  is not drift) and `UNOWNED_RESOURCE` (info: a domain, internal system, service or message with no
  owner; a service whose page names no owner has its system's owners). A finding's id hashes its
  code, subject, system and message; identical findings merge their evidence.
- **Import.** The ecosystem tarball is streamed once: for a catalog resource file only the YAML
  front matter is read (`ReadFrontMatter` stops at its closing `---`); Markdown bodies and the
  schema files next to them are never read.
- **Persistence.** Migration 0002 replaces the landscape tables by three snapshot-scoped tables:
  `resources (snapshot_id, type, id, ordinal, domain_id, system_id, doc jsonb)`, `relationships` and
  `findings`, written with COPY in the one import transaction and removed with their snapshot
  (`ON DELETE CASCADE`). `doc` is the resource's published shape; `ordinal` keeps the model's order.
  Snapshots completed under the old model leave the history.
- **REST v1** (apis/openapi.yaml): domains, systems, services, messages, channels, flows, entities,
  owners (list + get), `GET /v1/resources/{type}/{id}` (the Resources table), `GET /v1/graph` with
  lenses `all | domains | systems (default) | services | teams | message-flow`, `detail` 1-4|all,
  `focus` + `depth` 1-3 and a breadcrumb, `GET /v1/context-map?system=`, `GET /v1/impact?target=`,
  `GET /v1/findings`, `GET /v1/search` (best 50). Graph node ids are `<type>:<id>`.

## Consequences

- The web UI and the MCP server read EventCatalog's vocabulary; deep links into the ecosystem
  catalog site work.
- A relationship's provenances show at once where the catalog, the bundles, the spec copies and the
  pins agree and where they do not; CATALOG_DRIFT turns the disagreement into a finding.
- Reads of one snapshot are lookups in an in-memory index (cached per snapshot id); the JSONB rows
  are only read back whole, never queried field by field.
- The model depends on the catalog generator's conventions (the `<ctx>` / `<ctx>-api` pair, id
  prefixes, the consumed-copy `name`); a change there shows up as CATALOG_DRIFT or as catalog-only
  messages rather than silently.
