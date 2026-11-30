// The architecture graph keeps its whole view state in the URL (EventCatalog:
// "your lens, focus, and filters are written to the URL"): lens, detail,
// focus + depth (+ whether the rest of the graph is hidden or faded), type /
// provenance / stream filters, the legend's hidden types and edge kinds, the
// Topology mode and its layout, and the node cap.
import type { Provenance } from "../api/types";
import { EDGE_KINDS, type EdgeKind } from "./graphTheme";
import type { LayoutName } from "./layout";

export const LENSES: { id: string; label: string; hint: string }[] = [
  { id: "systems", label: "Systems", hint: "Systems grouped by domain, with their services as you raise the detail" },
  { id: "domains", label: "Domains", hint: "Every domain and the resources grouped inside it" },
  { id: "services", label: "Services", hint: "Each service at the centre of the messages it sends and receives" },
  { id: "message-flow", label: "Message flow", hint: "Service → message → channel → service" },
  { id: "teams", label: "Teams", hint: "Owners and their footprint" },
  { id: "all", label: "All resources", hint: "Every resource and relationship" },
];
/** Detail layers per lens (internal/domain/fleet lensLayers). */
export const LENS_LAYERS: Record<string, number> = { systems: 4, domains: 4, services: 4, "message-flow": 1, teams: 4, all: 1 };
/** The detail a lens opens with in the UI: readable first (labels legible at fit-to-screen). */
export const UI_DEFAULT_DETAIL: Record<string, string> = { systems: "1", domains: "2", services: "1", "message-flow": "all", teams: "2", all: "all" };
export const FILTER_TYPES = ["domain", "system", "service", "event", "command", "query", "channel", "user", "team"];
export const PROVENANCES: Provenance[] = ["catalog", "declared", "derived", "pinned"];
export const STREAMS = ["events", "analytics"];
/** The WebGL canvas draws the whole fleet (1,600 nodes); the cap is a safety net for bigger estates. */
export const DEFAULT_CAP = 4000;
export const CAPS = [4000, 8000, 16000];
/** Types the legend can hide (client side, kept in ?hide=). */
export const LEGEND_TYPES = ["domain", "subdomain", "system", "service", "container", "event", "command", "query", "channel", "flow", "entity", "user", "team", "actor"];

export type GraphView = {
  lens: string;
  detail: string;
  focus?: string;
  depth: number;
  types: string[];
  prov: Provenance[];
  streams: string[];
  mode: "map" | "topology";
  layout: LayoutName;
  cap: number;
  /** Resource types hidden by the legend. */
  hide: string[];
  /** Edge kinds hidden by the legend. */
  kinds: EdgeKind[];
  /** With a focus: the rest of the lens hidden (default, like EventCatalog) or drawn faded. */
  rest: "hide" | "fade";
  /** Services lens: the services expanded into their C4 containers ("all" or service ids; ADR 0009). */
  cx: string[];
};

const csv = <T extends string>(v: string | null, all: readonly T[]): T[] => (v ? v.split(",").filter((x): x is T => (all as readonly string[]).includes(x)) : []);

export function readView(sp: URLSearchParams): GraphView {
  const lens = LENSES.some((l) => l.id === sp.get("lens")) ? sp.get("lens")! : "systems";
  const d = sp.get("detail");
  const maxDetail = LENS_LAYERS[lens];
  const detail = d === "all" || (d && Number(d) >= 1 && Number(d) <= maxDetail) ? d : UI_DEFAULT_DETAIL[lens];
  const layout = sp.get("layout");
  const cap = Number(sp.get("cap"));
  return {
    lens,
    detail: maxDetail === 1 ? "all" : detail,
    focus: sp.get("focus") || undefined,
    depth: Math.min(3, Math.max(1, Number(sp.get("depth") ?? 1) || 1)),
    types: csv(sp.get("types"), FILTER_TYPES),
    prov: csv(sp.get("provenance"), PROVENANCES),
    streams: csv(sp.get("streams"), STREAMS),
    mode: sp.get("mode") === "topology" ? "topology" : "map",
    layout: layout === "dagre" || layout === "concentric" ? layout : "fcose",
    cap: CAPS.includes(cap) ? cap : DEFAULT_CAP,
    hide: csv(sp.get("hide"), LEGEND_TYPES),
    kinds: csv(sp.get("kinds"), EDGE_KINDS),
    rest: sp.get("rest") === "fade" ? "fade" : "hide",
    cx: lens === "services" ? (sp.get("cx") ?? "").split(",").filter(Boolean) : [],
  };
}

/** Writes only non-default values so URLs stay short. Keeps ?snapshot. */
export function writeView(v: GraphView, base: URLSearchParams): URLSearchParams {
  const sp = new URLSearchParams();
  const snap = base.get("snapshot");
  if (snap) sp.set("snapshot", snap);
  if (v.lens !== "systems") sp.set("lens", v.lens);
  if (v.detail !== UI_DEFAULT_DETAIL[v.lens] && LENS_LAYERS[v.lens] > 1) sp.set("detail", v.detail);
  if (v.focus) {
    sp.set("focus", v.focus);
    if (v.depth !== 1) sp.set("depth", String(v.depth));
    if (v.rest === "fade") sp.set("rest", "fade");
  }
  if (v.types.length) sp.set("types", v.types.join(","));
  if (v.prov.length) sp.set("provenance", v.prov.join(","));
  if (v.streams.length) sp.set("streams", v.streams.join(","));
  if (v.mode !== "map") sp.set("mode", v.mode);
  if (v.mode === "topology" && v.layout !== "fcose") sp.set("layout", v.layout);
  if (v.cap !== DEFAULT_CAP) sp.set("cap", String(v.cap));
  if (v.hide.length) sp.set("hide", v.hide.join(","));
  if (v.kinds.length) sp.set("kinds", v.kinds.join(","));
  if (v.lens === "services" && v.cx.length) sp.set("cx", v.cx.includes("all") ? "all" : v.cx.join(","));
  return sp;
}

/** The /v1/graph query of a view. */
export function apiParams(v: GraphView) {
  return {
    lens: v.lens,
    detail: v.detail,
    focus: v.focus,
    depth: v.focus ? v.depth : undefined,
    types: v.types.join(",") || undefined,
    provenance: v.prov.join(",") || undefined,
    streams: v.streams.join(",") || undefined,
  };
}
