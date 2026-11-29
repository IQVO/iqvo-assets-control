#!/usr/bin/env node
// Builds src/mocks/fixtures.json — the dev-only mock landscape — from the REAL
// fleet sources, so the UI is designed against the true scale of the IQVO
// fleet (dozens of applications, hundreds of CloudEvents types).
//
//   node scripts/build-fixtures.mjs            (npm run fixtures)
//
// Inputs (all read-only, resolved to commits and recorded in the output):
//   ECOSYSTEM_DIR  checkout of IQVO/ecosystem          (default ~/warehouse-systems/ecosystem)
//   FLEET_DIR      directory holding fleet checkouts   (default ~/warehouse-systems)
//   REF            git ref read in every checkout      (default origin/develop)
//
// What is real and what is modelled:
//   real      domains + contexts (catalog.contexts.mjs), event types, producers,
//             channels, payload schemas and consumer channel declarations
//             (specs/<ctx>/asyncapi.yaml, mirroring scripts/check-orphan-events.mjs),
//             HTTP operations (specs/<ctx>/openapi*.yaml), no-consumer reasons,
//             contracts/pinned.json of every checkout, cmd/mcp + cmd/a2a presence,
//             warehouse-planning's local system/2.0.5 bundle (declared
//             subscriptions with business facets, MCP tools, A2A skills).
//   modelled  (flagged in Evidence.note as "fixture:") the warehouse-ops-agent
//             MCP/A2A/REST calls (from its configmap upstreams, as a pushed
//             bundle would declare them), the console's MFE REST calls, and
//             the snapshot history (older snapshots = subsets of the latest).
// The backend importer is the source of truth; this file only feeds mock mode
// and the tests.
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import YAML from "yaml";

const HERE = path.dirname(fileURLToPath(import.meta.url));
const OUT = path.resolve(HERE, "../src/mocks/fixtures.json");
const HOME = os.homedir();
const ECOSYSTEM_DIR = process.env.ECOSYSTEM_DIR ?? path.join(HOME, "warehouse-systems/ecosystem");
const FLEET_DIR = process.env.FLEET_DIR ?? path.join(HOME, "warehouse-systems");
const REF = process.env.REF ?? "origin/develop";

const git = (dir, ...args) => execFileSync("git", ["-C", dir, ...args], { encoding: "utf8", maxBuffer: 64 * 1024 * 1024, stdio: ["ignore", "pipe", "ignore"] });
const tryGit = (dir, ...args) => {
  try {
    return git(dir, ...args);
  } catch {
    return undefined;
  }
};
const exists = (dir) => fs.existsSync(path.join(dir, ".git"));

// --- 1. Ecosystem: export catalog + specs at REF into a temp dir -------------
const ecoCommit = git(ECOSYSTEM_DIR, "rev-parse", REF).trim();
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "iqvo-eco-"));
execFileSync("sh", ["-c", `git -C "${ECOSYSTEM_DIR}" archive ${REF} catalog.contexts.mjs specs | tar -x -C "${tmp}"`]);
const { SUBDOMAINS, CONTEXTS } = await import(pathToFileURL(path.join(tmp, "catalog.contexts.mjs")).href);
const SPECS = path.join(tmp, "specs");

const TYPE_RE = /^com\.(warehouse|retailnetwork)\.([a-z-]+)\.([a-z-]+)\.([a-zA-Z]+)\.([A-Z][A-Za-z0-9]+)$/;
const REASON_KEY = "x-no-consumer-reason";
const SEGMENT_TO_CTX = Object.fromEntries(Object.keys(CONTEXTS).map((c) => [c, c]));
SEGMENT_TO_CTX["work-planning"] = "wes-work-planning";

