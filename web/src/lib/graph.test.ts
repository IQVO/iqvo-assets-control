import { describe, expect, it, vi } from "vitest";
import type { Graph, GraphEdge } from "../api/types";

// sigma's rendering module reads WebGL enums at import; jsdom has no WebGL (only the enums are needed here)
vi.hoisted(() => {
  const g = globalThis as Record<string, unknown>;
  const enums = new Proxy(function WebGL() {}, { get: (t, k) => (typeof k === "string" && /^[A-Z0-9_]+$/.test(k) ? 1 : Reflect.get(t, k)) });
  g.WebGLRenderingContext ??= enums;
  g.WebGL2RenderingContext ??= enums;
});
import fixtures from "../mocks/fixtures.json";
import { Landscape, type Fixtures } from "../mocks/landscape";
import { DASH, FlowEdgeProgram, SHADERS } from "./edgeProgram";
import { assignCurvatures, bfsDepth, bundleEdges, capNodes, CURVE, edgeKind, flowEnds, kindCounts, lineOf, typeCounts, viewModel } from "./graphModel";
import { EDGE_KINDS, EDGE_STYLE, NODE_STYLE } from "./graphTheme";
import { convexHull, insideConvex, paddedHull, polygonCentroid, traceRounded } from "./hull";
import { forceLayout, medianNearest, packPositions, radialLayout, rankRings, seedPositions, unpackPositions } from "./layout";

const land = new Landscape(fixtures as unknown as Fixtures);
const all = land.graph({ lens: "all" });

describe("graph view model", () => {
  it("caps a lens only above the cap, keeping the focus, its neighbours and every kept node's parent", () => {
    const keep = capNodes(all, 400, ["system", "domain"], "system:inventory-storage");
    expect(keep.size).toBeLessThanOrEqual(420);
    expect(keep.has("system:inventory-storage")).toBe(true);
    for (const n of all.nodes) if (keep.has(n.id) && n.parent) expect(keep.has(n.parent)).toBe(true);
    // the WebGL canvas draws the whole fleet: the default cap keeps everything
    expect(viewModel(all, { max: 4000, lens: "all" })).toMatchObject({ capped: false, total: all.nodes.length });
    expect(viewModel(all, { max: 4000, lens: "all" }).nodes).toHaveLength(all.nodes.length);
  });

  it("merges relationships per (direction, kind): every relationship is drawn exactly once", () => {
    const g = land.graph({ lens: "systems", detail: 1 });
    const v = bundleEdges(g.edges, new Set(g.nodes.map((n) => n.id)), (id) => g.nodes.find((n) => n.id === id)?.ref.type);
    expect(v.length).toBeLessThan(g.edges.length);
    expect(v.reduce((s, e) => s + e.edges.length, 0)).toBe(g.edges.filter((e) => e.from !== e.to).length);
    for (const e of v) expect(new Set(e.edges.map((x) => edgeKind(x))).size).toBe(1);
  });

  it("a pair that talks over events AND REST keeps two distinct edges: one dashed, one solid (owner rule)", () => {
    const ev: GraphEdge = { id: "1", from: "system:a", to: "system:b", type: "receives", technology: "event", provenance: ["catalog"], weight: 2, relationshipIds: [] };
    const rest: GraphEdge = { id: "2", from: "system:a", to: "system:b", type: "sends", technology: "rest", provenance: ["declared"], weight: 1, relationshipIds: [] };
    const v = bundleEdges([ev, rest], new Set(["system:a", "system:b"]));
    expect(v.map((e) => e.kind).sort()).toEqual(["event", "rest"]);
    expect(v.map((e) => EDGE_STYLE[e.kind].dashed).sort()).toEqual([false, true]);
    // parallel edges of one pair bow apart
    expect(new Set(v.map((e) => e.curvature)).size).toBe(2);
  });

  it("classifies how resources talk: events async, REST / MCP / A2A sync, owns and other", () => {
    expect(edgeKind({ type: "receives", technology: "event" })).toBe("event");
    expect(edgeKind({ type: "transports" })).toBe("event");
    expect(edgeKind({ type: "receives" }, "event", "service")).toBe("event");
    expect(edgeKind({ type: "receives", technology: "rest" })).toBe("rest");
    expect(edgeKind({ type: "receives", technology: "mcp" })).toBe("mcp");
    expect(edgeKind({ type: "dependsOn", technology: "a2a" })).toBe("a2a");
    expect(edgeKind({ type: "owns" })).toBe("owns");
    expect(edgeKind({ type: "triggers" }, "command", "event")).toBe("triggers");
    expect(edgeKind({ type: "dependsOn" })).toBe("other");
    for (const k of EDGE_KINDS) expect(EDGE_STYLE[k].dashed).toBe(k === "event");
  });

  it("draws an event dependency the way the events flow (producer -> consumer), every other edge as it points", () => {
    expect(flowEnds({ from: "system:consumer", to: "system:producer", type: "dependsOn" }, "event")).toEqual({ from: "system:producer", to: "system:consumer", reversed: true });
    expect(flowEnds({ from: "system:caller", to: "system:provider", type: "dependsOn" }, "rest")).toMatchObject({ from: "system:caller", to: "system:provider", reversed: false });
    expect(flowEnds({ from: "event:e", to: "service:s", type: "receives" }, "event")).toMatchObject({ from: "event:e", to: "service:s" });
  });

  it("curves both directions of a pair to their own side, and fans out same-direction parallels", () => {
    const es = [
      { from: "a", to: "b", kind: "event" as const, curvature: 0 },
      { from: "b", to: "a", kind: "event" as const, curvature: 0 },
      { from: "c", to: "d", kind: "event" as const, curvature: 0 },
      { from: "c", to: "d", kind: "rest" as const, curvature: 0 },
      { from: "e", to: "f", kind: "rest" as const, curvature: 0 },
    ];
    assignCurvatures(es);
    expect(es[0].curvature).toBeGreaterThan(0);
    expect(es[1].curvature).toBe(es[0].curvature);
    expect(es[2].curvature).toBe(-es[3].curvature);
    expect(es[4].curvature).toBe(CURVE.base);
  });

  it("labels at most 60 hubs on a big lens, and the legend counts types and kinds before its filters", () => {
    const vm = viewModel(land.graph({ lens: "services", detail: 1 }), { max: 4000, lens: "services" });
    expect(vm.nodes.filter((n) => n.hub).length).toBeLessThanOrEqual(60 + vm.nodes.filter((n) => n.type === "domain").length);
    const hidden = viewModel(all, { max: 4000, lens: "all", hiddenTypes: ["query"], hiddenKinds: ["owns"] });
    expect(hidden.nodes.some((n) => n.type === "query")).toBe(false);
    expect(hidden.edges.some((e) => e.kind === "owns")).toBe(false);
    expect(Object.fromEntries(hidden.typeTotals).query).toBe(all.nodes.filter((n) => n.ref.type === "query").length);
    expect(Object.fromEntries(hidden.kindTotals).owns).toBeGreaterThan(0);
  });

  it("the strongest provenance decides the weight of the line", () => {
    expect(lineOf(["derived", "declared"])).toBe("declared");
    expect(lineOf(["pinned", "catalog"])).toBe("catalog");
    expect(lineOf(["pinned"])).toBe("pinned");
  });

  it("counts types and kinds in the legend's order", () => {
    expect(typeCounts([{ type: "event" }, { type: "system" }, { type: "event" }])).toEqual([
      ["system", 1],
      ["event", 2],
    ]);
    expect(kindCounts([{ kind: "rest" }, { kind: "event" }, { kind: "rest" }])).toEqual([
      ["event", 1],
      ["rest", 2],
    ]);
  });
});

