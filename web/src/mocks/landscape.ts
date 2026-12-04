// In-memory implementation of the REST contract for mock mode and tests, over
// the RECORDED answers of the real backend (src/mocks/fixtures.json, written by
// scripts/build-fixtures.mjs). Lists and details are served as recorded; the
// graph lenses, focus/depth, Resources tables, impact and search are
// re-projected from the recorded relationship graph with the backend's own
// algorithms (internal/domain/fleet: graph.go, graph_build.go, resources.go,
// impact.go, diff.go Search). backend.test.ts checks them against the real
// answers recorded next to the data (`probes`).
import type {
  Channel, Container, ContextMap, Domain, Entity, Finding, Flow, Graph, GraphEdge, GraphNode, Impact, Journey, Message, Owner, Provenance, Ref,
  ResourcesRow, ResourcesTable, SearchHit, Service, Snapshot, SnapshotDiff, SnapshotRef, System,
} from "../api/types";

export type Fixtures = {
  snapshots: Snapshot[];
  snapshot: SnapshotRef;
  diff?: SnapshotDiff;
  domains: Domain[];
  systems: System[];
  services: Service[];
  /** the C4 containers (ADR 0009); the graph nests them under their service (`parent`) */
  containers: Container[];
  messages: Message[];
  channels: Channel[];
  flows: Flow[];
  /** journeys (ADR 0012); absent from recordings made before them */
  journeys?: Journey[];
  entities: Entity[];
  owners: Owner[];
  findings: Finding[];
  schemas: Record<string, Record<string, unknown>>;
  /** nodes: [key, name, version, parentKey, domainId, systemId, findings] */
  graph: { nodes: [string, string, string, string, string, string, number][]; edges: [string, string, string, string, string, string, string][] };
  probes?: unknown;
};

export class ProblemError extends Error {
  readonly status: number;
  readonly code: string;
  readonly detail: string;
  constructor(status: number, code: string, detail: string) {
    super(detail);
    this.status = status;
    this.code = code;
    this.detail = detail;
  }
}
const notFound = (what: string, id: string) => new ProblemError(404, `${what}-not-found`, `${what} ${id} is not in the snapshot`);
const bad = (detail: string) => new ProblemError(400, "invalid-parameter", detail);

type Rel = { id: string; type: string; from: Ref; to: Ref; technology?: string; provenance: Provenance[]; label?: string; channel?: string };
export type GraphQuery = { lens?: string; focus?: string; depth?: number; detail?: number; types?: string[]; provenances?: string[]; streams?: string[] };

const MSG = ["event", "command", "query"];
const LENS_LAYERS: Record<string, string[][]> = {
  domains: [["domain", "subdomain"], ["system"], ["service"], MSG],
  systems: [["domain", "subdomain", "system"], ["service"], MSG, ["channel"]],
  services: [["service"], MSG, ["channel"], ["system", "domain", "subdomain"]],
  "message-flow": [["service", ...MSG, "channel"]],
  teams: [["user", "team"], ["domain", "subdomain", "system"], ["service"], MSG],
  all: [["domain", "subdomain", "system", "service", ...MSG, "channel", "user", "team"]],
};
/** Layers per lens: the Detail control offers 1..n and All. */
const DEFAULT_DETAIL: Record<string, number> = { domains: 1, systems: 2, services: 2, "message-flow": 0, teams: 2, all: 0 };
// A type missing here sorts first, like the zero value of the Go map.
const TYPE_ORDER: Record<string, number> = { domain: 0, subdomain: 1, system: 2, service: 3, event: 4, command: 5, query: 6, channel: 7, user: 8, team: 9, container: 10, journey: 12 };
const PROV_ORDER: Provenance[] = ["catalog", "declared", "derived", "pinned"];
const ROW_LABELS: Record<string, [ResourcesRow["relationship"], ResourcesRow["relationship"]]> = {
  sends: ["Produces", "Produces"],
  receives: ["Consumes", "Consumes"],
  transports: ["Transports", "Transports"],
  contains: ["Contains", "Contained in"],
  owns: ["Owns", "Owned by"],
  triggers: ["Triggers", "Triggered by"],
  dependsOn: ["Depends on", "Depended on by"],
  runs: ["Runs", "Run by"],
};

const key = (r: Pick<Ref, "type" | "id">) => `${r.type}:${r.id}`;
const cmp = (a: string, b: string) => (a < b ? -1 : a > b ? 1 : 0);
export function parseTarget(s: string): [string, string] {
  const i = s.indexOf(":");
  return i < 0 ? ["", s] : [s.slice(0, i), s.slice(i + 1)];
}

