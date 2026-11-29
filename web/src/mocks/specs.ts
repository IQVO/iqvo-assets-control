// Mock mode's specification documents (ADR 0008): one compact sample set (OpenAPI, AsyncAPI, MCP
// server card and primitives, A2A agent card) for the system SAMPLE_SYSTEM, so the viewer pages can
// be exercised without the API. Every other system publishes none (the empty state). The real
// documents are hundreds of KiB each: they stay out of the fixtures.
export const SAMPLE_SYSTEM = "inventory-storage";
const BUNDLE = "2.0.7";
const COMMIT = "06ec0ed57a8dde252777c91f15831c51cf31ab9b";

const openapi = {
  openapi: "3.0.3",
  info: { title: "Inventory & Storage API", version: "1.0.0", description: "Mock sample: what is held where, and how much of it is usable." },
  tags: [{ name: "Stock" }],
  paths: {
    "/v1/stock/{sku}/availability": {
      get: {
        tags: ["Stock"],
        operationId: "getAvailability",
        summary: "Usable quantity of a SKU",
        parameters: [{ name: "sku", in: "path", required: true, schema: { type: "string" } }],
        responses: { "200": { description: "The availability", content: { "application/json": { schema: { $ref: "#/components/schemas/Availability" } } } } },
      },
    },
  },
  components: { schemas: { Availability: { type: "object", required: ["sku", "usable"], properties: { sku: { type: "string" }, onHand: { type: "integer" }, usable: { type: "integer" } } } } },
};

const asyncapi = {
  asyncapi: "2.6.0",
  info: { title: "Inventory & Storage Domain Events", version: "1.0.0", description: "Mock sample of the domain-event catalog." },
  defaultContentType: "application/cloudevents+json",
  channels: {
    "inventory-storage.events": {
      subscribe: { operationId: "publishStockEvents", summary: "Stock events", message: { $ref: "#/components/messages/ItemStowed" } },
    },
  },
  components: {
    messages: {
      ItemStowed: { name: "ItemStowed", title: "Item stowed", summary: "A unit was stowed into a bin.", payload: { $ref: "#/components/schemas/ItemStowed" } },
    },
    schemas: { ItemStowed: { type: "object", required: ["sku", "bin"], properties: { sku: { type: "string" }, bin: { type: "string" }, quantity: { type: "integer", minimum: 1 } } } },
  },
};

const serverCard = {
  name: "com.warehouse.wms/inventory-storage",
  title: "Inventory Storage MCP",
  version: BUNDLE,
  description: "Authoritative record of what is held where and how much of it is usable.",
  remotes: [{ type: "streamable-http", url: "http://localhost:8010/api/inventory-storage", protocolVersions: ["2025-11-25"] }],
};

const primitives = {
  tools: [
    {
      name: "check_availability",
      description: "Return the usable quantity for a SKU.",
      annotations: { readOnlyHint: true, idempotentHint: true },
      inputSchema: { type: "object", required: ["sku"], properties: { sku: { type: "string", description: "The SKU" } } },
    },
  ],
  resources: [],
  resourceTemplates: [{ uriTemplate: "inventory-storage://bins/{binId}", name: "bin", mimeType: "application/json" }],
  prompts: [],
};

const agentCard = {
  name: "inventory-storage",
  description: "Inventory & Storage agent (mock sample).",
  version: BUNDLE,
  supportedInterfaces: [{ url: "http://inventory-storage-a2a.warehouse-systems.svc.cluster.local:8093/", protocolBinding: "JSONRPC", protocolVersion: "1.0" }],
  capabilities: { streaming: false },
  defaultInputModes: ["application/json"],
  defaultOutputModes: ["application/json"],
  skills: [{ id: "availability", name: "Usable availability of a SKU", description: "How much of a SKU is usable.", tags: ["inventory", "read"] }],
};

type Doc = { kind: string; path: string; mediaType: string; specVersion: string; body: unknown };
const DOCS: Doc[] = [
  { kind: "openapi", path: `system/${BUNDLE}/openapi/openapi.yaml`, mediaType: "application/vnd.oai.openapi", specVersion: "3.0.3", body: openapi },
  { kind: "asyncapi", path: `system/${BUNDLE}/asyncapi/asyncapi.yaml`, mediaType: "application/vnd.aai.asyncapi+yaml", specVersion: "2.6.0", body: asyncapi },
  { kind: "mcp-server-card", path: `system/${BUNDLE}/mcp/server-card.json`, mediaType: "application/json", specVersion: "2025-11-25", body: serverCard },
  { kind: "mcp-primitives", path: `system/${BUNDLE}/mcp/primitives.json`, mediaType: "application/json", specVersion: "2025-11-25", body: primitives },
  { kind: "a2a-agent-card", path: `system/${BUNDLE}/a2a/agent-card.json`, mediaType: "application/json", specVersion: "1.0.0", body: agentCard },
];

const fakeDigest = (i: number) => `${i}`.padStart(64, "0");

/** The list of a system's documents, as GET /v1/systems/{id}/specifications answers it. */
export function specificationRefs(system: string) {
  if (system !== SAMPLE_SYSTEM) return [];
  return DOCS.map((d, i) => ({
    system,
    kind: d.kind,
    source: "bundle",
    path: d.path,
    version: BUNDLE,
    specVersion: d.specVersion,
    mediaType: d.mediaType,
    sha256: fakeDigest(i + 1),
    size: JSON.stringify(d.body).length,
    integrity: "verified",
    repository: `IQVO/${system}`,
    commit: COMMIT,
    links: { self: `/v1/systems/${system}/specifications/${d.kind}?source=bundle` },
  }));
}

/** One document's JSON body, or undefined when the system does not publish that kind. */
export function specificationBody(system: string, kind: string): unknown {
  return system === SAMPLE_SYSTEM ? DOCS.find((d) => d.kind === kind)?.body : undefined;
}