function resolveRef(doc, ref) {
  if (typeof ref !== "string" || !ref.startsWith("#/")) return undefined;
  let node = doc;
  for (const part of ref.slice(2).split("/")) {
    node = node?.[part];
    if (node === undefined) return undefined;
  }
  return node;
}
// Same structural extraction as the ecosystem orphan sensor.
function structuralTypes(node, doc, seen = new Set()) {
  const out = new Set();
  const walk = (n) => {
    if (n && typeof n === "object" && typeof n.$ref === "string") {
      if (seen.has(n.$ref)) return;
      seen.add(n.$ref);
      return walk(resolveRef(doc, n.$ref));
    }
    if (Array.isArray(n)) return n.forEach(walk);
    if (!n || typeof n !== "object") return;
    for (const [key, value] of Object.entries(n)) {
      if (key === "description" || key === "summary" || key === "title") continue;
      if (key === "type") {
        if (typeof value === "string" && TYPE_RE.test(value)) out.add(value);
        if (value && typeof value === "object") {
          if (typeof value.const === "string" && TYPE_RE.test(value.const)) out.add(value.const);
          if (Array.isArray(value.enum)) for (const e of value.enum) if (typeof e === "string" && TYPE_RE.test(e)) out.add(e);
        }
      }
      walk(value);
    }
  };
  walk(node);
  return out;
}
function channelMessages(body, doc) {
  const out = [];
  const push = (m) => {
    if (!m || typeof m !== "object") return;
    if (typeof m.$ref === "string") {
      const r = resolveRef(doc, m.$ref);
      if (r) out.push(r);
      return;
    }
    if (Array.isArray(m.oneOf)) return m.oneOf.forEach(push);
    out.push(m);
  };
  for (const op of ["publish", "subscribe"]) push(body?.[op]?.message);
  if (body?.messages && typeof body.messages === "object") Object.values(body.messages).forEach(push);
  return out;
}
// Inline local $refs, bounded, dropping long prose so the fixture stays small.
function inlineSchema(node, doc, depth = 0, seen = new Set()) {
  if (depth > 6 || node === null || typeof node !== "object") return node;
  if (typeof node.$ref === "string") {
    if (seen.has(node.$ref)) return { $ref: node.$ref };
    return inlineSchema(resolveRef(doc, node.$ref) ?? {}, doc, depth + 1, new Set([...seen, node.$ref]));
  }
  if (Array.isArray(node)) return node.map((n) => inlineSchema(n, doc, depth + 1, seen));
  const out = {};
  for (const [k, v] of Object.entries(node)) {
    if (k === "examples" || k === "example") continue;
    if (k === "description" && typeof v === "string") {
      out[k] = v.length > 160 ? `${v.slice(0, 157)}...` : v;
      continue;
    }
    out[k] = inlineSchema(v, doc, depth + 1, seen);
  }
  return out;
}

const loadYaml = (file) => YAML.parse(fs.readFileSync(file, "utf8"), { maxAliasCount: -1 });
const allowlistRaw = fs.existsSync(path.join(SPECS, "no-consumer-reasons.yaml")) ? fs.readFileSync(path.join(SPECS, "no-consumer-reasons.yaml"), "utf8") : "";
const allowlist = allowlistRaw.split("\n").some((l) => l.trim() && !l.trim().startsWith("#")) ? (YAML.parse(allowlistRaw) ?? {}) : {};

