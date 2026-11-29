// Turns an API Graph into what the canvas draws, at the fleet's real scale
// (1,500+ nodes, 4,500 relationships on the all lens): hub labels by
// importance (no label soup), edges merged per (from, to, kind) so a pair
// that talks over events AND REST keeps two distinct edges (one dashed, one
// solid), arrows in the direction of the call or flow, parallel edges curved
// apart, BFS depth from the focus (the radial rings), and client-side type /
// edge-kind filters (the legend). A node cap is kept as a safety net only:
// the WebGL canvas draws the whole fleet.
import type { Graph, GraphEdge, GraphNode, Provenance } from "../api/types";
import { EDGE_KINDS, type EdgeKind } from "./graphTheme";

export type { EdgeKind } from "./graphTheme";

export const HUB_TYPES: Record<string, string[]> = {
  systems: ["domain", "subdomain", "system"],
  domains: ["domain", "subdomain", "system"],
  services: ["service", "system", "domain"],
  "message-flow": ["service", "channel"],
  teams: ["user", "team", "domain", "system"],
  all: ["domain", "subdomain", "system"],
};

export type ViewNode = {
  id: string;
  label: string;
  type: string;
  parent?: string;
  domainId?: string;
  /** Labelled at every zoom (the best-connected hubs of the lens, the focus). */
  hub: boolean;
  inbound: number;
  outbound: number;
  rank: number;
  findings: number;
  /** BFS distance from the focus (0 = the focus); undefined without a focus. */
  depth?: number;
  /** Part of the faded "rest of the graph" around a focused neighbourhood. */
  rest?: boolean;
  node: GraphNode;
};
export type ViewEdge = {
  id: string;
  /** Drawn direction: the direction of the call or of the flow. */
  from: string;
  to: string;
  kind: EdgeKind;
  types: string[];
  technologies: string[];
  provenance: Provenance[];
  weight: number;
  label?: string;
  /** Curvature that keeps parallel and opposite edges of one pair apart. */
  curvature: number;
  edges: GraphEdge[];
};
export type ViewModel = {
  nodes: ViewNode[];
  edges: ViewEdge[];
  /** Nodes / edges of the API answer (before the cap and the legend filters). */
  total: number;
  totalEdges: number;
  capped: boolean;
  focus?: string;
  /** Per type / kind counts before the legend filters (the legend shows them). */
  typeTotals: [string, number][];
  kindTotals: [EdgeKind, number][];
};

const score = (n: GraphNode) => n.metrics.inbound + n.metrics.outbound;

/** The nodes kept under the cap: focus, its neighbours, hubs, then by degree; plus every kept node's ancestors. */
export function capNodes(g: Graph, max: number, hubs: string[], focus?: string): Set<string> {
  if (g.nodes.length <= max) return new Set(g.nodes.map((n) => n.id));
  const byId = new Map(g.nodes.map((n) => [n.id, n]));
  const keep = new Set<string>();
  const addWithAncestors = (id: string) => {
    for (let cur: string | undefined = id; cur && !keep.has(cur); cur = byId.get(cur)?.parent) keep.add(cur);
  };
  if (focus && byId.has(focus)) {
    addWithAncestors(focus);
    for (const e of g.edges) {
      if (keep.size >= max) break;
      if (e.from === focus) addWithAncestors(e.to);
      else if (e.to === focus) addWithAncestors(e.from);
    }
  }
  const order = [...g.nodes].sort((a, b) => Number(hubs.includes(b.ref.type)) - Number(hubs.includes(a.ref.type)) || score(b) - score(a) || a.id.localeCompare(b.id));
  for (const n of order) {
    if (keep.size >= max) break;
    addWithAncestors(n.id);
  }
  return keep;
}

/**
 * How a relationship communicates (owner rule): asynchronous events are
 * "event" (dashed); REST, MCP and A2A are synchronous (solid); ownership and
 * the rest are "owns" / "other".
 */
export function edgeKind(e: Pick<GraphEdge, "type" | "technology">, fromType?: string, toType?: string): EdgeKind {
  if (e.type === "owns") return "owns";
  if (e.type === "triggers") return "triggers";
  if ((e.type as string) === "runs") return "runs";
  const t = e.technology;
  if (t === "event" || t === "rest" || t === "mcp" || t === "a2a") return t;
  if (e.type === "transports") return "event";
  if ((e.type === "sends" || e.type === "receives") && (fromType === "event" || toType === "event" || fromType === "channel" || toType === "channel")) return "event";
  return "other";
}

/**
 * The drawn direction. Every relationship already points along the call or
 * the flow (caller -> provider, producer -> message -> consumer) except an
 * event dependency ("A consumes events from B"), which points at the
 * producer: it is drawn producer -> consumer, the way the events flow.
 */
