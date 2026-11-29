// Graph layouts. The force layout (ForceAtlas2 + noverlap, graphology) and
// the flow layout (dagre on a headless Cytoscape) run OFF the main thread in
// a module Web Worker (layout.worker.ts) and post back one Float32Array; the
// focus layout (radial rings by BFS depth) and the rank rings are O(n) and
// run where they are called. Everything falls back to the main thread when
// workers are unavailable (tests) or the worker fails.
//
// Units: one layout unit is about one CSS pixel at the fit zoom of a large
// graph; nodes keep `size` (radius) apart.
import Graph from "graphology";
import forceAtlas2 from "graphology-layout-forceatlas2";
import noverlap from "graphology-layout-noverlap";

export type LayoutName = "fcose" | "dagre" | "concentric";
export type Pt = { x: number; y: number };
export type Positions = Record<string, Pt>;
export type LayoutNode = { id: string; type: string; domain?: string; parent?: string; size: number; weight: number; rank?: number; /** label characters, when the label is drawn at the overview zoom (layout keeps room for it) */ labelLen?: number };
export type LayoutEdge = { source: string; target: string; weight?: number };
export type ForceInput = { nodes: LayoutNode[]; edges: LayoutEdge[]; seed?: Positions; iterations?: number; /** width / height of the canvas: the layout is stretched toward it */ aspect?: number };
export type LayoutRequest = { kind: "force"; input: ForceInput } | { kind: "dagre"; input: { nodes: LayoutNode[]; edges: LayoutEdge[] } };

/** Median distance to the nearest neighbour (a sample of up to 400 nodes against all). */
export function medianNearest(pts: Pt[]): number {
  if (pts.length < 2) return 1;
  const step = Math.max(1, Math.floor(pts.length / 400));
  const d: number[] = [];
  for (let i = 0; i < pts.length; i += step) {
    let best = Infinity;
    for (let j = 0; j < pts.length; j++) {
      if (i === j) continue;
      const dx = pts[i].x - pts[j].x;
      const dy = pts[i].y - pts[j].y;
      const q = dx * dx + dy * dy;
      if (q < best && q > 1e-12) best = q;
    }
    if (best < Infinity) d.push(Math.sqrt(best));
  }
  d.sort((a, b) => a - b);
  return d[Math.floor(d.length / 2)] ?? 1;
}

/** Deterministic 0..1 noise from a string (same view = same picture). */
export function hash01(s: string): number {
  let h = 2166136261;
  for (let i = 0; i < s.length; i++) h = Math.imul(h ^ s.charCodeAt(i), 16777619);
  return ((h >>> 0) % 100000) / 100000;
}

/** Whether every hub label is drawn (the layout then keeps room for each): up to 80 labels in up to 400 nodes. */
export function isRoomy(nodes: number, labelled: number): boolean {
  return nodes <= 400 && labelled <= 80;
}

/** Average spacing between node centres, by graph size: small graphs get room for their labels. */
export function cellSize(n: number): number {
  return n < 40 ? 84 : n < 150 ? 66 : n < 400 ? 60 : 48;
}

/**
 * Seeds: the previous position when the node was drawn before (stable
 * transitions), else around its domain's sector on a circle (domains start
 * apart, so FA2 converges to separated clusters), else around its parent.
 */
export function seedPositions(nodes: LayoutNode[], prev: Positions = {}): Positions {
  const domains = [...new Set(nodes.map((n) => n.domain ?? ""))].sort();
  const R = Math.sqrt(nodes.length) * cellSize(nodes.length) * 0.5;
  const centre = new Map(domains.map((d, i) => [d, { x: R * Math.cos((i / domains.length) * 2 * Math.PI), y: R * Math.sin((i / domains.length) * 2 * Math.PI) }]));
  const out: Positions = {};
  for (const n of nodes) {
    const p = prev[n.id] ?? (n.parent ? prev[n.parent] : undefined);
    const c = centre.get(n.domain ?? "") ?? { x: 0, y: 0 };
    const a = hash01(n.id) * 2 * Math.PI;
    const r = (0.2 + 0.8 * hash01(`${n.id}#r`)) * R * (domains.length > 1 ? 0.45 : 1);
    out[n.id] = p ? { x: p.x + (prev[n.id] ? 0 : Math.cos(a) * 12), y: p.y + (prev[n.id] ? 0 : Math.sin(a) * 12) } : { x: c.x + Math.cos(a) * r, y: c.y + Math.sin(a) * r };
  }
  return out;
}