const produced = new Map(); // type -> event record
const consumersOf = new Map(); // type -> Map<ctx, channel>
const assetsByApp = new Map();
const specVersionOf = {};
for (const ctx of fs.readdirSync(SPECS).sort()) {
  const dir = path.join(SPECS, ctx);
  if (!fs.statSync(dir).isDirectory() || !CONTEXTS[ctx]) continue;
  const assets = [];
  const asyncFile = path.join(dir, "asyncapi.yaml");
  if (fs.existsSync(asyncFile)) {
    const doc = loadYaml(asyncFile);
    specVersionOf[ctx] = doc.info?.version;
    const owned = new Set(CONTEXTS[ctx].topics ?? []);
    const ops = [];
    for (const [key, body] of Object.entries(doc.channels ?? {})) {
      const channel = typeof body?.address === "string" ? body.address : key;
      const isOwned = owned.has(channel);
      const types = new Set();
      for (const message of channelMessages(body, doc)) {
        for (const type of structuralTypes(message, doc)) {
          const m = TYPE_RE.exec(type);
          if (isOwned) {
            if (SEGMENT_TO_CTX[m[3]] !== ctx) continue;
            types.add(type);
            if (!produced.has(type) || channel.endsWith(".events")) {
              const prev = produced.get(type);
              produced.set(type, {
                type,
                name: m[5],
                entity: m[4],
                producerId: ctx,
                channel: prev && prev.channel.endsWith(".events") ? prev.channel : channel,
                stream: (prev && prev.channel.endsWith(".events")) || channel.endsWith(".events") ? "events" : "analytics",
                channels: [...new Set([...(prev?.channels ?? []), channel])],
                summary: message.summary ?? message.title ?? prev?.summary,
                description: typeof message.description === "string" ? (message.description.length > 600 ? `${message.description.slice(0, 597)}...` : message.description) : prev?.description,
                version: doc.info?.version,
                schema: prev?.schema ?? (message.payload ? inlineSchema(message.payload, doc) : undefined),
                reason: (typeof message[REASON_KEY] === "string" && message[REASON_KEY]) || (typeof body?.[REASON_KEY] === "string" && body[REASON_KEY]) || prev?.reason,
              });
            } else {
              produced.get(type).channels = [...new Set([...produced.get(type).channels, channel])];
            }
          } else {
            types.add(type);
            if (!consumersOf.has(type)) consumersOf.set(type, new Map());
            consumersOf.get(type).set(ctx, channel);
          }
        }
      }
      ops.push({
        id: `${isOwned ? "publish" : "consume"}:${channel}`,
        kind: isOwned ? "event-send" : "event-receive",
        channel,
        eventTypes: [...types].sort(),
        effect: isOwned ? "write" : "read",
        summary: body?.description ? String(body.description).split("\n")[0].slice(0, 140) : undefined,
      });
    }
    assets.push({
      id: `${ctx}/asyncapi`,
      kind: "asyncapi",
      version: doc.info?.version,
      specVersion: String(doc.asyncapi ?? ""),
      exposure: "kafka",
      documents: [`specs/${ctx}/asyncapi.yaml`],
      operations: ops,
    });
  }
  const openapiFiles = fs.readdirSync(dir).filter((f) => /^openapi.*\.ya?ml$/.test(f)).sort();
  if (openapiFiles.length) {
    const ops = [];
    let version;
    let specVersion;
    for (const f of openapiFiles) {
      const doc = loadYaml(path.join(dir, f));
      version ??= doc.info?.version;
      specVersion ??= String(doc.openapi ?? "");
      for (const [p, item] of Object.entries(doc.paths ?? {})) {
        for (const method of ["get", "post", "put", "patch", "delete"]) {
          const op = item?.[method];
          if (!op) continue;
          ops.push({
            id: op.operationId ?? `${method} ${p}`,
            kind: "http",
            method: method.toUpperCase(),
            path: p,
            summary: op.summary ? String(op.summary).slice(0, 140) : undefined,
            effect: method === "get" ? "read" : "write",
          });
        }
      }
    }
    assets.unshift({ id: `${ctx}/openapi`, kind: "openapi", version, specVersion, exposure: "kong", documents: openapiFiles.map((f) => `specs/${ctx}/${f}`), operations: ops });
  }
  assetsByApp.set(ctx, assets);
}

// --- 2. Applications ----------------------------------------------------------
// Non-context applications (config/applications.yaml in the backend). Purposes
// are the repos' own GitHub descriptions, shortened.
const EXTRA_APPS = [
  { id: "warehouse-console", name: "Warehouse Console", kind: "experience", domainId: "operator-experience", purpose: "React SPA shell for the micro-frontend console: Module Federation host, routing, cross-service Order Lifecycle and Operations Overview screens." },
  { id: "warehouse-ops-agent", name: "Warehouse Ops Agent", kind: "agent", domainId: "operator-experience", purpose: "Read-side, decision-support customer of the warehouse bounded contexts through their published MCP tools. Not a domain context." },
  { id: "warehouse-floor-client", name: "Warehouse Floor Client", kind: "experience", domainId: "operator-experience", purpose: "Scan-first PWA for RF guns and station screens: the first-party client for the floor-execution APIs (claim, complete, pack, stow, shift clock)." },
  { id: "storefront-bff", name: "Storefront BFF", kind: "experience", domainId: "storefront", purpose: "The only storefront edge (REST only, no events): composes the storefront contexts for storefront-web." },
  { id: "storefront-web", name: "Storefront Web", kind: "experience", domainId: "storefront", purpose: "React 19 SSR e-commerce storefront pages; talks only to storefront-bff." },
  { id: "payment-provider-simulator", name: "Payment Provider Simulator", kind: "test-double", domainId: "storefront", purpose: "Stand-in for the external payment provider used by customer-payments." },
  { id: "equipment-emulator", name: "Equipment Emulator", kind: "test-double", domainId: "wes", purpose: "Emulates the floor automation (AMR fleet, AS/RS) the warehouse-control contexts drive." },
  { id: "ecosystem", name: "Ecosystem (EventCatalog)", kind: "platform", domainId: "platform", purpose: "EventCatalog for the fleet: bounded contexts, REST APIs and CloudEvents on Kafka." },
  { id: "landing-page", name: "Landing Page", kind: "platform", domainId: "platform", purpose: "IQVO landing page: static HTML served by nginx." },
  { id: "warehouse-infra", name: "Warehouse Infra", kind: "platform", domainId: "platform", purpose: "Terraform, Helm values and cross-service analytics contract and governance docs." },
  { id: "iqvo-assets-control", name: "IQVO Assets Control", kind: "platform", domainId: "platform", purpose: "Design-time architecture registry and map of the fleet, built from the ecosystem catalog and the System Assets standard." },
];
const DOMAIN_EXTRA = {
  "operator-experience": { name: "Operator Experience", summary: "The human and agent front ends of the warehouse fleet: console, floor client and the ops agent." },
  platform: { name: "Platform", summary: "Fleet platform components: catalog, infrastructure, landing page and this registry." },
};

