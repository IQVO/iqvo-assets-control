import { describe, expect, it } from "vitest";
import fixtures from "../mocks/fixtures.json";
import { toContract } from "../mocks/contract";
import { Landscape, type Fixtures } from "../mocks/landscape";
import { withContainers } from "./graphContainers";
import { edgeKind, viewModel } from "./graphModel";
import { readView, writeView } from "./graphState";
import { CONTAINER_STYLE, EDGE_STYLE } from "./graphTheme";
import { C } from "./theme";

const fx = toContract(fixtures as unknown as Fixtures);
const land = new Landscape(fx as unknown as Fixtures);

describe("services lens container level (ADR 0009)", () => {
  const g = land.graph({ lens: "services", detail: 1 });

  it("expands one service into its containers, nested under it, joined by one runs edge each", () => {
    const out = withContainers(g, fx.containers, ["facility-layout"]);
    const mine = fx.containers.filter((c) => c.service?.id === "facility-layout");
    const added = out.nodes.filter((n) => (n.ref.type as string) === "container");
    expect(added.map((n) => n.ref.id).sort()).toEqual(mine.map((c) => c.id).sort());
    expect(added.every((n) => n.parent === "service:facility-layout" && n.domainId === "wms")).toBe(true);
    const runs = out.edges.filter((e) => (e.type as string) === "runs");
    expect(runs.length).toBe(mine.length);
    expect(runs.every((e) => e.from === "service:facility-layout")).toBe(true);
    // containers do not talk to each other in the graph: no container -> container edge
    expect(out.edges.some((e) => e.from.startsWith("container:") && e.to.startsWith("container:"))).toBe(false);
    expect(withContainers(g, fx.containers, [])).toBe(g);
  });

  it("all = every drawn service; the view model draws runs as its own solid, non-amber kind", () => {
    const out = withContainers(g, fx.containers, ["all"]);
    expect(out.nodes.length).toBe(g.nodes.length + fx.containers.length);
    const vm = viewModel(out, { max: 4000, lens: "services" });
    expect(vm.kindTotals.find(([k]) => k === "runs")?.[1]).toBe(fx.containers.length);
    expect(edgeKind({ type: "runs" as never })).toBe("runs");
    expect(EDGE_STYLE.runs.dashed).toBe(false);
    for (const st of [EDGE_STYLE.runs, ...Object.values(CONTAINER_STYLE)]) expect(JSON.stringify(st).toLowerCase()).not.toContain(C.amber);
  });

  it("keeps the expansion in the URL, only on the services lens", () => {
    const v = readView(new URLSearchParams("lens=services&cx=facility-layout,pricing"));
    expect(v.cx).toEqual(["facility-layout", "pricing"]);
    expect(writeView({ ...v, cx: ["all"] }, new URLSearchParams()).get("cx")).toBe("all");
    expect(readView(new URLSearchParams("lens=systems&cx=all")).cx).toEqual([]);
  });
});
