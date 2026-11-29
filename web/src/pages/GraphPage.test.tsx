import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { GraphCanvasProps } from "../components/GraphCanvas";
import { viewModel } from "../lib/graphModel";
import { renderRoute } from "../test/render";

// The WebGL canvas needs a GPU; the page logic (URL state, lens, detail,
// search -> focus, depth, rest, You are here, legend filters, counters) is
// what is under test.
vi.mock("../components/GraphCanvas", () => ({
  GraphCanvas: (p: GraphCanvasProps) => {
    const vm = viewModel(p.graph, { max: p.max, lens: p.lens, focus: p.focus, hiddenTypes: p.hiddenTypes, hiddenKinds: p.hiddenKinds, context: p.context });
    queueMicrotask(() => p.onModel?.(vm));
    return (
      <ul aria-label="graph stub">
        {p.graph.nodes.slice(0, 30).map((n) => (
          <li key={n.id}>
            <button type="button" onClick={() => p.onTap?.(n)} onDoubleClick={() => p.onOpen?.(n)}>
              node {n.id}
            </button>
          </li>
        ))}
      </ul>
    );
  },
}));

describe("architecture graph page", () => {
  it("opens on the systems lens at a readable detail, grouped by domain", async () => {
    renderRoute("/graph");
    expect(await screen.findByRole("button", { name: "node system:inventory-storage" })).toBeInTheDocument();
    expect(screen.getByRole("combobox", { name: "Lens" })).toHaveValue("systems");
    expect(within(screen.getByRole("group", { name: "Detail" })).getByRole("button", { name: "1" })).toHaveAttribute("aria-pressed", "true");
    expect(screen.queryByRole("button", { name: /node service:/ })).not.toBeInTheDocument();
  });

  it("click focuses (pill + depth + You are here), the URL keeps it, double-click opens the page", async () => {
    const { router } = renderRoute("/graph");
    await userEvent.click(await screen.findByRole("button", { name: "node system:inventory-storage" }));
    await waitFor(() => expect(router.state.location.search).toContain("focus=system%3Ainventory-storage"));
    const pill = await screen.findByRole("group", { name: "Focused resource" });
    expect(await within(pill).findByText("Inventory Storage")).toBeInTheDocument();
    expect(await screen.findByLabelText("You are here")).toHaveTextContent("WMS");
    await userEvent.click(within(screen.getByRole("group", { name: "Depth" })).getByRole("button", { name: "2" }));
    await waitFor(() => expect(router.state.location.search).toContain("depth=2"));
    await userEvent.click(within(pill).getByRole("button", { name: "Clear focus" }));
    await waitFor(() => expect(router.state.location.search).not.toContain("focus"));
    fireEvent.doubleClick(await screen.findByRole("button", { name: "node system:inventory-storage" }));
    await waitFor(() => expect(router.state.location.pathname).toBe("/systems/inventory-storage"));
  });

  it("search -> focus", async () => {
    const { router } = renderRoute("/graph");
    const box = await screen.findByRole("combobox", { name: "Search and focus" });
    await userEvent.type(box, "Inventory Storage API");
    await userEvent.click(await screen.findByRole("option", { name: /Inventory Storage API/ }));
    await waitFor(() => expect(router.state.location.search).toContain("focus=service%3Ainventory-storage-api"));
  });

  it("the lens and detail write the URL; the whole fleet is drawn (no cap) and the counter says so", async () => {
    const { router } = renderRoute("/graph");
    await screen.findByRole("button", { name: "node system:inventory-storage" });
    await userEvent.selectOptions(screen.getByRole("combobox", { name: "Lens" }), "all");
    await waitFor(() => expect(router.state.location.search).toBe("?lens=all"));
    await waitFor(() => expect(screen.getByText(/resources ·/)).toHaveTextContent(/1,593 resources · [\d,]+ links/));
    expect(screen.queryByText(/the best-connected/)).not.toBeInTheDocument();
  });

  it("the legend lists types and edge kinds with counts, and each hides or shows its items", async () => {
    const { router } = renderRoute("/graph?lens=all");
    const types = await screen.findByRole("list", { name: /Resource types/ });
    const queries = await within(types).findByRole("button", { name: /Queries/ });
    expect(queries).toHaveAttribute("aria-pressed", "true");
    await userEvent.click(queries);
    await waitFor(() => expect(router.state.location.search).toContain("hide=query"));
    const kinds = screen.getByRole("list", { name: /Edge kinds/ });
    expect(within(kinds).getByRole("button", { name: /Event \(async\)/ })).toBeInTheDocument();
    await userEvent.click(within(kinds).getByRole("button", { name: /REST/ }));
    await waitFor(() => expect(router.state.location.search).toContain("kinds=rest"));
    expect(within(screen.getByRole("list", { name: /Edge kinds/ })).getByRole("button", { name: /REST/ })).toHaveAttribute("aria-pressed", "false");
  });

  it("a focus offers the rest of the graph hidden or faded, kept in the URL", async () => {
    const { router } = renderRoute("/graph?focus=system%3Ainventory-storage");
    await userEvent.click(within(await screen.findByRole("group", { name: "Rest of the graph" })).getByRole("button", { name: "Faded" }));
    await waitFor(() => expect(router.state.location.search).toContain("rest=fade"));
    await userEvent.click(within(await screen.findByRole("group", { name: "Focused resource" })).getByRole("button", { name: "Clear focus" }));
    await waitFor(() => expect(router.state.location.search).not.toContain("rest="));
  });
});
