import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { renderRoute } from "../test/render";

// the lazy graph chunk crashes jsdom (WebGL2RenderingContext) once it loads, and RouteError then replaces the page
vi.mock("../components/EmbeddedGraph", () => ({ default: () => null }));

// The route and its views are lazy chunks: the first query of each test waits longer than the default.
const LAZY = { timeout: 5000 };

// The specification pages over the mock API (src/mocks/specs.ts: a sample set for
// inventory-storage, none for any other system). The third-party viewers (Redoc, AsyncAPI, A2A)
// are verified in a real browser under the production CSP (scripts/spec-shots.mjs); here the
// page logic: the header links with counts, the native MCP view, the raw view, the empty state.
describe("system specification pages", () => {
  it("links every specification page from the system page header, with document counts", async () => {
    renderRoute("/systems/inventory-storage");
    const nav = await screen.findByRole("navigation", { name: "System pages" }, LAZY);
    expect(within(nav).getByRole("link", { name: "Overview" })).toHaveAttribute("aria-current", "page");
    const mcp = await within(nav).findByRole("link", { name: /MCP\s*2/ });
    expect(mcp).toHaveAttribute("href", "/systems/inventory-storage/mcp");
    expect(within(nav).getByRole("link", { name: /Agents \(A2A\)\s*1/ })).toBeInTheDocument();
  });

  it("renders the MCP server card and the tools with their authority natively", async () => {
    renderRoute("/systems/inventory-storage/mcp");
    expect(await screen.findByRole("heading", { name: /Inventory Storage MCP/ }, LAZY)).toBeInTheDocument();
    expect(await screen.findByText("check_availability")).toBeInTheDocument();
    expect(screen.getByText("streamable-http")).toBeInTheDocument();
    expect(screen.getAllByText("verified").length).toBeGreaterThanOrEqual(2);
    const nav = screen.getByRole("navigation", { name: "System pages" });
    expect(within(nav).getByRole("link", { name: /MCP/ })).toHaveAttribute("aria-current", "page");
  });

  it("shows a document's raw bytes on demand", async () => {
    renderRoute("/systems/inventory-storage/mcp");
    await screen.findByText("check_availability", {}, LAZY);
    await userEvent.click(screen.getByRole("button", { name: "Raw" }));
    expect((await screen.findAllByText(/"check_availability"/)).length).toBeGreaterThan(0);
  });

  it("explains a page whose kind the system does not publish", async () => {
    renderRoute("/systems/dock-scheduling/openapi");
    expect(await screen.findByRole("heading", { name: "No OpenAPI document" }, LAZY)).toBeInTheDocument();
  });

  it("answers an unknown page with an explanation, not a crash", async () => {
    renderRoute("/systems/inventory-storage/swagger");
    expect(await screen.findByText("No such specification page", {}, LAZY)).toBeInTheDocument();
  });
});