/**
 * Domain-clustered force layout, in two levels (EventCatalog's domain hulls
 * sit side by side, each readable inside):
 *  1. every domain lays out its own members: ForceAtlas2 (Barnes-Hut above
 *     300 nodes) on the edges inside the domain plus springs to the domain
 *     node (so it sits in the middle of its hull) and to each node's parent;
 *     scaled so the median nearest-neighbour distance is cellSize(n);
 *     noverlap (small graphs keep room for every hub label);
 *  2. the domains, as disks of their cluster's radius, are packed by a small
 *     force simulation: pulled together by the links between them, never
 *     overlapping, stretched toward the canvas aspect.
 */
export function forceLayout(input: ForceInput): Positions {
  const { nodes, edges } = input;
  if (!nodes.length) return {};
  const seed = seedPositions(nodes, input.seed);
  const byId = new Map(nodes.map((n) => [n.id, n]));
  const isDomain = (n: LayoutNode) => n.type === "domain" || n.type === "subdomain";
  const groupOf = (n: LayoutNode) => n.domain ?? "";
  const groups = new Map<string, LayoutNode[]>();
  for (const n of nodes) (groups.get(groupOf(n)) ?? groups.set(groupOf(n), []).get(groupOf(n))!).push(n);
  const cell = cellSize(nodes.length);
  // every hub labelled (and given room) while the graph is small enough to read them all
  const roomy = isRoomy(nodes.length, nodes.filter((n) => n.labelLen).length);
  const local = new Map<string, { pos: Positions; r: number }>();
  for (const [dom, members] of groups) local.set(dom, clusterLayout(members, edges, seed, byId, isDomain, cell, roomy, dom));

  // level 2: pack the domain disks
  const doms = [...groups.keys()];
  const idx = new Map(doms.map((d, i) => [d, i]));
  const w = new Map<string, number>();
  for (const e of edges) {
    const a = byId.get(e.source);
    const b = byId.get(e.target);
    if (!a || !b) continue;
    const ga = groupOf(a);
    const gb = groupOf(b);
    if (ga === gb) continue;
    const k = ga < gb ? `${ga}\u0000${gb}` : `${gb}\u0000${ga}`;
    w.set(k, (w.get(k) ?? 0) + 1);
  }
  const R = doms.map((d) => local.get(d)!.r);
  // hulls are padded on screen: the gap keeps two padded hulls apart at the fit zoom
  const gap = Math.max(72, cell * 1.4);
  // start: the biggest domain in the middle, the others around it in name order (deterministic)
  const order = doms.map((_, i) => i).sort((i, j) => R[j] - R[i] || doms[i].localeCompare(doms[j]));
  const P = doms.map(() => ({ x: 0, y: 0 }));
  const ring = R[order[0]] + gap + (order.length > 1 ? Math.max(...order.slice(1).map((i) => R[i])) : 0);
  order.slice(1).forEach((i, k) => {
    const a = (k / Math.max(1, order.length - 1)) * 2 * Math.PI + 0.3;
    P[i] = { x: ring * Math.cos(a), y: ring * Math.sin(a) };
  });
  const aspect = Math.min(2.4, Math.max(0.5, input.aspect ?? 1.6));
  const sx = Math.sqrt(aspect);
  const sy = 1 / sx;
  for (let it = 0; it < 400; it++) {
    const F = doms.map(() => ({ x: 0, y: 0 }));
    // links pull domains together
    for (const [k, c] of w) {
      const [ga, gb] = k.split("\u0000");
      const i = idx.get(ga)!;
      const j = idx.get(gb)!;
      const dx = P[j].x - P[i].x;
      const dy = P[j].y - P[i].y;
      const d = Math.hypot(dx, dy) || 1;
      const want = R[i] + R[j] + gap;
      const f = (0.02 * Math.log2(1 + c) * (d - want)) / d;
      F[i].x += dx * f;
      F[i].y += dy * f;
      F[j].x -= dx * f;
      F[j].y -= dy * f;
    }
    // gravity toward the centre, anisotropic (the canvas is wider than tall)
    for (let i = 0; i < doms.length; i++) {
      F[i].x -= (P[i].x / sx) * 0.012;
      F[i].y -= (P[i].y / sy) * 0.012;
    }
    for (let i = 0; i < doms.length; i++) {
      P[i].x += F[i].x;
      P[i].y += F[i].y;
    }
    // no overlap
    for (let i = 0; i < doms.length; i++)
      for (let j = i + 1; j < doms.length; j++) {
        const dx = P[j].x - P[i].x;
        const dy = P[j].y - P[i].y;
        const d = Math.hypot(dx, dy) || 0.01;
        const min = R[i] + R[j] + gap;
        if (d < min) {
          const push = (min - d) / 2 / d;
          P[i].x -= dx * push;
          P[i].y -= dy * push;
          P[j].x += dx * push;
          P[j].y += dy * push;
        }
      }
  }
  const pos: Positions = {};
  doms.forEach((d, i) => {
    for (const [id, p] of Object.entries(local.get(d)!.pos)) pos[id] = { x: P[i].x + p.x, y: P[i].y + p.y };
  });
  return pos;
}

