// Drawing pieces of the architecture graph canvas (components/GraphCanvas.tsx):
// constants, colour maths, the sigma programs, label / hover drawers, the
// model -> sigma attribute mapping and the camera fit. No React here.
import { createDrawCurvedEdgeLabel } from "@sigma/edge-curve";
import { createNodeBorderProgram } from "@sigma/node-border";
import type Sigma from "sigma";
import type { CameraState } from "sigma/types";
import type { GraphNode } from "../api/types";
import { FlowEdgeProgram } from "./edgeProgram";
import { lineOf, type EdgeKind, type ViewEdge, type ViewNode } from "./graphModel";
import { containerStyle, EDGE_STYLE, hullColor, NODE_SIZE, nodeStyle } from "./graphTheme";
import type { Positions } from "./layout";
import { C } from "./theme";

export type GraphMode = "map" | "topology";

// ---------------------------------------------------------------- constants

/** Graph coordinates are normalised against this fixed square (so the camera maths stay put while nodes move). */
export const WORLD = 1000;
export const TWEEN_MS = 520;
export const HOVER_MS = 160;
export const BG = C.ink2;
export const FONT = '"Bricolage", ui-sans-serif, system-ui, sans-serif';
export const MONO = '"JetBrains Mono", ui-monospace, Menlo, monospace';

const motionQuery = typeof window !== "undefined" ? window.matchMedia?.("(prefers-reduced-motion: reduce)") : undefined;
/** prefers-reduced-motion: no tweens, no camera glide, no flowing edges (read live: the user may flip it). */
export const reducedMotion = () => !!motionQuery?.matches;
export const easeInOut = (t: number) => (t < 0.5 ? 4 * t * t * t : 1 - (-2 * t + 2) ** 3 / 2);

// ---------------------------------------------------------------- colours

const rgbCache = new Map<string, [number, number, number, number]>();
export function rgba(c: string): [number, number, number, number] {
  let v = rgbCache.get(c);
  if (v) return v;
  if (c.startsWith("#")) {
    const n = Number.parseInt(c.slice(1, 7), 16);
    v = [(n >> 16) & 255, (n >> 8) & 255, n & 255, 1];
  } else {
    const m = c.match(/[\d.]+/g)?.map(Number) ?? [0, 0, 0, 1];
    v = [m[0], m[1], m[2], m[3] ?? 1];
  }
  rgbCache.set(c, v);
  return v;
}
/** Mixes colour a toward b by t (alpha mixed too). */
export function mix(a: string, b: string, t: number): string {
  if (t <= 0) return a;
  const x = rgba(a);
  const y = rgba(b);
  const f = (i: number) => Math.round(x[i] + (y[i] - x[i]) * t);
  return `rgba(${f(0)},${f(1)},${f(2)},${(x[3] + (y[3] - x[3]) * t).toFixed(3)})`;
}
export const withAlpha = (c: string, a: number) => {
  const x = rgba(c);
  return `rgba(${x[0]},${x[1]},${x[2]},${(x[3] * a).toFixed(3)})`;
};

// ---------------------------------------------------------------- programs

const NodeRing = createNodeBorderProgram({
  borders: [
    { size: { attribute: "ringSize", defaultValue: 0.16 }, color: { attribute: "ringColor" } },
    { size: { fill: true }, color: { attribute: "color" } },
  ],
});
// pictograms are stroked on a 2D layer above the disks, only where a disk is big enough to read one
export const NodeProgram = NodeRing;
export class EdgeProgram extends FlowEdgeProgram {}
EdgeProgram.prototype.drawLabel = createDrawCurvedEdgeLabel({ arrowHead: null, curvatureAttribute: "curvature", defaultCurvature: 0.08, keepLabelUpright: true });

export type NodeAttrs = {
  x: number;
  y: number;
  size: number;
  color: string;
  ringColor: string;
  ringSize: number;
  pictoColor: string;
  label: string;
  forceLabel: boolean;
  zIndex: number;
  rtype: string;
  domain?: string;
  rest: boolean;
  hub: boolean;
  isFocus: boolean;
  findings: number;
  node: GraphNode;
};
export type EdgeAttrs = { size: number; color: string; curvature: number; dashed: number; flow: number; zIndex: number; kind: EdgeKind; label?: string; view: ViewEdge };

// ---------------------------------------------------------------- labels

