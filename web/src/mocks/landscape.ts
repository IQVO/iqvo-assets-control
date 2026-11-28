// Dev/test-only in-memory implementation of the section-5 REST contract over
// the generated fixtures. It mirrors the backend's documented semantics
// (graph projection, ranking, focus/depth, impact) closely enough to design
// and test the UI; the Go service is the source of truth.
import type {
  ApplicationDetail,
  ApplicationSummary,
  Asset,
  Domain,
  DomainDetail,
  EventDetail,
  EventSummary,
  Finding,
  Graph,
  GraphEdge,
  GraphNode,
  Impact,
  Problem,
  Provenance,
  Relation,
  SearchItem,
  Snapshot,
  SnapshotDiff,
  SnapshotRef,
  Source,
  Technology,
} from "../api/types";

export type FixtureApp = Omit<ApplicationSummary, "assetKinds" | "counts" | "standard"> & {
  standard?: ApplicationSummary["standard"];
  description?: string;
  owners: string[];
  publishes: string[];
  assets: Asset[];
};
export type FixtureEvent = Omit<EventDetail, "subscriptions">;
export type SnapshotMeta = Omit<Snapshot, "sources" | "completedAt" | "stats"> & {
  completedAt?: string;
  exclude?: { apps?: string[]; bundles?: string[]; relations?: string[] };
};
export type Fixtures = {
  sources: Source[];
  snapshots: SnapshotMeta[];
  domains: Omit<Domain, "applicationCount" | "eventTypeCount">[];
  applications: FixtureApp[];
  events: FixtureEvent[];
  relations: Relation[];
  findings: Finding[];
};

export class ProblemError extends Error {
  readonly problem: Problem;
  constructor(status: number, title: string, detail?: string) {
    super(title);
    this.problem = { type: "about:blank", title, status, detail };
  }
}

export type Landscape = {
  ref: SnapshotRef;
  meta: SnapshotMeta;
  domains: Omit<Domain, "applicationCount" | "eventTypeCount">[];
  apps: Map<string, FixtureApp & { standard: ApplicationSummary["standard"] }>;
  events: Map<string, FixtureEvent>;
  relations: Relation[];
  findings: Finding[];
};

const byId = <T extends { id: string }>(xs: T[]) => new Map(xs.map((x) => [x.id, x]));

export class MockBackend {
  private fx: Fixtures;
  private snapshots: SnapshotMeta[];
  private cache = new Map<string, Landscape>();
  private seq = 8;

  constructor(fx: Fixtures) {
    this.fx = fx;
    this.snapshots = fx.snapshots.map((s) => ({ ...s }));
  }

  // --- snapshots ---------------------------------------------------------------
  private completed() {
    return this.snapshots.filter((s) => s.status === "completed");
  }

