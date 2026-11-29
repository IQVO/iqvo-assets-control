// The services lens's container level (ADR 0009, Kiali's workloads under an app): a service node
// expands into its C4 containers, each a node nested under the service (parent = the service, so
// the layout keeps it beside it and the hull of its domain takes it in) and joined to it by one
// `runs` edge. Containers have no edges between themselves; how they communicate stays on the
// service's interface edges. Pure: it adds nodes and edges to a graph answer, so the server's
// graph and the containers list (GET /v1/containers) stay the only sources.
import { provs, type Container } from "../api/containers";
import type { Graph, GraphEdge, GraphNode, Ref } from "../api/types";

/** A container node carries its kind so the canvas colours and pictograms it per kind. */
export type ContainerNode = GraphNode & { containerKind?: string };

export const ALL = "all";

/** The service ids of `expand` that are drawn (`all` = every service of the graph). */
export function expandedServices(g: Graph, expand: string[]): Set<string> {
  const services = g.nodes.filter((n) => n.ref.type === "service").map((n) => n.ref.id);
  return new Set(expand.includes(ALL) ? services : services.filter((id) => expand.includes(id)));
}

export function withContainers(g: Graph, containers: Container[] | undefined, expand: string[]): Graph {
  if (!expand.length || !containers?.length) return g;
  // a server that already nests containers in the graph answer wins
  if (g.nodes.some((n) => (n.ref.type as string) === "container")) return g;
  const open = expandedServices(g, expand);
  if (!open.size) return g;
  const svc = new Map(g.nodes.filter((n) => n.ref.type === "service").map((n) => [n.ref.id, n]));
  const nodes: GraphNode[] = [];
  const edges: GraphEdge[] = [];
  const per = new Map<string, number>();
  for (const c of containers) {
    const sid = c.service?.id;
    if (!sid || !open.has(sid)) continue;
    const parent = svc.get(sid)!;
    const id = `container:${c.id}`;
    per.set(sid, (per.get(sid) ?? 0) + 1);
    const node: ContainerNode = {
      id,
      ref: { type: "container" as Ref["type"], id: c.id, name: c.name },
      parent: parent.id,
      ...(parent.domainId ? { domainId: parent.domainId } : {}),
      ...(parent.systemId ? { systemId: parent.systemId } : {}),
      metrics: { inbound: 1, outbound: 0, rank: per.get(sid)! },
      findings: 0,
      containerKind: c.kind,
    };
    nodes.push(node);
    edges.push({ id: `runs:${parent.id}->${id}`, from: parent.id, to: id, type: "runs" as GraphEdge["type"], provenance: provs(c.provenance), weight: 1, relationshipIds: [] });
  }
  if (!nodes.length) return g;
  return { ...g, nodes: [...g.nodes, ...nodes], edges: [...g.edges, ...edges] };
}
