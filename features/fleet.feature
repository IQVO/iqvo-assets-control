Feature: The fleet in EventCatalog's primitives
  iqvo-assets-control imports the fleet's published contracts (the ecosystem's EventCatalog front
  matter and spec copies, every repository's System Assets bundle and contracts/pinned.json) into
  one immutable snapshot of domains, systems, services, messages, channels, flows, entities and
  owners, with a provenance and evidence on every relationship, then answers the graph, impact and
  findings questions over it.

  The fixture fleet is a fake GitHub serving real copies of the ecosystem catalog (the wms domain,
  the product-master and product-master-api services with their events and queries, two channels
  and one user), seven AsyncAPI specs, the warehouse-planning 2.0.5 bundle and two pinned.json
  files.

  Background:
    Given the fixture fleet on GitHub

  Scenario: an import builds one completed snapshot from every source
    When an import is requested and run
    Then the latest snapshot is completed
    And it was built from the "ecosystem" source and 1 "system-bundle" and 2 "pinned-contracts" sources
    And the snapshot holds 6 domains, among them "platform" and "operator-experience"
    And system "warehouse-planning" is described at the "bundle" level with version "2.0.5"
    And system "product-master" is described at the "catalog" level

  Scenario: the catalog's service pair folds into one service with two interfaces (ADR 0009)
    When an import is requested and run
    Then system "product-master" contains the services "product-master"
    And service "product-master" is of kind "context" and service "product-master-api" of kind "context"
    And service "product-master" has the interfaces "product-master:events,product-master-api:rest"
    And service "product-master" links to the catalog page "/catalog/docs/services/product-master/1.1.0"

  Scenario: containers are derived from the chart rendered with the platform values
    When an import is requested and run
    Then service "warehouse-planning" runs the containers "warehouse-planning:application,warehouse-planning-agents:agent,warehouse-planning-analytics-db:database,warehouse-planning-db:database,warehouse-planning-projector:worker"
    And container "warehouse-planning-agents" serves "warehouse-planning-a2a,warehouse-planning-mcp"
    And there is exactly 1 "CHART_RENDER_FAILED" finding, about "system:slotting-optimization"

  Scenario: REST operations are queries or commands by their HTTP method
    When an import is requested and run
    Then every message of service "product-master-api" with method "GET" is a "query"
    And every message of service "product-master-api" with method "PUT" is a "command"
    And message "product-master-api-registerProduct" is a "command" the catalog files as a "query"
    And there is exactly 1 "CATALOG_KIND_MISMATCH" finding, about "service:product-master"

  Scenario: an event is its CloudEvents type and keeps the catalog's id and versions
    When an import is requested and run
    Then message "com.warehouse.wms.product-master.product.ProductClassified" has the catalog id "product-master-ProductClassified" and the versions "1.0.0,1.1.0"
    And it travels on the channels "warehouse.product-master.analytics,warehouse.product-master.events"

  Scenario: one fact found in several sources is one relationship with every provenance
    When an import is requested and run
    Then "service:product-master" sends "event:com.warehouse.wms.product-master.product.ProductClassified" seen as "catalog,derived"
    And "event:com.warehouse.wms.product-master.product.ProductClassified" is received by "service:slotting-optimization" seen as "derived"
    And system "slotting-optimization" depends on "product-master" seen as "derived,pinned"
    And system "product-discovery" depends on "pricing" seen as "derived,pinned"
    And system "warehouse-planning" depends on "dock-scheduling" seen as "declared"

  Scenario: the Resources table of a message
    When an import is requested and run
    Then the resources of "event:com.warehouse.wms.product-master.product.ProductClassified" are
      | relationship | direction | resource                                   |
      | Consumes     | outbound  | service:slotting-optimization              |
      | Owned by     | inbound   | user:claudioed                             |
      | Produces     | inbound   | service:product-master                     |
      | Transports   | inbound   | channel:warehouse.product-master.analytics |
      | Transports   | inbound   | channel:warehouse.product-master.events    |

  Scenario: the lenses of the architecture graph
    When an import is requested and run
    Then the "systems" lens at detail 1 has a "dependsOn" edge from "system:slotting-optimization" to "system:product-master"
    And the "message-flow" lens focused on "event:com.warehouse.wms.product-master.product.ProductClassified" shows "channel:warehouse.product-master.events" under the breadcrumb "domain:wms,system:product-master,service:product-master"
    And the "domains" lens shows only domains

  Scenario: the context map of a system
    When an import is requested and run
    Then the context map of "product-master" has "slotting-optimization" downstream
    And the context map of "warehouse-planning" has "dock-scheduling" upstream labelled "consumes events from"

  Scenario: changing a producer reaches its consumers transitively
    When an import is requested and run
    Then changing "system:product-master" affects "slotting-optimization" at distance 1 over "event"
    And changing "system:product-master" affects "pick-face-replenishment" at distance 2 over "event"
    And changing "system:product-master" at depth 1 does not affect "pick-face-replenishment"
    And changing "event:com.warehouse.wms.slotting-optimization.slotplan.SlotPlanApproved" affects "pick-face-replenishment" at distance 1 over "event"

  Scenario: flows are derived from the business processes of the bundles
    When an import is requested and run
    Then there are 8 flows derived from the bundles
    And flow "capacity-plan-publication" has 6 steps across 1 system
    And flow "capacity-plan-publication" has the step "Warehouse Planning publishes CapacityPlanPublished" leading nowhere
    And flow "capacity-plan-publication" has the step "Capacity planner calls publish a DRAFT CapacityPlan on Warehouse Planning" leading to 4 steps

  Scenario: the finding rules flag drift in the published contracts
    When an import is requested and run
    Then there is a "MISSING_BUNDLE" finding about "system:product-master"
    And there is no "MISSING_BUNDLE" finding about "system:warehouse-planning"
    And there is an "ORPHAN_EVENT" finding about "event:com.warehouse.wms.product-master.product.ProductRegistered"
    And there are 13 "ORPHAN_EVENT_REASONED" findings
    And there is no "CATALOG_DRIFT" finding about "system:product-master"

  Scenario Outline: a bundle that declares every authority and a paired write raises no agent-surface governance finding (ADR 0011)
    When an import is requested and run
    Then there are 0 "<code>" findings

    Examples:
      | code                        |
      | AGENT_SURFACE_NO_AUTHORITY  |
      | AGENT_WRITE_BELOW_L3        |
      | A2A_TOO_MANY_SKILLS         |
      | A2A_SKILL_WITHOUT_MCP_WRITE |
      | CONTEXT_MCP_WITHOUT_AGENT   |

  Scenario: a pushed bundle outranks the one on GitHub at the next import
    Given "warehouse-planning" pushes its bundle as version "2.0.6"
    When an import is requested and run
    Then system "warehouse-planning" is described at the "bundle" level with version "2.0.6"
    And it was built from the "ecosystem" source and 1 "pushed-bundle" and 2 "pinned-contracts" sources

  Scenario: an unchanged fleet imports to an empty diff
    When an import is requested and run
    And an import is requested and run
    Then the diff against the previous snapshot is empty

  Scenario: an import that cannot reach GitHub fails and keeps the previous snapshot
    When an import is requested and run
    And GitHub rate-limits every call
    And an import is requested and run
    Then the newest snapshot failed with a reason mentioning "rate limit"
    And the latest snapshot is completed
