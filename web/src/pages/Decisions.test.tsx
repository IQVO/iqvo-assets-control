import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { renderRoute } from "../test/render";

// the lazy graph chunk crashes jsdom (WebGL2RenderingContext) once it loads, and RouteError then replaces the page
vi.mock("../components/EmbeddedGraph", () => ({ default: () => null }));

// The decision records over the mock API (src/mocks/decisions.ts: three records of inventory-storage,
// two of dock-scheduling, two of the fleet's docs).
describe("decision records", () => {
  it("lists every record with its status and filters them", async () => {
    renderRoute("/decisions");
    const table = await screen.findByRole("table", { name: "Decision records" });
    expect(await within(table).findAllByRole("row")).toHaveLength(8); // head + 7
    expect(within(table).getByRole("link", { name: "Slotting follows demand" })).toHaveAttribute("href", "/decisions/inventory-storage%3A0003");
    await userEvent.selectOptions(screen.getByLabelText("Status"), "proposed");
    expect(await within(await screen.findByRole("table", { name: "Decision records" })).findAllByRole("row")).toHaveLength(2);
    expect(screen.getByText("Reschedule window")).toBeInTheDocument();
  });

  it("opens a record with its text, its relations and the contracts of its system", async () => {
    renderRoute("/decisions/inventory-storage%3A0003");
    expect(await screen.findByRole("heading", { level: 1, name: "Slotting follows demand" })).toBeInTheDocument();
    expect(await screen.findByText("Fast movers are slotted near the pack stations; the rest stay chaotic. The slotting plan arrives as an event.")).toBeInTheDocument();
    // the text, with its ADR mention linked to the superseded record
    const body = await screen.findByText((_, el) => el?.tagName === "P" && !!el.textContent?.startsWith("ADR 0002 ignored demand"));
    expect(await within(body).findByRole("link", { name: "ADR 0002" })).toHaveAttribute("href", "/decisions/inventory-storage%3A0002");
    const aside = screen.getByRole("complementary", { name: "Quick reference" });
    expect(await within(aside).findByRole("link", { name: "OpenAPI" })).toHaveAttribute("href", expect.stringContaining("/systems/inventory-storage/openapi?"));
    expect(within(aside).getByRole("link", { name: "AsyncAPI" })).toBeInTheDocument();
    expect(await within(aside).findByText("Supersedes")).toBeInTheDocument();
  });

  it("points a superseded record at the one that replaced it", async () => {
    renderRoute("/decisions/inventory-storage%3A0002");
    const note = await screen.findByRole("note");
    expect(await within(note).findByRole("link", { name: /ADR 0003: Slotting follows demand/ })).toHaveAttribute("href", "/decisions/inventory-storage%3A0003");
  });

  it("shows a fleet record without contracts", async () => {
    renderRoute("/decisions/warehouse-docs%3A0001");
    expect(await screen.findByRole("heading", { level: 1, name: "CloudEvents on every Kafka message" })).toBeInTheDocument();
    expect(screen.queryByText(/Contracts of/)).toBeNull();
  });

  it("answers an unknown record with an explanation", async () => {
    renderRoute("/decisions/nope%3A0001");
    expect(await screen.findByText(/not in the snapshot/i)).toBeInTheDocument();
  });

  it("adds the records to a system's page, its tab bar and its own list", async () => {
    renderRoute("/systems/inventory-storage");
    const nav = await screen.findByRole("navigation", { name: "System pages" });
    expect(await within(nav).findByRole("link", { name: /Decisions\s*3/ })).toHaveAttribute("href", "/systems/inventory-storage/decisions");
    expect(await screen.findByRole("heading", { name: /Decision records/ })).toBeInTheDocument();
    expect(await screen.findByRole("link", { name: "Slotting follows demand" })).toBeInTheDocument();
  });

  it("lists a system's records on its own page, under the tab bar", async () => {
    renderRoute("/systems/dock-scheduling/decisions");
    expect(await screen.findByRole("heading", { level: 1, name: "Decision records" })).toBeInTheDocument();
    const nav = screen.getByRole("navigation", { name: "System pages" });
    expect(within(nav).getByRole("link", { name: /Decisions/ })).toHaveAttribute("aria-current", "page");
    expect(await screen.findByRole("link", { name: "dock-scheduling is a bounded context" })).toBeInTheDocument();
  });
});
