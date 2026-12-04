#!/usr/bin/env node
// Builds src/mocks/fixtures.json — the dev-only mock landscape — by RECORDING
// the real API. Run the backend locally against the real sources (the
// ecosystem's EventCatalog front matter and spec copies at the commit the
// snapshot records, every repo's system bundle and pinned contracts), import,
// then:
//
//   API_URL=http://localhost:18081 node scripts/build-fixtures.mjs   (npm run fixtures)
//
// Nothing is hand-written: every list, the full relationship graph
// (lens=all, detail=all), the schemas of a sample of messages, the snapshot
// history and the real diff are the backend's own answers. The mock
// (src/mocks/landscape.ts) re-projects lenses, focus/depth, Resources tables,
// impact and search from them with the backend's algorithms, and
// src/mocks/landscape.test.ts proves the projections equal the recorded real
// answers (`probes`).
//
// To keep the file small, descriptions are dropped where they repeat the
// summary and the relationship graph is stored as arrays.
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const HERE = path.dirname(fileURLToPath(import.meta.url));
const OUT = path.resolve(HERE, "../src/mocks/fixtures.json");
const API = (process.env.API_URL ?? "http://localhost:18081").replace(/\/$/, "");
const SCHEMAS = Number(process.env.SCHEMAS ?? 24);

async function get(p) {
  const r = await fetch(`${API}${p}`);
  if (!r.ok) throw new Error(`${p} -> HTTP ${r.status} ${await r.text()}`);
  return r.json();
}
const enc = encodeURIComponent;

const snaps = (await get("/v1/snapshots")).items;
const completed = snaps.filter((s) => s.status === "completed");
if (!completed.length) throw new Error("no completed snapshot: POST /v1/snapshots first");
const latest = completed[0];
const S = `snapshot=${enc(latest.id)}`;
const list = async (p) => (await get(`/v1/${p}${p.includes("?") ? "&" : "?"}${S}`)).items;

const trim = (o) => {
  if (o.description && o.summary && o.description.trim() === o.summary.trim()) delete o.description;
  return o;
};
const [domains, systems, services, containers, messages, channels, flows, journeys, entities, owners, findings] = await Promise.all(
  ["domains", "systems", "services", "containers", "messages", "channels", "flows", "journeys", "entities", "owners", "findings"].map((p) => list(p)),
);
[messages, services, systems].forEach((xs) => xs.forEach(trim));

// The whole relationship graph (every resource, every drawn relationship), plus the C4
// containers (ADR 0009: no lens draws them; detail=containers nests them under their service,
// so the `runs` relationship is their `parent`, like containment).
const all = await get(`/v1/graph?lens=all&detail=all&${S}`);
const withContainers = await get(`/v1/graph?lens=services&detail=containers&${S}`);
const nodes = [...all.nodes, ...withContainers.nodes.filter((n) => n.ref.type === "container")].map((n) => [n.id, n.ref.name, n.ref.version ?? "", n.parent ?? "", n.domainId ?? "", n.systemId ?? "", n.findings]);
const edges = all.edges.map((e) => [e.from, e.to, e.type, e.technology ?? "", e.provenance.join(","), e.relationshipIds.join(","), e.label ?? ""]);

// Schemas for a sample: the most consumed events, commands and queries.
const byConsumers = [...messages].sort((a, b) => b.consumers.length - a.consumers.length || a.id.localeCompare(b.id));
const sample = [
  ...byConsumers.filter((m) => m.kind === "event").slice(0, SCHEMAS / 2),
  ...byConsumers.filter((m) => m.kind === "command").slice(0, SCHEMAS / 4),
  ...byConsumers.filter((m) => m.kind === "query").slice(0, SCHEMAS / 4),
];
const schemas = {};
for (const m of sample) {
  const d = await get(`/v1/messages/${enc(m.id)}?${S}`);
  if (d.schema) schemas[m.id] = d.schema;
}

// Parity probes: real answers the mock's projections are tested against.
const lensProbe = {};
for (const lens of ["systems", "domains", "services", "message-flow", "teams", "all"]) {
  for (const detail of ["", "1", "all"]) {
    const g = await get(`/v1/graph?lens=${lens}${detail ? `&detail=${detail}` : ""}&${S}`);
    lensProbe[`${lens}|${detail}`] = { nodes: g.nodes.length, edges: g.edges.length };
  }
}
const sys = systems.find((s) => s.id === "inventory-storage") ?? systems[0];
const ev = byConsumers.find((m) => m.kind === "event");
const focusKey = `system:${sys.id}`;
const focus = await get(`/v1/graph?lens=systems&focus=${enc(focusKey)}&depth=2&${S}`);
const probes = {
  lens: lensProbe,
  focus: { query: { lens: "systems", focus: focusKey, depth: 2 }, nodes: focus.nodes.map((n) => n.id).sort(), edges: focus.edges.length, breadcrumb: (focus.breadcrumb ?? []).map((r) => `${r.type}:${r.id}`) },
  resources: {},
  impact: {},
  search: { q: "stock", ids: (await get(`/v1/search?q=stock&${S}`)).items.map((h) => `${h.type}:${h.id}`) },
};
const ctr = containers.find((c) => c.service.id === sys.services[0].id) ?? containers[0];
for (const [type, id] of [["system", sys.id], ["event", ev.id], ["service", sys.services[0].id], ["channel", channels[0].id], ["flow", flows[0].id], ...(ctr ? [["container", ctr.id]] : [])]) {
  const r = await get(`/v1/resources/${type}/${enc(id)}?${S}`);
  probes.resources[`${type}:${id}`] = r.items.map((x) => `${x.relationship}|${x.direction}|${x.resource.type}:${x.resource.id}`).sort();
}
for (const t of [focusKey, `event:${ev.id}`]) {
  const im = await get(`/v1/impact?target=${enc(t)}&depth=3&${S}`);
  probes.impact[t] = im.affected.map((a) => `${a.distance}:${a.resource.id}`).sort();
}

// Snapshot history and the real diff latest vs previous.
const prev = completed[1];
const diff = prev ? await get(`/v1/snapshots/${enc(latest.id)}/diff?against=${enc(prev.id)}`) : undefined;

const out = {
  generatedAt: new Date().toISOString(),
  snapshots: snaps.slice(0, 12),
  snapshot: { id: latest.id, completedAt: latest.completedAt, sources: latest.sources },
  diff,
  domains,
  systems,
  services,
  containers,
  messages,
  channels,
  flows,
  journeys,
  entities,
  owners,
  findings,
  schemas,
  graph: { nodes, edges },
  probes,
};
fs.writeFileSync(OUT, JSON.stringify(out));
const kb = Math.round(fs.statSync(OUT).size / 1024);
console.log(
  `fixtures: ${OUT} (${kb} KB) snapshot ${latest.id} — ${domains.length} domains, ${systems.length} systems, ${services.length} services, ${containers.length} containers, ${messages.length} messages, ${channels.length} channels, ${flows.length} flows, ${journeys.length} journeys, ${entities.length} entities, ${owners.length} owners, ${findings.length} findings, graph ${nodes.length}/${edges.length}, ${Object.keys(schemas).length} schemas`,
);
