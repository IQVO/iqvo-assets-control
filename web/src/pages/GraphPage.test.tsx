import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { GraphCanvasProps } from "../components/GraphCanvas";
import { viewModel } from "../lib/graphModel";
import { renderRoute } from "../test/render";

// Cytoscape needs a real canvas; the page logic (URL state, lens, detail,
// search -> focus, depth, You are here, cap notice) is what is under test.
vi.mock("../components/GraphCanvas", () => ({
  GraphCanvas: (p: GraphCanvasProps) => {
    const vm = viewModel(p.graph, { max: p.max, lens: p.lens, focus: p.focus });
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

  it("the lens and detail write the URL; a big lens is capped with a notice", async () => {
    const { router } = renderRoute("/graph");
    await screen.findByRole("button", { name: "node system:inventory-storage" });
    await userEvent.selectOptions(screen.getByRole("combobox", { name: "Lens" }), "all");
    await waitFor(() => expect(router.state.location.search).toBe("?lens=all"));
    expect(await screen.findByText(/resources \(the best-connected\)/)).toHaveTextContent(/Showing 400 of 1,593/);
    await userEvent.click(screen.getByRole("button", { name: /raise the limit to 800/ }));
    await waitFor(() => expect(router.state.location.search).toContain("cap=800"));
  });
});
