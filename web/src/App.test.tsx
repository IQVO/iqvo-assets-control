import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";
import type { CytoProps } from "./components/CytoGraph";
import { renderRoute } from "./test/render";
import { API, server, setScenario } from "./test/setup";

// jsdom has no canvas: Cytoscape is stubbed (the graph page has its own test).
vi.mock("./components/CytoGraph", () => ({
  CytoGraph: (p: CytoProps) => <div aria-label={p.ariaLabel} />,
  nodeSubject: () => ({}),
}));

describe("screens against the mock API", () => {
  it("overview shows the latest snapshot stats and the most depended-on apps", async () => {
    renderRoute("/");
    expect(await screen.findByRole("heading", { name: /The IQVO fleet/ })).toBeInTheDocument();
    expect(await screen.findByText("Most depended-on")).toBeInTheDocument();
    expect(screen.getAllByText(/snap-0006/).length).toBeGreaterThan(0);
    expect(await screen.findByText("Standard coverage")).toBeInTheDocument();
  });

  it("empty landscape: offers to request an import and POSTs /v1/snapshots", async () => {
    setScenario("empty");
    let posted = false;
    server.use(
      http.post(`${API}/v1/snapshots`, () => {
        posted = true;
        return HttpResponse.json({ id: "snap-0100", status: "pending", requestedAt: "2026-11-28T17:00:00Z", completedAt: "", sources: [] }, { status: 202 });
      }),
    );
    renderRoute("/");
    expect(await screen.findByRole("heading", { name: /No snapshot yet — request an import/ })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Request an import" }));
    await waitFor(() => expect(posted).toBe(true));
    expect(await screen.findByText(/Import snap-0100 requested/)).toBeInTheDocument();
  });

  it("error: renders the problem+json title and detail", async () => {
    setScenario("error");
    renderRoute("/applications");
    const alert = await screen.findByRole("alert");
    expect(within(alert).getByText("Service unavailable")).toBeInTheDocument();
    expect(within(alert).getByText(/not reachable/)).toBeInTheDocument();
  });

  it("a non-JSON 200 (wrong apiBaseUrl hitting the SPA fallback) is an explicit error", async () => {
    server.use(http.get(`${API}/v1/domains`, () => new HttpResponse("<!doctype html>", { headers: { "Content-Type": "text/html" } })));
    renderRoute("/domains");
    expect(await screen.findByText("Unexpected response from the API")).toBeInTheDocument();
  });

  it("applications: filters the table from the URL", async () => {
    renderRoute("/applications?q=inventory");
    expect(await screen.findByRole("link", { name: "Inventory Storage" })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Checkout" })).not.toBeInTheDocument();
  });

  it("application detail: identity, assets and inbound relations with evidence", async () => {
    renderRoute("/applications/warehouse-planning");
    expect(await screen.findByRole("heading", { level: 1, name: "Warehouse Planning" })).toBeInTheDocument();
    expect(screen.getByText("bundle 2.0.5")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("tab", { name: /Inbound/ }));
    expect((await screen.findAllByText("capacity-registration")).length).toBeGreaterThan(0);
    expect(screen.getAllByRole("link", { name: /interactions\.yaml/ }).length).toBeGreaterThan(0);
  });

  it("event detail: a dotted CloudEvents type round-trips through the URL", async () => {
    const type = "com.warehouse.wms.inventory-storage.stock.StockRelocated";
    renderRoute(`/events/${encodeURIComponent(type)}`);
    expect(await screen.findByRole("heading", { level: 1, name: "StockRelocated" })).toBeInTheDocument();
    expect(screen.getByText(type)).toBeInTheDocument();
    expect(screen.getByText("Payload schema")).toBeInTheDocument();
  });

  it("unknown application: 404 problem is shown, not a crash", async () => {
    renderRoute("/applications/nope");
    expect(await screen.findByText("Application not found")).toBeInTheDocument();
  });

  it("impact: lists affected applications by hop", async () => {
    renderRoute(`/impact?target=${encodeURIComponent("application:product-master")}&depth=2`);
    expect(await screen.findByText(/affected application/)).toBeInTheDocument();
    expect(screen.getAllByRole("link", { name: "inventory-storage" }).length).toBeGreaterThan(0);
  });

  it("snapshots: history and a diff of the two latest completed", async () => {
    renderRoute("/snapshots");
    expect(await screen.findByText("snap-0004")).toBeInTheDocument();
    expect(await screen.findByRole("heading", { name: /snap-0005 → snap-0006/ })).toBeInTheDocument();
  });

  it("findings: severity filter is reflected in the table", async () => {
    renderRoute("/findings?code=MISSING_BUNDLE");
    expect((await screen.findAllByText("MISSING_BUNDLE")).length).toBeGreaterThan(1);
  });

  it("global search opens with '/' and navigates to the result", async () => {
    const { router } = renderRoute("/applications");
    await screen.findByRole("heading", { name: "Applications" });
    fireEvent.keyDown(window, { key: "/" });
    const box = await screen.findByRole("combobox", { name: "Search" });
    await userEvent.type(box, "inventory-storage");
    const option = await screen.findByRole("option", { name: /Inventory Storage/ });
    await userEvent.click(option);
    await waitFor(() => expect(router.state.location.pathname).toBe("/applications/inventory-storage"));
  });

  it("keeps ?snapshot= on navigation links", async () => {
    renderRoute("/applications?snapshot=snap-0005");
    const link = await screen.findByRole("link", { name: "Inventory Storage" });
    expect(link.getAttribute("href")).toContain("snapshot=snap-0005");
  });
});