/** One domain's members around (0, 0); returns the positions and the cluster radius. */
function clusterLayout(
  members: LayoutNode[],
  edges: LayoutEdge[],
  seed: Positions,
  byId: Map<string, LayoutNode>,
  isDomain: (n: LayoutNode) => boolean,
  cell: number,
  roomy: boolean,
  dom: string,
): { pos: Positions; r: number } {
  const label = (n: LayoutNode) => (roomy && n.labelLen ? Math.min(72, n.labelLen * 3.5 + 8) : 0);
  const room = (n: LayoutNode) => Math.max(n.size + (roomy ? 10 : 4), label(n));
  if (members.length === 1) return { pos: { [members[0].id]: { x: 0, y: 0 } }, r: room(members[0]) + 10 };
  const ids = new Set(members.map((n) => n.id));
  const g = new Graph({ type: "undirected", multi: false, allowSelfLoops: false });
  const sc = members.reduce((a, n) => ({ x: a.x + seed[n.id].x / members.length, y: a.y + seed[n.id].y / members.length }), { x: 0, y: 0 });
  for (const n of members) g.addNode(n.id, { x: seed[n.id].x - sc.x + (hash01(n.id) - 0.5), y: seed[n.id].y - sc.y + (hash01(`${n.id}#y`) - 0.5), size: n.size + 4 });
  const addW = (a: string, b: string, wt: number) => {
    if (a === b) return;
    if (g.hasEdge(a, b)) g.updateEdgeAttribute(a, b, "weight", (x) => (x as number) + wt);
    else g.addEdge(a, b, { weight: wt });
  };
  for (const e of edges) if (ids.has(e.source) && ids.has(e.target)) addW(e.source, e.target, Math.min(3, 1 + Math.log2(1 + (e.weight ?? 1)) * 0.3));
  const anchor = byId.get(`domain:${dom}`) ?? byId.get(`subdomain:${dom}`);
  for (const n of members) {
    if (anchor && ids.has(anchor.id) && n.id !== anchor.id) addW(n.id, anchor.id, 0.6);
    const parent = n.parent ? byId.get(n.parent) : undefined;
    if (parent && ids.has(parent.id) && !isDomain(parent)) addW(n.id, parent.id, 2);
  }
  const big = g.order > 300;
  forceAtlas2.assign(g, {
    iterations: g.order > 400 ? 220 : g.order > 120 ? 320 : 400,
    getEdgeWeight: "weight",
    settings: { linLogMode: false, adjustSizes: false, edgeWeightInfluence: 1, scalingRatio: 4, gravity: 1.2, strongGravityMode: true, barnesHutOptimize: big, barnesHutTheta: 0.7, slowDown: big ? 2 : 1 },
  });
  // even out the density (FA2 leaves tight cores and far outliers): keep every node's angle and
  // distance ORDER around the centre, but put the i-th closest at the radius where a disk of
  // area (i + 0.5) * cell^2 ends, so the cluster is a filled disk with one cell per node
  const pts = members.map((n) => ({ id: n.id, x: g.getNodeAttribute(n.id, "x") as number, y: g.getNodeAttribute(n.id, "y") as number }));
  const cx = pts.reduce((s, p) => s + p.x, 0) / pts.length;
  const cy = pts.reduce((s, p) => s + p.y, 0) / pts.length;
  const hub = byId.get(`domain:${dom}`) ?? byId.get(`subdomain:${dom}`);
  // the domain node takes the centre (EventCatalog: the domain disk sits in the middle of its hull)
  const polar = pts
    .map((p) => ({ id: p.id, a: Math.atan2(p.y - cy, p.x - cx), d: p.id === hub?.id ? -1 : Math.hypot(p.x - cx, p.y - cy) }))
    .sort((p, q) => p.d - q.d || p.id.localeCompare(q.id));
  const spot = new Map(polar.map((p, i) => [p.id, { x: cell * Math.sqrt((i + 0.5) / Math.PI) * Math.cos(p.a), y: cell * Math.sqrt((i + 0.5) / Math.PI) * Math.sin(p.a) }]));
  // labels are wide and short: noverlap runs on a vertically stretched copy, so its circles act as
  // ellipses (full label width side by side, about a third of it between rows)
  const SQUASH = roomy ? 2.4 : 1;
  g.updateEachNodeAttributes((id, a) => ({ ...a, x: spot.get(id)!.x, y: spot.get(id)!.y * SQUASH, size: room(byId.get(id)!) }));
  noverlap.assign(g, { maxIterations: big ? 80 : 240, settings: { margin: big ? 4 : 6, ratio: 1.05, expansion: 1.1, gridSize: 20 } });
  const pos: Positions = {};
  let r = 0;
  for (const n of members) {
    const p = { x: g.getNodeAttribute(n.id, "x") as number, y: (g.getNodeAttribute(n.id, "y") as number) / SQUASH };
    pos[n.id] = p;
    r = Math.max(r, Math.hypot(p.x, p.y) + Math.max(n.size + 12, room(n) * 0.75));
  }
  return { pos, r: r + 8 };
}