export function flowEnds(e: Pick<GraphEdge, "from" | "to" | "type">, kind: EdgeKind): { from: string; to: string; reversed: boolean } {
  if (e.type === "dependsOn" && kind === "event") return { from: e.to, to: e.from, reversed: true };
  return { from: e.from, to: e.to, reversed: false };
}

const KIND_ORDER = new Map(EDGE_KINDS.map((k, i) => [k, i]));

/**
 * Merges the relationships between two nodes into one drawn edge per
 * (direction, kind): a pair with event and REST links keeps two edges.
 * Parallel and opposite edges of a pair get curvatures that keep them apart.
 */
export function bundleEdges(edges: GraphEdge[], keep: Set<string>, typeOf: (id: string) => string | undefined = () => undefined): ViewEdge[] {
  const out = new Map<string, ViewEdge>();
  for (const e of edges) {
    if (!keep.has(e.from) || !keep.has(e.to) || e.from === e.to) continue;
    const kind = edgeKind(e, typeOf(e.from), typeOf(e.to));
    const { from, to } = flowEnds(e, kind);
    const k = `${from}→${to}|${kind}`;
    let v = out.get(k);
    if (!v) {
      v = { id: `v:${k}`, from, to, kind, types: [], technologies: [], provenance: [], weight: 0, curvature: 0, edges: [] };
      out.set(k, v);
    }
    v.edges.push(e);
    v.weight += e.weight;
    if (!v.types.includes(e.type)) v.types.push(e.type);
    if (e.technology && !v.technologies.includes(e.technology)) v.technologies.push(e.technology);
    for (const p of e.provenance) if (!v.provenance.includes(p)) v.provenance.push(p);
    if (e.label && !v.label) v.label = e.label;
  }
  const list = [...out.values()];
  assignCurvatures(list);
  return list;
}

/** Base curvature of a lone edge (a slight bow reads better than a ruler line) and the step between parallels. */
export const CURVE = { base: 0.08, step: 0.17 };

/**
 * Curvature per edge of each node pair. The curve bows to the left of its
 * direction, so A->B and B->A with the same positive curvature already part;
 * edges of one direction fan out by CURVE.step.
 */
export function assignCurvatures(edges: Pick<ViewEdge, "from" | "to" | "kind" | "curvature">[]) {
  const pairs = new Map<string, typeof edges>();
  for (const e of edges) {
    const k = e.from < e.to ? `${e.from}\u0000${e.to}` : `${e.to}\u0000${e.from}`;
    let l = pairs.get(k);
    if (!l) pairs.set(k, (l = []));
    l.push(e);
  }
  for (const l of pairs.values()) {
    const dirs = new Map<string, typeof edges>();
    for (const e of l) {
      let d = dirs.get(e.from);
      if (!d) dirs.set(e.from, (d = []));
      d.push(e);
    }
    const both = dirs.size > 1;
    for (const d of dirs.values()) {
      d.sort((a, b) => (KIND_ORDER.get(a.kind) ?? 9) - (KIND_ORDER.get(b.kind) ?? 9));
      d.forEach((e, i) => {
        // both directions: 1st, 2nd... edge of a direction bows further out on its own side
        // one direction: fan out symmetrically around a slight bow
        e.curvature = both ? CURVE.base + CURVE.step * (i + 0.5) : d.length === 1 ? CURVE.base : CURVE.step * (i - (d.length - 1) / 2) + (i - (d.length - 1) / 2 === 0 ? CURVE.base : 0);
      });
    }
  }
}

/**
 * Breadth-first distance from the focus over the drawn edges (either
 * direction) and the parent links (a domain is one hop from its systems),
 * up to maxDepth (Infinity = all reachable). Unreached nodes are absent.
 */
export function bfsDepth(focus: string, nodes: { id: string; parent?: string }[], edges: { from: string; to: string }[], maxDepth = Infinity): Map<string, number> {
  const adj = new Map<string, string[]>();
  const link = (a: string, b: string) => {
    let l = adj.get(a);
    if (!l) adj.set(a, (l = []));
    l.push(b);
  };
  const ids = new Set(nodes.map((n) => n.id));
  for (const e of edges) {
    if (!ids.has(e.from) || !ids.has(e.to)) continue;
    link(e.from, e.to);
    link(e.to, e.from);
  }
  for (const n of nodes) {
    if (n.parent && ids.has(n.parent)) {
      link(n.id, n.parent);
      link(n.parent, n.id);
    }
  }
  const depth = new Map<string, number>();
  if (!ids.has(focus)) return depth;
  depth.set(focus, 0);
  let frontier = [focus];
  for (let d = 1; frontier.length && d <= maxDepth; d++) {
    const next: string[] = [];
    for (const id of frontier) {
      for (const nb of adj.get(id) ?? []) {
        if (depth.has(nb)) continue;
        depth.set(nb, d);
        next.push(nb);
      }
    }
    frontier = next;
  }
  return depth;
}

