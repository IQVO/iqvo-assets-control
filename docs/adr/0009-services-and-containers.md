---
id: 0009-services-and-containers
slug: /adr/0009-services-and-containers
title: "9. One service per bounded context, its interfaces and its containers"
sidebar_label: "9. Services and containers"
sidebar_position: 9
description: "The per-interface services (<ctx>, <ctx>-api, -mcp, -a2a) become the interfaces of ONE service per
  bounded context, and the C4 container level is added: workloads derived from each application's Helm chart,
  rendered in-process with warehouse-infra's values, or declared by its System Assets bundle. REST v1 stays
  additive; the old service ids answer 301 until 2027-06-01."
---

# 0009. One service per bounded context, its interfaces and its containers

## Status

Accepted (2026-11-29). Supersedes the rule of ADR 0004 (EventCatalog alignment) that a service is one of
`api | events | mcp | a2a | web | worker`, one per catalog service directory: a bounded context is now ONE
service, and those kinds name its interfaces. ADR 0004's other rules (messages, channels, flows,
multi-provenance relationships, findings) stand. The REST resource model (ADR 0006), the MCP surface
(ADR 0005, ADR 0007) and the specification documents (ADR 0008) are extended, not replaced.

## Context

ADR 0004 mirrored the EventCatalog: the ecosystem files a bounded context as two catalog services, `<ctx>`
(its events) and `<ctx>-api` (its REST API), and a bundle added `<ctx>-mcp` and `<ctx>-a2a`. The registry
showed about 160 services for 44 systems. A reader asked "what is the facility-layout service?" got four
answers, none of which said what actually runs: the api Deployment, the agents Deployment that serves both
MCP and A2A, the analytics projector, the reports API, the frontend, and the two PostgreSQL databases.

In C4 terms the registry had the System level and a sliced Component level, and no Container level at all.
The fleet already describes its containers precisely in two places:

- **The Helm chart** of each application (`charts/<app>/` in its repository) together with the platform's
  values (`IQVO/warehouse-infra` `helm-values/`). This is what ArgoCD deploys.
- **The System Assets bundle** (`system/<version>/application.yaml`), which MAY declare `containers:`.

The constraints were:

- REST v1 stays additive. `spec-breaking` (oasdiff `--fail-on ERR`) is required on `main`.
- The old ids are linked from the catalog, the web UI and agents' memories.
- The importer must accept both ecosystem shapes: the `<ctx>` + `<ctx>-api` pair, and ONE service
  directory per context carrying both specifications (the ecosystem's own migration).
- A chart that cannot render must not fail an import (ADR 0002: a source problem is a finding).
- No cluster access. The registry is design-time and reads Git only.

## Decision

### One service per bounded context, with interfaces

- A system has ONE service. Its id is the system id and its name is the system name. Its `kind` is the new
  value `context` for a bounded context; a system without a context keeps its one service's kind (`web`,
  `api`, ...). Its `catalogUrl` is the events-side catalog page.
- What used to be a service is now an **interface** of that service: `{id, kind: rest | events | mcp | a2a
  | web | worker, name, version, exposure, specifications, catalogUrl, servedBy[], provenance}`. An interface
  keeps the old service id (`facility-layout-api`), so every message, specification and relationship still
  names it. The events interface id is the context id itself, so `/v1/services/<ctx>` never moves.
- Messages name the merged `service` and the new `interface` that owns them. Sends and receives pointers,
  and relationships, gain `via`: the interface at the service end. The edge technology (`rest`, `event`,
  `mcp`, `a2a`) and the graph line style (events dashed; REST, MCP and A2A solid) therefore stay exact.
  The interface is an edge property, never a node.
- REST operations stay classified by HTTP method (GET/HEAD = query, everything else = command). An
  interface id resolves to its service in every index lookup, in impact and in search.

### Containers