/**
 * Node labels below the disk, at a fixed, legible size. Labels never collide:
 * each frame keeps the boxes already drawn and skips a label that would
 * overlap one (small graphs give every hub room in the layout, so all show;
 * on big graphs sigma's label grid offers the biggest node per cell first,
 * and zooming in reveals the rest).
 */
export function makeDrawLabel() {
  let boxes: { x1: number; y1: number; x2: number; y2: number }[] = [];
  const draw = (ctx: CanvasRenderingContext2D, d: { x: number; y: number; size: number; label?: string | null; color: string } & Record<string, unknown>) => {
    if (!d.label) return;
    const domain = d.rtype === "domain" || d.rtype === "subdomain";
    // a domain is named on its hull (hull layer), not under its disk
    if (domain && d.hulls) return;
    const size = domain ? 12.5 : d.isFocus ? 14.5 : d.hub ? 12.5 : 11.5;
    ctx.font = `${domain || d.isFocus ? 700 : d.hub ? 600 : 500} ${size}px ${domain ? MONO : FONT}`;
    const text = domain ? String(d.label).toUpperCase() : String(d.label);
    const w = ctx.measureText(text).width;
    const y = d.y + d.size + 3;
    const box = { x1: d.x - w / 2 - 2, y1: y - 1, x2: d.x + w / 2 + 2, y2: y + size + 1 };
    if (!d.isFocus && boxes.some((b) => b.x1 < box.x2 && box.x1 < b.x2 && b.y1 < box.y2 && box.y1 < b.y2)) return;
    boxes.push(box);
    ctx.textAlign = "center";
    ctx.textBaseline = "top";
    ctx.lineJoin = "round";
    ctx.lineWidth = 3.5;
    ctx.strokeStyle = withAlpha(BG, 0.92);
    ctx.strokeText(text, d.x, y);
    ctx.fillStyle = domain ? hullColor(d.domain as string) : C.onDark;
    ctx.fillText(text, d.x, y);
  };
  return { draw, reset: () => (boxes = []) };
}

export function drawHover(ctx: CanvasRenderingContext2D, d: { x: number; y: number; size: number; label?: string | null; color: string } & Record<string, unknown>) {
  // a mint halo (the selection colour; amber stays for findings) and the label on a dark pill
  ctx.beginPath();
  ctx.arc(d.x, d.y, d.size + 4, 0, Math.PI * 2);
  ctx.strokeStyle = withAlpha(C.mint, 0.9);
  ctx.lineWidth = 2;
  ctx.stroke();
  if (!d.label) return;
  ctx.font = `600 12.5px ${FONT}`;
  const text = String(d.label);
  const w = ctx.measureText(text).width + 14;
  const y = d.y + d.size + 4;
  ctx.fillStyle = withAlpha(C.ink, 0.95);
  ctx.strokeStyle = withAlpha(C.mint, 0.6);
  ctx.lineWidth = 1;
  ctx.beginPath();
  ctx.roundRect(d.x - w / 2, y, w, 20, 6);
  ctx.fill();
  ctx.stroke();
  ctx.fillStyle = C.onDark;
  ctx.textAlign = "center";
  ctx.textBaseline = "middle";
  ctx.fillText(text, d.x, y + 10.5);
}

// ---------------------------------------------------------------- model -> attributes

export function nodeAttrs(n: ViewNode, o: { mode: GraphMode; focus?: string; maxIn: number; compact: boolean; big: boolean; labelAll: boolean }): Omit<NodeAttrs, "x" | "y"> {
  const ck = n.type === "container" ? (n.node as { containerKind?: string }).containerKind : undefined;
  const st = n.type === "container" ? containerStyle(ck) : nodeStyle(n.type);
  const isFocus = n.id === o.focus;
  const topo = o.mode === "topology" ? 1 + 1.4 * Math.sqrt(n.inbound / o.maxIn) : 1;
  const hubBoost = n.hub && !isFocus && n.type !== "domain" ? 1.18 : 1;
  const base = (NODE_SIZE[n.type] ?? 6) * (o.big ? 0.85 : 1) * (o.compact ? 0.9 : 1);
  const size = base * topo * hubBoost * (isFocus ? 1.9 : 1);
  const ring = isFocus ? C.mint : st.ring;
  const label = o.mode === "topology" && n.rank && n.hub ? `#${n.rank} ${n.label}` : n.label;
  const fade = (c: string) => mix(c, BG, 0.78);
  return {
    size,
    color: n.rest ? fade(st.fill) : st.fill,
    ringColor: n.rest ? fade(st.ring) : ring,
    ringSize: isFocus ? 0.24 : 0.16,
    pictoColor: n.rest ? fade(st.fill) : st.icon,
    label,
    // small graphs label every hub (the layout kept room); big ones let sigma's label grid pick the biggest per cell
    forceLabel: !n.rest && (o.labelAll ? n.hub : isFocus || n.type === "domain"),
    zIndex: n.rest ? 0 : isFocus ? 3 : n.hub ? 2 : 1,
    rtype: n.type === "container" ? `container-${ck ?? "application"}` : n.type,
    domain: n.domainId,
    rest: !!n.rest,
    hub: n.hub,
    isFocus,
    findings: n.findings,
    node: n.node,
  };
}