/** One recorded snapshot, indexed like the backend's fleet.Index. */
export class Landscape {
  readonly refs = new Map<string, Ref>();
  readonly parents = new Map<string, string>();
  readonly findingsOf = new Map<string, number>();
  readonly owning = new Map<string, [string, string]>();
  readonly rels: Rel[] = [];
  readonly out = new Map<string, Rel[]>();
  readonly in = new Map<string, Rel[]>();
  readonly streams = new Map<string, string>();

  readonly fx: Fixtures;

  constructor(fx: Fixtures) {
    this.fx = fx;
    for (const [k, name, version, parent, domainId, systemId, findings] of fx.graph.nodes) {
      const [type, id] = parseTarget(k);
      this.refs.set(k, { type: type as Ref["type"], id, name, ...(version ? { version } : {}) });
      if (parent) this.parents.set(k, parent);
      this.findingsOf.set(k, findings);
      this.owning.set(k, [domainId, systemId]);
    }
    for (const f of fx.flows) this.refs.set(`flow:${f.id}`, { type: "flow", id: f.id, name: f.name });
    for (const e of fx.entities) this.refs.set(`entity:${e.id}`, { type: "entity", id: e.id, name: e.name });
    for (const j of fx.journeys ?? []) this.refs.set(`journey:${j.id}`, { type: "journey", id: j.id, name: j.name });
    for (const m of fx.messages) if (m.stream) this.streams.set(`${m.kind}:${m.id}`, m.stream);
    for (const c of fx.channels) this.streams.set(`channel:${c.id}`, c.stream);
    const via = new Map<string, string>();
    for (const s of fx.services) for (const p of s.receives) if (p.channel) via.set(`${key(p.message)}|service:${s.id}`, key(p.channel));
    for (const [from, to, type, technology, prov, ids, label] of fx.graph.edges) {
      for (const id of ids.split(",")) {
        this.add({ id, type, from: this.refs.get(from)!, to: this.refs.get(to)!, technology: technology || undefined, provenance: prov ? (prov.split(",") as Provenance[]) : [], label: label || undefined, channel: type === "receives" ? via.get(`${from}|${to}`) : undefined });
      }
    }
    // Containment (and a service running its containers, ADR 0009) is the nesting, not an
    // edge, so the recorded graph carries it as `parent`.
    const cprov = new Map((fx.containers ?? []).map((c) => [`container:${c.id}`, c.provenance]));
    for (const [child, parent] of this.parents) {
      const t = child.split(":")[0];
      if (t === "container") {
        this.add({ id: `rsh-runs-${parent}-${child}`, type: "runs", from: this.refs.get(parent)!, to: this.refs.get(child)!, provenance: cprov.get(child) ?? ["derived"] });
        continue;
      }
      if (t !== "system" && t !== "service") continue;
      this.add({ id: `rsh-contains-${parent}-${child}`, type: "contains", from: this.refs.get(parent)!, to: this.refs.get(child)!, provenance: ["catalog"] });
    }
  }

  private add(r: Rel) {
    this.rels.push(r);
    const o = this.out.get(key(r.from)) ?? [];
    o.push(r);
    this.out.set(key(r.from), o);
    const i = this.in.get(key(r.to)) ?? [];
    i.push(r);
    this.in.set(key(r.to), i);
  }

  get ref(): SnapshotRef {
    return this.fx.snapshot;
  }

  resolve(type: string, id: string): Ref | undefined {
    if (type === "message") {
      for (const t of MSG) {
        const r = this.refs.get(`${t}:${id}`);
        if (r) return r;
      }
      return undefined;
    }
    return this.refs.get(`${type}:${id}`) ?? (type === "domain" ? this.refs.get(`subdomain:${id}`) : undefined);
  }

  parent(k: string): string | undefined {
    return this.parents.get(k);
  }

  // ---------- graph (graph.go + graph_build.go) ----------
  private includedTypes(q: Required<Pick<GraphQuery, "lens">> & GraphQuery): Set<string> {
    const layers = LENS_LAYERS[q.lens];
    let n = q.detail ?? 0;
    if (n === 0) n = DEFAULT_DETAIL[q.lens];
    if (n <= 0 || n > layers.length) n = layers.length;
    const out = new Set<string>();
    for (const layer of layers.slice(0, n)) for (const t of layer) if (!q.types?.length || q.types.includes(t)) out.add(t);
    return out;
  }

  private lift(k: string, shown: Set<string>, types?: Set<string>): string | undefined {
    let cur: string | undefined = k;
    for (let i = 0; i < 6 && cur; i++) {
      if (shown.has(cur)) return cur;
      if (types?.has(cur.split(":")[0])) return undefined;
      cur = this.parents.get(cur);
    }
    return undefined;
  }