  landscape(param?: string | null): Landscape {
    const completed = this.completed();
    if (!completed.length) throw new ProblemError(404, "No snapshot yet", "No completed snapshot exists. Request an import with POST /v1/snapshots.");
    const meta = !param || param === "latest" ? completed[0] : this.snapshots.find((s) => s.id === param);
    if (!meta) throw new ProblemError(404, "Snapshot not found", `No snapshot with id ${param}.`);
    if (meta.status !== "completed") throw new ProblemError(409, "Snapshot not completed", `Snapshot ${meta.id} is ${meta.status}.`);
    const hit = this.cache.get(meta.id);
    if (hit) return hit;
    const ex = meta.exclude ?? {};
    const xa = new Set(ex.apps ?? []);
    const xb = new Set(ex.bundles ?? []);
    const xr = new Set(ex.relations ?? []);
    const apps = new Map(
      this.fx.applications
        .filter((a) => !xa.has(a.id))
        .map((a) => [a.id, { ...a, standard: xb.has(a.id) ? { level: "catalog" as const } : (a.standard ?? { level: "catalog" as const }) }]),
    );
    const events = new Map(
      this.fx.events
        .filter((e) => apps.has(e.producerId))
        .map((e) => [e.type, { ...e, consumerIds: e.consumerIds.filter((c) => apps.has(c)) }]),
    );
    const relations = this.fx.relations.filter((r) => !xr.has(r.id) && apps.has(r.from) && apps.has(r.to));
    const findings = this.fx.findings.filter((f) => !f.applicationId || apps.has(f.applicationId));
    for (const b of xb) {
      if (apps.has(b) && !findings.some((f) => f.code === "MISSING_BUNDLE" && f.subjectId === b)) {
        findings.push({ id: `MISSING_BUNDLE:${b}`, code: "MISSING_BUNDLE", severity: "info", subjectType: "application", subjectId: b, applicationId: b, message: `${b} has no system/<version>/ bundle on develop; described by the ecosystem catalog only.`, evidence: [{ repository: `IQVO/${b}`, path: "system/", note: "absent" }] });
      }
    }
    const sources = this.fx.sources.filter((s) => {
      const repo = s.repository.replace(/^IQVO\//, "");
      if (s.kind === "system-bundle" && xb.has(repo)) return false;
      if (s.kind === "pushed-bundle" && !relations.some((r) => r.from === repo)) return false;
      return !xa.has(repo);
    });
    const land: Landscape = {
      ref: { id: meta.id, completedAt: meta.completedAt ?? meta.requestedAt, sources },
      meta,
      domains: this.fx.domains,
      apps,
      events,
      relations,
      findings,
    };
    this.cache.set(meta.id, land);
    return land;
  }

  listSnapshots(): { snapshot?: SnapshotRef; items: Snapshot[] } {
    const items = this.snapshots.map((s) => this.snapshot(s.id));
    const latest = this.completed()[0];
    return { snapshot: latest ? this.landscape(latest.id).ref : undefined, items };
  }

  snapshot(id: string): Snapshot {
    const meta = this.snapshots.find((s) => s.id === id);
    if (!meta) throw new ProblemError(404, "Snapshot not found", `No snapshot with id ${id}.`);
    const { exclude: _x, ...rest } = meta;
    void _x;
    if (meta.status !== "completed") return { ...rest, completedAt: meta.completedAt ?? "", sources: [] } as Snapshot;
    const l = this.landscape(id);
    const assets = [...l.apps.values()].reduce((n, a) => n + a.assets.length, 0);
    const operations = [...l.apps.values()].reduce((n, a) => n + a.assets.reduce((m, x) => m + x.operations.length, 0), 0);
    return {
      ...rest,
      completedAt: meta.completedAt ?? "",
      sources: l.ref.sources,
      stats: { domains: l.domains.length, applications: l.apps.size, assets, operations, eventTypes: l.events.size, relations: l.relations.length, findings: l.findings.length },
    };
  }

  requestImport(now = new Date()): Snapshot {
    const id = `snap-${String(this.seq++).padStart(4, "0")}`;
    const meta: SnapshotMeta = { id, status: "pending", requestedAt: now.toISOString().replace(/\.\d{3}Z$/, "Z") };
    this.snapshots.unshift(meta);
    return { ...meta, completedAt: "", sources: [] } as Snapshot;
  }

  diff(id: string, against: string): SnapshotDiff {
    const to = this.landscape(id);
    let fromId = against;
    if (against === "previous") {
      const c = this.completed();
      const i = c.findIndex((s) => s.id === id);
      if (i < 0 || i + 1 >= c.length) throw new ProblemError(404, "No previous snapshot", `Snapshot ${id} is the oldest completed snapshot.`);
      fromId = c[i + 1].id;
    }
    const from = this.landscape(fromId);
    const keys = <T>(m: Map<string, T>) => new Set(m.keys());
    const minus = <T>(a: Set<T>, b: Set<T>) => [...a].filter((x) => !b.has(x)).sort();
    const fa = keys(from.apps);
    const ta = keys(to.apps);
    const sig = (l: Landscape, id: string) => {
      const a = l.apps.get(id)!;
      const rel = l.relations.filter((r) => r.from === id || r.to === id).map((r) => r.id).sort().join(",");
      return `${a.standard.level}|${a.standard.bundleVersion ?? ""}|${a.assets.length}|${rel}`;
    };
    const changed = [...ta].filter((x) => fa.has(x) && sig(from, x) !== sig(to, x)).sort();
    const fr = byId(from.relations);
    const tr = byId(to.relations);
    const ff = byId(from.findings);
    const tf = byId(to.findings);
    return {
      from: from.ref,
      to: to.ref,
      applications: { added: minus(ta, fa), removed: minus(fa, ta), changed },
      eventTypes: { added: minus(keys(to.events), keys(from.events)), removed: minus(keys(from.events), keys(to.events)) },
      relations: { added: to.relations.filter((r) => !fr.has(r.id)), removed: from.relations.filter((r) => !tr.has(r.id)) },
      findings: { opened: to.findings.filter((f) => !ff.has(f.id)), resolved: from.findings.filter((f) => !tf.has(f.id)) },
    };
  }

  // --- reads -----------------------------------------------------------------
  domains(l: Landscape): Domain[] {
    return l.domains.map((d) => ({
      ...d,
      applicationCount: [...l.apps.values()].filter((a) => a.domainId === d.id).length,
      eventTypeCount: [...l.events.values()].filter((e) => e.domainId === d.id).length,
    }));
  }

  domain(l: Landscape, id: string): DomainDetail {
    const d = this.domains(l).find((x) => x.id === id);
    if (!d) throw new ProblemError(404, "Domain not found", `No domain ${id} in snapshot ${l.ref.id}.`);
    const inDomain = (appId: string) => l.apps.get(appId)?.domainId === id;
    const applications = this.applications(l, { domain: id });
    return {
      ...d,
      applications,
      inbound: l.relations.filter((r) => inDomain(r.to) && !inDomain(r.from)).length,
      outbound: l.relations.filter((r) => inDomain(r.from) && !inDomain(r.to)).length,
    };
  }

  summary(l: Landscape, a: FixtureApp & { standard: ApplicationSummary["standard"] }): ApplicationSummary {
    const { description: _d, owners: _o, publishes: _p, assets, ...rest } = a;
    void _d;
    void _o;
    void _p;
    const events = [...l.events.values()];
    return {
      ...rest,
      assetKinds: assets.map((x) => x.kind),
      counts: {
        publishes: events.filter((e) => e.producerId === a.id).length,
        consumes: events.filter((e) => e.consumerIds.includes(a.id)).length,
        inbound: l.relations.filter((r) => r.to === a.id).length,
        outbound: l.relations.filter((r) => r.from === a.id).length,
        findings: l.findings.filter((f) => f.applicationId === a.id).length,
      },
    };
  }

  applications(l: Landscape, q: { domain?: string | null; kind?: string | null; q?: string | null } = {}): ApplicationSummary[] {
    const text = q.q?.toLowerCase().trim();
    return [...l.apps.values()]
      .filter((a) => (!q.domain || a.domainId === q.domain) && (!q.kind || a.kind === q.kind))
      .filter((a) => !text || a.id.includes(text) || a.name.toLowerCase().includes(text) || (a.purpose ?? "").toLowerCase().includes(text))
      .map((a) => this.summary(l, a))
      .sort((a, b) => a.id.localeCompare(b.id));
  }

  application(l: Landscape, id: string): ApplicationDetail {
    const a = l.apps.get(id);
    if (!a) throw new ProblemError(404, "Application not found", `No application ${id} in snapshot ${l.ref.id}.`);
    const events = [...l.events.values()];
    return {
      ...this.summary(l, a),
      description: a.description,
      owners: a.owners,
      publishes: a.publishes,
      assets: a.assets,
      outbound: l.relations.filter((r) => r.from === id),
      inbound: l.relations.filter((r) => r.to === id),
      eventsPublished: events.filter((e) => e.producerId === id).map(eventSummary),
      eventsConsumed: events.filter((e) => e.consumerIds.includes(id)).map(eventSummary),
      findings: l.findings.filter((f) => f.applicationId === id),
    };
  }

  events(l: Landscape, q: { domain?: string | null; producer?: string | null; consumer?: string | null; stream?: string | null; q?: string | null } = {}): EventSummary[] {
    const text = q.q?.toLowerCase().trim();
    return [...l.events.values()]
      .filter((e) => (!q.domain || e.domainId === q.domain) && (!q.producer || e.producerId === q.producer) && (!q.consumer || e.consumerIds.includes(q.consumer)) && (!q.stream || e.stream === q.stream))
      .filter((e) => !text || e.type.toLowerCase().includes(text) || (e.summary ?? "").toLowerCase().includes(text))
      .map(eventSummary);
  }

  event(l: Landscape, type: string): EventDetail {
    const e = l.events.get(type);
    if (!e) throw new ProblemError(404, "Event type not found", `No CloudEvents type ${type} in snapshot ${l.ref.id}.`);
    return { ...e, subscriptions: l.relations.filter((r) => r.technology === "event" && r.from === e.producerId && (r.operation.eventTypes?.includes(type) || (!r.operation.eventTypes && e.consumerIds.includes(r.to)))) };
  }

  relations(l: Landscape, q: { from?: string | null; to?: string | null; technology?: string | null; provenance?: string | null }): Relation[] {
    const techs = csv(q.technology);
    const provs = csv(q.provenance);
    return l.relations.filter((r) => (!q.from || r.from === q.from) && (!q.to || r.to === q.to) && (!techs || techs.includes(r.technology)) && (!provs || provs.includes(r.provenance)));
  }

  findings(l: Landscape, q: { severity?: string | null; code?: string | null; application?: string | null }): Finding[] {
    const sev = csv(q.severity);
    const order = { error: 0, warning: 1, info: 2 } as const;
    return l.findings
      .filter((f) => (!sev || sev.includes(f.severity)) && (!q.code || f.code === q.code) && (!q.application || f.applicationId === q.application))
      .sort((a, b) => order[a.severity] - order[b.severity] || a.code.localeCompare(b.code) || a.subjectId.localeCompare(b.subjectId));
  }

  search(l: Landscape, q: string): SearchItem[] {
    const t = q.toLowerCase().trim();
    if (!t) return [];
    const out: (SearchItem & { score: number })[] = [];
    const score = (s: string) => {
      const v = s.toLowerCase();
      if (v === t) return 0;
      if (v.startsWith(t)) return 1;
      if (v.includes(t)) return 2;
      return -1;
    };
    for (const d of l.domains) {
      const s = Math.min(...[score(d.id), score(d.name)].filter((x) => x >= 0), 9);
      if (s < 9) out.push({ type: "domain", id: d.id, label: d.name, domainId: d.id, score: s });
    }
    for (const a of l.apps.values()) {
      const s = Math.min(...[score(a.id), score(a.name)].filter((x) => x >= 0), 9);
      if (s < 9) out.push({ type: "application", id: a.id, label: a.name, domainId: a.domainId, score: s });
    }
    for (const e of l.events.values()) {
      const s = Math.min(...[score(e.name), score(e.type) + 1].filter((x) => x >= 0), 9);
      if (s < 9) out.push({ type: "event", id: e.type, label: e.name, domainId: e.domainId, score: s + 0.5 });
    }
    for (const a of l.apps.values()) {
      for (const asset of a.assets) {
        for (const op of asset.operations) {
          if (op.kind.startsWith("event")) continue;
          const s = score(op.id);
          if (s >= 0) out.push({ type: "operation", id: `${asset.id}#${op.id}`, label: op.id, domainId: a.domainId, score: s + 1 });
        }
      }
    }
    return out
      .sort((a, b) => a.score - b.score || a.label.length - b.label.length || a.label.localeCompare(b.label))
      .slice(0, 40)
      .map(({ score: _s, ...x }) => {
        void _s;
        return x;
      });
  }

  // --- graph ---------------------------------------------------------------------
  graph(l: Landscape, p: GraphParams): Graph {
    const techs = (csv(p.technology) ?? ["rest", "event", "mcp", "a2a"]) as Technology[];
    const provs = (csv(p.provenance) ?? ["declared", "derived", "pinned"]) as Provenance[];
    const streams = csv(p.streams) ?? ["events", "analytics"];
    const domains = csv(p.domain);
    const granularity = p.granularity ?? "application";
    const depth = Math.min(4, Math.max(1, Number(p.depth ?? 1) || 1));
    const rels = l.relations.filter((r) => techs.includes(r.technology) && provs.includes(r.provenance) && (r.technology !== "event" || streams.includes(streamOf(r))));
    const domainOf = (appId: string) => l.apps.get(appId)?.domainId ?? "unknown";
    const attention = new Set(l.findings.filter((f) => f.severity !== "info").map((f) => f.applicationId));
    void attention;
    const findingsOf = (appId: string) => l.findings.filter((f) => f.applicationId === appId).length;

    let nodes: GraphNode[] = [];
    let edges: GraphEdge[] = [];
    const merge = (key: string, from: string, to: string, technology: Technology, r: Relation, label?: (n: number) => string) => {
      let e = edgeMap.get(key);
      if (!e) {
        e = { id: key, from, to, technology, provenance: [], weight: 0, relationIds: [] };
        edgeMap.set(key, e);
      }
      if (!e.provenance.includes(r.provenance)) e.provenance.push(r.provenance);
      e.weight += 1;
      e.relationIds.push(r.id);
      if (label) e.label = label(e.weight);
    };
    const edgeMap = new Map<string, GraphEdge>();

    if (granularity === "domain") {
      for (const r of rels) {
        const a = domainOf(r.from);
        const b = domainOf(r.to);
        if (a === b) continue;
        merge(`${a}>${b}:${r.technology}`, a, b, r.technology, r, (n) => `${n}`);
      }
      edges = [...edgeMap.values()];
      nodes = l.domains.map((d) => ({ id: d.id, type: "domain" as const, label: d.name, domainId: d.id, metrics: { inbound: 0, outbound: 0, rank: 0 }, findings: l.findings.filter((f) => f.applicationId && domainOf(f.applicationId) === d.id).length }));
      if (domains) {
        edges = edges.filter((e) => domains.includes(e.from) || domains.includes(e.to));
        const keep = new Set([...domains, ...edges.flatMap((e) => [e.from, e.to])]);
        nodes = nodes.filter((n) => keep.has(n.id));
      }
    } else {
      const appNodes = (ids: Iterable<string>) =>
        [...ids].map((id) => {
          const a = l.apps.get(id)!;
          return { id, type: "application" as const, label: a.name, parent: a.domainId, domainId: a.domainId, kind: a.kind, classification: a.classification, metrics: { inbound: 0, outbound: 0, rank: 0 }, findings: findingsOf(id) } satisfies GraphNode;
        });
      const eventNodes: GraphNode[] = [];
      if (granularity === "event") {
        const covered = new Set<string>();
        const usedTypes = new Set<string>();
        for (const r of rels) {
          if (r.technology !== "event" || !r.operation.eventTypes?.length) continue;
          covered.add(`${r.from}>${r.to}`);
          for (const t of r.operation.eventTypes) {
            if (!l.events.has(t)) continue;
            usedTypes.add(t);
            merge(`event:${t}>${r.to}`, `event:${t}`, r.to, "event", r);
          }
        }
        for (const e of l.events.values()) {
          if (!streams.includes(e.stream)) continue;
          if (!usedTypes.has(e.type) && !techs.includes("event")) continue;
          usedTypes.add(e.type);
        }
        for (const t of usedTypes) {
          const e = l.events.get(t)!;
          const key = `${e.producerId}>event:${t}`;
          edgeMap.set(key, { id: key, from: e.producerId, to: `event:${t}`, technology: "event", provenance: ["derived"], weight: 1, relationIds: [] });
          eventNodes.push({ id: `event:${t}`, type: "event", label: e.name, parent: e.domainId, domainId: e.domainId, kind: e.stream, metrics: { inbound: 0, outbound: 0, rank: 0 }, findings: l.findings.filter((f) => f.subjectId === t).length });
        }
        for (const r of rels) {
          if (r.technology === "event" && (r.operation.eventTypes?.length || covered.has(`${r.from}>${r.to}`))) continue;
          merge(`${r.from}>${r.to}:${r.technology}`, r.from, r.to, r.technology, r);
        }
      } else {
        for (const r of rels) merge(`${r.from}>${r.to}:${r.technology}`, r.from, r.to, r.technology, r);
        const relById = byId(rels);
        for (const e of edgeMap.values()) {
          if (e.technology !== "event") continue;
          const types = new Set(e.relationIds.flatMap((rid) => relById.get(rid)?.operation.eventTypes ?? []));
          if (types.size) e.label = `${types.size} type${types.size === 1 ? "" : "s"}`;
        }
      }
      edges = [...edgeMap.values()];
      let appIds = new Set(l.apps.keys());
      if (domains) {
        const inSel = (id: string) => domains.includes(id.startsWith("event:") ? (l.events.get(id.slice(6))?.domainId ?? "") : domainOf(id));
        edges = edges.filter((e) => inSel(e.from) || inSel(e.to));
        const touched = new Set(edges.flatMap((e) => [e.from, e.to]));
        appIds = new Set([...appIds].filter((id) => domains.includes(domainOf(id)) || touched.has(id)));
        const evKeep = eventNodes.filter((n) => touched.has(n.id) || domains.includes(n.domainId ?? ""));
        eventNodes.length = 0;
        eventNodes.push(...evKeep);
      }
      nodes = [...appNodes(appIds), ...eventNodes];
    }

    // focus + depth: the node-detail graph
    if (p.focus) {
      if (!nodes.some((n) => n.id === p.focus)) throw new ProblemError(404, "Focus node not found", `${p.focus} is not in this graph (check the filters).`);
      const adj = new Map<string, Set<string>>();
      for (const e of edges) {
        if (!adj.has(e.from)) adj.set(e.from, new Set());
        if (!adj.has(e.to)) adj.set(e.to, new Set());
        adj.get(e.from)!.add(e.to);
        adj.get(e.to)!.add(e.from);
      }
      const seen = new Set([p.focus]);
      let frontier = [p.focus];
      for (let d = 0; d < (granularity === "event" ? depth * 2 : depth); d++) {
        const next: string[] = [];
        for (const n of frontier) for (const m of adj.get(n) ?? []) if (!seen.has(m)) (seen.add(m), next.push(m));
        frontier = next;
      }
      nodes = nodes.filter((n) => seen.has(n.id));
      edges = edges.filter((e) => seen.has(e.from) && seen.has(e.to));
    }

    // metrics + rank (Kiali ranking: by inbound edges)
    const ids = new Set(nodes.map((n) => n.id));
    edges = edges.filter((e) => ids.has(e.from) && ids.has(e.to));
    for (const n of nodes) {
      n.metrics.inbound = new Set(edges.filter((e) => e.to === n.id).map((e) => e.from)).size;
      n.metrics.outbound = new Set(edges.filter((e) => e.from === n.id).map((e) => e.to)).size;
    }
    const rankable = nodes.filter((n) => n.type !== "event").sort((a, b) => b.metrics.inbound - a.metrics.inbound || a.id.localeCompare(b.id));
    rankable.forEach((n, i) => {
      const prev = rankable[i - 1];
      n.metrics.rank = prev && prev.metrics.inbound === n.metrics.inbound ? prev.metrics.rank : i + 1;
    });
    if (granularity !== "domain") {
      const used = new Set(nodes.map((n) => n.parent).filter(Boolean) as string[]);
      const boxes: GraphNode[] = l.domains.filter((d) => used.has(d.id)).map((d) => ({ id: d.id, type: "domain", label: d.name, domainId: d.id, metrics: { inbound: 0, outbound: 0, rank: 0 }, findings: 0 }));
      nodes = [...boxes, ...nodes];
    }
    return { snapshot: l.ref, nodes, edges };
  }

  // --- impact ----------------------------------------------------------------------
  impact(l: Landscape, target: string, depthParam?: string | null): Impact {
    const depth = Math.min(6, Math.max(1, Number(depthParam ?? 3) || 3));
    const m = /^(application|event|operation):(.+)$/.exec(target ?? "");
    if (!m) throw new ProblemError(400, "Invalid target", "target must be application:<id>, event:<type> or operation:<assetId>#<operationId>.");
    const [, type, id] = m as unknown as [string, "application" | "event" | "operation", string];
    // dependents of an application: callers of its request APIs, consumers of its events
    const dependents = (appId: string) => l.relations.filter((r) => (r.technology === "event" ? r.from === appId : r.to === appId));
    const other = (r: Relation, appId: string) => (r.technology === "event" ? (r.from === appId ? r.to : r.from) : r.from === appId ? r.to : r.from);
    let seeds: { app: string; via: Relation[] }[] = [];
    let origin = id;
    if (type === "application") {
      if (!l.apps.has(id)) throw new ProblemError(404, "Application not found", `No application ${id}.`);
      seeds = groupBy(dependents(id), (r) => other(r, id)).map(([app, via]) => ({ app, via }));
    } else if (type === "event") {
      const e = l.events.get(id);
      if (!e) throw new ProblemError(404, "Event type not found", `No CloudEvents type ${id}.`);
      origin = e.producerId;
      const subs = l.relations.filter((r) => r.technology === "event" && r.from === e.producerId && r.operation.eventTypes?.includes(id));
      seeds = groupBy(subs, (r) => r.to).map(([app, via]) => ({ app, via }));
      for (const c of e.consumerIds) if (!seeds.some((s) => s.app === c)) seeds.push({ app: c, via: [] });
    } else {
      const [assetId, opId] = id.split("#");
      origin = assetId.split("/")[0];
      if (!l.apps.has(origin)) throw new ProblemError(404, "Operation not found", `No asset ${assetId}.`);
      const hits = l.relations.filter((r) => r.operation.assetId === assetId && (!opId || !r.operation.operationId || r.operation.operationId === opId));
      seeds = groupBy(hits, (r) => (r.technology === "event" ? r.to : r.from)).map(([app, via]) => ({ app, via }));
    }
    const affected: Impact["affected"] = [];
    const seen = new Set([origin]);
    const usedRelations = new Map<string, Relation>();
    let frontier: { app: string; path: string[]; via: Relation[] }[] = seeds.map((s) => ({ app: s.app, path: [type === "application" ? id : origin, s.app], via: s.via }));
    for (let d = 1; d <= depth && frontier.length; d++) {
      const next: typeof frontier = [];
      for (const f of frontier) {
        if (seen.has(f.app)) continue;
        seen.add(f.app);
        f.via.forEach((r) => usedRelations.set(r.id, r));
        affected.push({ applicationId: f.app, distance: d, path: f.path, technologies: [...new Set(f.via.map((r) => r.technology))].sort(), relationIds: f.via.map((r) => r.id) });
        for (const [app, via] of groupBy(dependents(f.app), (r) => other(r, f.app))) if (!seen.has(app)) next.push({ app, path: [...f.path, app], via });
      }
      frontier = next;
    }
    return { snapshot: l.ref, target: { type, id }, affected, relations: [...usedRelations.values()] };
  }
}

export type GraphParams = { granularity?: string | null; technology?: string | null; domain?: string | null; focus?: string | null; depth?: string | null; provenance?: string | null; streams?: string | null };

function csv(v?: string | null): string[] | undefined {
  if (!v) return undefined;
  const xs = v.split(",").map((s) => s.trim()).filter(Boolean);
  return xs.length ? xs : undefined;
}
function streamOf(r: Relation): "events" | "analytics" {
  return r.operation.channel?.endsWith(".analytics") ? "analytics" : "events";
}
function groupBy<T>(xs: T[], key: (x: T) => string): [string, T[]][] {
  const m = new Map<string, T[]>();
  for (const x of xs) {
    const k = key(x);
    if (!m.has(k)) m.set(k, []);
    m.get(k)!.push(x);
  }
  return [...m.entries()];
}
export function eventSummary(e: FixtureEvent): EventSummary {
  const { version: _v, description: _d, schema: _s, ...rest } = e;
  void _v;
  void _d;
  void _s;
  return rest;
}
