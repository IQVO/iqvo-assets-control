// Journeys (ADR 0012): the list, the story page (stage cards + one connector per hand-off), the
// hand-off details, the journey's findings, the sidebar item and a flow's "Part of journeys". The
// mock serves the journeys recorded from the real API (customer-return has manual, broken and proven
// hand-offs); a hand-built journey shaped like the OpenAPI schemas covers missing flows and agents.
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";
import type { Journey, JourneyHandoff } from "../api/types";
import type { GraphCanvasProps } from "../components/GraphCanvas";
import { carrierLabel, distinctStarters, healthText, healthTone } from "../lib/journey";
import { renderRoute } from "../test/render";
import { API, fx, server } from "../test/setup";

vi.mock("../components/GraphCanvas", () => ({ GraphCanvas: (p: GraphCanvasProps) => <div role="application" aria-label={p.ariaLabel} /> }));
vi.mock("../components/FlowDiagram", () => ({ FlowDiagram: () => <div role="img" aria-label="flow diagram stub" /> }));

const sys = (id: string, name: string) => ({ type: "system" as const, id, name });
const flow = (id: string, name: string) => ({ type: "flow" as const, id, name });

/** A journey shaped like the OpenAPI Journey schema: an agent starts stage 2, stage 2 -> 3 is broken, stage 3 names a flow the snapshot lacks. */
const PICKING: Journey = {
  id: "pick-to-pack",
  name: "Pick to pack",
  summary: "An agent releases a wave, pickers pick it and the packing bench packs it.",
  source: "config",
  path: "config/journeys/pick-to-pack.yaml",
  actor: { kind: "agent", name: "wave-planner" },
  outcome: "The order is packed.",
  owners: [{ type: "user", id: "claudioed", name: "claudioed" }],
  domains: [{ type: "domain", id: "wes", name: "WES" }],
  systems: [sys("wave-planning", "Wave Planning"), sys("picking", "Picking"), sys("packing", "Packing")],
  stages: [
    { id: "release", name: "Release the wave", summary: "The wave is released.", flows: [flow("wave-release", "Wave Release")], missingFlows: [], systems: [sys("wave-planning", "Wave Planning")] },
    { id: "pick", name: "Pick the units", flows: [flow("pick-execution", "Pick Execution")], missingFlows: [], systems: [sys("picking", "Picking")] },
    { id: "pack", name: "Pack the order", flows: [], missingFlows: ["pack-station"], systems: [] },
  ],
  handoffs: [
    {
      fromStage: "release",
      toStage: "pick",
      status: "manual",
      proofs: [],
      starters: [
        { actor: { kind: "agent", name: "wave-planner" }, message: { type: "command", id: "picking-mcp-start_pick", name: "start_pick" }, technology: "mcp", system: sys("picking", "Picking"), flow: flow("pick-execution", "Pick Execution") },
      ],
    },
    { fromStage: "pick", toStage: "pack", status: "broken", proofs: [], starters: [] },
  ],
  health: { stages: 3, flows: 2, missingFlows: 1, handoffs: 2, proven: 0, manual: 1, broken: 1 },
};

const recorded = (id: string) => fx.journeys!.find((j) => j.id === id)!;

