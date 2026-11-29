// The services-containers contract (ADR 0009) over the RECORDED fixtures, for mock mode and the
// screen tests, until fixtures.json is re-recorded from a backend that answers it
// (scripts/build-fixtures.mjs). Then the recorded services already carry `interfaces` and
// `containers` and this module only indexes them.
//
// What it does to a recording of the old model (four services per bounded context: `<ctx>`
// events, `<ctx>-api`, `<ctx>-mcp`, `<ctx>-a2a`):
//   - merges them into ONE service with the context id (kind `context`); each old service becomes
//     an interface (same id, kind rest|events|mcp|a2a, its exposure, specifications and catalog
//     link); every message pointer keeps the interface at the service end (`via`) and every
//     message the interface that owns it (`interface`);
//   - rewrites every service ref of the snapshot (systems, messages, channels, flows, the
//     relationship graph) to the merged service;
//   - adds the containers a context's chart deploys, the way the importer derives them from
//     charts/<app>/ (the fleet's chart pattern, ids = the Kubernetes names: `<ctx>` the app
//     deployment, `<ctx>-projector`, `<ctx>-agents` (MCP + A2A colocated), an optional
//     `<ctx>-reports` and `<ctx>-frontend`, and `<ctx>-db`, the managed Postgres named after its
//     DSN Secret), each serving the interfaces its kind serves. A stand-in shape, not recorded data.
import type { Container, ServiceInterface, ServiceWithParts, ViaPointer } from "../api/containers";
import type { Provenance, Ref, Service, System } from "../api/types";
import type { Fixtures } from "./landscape";

export type ContractFixtures = Omit<Fixtures, "services"> & {
  services: ServiceWithParts[];
  containers: Container[];
  /** old per-interface service id -> the merged service id */
  legacy: Record<string, string>;
};

const IFACE_KIND: Record<string, string> = { api: "rest", events: "events", mcp: "mcp", a2a: "a2a", web: "web", worker: "worker" };

function hash(s: string): number {
  let h = 0;
  for (const ch of s) h = (h * 31 + ch.charCodeAt(0)) >>> 0;
  return h;
}

const isRef = (o: unknown): o is Ref =>
  !!o && typeof o === "object" && !Array.isArray(o) && (o as Ref).type === "service" && typeof (o as Ref).id === "string" && typeof (o as Ref).name === "string";

/** Rewrites every service ref inside `x` (in place) and dedupes ref lists that it made repeat. */
function remapRefs(x: unknown, map: Map<string, Ref>): void {
  if (Array.isArray(x)) {
    for (const v of x) remapRefs(v, map);
    if (x.length && x.every((v) => v && typeof v === "object" && typeof (v as Ref).type === "string" && typeof (v as Ref).id === "string" && Object.keys(v).length <= 5)) {
      const seen = new Set<string>();
      for (let i = x.length - 1; i >= 0; i--) {
        const k = `${(x[i] as Ref).type}:${(x[i] as Ref).id}`;
        if (seen.has(k)) x.splice(i, 1);
        else seen.add(k);
      }
    }
    return;
  }
  if (!x || typeof x !== "object") return;
  const o = x as Record<string, unknown>;
  for (const [k, v] of Object.entries(o)) {
    if (isRef(v) && map.has(v.id)) {
      const to = map.get(v.id)!;
      o[k] = { ...v, id: to.id, name: to.name, ...(to.version ? { version: to.version } : {}) };
    } else if (Array.isArray(v)) {
      o[k] = v.map((e) => (isRef(e) && map.has(e.id) ? { ...e, id: map.get(e.id)!.id, name: map.get(e.id)!.name } : e));
      remapRefs(o[k], map);
    } else remapRefs(v, map);
  }
}

