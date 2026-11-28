// MSW request handlers for mock mode (browser) and tests (node). They answer
// `${apiBaseUrl}/v1/...` exactly as the contract in plan section 5 describes.
import { delay, http, HttpResponse } from "msw";
import { MockBackend, ProblemError, type Fixtures } from "./landscape";

export type MockScenario = "normal" | "empty" | "error" | "slow";

const problem = (status: number, title: string, detail?: string) =>
  HttpResponse.json({ type: "about:blank", title, status, detail }, { status, headers: { "Content-Type": "application/problem+json" } });

export function createHandlers(fx: Fixtures, opts: { base?: string; scenario?: () => MockScenario } = {}) {
  const base = (opts.base ?? "/api/iqvo-assets-control").replace(/\/$/, "");
  const scenario = opts.scenario ?? (() => "normal");
  const backends: Record<"normal" | "empty", MockBackend> = {
    normal: new MockBackend(fx),
    empty: new MockBackend({ ...fx, snapshots: [] }),
  };

  type Ctx = { url: URL; params: Record<string, string | readonly string[] | undefined> };
  const route = <T>(fn: (b: MockBackend, c: Ctx) => T | Response, status = 200) =>
    async ({ request, params }: { request: Request; params: Record<string, string | readonly string[] | undefined> }) => {
      const s = scenario();
      if (s === "slow") await delay(1200);
      else await delay(40);
      if (s === "error") return problem(503, "Service unavailable", "The landscape store is not reachable (mock error scenario).");
      const b = backends[s === "empty" ? "empty" : "normal"];
      try {
        const out = fn(b, { url: new URL(request.url), params });
        if (out instanceof Response) return out;
        return HttpResponse.json(out as object, { status });
      } catch (e) {
        if (e instanceof ProblemError) return problem(e.problem.status ?? 500, e.problem.title, e.problem.detail);
        throw e;
      }
    };
  const q = (c: Ctx, k: string) => c.url.searchParams.get(k);
  const land = (b: MockBackend, c: Ctx) => b.landscape(q(c, "snapshot"));
  const list = <T>(b: MockBackend, c: Ctx, items: (l: ReturnType<MockBackend["landscape"]>) => T[]) => {
    const l = land(b, c);
    return { snapshot: l.ref, items: items(l) };
  };
  const p = (c: Ctx, k: string) => decodeURIComponent(String(c.params[k] ?? ""));

  return [
    http.get(`${base}/healthz`, () => HttpResponse.text("ok")),
    http.get(`${base}/v1/snapshots`, route((b) => b.listSnapshots())),
    http.post(
      `${base}/v1/snapshots`,
      route((b) => {
        const s = b.requestImport();
        return HttpResponse.json(s, { status: 202, headers: { Location: `${base}/v1/snapshots/${s.id}` } });
      }),
    ),
    http.get(`${base}/v1/snapshots/:id/diff`, route((b, c) => b.diff(p(c, "id"), q(c, "against") ?? "previous"))),
    http.get(`${base}/v1/snapshots/:id`, route((b, c) => b.snapshot(p(c, "id")))),
    http.get(`${base}/v1/domains`, route((b, c) => list(b, c, (l) => b.domains(l)))),
    http.get(`${base}/v1/domains/:id`, route((b, c) => b.domain(land(b, c), p(c, "id")))),
    http.get(`${base}/v1/applications`, route((b, c) => list(b, c, (l) => b.applications(l, { domain: q(c, "domain"), kind: q(c, "kind"), q: q(c, "q") })))),
    http.get(`${base}/v1/applications/:id`, route((b, c) => b.application(land(b, c), p(c, "id")))),
    http.get(`${base}/v1/events`, route((b, c) => list(b, c, (l) => b.events(l, { domain: q(c, "domain"), producer: q(c, "producer"), consumer: q(c, "consumer"), stream: q(c, "stream"), q: q(c, "q") })))),
    http.get(`${base}/v1/events/:type`, route((b, c) => b.event(land(b, c), p(c, "type")))),
    http.get(`${base}/v1/relations`, route((b, c) => list(b, c, (l) => b.relations(l, { from: q(c, "from"), to: q(c, "to"), technology: q(c, "technology"), provenance: q(c, "provenance") })))),
    http.get(
      `${base}/v1/graph`,
      route((b, c) => b.graph(land(b, c), { granularity: q(c, "granularity"), technology: q(c, "technology"), domain: q(c, "domain"), focus: q(c, "focus"), depth: q(c, "depth"), provenance: q(c, "provenance"), streams: q(c, "streams") })),
    ),
    http.get(`${base}/v1/impact`, route((b, c) => b.impact(land(b, c), q(c, "target") ?? "", q(c, "depth")))),
    http.get(`${base}/v1/findings`, route((b, c) => list(b, c, (l) => b.findings(l, { severity: q(c, "severity"), code: q(c, "code"), application: q(c, "application") })))),
    http.get(`${base}/v1/search`, route((b, c) => list(b, c, (l) => b.search(l, q(c, "q") ?? "")))),
  ];
}