  private edges(q: GraphQuery & { lens: string }, shown: Set<string>, types: Set<string>): Map<string, GraphEdge> {
    const out = new Map<string, GraphEdge>();
    for (const r of this.rels) {
      if (r.type === "contains" || (r.type === "owns" && q.lens !== "teams" && q.lens !== "all")) continue;
      if (r.type === "transports" && !shown.has(key(r.from))) continue;
      if (q.provenances?.length && !r.provenance.some((p) => q.provenances!.includes(p))) continue;
      let from = key(r.from);
      let to = key(r.to);
      if (q.lens === "message-flow") {
        if (r.type === "transports") [from, to] = [to, from];
        else if (r.type === "receives" && r.channel && shown.has(r.channel)) from = r.channel;
      }
      const f = this.lift(from, shown, types);
      const t = this.lift(to, shown, types);
      if (!f || !t || f === t) continue;
      const k = `${f}|${t}|${r.type}|${r.technology ?? ""}`;
      let e = out.get(k);
      if (!e) {
        e = { id: `edge-${k}`, from: f, to: t, type: r.type as GraphEdge["type"], ...(r.technology ? { technology: r.technology } : {}), provenance: [], weight: 0, relationshipIds: [], ...(r.label ? { label: r.label } : {}) };
        out.set(k, e);
      }
      e.weight++;
      e.relationshipIds.push(r.id);
      for (const p of r.provenance) if (!e.provenance.includes(p)) e.provenance.push(p);
      e.provenance.sort((a, b) => PROV_ORDER.indexOf(a) - PROV_ORDER.indexOf(b));
    }
    return out;
  }

  graph(raw: GraphQuery): Graph {
    const q = { ...raw, lens: raw.lens || "systems" };
    if (!LENS_LAYERS[q.lens]) throw bad("lens must be one of all, domains, systems, services, teams, message-flow");
    const types = this.includedTypes(q);
    let shown = new Set<string>();
    for (const [k, r] of this.refs) {
      if (!types.has(r.type)) continue;
      const s = this.streams.get(k);
      if (s && (r.type === "event" || r.type === "channel") && q.streams?.length && !q.streams.includes(s)) continue;
      shown.add(k);
    }
    const g: Graph = { snapshot: this.ref, lens: q.lens as Graph["lens"], nodes: [], edges: [] };
    if (q.focus) {
      const [t, id] = parseTarget(q.focus);
      const focus = this.resolve(t, id);
      if (!focus) throw new ProblemError(404, "resource-not-found", "the focus resource is not in the snapshot");
      g.focus = focus;
      const crumbs: Ref[] = [];
      for (let p = this.parent(key(focus)); p; p = this.parent(p)) crumbs.unshift(this.refs.get(p)!);
      g.breadcrumb = crumbs;
      shown.add(key(focus));
      shown = this.neighbourhood(key(focus), Math.max(q.depth ?? 1, 1), this.edges(q, shown, types), shown);
    }
    const edges = this.edges(q, shown, types);
    for (const k of shown) {
      const ref = this.refs.get(k)!;
      const p = this.parent(k);
      const lifted = p ? this.lift(p, shown) : undefined;
      const [domainId, systemId] = this.owning.get(k) ?? ["", ""];
      g.nodes.push({ id: k, ref, ...(lifted ? { parent: lifted } : {}), ...(domainId ? { domainId } : {}), ...(systemId ? { systemId } : {}), metrics: { inbound: 0, outbound: 0, rank: 0 }, findings: this.findingsOf.get(k) ?? 0 });
    }
    g.edges = [...edges.values()].sort((a, b) => cmp(a.id, b.id));
    rank(g.nodes, g.edges);
    return g;
  }

  private neighbourhood(focus: string, depth: number, edges: Map<string, GraphEdge>, shown: Set<string>): Set<string> {
    const adj = new Map<string, string[]>();
    for (const e of edges.values()) {
      adj.set(e.from, [...(adj.get(e.from) ?? []), e.to]);
      adj.set(e.to, [...(adj.get(e.to) ?? []), e.from]);
    }
    const keep = new Set([focus]);
    let frontier = [focus];
    for (let d = 0; d < depth; d++) {
      const next: string[] = [];
      for (const n of frontier) for (const m of adj.get(n) ?? []) if (!keep.has(m)) {
        keep.add(m);
        next.push(m);
      }
      frontier = next;
    }
    for (const k of [...keep]) for (let p = this.parent(k); p; p = this.parent(p)) if (shown.has(p)) keep.add(p);
    return keep;
  }

