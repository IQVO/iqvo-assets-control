import { screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { renderRoute } from "../test/render";

// jsdom has no WebGL: the embedded architecture graph (a lazy chunk) cannot render here and is
// not what this page test is about.
vi.mock("../components/EmbeddedGraph", () => ({ default: () => null }));

// The message pages over the mock API (src/mocks/messageSpecs.ts derives Message.spec with the
// backend's rule): a command maps to its system's OpenAPI, an event to the producer's AsyncAPI,
// an MCP tool to the primitives document — each with a link to the rendered specification page.
describe("message contract", () => {
  it("maps a command to its OpenAPI document, operation and rendered spec page", async () => {
    renderRoute("/commands/delivery-promise-api-quoteDeliveryOffers");
    const contract = await screen.findByRole("region", { name: "Contract" }, { timeout: 10000 });
    expect(contract).toHaveTextContent("OpenAPI");
    expect(contract).toHaveTextContent("system/1.2.0/apis/openapi.yaml");
    expect(contract).toHaveTextContent("POST /delivery-quotes");
    expect(contract).toHaveTextContent("quoteDeliveryOffers");
    const open = screen.getByRole("link", { name: "Open the OpenAPI specification →" });
    expect(open).toHaveAttribute("href", "/systems/delivery-promise/openapi?source=bundle&path=system%2F1.2.0%2Fapis%2Fopenapi.yaml");
  });

  it("maps an event to the producer's AsyncAPI document", async () => {
    renderRoute("/events/com.retailnetwork.commerce.delivery-promise.deliveryoffer.DeliveryOfferQuoted");
    const contract = await screen.findByRole("region", { name: "Contract" }, { timeout: 10000 });
    expect(contract).toHaveTextContent("AsyncAPI");
    expect(contract).toHaveTextContent("specs/delivery-promise/asyncapi.yaml");
    expect(contract).toHaveTextContent("ecosystem copy");
    expect(contract).toHaveTextContent("DeliveryOfferQuoted");
    expect(screen.getByRole("link", { name: "Open the AsyncAPI specification →" })).toHaveAttribute(
      "href",
      "/systems/delivery-promise/asyncapi?source=ecosystem&path=specs%2Fdelivery-promise%2Fasyncapi.yaml",
    );
  });

  it("maps an MCP tool to the primitives document of its server", async () => {
    renderRoute("/queries/amr-fleet-control-mcp-get_fleet");
    const contract = await screen.findByRole("region", { name: "Contract" }, { timeout: 10000 });
    expect(contract).toHaveTextContent("MCP");
    expect(contract).toHaveTextContent("system/1.0.0/mcp/primitives.json");
    expect(screen.getByRole("link", { name: "Open the MCP specification →" })).toHaveAttribute(
      "href",
      "/systems/amr-fleet-control/mcp?source=bundle&path=system%2F1.0.0%2Fmcp%2Fprimitives.json",
    );
  });
});
