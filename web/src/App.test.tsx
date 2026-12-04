import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";
import type { GraphCanvasProps } from "./components/GraphCanvas";
import { renderRoute } from "./test/render";
import { API, server, setScenario } from "./test/setup";

// jsdom has no canvas: the Cytoscape components are stubbed (the graph page
// test drives the stub's callbacks).
vi.mock("./components/GraphCanvas", () => ({ GraphCanvas: (p: GraphCanvasProps) => <div role="application" aria-label={p.ariaLabel} /> }));
vi.mock("./components/FlowDiagram", () => ({ FlowDiagram: () => <div role="img" aria-label="flow diagram stub" /> }));

const EVENT = "com.retailnetwork.logistics.node-topology.node.NodeRegistered";

describe("shell and states", () => {
  it("overview: the snapshot stats, the domains and the most depended-on systems", async () => {
    renderRoute("/");
    expect(await screen.findByRole("heading", { name: /The IQVO fleet/ })).toBeInTheDocument();
    expect(await screen.findByText("Most depended-on systems")).toBeInTheDocument();
    expect((await screen.findAllByRole("link", { name: /Retail Network/ })).length).toBeGreaterThan(0); // its card and its message-mix row
    expect(screen.getAllByText("Messages").length).toBeGreaterThan(0);
    expect(await screen.findByRole("heading", { name: "Findings that need attention" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Message mix by domain" })).toBeInTheDocument();
    expect(screen.getByRole("navigation", { name: "Sections" })).toHaveTextContent(/Events.*Commands.*Queries.*Channels.*Flows.*Entities.*Owners/);
  });

  it("empty: offers to request an import and POSTs /v1/snapshots", async () => {
    setScenario("empty");
    let posted = false;
    server.use(
      http.post(`${API}/v1/snapshots`, () => {
        posted = true;
        return HttpResponse.json({ id: "snap-0100", status: "pending", requestedAt: "2026-11-28T17:00:00Z", sources: [] }, { status: 202 });
      }),
    );
    renderRoute("/systems");
    expect(await screen.findByRole("heading", { name: /No snapshot yet — request an import/ })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Request an import" }));
    await waitFor(() => expect(posted).toBe(true));
    expect(await screen.findByText(/Import snap-0100 requested/)).toBeInTheDocument();
  });

  it("error: renders the problem+json title, code and detail", async () => {
    setScenario("error");
    renderRoute("/systems");
    const alert = await screen.findByRole("alert");
    expect(within(alert).getByText("Service unavailable")).toBeInTheDocument();
    expect(within(alert).getByText(/dependency-unavailable/)).toBeInTheDocument();
  });

  it("a non-JSON 200 (wrong apiBaseUrl hitting the SPA fallback) is an explicit error", async () => {
    server.use(http.get(`${API}/v1/domains`, () => new HttpResponse("<!doctype html>", { headers: { "Content-Type": "text/html" } })));
    renderRoute("/domains");
    expect(await screen.findByText("Unexpected response from the API")).toBeInTheDocument();
  });

  it("global search: '/' opens it, results are grouped by type and Enter opens the page", async () => {
    const { router } = renderRoute("/");
    await screen.findByRole("heading", { name: /The IQVO fleet/ });
    await userEvent.keyboard("/");
    const box = await screen.findByRole("combobox", { name: "Search" });
    await userEvent.type(box, "inventory-storage");
    expect(await screen.findByRole("group", { name: "Systems" })).toBeInTheDocument();
    await userEvent.keyboard("{Enter}");
    await waitFor(() => expect(router.state.location.pathname).toBe("/systems/inventory-storage"));
  });

  it("the snapshot selector keeps ?snapshot on navigation", async () => {
    const { router } = renderRoute("/systems");
    const select = await screen.findByRole("combobox", { name: "Snapshot" });
    await waitFor(() => expect(within(select).getAllByRole("option").length).toBeGreaterThan(1));
    const older = within(select).getAllByRole("option")[1] as HTMLOptionElement;
    await userEvent.selectOptions(select, older.value);
    await waitFor(() => expect(router.state.location.search).toContain(`snapshot=${older.value}`));
    await userEvent.click(screen.getByRole("link", { name: "Domains" }));
    await waitFor(() => expect(router.state.location.search).toContain(`snapshot=${older.value}`));
  });
});

describe("catalog screens", () => {
  it("domains: one card per domain with counts; a domain page lists its systems", async () => {
    renderRoute("/domains");
    expect(await screen.findByRole("heading", { name: /WMS/ })).toBeInTheDocument();
    renderRoute("/domains/wms");
    expect(await screen.findByRole("heading", { level: 1, name: "WMS" })).toBeInTheDocument();
    expect(await screen.findByRole("link", { name: "Inventory Storage" })).toBeInTheDocument();
  });

  it("systems: filters from the URL", async () => {
    renderRoute("/systems?q=inventory");
    expect(await screen.findByRole("link", { name: "Inventory Storage" })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Checkout" })).not.toBeInTheDocument();
  });

  it("system page: identity, context map, services and the quick reference", async () => {
    renderRoute("/systems/inventory-storage");
    expect(await screen.findByRole("heading", { level: 1, name: "Inventory Storage" })).toBeInTheDocument();
    expect(await screen.findByRole("img", { name: /System context of Inventory Storage/ })).toBeInTheDocument();
    const quick = screen.getByRole("complementary", { name: "Quick reference" });
    expect(within(quick).getByText("Bounded context")).toBeInTheDocument();
    expect(within(quick).getByRole("link", { name: "View in the architecture graph" })).toHaveAttribute("href", expect.stringContaining("focus=system%3Ainventory-storage"));
    expect(screen.getByRole("heading", { name: /Depends on/ })).toBeInTheDocument();
  });

  it("Resources tab: Relationship column, Inbound/Outbound and type filters, search", async () => {
    renderRoute("/systems/inventory-storage?tab=resources");
    const table = await screen.findByRole("table", { name: /Resources connected to Inventory Storage/ });
    expect(within(table).getAllByText("Depends on").length).toBeGreaterThan(0);
    expect(within(table).getAllByText("Depended on by").length).toBeGreaterThan(0);
    await userEvent.click(screen.getByRole("button", { name: /^Outbound/ }));
    await waitFor(() => expect(within(table).queryAllByText("Depended on by")).toHaveLength(0));
    await userEvent.click(screen.getByRole("button", { name: /^Services/ }));
    await waitFor(() => expect(within(table).queryAllByText("Depends on")).toHaveLength(0));
    expect(within(table).getAllByText("Contains").length).toBe(1); // one service per bounded context (ADR 0009)
    await userEvent.type(screen.getByPlaceholderText("Filter…"), "inventory");
    await waitFor(() => expect(within(table).getAllByText("Contains").length).toBe(1));
  });

  it("system page: the containers its services run", async () => {
    renderRoute("/systems/facility-layout");
    expect(await screen.findByRole("heading", { level: 1, name: "Facility Layout" })).toBeInTheDocument();
    const counts = screen.getByRole("list", { name: "Key counts" });
    await waitFor(() => expect(within(counts).getByText("Containers").previousSibling).toHaveTextContent(/^[1-9]/));
    const grid = await screen.findByRole("list", { name: "Containers" });
    expect(within(grid).getByRole("link", { name: "facility-layout-projector" })).toHaveAttribute("href", "/containers/facility-layout-projector");
  });

  it("services: one per bounded context, filtered by interface", async () => {
    renderRoute("/services?interface=mcp");
    expect((await screen.findAllByRole("link", { name: "Inventory Storage" })).map((a) => a.getAttribute("href"))).toContain("/services/inventory-storage");
    expect(screen.queryByRole("link", { name: "Inventory Storage API" })).not.toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Warehouse Console" })).not.toBeInTheDocument(); // no MCP interface
  });

  it("service page: interfaces with exposure and spec pages, containers, messages by interface", async () => {
    renderRoute("/services/inventory-storage");
    expect(await screen.findByRole("heading", { level: 1, name: "Inventory Storage" })).toBeInTheDocument();
    const ifaces = await screen.findByRole("table", { name: "Interfaces" });
    const rest = within(ifaces).getByText("inventory-storage-api").closest("tr")!;
    expect(within(rest).getByText("REST")).toBeInTheDocument();
    expect(within(rest).getByText("Kong")).toBeInTheDocument();
    expect(within(rest).getByRole("link", { name: /OpenAPI/ })).toHaveAttribute("href", "/systems/inventory-storage/openapi");
    const mcp = within(ifaces).getByText("inventory-storage-mcp").closest("tr")!;
    expect(within(mcp).getByText("Agent Router")).toBeInTheDocument();
    expect(within(mcp).getByRole("link", { name: /^MCP/ })).toHaveAttribute("href", "/systems/inventory-storage/mcp");
    expect(within(mcp).getByRole("link", { name: "inventory-storage-agents" })).toHaveAttribute("href", "/containers/inventory-storage-agents");
    const grid = screen.getByRole("list", { name: "Containers" });
    expect(within(grid).getAllByRole("listitem").length).toBeGreaterThanOrEqual(4);
    expect(within(grid).getAllByText(/Database/).length).toBe(2); // its db and its analytics db
    const recv = await screen.findByRole("table", { name: "Messages it receives" });
    expect(within(recv).getByRole("columnheader", { name: "Interface" })).toBeInTheDocument();
  });

  it("an old per-interface service URL redirects to the bounded context's service", async () => {
    const { router } = renderRoute("/services/facility-layout-api?tab=resources");
    await waitFor(() => expect(router.state.location.pathname).toBe("/services/facility-layout"));
    expect(router.state.location.search).toBe("?tab=resources");
    expect(await screen.findByRole("heading", { level: 1, name: "Facility Layout" })).toBeInTheDocument();
  });

  it("containers: index filtered by kind and a container page", async () => {
    renderRoute("/containers?kind=database");
    expect(await screen.findByRole("link", { name: "inventory-storage-db" })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "inventory-storage-projector" })).not.toBeInTheDocument();
    renderRoute("/containers/inventory-storage-agents");
    expect(await screen.findByRole("heading", { level: 1, name: "inventory-storage-agents" })).toBeInTheDocument();
    const quick = screen.getByRole("complementary", { name: "Quick reference" });
    expect(within(quick).getAllByRole("link", { name: "Inventory Storage" }).map((a) => a.getAttribute("href"))).toEqual(["/services/inventory-storage", "/systems/inventory-storage"]);
    expect(within(quick).getByRole("link", { name: /and its containers/ })).toHaveAttribute("href", expect.stringContaining("cx=inventory-storage"));
    const served = await screen.findByRole("table", { name: "Interfaces" });
    expect(within(served).getByText("inventory-storage-mcp")).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: /Other containers of Inventory Storage/ })).toBeInTheDocument();
  });

  it("a service's Resources tab lists the containers it runs", async () => {
    renderRoute("/services/inventory-storage?tab=resources");
    const table = await screen.findByRole("table", { name: /Resources connected to Inventory Storage/ });
    await userEvent.click(screen.getByRole("button", { name: /^Containers/ }));
    await waitFor(() => expect(within(table).getAllByText("Runs").length).toBeGreaterThanOrEqual(4));
  });

  it("events: list and the message page (producers, channel, consumers, schema)", async () => {
    renderRoute("/events?q=NodeRegistered");
    expect(await screen.findByRole("link", { name: "NodeRegistered" })).toBeInTheDocument();
    renderRoute(`/events/${encodeURIComponent(EVENT)}`);
    expect(await screen.findByRole("heading", { level: 1, name: "NodeRegistered" })).toBeInTheDocument();
    const flow = screen.getByRole("region", { name: "Producers, channels and consumers" });
    expect(within(flow).getByText("Producers")).toBeInTheDocument();
    expect(within(flow).getAllByRole("link", { name: /Customer Returns/ }).length).toBeGreaterThan(0);
    expect(screen.getByText("Payload schema")).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: /Flows it appears in/ })).toBeInTheDocument();
  });

  it("commands and queries: REST operations classified by method", async () => {
    renderRoute("/commands?q=cancelLeg");
    expect(await screen.findByRole("link", { name: "cancelLeg" })).toBeInTheDocument();
    expect(screen.getByText("POST")).toBeInTheDocument();
    renderRoute("/queries");
    expect(await screen.findByRole("heading", { level: 1, name: "Queries" })).toBeInTheDocument();
  });

  it("channels, entities and owners", async () => {
    renderRoute("/channels/amrFleetControlEvents");
    expect(await screen.findByRole("heading", { level: 1, name: "warehouse.amr-fleet-control.events" })).toBeInTheDocument();
    renderRoute("/entities");
    expect(await screen.findByRole("heading", { level: 1, name: "Entities" })).toBeInTheDocument();
    renderRoute(`/entities/${encodeURIComponent("amr-fleet-control.fleet")}`);
    expect(await screen.findByRole("heading", { level: 1, name: "fleet" })).toBeInTheDocument();
    renderRoute("/owners");
    expect(await screen.findByRole("link", { name: "claudioed" })).toBeInTheDocument();
  });

  it("flow page: group by in the URL and a walk-through that chooses the way on", async () => {
    const { router } = renderRoute("/flows/exception-on-silence");
    expect(await screen.findByRole("heading", { level: 1, name: /Exception On Silence/ })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "System" }));
    await waitFor(() => expect(router.state.location.search).toContain("group=system"));
    await userEvent.click(screen.getByRole("button", { name: "Start" }));
    const walk = screen.getByRole("region", { name: "Walk-through" });
    const sweep = "Shipping And Tracking runs schedule silence-sweep";
    expect(within(walk).getByText(sweep)).toBeInTheDocument();
    expect(within(walk).getByText("SweepSilence")).toBeInTheDocument(); // the use case, not the title
    expect(within(walk).getByRole("combobox")).toBeInTheDocument(); // two ways on
    await userEvent.click(within(walk).getByRole("button", { name: "Next" }));
    expect(await within(walk).findByText(/End of the flow/)).toBeInTheDocument();
    await userEvent.click(within(walk).getByRole("button", { name: "Back" }));
    expect(within(walk).getByText(sweep)).toBeInTheDocument();
  });

  it("flow steps table: business titles, the actor and use case under them, next steps by title", async () => {
    renderRoute("/flows/problem-solve-intake");
    const table = await screen.findByRole("table", { name: /Steps of Problem Solve Intake/ });
    const rows = within(table).getAllByRole("row");
    expect(rows.length).toBe(36); // header + 35 steps, no duplicates
    expect(within(rows[1]).getByText("1")).toHaveClass("c-idx");
    expect(within(table).getAllByText("Exception Management publishes ExceptionOpened").length).toBeGreaterThan(1); // a step and where 17 lead
    expect(within(table).getAllByText("ConsumeFact, OpenOrTouchException").length).toBeGreaterThan(0);
    const ce = within(table).getAllByTitle("com.warehouse.wes.exception-management.exceptioncase.ExceptionOpened")[0];
    expect(ce).toHaveClass("clip1");
  });
});