describe("focus and depth", () => {
  it("BFS distance over edges (either direction) and parent links", () => {
    const nodes = [{ id: "f" }, { id: "a" }, { id: "b" }, { id: "c" }, { id: "d", parent: "c" }, { id: "x" }];
    const edges = [
      { from: "f", to: "a" },
      { from: "b", to: "a" },
      { from: "b", to: "c" },
    ];
    const d = bfsDepth("f", nodes, edges);
    expect(Object.fromEntries(d)).toEqual({ f: 0, a: 1, b: 2, c: 3, d: 4 });
    expect(Object.fromEntries(bfsDepth("f", nodes, edges, 2))).toEqual({ f: 0, a: 1, b: 2 });
    expect(bfsDepth("missing", nodes, edges).size).toBe(0);
  });

  it("depth grows the neighbourhood and every node gets its ring (real fixture)", () => {
    const focus = "system:inventory-storage";
    let last = 0;
    for (const depth of [1, 2, 3]) {
      const g = land.graph({ lens: "systems", detail: 1, focus, depth });
      const vm = viewModel(g, { max: 4000, lens: "systems", focus });
      expect(vm.nodes.find((n) => n.id === focus)?.depth).toBe(0);
      const maxDepth = Math.max(...vm.nodes.map((n) => n.depth ?? 0));
      expect(maxDepth).toBeLessThanOrEqual(depth + 1);
      expect(vm.nodes.length).toBeGreaterThanOrEqual(last);
      last = vm.nodes.length;
    }
  });

  it("radial layout: the focus at the centre, one ring per depth, rings ordered outward, no two ring-1 nodes on top of each other", () => {
    const focus = "system:inventory-storage";
    const g = land.graph({ lens: "systems", detail: 1, focus, depth: 2 });
    const vm = viewModel(g, { max: 4000, lens: "systems", focus });
    const nodes = vm.nodes.map((n) => ({ id: n.id, type: n.type, domain: n.domainId, parent: n.parent, size: 9, weight: 1, depth: n.depth, label: n.label }));
    const { pos, radii } = radialLayout(nodes, vm.edges.map((e) => ({ source: e.from, target: e.to })), focus);
    expect(pos[focus]).toEqual({ x: 0, y: 0 });
    for (let d = 2; d < radii.length; d++) if (radii[d] && radii[d - 1]) expect(radii[d]).toBeGreaterThan(radii[d - 1]);
    const ring1 = vm.nodes.filter((n) => n.depth === 1);
    for (const n of ring1) expect(Math.hypot(pos[n.id].x, pos[n.id].y)).toBeCloseTo(radii[1], 3);
    for (let i = 0; i < ring1.length; i++) for (let j = i + 1; j < ring1.length; j++) expect(Math.hypot(pos[ring1[i].id].x - pos[ring1[j].id].x, pos[ring1[i].id].y - pos[ring1[j].id].y)).toBeGreaterThan(40);
  });

  it("the faded rest goes outside the neighbourhood", () => {
    const focus = "system:inventory-storage";
    const g = land.graph({ lens: "systems", detail: 1, focus, depth: 1 });
    const ctx = land.graph({ lens: "systems", detail: 1 });
    const vm = viewModel(g, { max: 4000, lens: "systems", focus, context: ctx });
    const rest = vm.nodes.filter((n) => n.rest);
    expect(rest.length).toBe(ctx.nodes.length - g.nodes.filter((n) => ctx.nodes.some((c) => c.id === n.id)).length);
    const nodes = vm.nodes.map((n) => ({ id: n.id, type: n.type, size: 9, weight: 1, depth: n.depth, rest: n.rest }));
    const { pos, radii } = radialLayout(nodes, vm.edges.map((e) => ({ source: e.from, target: e.to })), focus);
    const outer = Math.max(...radii.filter(Boolean));
    for (const n of rest) expect(Math.hypot(pos[n.id].x, pos[n.id].y)).toBeGreaterThan(outer);
  });
});