A **container** is a deployable or runnable unit of a service, or a data store it owns: `{id, name, kind:
application | worker | frontend | agent | database | cache, runtime: deployment | statefulset | daemonset |
cronjob | job | managed, image, technology, ports[], serves[] (interface ids), system, service, domain,
provenance[], evidence[]}`. The service `runs` its containers; there are no container-to-container edges.
Kafka stays a channel, never a container.

There are two sources:

- **Derived.** The importer reads `charts/<app>/` at the release tag of the bundle (`v<version>`, else
  `<version>`, else the default branch). It renders the chart with the platform values in the order the
  warehouse-infra `application` Terraform module hands them to ArgoCD: `helm-values/_platform.yaml`, then
  `<app>.yaml`, then `kind-resources/<app>.yaml`, lowest precedence first. Each Deployment, StatefulSet,
  DaemonSet, CronJob and Job becomes a container. The interfaces it serves come from the Services that
  select it and the HTTPRoutes in front of them (`/api/<app>` for `rest`, `/api/mcp/<app>` and
  `/api/a2a/<app>` for `mcp` and `a2a`) and from its `mcp` / `a2a` ports. Its kind follows from those:
  a CronJob or Job is a `worker`; a workload that serves only MCP or A2A (or has the `agents` component) is
  an `agent`; the `frontend` / `web` component (or a `-frontend` / `-web` image) is a `frontend`; a workload
  that serves REST or that a Service selects is an `application`; the rest (projectors, relays) are
  `worker`. Its env reveals what it uses: `EVENT_PUBLISHER=kafka`, or `KAFKA_BROKERS` without the
  analytics database, means it serves the events interface, and a
  `DATABASE_URL` / `ANALYTICS_DATABASE_URL` from a Secret is a `database` container (`managed`,
  PostgreSQL) whose id is that Secret's name (`<app>-db` / `<app>-analytics-db` without one).
- **Declared.** `containers:` in the bundle's `application.yaml`. A declared container that matches a
  derived one adds the `declared` provenance; a difference between them is a `CONTAINER_DRIFT` finding.

The chart is rendered **in-process**, with no cluster client and no `helm` binary. It is loaded with the
Helm SDK's own loader (`helm.sh/helm/v3` v3.22.1 `pkg/chart/loader`). It is rendered by a lean engine in
`internal/adapters/outbound/helm` that keeps the SDK engine's semantics:

- Go `text/template` with `missingkey=zero`.
- sprig without `env` / `expandenv`.
- Helm's `include`, `tpl`, `required`, `fail`, `lookup` (empty, as in `helm template`) and the
  to/from YAML / JSON / TOML helpers.
- `.Files`, the default `.Capabilities`, `.Template` and `.Release` (namespace `warehouse-systems`,
  revision 1, install).
- Values coalesced over the chart defaults, where a null removes a default, and checked against
  `values.schema.json` (a remote `$ref` is never fetched).
- Parents-first parse order, and partials never emitted.

A chart with subcharts is refused, which becomes a finding (no fleet chart has one).

Why not the SDK's `engine` and `chartutil` packages: they import `k8s.io/client-go` (for `lookup`) and
every `k8s.io/api` group (for the default capabilities). Linking them took the api binary from 21.8 MB to
48.9 MB stripped, with 169 `k8s.io` packages. The lean engine costs 2.7 MB (24.5 MB). An equivalence test
renders charts with both engines and asserts byte-equal output. The SDK engine is linked into that test
only. The test covers the fixture charts in CI, and all 50 fleet charts at their `develop` heads with
warehouse-infra's values when `HELM_EQUIVALENCE_CHARTS` / `HELM_EQUIVALENCE_VALUES` point at a checkout;
it was run against all 50 on 2026-11-29 with byte-equal output. A chart that
cannot be fetched or rendered becomes a `CHART_RENDER_FAILED` finding on its system, and the import
completes. A file the raw host answers 404 is re-read twice before it is given up (its cache answers
404 for a while for a file a tree just listed), and the finding says whether the chart cannot be read
(a file, a host) or does not render (a template). `INTERFACE_UNSERVED` flags an interface no container serves, for a system whose containers are
known.