const titleCase = (id) => id.split("-").map((w) => (w.length <= 3 && w !== "bff" && w !== "web" ? w.toUpperCase() : w[0].toUpperCase() + w.slice(1))).join(" ");
const nameFor = (id) => ({ "amr-fleet-control": "AMR Fleet Control", "asrs-control": "AS/RS Control", "wes-work-planning": "WES Work Planning" })[id] ?? id.split("-").map((w) => w[0].toUpperCase() + w.slice(1)).join(" ");
void titleCase;

const repoInfo = (id) => {
  const dir = path.join(FLEET_DIR, id);
  if (!exists(dir)) return {};
  const commit = tryGit(dir, "rev-parse", REF)?.trim();
  const cmd = tryGit(dir, "ls-tree", "--name-only", REF, "cmd/")?.split("\n").filter(Boolean) ?? [];
  const pinsRaw = tryGit(dir, "show", `${REF}:contracts/pinned.json`);
  let pins = [];
  try {
    pins = pinsRaw ? (JSON.parse(pinsRaw).pins ?? []) : [];
  } catch {
    pins = [];
  }
  const hasWeb = tryGit(dir, "cat-file", "-e", `${REF}:web/package.json`) !== undefined;
  return { commit, cmd, pins, hasWeb };
};

const apps = [];
for (const [id, c] of Object.entries(CONTEXTS)) {
  apps.push({
    id,
    name: nameFor(id),
    kind: "bounded-context",
    domainId: c.subdomain,
    classification: c.classification,
    tier: c.tier,
    purpose: c.purpose,
    repository: `https://github.com/IQVO/${id}`,
    tags: [c.classification?.toLowerCase(), c.subdomain].filter(Boolean),
    publishes: c.topics ?? [],
    owners: ["claudioed"],
  });
}
for (const a of EXTRA_APPS) apps.push({ ...a, repository: `https://github.com/IQVO/${a.id}`, tags: [a.kind], publishes: [], owners: ["claudioed"] });
const appIds = new Set(apps.map((a) => a.id));
const info = Object.fromEntries(apps.map((a) => [a.id, repoInfo(a.id)]));

// MCP / A2A assets: from cmd/mcp, cmd/a2a presence (operations only where a
// bundle lists them).
for (const a of apps) {
  const cmd = info[a.id].cmd ?? [];
  const list = assetsByApp.get(a.id) ?? [];
  if (cmd.includes("cmd/mcp") && !list.some((x) => x.kind === "mcp")) list.push({ id: `${a.id}/mcp`, kind: "mcp", exposure: "agent-router", documents: [], operations: [] });
  if (cmd.includes("cmd/a2a") && !list.some((x) => x.kind === "a2a")) list.push({ id: `${a.id}/a2a`, kind: "a2a", exposure: "agent-router", documents: [], operations: [] });
  assetsByApp.set(a.id, list);
}

