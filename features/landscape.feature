Feature: The design-time landscape of the fleet
  iqvo-assets-control imports the fleet's published contracts (the ecosystem catalog and spec
  copies, every repository's System Assets bundle and contracts/pinned.json) into one immutable
  snapshot, then answers the graph, impact and findings questions over it.

  The fixture fleet is a fake GitHub serving real copies of the ecosystem catalog, seven
  AsyncAPI specs, the warehouse-planning 2.0.5 bundle and two pinned.json files.

  Background:
    Given the fixture fleet on GitHub

  Scenario: an import builds one completed snapshot from every source
    When an import is requested and run
    Then the latest snapshot is completed
    And it was built from the "ecosystem" source and 1 "system-bundle" and 2 "pinned-contracts" sources
    And the landscape holds 4 catalogued domains plus "platform" and "operator-experience"
    And application "warehouse-planning" is described at the "bundle" level with version "2.0.5"
    And application "product-master" is described at the "catalog" level

  Scenario: every relation carries the provenance it came from
    When an import is requested and run
    Then there is a "derived" "event" relation from "product-master" to "slotting-optimization"
    And there is a "pinned" "event" relation from "product-master" to "slotting-optimization"
    And there is a "pinned" "rest" relation from "product-discovery" to "pricing"
    And there is a "declared" "event" relation from "dock-scheduling" to "warehouse-planning"

  Scenario: the application graph merges the provenances of one edge
    When an import is requested and run
    Then the application graph has an "event" edge from "product-master" to "slotting-optimization" seen as "derived,pinned"
    And the graph focused on "pricing" at depth 1 holds exactly "pricing,product-discovery"
    And the event graph links "product-master" to event type "com.warehouse.wms.product-master.product.ProductClassified"

  Scenario: changing a producer reaches its consumers transitively
    When an import is requested and run
    Then changing application "product-master" affects "slotting-optimization" at distance 1 over "event"
    And changing application "product-master" affects "pick-face-replenishment" at distance 2 over "event"
    And changing application "product-master" at depth 1 does not affect "pick-face-replenishment"
    And changing event type "com.warehouse.wms.slotting-optimization.slotplan.SlotPlanApproved" affects "pick-face-replenishment"

  Scenario: the finding rules flag drift in the published contracts
    When an import is requested and run
    Then there is a "MISSING_BUNDLE" finding for "product-master"
    And there is no "MISSING_BUNDLE" finding for "warehouse-planning"
    And there is an "ORPHAN_EVENT" finding for "product-master" about "com.warehouse.wms.product-master.product.ProductRegistered"
    And there is a "DANGLING_SUBSCRIPTION" finding for "slotting-optimization" about "com.warehouse.wms.inventory-storage.stock.StockRelocated"
    And there are 13 "ORPHAN_EVENT_REASONED" findings

  Scenario: a pushed bundle outranks the one on GitHub at the next import
    Given "warehouse-planning" pushes its bundle as version "2.0.6"
    When an import is requested and run
    Then application "warehouse-planning" is described at the "bundle" level with version "2.0.6"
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
