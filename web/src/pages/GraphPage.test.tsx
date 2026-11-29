import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { CytoProps } from "../components/CytoGraph";
import { renderRoute } from "../test/render";

// Cytoscape needs a real canvas; the page logic (URL state, panel, toolbar)
// is what is under test here.
vi.mock("../components/CytoGraph", () => ({
  CytoGraph: (p: CytoProps) => (
    <ul aria-label="graph stub">
      {p.graph.nodes.map((n) => (
        <li key={n.id}>
          <button type="button" onClick={() => p.onSelect?.(n.id, "nodes")} onDoubleClick={() => p.onFocus?.(n)}>
            node {n.id}
          </button>
        </li>
      ))}
    </ul>
  ),
  nodeSubject: () => ({}),
}));

describe("graph page", () => {
  it("renders the ranked summary and keeps the selection in the URL", async () => {
    const { router } = renderRoute("/graph");
    expect(await screen.findByText(/Ranked by inbound edges/i)).toBeInTheDocument();
    const ranked = await screen.findAllByRole("listitem");
    expect(ranked.length).toBeGreaterThan(10);
    await userEvent.click(screen.getByRole("button", { name: "node inventory-storage" }));
    await waitFor(() => expect(router.state.location.search).toContain("sel=inventory-storage"));
    expect(await screen.findByRole("link", { name: "Open application" })).toBeInTheDocument();
  });

  it("double-click focuses the node (detail graph) and the granularity switch resets it", async () => {
    const { router } = renderRoute("/graph");
    await userEvent.dblClick(await screen.findByRole("button", { name: "node inventory-storage" }));
    await waitFor(() => expect(router.state.location.search).toContain("focus=inventory-storage"));
    expect(await screen.findByRole("group", { name: "Node detail graph" })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Domains" }));
    await waitFor(() => expect(router.state.location.search).toBe("?g=domain"));
  });
});
