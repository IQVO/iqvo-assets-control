import { describe, expect, it } from "vitest";
import type { Flow, Graph, ResourcesRow } from "../api/types";
import { filterRows } from "../components/ResourcesTable";
import fixtures from "../mocks/fixtures.json";
import { Landscape, type Fixtures } from "../mocks/landscape";
import { actorLabel, advance, back, canvasHeight, fitZoom, groupSteps, MIN_ZOOM, ordered, owningIndex, pickDirection, roots, startWalk, stepHeight } from "./flow";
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
  const branching = fx.flows.find((f) => f.id === "exception-on-silence") as Flow;
  const sweep = "Shipping And Tracking runs schedule silence-sweep";
  it("orders steps from the entry points and walks a branch", () => {
    expect(roots(branching).map((s) => s.title)).toEqual([sweep]);
    expect(ordered(branching)[0].title).toBe(sweep);
    let w = startWalk(roots(branching)[0].id);
    w = advance(branching, { ...w, choice: 1 });
    expect(w.path).toHaveLength(2);
    expect(w.path[1]).toBe(branching.steps.find((s) => s.title === sweep)!.next[1].stepId);
    expect(advance(branching, w)).toEqual(w); // end of the flow
    expect(back(w).path).toHaveLength(1);
  });
  it("derived steps read in business language, one per fact, with the real actor", () => {
    const f = fx.flows.find((x) => x.id === "problem-solve-intake") as Flow;
    const titles = f.steps.map((s) => s.title);
    expect(new Set(titles).size).toBe(titles.length);
    expect(titles).toContain("Exception Management publishes ExceptionOpened");
    expect(titles.filter((t) => t.startsWith("Exception Management handles ")).length).toBe(roots(f).length);
    expect(f.steps.every((s) => !s.actor || s.actor.name !== "system")).toBe(true);
    expect(actorLabel(f.steps[0])).toBeUndefined(); // "<System> publishes ...": the title already names it
    expect(actorLabel({ id: "x", title: "A client calls x", next: [], actor: { kind: "system", name: "Kaller" } })).toBe("Kaller");
    expect(actorLabel({ id: "x", title: "x", next: [], actor: { kind: "human", name: "floor-lead" } })).toBe("person: floor-lead");
    expect(actorLabel({ id: "x", title: "x", next: [] })).toBeUndefined();
  });
  it("groups a step by the system that performs it, a person's or an agent's step as External", () => {
    const owning = owningIndex(fx.messages, fx.systems);
    const f = fx.flows.find((x) => x.id === "problem-solve-intake") as Flow;
    const handle = f.steps.find((s) => s.title.startsWith("Exception Management handles "))!;
    expect(handle.resource!.type).toBe("event");
    expect(groupSteps(f, "system", owning).get(handle.id)?.key).toBe("g:system:exception-management");
    expect(groupSteps(f, "domain-system", owning).get(handle.id)?.parent?.key).toMatch(/^g:domain:/);
    expect(groupSteps(f, "team", owning).get(handle.id)?.key).toMatch(/^g:team:/);
    const h = fx.flows.find((x) => x.steps.some((s) => s.actor?.kind === "human")) as Flow;
    const person = h.steps.find((s) => s.actor?.kind === "human")!;
    expect(groupSteps(h, "system", owning).get(person.id)?.label).toBe("External");
    expect(groupSteps(h, "none", owning).size).toBe(0);
  });
  it("sizes the diagram for reading: top to bottom unless too wide, never below the readable zoom", () => {
    expect(pickDirection(1000, { w: 600 }, { w: 300 })).toBe("TB"); // fits: stays top to bottom
    expect(pickDirection(1000, { w: 3600 }, { w: 700 })).toBe("LR"); // 17 entry points side by side
    expect(pickDirection(1000, { w: 3600 }, { w: 4000 })).toBe("TB");
    expect(fitZoom(1000, 3600)).toBe(MIN_ZOOM);
    expect(fitZoom(1000, 200)).toBe(1.1);
    expect(fitZoom(1056, 1000)).toBe(1);
    expect(canvasHeight(100, 1)).toBe(300);
    expect(canvasHeight(5000, 1)).toBe(2000);
    expect(canvasHeight(5000, 1, true)).toBe(640);
    expect(canvasHeight(600, 1)).toBe(656);
    expect(stepHeight("short")).toBe(50);
    expect(stepHeight("x".repeat(100))).toBe(84);
  });
});
