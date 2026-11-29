// Graph layout, run OFF the main thread: a Web Worker builds a headless
// Cytoscape, runs fcose (or dagre / concentric) and posts the positions back,
// so a 600-node layout never freezes the page. Falls back to the main thread
// when workers are unavailable (tests) or the worker fails.
import cytoscape, { type ElementDefinition, type LayoutOptions } from "cytoscape";
import dagre from "cytoscape-dagre";
import fcose from "cytoscape-fcose";

export type LayoutName = "fcose" | "dagre" | "concentric";
export type LayoutInput = { nodes: { id: string; parent?: string; w: number; h: number; weight: number; minW?: number }[]; edges: { id: string; source: string; target: string }[]; name: LayoutName; compact: boolean };
export type Positions = Record<string, { x: number; y: number }>;

let registered = false;
function register() {
  if (registered) return;
  cytoscape.use(fcose);
  cytoscape.use(dagre);
  registered = true;
}

export function layoutOptions(name: LayoutName, n: number, compact: boolean): LayoutOptions {
  switch (name) {
    case "dagre":
      return { name: "dagre", rankDir: "LR", nodeSep: 18, rankSep: compact ? 70 : 120, edgeSep: 8, fit: false, animate: false } as LayoutOptions;
    case "concentric":
      return {
        name: "concentric",
        concentric: (node: cytoscape.NodeSingular) => node.data("weight") as number,
        levelWidth: () => 2,
        minNodeSpacing: 18,
        fit: false,
        animate: false,
      } as LayoutOptions;
    default:
      return {
        name: "fcose",
        quality: n > 250 ? "default" : "proof",
        randomize: true,
        animate: false,
        fit: false,
        nodeDimensionsIncludeLabels: false,
        packComponents: true,
        nodeRepulsion: () => (compact ? 6000 : n < 150 ? 16000 : 9000),
        idealEdgeLength: () => (compact ? 80 : n < 150 ? 150 : 110),
        edgeElasticity: () => 0.3,
        nestingFactor: 0.15,
        gravity: 0.3,
        gravityCompound: 1.2,
        gravityRangeCompound: 1.5,
        numIter: n > 600 ? 1200 : 2500,
        tile: true,
        tilingPaddingVertical: 20,
        tilingPaddingHorizontal: 20,
      } as LayoutOptions;
  }
}

/** Runs a layout on a headless Cytoscape and returns the leaf positions. */
export function computePositions(input: LayoutInput): Positions {
  register();
  const els: ElementDefinition[] = [
    ...input.nodes.map((n) => ({ group: "nodes" as const, data: { id: n.id, parent: n.parent, w: n.w, h: n.h, weight: n.weight } })),
    ...input.edges.map((e) => ({ group: "edges" as const, data: { id: e.id, source: e.source, target: e.target } })),
  ];
  const cy = cytoscape({ headless: true, styleEnabled: true, elements: els, style: [{ selector: "node", style: { width: "data(w)", height: "data(h)", padding: "18px" } }] });
  cy.layout(layoutOptions(input.name, input.nodes.length, input.compact)).run();
  const pos: Positions = {};
  cy.nodes().forEach((n) => {
    if (n.isParent()) return;
    const p = n.position();
    pos[n.id()] = { x: p.x, y: p.y };
  });
  cy.destroy();
  return pos;
}

/**
 * The "map" layout of the grouping lenses (systems, domains, teams): every box
 * (domain > system > service) shelf-packs its children in rows, sized by their
 * labels, so nothing overlaps and labels stay legible at fit-to-screen zoom.
 * Deterministic and instantaneous (no force simulation): the same view always
 * draws the same map. Children are ordered by degree, then name.
 */
export function packLayout(nodes: LayoutInput["nodes"], opts: { pad?: number; gap?: number; aspect?: number } = {}): Positions {
  // try a few box shapes and keep the one that fills a canvas of this aspect best
  const target = opts.aspect ?? 1.7;
  let best: { pos: Positions; score: number } | undefined;
  for (const inner of [0.9, 1.3, 1.8, 2.6]) {
    for (const outer of [target * 0.8, target, target * 1.25]) {
      const { pos, w, h } = packOnce(nodes, { pad: opts.pad, gap: opts.gap, inner, outer });
      const score = Math.min(target / w, 1 / h);
      if (!best || score > best.score) best = { pos, score };
    }
  }
  return best!.pos;
}

