import { describe, expect, it } from "vitest";
import { matches, parse } from "./expr";

const app = { id: "inventory-storage", label: "Inventory Storage", domain: "wms", kind: "bounded-context", classification: "Core", inbound: 12, outbound: 7, rank: 2, findings: 1, node: true, orphan: false };
const agent = { id: "warehouse-ops-agent", label: "Warehouse Ops Agent", domain: "operator-experience", kind: "agent", inbound: 0, outbound: 31, rank: 40, findings: 1, node: true, orphan: false };
const edge = { id: "a>b:mcp", technology: "mcp", provenance: ["declared"], weight: 1, from: "warehouse-ops-agent", to: "inventory-storage", edge: true };

describe("find/hide expressions", () => {
  it("empty input matches nothing", () => {
    expect(parse("  ").expr).toBeNull();
    expect(matches(null, app)).toBe(false);
  });
  it("compares strings, numbers and name (id or label)", () => {
    expect(matches(parse("domain = wms").expr, app)).toBe(true);
    expect(matches(parse("inbound >= 12").expr, app)).toBe(true);
    expect(matches(parse("inbound > 12").expr, app)).toBe(false);
    expect(matches(parse("name = inventory-storage").expr, app)).toBe(true);
    expect(matches(parse("name ~ storage").expr, app)).toBe(true);
    expect(matches(parse("rank <= 3").expr, agent)).toBe(false);
  });
  it("and binds tighter than or; negation works", () => {
    const e = parse("kind = agent or domain = wms and inbound > 100").expr;
    expect(matches(e, agent)).toBe(true);
    expect(matches(e, app)).toBe(false);
    expect(matches(parse("!kind = bounded-context").expr, agent)).toBe(true);
    expect(matches(parse("not kind = agent").expr, agent)).toBe(false);
  });
  it("does not split hyphenated ids containing 'and'", () => {
    const e = parse("name = shipping-and-tracking").expr;
    expect(matches(e, { id: "shipping-and-tracking", label: "Shipping And Tracking" })).toBe(true);
  });
  it("matches edge fields with aliases and array values", () => {
    expect(matches(parse("tech = mcp").expr, edge)).toBe(true);
    expect(matches(parse("prov = pinned").expr, edge)).toBe(false);
    expect(matches(parse("provenance != pinned").expr, edge)).toBe(true);
  });
  it("bare text matches names and boolean flags", () => {
    expect(matches(parse("ops").expr, agent)).toBe(true);
    expect(matches(parse("edge").expr, edge)).toBe(true);
    expect(matches(parse("edge").expr, app)).toBe(false);
  });
  it("reports unknown fields", () => {
    expect(parse("colour = red").errors).toEqual(['unknown field "colour"']);
  });
});