  // ---------- Resources table (resources.go) ----------
  resources(type: string, id: string): ResourcesTable {
    const r = this.resolve(type, id);
    if (!r) throw notFound(type, id);
    const k = key(r);
    let rows: ResourcesRow[] = [];
    for (const rel of this.out.get(k) ?? []) rows.push({ resource: rel.to, relationship: ROW_LABELS[rel.type][0], direction: "outbound", provenance: rel.provenance, relationshipId: rel.id });
    for (const rel of this.in.get(k) ?? []) rows.push({ resource: rel.from, relationship: ROW_LABELS[rel.type][1], direction: "inbound", provenance: rel.provenance, relationshipId: rel.id });
    rows = mergeProduceConsume(rows);
    for (const f of this.fx.flows) {
      const prov: Provenance[] = [f.source === "catalog" ? "catalog" : "declared"];
      if (r.type === "flow" && r.id === f.id) {
        for (const res of f.resources) rows.push({ resource: res, relationship: "Appears in", direction: "outbound", provenance: prov, relationshipId: f.id });
        continue;
      }
      if (f.resources.some((x) => key(x) === k)) rows.push({ resource: { type: "flow", id: f.id, name: f.name }, relationship: "Appears in", direction: "inbound", provenance: prov, relationshipId: f.id });
    }
    // journeys (resources.go): `Includes` journey -> flow, `Part of journey` flow <- journey, provenance config
    for (const j of this.fx.journeys ?? []) {
      for (const st of j.stages) {
        const rid = `${j.id}/${st.id}`;
        for (const f of st.flows) {
          if (r.type === "journey" && r.id === j.id) rows.push({ resource: f, relationship: "Includes", direction: "outbound", provenance: ["config"], relationshipId: rid });
          else if (r.type === "flow" && r.id === f.id) rows.push({ resource: { type: "journey", id: j.id, name: j.name }, relationship: "Part of journey", direction: "inbound", provenance: ["config"], relationshipId: rid });
        }
      }
    }
    rows.sort((a, b) => cmp(a.relationship, b.relationship) || cmp(key(a.resource), key(b.resource)) || cmp(a.relationshipId, b.relationshipId));
    return { snapshot: this.ref, resource: r, items: rows };
  }

  // ---------- impact (impact.go) ----------
  private systemOf(k: string): string {
    return this.owning.get(k)?.[1] ?? "";
  }

  private dependents(target: string): { system: string; rel: Rel }[] {
    const t = target.split(":")[0];
    const pick = (rels: Rel[] | undefined, type: string, sys: (r: Rel) => string) => (rels ?? []).filter((r) => r.type === type).map((r) => ({ system: sys(r), rel: r }));
    switch (t) {
      case "system":
        return pick(this.in.get(target), "dependsOn", (r) => r.from.id);
      case "event":
        return pick(this.out.get(target), "receives", (r) => this.systemOf(key(r.to)));
      case "command":
      case "query":
        return pick(this.in.get(target), "sends", (r) => this.systemOf(key(r.from)));
      case "channel":
        return (this.out.get(target) ?? []).filter((r) => r.type === "transports").flatMap((r) => this.dependents(key(r.to)));
      case "service":
        return [
          ...(this.out.get(target) ?? []).filter((r) => r.type === "sends" && r.to.type === "event").flatMap((r) => this.dependents(key(r.to))),
          ...(this.in.get(target) ?? []).filter((r) => r.type === "receives" && r.from.type !== "event").flatMap((r) => this.dependents(key(r.from))),
        ];
      default:
        return [];
    }
  }

