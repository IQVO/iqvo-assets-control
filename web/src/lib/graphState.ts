// The graph page keeps its whole view state in the URL (bookmarkable, like
// Kiali): granularity, filters, find/hide, layout, display toggles, focus and
// the current selection.
import type { Granularity, Provenance, Stream, Technology } from "../api/types";
import type { LayoutName } from "../components/CytoGraph";

export const TECHS: Technology[] = ["rest", "event", "mcp", "a2a"];
export const PROVS: Provenance[] = ["declared", "derived", "pinned"];
export const STREAMS: Stream[] = ["events", "analytics"];
export const LAYOUTS: { id: LayoutName; label: string }[] = [
  { id: "fcose", label: "Clustered" },
  { id: "dagre", label: "Flow (left → right)" },
  { id: "concentric", label: "Rank rings" },
];

export type GraphView = {
  granularity: Granularity;
  tech: Technology[];
  prov: Provenance[];
  streams: Stream[];
  domains: string[];
  focus?: string;
  depth: number;
  find: string;
  hide: string;
  layout: LayoutName;
  boxes: boolean;
  labels: boolean;
  rank: boolean;
  panel: boolean;
  sel?: string;
};

const list = <T extends string>(v: string | null, all: readonly T[], dflt: readonly T[]): T[] => {
  if (v === null) return [...dflt];
  if (v === "") return [];
  return v.split(",").filter((x): x is T => (all as readonly string[]).includes(x));
};

export function readView(sp: URLSearchParams): GraphView {
  const g = sp.get("g");
  const layout = sp.get("layout");
  return {
    granularity: g === "domain" || g === "event" ? g : "application",
    tech: list(sp.get("tech"), TECHS, TECHS),
    prov: list(sp.get("prov"), PROVS, PROVS),
    streams: list(sp.get("streams"), STREAMS, ["events"]),
    domains: (sp.get("domains") ?? "").split(",").filter(Boolean),
    focus: sp.get("focus") || undefined,
    depth: Math.min(4, Math.max(1, Number(sp.get("depth") ?? 1) || 1)),
    find: sp.get("find") ?? "",
    hide: sp.get("hide") ?? "",
    layout: layout === "dagre" || layout === "concentric" ? layout : "fcose",
    boxes: sp.get("boxes") !== "0",
    labels: sp.get("labels") === "1",
    rank: sp.get("rank") === "1",
    panel: sp.get("panel") !== "0",
    sel: sp.get("sel") || undefined,
  };
}

/** Writes only non-default values so URLs stay short. Keeps ?snapshot. */
export function writeView(v: GraphView, base: URLSearchParams): URLSearchParams {
  const sp = new URLSearchParams();
  const snap = base.get("snapshot");
  if (snap) sp.set("snapshot", snap);
  if (v.granularity !== "application") sp.set("g", v.granularity);
  if (v.tech.length !== TECHS.length) sp.set("tech", v.tech.join(","));
  if (v.prov.length !== PROVS.length) sp.set("prov", v.prov.join(","));
  if (!(v.streams.length === 1 && v.streams[0] === "events")) sp.set("streams", v.streams.join(","));
  if (v.domains.length) sp.set("domains", v.domains.join(","));
  if (v.focus) {
    sp.set("focus", v.focus);
    sp.set("depth", String(v.depth));
  }
  if (v.find) sp.set("find", v.find);
  if (v.hide) sp.set("hide", v.hide);
  if (v.layout !== "fcose") sp.set("layout", v.layout);
  if (!v.boxes) sp.set("boxes", "0");
  if (v.labels) sp.set("labels", "1");
  if (v.rank) sp.set("rank", "1");
  if (!v.panel) sp.set("panel", "0");
  if (v.sel) sp.set("sel", v.sel);
  return sp;
}

export function apiParams(v: GraphView) {
  return {
    granularity: v.granularity,
    technology: v.tech.length === TECHS.length ? undefined : v.tech.join(",") || "none",
    provenance: v.prov.length === PROVS.length ? undefined : v.prov.join(",") || "none",
    streams: v.streams.join(",") || "none",
    domain: v.domains.join(",") || undefined,
    focus: v.focus,
    depth: v.focus ? v.depth : undefined,
  };
}
