# Journeys

A journey is an end-to-end business story ("what happens when a shopper orders") told as an
ordered list of **stages**, each stage naming the flows it is made of. Flows are derived, one per
`business.process` of the System Assets bundles; a journey groups them so an IT team can read the
story across bounded contexts. The rules are in [ADR 0012](../../docs/adr/0012-journeys.md).

Journeys are the registry's own editorial config: they live here, are embedded in the binary
(`config/config.go`) and ship with an iqvo-assets-control release. A new or changed journey is
served only after the next release is deployed. Nothing about journeys lives in the ecosystem
repository.

## Format

One file per journey, `config/journeys/<id>.yaml` (only `*.yaml` files directly in this folder are
read):

```yaml
id: order-to-doorstep            # kebab-case, equals the file name
name: Order to doorstep
summary: A shopper places an order on the storefront and the parcel reaches their door.
actor: human:shopper             # optional: human:<role> | agent:<name> | system:<id>
outcome: The package is delivered and the shopper is notified.
owners: [claudioed]              # optional: catalog users or teams
stages:                          # ordered, at least two
  - id: place-order              # kebab-case, unique within the journey
    name: Place the order
    summary: Checkout confirms the delivery promise and customer-ordering records the order.
    flows: [order-placement, promise-confirmation]   # flow ids (= derived process ids), at least one
  - id: source-to-node
    name: Source the order to a node
    flows: [node-release]
```

Unknown keys are rejected. A structurally invalid file fails the unit test
(`go test ./internal/adapters/outbound/appconfig`) and the binary refuses to boot with it.

## Hand-offs are proven, never authored

For each pair of adjacent stages S -> T the importer looks for proofs in the flow graph of the
snapshot:

1. **event**: a flow of S has a step "X publishes m" and a flow of T has a step "Y handles m";
2. **call** (rest, mcp, a2a): a flow of S has a step "X calls m on P" (X a system, m an operation
   of the provider P) and a flow of T has a step performed by P.

If neither proves it, the hand-off is **manual** when a person or an agent starts the next stage
(an actor step of a flow of T sends a command to a system that works in T: the hand-off's
`starters`), else **broken**. The verbs come from the flow builder (`FlowStep.kind`), never from
the step titles: the journey never draws a link the contracts do not show.

## Findings (warning)

- `JOURNEY_UNKNOWN_FLOW`: a stage names a flow id no flow of the snapshot has.
- `JOURNEY_BROKEN_HANDOFF`: no proof and no starter between two adjacent stages (the finding names both stages
  and the systems of each side).

## Adding a journey

1. Find the flow ids: `GET /v1/flows` (or the Flows page); a flow id is its process id.
2. Write `config/journeys/<id>.yaml`, run `go test ./internal/adapters/outbound/appconfig`.
   Read the steps of every flow you name, and check in the producer's code what a stage summary claims.
   A hand-off is proven from the contracts, which do not say whether a consumer is running: when a
   `*_MODE` switch is off in warehouse-infra's helm-values, say so in the stage summary, and drop the
   sentence when the switch is turned on.
3. Release and deploy; then `GET /v1/journeys/<id>` shows its stages, hand-offs and health, and
   `GET /v1/findings?code=JOURNEY_BROKEN_HANDOFF` what the flows cannot prove yet.