export type RadialOptions = { spacing?: number; ringGap?: number; firstSpacing?: number };

/**
 * The focus layout (EventCatalog's "focus" view): the focus at (0, 0), one
 * ring per BFS depth. Ring 1 is grouped by domain then parent (hulls stay
 * contiguous arcs); deeper rings follow the mean angle of their neighbours
 * on the previous ring (fewer crossings). A ring's radius grows with its
 * population so neighbours never touch. Nodes without a depth go on an
 * outer ring; `rest` nodes (the faded context) go outside everything.
 */
export function radialLayout(
  nodes: (LayoutNode & { depth?: number; rest?: boolean; label?: string })[],
  edges: LayoutEdge[],
  focus: string,
  opts: RadialOptions & { restSeed?: Positions } = {},
): { pos: Positions; radii: number[] } {
  const spacing = opts.spacing ?? 46;
  const first = opts.firstSpacing ?? 96;
  const gap = opts.ringGap ?? 120;
  const pos: Positions = { [focus]: { x: 0, y: 0 } };
  const live = nodes.filter((n) => !n.rest && n.id !== focus);
  const maxD = live.reduce((m, n) => Math.max(m, n.depth ?? 0), 0);
  const rings: (typeof live)[] = [];
  for (const n of live) {
    const d = n.depth ?? maxD + 1;
    (rings[d] ??= []).push(n);
  }
  const nb = new Map<string, string[]>();
  for (const e of edges) {
    (nb.get(e.source) ?? nb.set(e.source, []).get(e.source)!).push(e.target);
    (nb.get(e.target) ?? nb.set(e.target, []).get(e.target)!).push(e.source);
  }
  for (const n of nodes) if (n.parent) {
    (nb.get(n.id) ?? nb.set(n.id, []).get(n.id)!).push(n.parent);
    (nb.get(n.parent) ?? nb.set(n.parent, []).get(n.parent)!).push(n.id);
  }
  const angle = new Map<string, number>([[focus, 0]]);
  const radii: number[] = [0];
  let r = 0;
  for (let d = 1; d < rings.length; d++) {
    const ring = rings[d];
    if (!ring?.length) continue;
    if (d === 1) {
      ring.sort((a, b) => (a.domain ?? "").localeCompare(b.domain ?? "") || (a.parent ?? "").localeCompare(b.parent ?? "") || a.type.localeCompare(b.type) || (a.label ?? a.id).localeCompare(b.label ?? b.id));
    } else {
      const bary = new Map<string, number>();
      for (const n of ring) {
        const as = (nb.get(n.id) ?? []).filter((m) => angle.has(m) && m !== focus).map((m) => angle.get(m)!);
        // circular mean of the neighbours' angles
        const sx = as.reduce((s, a) => s + Math.cos(a), 0);
        const sy = as.reduce((s, a) => s + Math.sin(a), 0);
        bary.set(n.id, as.length ? Math.atan2(sy, sx) : hash01(n.id) * 2 * Math.PI);
      }
      const norm = (a: number) => (a + 2 * Math.PI) % (2 * Math.PI);
      ring.sort((a, b) => norm(bary.get(a.id)!) - norm(bary.get(b.id)!) || a.id.localeCompare(b.id));
    }
    const s = d === 1 ? first : spacing;
    const need = (ring.length * s) / (2 * Math.PI);
    r = Math.max(r + (d === 1 ? 0 : gap), d === 1 ? Math.max(170, need) : need);
    radii[d] = r;
    // start angle: ring 1 from the top; deeper rings rotate to sit best under their parents
    let offset = -Math.PI / 2;
    if (d > 1) {
      let bestErr = Infinity;
      for (let k = 0; k < 24; k++) {
        const off = (k / 24) * 2 * Math.PI;
        let err = 0;
        ring.forEach((n, i) => {
          const as = (nb.get(n.id) ?? []).filter((m) => angle.has(m) && m !== focus);
          if (!as.length) return;
          const a = off + (i / ring.length) * 2 * Math.PI;
          for (const m of as) err += 1 - Math.cos(a - angle.get(m)!);
        });
        if (err < bestErr) {
          bestErr = err;
          offset = off;
        }
      }
    }
    ring.forEach((n, i) => {
      const a = offset + (i / ring.length) * 2 * Math.PI;
      angle.set(n.id, a);
      pos[n.id] = { x: r * Math.cos(a), y: r * Math.sin(a) };
    });
  }
  // the faded rest: outside the last ring, in the direction it had on the map
  const rest = nodes.filter((n) => n.rest);
  if (rest.length) {
    const seed = opts.restSeed ?? {};
    const f = seed[focus] ?? { x: 0, y: 0 };
    const outer = r + gap * 1.4;
    const dists = rest.map((n) => (seed[n.id] ? Math.hypot(seed[n.id].x - f.x, seed[n.id].y - f.y) : 0));
    const maxDist = Math.max(1, ...dists);
    const band = Math.max(gap * 2, Math.sqrt(rest.length) * 28);
    rest.forEach((n, i) => {
      const p = seed[n.id];
      const a = p ? Math.atan2(p.y - f.y, p.x - f.x) : hash01(n.id) * 2 * Math.PI;
      const rr = outer + (p ? (dists[i] / maxDist) * band : hash01(`${n.id}#r`) * band);
      pos[n.id] = { x: rr * Math.cos(a), y: rr * Math.sin(a) };
    });
  }
  return { pos, radii };
}

