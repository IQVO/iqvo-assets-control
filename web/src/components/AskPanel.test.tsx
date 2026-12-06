// The Ask panel (ADR 0015) end to end in jsdom: the real A2A JS SDK talks JSON-RPC to the mock registry agent, which
// answers from the answers recorded off the real one (src/mocks/agents.json).
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { setConfig } from "../config";
import { renderRoute } from "../test/render";
import { API } from "../test/setup";

const T = { timeout: 8000 };
const panel = () => screen.findByRole("dialog", { name: /Product Master|product-master/ }, T);

describe("Ask panel", () => {
  it("opens from ?ask= with the element's briefing, rendered as linked content", async () => {
    const { container } = renderRoute("/systems?ask=system:product-master");
    const dlg = await panel();
    expect(within(dlg).getByText("Ask the architecture agent")).toBeInTheDocument();
    await waitFor(() => expect(dlg.querySelector(".brief")).not.toBeNull(), T);
    expect(within(dlg).getByText(/Product Master is an internal system in the WMS domain/, { selector: ".brief__summary" })).toBeInTheDocument();
    expect(within(dlg).getByRole("link", { name: "Slotting Optimization" })).toHaveAttribute("href", "/systems/slotting-optimization");
    expect(within(dlg).getAllByRole("link", { name: "ProductClassified" })[0]).toHaveAttribute("href", "/events/com.warehouse.wms.product-master.product.ProductClassified");
    expect(within(dlg).getByText("Show data")).toBeInTheDocument();
    expect(within(dlg).getByRole("textbox", { name: /Search the architecture/ })).toHaveAttribute("placeholder", "Search the architecture…");
    expect(container.querySelector("main")).not.toContainElement(dlg);
  });

  it("runs a question chip through the agent and shows its answer", async () => {
    renderRoute("/systems?ask=system:product-master");
    const dlg = await panel();
    await userEvent.click(await within(dlg).findByRole("button", { name: "What breaks if it changes?" }, T));
    expect(await within(dlg).findByText(/depend on it within 3 hops/, undefined, T)).toBeInTheDocument();
    expect(within(dlg).getByText("Directly")).toBeInTheDocument();
    expect(within(dlg).getByText("assess_change_impact")).toBeInTheDocument();
  });

  it("traces a connection to an element picked with the typeahead", async () => {
    renderRoute("/systems?ask=system:pick-face-replenishment");
    const dlg = await screen.findByRole("dialog", { name: /Pick Face Replenishment|pick-face-replenishment/ }, T);
    await userEvent.click(await within(dlg).findByRole("button", { name: "How is it connected to…?" }, T));
    await userEvent.type(within(dlg).getByRole("combobox", { name: "Connected to" }), "product master");
    await userEvent.click(await within(dlg).findByRole("option", { name: /Product Master\s*System/ }, T));
    expect(await within(dlg).findByText("Pick Face Replenishment depends on Product Master directly over event (2 events).", { selector: ".brief__summary" }, T)).toBeInTheDocument();
    expect(within(dlg).getByText("Dependency chain")).toBeInTheDocument();
    expect(within(dlg).getByText("depends on")).toBeInTheDocument();
  });

  it("runs free text as a catalog search, and says when the mock has no recorded answer", async () => {
    renderRoute("/systems?ask=system:product-master");
    const dlg = await panel();
    await waitFor(() => expect(dlg.querySelector(".brief")).not.toBeNull(), T);
    const box = within(dlg).getByRole("textbox", { name: /Search the architecture/ });
    await userEvent.type(box, "dock{Enter}");
    expect(await within(dlg).findByText(/matches for “dock”/, undefined, T)).toBeInTheDocument();
    expect(within(dlg).getAllByRole("link", { name: "Dock Scheduling" })[0]).toHaveAttribute("href", "/systems/dock-scheduling");
    await userEvent.type(box, "nothing-recorded{Enter}");
    expect(await within(dlg).findByText(/not in the mock data/, undefined, T)).toBeInTheDocument();
  });

  it("closes on Escape and drops ?ask= from the URL", async () => {
    const { router } = renderRoute("/systems?ask=system:product-master");
    await panel();
    await userEvent.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
    expect(router.state.location.search).toBe("");
  });

  it("opens from the Ask button of a catalog row, and back closes it", async () => {
    const { router } = renderRoute("/systems");
    await userEvent.click(await screen.findByRole("button", { name: "Ask the architecture agent about Checkout" }, T));
    expect(await screen.findByRole("dialog", { name: /Checkout|checkout/ }, T)).toBeInTheDocument();
    expect(router.state.location.search).toBe("?ask=system%3Acheckout");
    await userEvent.click(screen.getByRole("button", { name: "Close the Ask panel" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
    expect(router.state.location.search).toBe("");
  });

  it("opens from a resource page header, and shows a problem in plain language", async () => {
    renderRoute(`/entities/${encodeURIComponent("amr-fleet-control.fleet")}`);
    await userEvent.click(await screen.findByRole("button", { name: "Ask the architecture agent about fleet" }, T));
    const dlg = await screen.findByRole("dialog", { name: /fleet/ }, T);
    expect(await within(dlg).findByText(/not in the mock data/, undefined, T)).toBeInTheDocument();
    expect(within(dlg).getByRole("button", { name: "Find similar elements" })).toBeInTheDocument();
  });

  it("has no Ask button when the deployment names no agent edge", async () => {
    setConfig({ apiBaseUrl: API });
    renderRoute("/systems?ask=system:checkout");
    expect(await screen.findByRole("link", { name: "Checkout" }, T)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Ask the architecture agent/ })).not.toBeInTheDocument();
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });
});
