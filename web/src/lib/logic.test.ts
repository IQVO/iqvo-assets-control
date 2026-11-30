import { describe, expect, it } from "vitest";
import type { Flow, ResourcesRow } from "../api/types";
import { filterRows } from "../components/ResourcesTable";
import fixtures from "../mocks/fixtures.json";
import { Landscape, type Fixtures } from "../mocks/landscape";
import { actorLabel, advance, back, canvasHeight, fitZoom, groupSteps, MIN_ZOOM, ordered, owningIndex, pickDirection, roots, startWalk, stepHeight } from "./flow";
import { apiParams, DEFAULT_CAP, readView, writeView } from "./graphState";

const land = new Landscape(fixtures as unknown as Fixtures);

describe("graph URL state", () => {
  it("defaults to the systems lens at detail 1 and round-trips", () => {
    const v = readView(new URLSearchParams(""));
    expect(v).toMatchObject({ lens: "systems", detail: "1", depth: 1, mode: "map", cap: DEFAULT_CAP, rest: "hide", hide: [], kinds: [] });
    const sp = writeView({ ...v, lens: "services", detail: "2", focus: "service:x", depth: 2, prov: ["declared"] }, new URLSearchParams("snapshot=s1"));
    expect(sp.toString()).toBe("snapshot=s1&lens=services&detail=2&focus=service%3Ax&depth=2&provenance=declared");
    expect(readView(sp)).toMatchObject({ lens: "services", detail: "2", focus: "service:x", depth: 2, prov: ["declared"] });
    expect(apiParams(readView(sp))).toMatchObject({ lens: "services", detail: "2", focus: "service:x", depth: 2, provenance: "declared" });
  });
  it("a one-layer lens has no detail control", () => {
    expect(readView(new URLSearchParams("lens=message-flow&detail=2")).detail).toBe("all");
  });
});

describe("Resources table rows", () => {
  const rows = land.resources("system", "inventory-storage").items;
  it("filters by direction and type and searches names and ids", () => {
    const sort = { key: "relationship" as const, dir: 1 as const };
    expect(filterRows(rows, { dir: "inbound", types: [], q: "" }, sort).every((r: ResourcesRow) => r.direction === "inbound")).toBe(true);
    expect(filterRows(rows, { dir: "all", types: ["service"], q: "" }, sort).map((r) => r.relationship)).toEqual(["Contains"]); // one service per bounded context (ADR 0009)
    expect(filterRows(rows, { dir: "all", types: ["service"], q: "inventory-storage" }, sort)).toHaveLength(1);
    expect(filterRows(rows, { dir: "all", types: ["service"], q: "inventory-storage-api" }, sort)).toHaveLength(0);
  });
});

describe("flows", () => {
  const fx = fixtures as unknown as Fixtures;
  const branching = fx.flows.find((f) => f.id === "exception-on-silence") as Flow;
  const sweep = "Shipping And Tracking runs schedule silence-sweep";
  it("orders steps from the entry points and walks a branch", () => {
    expect(roots(branching).map((s) => s.title)).toEqual([sweep]);
    expect(ordered(branching)[0].title).toBe(sweep);
    let w = startWalk(roots(branching)[0].id);
    w = advance(branching, { ...w, choice: 1 });
    expect(w.path).toHaveLength(2);
    expect(w.path[1]).toBe(branching.steps.find((s) => s.title === sweep)!.next[1].stepId);
    expect(advance(branching, w)).toEqual(w); // end of the flow
    expect(back(w).path).toHaveLength(1);
  });
  it("derived steps read in business language, one per fact, with the real actor", () => {
    const f = fx.flows.find((x) => x.id === "problem-solve-intake") as Flow;
    const titles = f.steps.map((s) => s.title);
    expect(new Set(titles).size).toBe(titles.length);
    expect(titles).toContain("Exception Management publishes ExceptionOpened");
    expect(titles.filter((t) => t.startsWith("Exception Management handles ")).length).toBe(roots(f).length);
    expect(f.steps.every((s) => !s.actor || s.actor.name !== "system")).toBe(true);
    expect(actorLabel(f.steps[0])).toBeUndefined(); // "<System> publishes ...": the title already names it
    expect(actorLabel({ id: "x", title: "A client calls x", next: [], actor: { kind: "system", name: "Kaller" } })).toBe("Kaller");
    expect(actorLabel({ id: "x", title: "x", next: [], actor: { kind: "human", name: "floor-lead" } })).toBe("person: floor-lead");
    expect(actorLabel({ id: "x", title: "x", next: [] })).toBeUndefined();
  });
  it("groups a step by the system that performs it, a person's or an agent's step as External", () => {
    const owning = owningIndex(fx.messages, fx.systems);
    const f = fx.flows.find((x) => x.id === "problem-solve-intake") as Flow;
    const handle = f.steps.find((s) => s.title.startsWith("Exception Management handles "))!;
    expect(handle.resource!.type).toBe("event");
    expect(groupSteps(f, "system", owning).get(handle.id)?.key).toBe("g:system:exception-management");
    expect(groupSteps(f, "domain-system", owning).get(handle.id)?.parent?.key).toMatch(/^g:domain:/);
    expect(groupSteps(f, "team", owning).get(handle.id)?.key).toMatch(/^g:team:/);
    const h = fx.flows.find((x) => x.steps.some((s) => s.actor?.kind === "human")) as Flow;
    const person = h.steps.find((s) => s.actor?.kind === "human")!;
    expect(groupSteps(h, "system", owning).get(person.id)?.label).toBe("External");
    expect(groupSteps(h, "none", owning).size).toBe(0);
  });
  it("sizes the diagram for reading: top to bottom unless too wide, never below the readable zoom", () => {
    expect(pickDirection(1000, { w: 600 }, { w: 300 })).toBe("TB"); // fits: stays top to bottom
    expect(pickDirection(1000, { w: 3600 }, { w: 700 })).toBe("LR"); // 17 entry points side by side
    expect(pickDirection(1000, { w: 3600 }, { w: 4000 })).toBe("TB");
    expect(fitZoom(1000, 3600)).toBe(MIN_ZOOM);
    expect(fitZoom(1000, 200)).toBe(1.1);
    expect(fitZoom(1056, 1000)).toBe(1);
    expect(canvasHeight(100, 1)).toBe(300);
    expect(canvasHeight(5000, 1)).toBe(2000);
    expect(canvasHeight(5000, 1, true)).toBe(640);
    expect(canvasHeight(600, 1)).toBe(656);
    expect(stepHeight("short")).toBe(50);
    expect(stepHeight("x".repeat(100))).toBe(84);
  });
});
