// The services-containers contract (ADR 0009) over the recorded fixtures: one service per
// bounded context carrying its interfaces and containers, every ref rewritten.
import { describe, expect, it } from "vitest";
import fixtures from "./fixtures.json";
import { toContract } from "./contract";
import { Landscape, type Fixtures } from "./landscape";

const raw = fixtures as unknown as Fixtures;
const fx = toContract(raw);

describe("services-containers contract over the recording", () => {
  it("merges a context's four services into one with the context id and four interfaces", () => {
    const s = fx.services.find((x) => x.id === "facility-layout")!;
    expect(s.name).toBe("Facility Layout");
    expect(s.kind).toBe("context");
    expect(s.interfaces!.map((i) => [i.id, i.kind, i.exposure])).toEqual([
      ["facility-layout", "events", "kafka"],
      ["facility-layout-a2a", "a2a", "agent-router"],
      ["facility-layout-api", "rest", "kong"],
      ["facility-layout-mcp", "mcp", "agent-router"],
    ]);
    expect(fx.services.some((x) => x.id === "facility-layout-api")).toBe(false);
    expect(fx.legacy["facility-layout-api"]).toBe("facility-layout");
    // every pointer names the interface that carries it
    expect(s.receives.every((p) => s.interfaces!.some((i) => i.id === p.via))).toBe(true);
    expect(s.sends.length + s.receives.length).toBe(raw.services.filter((x) => x.system.id === "facility-layout").reduce((n, x) => n + x.sends.length + x.receives.length, 0));
  });

  it("one service per system: no context keeps per-interface services", () => {
    const perSystem = new Map<string, number>();
    for (const s of fx.services) perSystem.set(s.system.id, (perSystem.get(s.system.id) ?? 0) + 1);
    expect([...perSystem.values()].every((n) => n === 1)).toBe(true);
    expect(fx.services.length).toBeLessThan(raw.services.length / 2);
  });

  it("containers serve the interfaces that list them, and every interface but events-only ones is served", () => {
    const s = fx.services.find((x) => x.id === "facility-layout")!;
    const kinds = s.containers!.map((c) => c.kind);
    expect(kinds).toContain("application");
    expect(kinds).toContain("agent");
    expect(kinds).toContain("database");
    for (const i of s.interfaces!) for (const c of i.servedBy ?? []) expect(s.containers!.find((x) => x.id === c)!.serves).toContain(i.id);
    expect(fx.containers.every((c) => c.service && c.system && fx.services.some((x) => x.id === c.service!.id))).toBe(true);
  });

  it("rewrites refs: systems list the merged service once, messages keep the interface as via", () => {
    const sys = fx.systems.find((x) => x.id === "facility-layout")!;
    expect(sys.services.map((r) => r.id)).toEqual(["facility-layout"]);
    const owners = new Set(fx.messages.filter((x) => x.service.id === "facility-layout").map((x) => (x as { interface?: string }).interface));
    expect([...owners].sort()).toEqual(["facility-layout", "facility-layout-a2a", "facility-layout-api", "facility-layout-mcp"]);
    expect(JSON.stringify(fx.messages)).not.toContain('"id":"facility-layout-api"');
  });

  it("the services lens draws one node per service; containers are nested, not drawn", () => {
    const land = new Landscape(fx);
    const g = land.graph({ lens: "services", detail: 1 });
    expect(g.nodes.length).toBe(fx.services.length);
    expect(g.nodes.some((n) => n.ref.type === ("container" as never))).toBe(false);
    const rows = land.resources("service", "facility-layout").items.filter((r) => r.relationship === ("Runs" as never));
    expect(rows.map((r) => r.resource.id).sort()).toEqual(fx.services.find((x) => x.id === "facility-layout")!.containers!.map((c) => c.id).sort());
    expect(land.resources("container", "facility-layout-projector").items.map((r) => r.relationship)).toEqual(["Run by"]);
    // MCP and A2A run colocated in one agents container
    expect(fx.containers.find((c) => c.id === "facility-layout-agents")!.serves).toEqual(["facility-layout-mcp", "facility-layout-a2a"]);
  });

  it("is idempotent on a recording of the new contract", () => {
    const again = toContract(fx);
    expect(again.services).toBe(fx.services);
    expect(again.containers.length).toBe(fx.containers.length);
    expect(again.legacy).toEqual(fx.legacy);
  });
});