function packOnce(nodes: LayoutInput["nodes"], opts: { pad?: number; gap?: number; inner: number; outer: number }): { pos: Positions; w: number; h: number } {
  const pad = opts.pad ?? 16;
  const gap = opts.gap ?? 30;
  const kids = new Map<string, LayoutInput["nodes"]>();
  const ids = new Set(nodes.map((n) => n.id));
  for (const n of nodes) {
    const p = n.parent && ids.has(n.parent) ? n.parent : "";
    kids.set(p, [...(kids.get(p) ?? []), n]);
  }
  type Box = { w: number; h: number; place: (x: number, y: number) => void };
  const pos: Positions = {};
  const box = (id: string, self?: LayoutInput["nodes"][number]): Box => {
    const children = kids.get(id);
    if (!children?.length) {
      const w = self?.w ?? 30;
      const h = self?.h ?? 30;
      return { w, h, place: (x, y) => (pos[self!.id] = { x: x + w / 2, y: y + h / 2 }) };
    }
    const boxes = children
      .slice()
      .sort((a, b) => Number(kids.has(b.id)) - Number(kids.has(a.id)) || b.weight - a.weight || a.id.localeCompare(b.id))
      .map((c) => box(c.id, c));
    const inner = id === "" ? 0 : pad;
    const g = id === "" ? gap * 1.6 : children.some((c) => kids.has(c.id)) ? gap : 14;
    const area = boxes.reduce((s, b) => s + (b.w + g) * (b.h + g), 0);
    const rowW = Math.max(Math.sqrt(area * (id === "" ? opts.outer : opts.inner)), ...boxes.map((b) => b.w));
    const rows: { items: Box[]; w: number; h: number }[] = [];
    let row = { items: [] as Box[], w: 0, h: 0 };
    for (const b of boxes.sort((a, c) => c.h - a.h)) {
      if (row.items.length && row.w + g + b.w > rowW) {
        rows.push(row);
        row = { items: [], w: 0, h: 0 };
      }
      row.w += (row.items.length ? g : 0) + b.w;
      row.h = Math.max(row.h, b.h);
      row.items.push(b);
    }
    rows.push(row);
    const w = Math.max(Math.max(...rows.map((r) => r.w)) + 2 * inner, self?.minW ?? 0);
    const h = rows.reduce((s, r) => s + r.h, 0) + g * (rows.length - 1) + 2 * inner;
    return {
      w,
      h,
      place: (x, y) => {
        let cy = y + inner;
        for (const r of rows) {
          let cx = x + inner + (w - 2 * inner - r.w) / 2;
          for (const b of r.items) {
            b.place(cx, cy + (r.h - b.h) / 2);
            cx += b.w + g;
          }
          cy += r.h + g;
        }
      },
    };
  };
  const root = box("");
  root.place(0, 0);
  return { pos, w: root.w, h: root.h };
}

let worker: Worker | undefined;
let seq = 0;
const pending = new Map<number, { resolve: (p: Positions) => void; reject: (e: Error) => void }>();

function getWorker(): Worker | undefined {
  if (typeof Worker === "undefined") return undefined;
  if (!worker) {
    try {
      worker = new Worker(new URL("./layout.worker.ts", import.meta.url), { type: "module" });
      worker.onmessage = (e: MessageEvent<{ id: number; pos?: Positions; error?: string }>) => {
        const p = pending.get(e.data.id);
        if (!p) return;
        pending.delete(e.data.id);
        if (e.data.pos) p.resolve(e.data.pos);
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

/** Positions for a layout input: in the worker when possible, else on the main thread. */
export function layoutAsync(input: LayoutInput): Promise<Positions> {
  const w = getWorker();
  if (!w || input.nodes.length < 40) return Promise.resolve().then(() => computePositions(input));
  const id = ++seq;
  return new Promise<Positions>((resolve, reject) => {
    pending.set(id, { resolve, reject });
    w.postMessage({ id, input });
  }).catch(() => computePositions(input));
}