The platform repository and its branch are configurable (`PLATFORM_REPOSITORY`, default
`<GITHUB_ORG>/warehouse-infra`; `PLATFORM_REF`, default `develop`). Snapshot sources gain the kinds
`helm-chart` and `platform-values`, with the commit each was read at.

### REST v1, additive

- New fields: `Service.interfaces[]` and `.containers[]`, `Message.interface`, `MessagePointer.via` and
  `Relationship.via`, `SpecificationRef.interface`, and `SnapshotStats.containers`.
- New enum values in responses: ServiceKind `context`, ResourceType `container`, relationship type `runs`,
  the Resources rows `Runs` / `Run by`, snapshot source kinds `helm-chart` / `platform-values`, and graph
  `detail=containers` (the lens's default layers plus the containers of its services, each parented to its
  service). These are warnings, not failures, under the fleet's spec-breaking rule (a reader tolerates
  unknown enum values).
- New routes, using the shared pagination, ETag and invalid-parameter helpers:
  - `GET /v1/containers` (`system`, `service`, `kind`, `limit`, `cursor`)
  - `GET /v1/containers/{id}` (`404 container-not-found`)
  - `GET /v1/services/{id}/containers` (`kind`)
  - `GET /v1/services/{id}/interfaces`
- `?kind=` on the service lists matches the service kind OR the kind of any of its interfaces, by its old
  service-kind name. `kind=api` keeps answering the services with a REST API.
- `GET /v1/services/{oldId}` and every path below it answer `301` to the same path and query on the
  service, behind the gateway prefix. The response carries `Deprecation: @1795910400`,
  `Sunset: Tue, 01 Jun 2027 00:00:00 GMT` and `Link: <...>; rel="successor-version"` (the ADR 0006
  deprecation helpers). After the Sunset the old ids may stop answering.

### MCP

`list_containers` (filters `system`, `service`, `kind`) and `get_container` (`id`) are added, both
read-only at L1. `list_resources` / `get_resource` read the `containers` collection, and `list_related`
answers `services/containers` and `services/interfaces`. `get_service` called with an interface id answers
the service.

### Storage

Migration `0005_containers` adds `container` to the `resources.type` check and an `interface_id` column to
`specifications`. A container is a resource row like any other, so its document is the read model.
Snapshots completed before the migration keep their per-interface services and simply have no containers.

## Consequences

- Services drop from about 160 to one per system (44). The C4 System, Container and Component levels
  are all present, and a service page can answer "what runs this and on which interface".
- Old ids keep working through 301 until 2027-06-01. Agents and links can migrate on their own schedule.
- The renderer adds 2.7 MB to the api binary, and no `k8s.io` package except `sigs.k8s.io/yaml`. The MCP
  binary does not link it. The full Helm SDK stays in `go.mod` for the loader and the equivalence test,
  so `golang.org/x/net` v0.63.0 and `golang.org/x/crypto` v0.59.0 keep govulncheck and trivy green.
- The lean engine has to follow Helm. A chart feature it does not mirror (subcharts, a `.Capabilities`
  API version outside the default set) renders differently or fails with a `CHART_RENDER_FAILED` finding.
  The equivalence test is the check, and it must be re-run when a chart adopts a new Helm feature.
- Chart rendering costs one tree listing and a raw read per chart file and value file. It runs with the
  importer's concurrency, at the bundle's release tag, so the containers match the released version.
- What a chart renders depends on the platform values at `PLATFORM_REF`. A values change shows up as a
  container diff on the next snapshot.
- A future Helm v4 migration, or a switch to the SDK engine if the size stops mattering, only touches
  `internal/adapters/outbound/helm`, behind `ports.ChartRenderer`.
