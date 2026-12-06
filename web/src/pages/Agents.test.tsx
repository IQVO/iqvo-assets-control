// The Agent console (ADR 0014) end to end in jsdom: the real A2A JS SDK talks JSON-RPC to the mock agents
// (src/mocks/agents.ts, recorded cards), so these tests cover the wire shapes as well as the page.
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { setConfig } from "../config";
import { renderRoute } from "../test/render";
import { API } from "../test/setup";

const composer = () => screen.getByRole("textbox", { name: "Message" }) as HTMLTextAreaElement;

describe("Agent console", () => {
  it("lists every agent of the snapshot plus this registry's, with whether it answers here", async () => {
    renderRoute("/agents");
    expect(await screen.findByRole("heading", { name: "Agent console" })).toBeInTheDocument();
    const amr = (await screen.findByRole("link", { name: "Amr Fleet Control" })).closest("li")!;
    await waitFor(() => expect(within(amr).getByText(/^answers/)).toBeInTheDocument(), { timeout: 5000 });
    const pm = screen.getByRole("link", { name: "Product Master" }).closest("li")!;
    await waitFor(() => expect(within(pm).getByText("not in this deployment")).toBeInTheDocument(), { timeout: 5000 });
    expect(within(pm).getByText("L3")).toBeInTheDocument();
    const self = within(amr.closest("ul")!).getByRole("link", { name: "IQVO Assets Control" }).closest("li")!;
    expect(within(self).getByText("this registry")).toBeInTheDocument();
    await waitFor(() => expect(within(self).getByText("find_capability")).toBeInTheDocument(), { timeout: 5000 });
    expect(screen.getByRole("link", { name: /Agent console/ })).toHaveAttribute("href", "/agents");
  });

  it("filters to the agents that answer here", async () => {
    renderRoute("/agents");
    const box = await screen.findByRole("checkbox", { name: "Answering here only" });
    await waitFor(() => expect(screen.queryAllByText("checking…")).toHaveLength(0), { timeout: 8000 });
    await userEvent.click(box);
    expect(screen.queryByRole("link", { name: "Product Master" })).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Amr Fleet Control" })).toBeInTheDocument();
  });

  it("sends an L1 skill at once and shows the agent's answer", async () => {
    renderRoute("/agents/amr-fleet-control");
    await waitFor(() => expect(composer().value).toContain('"skill": "get_fleet"'), { timeout: 5000 });
    const send = screen.getByRole("button", { name: "Send" });
    await waitFor(() => expect(send).toBeEnabled(), { timeout: 5000 });
    await userEvent.click(send);
    expect(await screen.findByText(/Mock answer from .* to get_fleet\./, undefined, { timeout: 5000 })).toBeInTheDocument();
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(screen.getByText("Data part (JSON)")).toBeInTheDocument();
    expect(screen.getByText("Reached at").nextElementSibling).toHaveTextContent("http://localhost/api/a2a/amr-fleet-control");
    expect(screen.getByText("Advertised").nextElementSibling).toHaveTextContent("amr-fleet-control-a2a.warehouse-systems.svc.cluster.local");
  });

  it("shows an in-band problem answer", async () => {
    renderRoute("/agents/amr-fleet-control");
    await waitFor(() => expect(screen.getByRole("button", { name: "Send" })).toBeEnabled(), { timeout: 5000 });
    await userEvent.clear(composer());
    await userEvent.type(composer(), "what can you do?");
    await userEvent.click(screen.getByRole("button", { name: "Send" }));
    expect(await screen.findByText("Malformed request", undefined, { timeout: 5000 })).toBeInTheDocument();
  });

  it("asks for a confirmation before a skill with no declared authority, and cancelling sends nothing", async () => {
    renderRoute("/agents/fulfillment-execution");
    await userEvent.click(await screen.findByRole("button", { name: /complete_task/ }, { timeout: 5000 }));
    expect(composer().value).toContain('"skill": "complete_task"');
    await waitFor(() => expect(screen.getByRole("button", { name: "Send" })).toBeEnabled(), { timeout: 5000 });
    await userEvent.click(screen.getByRole("button", { name: "Send" }));
    const dlg = screen.getByRole("alertdialog");
    expect(dlg).toHaveTextContent("Confirm a call with no declared authority");
    expect(dlg).toHaveTextContent("complete_task on fulfillment-execution");
    await userEvent.click(within(dlg).getByRole("button", { name: "Cancel" }));
    expect(screen.getByText(/Nothing asked yet/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Send" }));
    await userEvent.click(within(screen.getByRole("alertdialog")).getByRole("button", { name: "Confirm and send" }));
    expect(await screen.findByText(/Mock answer from .* to complete_task\./, undefined, { timeout: 5000 })).toBeInTheDocument();
  });

  it("talks to this registry's own agent, known from its live card only", async () => {
    renderRoute("/agents/iqvo-assets-control");
    expect(await screen.findByRole("button", { name: /find_capability/ }, { timeout: 5000 })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /assess_change_impact/ })).toBeInTheDocument();
  });

  it("renders the registry agent's explorer answers like the Ask panel, the JSON one click away", async () => {
    const { container } = renderRoute("/agents/iqvo-assets-control");
    await userEvent.click(await screen.findByRole("button", { name: /explain_element/ }, { timeout: 5000 }));
    await waitFor(() => expect(composer().value).toContain('"target": "system:product-master"'));
    const send = screen.getByRole("button", { name: "Send" });
    await waitFor(() => expect(send).toBeEnabled(), { timeout: 5000 });
    await userEvent.click(send);
    await waitFor(() => expect(container.querySelector(".turn__rich .brief")).not.toBeNull(), { timeout: 5000 });
    expect(screen.getByRole("link", { name: "Slotting Optimization" })).toHaveAttribute("href", "/systems/slotting-optimization");
    expect(container.querySelector("details.turn__data")).not.toHaveAttribute("open");
  });

  it("says an agent this deployment does not run cannot be reached, and disables sending", async () => {
    renderRoute("/agents/product-master");
    expect(await screen.findByRole("heading", { name: "Not in this deployment" }, { timeout: 5000 })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Send" })).toBeDisabled();
  });

  it("answers an unknown agent and a deployment without an agent edge", async () => {
    renderRoute("/agents/no-such-context");
    expect(await screen.findByText("No A2A agent with this id", undefined, { timeout: 5000 })).toBeInTheDocument();
    setConfig({ apiBaseUrl: API });
    renderRoute("/agents");
    expect(await screen.findAllByText("The Agent console is off in this deployment")).not.toHaveLength(0);
  });
});