describe("journey helpers", () => {
  it("health tone: broken or missing flows need attention, manual is information, all proven is good", () => {
    const h = { stages: 3, flows: 3, missingFlows: 0, handoffs: 2, proven: 2, manual: 0, broken: 0 };
    expect(healthTone(h)).toBe("ok");
    expect(healthTone({ ...h, proven: 1, manual: 1 })).toBe("info");
    expect(healthTone({ ...h, proven: 1, broken: 1 })).toBe("attn");
    expect(healthTone({ ...h, missingFlows: 1 })).toBe("attn");
    expect(healthText({ ...h, proven: 6, manual: 1 })).toBe("6 proven · 1 manual · 0 broken");
  });

  it("carrier label: the first proof (message · technology) +N, else the first starter, else nothing", () => {
    const proven = recorded("warehouse-order-to-shipment").handoffs.find((h) => h.proofs.length > 1)!;
    const how = proven.proofs[0].technology === "event" ? "Event" : "REST";
    expect(carrierLabel(proven)).toEqual({ main: `${proven.proofs[0].message.name} · ${how}`, what: proven.proofs[0].message.name, how, more: proven.proofs.length - 1 });
    expect(carrierLabel(PICKING.handoffs[0])).toEqual({ main: "wave planner · start_pick", what: "start_pick", how: "wave planner", more: 0 });
    expect(carrierLabel(PICKING.handoffs[1])).toBeUndefined();
  });

  it("starters are listed once per person and command", () => {
    const h: JourneyHandoff = recorded("customer-return").handoffs[0];
    expect(h.starters.length).toBe(3); // inspectReturnLine appears in two flows
    expect(distinctStarters(h).map((s) => s.message.name)).toEqual(["inspectReturnLine", "openReturnReceipt"]);
  });
});

