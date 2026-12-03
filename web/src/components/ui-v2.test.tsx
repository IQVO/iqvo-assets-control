import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { GraphCanvasProps } from "./GraphCanvas";
import { renderRoute } from "../test/render";

vi.mock("./GraphCanvas", () => ({ GraphCanvas: (p: GraphCanvasProps) => <div role="application" aria-label={p.ariaLabel} /> }));
vi.mock("./FlowDiagram", () => ({ FlowDiagram: () => <div role="img" aria-label="flow diagram stub" /> }));

describe("system context map", () => {
  it("draws event links dashed and REST links solid, one line each, with a line-style legend", async () => {
    const { container } = renderRoute("/systems/inventory-storage");
    const svg = await screen.findByRole("img", { name: /System context of Inventory Storage/ });
    await waitFor(() => expect(svg.querySelectorAll("g.cme").length).toBeGreaterThan(0));
    const events = [...svg.querySelectorAll("g.cme--event")];
    const rest = [...svg.querySelectorAll("g.cme--rest")];
    expect(events.length).toBeGreaterThan(0);
    expect(rest.length).toBeGreaterThan(0);
    expect(events.every((g) => g.classList.contains("cme--async"))).toBe(true);
    expect(rest.every((g) => g.classList.contains("cme--sync"))).toBe(true);
    // every line has a label pill and an arrowhead
    for (const g of [...events, ...rest]) {
      expect(g.querySelector(".cme__pill text")?.textContent).toMatch(/^(consumes (\d+ )?events?|calls via REST|\d+ REST calls?)$/);
      const line = g.querySelector(".cme__line")!;
      expect(line.getAttribute("marker-end") ?? line.getAttribute("marker-start")).toMatch(/^url\(#/);
    }
    const legend = screen.getByRole("list", { name: "Line styles" });
    expect(within(legend).getByText("Event (async)")).toBeInTheDocument();
    expect(within(legend).getByText("REST (sync)")).toBeInTheDocument();
    expect(screen.getByRole("toolbar", { name: "Context map view" })).toBeInTheDocument();
    expect(container.querySelector(".cmc--self")).not.toBeNull();
  });

  it("hovering a card lights its lines and dims the rest", async () => {
    renderRoute("/systems/inventory-storage");
    const svg = await screen.findByRole("img", { name: /System context of Inventory Storage/ });
    await waitFor(() => expect(svg.querySelectorAll("g.cme").length).toBeGreaterThan(1));
    const card = document.querySelector("a.cmc") as HTMLElement;
    await userEvent.hover(card);
    await waitFor(() => expect(svg.querySelectorAll("g.cme.is-on").length).toBeGreaterThan(0));
    expect(svg.querySelectorAll("g.cme.is-dim").length).toBeGreaterThan(0);
  });
});

describe("system events: what a system consumes and publishes", () => {
  it("lists the consumed events under their publisher, the published ones with their consumers", async () => {
    renderRoute("/systems/warehouse-planning");
    const section = await screen.findByRole("region", { name: /^Events/ });
    const consumes = within(section).getByRole("region", { name: /^Consumes/ });
    expect(within(consumes).getByRole("link", { name: "Dock Scheduling" })).toBeInTheDocument();
    expect(within(consumes).getByRole("link", { name: /DockAppointmentBooked/ })).toBeInTheDocument();
    const publishes = within(section).getByRole("region", { name: /^Publishes/ });
    await waitFor(() => expect(within(publishes).getAllByText(/consumed by|no consumer/).length).toBeGreaterThan(0));
  });

  it("the dependency lists name the events each line carries", async () => {
    renderRoute("/systems/warehouse-planning");
    const upstream = await screen.findByRole("region", { name: /^Depends on/ });
    expect(within(upstream).getByRole("link", { name: /DockAppointmentBooked/ })).toBeInTheDocument();
  });
});

describe("shell: shortcuts, sidebar, snapshot selector", () => {
  it("'?' opens the shortcuts dialog, Esc closes it; 'g s' goes to the systems", async () => {
    const { router } = renderRoute("/");
    await screen.findByRole("heading", { name: /The IQVO fleet/ });
    await userEvent.keyboard("?");
    const dlg = await screen.findByRole("dialog", { name: "Keyboard shortcuts" });
    expect(within(dlg).getByText("Search the catalog")).toBeInTheDocument();
    await userEvent.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog", { name: "Keyboard shortcuts" })).not.toBeInTheDocument());
    await userEvent.keyboard("gs");
    await waitFor(() => expect(router.state.location.pathname).toBe("/systems"));
  });

  it("the sidebar collapses to a rail and remembers it", async () => {
    const { container } = renderRoute("/");
    await screen.findByRole("heading", { name: /The IQVO fleet/ });
    const btn = screen.getByRole("button", { name: /Collapse the sidebar/ });
    await userEvent.click(btn);
    expect(container.querySelector(".app")).toHaveAttribute("data-side", "collapsed");
    expect(window.localStorage.getItem("iqvo-assets-control.sidebar")).toBe("collapsed");
    // the labels stay in the accessibility tree
    expect(within(screen.getByRole("navigation", { name: "Sections" })).getByRole("link", { name: "Systems" })).toBeInTheDocument();
    await userEvent.keyboard("[[");
    expect(container.querySelector(".app")).toHaveAttribute("data-side", "expanded");
  });

  it("the snapshot selector shows a short label (never cut to 'la')", async () => {
    renderRoute("/systems");
    const select = await screen.findByRole("combobox", { name: "Snapshot" });
    await waitFor(() => expect(within(select).getAllByRole("option")[0]).toHaveTextContent(/^latest$/));
  });

  it("findings that need attention count errors and warnings (the API filters one severity at a time)", async () => {
    renderRoute("/");
    const nav = await screen.findByRole("navigation", { name: "Sections" });
    await waitFor(() => expect(within(nav).getByLabelText(/findings need attention/)).toBeInTheDocument());
  });
});