export function edgeAttrs(e: ViewEdge, o: { big: boolean; mode: GraphMode; labels: boolean }): EdgeAttrs {
  const st = EDGE_STYLE[e.kind];
  const line = lineOf(e.provenance);
  const strength = line === "declared" ? 1 : line === "catalog" ? 0.85 : 0.6;
  const alpha = (o.big ? 0.75 : 0.95) * strength * (e.kind === "owns" ? (o.big ? 0.3 : 0.55) : e.kind === "runs" ? 0.8 : 1);
  const size = (o.big ? 0.75 : 1) * (0.9 + Math.min(1.8, Math.log2(e.weight + 1) * 0.45) + (line === "declared" ? 0.35 : 0)) * (e.kind === "owns" || e.kind === "runs" ? 0.7 : 1);
  return {
    size,
    color: withAlpha(st.color, alpha),
    curvature: e.curvature,
    dashed: st.dashed ? 1 : 0,
    flow: 0,
    zIndex: 0,
    kind: e.kind,
    label: o.labels ? (e.weight > 1 ? String(e.weight) : (e.label ?? undefined)) : undefined,
    view: e,
  };
}

// ---------------------------------------------------------------- camera

export type BBox = { x1: number; y1: number; x2: number; y2: number };
export function bboxOf(pos: Positions, ids: Iterable<string>, pad = 0): BBox | undefined {
  let b: BBox | undefined;
  for (const id of ids) {
    const p = pos[id];
    if (!p) continue;
    if (!b) b = { x1: p.x, y1: p.y, x2: p.x, y2: p.y };
    else {
      b.x1 = Math.min(b.x1, p.x);
      b.y1 = Math.min(b.y1, p.y);
      b.x2 = Math.max(b.x2, p.x);
      b.y2 = Math.max(b.y2, p.y);
    }
  }
  return b && { x1: b.x1 - pad, y1: b.y1 - pad, x2: b.x2 + pad, y2: b.y2 + pad };
}

/**
 * The camera state that frames `b` (graph coordinates) in the canvas below
 * `top` px, with `pad` px around. The world is a fixed square, so framed
 * coordinates are an affine map of graph ones and the ratio has a closed form.
 */
export function fitState(r: Sigma, b: BBox, pad: number, top: number, right = 0, maxZoomIn = 2.2): CameraState {
  const { width: W, height: H } = r.getDimensions();
  // a narrow canvas ignores the right inset (the legend then covers the graph rather than squeezing it)
  if (W - right < 520) right = 0;
  const small = Math.min(W, H);
  const fw = (b.x2 - b.x1) / (2 * WORLD);
  const fh = (b.y2 - b.y1) / (2 * WORLD);
  const ratio = Math.max((small * fw) / Math.max(40, W - right - 2 * pad), (small * fh) / Math.max(40, H - top - 2 * pad), 1 / (maxZoomIn * 4));
  const cx = 0.5 + (b.x1 + b.x2) / 2 / (2 * WORLD);
  const cy = 0.5 + (b.y1 + b.y2) / 2 / (2 * WORLD);
  const cand: CameraState = { x: cx, y: cy, ratio, angle: 0 };
  // shift so the box centre lands in the middle of the uncovered part of the canvas
  const at = r.framedGraphToViewport({ x: cx, y: cy }, { cameraState: cand });
  const want = { x: (W - right) / 2, y: top + (H - top) / 2 };
  const a = r.viewportToFramedGraph(at, { cameraState: cand });
  const w2 = r.viewportToFramedGraph(want, { cameraState: cand });
  return { ...cand, x: cx + (a.x - w2.x), y: cy + (a.y - w2.y) };
}

