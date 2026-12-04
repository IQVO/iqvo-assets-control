// The mock re-projects lenses, focus, Resources tables, impact and search from
// the recorded relationship graph. These tests hold it to the REAL backend's
// answers recorded by scripts/build-fixtures.mjs (fixtures.probes), so mock
// mode and the screen tests see what the API would answer.
import { describe, expect, it } from "vitest";
import fixtures from "./fixtures.json";
import { Landscape, type Fixtures } from "./landscape";

type Probes = {
  lens: Record<string, { nodes: number; edges: number }>;
  focus: { query: { lens: string; focus: string; depth: number }; nodes: string[]; edges: number; breadcrumb: string[] };
  resources: Record<string, string[]>;
  impact: Record<string, string[]>;
  search: { q: string; ids: string[] };
};
const fx = fixtures as unknown as Fixtures & { probes: Probes };
const land = new Landscape(fx);

describe("mock landscape parity with the recorded backend", () => {
  it.each(Object.entries(fx.probes.lens))("lens %s has the real node and edge counts", (k, want) => {
    const [lens, detail] = k.split("|");
    const g = land.graph({ lens, detail: detail === "all" ? -1 : detail ? Number(detail) : 0 });
    expect({ nodes: g.nodes.length, edges: g.edges.length }).toEqual(want);
  });

  it("focus + depth keeps the real neighbourhood and breadcrumb", () => {
    const { query, nodes, edges, breadcrumb } = fx.probes.focus;
    const g = land.graph(query);
    expect(g.nodes.map((n) => n.id).sort()).toEqual(nodes);
    expect(g.edges.length).toBe(edges);
    expect((g.breadcrumb ?? []).map((r) => `${r.type}:${r.id}`)).toEqual(breadcrumb);
  });

  it.each(Object.entries(fx.probes.resources))("Resources table of %s", (target, want) => {
    const i = target.indexOf(":");
    const t = land.resources(target.slice(0, i), target.slice(i + 1));
    expect(t.items.map((x) => `${x.relationship}|${x.direction}|${x.resource.type}:${x.resource.id}`).sort()).toEqual(want);
  });

  it.each(Object.entries(fx.probes.impact))("impact of %s", (target, want) => {
    const im = land.impact(target, 3);
    expect(im.affected.map((a) => `${a.distance}:${a.resource.id}`).sort()).toEqual(want);
  });

  it("search orders exact, prefix, then contains", () => {
    // journeys (ADR 0012) were added to the fixtures after this probe was recorded: compare without them
    const recordedJourneys = fx.probes.search.ids.some((id) => id.startsWith("journey:"));
    const got = land.search(fx.probes.search.q).map((h) => `${h.type}:${h.id}`);
    expect(recordedJourneys ? got : got.filter((id) => !id.startsWith("journey:"))).toEqual(fx.probes.search.ids);
  });
});