describe("journeys screens", () => {
  it("sidebar: Journeys is the first item of Analysis and opens the list", async () => {
    const { router } = renderRoute("/");
    const nav = screen.getByRole("navigation", { name: "Sections" });
    expect(nav).toHaveTextContent(/Analysis\s*Journeys\s*Event storming\s*Impact\s*Findings/);
    await userEvent.click(within(nav).getByRole("link", { name: "Journeys" }));
    await waitFor(() => expect(router.state.location.pathname).toBe("/journeys"));
    expect(await screen.findByRole("heading", { level: 1, name: "Journeys" })).toBeInTheDocument();
  });

  it("list: the domain filter keeps the journeys that cross the domain, and lives in the URL", async () => {
    const wes = fx.journeys!.filter((j) => j.domains.some((d) => d.id === "wes"));
    expect(wes.length).toBeGreaterThan(0);
    expect(wes.length).toBeLessThan(fx.journeys!.length);
    const { router } = renderRoute("/journeys");
    const list = await screen.findByRole("list", { name: "Journeys" });
    expect(within(list).getAllByRole("heading", { level: 2 })).toHaveLength(fx.journeys!.length);
    await screen.findByRole("option", { name: "WES" });
    await userEvent.selectOptions(screen.getByRole("combobox", { name: "Domain" }), "wes");
    await waitFor(() => expect(within(screen.getByRole("list", { name: "Journeys" })).getAllByRole("heading", { level: 2 })).toHaveLength(wes.length));
    expect(router.state.location.search).toBe("?domain=wes");
  });

  it("list: one card per journey with actor, stages, systems and the health badge", async () => {
    renderRoute("/journeys");
    const list = await screen.findByRole("list", { name: "Journeys" });
    expect(list.children).toHaveLength(fx.journeys!.length);
    const card = within(list).getByRole("listitem", { name: "Customer return" });
    expect(within(card).getByRole("link", { name: "Customer return" })).toHaveAttribute("href", "/journeys/customer-return");
    expect(within(card).getByText("shopper")).toBeInTheDocument();
    expect(within(card).getByText("1 proven · 2 manual · 1 broken")).toHaveClass("jhealth--attn");
    expect(within(card).getByText("Started by")).toBeInTheDocument();
    const order = within(list).getByRole("listitem", { name: "Warehouse order to shipment" });
    expect(within(order).getByText("6 proven · 1 manual · 0 broken")).toHaveClass("jhealth--info");
    const transfer = within(list).getByRole("listitem", { name: "Network stock transfer" });
    expect(within(transfer).getByText("4 proven · 0 manual · 0 broken")).toHaveClass("jhealth--ok");
    expect(within(card).getByRole("list", { name: "Hand-offs of Customer return" }).children).toHaveLength(4);
  });

  it("list: the filter keeps the URL and narrows the cards; snapshot links are kept", async () => {
    const snap = fx.snapshots.find((s) => s.status === "completed")!.id;
    renderRoute(`/journeys?q=customer-return&snapshot=${snap}`);
    const list = await screen.findByRole("list", { name: "Journeys" });
    expect(within(list).getAllByRole("link").filter((a) => a.getAttribute("href")?.startsWith("/journeys/")).map((a) => a.textContent)).toEqual(["Customer return"]);
    expect(within(list).getByRole("link", { name: "Customer return" })).toHaveAttribute("href", `/journeys/customer-return?snapshot=${snap}`);
  });

  it("journey page: the header, then the story with a proven, manual and broken connector", async () => {
    renderRoute("/journeys/customer-return");
    expect(await screen.findByRole("heading", { level: 1, name: "Customer return" })).toBeInTheDocument();
    expect(screen.getByText(/The return is completed, the item is restocked/)).toBeInTheDocument();
    expect(screen.getAllByRole("link", { name: "Customer Returns" })[0]).toHaveAttribute("href", "/systems/customer-returns");
    const story = screen.getByRole("list", { name: "The stages of Customer return" });
    const stages = within(story).getAllByRole("heading", { level: 3 });
    expect(stages.map((h) => h.textContent)).toEqual(recorded("customer-return").stages.map((s, i) => `Stage ${i + 1}: ${s.name}`));
    expect(within(story).getByRole("link", { name: "Return Receipt" })).toHaveAttribute("href", "/flows/return-receipt");

    const links = within(story).getAllByRole("img", { name: /^Hand-off from/ });
    expect(links).toHaveLength(4); // one between each pair of adjacent stages
    expect(links[0]).toHaveAccessibleName(/^Hand-off from Request the return to Receive and inspect at the node: manual\. A person or agent starts the next stage \(returns inspector · inspectReturnLine, 1 more\)\.$/);
    expect(links[0].closest(".jlink")).toHaveClass("jlink--manual");
    expect(links[2]).toHaveAccessibleName(/: broken\. No link found in the contracts\.$/);
    expect(links[2].closest(".jlink")).toHaveClass("jlink--broken");
    expect(links[3]).toHaveAccessibleName(/: proven\. A system tells the next stage \(/);
    expect(links[3].closest(".jlink")).toHaveClass("jlink--proven");
  });

  it("journey page: every hand-off opens to its proofs and starters; the broken one is open with an explanation", async () => {
    renderRoute("/journeys/customer-return");
    const hos = await screen.findByRole("list", { name: "Hand-offs" });
    const items = within(hos).getAllByRole("listitem");
    expect(items).toHaveLength(4);
    // broken: open, plain words
    expect(items[2].querySelector("details")).toHaveAttribute("open");
    expect(within(items[2]).getByText(/no person or agent starts/)).toBeVisible();
    // manual: the starters table
    await userEvent.click(within(items[0]).getByText("Request the return", { exact: false }));
    const who = within(items[0]).getByRole("table", { name: /Who starts Receive and inspect/ });
    expect(within(who).getAllByText("returns inspector").length).toBe(2);
    expect(within(who).getAllByRole("link", { name: "inspectReturnLine" })[0]).toHaveAttribute("href", "/commands/returns-processing-api-inspectReturnLine");
    expect(within(who).getAllByText("person").length).toBe(3);
    // proven: the message, its technology, from system/flow -> to system/flow
    const proof = recorded("customer-return").handoffs[3].proofs[0];
    const msgs = within(items[3]).getByRole("table", { name: /Messages that carry the work/ });
    expect(within(msgs).getByRole("link", { name: proof.message.name })).toHaveAttribute("href", `/events/${encodeURIComponent(proof.message.id)}`);
    expect(within(msgs).getAllByText("Event").filter((e) => e.classList.contains("tech")).length).toBe(recorded("customer-return").handoffs[3].proofs.length);
    expect(within(msgs).getAllByRole("link", { name: proof.from.flow.name })[0]).toHaveAttribute("href", `/flows/${proof.from.flow.id}`);
    expect(within(msgs).getAllByRole("link", { name: proof.to.system.name })[0]).toHaveAttribute("href", `/systems/${proof.to.system.id}`);
  });

  it("journey page: the journey's findings, linked to the Findings page", async () => {
    const first = renderRoute("/journeys/customer-return");
    const sec = await screen.findByRole("region", { name: /Findings/ });
    expect(await within(sec).findByText("JOURNEY_BROKEN_HANDOFF")).toBeInTheDocument();
    expect(within(sec).getByRole("link", { name: "See them on the Findings page" })).toHaveAttribute("href", "/findings?q=customer-return");
    first.unmount();
    renderRoute("/journeys/network-stock-transfer");
    expect(await screen.findByText(/No findings: every stage names existing flows/)).toBeInTheDocument();
  });

  it("journey page: an agent starter, missing flows and the health badge of a hand-built journey", async () => {
    server.use(http.get(`${API}/v1/journeys/pick-to-pack`, () => HttpResponse.json(PICKING)));
    renderRoute("/journeys/pick-to-pack");
    expect(await screen.findByRole("heading", { level: 1, name: "Pick to pack" })).toBeInTheDocument();
    expect(screen.getByText("agent wave-planner")).toBeInTheDocument();
    expect(screen.getByText("0 proven · 1 manual · 1 broken")).toHaveClass("jhealth--attn");
    expect(screen.getByText("1 missing flow")).toBeInTheDocument();
    const story = screen.getByRole("list", { name: "The stages of Pick to pack" });
    expect(within(story).getByText("pack-station")).toBeInTheDocument();
    expect(within(story).getByText("missing")).toBeInTheDocument();
    expect(within(story).getByRole("img", { name: /Release the wave to Pick the units: manual.*wave planner · start_pick/ })).toBeInTheDocument();
    expect(within(story).getByText("start_pick")).toBeInTheDocument();
    expect(within(story).getByText("wave planner")).toBeInTheDocument();
  });

  it("an unknown journey answers the problem", async () => {
    renderRoute("/journeys/no-such-journey");
    expect(await screen.findByRole("alert")).toHaveTextContent(/journey-not-found/);
  });

  it("flow page: Part of journeys lists the journeys as links; hidden when there is none", async () => {
    const first = renderRoute("/flows/return-receipt");
    const sec = await screen.findByRole("region", { name: /Part of journeys/ });
    expect(within(sec).getByRole("link", { name: "Customer return" })).toHaveAttribute("href", "/journeys/customer-return");
    first.unmount();
    const inJourney = new Set(fx.journeys!.flatMap((j) => j.stages.flatMap((s) => s.flows.map((f) => f.id))));
    const lone = fx.flows.find((f) => !inJourney.has(f.id))!;
    renderRoute(`/flows/${lone.id}`);
    expect(await screen.findByRole("heading", { level: 1, name: lone.name })).toBeInTheDocument();
    expect(screen.queryByRole("region", { name: /Part of journeys/ })).not.toBeInTheDocument();
  });

  it("search: a journey hit opens the journey page", async () => {
    const { router } = renderRoute("/");
    await screen.findByRole("heading", { name: /The IQVO fleet/ });
    await userEvent.keyboard("/");
    await userEvent.type(await screen.findByRole("combobox", { name: "Search" }), "customer-return");
    const group = await screen.findByRole("group", { name: "Journeys" });
    await userEvent.click(within(group).getByText("Customer return"));
    await waitFor(() => expect(router.state.location.pathname).toBe("/journeys/customer-return"));
  });

  it("Resources tab of a flow: the journey row with provenance config", async () => {
    renderRoute("/flows/return-receipt?tab=resources");
    const table = await screen.findByRole("table", { name: /Resources connected to Return Receipt/ });
    const row = within(table).getByText("Part of journey").closest("tr")!;
    expect(within(row).getByRole("link", { name: "Customer return" })).toHaveAttribute("href", "/journeys/customer-return");
    expect(within(row).getByText("config")).toBeInTheDocument();
  });
});
