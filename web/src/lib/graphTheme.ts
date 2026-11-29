// The architecture graph's palette and type pictograms, from the landing-page
// tokens (src/styles/app.css :root). Amber is the findings signal only: no
// node fill, hull, edge or selection uses it.
import { C, domainTint } from "./theme";

/** Disk fill, ring and pictogram colour per resource type (EventCatalog: one colour per type). */
export const NODE_STYLE: Record<string, { fill: string; ring: string; icon: string }> = {
  domain: { fill: C.navy, ring: "#5f8fb8", icon: C.onDark },
  subdomain: { fill: C.navy, ring: "#5f8fb8", icon: C.onDark },
  system: { fill: C.blue, ring: C.blueHi, icon: C.onDark },
  service: { fill: C.blueHi, ring: "#9fcbef", icon: C.ink },
  event: { fill: C.mint, ring: "#8fe3cd", icon: C.ink },
  command: { fill: "#c7d6e0", ring: C.onDark, icon: C.ink },
  query: { fill: C.teal, ring: "#7fd8c0", icon: C.ink },
  channel: { fill: C.deep, ring: C.mint, icon: C.onDark },
  flow: { fill: C.onDark, ring: C.mint, icon: C.ink },
  entity: { fill: C.ink3, ring: C.mutedDark, icon: C.onDark },
  user: { fill: C.muted, ring: C.mutedDark, icon: C.onDark },
  team: { fill: C.muted, ring: C.mutedDark, icon: C.onDark },
  actor: { fill: C.muted, ring: C.mutedDark, icon: C.onDark },
  container: { fill: "#2f7fb8", ring: "#9fcbef", icon: C.onDark },
};
export const nodeStyle = (t: string) => NODE_STYLE[t] ?? NODE_STYLE.system;

/**
 * C4 containers (ADR 0009) are typed by what runs: one hue per container kind, from the same
 * blue / teal family as the services they belong to, with a light ring (never amber).
 */
export const CONTAINER_STYLE: Record<string, { fill: string; ring: string; icon: string }> = {
  application: { fill: "#2f7fb8", ring: "#9fcbef", icon: C.onDark },
  worker: { fill: "#3d8f9a", ring: "#8fe3cd", icon: C.onDark },
  frontend: { fill: "#8fb3d9", ring: C.onDark, icon: C.ink },
  agent: { fill: "#5f7fb0", ring: "#c7d6e0", icon: C.onDark },
  database: { fill: "#24506e", ring: "#7f9cb5", icon: C.onDark },
  cache: { fill: "#4a6172", ring: C.mutedDark, icon: C.onDark },
};
export const containerStyle = (kind?: string) => CONTAINER_STYLE[kind ?? ""] ?? CONTAINER_STYLE.application;

/** Base disk radius (px at the fit zoom) per type: the hubs of a lens are bigger. */
export const NODE_SIZE: Record<string, number> = { domain: 15, subdomain: 13, system: 9, service: 7, event: 4.6, command: 4.6, query: 4.6, channel: 6, flow: 6, entity: 5, user: 8, team: 8, actor: 7, container: 5 };

/**
 * How two resources talk, which decides the line: asynchronous events are
 * DASHED; synchronous REST, MCP and A2A calls are SOLID (owner rule). Every
 * edge has an arrowhead in the direction of the call or of the flow.
 */
/**
 * "triggers" is not communication between parties: handling a command raises an event inside the
 * one system that owns both, so it gets a thin muted line, apart from the communication colours.
 */
export type EdgeKind = "event" | "rest" | "mcp" | "a2a" | "triggers" | "runs" | "other" | "owns";
export const EDGE_KINDS: EdgeKind[] = ["event", "rest", "mcp", "a2a", "triggers", "runs", "other", "owns"];
export const EDGE_STYLE: Record<EdgeKind, { color: string; dashed: boolean; label: string; hint: string }> = {
  event: { color: C.mint, dashed: true, label: "Event (async)", hint: "publishes / consumes events, through channels" },
  rest: { color: C.blueHi, dashed: false, label: "REST", hint: "synchronous HTTP call: commands and queries" },
  mcp: { color: C.onDark, dashed: false, label: "MCP", hint: "synchronous MCP tool call" },
  a2a: { color: "#8fb3d9", dashed: false, label: "A2A", hint: "synchronous agent-to-agent call" },
  triggers: { color: "#7d93a3", dashed: false, label: "Triggers (inside a system)", hint: "handling a command raises an event in the same system" },
  runs: { color: "#7f9cb5", dashed: false, label: "Runs (container)", hint: "service → container: a service runs its containers: deployments, workers, agents, its database" },
  other: { color: C.mutedDark, dashed: false, label: "Other", hint: "relations whose technology is not declared anywhere" },
  owns: { color: "#5f7687", dashed: false, label: "Owns", hint: "team or owner → resource" },
};