/** Kiali's "rank rings": rank 1 in the middle, then rings of doubling rank buckets. */
export function rankRings(nodes: LayoutNode[]): Positions {
  const sorted = [...nodes].sort((a, b) => (a.rank ?? 1e9) - (b.rank ?? 1e9) || a.id.localeCompare(b.id));
  const pos: Positions = {};
  let i = 0;
  let ring = 0;
  let r = 0;
  while (i < sorted.length) {
    const count = ring === 0 ? 1 : Math.min(sorted.length - i, Math.max(6, Math.round((2 * Math.PI * (r + 90)) / 40)));
    r = ring === 0 ? 0 : Math.max(r + 90, (count * 40) / (2 * Math.PI));
    for (let k = 0; k < count; k++, i++) {
      const a = -Math.PI / 2 + (k / count) * 2 * Math.PI;
      pos[sorted[i].id] = { x: r * Math.cos(a), y: r * Math.sin(a) };
    }
    ring++;
  }
  return pos;
}

/** Dagre left-to-right on a headless Cytoscape (the Topology "Flow" layout). Worker-side. */
export async function dagreLayout(input: { nodes: LayoutNode[]; edges: LayoutEdge[] }): Promise<Positions> {
  const [{ default: cytoscape }, { default: dagre }] = await Promise.all([import("cytoscape"), import("cytoscape-dagre")]);
  cytoscape.use(dagre);
  const ids = new Set(input.nodes.map((n) => n.id));
  const cy = cytoscape({
    headless: true,
    styleEnabled: true,
    elements: [
      ...input.nodes.map((n) => ({ group: "nodes" as const, data: { id: n.id, w: n.size * 2 + 70, h: n.size * 2 + 16 } })),
      ...input.edges.filter((e) => ids.has(e.source) && ids.has(e.target) && e.source !== e.target).map((e, i) => ({ group: "edges" as const, data: { id: `e${i}`, source: e.source, target: e.target } })),
    ],
    style: [{ selector: "node", style: { width: "data(w)", height: "data(h)" } }],
  });
  cy.layout({ name: "dagre", rankDir: "LR", nodeSep: 14, rankSep: 140, edgeSep: 6, fit: false, animate: false } as cytoscape.LayoutOptions).run();
  const pos: Positions = {};
  cy.nodes().forEach((n) => {
    const p = n.position();
    pos[n.id()] = { x: p.x, y: -p.y };
  });
  cy.destroy();
  return pos;
}

