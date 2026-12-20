// MSW request handlers for mock mode (browser) and tests (node). They answer
// `${apiBaseUrl}/v1/...` as apis/openapi.yaml describes, from the recorded
// real landscape (landscape.ts).
import { delay, http, HttpResponse } from "msw";
import type { Snapshot } from "../api/types";
import { agentHandlers, type AgentFixtures } from "./agents";
import { withDependencyMessages } from "./dependencyMessages";
import { Landscape, ProblemError, type Fixtures } from "./landscape";
import { withMessageSpecs } from "./messageSpecs";
import { decisionText, sampleDecisions } from "./decisions";
import { specificationBody, specificationRefs } from "./specs";

export type MockScenario = "normal" | "empty" | "error" | "slow";

const problem = (status: number, code: string, title: string, detail?: string) =>
  HttpResponse.json({ type: "about:blank", title, status, code, detail }, { status, headers: { "Content-Type": "application/problem+json" } });

type Ctx = { url: URL; params: Record<string, string | readonly string[] | undefined> };

export function createHandlers(recorded: Fixtures, opts: { base?: string; scenario?: () => MockScenario; agents?: AgentFixtures; a2aBase?: string } = {}) {
  const fx = withMessageSpecs(withDependencyMessages(recorded)); // fixtures recorded before SystemRelationship.messages and Message.spec
  // ADR 0009: a per-interface service id of v1 (`<ctx>-api`) -> the service whose interface it is
  const legacy = new Map(fx.services.flatMap((s) => (s.interfaces ?? []).filter((i) => i.id !== s.id).map((i) => [i.id, s.id] as const)));
  const IFACE_OF_KIND: Record<string, string> = { api: "rest", events: "events", mcp: "mcp", a2a: "a2a", web: "web", worker: "worker" };
  const kindIs = (s: Fixtures["services"][number], k?: string) => !k || s.kind === k || !!s.interfaces?.some((i) => i.kind === (IFACE_OF_KIND[k] ?? k));
  // journeys (ADR 0012): every flow names the journeys a stage of which names it (recordings made
  // before journeys have neither, and answer an empty list like the backend on an old snapshot)
  const journeys = fx.journeys ?? [];
  const flows = fx.flows.map((f) => ({ ...f, journeys: journeys.filter((j) => j.stages.some((s) => s.flows.some((x) => x.id === f.id))).map((j) => ({ type: "journey" as const, id: j.id, name: j.name })) }));
  const base = (opts.base ?? "/api/iqvo-assets-control").replace(/\/$/, "");
  const scenario = opts.scenario ?? (() => "normal");
  let land: Landscape | undefined;
  const L = () => (land ??= new Landscape(fx));
  const queued: Snapshot[] = [];

  const route = (fn: (c: Ctx) => unknown, needsSnapshot = true) =>
    async ({ request, params }: { request: Request; params: Ctx["params"] }) => {
      const s = scenario();
      await delay(s === "slow" ? 1500 : 30);
      if (s === "error") return problem(503, "dependency-unavailable", "Service unavailable", "The landscape store is not reachable (mock error scenario).");
      const url = new URL(request.url);
      if (needsSnapshot && s === "empty") return problem(404, "snapshot-not-found", "No completed snapshot", "no snapshot has completed yet: request an import");
      if (needsSnapshot) {
        const snap = url.searchParams.get("snapshot");
        if (snap && snap !== "latest" && !fx.snapshots.some((x) => x.id === snap && x.status === "completed")) return problem(404, "snapshot-not-found", "Snapshot not found", `snapshot ${snap} is unknown or not completed`);
      }
      try {
        const out = fn({ url, params });
        return out instanceof Response ? out : HttpResponse.json(out as object);
      } catch (e) {
        if (e instanceof ProblemError) return problem(e.status, e.code, e.status === 404 ? "Not found" : "Bad request", e.detail);
        throw e;
      }
    };
  const q = (c: Ctx, k: string) => c.url.searchParams.get(k) || undefined;
  const p = (c: Ctx, k: string) => decodeURIComponent(String(c.params[k] ?? ""));
  const csv = (c: Ctx, k: string) => (q(c, k) ?? "").split(",").filter(Boolean);
  const snapRef = (c: Ctx) => {
    const id = q(c, "snapshot");
    const s = id && id !== "latest" ? fx.snapshots.find((x) => x.id === id) : undefined;
    return s ? { id: s.id, completedAt: s.completedAt ?? "", sources: s.sources } : fx.snapshot;
  };
  const list = (c: Ctx, items: unknown[]) => ({ snapshot: snapRef(c), items });
  const one = <T extends { id: string }>(xs: T[], what: string, c: Ctx, k = "id") => {
    const id = p(c, k);
    const x = xs.find((i) => i.id === id);
    if (!x) throw new ProblemError(404, `${what}-not-found`, `${what} ${id} is not in the snapshot`);
    return x;
  };
  const like = (term: string | undefined, ...fields: (string | undefined)[]) => !term || fields.some((f) => f?.toLowerCase().includes(term.toLowerCase()));

  return [
    http.get(`${base}/healthz`, () => HttpResponse.json({ status: "ok" })),
    http.get(`${base}/v1/snapshots`, route(() => ({ items: scenario() === "empty" ? queued : [...queued, ...fx.snapshots] }), false)),
    http.post(
      `${base}/v1/snapshots`,
      route(() => {
        const s: Snapshot = { id: `mock-${Date.now()}`, status: "pending", requestedAt: new Date().toISOString(), sources: [] };
        queued.unshift(s);
        return HttpResponse.json(s, { status: 202, headers: { Location: `${base}/v1/snapshots/${s.id}` } });
      }, false),
    ),
    http.get(
      `${base}/v1/snapshots/:id/diff`,
      route((c) => {
        const d = fx.diff;
        if (!d || p(c, "id") !== d.to.id) throw new ProblemError(404, "snapshot-not-found", "the mock recorded one diff: the latest snapshot against the previous one");
        return d;
      }, false),
    ),
    http.get(
      `${base}/v1/snapshots/:id`,
      route((c) => {
        const s = [...queued, ...fx.snapshots].find((x) => x.id === p(c, "id"));
        if (!s) throw new ProblemError(404, "snapshot-not-found", `snapshot ${p(c, "id")} is unknown`);
        return s;
      }, false),
    ),
    http.get(`${base}/v1/domains`, route((c) => list(c, fx.domains))),
    http.get(`${base}/v1/domains/:id`, route((c) => one(fx.domains, "domain", c))),
    http.get(
      `${base}/v1/systems`,
      route((c) => list(c, fx.systems.filter((s) => (!q(c, "domain") || s.domain.id === q(c, "domain") || s.subdomain?.id === q(c, "domain")) && (!q(c, "scope") || s.scope === q(c, "scope")) && like(q(c, "q"), s.id, s.name, s.summary)))),
    ),
    http.get(`${base}/v1/systems/:id`, route((c) => one(fx.systems, "system", c))),
    http.get(
      `${base}/v1/systems/:id/specifications`,
      route((c) => list(c, specificationRefs(one(fx.systems, "system", c).id))),
    ),
    http.get(
      `${base}/v1/systems/:id/specifications/:kind`,
      route((c) => {
        const sys = one(fx.systems, "system", c).id;
        const body = specificationBody(sys, p(c, "kind"));
        if (body === undefined) throw new ProblemError(404, "specification-not-found", `system ${sys} publishes no ${p(c, "kind")} document`);
        return body;
      }),
    ),
    http.get(
      `${base}/v1/services`,
      route((c) => list(c, fx.services.filter((s) => (!q(c, "system") || s.system.id === q(c, "system")) && (!q(c, "domain") || s.domain.id === q(c, "domain")) && kindIs(s, q(c, "kind"))))),
    ),
    // a per-interface id of v1 (`<ctx>-api`) answers what a client gets after following the API's
    // 301 to the service (Deprecation + Sunset, ADR 0006)
    http.get(
      `${base}/v1/services/:id`,
      route((c) => {
        const to = legacy.get(p(c, "id"));
        if (!to) return one(fx.services, "service", c);
        return HttpResponse.json(fx.services.find((s) => s.id === to) as object, { headers: { Deprecation: "true", Sunset: "Tue, 01 Jun 2027 00:00:00 GMT", Link: `<${base}/v1/services/${to}>; rel="successor-version"` } });
      }),
    ),
    http.get(
      `${base}/v1/services/:id/interfaces`,
      route((c) => {
        const s = one(fx.services, "service", c);
        return { ...list(c, s.interfaces ?? []), service: { type: "service", id: s.id, name: s.name, version: s.version } };
      }),
    ),
    http.get(`${base}/v1/services/:id/containers`, route((c) => list(c, fx.containers.filter((x) => x.service.id === one(fx.services, "service", c).id)))),
    http.get(
      `${base}/v1/containers`,
      route((c) => list(c, fx.containers.filter((x) => (!q(c, "system") || x.system.id === q(c, "system")) && (!q(c, "service") || x.service.id === q(c, "service")) && (!q(c, "kind") || x.kind === q(c, "kind"))))),
    ),
    http.get(`${base}/v1/containers/:id`, route((c) => one(fx.containers, "container", c))),
    http.get(
      `${base}/v1/messages`,
      route((c) =>
        list(
          c,
          fx.messages.filter(
            (m) =>
              (!q(c, "kind") || m.kind === q(c, "kind")) &&
              (!q(c, "domain") || m.domain.id === q(c, "domain")) &&
              (!q(c, "system") || m.system.id === q(c, "system")) &&
              (!q(c, "service") || m.service.id === q(c, "service")) &&
              (!q(c, "channel") || m.channels.some((x) => x.id === q(c, "channel"))) &&
              like(q(c, "q"), m.id, m.name, m.summary),
          ),
        ),
      ),
    ),
    http.get(
      `${base}/v1/messages/:id`,
      route((c) => {
        const m = one(fx.messages, "message", c);
        const v = q(c, "version");
        if (v && !m.versions.includes(v)) throw new ProblemError(404, "message-not-found", `message ${m.id} has no version ${v}`);
        const schema = fx.schemas[m.id];
        return schema ? { ...m, schema } : m;
      }),
    ),
    http.get(`${base}/v1/channels`, route((c) => list(c, fx.channels))),
    http.get(
      `${base}/v1/channels/:id`,
      route((c) => {
        const id = p(c, "id");
        const ch = fx.channels.find((x) => x.id === id || x.address === id);
        if (!ch) throw new ProblemError(404, "channel-not-found", `channel ${id} is not in the snapshot`);
        return ch;
      }),
    ),
    http.get(`${base}/v1/flows`, route((c) => list(c, flows))),
    http.get(`${base}/v1/flows/:id`, route((c) => one(flows, "flow", c))),
    http.get(`${base}/v1/journeys`, route((c) => list(c, journeys))),
    http.get(`${base}/v1/journeys/:journeyId`, route((c) => one(journeys, "journey", c, "journeyId"))),
    http.get(`${base}/v1/entities`, route((c) => list(c, fx.entities))),
    http.get(`${base}/v1/entities/:id`, route((c) => one(fx.entities, "entity", c))),
    http.get(`${base}/v1/owners`, route((c) => list(c, fx.owners))),
    http.get(`${base}/v1/owners/:id`, route((c) => one(fx.owners, "owner", c))),
    http.get(`${base}/v1/resources/:type/:id`, route((c) => ({ ...L().resources(p(c, "type"), p(c, "id")), snapshot: snapRef(c) }))),
    http.get(
      `${base}/v1/graph`,
      route((c) => {
        const detail = q(c, "detail");
        const depth = Number(q(c, "depth") ?? 1);
        if (!(depth >= 1 && depth <= 3)) throw new ProblemError(400, "invalid-parameter", "depth must be 1..3");
        const g = L().graph({ lens: q(c, "lens"), focus: q(c, "focus"), depth, detail: detail === "all" ? -1 : detail ? Number(detail) : 0, types: csv(c, "types"), provenances: csv(c, "provenance"), streams: csv(c, "streams") });
        return { ...g, snapshot: snapRef(c) };
      }),
    ),
    http.get(`${base}/v1/context-map`, route((c) => ({ ...L().contextMap(q(c, "system") ?? ""), snapshot: snapRef(c) }))),
    http.get(`${base}/v1/impact`, route((c) => ({ ...L().impact(q(c, "target") ?? "", Number(q(c, "depth") ?? 3)), snapshot: snapRef(c) }))),
    http.get(
      `${base}/v1/findings`,
      route((c) => list(c, fx.findings.filter((f) => (!q(c, "severity") || q(c, "severity")!.split(",").includes(f.severity)) && (!q(c, "code") || f.code === q(c, "code")) && (!q(c, "system") || f.system?.id === q(c, "system"))))),
    ),
    http.get(`${base}/v1/search`, route((c) => list(c, L().search(q(c, "q") ?? "")))),
    // ADR 0016 decision records (a compact sample set, src/mocks/decisions.ts)
    http.get(
      `${base}/v1/decisions`,
      route((c) =>
        list(
          c,
          sampleDecisions.filter(
            (x) =>
              (!q(c, "system") || x.system?.id === q(c, "system")) &&
              (!q(c, "collection") || x.collection === q(c, "collection")) &&
              (!q(c, "scope") || x.scope === q(c, "scope")) &&
              (!q(c, "status") || x.status === q(c, "status")) &&
              like(q(c, "q"), x.id, x.title, x.summary),
          ),
        ),
      ),
    ),
    http.get(`${base}/v1/decisions/:id`, route((c) => one(sampleDecisions, "decision", c))),
    http.get(
      `${base}/v1/decisions/:id/text`,
      route((c) => {
        const body = decisionText(one(sampleDecisions, "decision", c).id);
        return new Response(body, { headers: { "Content-Type": "text/markdown; charset=utf-8" } });
      }),
    ),
    // ADR 0010 agent surfaces (recorded separately, src/mocks/agents.json) and the Agent console's edge (ADR 0014)
    http.get(`${base}/v1/agent-surfaces`, route((c) => list(c, (opts.agents?.surfaces.items ?? []).filter((s) => !q(c, "kind") || s.kind === q(c, "kind"))))),
    ...(opts.agents && opts.a2aBase ? agentHandlers(opts.agents, opts.a2aBase) : []),
  ];
}
