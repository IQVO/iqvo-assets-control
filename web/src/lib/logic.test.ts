import { describe, expect, it } from "vitest";
import type { Flow, Graph, ResourcesRow } from "../api/types";
import { filterRows } from "../components/ResourcesTable";
import fixtures from "../mocks/fixtures.json";
import { Landscape, type Fixtures } from "../mocks/landscape";
import { advance, back, groupSteps, ordered, roots, startWalk } from "./flow";
import { bundleEdges, capNodes, lineOf, viewModel } from "./graphModel";
import { apiParams, readView, writeView } from "./graphState";
import { packLayout } from "./layout";

const land = new Landscape(fixtures as unknown as Fixtures);

describe("graph view model", () => {
  const all = land.graph({ lens: "all" });
  it("caps a 1,593-node lens, keeping the focus, its neighbours and every kept node's parent", () => {
    const keep = capNodes(all, 400, ["system", "domain"], "system:inventory-storage");
    expect(keep.size).toBeLessThanOrEqual(420);
    expect(keep.has("system:inventory-storage")).toBe(true);
    for (const n of all.nodes) if (keep.has(n.id) && n.parent) expect(keep.has(n.parent)).toBe(true);
  });
  it("merges parallel edges between two nodes into one drawn edge", () => {
    const g = land.graph({ lens: "systems", detail: 1 });
    const v = bundleEdges(g.edges, new Set(g.nodes.map((n) => n.id)));
    expect(v.length).toBeLessThan(g.edges.length);
    expect(v.reduce((s, e) => s + e.edges.length, 0)).toBe(g.edges.length);
  });
  it("labels at most 60 hubs at the overview zoom", () => {
    const vm = viewModel(land.graph({ lens: "services", detail: 1 }), { max: 400, lens: "services" });
    expect(vm.nodes.filter((n) => n.hub).length).toBe(60);
  });
  it("the strongest provenance decides the line", () => {
    expect(lineOf(["derived", "declared"])).toBe("declared");
    expect(lineOf(["pinned", "catalog"])).toBe("catalog");
    expect(lineOf(["pinned"])).toBe("pinned");
  });
});

describe("packed map layout", () => {
  it("never overlaps two nodes' label boxes (systems lens, detail 2)", () => {
    const g: Graph = land.graph({ lens: "systems", detail: 2 });
    const nodes = g.nodes.map((n) => ({ id: n.id, parent: n.parent, w: 40 + n.ref.name.length * 7, h: 50, weight: n.metrics.inbound }));
    const pos = packLayout(nodes);
    const parents = new Set(nodes.map((n) => n.parent).filter(Boolean));
    const leaves = nodes.filter((n) => !parents.has(n.id));
    expect(Object.keys(pos)).toHaveLength(leaves.length);
    const box = (n: (typeof leaves)[number]) => ({ x1: pos[n.id].x - n.w / 2, x2: pos[n.id].x + n.w / 2, y1: pos[n.id].y - n.h / 2, y2: pos[n.id].y + n.h / 2 });
    for (let i = 0; i < leaves.length; i++)
      for (let j = i + 1; j < leaves.length; j++) {
        const a = box(leaves[i]);
        const b = box(leaves[j]);
        expect(a.x1 < b.x2 - 0.01 && b.x1 < a.x2 - 0.01 && a.y1 < b.y2 - 0.01 && b.y1 < a.y2 - 0.01).toBe(false);
      }
  });
});

describe("graph URL state", () => {
  it("defaults to the systems lens at detail 1 and round-trips", () => {
    const v = readView(new URLSearchParams(""));
    expect(v).toMatchObject({ lens: "systems", detail: "1", depth: 1, mode: "map", cap: 400 });
    const sp = writeView({ ...v, lens: "services", detail: "2", focus: "service:x", depth: 2, prov: ["declared"] }, new URLSearchParams("snapshot=s1"));
    expect(sp.toString()).toBe("snapshot=s1&lens=services&detail=2&focus=service%3Ax&depth=2&provenance=declared");
    expect(readView(sp)).toMatchObject({ lens: "services", detail: "2", focus: "service:x", depth: 2, prov: ["declared"] });
    expect(apiParams(readView(sp))).toMatchObject({ lens: "services", detail: "2", focus: "service:x", depth: 2, provenance: "declared" });
  });
  it("a one-layer lens has no detail control", () => {
    expect(readView(new URLSearchParams("lens=message-flow&detail=2")).detail).toBe("all");
  });
});

describe("Resources table rows", () => {
  const rows = land.resources("system", "inventory-storage").items;
  it("filters by direction and type and searches names and ids", () => {
    const sort = { key: "relationship" as const, dir: 1 as const };
    expect(filterRows(rows, { dir: "inbound", types: [], q: "" }, sort).every((r: ResourcesRow) => r.direction === "inbound")).toBe(true);
    expect(filterRows(rows, { dir: "all", types: ["service"], q: "" }, sort).map((r) => r.relationship)).toEqual(["Contains", "Contains", "Contains", "Contains"]);
    expect(filterRows(rows, { dir: "all", types: [], q: "inventory-storage-mcp" }, sort)).toHaveLength(1);
  });
});

describe("flows", () => {
  const fx = fixtures as unknown as Fixtures;
  const branching = fx.flows.find((f) => f.id === "acknowledgement-deadline-monitoring") as Flow;
  it("orders steps from the entry points and walks a branch", () => {
    expect(roots(branching).map((s) => s.title)).toEqual(["system runSweep"]);
    expect(ordered(branching)[0].title).toBe("system runSweep");
    let w = startWalk(roots(branching)[0].id);
    w = advance(branching, { ...w, choice: 1 });
    expect(w.path).toHaveLength(2);
    expect(w.path[1]).toBe(branching.steps.find((s) => s.title === "system runSweep")!.next[1].stepId);
    expect(advance(branching, w)).toEqual(w); // end of the flow
    expect(back(w).path).toHaveLength(1);
  });
  it("groups message steps by their owning system, actor-only steps as External", () => {
    const owning = new Map(fx.messages.map((m) => [`${m.kind}:${m.id}`, { system: m.system, domain: m.domain, owner: m.owners[0] }]));
    const f = fx.flows.find((x) => x.steps.some((s) => s.resource?.type === "event")) as Flow;
    const ev = f.steps.find((s) => s.resource?.type === "event")!;
    expect(groupSteps(f, "system", owning).get(ev.id)?.key).toBe(`g:system:${fx.messages.find((m) => m.id === ev.resource!.id)!.system.id}`);
    expect(groupSteps(f, "domain-system", owning).get(ev.id)?.parent?.key).toMatch(/^g:domain:/);
    const h = fx.flows.find((x) => x.steps.some((s) => s.actor && !s.resource && s.actor.kind === "human")) as Flow;
    const actor = h.steps.find((s) => s.actor && !s.resource && s.actor.kind === "human")!;
    expect(groupSteps(h, "system", owning).get(actor.id)?.label).toBe("External");
  });
});