/** At most this many hub labels at the overview zoom; the rest appear when zoomed in. */
export const MAX_LABELS = 60;

export type ViewOptions = {
  max: number;
  lens: string;
  focus?: string;
  /** Resource types hidden by the legend (the focus always stays). */
  hiddenTypes?: string[];
  /** Edge kinds hidden by the legend. */
  hiddenKinds?: EdgeKind[];
  /** The unfocused lens graph: its nodes outside the neighbourhood are drawn faded ("rest: faded"). */
  context?: Graph;
  /** Kept for callers of the previous API (compound boxes are gone: domains are hulls). */
  compound?: boolean;
};

export function viewModel(g: Graph, opts: ViewOptions): ViewModel {
  const hubs = HUB_TYPES[opts.lens] ?? HUB_TYPES.systems;
  const hiddenTypes = new Set(opts.hiddenTypes ?? []);
  const hiddenKinds = new Set(opts.hiddenKinds ?? []);
  const typeOfApi = new Map(g.nodes.map((n) => [n.id, n.ref.type]));
  const typeTotals = typeCounts(g.nodes.map((n) => ({ type: n.ref.type })));
  const capKeep = capNodes(g, opts.max, hubs, opts.focus);
  const keep = new Set([...capKeep].filter((id) => id === opts.focus || !hiddenTypes.has(typeOfApi.get(id) ?? "")));
  const labelled = new Set(
    g.nodes
      .filter((n) => keep.has(n.id) && hubs.includes(n.ref.type))
      .sort((a, b) => score(b) - score(a) || a.id.localeCompare(b.id))
      .slice(0, MAX_LABELS)
      .map((n) => n.id),
  );
  const toView = (n: GraphNode, rest?: boolean): ViewNode => ({
    id: n.id,
    label: n.ref.name,
    type: n.ref.type,
    parent: n.parent,
    domainId: n.domainId,
    hub: !rest && (labelled.has(n.id) || n.id === opts.focus || n.ref.type === "domain"),
    inbound: n.metrics.inbound,
    outbound: n.metrics.outbound,
    rank: n.metrics.rank,
    findings: n.findings,
    rest,
    node: n,
  });
  const nodes: ViewNode[] = g.nodes.filter((n) => keep.has(n.id)).map((n) => toView(n));
  const all = bundleEdges(g.edges, keep, (id) => typeOfApi.get(id));
  const kindTotals = kindCounts(all);
  const edges = all.filter((e) => !hiddenKinds.has(e.kind));
  if (opts.focus && keep.has(opts.focus)) {
    const depth = bfsDepth(opts.focus, nodes, edges);
    for (const n of nodes) n.depth = depth.get(n.id);
    // the neighbourhood's first ring is always labelled
    for (const n of nodes) if (n.depth === 1 && nodes.length <= 120) n.hub = true;
  }
  if (opts.focus && opts.context) {
    const inView = new Set(nodes.map((n) => n.id));
    for (const n of opts.context.nodes) if (!inView.has(n.id) && !hiddenTypes.has(n.ref.type)) nodes.push(toView(n, true));
  }
  return { nodes, edges, total: g.nodes.length, totalEdges: g.edges.length, capped: capKeep.size < g.nodes.length, focus: opts.focus, typeTotals, kindTotals };
}

/** The strongest provenance decides the weight of the line: declared bold, catalog normal, derived or pinned only faint. */
export function lineOf(p: Provenance[]): "declared" | "catalog" | "derived" | "pinned" {
  if (p.includes("declared")) return "declared";
  if (p.includes("catalog")) return "catalog";
  if (p.includes("derived")) return "derived";
  return "pinned";
}

const TYPE_ORDER = ["domain", "subdomain", "system", "service", "container", "event", "command", "query", "channel", "flow", "entity", "user", "team", "actor"];

/** Counts per resource type (the legend, like EventCatalog's "Resources" box). */
export function typeCounts(nodes: { type: string }[]): [string, number][] {
  const m = new Map<string, number>();
  for (const n of nodes) m.set(n.type, (m.get(n.type) ?? 0) + 1);
  return [...m.entries()].sort((a, b) => TYPE_ORDER.indexOf(a[0]) - TYPE_ORDER.indexOf(b[0]));
}

/** Counts per edge kind, in the legend's order. */
export function kindCounts(edges: { kind: EdgeKind }[]): [EdgeKind, number][] {
  const m = new Map<EdgeKind, number>();
  for (const e of edges) m.set(e.kind, (m.get(e.kind) ?? 0) + 1);
  return EDGE_KINDS.filter((k) => m.has(k)).map((k) => [k, m.get(k)!]);
}