// --- 3. warehouse-planning's local bundle (declared relations) -----------------
const relations = [];
const sources = [{ kind: "ecosystem", repository: "IQVO/ecosystem", ref: "develop", commit: ecoCommit, path: "catalog.contexts.mjs" }];
const bundleDir = path.join(FLEET_DIR, "warehouse-planning/system/2.0.5");
const bundleApps = new Set();
if (fs.existsSync(bundleDir)) {
  bundleApps.add("warehouse-planning");
  const wp = apps.find((a) => a.id === "warehouse-planning");
  wp.standard = { level: "bundle", bundleVersion: "2.0.5" };
  sources.push({ kind: "system-bundle", repository: "IQVO/warehouse-planning", ref: "develop", path: "system/2.0.5", version: "2.0.5", commit: "239e306a3c7e377234f791462a7da340a2fc9920" });
  const appYaml = loadYaml(path.join(bundleDir, "application.yaml"));
  wp.description = appYaml.application?.description;
  const inter = loadYaml(path.join(bundleDir, "interactions.yaml"));
  for (const s of inter.subscriptions ?? []) {
    const producer = String(s.operation?.asset ?? "").split("/")[0];
    if (!appIds.has(producer)) continue;
    relations.push({
      id: `declared:event:${producer}->warehouse-planning:${s.id}`,
      kind: "subscription",
      technology: "event",
      from: producer,
      to: "warehouse-planning",
      operation: { assetId: s.operation.asset, operationId: s.operation.id, channel: s.operation.event?.channel, eventTypes: s.operation.event?.types },
      provenance: "declared",
      business: s.business,
      evidence: [{ repository: "IQVO/warehouse-planning", commit: "239e306a3c7e377234f791462a7da340a2fc9920", path: "system/2.0.5/interactions.yaml", note: `subscription ${s.id}` }],
    });
  }
  const prim = JSON.parse(fs.readFileSync(path.join(bundleDir, "mcp/primitives.json"), "utf8"));
  const card = JSON.parse(fs.readFileSync(path.join(bundleDir, "a2a/agent-card.json"), "utf8"));
  const list = assetsByApp.get("warehouse-planning");
  const mcp = list.find((x) => x.kind === "mcp");
  Object.assign(mcp, {
    version: "2.0.5",
    specVersion: "2025-11-25",
    documents: ["system/2.0.5/mcp/server-card.json", "system/2.0.5/mcp/primitives.json"],
    operations: [
      ...(prim.tools ?? []).map((t) => ({ id: t.name, kind: "mcp-tool", summary: String(t.description ?? "").split(". ")[0].slice(0, 140), effect: t.annotations?.readOnlyHint ? "read" : "write", authority: t.annotations?.readOnlyHint ? "L1" : "L3" })),
      ...(prim.resources ?? []).map((r) => ({ id: r.uri ?? r.name, kind: "mcp-resource", summary: r.name, effect: "read" })),
      ...(prim.prompts ?? []).map((p) => ({ id: p.name, kind: "mcp-prompt", summary: String(p.description ?? "").slice(0, 140) })),
    ],
  });
  const a2a = list.find((x) => x.kind === "a2a");
  Object.assign(a2a, { version: "2.0.5", specVersion: "1.0.0", documents: ["system/2.0.5/a2a/agent-card.json"], operations: (card.skills ?? []).map((s) => ({ id: s.id, kind: "a2a-skill", summary: s.name, effect: "read" })) });
}
for (const a of apps) a.standard ??= { level: "catalog" };

// --- 4. Derived subscriptions + dangling declarations --------------------------
const findings = [];
const addFinding = (f) => findings.push({ id: `${f.code}:${f.subjectId}${f.applicationId && f.applicationId !== f.subjectId ? `@${f.applicationId}` : ""}`, ...f });
const derivedPairs = new Map(); // key from->to:channel -> relation
for (const [type, consumers] of consumersOf) {
  const ev = produced.get(type);
  for (const [ctx, channel] of consumers) {
    if (!ev) {
      const seg = TYPE_RE.exec(type)?.[3];
      addFinding({
        code: "DANGLING_SUBSCRIPTION",
        severity: "warning",
        subjectType: "event",
        subjectId: type,
        applicationId: ctx,
        message: `${ctx} declares ${type} on ${channel}, but ${SEGMENT_TO_CTX[seg] ?? "no context"} does not publish it.`,
        evidence: [{ repository: "IQVO/ecosystem", commit: ecoCommit, path: `specs/${ctx}/asyncapi.yaml`, note: `channel ${channel}` }],
      });
      continue;
    }
    if (ev.producerId === ctx) continue;
    const key = `${ev.producerId}->${ctx}:${channel}`;
    if (!derivedPairs.has(key)) {
      derivedPairs.set(key, {
        id: `derived:event:${key}`,
        kind: "subscription",
        technology: "event",
        from: ev.producerId,
        to: ctx,
        operation: { assetId: `${ev.producerId}/asyncapi`, operationId: `publish:${channel}`, channel, eventTypes: [] },
        provenance: "derived",
        evidence: [
          { repository: "IQVO/ecosystem", commit: ecoCommit, path: `specs/${ctx}/asyncapi.yaml`, note: `consumer declares channel ${channel}` },
          { repository: "IQVO/ecosystem", commit: ecoCommit, path: "catalog.contexts.mjs", note: `${ev.producerId} owns ${channel}` },
        ],
      });
    }
    derivedPairs.get(key).operation.eventTypes.push(type);
  }
}
for (const r of derivedPairs.values()) {
  r.operation.eventTypes.sort();
  relations.push(r);
}