describe("domain hulls", () => {
  it("convex hull of a square with an inner point", () => {
    const h = convexHull([
      { x: 0, y: 0 },
      { x: 1, y: 0 },
      { x: 1, y: 1 },
      { x: 0, y: 1 },
      { x: 0.5, y: 0.5 },
    ]);
    expect(h).toHaveLength(4);
    expect(polygonCentroid(h)).toMatchObject({ x: 0.5, y: 0.5 });
  });

  it("the padded hull contains every member disk, for one, two or many members", () => {
    for (const pts of [[{ x: 5, y: 5, r: 4 }], [{ x: 0, y: 0, r: 3 }, { x: 40, y: 10, r: 6 }], Array.from({ length: 40 }, (_, i) => ({ x: Math.cos(i) * i * 3, y: Math.sin(i * 1.7) * 50, r: 5 }))]) {
      const h = paddedHull(pts, 12);
      expect(h.length).toBeGreaterThanOrEqual(3);
      for (const p of pts) {
        expect(insideConvex(h, p)).toBe(true);
        for (const a of [0, Math.PI / 2, Math.PI, 1.5 * Math.PI]) expect(insideConvex(h, { x: p.x + Math.cos(a) * (p.r + 8), y: p.y + Math.sin(a) * (p.r + 8) })).toBe(true);
      }
    }
  });

  it("traces a closed rounded path through the hull", () => {
    const calls: string[] = [];
    traceRounded({ moveTo: () => calls.push("M"), quadraticCurveTo: () => calls.push("Q"), closePath: () => calls.push("Z") }, paddedHull([{ x: 0, y: 0 }], 10, 8));
    expect(calls[0]).toBe("M");
    expect(calls.at(-1)).toBe("Z");
    expect(calls.filter((c) => c === "Q")).toHaveLength(8);
  });
});

