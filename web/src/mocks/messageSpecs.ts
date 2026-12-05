// Recorded fixtures older than the `spec` field of a message get it derived here, with the
// backend's own rule (internal/domain/fleet, linkMessageSpecs): an event maps to the producer's
// AsyncAPI, a REST operation to the OpenAPI of its system, an MCP tool to the primitives
// document and an A2A skill to the agent card. The paths are plausible bundle/ecosystem paths,
// not recorded ones. Copy on write, and a no-op on fixtures re-recorded from a backend that
// answers the field.
import type { Message } from "../api/types";
import type { Fixtures } from "./landscape";

type Spec = NonNullable<Message["spec"]>;

function specOf(m: Message): Spec | undefined {
  if (m.kind === "event") {
    return { kind: "asyncapi", source: "ecosystem", path: `specs/${m.system.id}/asyncapi.yaml`, repository: "IQVO/ecosystem" };
  }
  const version = m.service.version || "0.1.0";
  if (m.http) {
    return { kind: "openapi", source: "bundle", path: `system/${version}/apis/openapi.yaml`, repository: `IQVO/${m.system.id}` };
  }
  if (m.interface?.endsWith("-mcp")) {
    return { kind: "mcp-primitives", source: "bundle", path: `system/${version}/mcp/primitives.json`, repository: `IQVO/${m.system.id}` };
  }
  if (m.interface?.endsWith("-a2a")) {
    return { kind: "a2a-agent-card", source: "bundle", path: `system/${version}/a2a/agent-card.json`, repository: `IQVO/${m.system.id}` };
  }
  return undefined;
}

export function withMessageSpecs<T extends Fixtures>(fx: T): T {
  if (fx.messages.every((m) => m.spec !== undefined)) return fx;
  return { ...fx, messages: fx.messages.map((m) => (m.spec ? m : { ...m, spec: specOf(m) })) };
}