describe("analysis screens", () => {
  it("impact: the systems that depend on the target, by distance, with the path", async () => {
    renderRoute(`/impact?target=${encodeURIComponent("system:inventory-storage")}&depth=2`);
    const table = await screen.findByRole("table", { name: "Affected systems" });
    expect(within(table).getAllByRole("row").length).toBeGreaterThan(5);
    expect(screen.getByRole("img", { name: /affected by a change to Inventory Storage/ })).toBeInTheDocument();
  });

  it("event storming: the big picture links stories, contexts and hot spots, and lives under Analysis", async () => {
    renderRoute("/event-storming");
    expect(await screen.findByRole("heading", { name: "Event storming", level: 1 }, { timeout: 5000 })).toBeInTheDocument();
    expect(await screen.findByRole("group", { name: /Event storming wall: \d+ contexts/ }, { timeout: 5000 })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: /Stories/ })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: /Hot spots/ })).toBeInTheDocument();
    expect(screen.getByRole("navigation", { name: "Sections" })).toHaveTextContent(/Event storming.*Impact/);
    const story = screen.getAllByRole("link").find((a) => a.getAttribute("href")?.startsWith("/event-storming/stories/"));
    expect(story).toBeDefined();
  });

  it("event storming: a story is told step by step with links to events and contexts", async () => {
    const { buildModel } = await import("./lib/eventStorming");
    const fx = (await import("./mocks/fixtures.json")).default as never as Parameters<typeof buildModel>[0];
    const s = buildModel(fx).stories[0];
    renderRoute(`/event-storming/stories/${encodeURIComponent(s.id)}`);
    expect(await screen.findByRole("heading", { name: "The story" }, { timeout: 5000 })).toBeInTheDocument();
    expect(screen.getAllByText("It starts").length).toBeGreaterThan(0);
    expect(screen.getAllByRole("link").some((a) => a.getAttribute("href") === `/events/${encodeURIComponent(s.id)}`)).toBe(true);
    expect(screen.getAllByRole("link").some((a) => a.getAttribute("href") === `/event-storming/systems/${encodeURIComponent(s.system)}`)).toBe(true);
  });

  it("event storming: a context's board shows commands, aggregates and events", async () => {
    renderRoute("/event-storming/systems/node-topology");
    expect(await screen.findByRole("table", { name: /Event storming board of/ }, { timeout: 5000 })).toBeInTheDocument();
    expect(screen.getAllByRole("link").some((a) => a.getAttribute("href") === `/events/${encodeURIComponent(EVENT)}`)).toBe(true);
  });

  it("findings: codes filter the list", async () => {
    renderRoute("/findings");
    const codes = await screen.findByRole("group", { name: "Finding codes" });
    const btn = within(codes).getAllByRole("button")[0];
    await userEvent.click(btn);
    expect(btn).toHaveAttribute("aria-pressed", "true");
  });

  it("snapshots: history and the real diff of the latest against the previous", async () => {
    renderRoute("/snapshots");
    expect(await screen.findByRole("heading", { name: "What changed" })).toBeInTheDocument();
    expect(await screen.findByRole("heading", { name: /Relationships/ })).toBeInTheDocument();
    const fx = (await import("./mocks/fixtures.json")).default as unknown as { diff: { services: { changed: string[] } } };
    expect(screen.getAllByText(fx.diff.services.changed[0]).length).toBeGreaterThan(0);
  });
});