  impact(targetRaw: string, depthRaw?: number): Impact {
    const [t, id] = parseTarget(targetRaw);
    if (!["system", "service", "event", "command", "query", "channel", "message"].includes(t)) throw bad("target must be system:<id>, service:<id>, event:<type>, command:<id>, query:<id> or channel:<id>");
    const target = this.resolve(t, id);
    if (!target) throw new ProblemError(404, "resource-not-found", "the target is not in the snapshot");
    const depth = depthRaw && depthRaw >= 1 ? depthRaw : 3;
    const own = this.systemOf(key(target));
    const found = new Map<string, Impact["affected"][number]>();
    const rels = new Map<string, Rel>();
    const record = (h: { system: string; rel: Rel }, from?: Impact["affected"][number]) => {
      if (!h.system || h.system === own) return false;
      const dist = from ? from.distance + 1 : 1;
      const path = from ? [...from.path] : [target];
      let a = found.get(h.system);
      const seen = !!a;
      if (!a) {
        const sys = this.refs.get(`system:${h.system}`)!;
        a = { resource: sys, distance: dist, path: [...path, sys], technologies: [], relationshipIds: [] };
        found.set(h.system, a);
      }
      if (a.distance === dist) {
        if (!a.relationshipIds.includes(h.rel.id)) a.relationshipIds.push(h.rel.id);
        const tech = h.rel.technology ?? "";
        if (!a.technologies.includes(tech)) a.technologies.push(tech);
        rels.set(h.rel.id, h.rel);
      }
      return !seen;
    };
    let frontier: Impact["affected"] = [];
    for (const h of this.dependents(key(target))) if (record(h)) frontier.push(found.get(h.system)!);
    for (let d = 2; d <= depth; d++) {
      const next: Impact["affected"] = [];
      for (const a of frontier) for (const h of this.dependents(key(a.resource))) if (record(h, a)) next.push(found.get(h.system)!);
      frontier = next;
    }
    const affected = [...found.values()].map((a) => ({ ...a, technologies: a.technologies.sort(), relationshipIds: a.relationshipIds.sort() }));
    affected.sort((a, b) => a.distance - b.distance || cmp(a.resource.id, b.resource.id));
    const relationships = [...rels.values()]
      .map((r) => ({ id: r.id, type: r.type as GraphEdge["type"], from: r.from, to: r.to, ...(r.technology ? { technology: r.technology as "rest" } : {}), ...(r.label ? { label: r.label } : {}), provenance: r.provenance, evidence: [] }))
      .sort((a, b) => cmp(a.id, b.id));
    return { snapshot: this.ref, target, affected, relationships };
  }

  // ---------- search (diff.go) ----------
  search(raw: string): SearchHit[] {
    const q = raw.trim().toLowerCase();
    const hits: { hit: SearchHit; score: number }[] = [];
    for (const [k, r] of this.refs) {
      if (r.type === "actor" || r.type === "entity") continue;
      const id = r.id.toLowerCase();
      const name = r.name.toLowerCase();
      if (!id.includes(q) && !name.includes(q)) continue;
      const score = id === q || name === q ? 0 : id.startsWith(q) || name.startsWith(q) ? 1 : 2;
      const [domainId, systemId] = this.owning.get(k) ?? ["", ""];
      hits.push({ hit: { type: r.type, id: r.id, label: r.name, domainId, ...(systemId ? { systemId } : {}) }, score });
    }
    hits.sort((a, b) => a.score - b.score || (TYPE_ORDER[a.hit.type] ?? 0) - (TYPE_ORDER[b.hit.type] ?? 0) || cmp(a.hit.id, b.hit.id));
    return hits.map((h) => h.hit);
  }

  contextMap(id: string): ContextMap {
    const s = this.fx.systems.find((x) => x.id === id);
    if (!s) throw notFound("system", id);
    return { snapshot: this.ref, system: { type: "system", id: s.id, name: s.name }, actors: s.actors, upstream: s.dependsOn, downstream: s.dependedOnBy };
  }
}

function rank(nodes: GraphNode[], edges: GraphEdge[]) {
  const inb = new Map<string, number>();
  const outb = new Map<string, number>();
  for (const e of edges) {
    outb.set(e.from, (outb.get(e.from) ?? 0) + 1);
    inb.set(e.to, (inb.get(e.to) ?? 0) + 1);
  }
  for (const n of nodes) n.metrics = { inbound: inb.get(n.id) ?? 0, outbound: outb.get(n.id) ?? 0, rank: 0 };
  nodes.sort((a, b) => (TYPE_ORDER[a.ref.type] ?? 0) - (TYPE_ORDER[b.ref.type] ?? 0) || b.metrics.inbound - a.metrics.inbound || cmp(a.id, b.id));
  const per = new Map<string, number>();
  for (const n of nodes) {
    per.set(n.ref.type, (per.get(n.ref.type) ?? 0) + 1);
    n.metrics.rank = per.get(n.ref.type)!;
  }
}

function mergeProduceConsume(rows: ResourcesRow[]): ResourcesRow[] {
  const produces = new Map<string, ResourcesRow>();
  for (const r of rows) if (r.relationship === "Produces") produces.set(key(r.resource) + r.direction, r);
  const out: ResourcesRow[] = [];
  for (const r of rows) {
    const p = produces.get(key(r.resource) + r.direction);
    if (p && r.relationship === "Consumes") {
      p.relationship = "Produces & consumes";
      p.provenance = [...new Set([...p.provenance, ...r.provenance])];
      continue;
    }
    out.push(r);
  }
  return out;
}