/** Runs a layout request (the worker's entry point; also the main-thread fallback). */
export async function runLayout(req: LayoutRequest): Promise<Positions> {
  if (req.kind === "dagre") return dagreLayout(req.input);
  return forceLayout(req.input);
}

/** Packs positions for transfer: [x0, y0, x1, y1, ...] in `order`. */
export function packPositions(pos: Positions, order: string[]): Float32Array {
  const a = new Float32Array(order.length * 2);
  order.forEach((id, i) => {
    a[2 * i] = pos[id]?.x ?? 0;
    a[2 * i + 1] = pos[id]?.y ?? 0;
  });
  return a;
}
export function unpackPositions(a: Float32Array, order: string[]): Positions {
  const pos: Positions = {};
  order.forEach((id, i) => (pos[id] = { x: a[2 * i], y: a[2 * i + 1] }));
  return pos;
}

let worker: Worker | undefined;
let seq = 0;
const pending = new Map<number, { resolve: (p: Float32Array) => void; reject: (e: Error) => void }>();

function getWorker(): Worker | undefined {
  if (typeof Worker === "undefined") return undefined;
  if (!worker) {
    try {
      worker = new Worker(new URL("./layout.worker.ts", import.meta.url), { type: "module" });
      worker.onmessage = (e: MessageEvent<{ id: number; xy?: Float32Array; error?: string }>) => {
        const p = pending.get(e.data.id);
        if (!p) return;
        pending.delete(e.data.id);
        if (e.data.xy) p.resolve(e.data.xy);
        else p.reject(new Error(e.data.error ?? "layout failed"));
      };
      worker.onerror = (e) => {
        for (const p of pending.values()) p.reject(new Error(e.message || "layout worker failed"));
        pending.clear();
        worker = undefined;
      };
    } catch {
      worker = undefined;
    }
  }
  return worker;
}

/** A layout in the worker when possible (one Float32Array comes back), else on the main thread. */
export function layoutAsync(req: LayoutRequest): Promise<Positions> {
  const order = req.input.nodes.map((n) => n.id);
  const w = getWorker();
  if (!w || req.input.nodes.length < 30) return Promise.resolve().then(() => runLayout(req));
  const id = ++seq;
  return new Promise<Float32Array>((resolve, reject) => {
    pending.set(id, { resolve, reject });
    w.postMessage({ id, req });
  })
    .then((xy) => unpackPositions(xy, order))
    .catch(() => runLayout(req));
}
