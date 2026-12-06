Feature: The architecture explorer (ADR 0015)
  An architect asks what an element is and how it fits, how two elements are connected and how to
  integrate with a system. Every answer is computed from one completed snapshot, the same way on REST,
  MCP and A2A: no language model and no runtime traffic, so every sentence is provable from the model.

  Background:
    Given the fixture fleet on GitHub
    And an import is requested and run

  Scenario: a briefing explains a system and suggests what to ask next
    Then the briefing of "system:product-master" says "Product Master is an internal system"
    And the briefing of "system:product-master" lists "slotting-optimization" downstream
    And the briefing of "system:product-master" counts 2 dependents within 2 hops
    And the briefing of "system:product-master" suggests "assess_change_impact,plan_integration,trace_connection,find_capability,search_catalog"

  Scenario: a briefing of an event lists its producers upstream and its consumers downstream
    Then the briefing of "message:com.warehouse.wms.product-master.product.ProductClassified" lists "product-master" upstream
    And the briefing of "message:com.warehouse.wms.product-master.product.ProductClassified" lists "slotting-optimization" downstream

  Scenario: the path between two systems states each hop's direction
    Then "system:pick-face-replenishment" reaches "system:product-master" in 2 hops through "slotting-optimization"
    And the first hop from "system:product-master" to "system:slotting-optimization" is "depended-on-by"
    And "system:pick-face-replenishment" does not reach "system:product-master" within 1 hop
    And the paths from "system:pick-face-replenishment" to "system:product-master" are of kind "dependency"

  Scenario: systems with no dependency chain between them are only related, and the answer says so
    Then the paths from "system:warehouse-planning" to "system:slotting-optimization" are of kind "related"

  Scenario: the integration options of a system name what a consumer already uses
    Then integrating "slotting-optimization" with "product-master" is already done over "event"
    And the first recommendation for "slotting-optimization" integrating with "product-master" starts with "Already integrated"

  Scenario Outline: what the explorer cannot answer is refused, never an empty answer
    Then exploring "<read>" with "<arguments>" is refused with "<error>"

    Examples:
      | read        | arguments                                 | error            |
      | briefing    | system:no-such-system                     | system-not-found |
      | briefing    | galaxy:x                                  | type             |
      | paths       | domain:wms system:product-master          | from             |
      | paths       | system:checkout system:no-such-system     | system-not-found |
      | integration | product-master product-master             | consumer         |
      | integration | no-such-system                            | system-not-found |
