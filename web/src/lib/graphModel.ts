// Turns an API Graph into what the canvas draws, keeping it readable at the
// fleet's real scale (1,500+ nodes on the services / message-flow / all
// lenses): a node cap that keeps the focus, its neighbours and the
// best-connected resources; parallel edges between two nodes merged into one;
// hub types labelled at every zoom, the rest only when zoomed in or near the
// selection (EventCatalog's architecture graph does the same).
import type { Graph, GraphEdge, GraphNode, Provenance } from "../api/types";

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
  hub: boolean;
  box: boolean;
  inbound: number;
  outbound: number;
  rank: number;
  findings: number;
  node: GraphNode;
};
export type ViewEdge = {
  id: string;
  from: string;
  to: string;
  types: string[];
  technologies: string[];
  provenance: Provenance[];
  weight: number;
  label?: string;
  edges: GraphEdge[];
};
export type ViewModel = { nodes: ViewNode[]; edges: ViewEdge[]; total: number; totalEdges: number; capped: boolean };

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

/** Merges the edges between the same two nodes (one per direction) into one drawn edge. */
export function bundleEdges(edges: GraphEdge[], keep: Set<string>): ViewEdge[] {
  const out = new Map<string, ViewEdge>();
  for (const e of edges) {
    if (!keep.has(e.from) || !keep.has(e.to)) continue;
    const k = `${e.from}→${e.to}`;
    let v = out.get(k);
    if (!v) {
      v = { id: `v:${k}`, from: e.from, to: e.to, types: [], technologies: [], provenance: [], weight: 0, edges: [] };
      out.set(k, v);
    }
    v.edges.push(e);
    v.weight += e.weight;
    if (!v.types.includes(e.type)) v.types.push(e.type);
    if (e.technology && !v.technologies.includes(e.technology)) v.technologies.push(e.technology);
    for (const p of e.provenance) if (!v.provenance.includes(p)) v.provenance.push(p);
    if (e.label && !v.label) v.label = e.label;
  }
  return [...out.values()];
}

/** At most this many hub labels at the overview zoom; the rest appear when zoomed in. */
export const MAX_LABELS = 60;

export function viewModel(g: Graph, opts: { max: number; lens: string; focus?: string; compound?: boolean }): ViewModel {
  const hubs = HUB_TYPES[opts.lens] ?? HUB_TYPES.systems;
  const keep = capNodes(g, opts.max, hubs, opts.focus);
  const compound = opts.compound ?? true;
  const parents = new Set<string>();
  if (compound) for (const n of g.nodes) if (keep.has(n.id) && n.parent && keep.has(n.parent)) parents.add(n.parent);
  // the best-connected hubs keep a label at every zoom (boxes always do)
  const labelled = new Set(
    g.nodes
      .filter((n) => keep.has(n.id) && hubs.includes(n.ref.type))
      .sort((a, b) => score(b) - score(a) || a.id.localeCompare(b.id))
      .slice(0, MAX_LABELS)
      .map((n) => n.id),
  );
  const nodes: ViewNode[] = g.nodes
    .filter((n) => keep.has(n.id))
    .map((n) => ({
      id: n.id,
      label: n.ref.name,
      type: n.ref.type,
      parent: compound && n.parent && keep.has(n.parent) ? n.parent : undefined,
      domainId: n.domainId,
      hub: labelled.has(n.id) || parents.has(n.id) || n.id === opts.focus,
      box: parents.has(n.id),
      inbound: n.metrics.inbound,
      outbound: n.metrics.outbound,
      rank: n.metrics.rank,
      findings: n.findings,
      node: n,
    }));
  return { nodes, edges: bundleEdges(g.edges, keep), total: g.nodes.length, totalEdges: g.edges.length, capped: keep.size < g.nodes.length };
}

/** The strongest provenance decides the line: declared solid+thick, catalog solid, derived dashed, pinned dotted. */
export function lineOf(p: Provenance[]): "declared" | "catalog" | "derived" | "pinned" {
  if (p.includes("declared")) return "declared";
  if (p.includes("catalog")) return "catalog";
  if (p.includes("derived")) return "derived";
  return "pinned";
}

/** Counts per resource type (the legend, like EventCatalog's "Resources" box). */
export function typeCounts(nodes: { type: string }[]): [string, number][] {
  const m = new Map<string, number>();
  for (const n of nodes) m.set(n.type, (m.get(n.type) ?? 0) + 1);
  const order = ["domain", "subdomain", "system", "service", "event", "command", "query", "channel", "user", "team"];
  return [...m.entries()].sort((a, b) => order.indexOf(a[0]) - order.indexOf(b[0]));
}
