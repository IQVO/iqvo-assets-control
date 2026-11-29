Feature: MCP read parity and the snapshot refresh (ADR 0007)
  Every REST read is reachable through MCP with the same use cases, the same pagination and the same
  error vocabulary, and an agent can ask for a fresh import: the one write of the MCP surface, at
  authority L3, through the same use case as POST /v1/snapshots, attributed to the agent.

  Background:
    Given the fixture fleet on GitHub
    And an import is requested and run
    And an MCP client connected to the read-only server

  Scenario: list_resources pages a collection exactly as REST does
    Then walking "messages" through list_resources 9 at a time answers what the REST use case lists

  Scenario: list_related answers a sub-collection
    When the agent calls "list_related" with arguments '{"collection":"systems","id":"product-master","relation":"services"}'
    Then the related items are "product-master,product-master-api"

  Scenario: an agent requests a snapshot refresh
    When the agent calls "request_snapshot_refresh" with arguments '{"idempotency_key":"bdd-refresh-1","initiated_by":"agent:ops-agent"}'
    Then a pending snapshot is queued, attributed to "agent:ops-agent" via "mcp"
    And the REST snapshot list shows it first
    When the agent calls "request_snapshot_refresh" with arguments '{"idempotency_key":"bdd-refresh-1"}'
    Then the answer is the same snapshot, replayed
