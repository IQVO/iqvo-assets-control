import { describe, expect, it } from "vitest";
import type { ContextMap, FlowStep, SystemRelationship } from "../api/types";
import { CARD_H, defaultLevel, GEOMETRY, isAsync, layoutContextMap, linkKinds, mapWidth, pillWidth, sentence } from "./contextMap";
import { stepLink, STEP_LINK_LABEL } from "./flow";

const ref = (id: string) => ({ type: "system" as const, id, name: id.replace(/-/g, " ") });
const rel = (id: string, technologies: SystemRelationship["technologies"]): SystemRelationship => ({ system: ref(id), label: "", technologies, provenance: ["declared"], relationshipIds: [] });
const map = (over: Partial<ContextMap> = {}): ContextMap =>
  ({
    snapshot: { id: "s", completedAt: "", sources: [] },
    system: ref("inventory-storage"),
    actors: [{ id: "human:operator", kind: "human", name: "operator" }],
    downstream: [rel("order-management", ["rest"]), rel("exception-management", ["event"]), rel("fulfillment", ["event", "rest"])],
    upstream: [rel("facility-layout", ["event", "rest"]), rel("product-master", ["event"])],
    ...over,
  }) as ContextMap;

describe("system context map layout (owner rule: the line says how they talk)", () => {
  it("draws one line per technology: a pair with events and REST gets two lines", () => {
    const L = layoutContextMap(map(), 2);
    const pair = L.edges.filter((e) => e.card === "out:facility-layout");
    expect(pair.map((e) => e.kind)).toEqual(["event", "rest"]);
    expect(new Set(pair.map((e) => e.d)).size).toBe(2);
    expect(pair.map((e) => e.label)).toEqual(["consumes events", "calls via REST"]);
    expect(L.edges).toHaveLength(1 + 1 + 1 + 2 + 2 + 1);
  });

  it("events are dashed (async) and point publisher -> consumer; calls are solid and point caller -> callee", () => {
    expect(isAsync("event")).toBe(true);
    for (const k of ["rest", "mcp", "a2a", "actor"] as const) expect(isAsync(k)).toBe(false);
    const L = layoutContextMap(map(), 2);
    const by = (card: string, kind: string) => L.edges.find((e) => e.card === card && e.kind === kind)!;
    // a dependent on the left consumes our events (arrow away from us) and calls us (arrow to us)
    expect(by("in:fulfillment", "event").toCenter).toBe(false);
    expect(by("in:fulfillment", "rest").toCenter).toBe(true);
    // we consume a provider's events (arrow to us) and call it (arrow away from us)
    expect(by("out:facility-layout", "event").toCenter).toBe(true);
    expect(by("out:facility-layout", "rest").toCenter).toBe(false);
    expect(by("actor:human:operator", "actor").toCenter).toBe(true);
    expect(by("out:facility-layout", "rest").sentence).toBe("inventory storage calls facility layout via REST");
    expect(by("in:exception-management", "event").sentence).toBe("exception management consumes events from inventory storage");
  });

  it("keeps the cards' order on the viewed system's side, so lines do not cross", () => {
    const L = layoutContextMap(map(), 2);
    for (const side of ["in:", "out:"]) {
      const ends = L.edges.filter((e) => e.card.startsWith(side) || (side === "in:" && e.card.startsWith("actor:"))).map((e) => Number(e.d.split(" ").pop()!.split(",")[1]));
      expect(ends).toEqual([...ends].sort((a, b) => a - b));
    }
  });

  it("places the cards in two columns beside the viewed system, without overlaps, inside the canvas", () => {
    const L = layoutContextMap(map(), 3);
    const left = L.nodes.filter((n) => n.side === "left");
    for (let i = 1; i < left.length; i++) expect(left[i].y).toBeGreaterThanOrEqual(left[i - 1].y + left[i - 1].h);
    for (const n of [...L.nodes, L.center]) {
      expect(n.x).toBeGreaterThanOrEqual(0);
      expect(n.y + n.h).toBeLessThanOrEqual(L.height);
      expect(n.x + n.w).toBeLessThanOrEqual(L.width);
    }
    expect(L.nodes.filter((n) => n.kind === "system").every((n) => n.h === CARD_H[3])).toBe(true);
    for (const e of L.edges) expect(e.pill.w).toBeGreaterThanOrEqual(pillWidth(e.label));
  });

  it("picks descriptions for small maps and names for big ones", () => {
    expect(defaultLevel(map())).toBe(2);
    const many = Array.from({ length: 9 }, (_, i) => rel(`s${i}`, ["event"]));
    expect(defaultLevel(map({ downstream: many }))).toBe(1);
  });

  it("orders the technologies of a relationship", () => {
    expect(linkKinds({ technologies: ["rest", "a2a", "event"] })).toEqual(["event", "rest", "a2a"]);
    expect(sentence("a2a", "a", "b")).toBe("a delegates to b via A2A");
  });
});

describe("flow step links", () => {
  const step = (id: string, type?: string, rid = "x"): FlowStep => ({ id, title: id, next: [], resource: type ? { type: type as "event", id: rid, name: rid } : undefined });
  it("an event delivered to its handler is async; a call to a command or a query is sync REST", () => {
    expect(stepLink(step("a", "event", "E"), step("b", "event", "E"))).toBe("event");
    expect(stepLink(step("a", "event", "E"), step("b", "event", "F"))).toBe("step");
    expect(stepLink(step("a"), step("b", "command"))).toBe("rest");
    expect(stepLink(step("a", "event", "E"), step("b", "query"))).toBe("rest");
    expect(stepLink(step("a", "command"), step("b", "event", "E"))).toBe("step");
    expect(STEP_LINK_LABEL.event).toBe("consumes event");
  });
});

describe("context map geometry", () => {
  it("the compact geometry is narrower and keeps every card inside the canvas", () => {
    const L = layoutContextMap(map(), 2, GEOMETRY.compact);
    expect(L.width).toBe(mapWidth(GEOMETRY.compact));
    expect(mapWidth(GEOMETRY.compact)).toBeLessThan(mapWidth(GEOMETRY.regular));
    for (const n of L.nodes) expect(n.x + n.w).toBeLessThanOrEqual(L.width);
  });
});
