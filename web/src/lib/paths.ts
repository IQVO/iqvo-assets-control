// Routes of the resource pages, mirroring EventCatalog's docs URLs
// (/domains/<id>, /systems/<id>, /services/<id>, /events/<id>, ...).
import type { Ref } from "../api/types";
import { config } from "../config";

const enc = encodeURIComponent;
const BASE: Record<string, string> = {
  domain: "/domains",
  subdomain: "/domains",
  system: "/systems",
  service: "/services",
  container: "/containers",
  event: "/events",
  command: "/commands",
  query: "/queries",
  channel: "/channels",
  flow: "/flows",
  journey: "/journeys",
  entity: "/entities",
  user: "/owners",
  team: "/owners",
};

/** The resource page of a ref; undefined for actors (they have no page). */
export function refPath(r: Pick<Ref, "type" | "id">): string | undefined {
  const b = BASE[r.type];
  return b ? `${b}/${enc(r.id)}` : undefined;
}
export const graphPath = (focus?: string, lens?: string, extra = "") => {
  const sp = new URLSearchParams();
  if (lens) sp.set("lens", lens);
  if (focus) sp.set("focus", focus);
  const s = sp.toString();
  return `/graph${s ? `?${s}` : ""}${extra}`;
};
/** The services lens focused on a service with its containers expanded (ADR 0009). */
export const containersGraphPath = (serviceId: string) => graphPath(`service:${serviceId}`, "services", `&cx=${enc(serviceId)}`);
export const impactPath = (target: string) => `/impact?target=${enc(target)}`;

/** The specification page (and document) of a message's contract: its system's OpenAPI,
 * AsyncAPI, MCP or Agents (A2A) page with the document preselected. */
export function specPath(system: string, spec: { kind: string; source: string; path: string }): string {
  const page = spec.kind === "asyncapi" ? "asyncapi" : spec.kind === "openapi" ? "openapi" : spec.kind.startsWith("mcp") ? "mcp" : "agents";
  return `/systems/${enc(system)}/${page}?source=${enc(spec.source)}&path=${enc(spec.path)}`;
}

/** The display label of a specification kind. */
export function specLabel(kind: string): string {
  switch (kind) {
    case "openapi":
      return "OpenAPI";
    case "asyncapi":
      return "AsyncAPI";
    case "mcp-server-card":
    case "mcp-primitives":
      return "MCP";
    default:
      return "A2A";
  }
}

/** The lens a resource's embedded graph uses (EventCatalog <ArchitectureGraph/>). */
export function lensFor(type: string): string {
  switch (type) {
    case "domain":
    case "subdomain":
      return "domains";
    case "service":
    case "container":
      return "services";
    case "event":
    case "command":
    case "query":
    case "channel":
      return "message-flow";
    case "user":
    case "team":
      return "teams";
    default:
      return "systems";
  }
}

/** A catalogUrl is relative to the origin of the ecosystem's EventCatalog site. */
export function catalogHref(catalogUrl?: string): string | undefined {
  if (!catalogUrl) return undefined;
  if (/^https?:\/\//.test(catalogUrl)) return catalogUrl;
  return `${config().catalogOrigin ?? ""}${catalogUrl}`;
}
