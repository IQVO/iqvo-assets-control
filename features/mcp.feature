Feature: The read-only MCP server
  An agent asks the design-time registry about the fleet through MCP tools (cmd/mcp). Every tool is
  a read of one completed snapshot (the latest unless the call names another), answered by the same
  use cases as the REST API, and refuses what it cannot answer with the REST error vocabulary.

  Background:
    Given the fixture fleet on GitHub
    And an import is requested and run
    And an MCP client connected to the read-only server

  Scenario: the server offers the curated tools, every read at L1 and one write at L3
    Then the MCP server lists the tools "diff_snapshots,find_capability,find_consumers,find_path,find_producers,get_briefing,get_container,get_context_map,get_decision,get_flow,get_graph_summary,get_impact,get_integration_options,get_journey,get_message,get_resource,get_resources,get_service,get_specification,get_system,list_agent_surfaces,list_channels,list_containers,list_decisions,list_domains,list_findings,list_journeys,list_related,list_resources,list_specifications,list_systems,request_snapshot_refresh,search"
    And every MCP tool but "request_snapshot_refresh" is read-only with authority "L1"
    And "request_snapshot_refresh" is the one MCP write, with authority "L3"

  Scenario: who produces and who consumes an event
    When the agent calls "find_producers" for message "com.warehouse.wms.product-master.product.ProductClassified"
    Then the answer names "service:product-master"
    When the agent calls "find_consumers" for message "com.warehouse.wms.product-master.product.ProductClassified"
    Then the answer names "service:slotting-optimization"

  Scenario: the impact of changing a system follows the dependency chain
    When the agent asks the impact of "system:product-master" up to depth 1
    Then the affected systems are "slotting-optimization"
    When the agent asks the impact of "system:product-master" up to depth 3
    Then the affected systems are "slotting-optimization,pick-face-replenishment"

  Scenario: a system read through MCP is the one REST answers
    When the agent calls "get_system" with id "warehouse-planning"
    Then the MCP answer equals what the REST use case answers for system "warehouse-planning"

  Scenario: the specification documents of a system, verified against its SHA256SUMS
    When the agent calls "list_specifications" with arguments '{"system_id":"warehouse-planning"}'
    Then the answer lists the "openapi" document from the "bundle" as "verified"
    And the answer lists the "mcp-primitives" document from the "bundle" as "verified"
    When the agent calls "list_specifications" with arguments '{"system_id":"product-master"}'
    Then the answer lists the "openapi" document from the "ecosystem" as "unchecked"
    When the agent calls "get_specification" with arguments '{"system_id":"warehouse-planning","kind":"a2a-agent-card"}'
    Then the specification document is whole JSON naming "warehouse-planning"

  Scenario: the containers of a service, rendered from its chart with the platform values
    When the agent calls "list_containers" with arguments '{"service":"warehouse-planning-mcp","kind":"agent"}'
    Then the answer names "service:warehouse-planning"
    When the agent calls "get_container" with arguments '{"id":"warehouse-planning-projector"}'
    Then the answer names "system:warehouse-planning"

  Scenario: which agent can do it, at what authority (the agent registry, ADR 0010)
    When the agent calls "find_capability" with arguments '{"q":"publish a capacity plan","max_authority":"L3"}'
    Then the answer names "system:warehouse-planning"
    When the agent calls "list_agent_surfaces" with arguments '{"context":"warehouse-planning","kind":"a2a-skill"}'
    Then the answer names "system:warehouse-planning"

  Scenario: explain an element, trace it and plan an integration (the architecture explorer, ADR 0015)
    When the agent calls "get_briefing" with arguments '{"type":"system","id":"product-master"}'
    Then the answer names "system:slotting-optimization"
    When the agent calls "find_path" with arguments '{"from":"system:pick-face-replenishment","to":"system:product-master","max_hops":3}'
    Then the answer names "system:slotting-optimization"
    When the agent calls "get_integration_options" with arguments '{"provider":"product-master","consumer":"slotting-optimization"}'
    Then the answer names "system:product-master"

  Scenario Outline: what a tool cannot answer is an error, never an empty answer
    When the agent calls "<tool>" with arguments '<arguments>'
    Then the call fails with "<slug>"

    Examples:
      | tool          | arguments                               | slug               |
      | get_system    | {"id":"no-such-system"}                 | system-not-found   |
      | list_systems  | {"domain":"no-such-domain"}             | domain-not-found   |
      | list_findings | {"system":"no-such-system"}             | system-not-found   |
      | get_message   | {"id":"com.nope.Nothing"}               | message-not-found  |
      | get_system    | {"id":"product-master","snapshot":"x1"} | snapshot-not-found |
      | list_systems  | {"scope":"public"}                      | invalid-parameter  |
      | get_impact    | {"target":"product-master"}             | invalid-parameter  |
      | search        | {"q":"  "}                              | invalid-parameter  |
      | list_specifications | {"system_id":"no-such-system"}    | system-not-found   |
      | get_specification | {"system_id":"warehouse-planning","kind":"wsdl"} | invalid-parameter |
      | get_specification | {"system_id":"warehouse-planning","kind":"openapi","source":"git"} | invalid-parameter |
      | get_specification | {"system_id":"product-master","kind":"a2a-agent-card"} | specification-not-found |
      | get_container | {"id":"no-such-container"}              | container-not-found |
      | list_containers | {"kind":"pod"}                        | invalid-parameter  |
      | find_capability | {"q":"plan","kind":"tool"}          | invalid-parameter  |
      | list_agent_surfaces | {"context":"no-such-system"}   | system-not-found   |
      | get_journey   | {"id":"no-such-journey"}                | journey-not-found  |
      | get_briefing  | {"type":"system","id":"no-such-system"} | system-not-found   |
      | get_briefing  | {"type":"galaxy","id":"x"}              | invalid-parameter  |
      | find_path     | {"from":"domain:wms","to":"system:product-master"} | invalid-parameter |
      | get_integration_options | {"provider":"no-such-system"} | system-not-found   |