/** Hull fill/stroke per domain: the domain tints (never amber). */
export function hullColor(domainId?: string): string {
  return domainTint(domainId);
}

// 24 x 24 stroke pictograms (Lucide-like, drawn for this app).
const ICON_PATHS: Record<string, string> = {
  domain: "M12 3 3 7.5l9 4.5 9-4.5L12 3Zm-9 9 9 4.5 9-4.5M3 16.5 12 21l9-4.5",
  subdomain: "M12 3 3 7.5l9 4.5 9-4.5L12 3Zm-9 9 9 4.5 9-4.5",
  system: "M4 5h16v5H4zM4 14h16v5H4zM8 7.5h.01M8 16.5h.01",
  service: "M12 8.5a3.5 3.5 0 1 0 0 7 3.5 3.5 0 0 0 0-7ZM12 2v3M12 19v3M2 12h3M19 12h3M4.9 4.9 7 7M17 17l2.1 2.1M4.9 19.1 7 17M17 7l2.1-2.1",
  event: "M13 2 4 14h7l-1 8 9-12h-7l1-8Z",
  command: "M5 12h13M13 6l6 6-6 6",
  query: "M10.5 4a6.5 6.5 0 1 0 0 13 6.5 6.5 0 0 0 0-13ZM15.5 15.5 21 21",
  channel: "M3 8c3-3 6 3 9 0s6 3 9 0M3 16c3-3 6 3 9 0s6 3 9 0",
  flow: "M5 6a2 2 0 1 0 0-.01M19 18a2 2 0 1 0 0 .01M7 6h7a4 4 0 0 1 0 8H10a4 4 0 0 0 0 8h7",
  entity: "M12 3c4.4 0 8 1.3 8 3s-3.6 3-8 3-8-1.3-8-3 3.6-3 8-3ZM4 6v12c0 1.7 3.6 3 8 3s8-1.3 8-3V6M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3",
  user: "M12 4a4 4 0 1 0 0 8 4 4 0 0 0 0-8ZM4 21a8 8 0 0 1 16 0",
  team: "M9 5a3.5 3.5 0 1 0 0 7 3.5 3.5 0 0 0 0-7ZM2.5 20a6.5 6.5 0 0 1 13 0M16 5.5a3 3 0 0 1 0 6M18 14.5a5.5 5.5 0 0 1 3.5 5.5",
  actor: "M12 4a4 4 0 1 0 0 8 4 4 0 0 0 0-8ZM4 21a8 8 0 0 1 16 0",
  // C4 containers, one pictogram per kind (the graph's rtype is container-<kind>)
  container: "M12 3 20 7.5v9L12 21l-8-4.5v-9L12 3Zm0 0v18M4 7.5l8 4.5 8-4.5",
  "container-application": "M12 3 20 7.5v9L12 21l-8-4.5v-9L12 3Zm0 9v9M4 7.5l8 4.5 8-4.5",
  "container-worker": "M12 8.5a3.5 3.5 0 1 0 0 7 3.5 3.5 0 0 0 0-7ZM12 3v3M12 18v3M3 12h3M18 12h3M5.6 5.6l2.1 2.1M16.3 16.3l2.1 2.1M5.6 18.4l2.1-2.1M16.3 7.7l2.1-2.1",
  "container-frontend": "M3 5h18v12H3zM3 9h18M8 21h8M12 17v4",
  "container-agent": "M8 8h8v8H8zM12 4v4M12 16v4M4 12h4M16 12h4M10 11h.01M14 11h.01",
  "container-database": "M12 3c4.4 0 8 1.3 8 3s-3.6 3-8 3-8-1.3-8-3 3.6-3 8-3ZM4 6v12c0 1.7 3.6 3 8 3s8-1.3 8-3V6M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3",
  "container-cache": "M4 7h16v4H4zM4 13h16v4H4zM8 9h.01M8 15h.01",
};

const pathCache = new Map<string, Path2D>();

/** A type's pictogram as a Path2D in a 24 x 24 box (stroked, never filled). */
export function iconPath(type: string): Path2D {
  const key = ICON_PATHS[type] ? type : "system";
  let p = pathCache.get(key);
  if (!p) {
    p = new Path2D(ICON_PATHS[key]);
    pathCache.set(key, p);
  }
  return p;
}

export const ICONS = ICON_PATHS;
