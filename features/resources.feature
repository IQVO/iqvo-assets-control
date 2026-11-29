Feature: The REST resource model (ADR 0006)
  Every resource is addressed by its collection and id, and what hangs off it is a sub-resource below
  it. The resource-oriented successors answer exactly what the deprecated RPC-style reads answer, lists
  page on request in the snapshot's stable order, and an invalid filter value is refused by name.

  Background:
    Given the fixture fleet on GitHub
    And an import is requested and run

  Scenario: the successors answer what the deprecated RPC-style reads answer
    Then the relationships of "systems/product-master" are the Resources table of "system:product-master"
    And the relationships of "messages/product-master-ProductClassified" are the Resources table of "message:com.warehouse.wms.product-master.product.ProductClassified"
    And the impact of "systems/product-master" at depth 2 is the impact of "system:product-master" at depth 2
    And the impact of "channels/warehouse.product-master.events" at depth 3 is the impact of "channel:warehouse.product-master.events" at depth 3

  Scenario: sub-collections answer their parent's items only
    Then the services of system "product-master" are "product-master,product-master-api"
    And the producers of message "com.warehouse.wms.product-master.product.ProductClassified" are "service:product-master"
    And the versions of message "product-master-ProductClassified" are "1.0.0,1.1.0" with "1.1.0" the latest

  Scenario: a list pages in the snapshot's stable order
    Then walking the messages 7 at a time visits every message once, in order

  Scenario: an invalid filter value is refused, naming the parameter
    Then listing the systems of scope "bogus" is refused naming "scope"
    And listing the services of kind "bogus" is refused naming "kind"