describe("force layout (domain clusters)", () => {
  const g = land.graph({ lens: "systems", detail: 1 });
  const nodes = g.nodes.map((n) => ({ id: n.id, type: n.ref.type, domain: n.domainId, parent: n.parent, size: 10, weight: n.metrics.inbound, labelLen: n.ref.name.length }));
  const edges = g.edges.map((e) => ({ source: e.from, target: e.to, weight: e.weight }));

  it("is deterministic, keeps domains apart and puts every domain node inside its own cluster", () => {
    const a = forceLayout({ nodes, edges, aspect: 1.6 });
    const b = forceLayout({ nodes, edges, aspect: 1.6 });
    expect(b).toEqual(a);
    const byDomain = new Map<string, { x: number; y: number }[]>();
    for (const n of nodes) (byDomain.get(n.domain ?? "") ?? byDomain.set(n.domain ?? "", []).get(n.domain ?? "")!).push(a[n.id]);
    const hulls = new Map([...byDomain].map(([d, ps]) => [d, paddedHull(ps, 4)]));
    // no member of one domain inside another domain's hull
    for (const n of nodes) for (const [d, h] of hulls) if (d !== (n.domain ?? "") && h.length >= 3) expect(insideConvex(h, a[n.id])).toBe(false);
  });

  it("keeps nodes apart (no two disks overlap) and uses the canvas aspect", () => {
    const pos = forceLayout({ nodes, edges, aspect: 1.8 });
    const pts = nodes.map((n) => pos[n.id]);
    for (let i = 0; i < pts.length; i++) for (let j = i + 1; j < pts.length; j++) expect(Math.hypot(pts[i].x - pts[j].x, pts[i].y - pts[j].y)).toBeGreaterThan(20);
    const xs = pts.map((p) => p.x);
    const ys = pts.map((p) => p.y);
    expect((Math.max(...xs) - Math.min(...xs)) / (Math.max(...ys) - Math.min(...ys))).toBeGreaterThan(1);
    expect(medianNearest(pts)).toBeGreaterThan(30);
  });

  it("seeds new nodes from the previous map (stable transitions)", () => {
    const seed = seedPositions(nodes, { [nodes[0].id]: { x: 123, y: 456 } });
    expect(seed[nodes[0].id]).toEqual({ x: 123, y: 456 });
  });

  it("rank rings put rank 1 in the middle", () => {
    const pos = rankRings(nodes.map((n, i) => ({ ...n, rank: i + 1 })));
    expect(Math.hypot(pos[nodes[0].id].x, pos[nodes[0].id].y)).toBe(0);
    expect(Math.hypot(pos[nodes[1].id].x, pos[nodes[1].id].y)).toBeGreaterThan(0);
  });

  it("positions cross the worker boundary as one Float32Array", () => {
    const pos = { a: { x: 1.5, y: -2 }, b: { x: 3, y: 4 } };
    expect(unpackPositions(packPositions(pos, ["a", "b"]), ["a", "b"])).toEqual(pos);
  });
});

describe("edge program (dashed = async, solid = sync)", () => {
  it("writes the dashed and flow flags per edge and keeps the dash + arrow logic in the shaders", () => {
    const fake = { array: new Float32Array(11) } as unknown as FlowEdgeProgram;
    const node = { x: 0, y: 0, size: 5, color: "#000", label: "", hidden: false, forceLabel: false, zIndex: 0, type: "circle", highlighted: false };
    FlowEdgeProgram.prototype.processVisibleItem.call(fake, 7, 0, node, { ...node, x: 10 }, { color: "#44ccac", size: 2, label: "", hidden: false, forceLabel: false, zIndex: 0, type: "arrow", curvature: 0.2, dashed: 1, flow: 1 } as never);
    const a = (fake as unknown as { array: Float32Array }).array;
    // source, target, target size, thickness, curvature, dashed, flow, colour, id
    expect([...a.slice(0, 9)].map((x) => Math.round(x * 100) / 100)).toEqual([0, 0, 10, 0, 5, 2, 0.2, 1, 1]);
    expect(a[10]).toBe(7);
    expect(SHADERS.FRAGMENT).toContain("v_dashed > 0.5 && !inArrow");
    expect(SHADERS.FRAGMENT).toContain("u_time * u_dash.z * v_flow");
    expect(SHADERS.FRAGMENT).toContain("#ifdef PICKING_MODE");
    expect(DASH.on).toBeLessThan(DASH.period);
  });

  it("node and edge colours never use amber (the findings signal)", () => {
    const amber = "#f2b84b";
    for (const s of Object.values(NODE_STYLE)) expect([s.fill, s.ring, s.icon].map((c) => c.toLowerCase())).not.toContain(amber);
    for (const k of EDGE_KINDS) expect(EDGE_STYLE[k].color.toLowerCase()).not.toBe(amber);
  });
});

describe("main-thread budget at fleet scale", () => {
  it("the view model of the full fleet graph (1,593 nodes, 4,521 edges) is well under one 200 ms task", () => {
    const g: Graph = all;
    viewModel(g, { max: 4000, lens: "all" });
    const t0 = performance.now();
    const vm = viewModel(g, { max: 4000, lens: "all", focus: "system:inventory-storage" });
    const ms = performance.now() - t0;
    expect(vm.nodes.length).toBe(g.nodes.length);
    expect(ms).toBeLessThan(150);
  });
});