// --- 5. Pinned contracts --------------------------------------------------------
for (const a of apps) {
  for (const pin of info[a.id].pins ?? []) {
    const producer = String(pin.repo ?? "").replace(/^IQVO\//, "");
    if (!appIds.has(producer) || producer === a.id) continue;
    const isAsync = /asyncapi/.test(pin.path ?? "");
    const rel = isAsync
      ? { kind: "subscription", technology: "event", from: producer, to: a.id, operation: { assetId: `${producer}/asyncapi` } }
      : { kind: "interaction", technology: "rest", from: a.id, to: producer, operation: { assetId: `${producer}/openapi` } };
    const id = `pinned:${rel.technology}:${rel.from}->${rel.to}`;
    if (relations.some((r) => r.id === id)) continue;
    relations.push({ id, ...rel, provenance: "pinned", evidence: [{ repository: `IQVO/${a.id}`, commit: info[a.id].commit, path: "contracts/pinned.json", note: `pins ${pin.repo} ${pin.path} into ${pin.local}` }] });
  }
  if ((info[a.id].pins ?? []).length) sources.push({ kind: "pinned-contracts", repository: `IQVO/${a.id}`, ref: "develop", commit: info[a.id].commit, path: "contracts/pinned.json" });
}

// --- 6. Modelled interactions (fixture: flagged) --------------------------------
const OPS_AGENT_MCP = ["wes-work-planning", "fulfillment-execution", "inventory-storage", "workforce-management", "facility-layout", "warehouse-planning", "product-master", "inbound-receiving", "network-inventory-planning", "customer-ordering", "delivery-promise", "last-mile-delivery", "linehaul-transportation", "node-performance", "node-topology", "offer-availability", "order-sourcing", "shipping-and-tracking", "vendor-connectivity", "seller-inbound", "task-interleaving", "pick-face-replenishment", "process-path-management", "dock-scheduling", "yard-management"];
const agentEvidence = [{ repository: "IQVO/warehouse-ops-agent", commit: info["warehouse-ops-agent"].commit, path: "charts/warehouse-ops-agent/templates/configmap.yaml", note: "fixture: modelled from the agent's upstream endpoints" }];
const mcpToolOf = (id) => assetsByApp.get(id)?.find((x) => x.kind === "mcp")?.operations?.find((o) => o.effect === "read")?.id;
for (const to of OPS_AGENT_MCP) {
  if (!appIds.has(to)) continue;
  relations.push({
    id: `declared:mcp:warehouse-ops-agent->${to}`,
    kind: "interaction",
    technology: "mcp",
    from: "warehouse-ops-agent",
    to,
    operation: { assetId: `${to}/mcp`, operationId: mcpToolOf(to) },
    provenance: "declared",
    business: { capability: "operations.decision-support", purpose: `Read ${nameFor(to)} state for operator questions.`, criticality: "best-effort", onFailure: "degrade-answer" },
    evidence: agentEvidence,
  });
}
relations.push({
  id: "declared:a2a:warehouse-ops-agent->workforce-management",
  kind: "interaction",
  technology: "a2a",
  from: "warehouse-ops-agent",
  to: "workforce-management",
  operation: { assetId: "workforce-management/a2a" },
  provenance: "declared",
  business: { capability: "operations.decision-support", purpose: "Delegate staffing questions to the workforce agent.", criticality: "best-effort", onFailure: "degrade-answer" },
  evidence: agentEvidence,
});
relations.push({
  id: "declared:a2a:warehouse-ops-agent->warehouse-planning",
  kind: "interaction",
  technology: "a2a",
  from: "warehouse-ops-agent",
  to: "warehouse-planning",
  operation: { assetId: "warehouse-planning/a2a", operationId: "evaluate_capacity_plan" },
  provenance: "declared",
  business: { capability: "operations.decision-support", purpose: "Ask the planning agent to evaluate a capacity plan.", criticality: "best-effort", onFailure: "degrade-answer" },
  evidence: agentEvidence,
});
for (const to of ["order-management", "inventory-storage", "wes-work-planning", "fulfillment-execution"]) {
  relations.push({ id: `declared:rest:warehouse-ops-agent->${to}`, kind: "interaction", technology: "rest", from: "warehouse-ops-agent", to, operation: { assetId: `${to}/openapi` }, provenance: "declared", business: { capability: "operations.decision-support", purpose: "Read-side REST fallback for reports.", criticality: "best-effort" }, evidence: agentEvidence });
}
for (const a of apps) {
  if (a.kind !== "bounded-context" || !info[a.id].hasWeb) continue;
  relations.push({ id: `derived:rest:warehouse-console->${a.id}`, kind: "interaction", technology: "rest", from: "warehouse-console", to: a.id, operation: { assetId: `${a.id}/openapi` }, provenance: "derived", evidence: [{ repository: `IQVO/${a.id}`, commit: info[a.id].commit, path: "web/", note: "fixture: the context's MFE remote is mounted by the console and calls its API" }] });
}
for (const to of ["fulfillment-execution", "inventory-storage", "workforce-management"]) {
  relations.push({ id: `derived:rest:warehouse-floor-client->${to}`, kind: "interaction", technology: "rest", from: "warehouse-floor-client", to, operation: { assetId: `${to}/openapi` }, provenance: "derived", evidence: [{ repository: "IQVO/warehouse-floor-client", commit: info["warehouse-floor-client"].commit, path: "src/", note: "fixture: floor-execution API client" }] });
}
relations.push({ id: "derived:rest:customer-payments->payment-provider-simulator", kind: "interaction", technology: "rest", from: "customer-payments", to: "payment-provider-simulator", operation: { assetId: "payment-provider-simulator/openapi" }, provenance: "derived", evidence: [{ repository: "IQVO/customer-payments", commit: info["customer-payments"].commit, path: "internal/adapters/outbound", note: "fixture: payment provider client" }] });
if (relations.some((r) => r.from === "warehouse-ops-agent")) sources.push({ kind: "pushed-bundle", repository: "IQVO/warehouse-ops-agent", version: "0.0.0-fixture", path: "system/0.0.0-fixture" });

// --- 7. Events, findings --------------------------------------------------------
const domainOf = Object.fromEntries(apps.map((a) => [a.id, a.domainId]));
const events = [...produced.values()]
  .map((e) => {
    const consumerIds = [...(consumersOf.get(e.type)?.keys() ?? [])].filter((c) => c !== e.producerId).sort();
    const reason = e.reason || (typeof allowlist[e.type] === "string" ? allowlist[e.type].trim() : undefined);
    return {
      type: e.type,
      name: e.name,
      entity: e.entity,
      domainId: domainOf[e.producerId],
      producerId: e.producerId,
      channel: e.channel,
      stream: e.stream,
      consumerIds,
      ...(reason && consumerIds.length === 0 ? { noConsumerReason: reason } : {}),
      ...(e.summary ? { summary: String(e.summary).slice(0, 160) } : {}),
      ...(e.version ? { version: e.version } : {}),
      ...(e.description ? { description: e.description } : {}),
      ...(e.schema ? { schema: e.schema } : {}),
    };
  })
  .sort((a, b) => a.type.localeCompare(b.type));

for (const e of events) {
  if (e.stream !== "events" || e.consumerIds.length) continue;
  addFinding(
    e.noConsumerReason
      ? { code: "ORPHAN_EVENT_REASONED", severity: "info", subjectType: "event", subjectId: e.type, applicationId: e.producerId, message: `${e.name} has no consumer; reason: ${e.noConsumerReason.slice(0, 140)}`, evidence: [{ repository: "IQVO/ecosystem", commit: ecoCommit, path: `specs/${e.producerId}/asyncapi.yaml` }] }
      : { code: "ORPHAN_EVENT", severity: "warning", subjectType: "event", subjectId: e.type, applicationId: e.producerId, message: `${e.name} on ${e.channel} has no consumer and no written reason.`, evidence: [{ repository: "IQVO/ecosystem", commit: ecoCommit, path: `specs/${e.producerId}/asyncapi.yaml` }] },
  );
}
const orgOf = (appId) => (SUBDOMAINS[domainOf[appId]]?.typeOrg ?? (["wms", "wes"].includes(domainOf[appId]) ? "warehouse" : undefined));
for (const r of relations) {
  if (r.technology === "event" && orgOf(r.from) && orgOf(r.to) && orgOf(r.from) !== orgOf(r.to)) {
    addFinding({ code: "CROSS_ORG_EVENT", severity: "error", subjectType: "relation", subjectId: r.id, applicationId: r.to, message: `${r.to} (${orgOf(r.to)}) consumes ${r.from}'s ${orgOf(r.from)} topic${r.operation.channel ? ` ${r.operation.channel}` : ""}.`, evidence: r.evidence });
  }
  if (["rest", "mcp", "a2a"].includes(r.technology) && ["process-path-management", "labor-performance"].includes(r.from)) {
    addFinding({ code: "FORBIDDEN_SIBLING_CALL", severity: "error", subjectType: "relation", subjectId: r.id, applicationId: r.from, message: `${r.from} calls ${r.to} over ${r.technology} (C-5 forbids sibling calls).`, evidence: r.evidence });
  }
  if (r.provenance === "pinned" && r.technology === "rest" && bundleApps.has(r.from) && !relations.some((d) => d.provenance === "declared" && d.from === r.from && d.to === r.to && d.technology === "rest")) {
    addFinding({ code: "UNDECLARED_DEPENDENCY", severity: "info", subjectType: "relation", subjectId: r.id, applicationId: r.from, message: `${r.from} pins ${r.to}'s OpenAPI but its bundle declares no call to it.`, evidence: r.evidence });
  }
}
for (const a of apps) {
  if (a.standard.level === "bundle") continue;
  addFinding({ code: "MISSING_BUNDLE", severity: "info", subjectType: "application", subjectId: a.id, applicationId: a.id, message: `${a.id} has no system/<version>/ bundle on develop; described by the ecosystem catalog only.`, evidence: [{ repository: `IQVO/${a.id}`, commit: info[a.id].commit, path: "system/", note: "absent" }] });
}

// --- 8. Domains + snapshots -------------------------------------------------------
const domains = [
  ...Object.entries(SUBDOMAINS).map(([id, d]) => ({ id, name: d.name, summary: d.summary, description: d.description, typeOrg: d.typeOrg ?? "warehouse" })),
  ...Object.entries(DOMAIN_EXTRA).map(([id, d]) => ({ id, ...d })),
];

// History: the latest snapshot is the full landscape; older ones are subsets,
// so the diff screen has real adds/removes to show.
const iso = (d) => d.toISOString().replace(/\.\d{3}Z$/, "Z");
const at = (h) => new Date(Date.UTC(2026, 10, 28, 17, 0, 0) - h * 3600_000);
const snapshotsMeta = [
  { id: "snap-0007", status: "importing", requestedAt: iso(at(0.05)), startedAt: iso(at(0.04)) },
  { id: "snap-0006", status: "completed", requestedAt: iso(at(1.2)), startedAt: iso(at(1.19)), completedAt: iso(at(1.15)) },
  { id: "snap-0005", status: "completed", requestedAt: iso(at(25)), startedAt: iso(at(24.99)), completedAt: iso(at(24.95)), exclude: { apps: ["iqvo-assets-control"], bundles: ["warehouse-planning"] } },
  { id: "snap-0004", status: "failed", requestedAt: iso(at(49)), startedAt: iso(at(48.99)), failureReason: "github: GET https://api.github.com/repos/IQVO/ecosystem/tarball/develop: 403 rate limit exceeded (set GITHUB_TOKEN)" },
  { id: "snap-0003", status: "completed", requestedAt: iso(at(73)), startedAt: iso(at(72.99)), completedAt: iso(at(72.9)), exclude: { apps: ["iqvo-assets-control", "yard-management", "dock-scheduling"], bundles: ["warehouse-planning"], relationsFrom: ["warehouse-ops-agent"] } },
];
for (const s of snapshotsMeta) {
  if (!s.exclude) continue;
  const { apps: xa = [], bundles = [], relationsFrom = [] } = s.exclude;
  s.exclude.relations = relations
    .filter((r) => xa.includes(r.from) || xa.includes(r.to) || relationsFrom.includes(r.from) || (r.provenance === "declared" && (bundles.includes(r.to) || bundles.includes(r.from)) && r.from !== "warehouse-ops-agent"))
    .map((r) => r.id);
}

const fixtures = {
  generatedFrom: { ecosystem: { repository: "IQVO/ecosystem", ref: REF, commit: ecoCommit }, note: "Generated by web/scripts/build-fixtures.mjs from the real fleet sources; dev-only mock data." },
  sources,
  snapshots: snapshotsMeta,
  domains,
  applications: apps.map(({ publishes, ...a }) => ({ ...a, publishes, assets: assetsByApp.get(a.id) ?? [] })),
  events,
  relations,
  findings,
};
fs.mkdirSync(path.dirname(OUT), { recursive: true });
fs.writeFileSync(OUT, `${JSON.stringify(fixtures)}\n`);
fs.rmSync(tmp, { recursive: true, force: true });
const by = (xs, f) => xs.reduce((m, x) => ((m[f(x)] = (m[f(x)] ?? 0) + 1), m), {});
console.log(
  JSON.stringify(
    {
      out: path.relative(process.cwd(), OUT),
      bytes: fs.statSync(OUT).size,
      domains: domains.length,
      applications: apps.length,
      events: events.length,
      relations: by(relations, (r) => `${r.technology}/${r.provenance}`),
      findings: by(findings, (f) => f.code),
    },
    null,
    1,
  ),
);
