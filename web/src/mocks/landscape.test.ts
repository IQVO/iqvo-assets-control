import { describe, expect, it } from "vitest";
import fixtures from "./fixtures.json";
import { MockBackend, ProblemError, type Fixtures } from "./landscape";

const fx = fixtures as unknown as Fixtures;
const b = new MockBackend(fx);
const l = b.landscape("latest");

describe("fixtures are realistic", () => {
  it("cover the real fleet scale", () => {
    expect(l.domains.length).toBeGreaterThanOrEqual(5);
    expect(l.apps.size).toBeGreaterThanOrEqual(45);
    expect(l.events.size).toBeGreaterThanOrEqual(200);
    expect(new Set(l.relations.map((r) => r.technology))).toEqual(new Set(["rest", "event", "mcp", "a2a"]));
    expect(new Set(l.relations.map((r) => r.provenance))).toEqual(new Set(["declared", "derived", "pinned"]));
  });
});

describe("graph projection", () => {
  it("application granularity: compound domain boxes, merged edges, ranking by inbound", () => {
    const g = b.graph(l, { granularity: "application" });
    const apps = g.nodes.filter((n) => n.type === "application");
    expect(apps.every((n) => n.parent && g.nodes.some((d) => d.id === n.parent && d.type === "domain"))).toBe(true);
    const keys = g.edges.map((e) => `${e.from}>${e.to}:${e.technology}`);
    expect(new Set(keys).size).toBe(keys.length);
    const top = [...apps].sort((a, c) => a.metrics.rank - c.metrics.rank)[0];
    expect(top.metrics.rank).toBe(1);
    expect(top.metrics.inbound).toBe(Math.max(...apps.map((n) => n.metrics.inbound)));
  });
  it("technology filter and focus/depth", () => {
    const g = b.graph(l, { granularity: "application", technology: "mcp" });
    expect(g.edges.every((e) => e.technology === "mcp")).toBe(true);
    const f = b.graph(l, { granularity: "application", focus: "inventory-storage", depth: "1" });
    const ids = new Set(f.nodes.filter((n) => n.type === "application").map((n) => n.id));
    expect(ids.has("inventory-storage")).toBe(true);
    const adjacent = new Set(f.edges.filter((e) => e.from === "inventory-storage" || e.to === "inventory-storage").flatMap((e) => [e.from, e.to]));
    expect([...ids].every((id) => adjacent.has(id))).toBe(true);
    expect(ids.size).toBeLessThan(l.apps.size);
  });
  it("domain granularity aggregates across domains only", () => {
    const g = b.graph(l, { granularity: "domain" });
    expect(g.nodes.every((n) => n.type === "domain")).toBe(true);
    expect(g.edges.every((e) => e.from !== e.to)).toBe(true);
  });
  it("event granularity puts event-type nodes between producer and consumers", () => {
    const g = b.graph(l, { granularity: "event", domain: "wms" });
    const ev = g.nodes.filter((n) => n.type === "event");
    expect(ev.length).toBeGreaterThan(20);
    const e = g.edges.find((x) => x.from.startsWith("event:"))!;
    expect(g.edges.some((x) => x.to === e.from)).toBe(true);
  });
});

describe("impact", () => {
  it("events flow forward: a producer change hits its consumers", () => {
    const im = b.impact(l, "application:product-master", "1");
    const consumers = new Set(l.relations.filter((r) => r.technology === "event" && r.from === "product-master").map((r) => r.to));
    for (const c of consumers) expect(im.affected.some((a) => a.applicationId === c && a.distance === 1)).toBe(true);
  });
  it("requests flow backward: a provider change hits its callers", () => {
    const im = b.impact(l, "application:inventory-storage", "1");
    expect(im.affected.some((a) => a.applicationId === "warehouse-ops-agent" && a.technologies.includes("mcp"))).toBe(true);
  });
  it("rejects an unknown target", () => {
    expect(() => b.impact(l, "bogus", "1")).toThrow(ProblemError);
  });
});

describe("snapshots", () => {
  it("latest is the newest completed one and diffs against previous", () => {
    expect(l.ref.id).toBe(fx.snapshots.find((s) => s.status === "completed")!.id);
    const d = b.diff(l.ref.id, "previous");
    expect(d.applications.added).toContain("iqvo-assets-control");
    expect(d.relations.added.some((r) => r.provenance === "declared")).toBe(true);
  });
  it("404s every read when no import completed yet", () => {
    const empty = new MockBackend({ ...fx, snapshots: [] });
    expect(() => empty.landscape()).toThrow(/No snapshot yet/);
  });
});