function containersOf(sys: System, svc: ServiceWithParts, ifaces: ServiceInterface[]): Container[] {
  const ctx = svc.id;
  const repo = (sys.repository ?? `https://github.com/IQVO/${ctx}`).replace(/^https:\/\/github\.com\//, "");
  const declared = sys.standard.level === "bundle";
  const prov = (both: boolean): Provenance[] => (both && declared ? ["declared", "derived"] : ["derived"]);
  const ev = (file: string) => [{ repository: `https://github.com/${repo}`, path: `charts/${ctx}/templates/${file}` }];
  const img = `ghcr.io/${repo.toLowerCase()}`;
  const by = (k: string) => ifaces.filter((i) => i.kind === k).map((i) => i.id);
  const base = { service: { type: "service", id: svc.id, name: svc.name } as Ref, system: { type: "system", id: sys.id, name: sys.name } as Ref, domain: sys.domain };
  const h = hash(ctx);
  const out: Container[] = [];
  const add = (c: Omit<Container, keyof typeof base>) => out.push({ ...c, ...base });
  const http = [{ name: "http", port: 8080, protocol: "TCP" }];
  if (by("rest").length || by("events").length) {
    add({ id: ctx, name: `${sys.name} API`, kind: "application", runtime: "deployment", image: img, technology: "Go", ports: http, serves: [...by("rest"), ...by("events")], provenance: prov(true), evidence: ev("deployment.yaml") });
  }
  if (by("events").length && sys.counts.receives > 0) {
    add({ id: `${ctx}-projector`, name: `${sys.name} projector`, kind: "worker", runtime: "deployment", image: img, technology: "Go", ports: [], serves: by("events"), provenance: prov(true), evidence: ev("projector.yaml") });
  }
  if (by("rest").length && h % 3 === 0) {
    add({ id: `${ctx}-reports`, name: `${sys.name} reports`, kind: "worker", runtime: "deployment", image: img, technology: "Go", ports: http, serves: [], provenance: prov(false), evidence: ev("reports.yaml") });
  }
  if (by("mcp").length || by("a2a").length) {
    add({ id: `${ctx}-agents`, name: `${sys.name} agents`, kind: "agent", runtime: "deployment", image: img, technology: "Go · MCP + A2A", ports: [{ name: "mcp", port: 8081 }, { name: "a2a", port: 8082 }], serves: [...by("mcp"), ...by("a2a")], provenance: prov(true), evidence: ev("agents.yaml") });
  }
  if (by("web").length || (by("rest").length && h % 2 === 0)) {
    add({ id: `${ctx}-frontend`, name: `${sys.name} frontend`, kind: "frontend", runtime: "deployment", image: `${img}-frontend`, technology: "React · nginx", ports: http, serves: by("web"), provenance: prov(false), evidence: ev("frontend.yaml") });
  }
  if (by("rest").length && sys.kind !== "agent") {
    add({ id: `${ctx}-db`, name: `${sys.name} database`, kind: "database", runtime: "managed", technology: "PostgreSQL", ports: [], serves: [], provenance: prov(true), evidence: ev("secret-db.yaml") });
  }
  return out;
}

/** The fixtures as the services-containers contract answers them (idempotent on a new recording). */
export function toContract(raw: Fixtures): ContractFixtures {
  if (raw.services.some((s) => "interfaces" in s)) {
    const services = raw.services as ServiceWithParts[];
    const legacy: Record<string, string> = {};
    for (const s of services) for (const i of s.interfaces ?? []) if (i.id !== s.id) legacy[i.id] = s.id;
    return { ...raw, services, containers: services.flatMap((s) => s.containers ?? []), legacy };
  }
  const fx = structuredClone(raw) as Fixtures;
  const systems = new Map(fx.systems.map((s) => [s.id, s]));
  const bySystem = new Map<string, Service[]>();
  for (const s of fx.services) bySystem.set(s.system.id, [...(bySystem.get(s.system.id) ?? []), s]);

  const legacy: Record<string, string> = {};
  const map = new Map<string, Ref>();
  const services: ServiceWithParts[] = [];
  const containers: Container[] = [];
  for (const [sysId, group] of bySystem) {
    const sys = systems.get(sysId)!;
    const parts = group.filter((s) => s.id === sysId || s.id === `${sysId}-api` || s.id === `${sysId}-mcp` || s.id === `${sysId}-a2a`);
    const head = parts.find((s) => s.id === sysId) ?? parts[0];
    const keep = group.filter((s) => !parts.includes(s));
    // services that are not interfaces of the context (none in today's fleet) stay as they are
    for (const s of keep) services.push({ ...s, interfaces: [{ id: s.id, kind: IFACE_KIND[s.kind] ?? s.kind, exposure: s.exposure, specifications: s.specifications, catalogUrl: s.catalogUrl, servedBy: [], provenance: ["catalog"] }], containers: [] });
    if (!head) continue;
    const id = parts.length > 1 ? sysId : head.id;
    const name = parts.length > 1 ? sys.name : head.name;
    const ref: Ref = { type: "service", id, name, version: head.version };
    for (const s of parts) if (s.id !== id) legacy[s.id] = id;
    for (const s of parts) map.set(s.id, ref);
    const iprov: Provenance[] = sys.standard.level === "bundle" ? ["catalog", "declared"] : ["catalog"];
    const interfaces: ServiceInterface[] = parts.map((s) => ({ id: s.id, kind: IFACE_KIND[s.kind] ?? s.kind, name: s.name, exposure: s.exposure, specifications: s.specifications, catalogUrl: s.catalogUrl, servedBy: [], provenance: iprov }));
    const ptrs = (pick: (s: Service) => Service["sends"]): ViaPointer[] => {
      const seen = new Set<string>();
      const out: ViaPointer[] = [];
      for (const s of parts) for (const p of pick(s)) {
        const k = `${p.message.type}:${p.message.id}|${p.channel?.id ?? ""}|${s.id}`;
        if (!seen.has(k)) {
          seen.add(k);
          out.push({ ...p, via: s.id });
        }
      }
      return out;
    };
    const merged: ServiceWithParts = {
      ...head,
      id,
      name,
      kind: (parts.length > 1 ? "context" : head.kind) as Service["kind"],
      summary: head.summary ?? sys.summary,
      exposure: parts.length > 1 ? undefined : head.exposure,
      specifications: parts.flatMap((s) => s.specifications),
      owners: [...new Map(parts.flatMap((s) => s.owners).map((o) => [`${o.type}:${o.id}`, o])).values()],
      badges: [...new Set(parts.flatMap((s) => s.badges))],
      sends: ptrs((s) => s.sends),
      receives: ptrs((s) => s.receives),
      interfaces,
    };
    const cs = sys.scope === "internal" && parts.length > 1 ? containersOf(sys, merged, interfaces) : [];
    for (const c of cs) for (const i of interfaces) if (c.serves?.includes(i.id)) i.servedBy!.push(c.id);
    merged.containers = cs;
    containers.push(...cs);
    services.push(merged);
  }
  services.sort((a, b) => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0));
  fx.services = services as unknown as Service[];

  // every service ref of the snapshot -> the merged service (not the services just built)
  for (const m of fx.messages) if (map.has(m.service.id)) (m as typeof m & { interface?: string }).interface = m.service.id;
  // counts that name services: the latest snapshot's stats, each domain's
  for (const s of fx.snapshots) if (s.id === fx.snapshot.id && s.stats) Object.assign(s.stats, { services: services.length, containers: containers.length });
  for (const d of fx.domains) if (d.counts) d.counts.services = services.filter((s) => s.domain.id === d.id).length;
  const { diff, snapshots, snapshot, services: _s, schemas, graph, probes, ...rest } = fx;
  remapRefs(rest, map);
  // the relationship graph: merged nodes, re-keyed edges, and the container nodes (parent = service)
  const key = (k: string) => (k.startsWith("service:") && map.has(k.slice(8)) ? `service:${map.get(k.slice(8))!.id}` : k);
  const nodes: Fixtures["graph"]["nodes"] = [];
  const seen = new Set<string>();
  for (const n of graph.nodes) {
    const k = key(n[0]);
    if (seen.has(k)) continue;
    seen.add(k);
    const ref = n[0].startsWith("service:") ? map.get(n[0].slice(8)) : undefined;
    nodes.push([k, ref?.name ?? n[1], ref?.version ?? n[2], n[3], n[4], n[5], n[6]]);
  }
  for (const c of containers) nodes.push([`container:${c.id}`, c.name, "", `service:${c.service!.id}`, c.domain?.id ?? "", c.system?.id ?? "", 0]);
  const edges = graph.edges.map((e) => [key(e[0]), key(e[1]), ...e.slice(2)] as Fixtures["graph"]["edges"][number]).filter((e) => e[0] !== e[1]);
  return { ...rest, diff, snapshots, snapshot, schemas, probes, services, graph: { nodes, edges }, containers, legacy } as ContractFixtures;
}
