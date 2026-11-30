// ADR 0009 in the recorded snapshot: one service per bounded context carrying its interfaces and
// its C4 containers, and the mock's Resources rows for `runs` equal to the backend's.
import { describe, expect, it } from "vitest";
import fixtures from "./fixtures.json";
import { Landscape, type Fixtures } from "./landscape";

const fx = fixtures as unknown as Fixtures;

describe("services and containers in the recording", () => {
  it("one service per system; a bounded context's interfaces carry the v1 per-interface ids", () => {
    const perSystem = new Map<string, number>();
    for (const s of fx.services) perSystem.set(s.system.id, (perSystem.get(s.system.id) ?? 0) + 1);
    expect([...perSystem.values()].every((n) => n === 1)).toBe(true);
    const s = fx.services.find((x) => x.id === "facility-layout")!;
    expect(s.kind).toBe("context");
    expect(s.interfaces!.map((i) => [i.id, i.kind, i.exposure])).toEqual([
      ["facility-layout", "events", "kafka"],
      ["facility-layout-api", "rest", "kong"],
      ["facility-layout-mcp", "mcp", "agent-router"],
      ["facility-layout-a2a", "a2a", "agent-router"],
    ]);
    // every pointer at the service end names one of its interfaces
    expect([...s.sends, ...s.receives].every((p) => !p.via || s.interfaces!.some((i) => i.id === p.via))).toBe(true);
  });

  it("containers serve the interfaces that list them, and every container belongs to a recorded service", () => {
    for (const s of fx.services) for (const i of s.interfaces ?? []) for (const c of i.servedBy) expect(fx.containers.find((x) => x.id === c)!.serves).toContain(i.id);
    expect(fx.containers.every((c) => fx.services.some((s) => s.id === c.service.id))).toBe(true);
    const agents = fx.containers.find((c) => c.id === "facility-layout-agents")!;
    expect(agents.kind).toBe("agent");
    expect([...agents.serves].sort()).toEqual(["facility-layout-a2a", "facility-layout-mcp"]);
  });

  it("the graph nests every container under its service; no lens draws them", () => {
    const land = new Landscape(fx);
    const nested = fx.graph.nodes.filter((n) => n[0].startsWith("container:"));
    expect(nested.length).toBe(fx.containers.length);
    for (const lens of ["services", "all"]) expect(land.graph({ lens, detail: 0 }).nodes.some((n) => (n.ref.type as string) === "container")).toBe(false);
    const runs = land.resources("service", "facility-layout").items.filter((r) => r.relationship === "Runs");
    expect(runs.map((r) => r.resource.id).sort()).toEqual(fx.containers.filter((c) => c.service.id === "facility-layout").map((c) => c.id).sort());
    expect(land.resources("container", "facility-layout-projector").items.map((r) => `${r.relationship}|${r.resource.id}`)).toEqual(["Run by|facility-layout"]);
  });
});
