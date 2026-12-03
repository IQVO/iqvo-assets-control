// System context map geometry (EventCatalog's /visualiser/system-context-map,
// one system at a time): the viewed system in the middle, its actors and the
// systems that depend on it on the left, the systems it depends on on the
// right. Pure functions, so the layout is unit-tested without a DOM.
//
// Owner rule: a line says how two systems communicate. Every technology of a
// relationship is its own line: an EVENT link is dashed and points from the
// publisher to the consumer; REST / MCP / A2A links are solid and point from
// the caller to the callee. A pair with event and REST links gets two lines.
import type { Actor, ContextMap, DependencyMessage, SystemRelationship, Technology } from "../api/types";

export type LinkKind = Technology | "actor";
export type Level = 1 | 2 | 3;

/** What travels on a line, in words (the label pill). */
export const LINK_LABEL: Record<LinkKind, string> = {
  event: "consumes events",
  rest: "calls via REST",
  mcp: "calls via MCP",
  a2a: "delegates via A2A",
  actor: "uses",
};
/** What one line carries, counted when the snapshot names its messages ("consumes 4 events"). */
export function linkLabel(kind: LinkKind, n: number): string {
  if (kind === "actor" || n === 0) return LINK_LABEL[kind];
  const s = n === 1 ? "" : "s";
  if (kind === "event") return `consumes ${n} event${s}`;
  return `${n} ${kind.toUpperCase()} call${s}`;
}

/** The messages one technology of a relationship carries (events, or the operations called). */
export function messagesOf(r: Pick<SystemRelationship, "messages"> | undefined, kind: LinkKind): DependencyMessage[] {
  return kind === "actor" || !r ? [] : r.messages.filter((m) => m.technology === kind);
}

/** Asynchronous links are dashed; synchronous ones solid. */
export const isAsync = (k: LinkKind) => k === "event";

/** Card height per level: 1 names, 2 + description and counts, 3 + domain and standard. */
export const CARD_H: Record<Level, number> = { 1: 58, 2: 112, 3: 138 };
export const CARD_W = 264;
export const ACTOR_W = 230;
export const ACTOR_H = 46;
export const CENTER_W = 288;
export const GAP_Y = 16;
/** Horizontal room between a column and the centre: the label pill sits on the straight stub. */
export const LANE = 236;
export const PAD = 24;
const PILL_H = 20;
const PILL_MAX = 132;

/** Sizes: `compact` fits a ~1,100 px wide map (laptops, tablets) without shrinking the text much. */
export type Geometry = { cardW: number; actorW: number; centerW: number; lane: number };
export const GEOMETRY: Record<"regular" | "compact", Geometry> = {
  regular: { cardW: CARD_W, actorW: ACTOR_W, centerW: CENTER_W, lane: LANE },
  compact: { cardW: 214, actorW: 194, centerW: 236, lane: 196 },
};
/** The map's width for a geometry (the toolbar picks the geometry that reads best at the available width). */
export const mapWidth = (g: Geometry) => PAD * 2 + g.cardW * 2 + g.lane * 2 + g.centerW;

export type CardNode = {
  key: string;
  kind: "actor" | "system" | "self";
  side: "left" | "right" | "center";
  x: number;
  y: number;
  w: number;
  h: number;
  actor?: Actor;
  rel?: SystemRelationship;
  systemId?: string;
  name: string;
};

export type Edge = {
  key: string;
  /** the card at the far end (not the viewed system) */
  card: string;
  kind: LinkKind;
  /** true: the arrow points at the viewed system */
  toCenter: boolean;
  label: string;
  /** "X consumes events from Y" etc., for titles and screen readers */
  sentence: string;
  /** what the line carries (empty for actors and for a dependency no message proves) */
  messages: DependencyMessage[];
  /** path drawn from the card to the viewed system */
  d: string;
  pill: { x: number; y: number; w: number };
};

export type Layout = { width: number; height: number; nodes: CardNode[]; edges: Edge[]; center: CardNode };

/** The technologies of a relationship as separate links, in a stable order. */
export function linkKinds(r: Pick<SystemRelationship, "technologies">): Technology[] {
  const order: Technology[] = ["event", "rest", "mcp", "a2a"];
  return order.filter((t) => r.technologies.includes(t));
}

/**
 * Direction of one link. `dependent` is the system that depends on the other
 * (consumes its events, calls it). Events flow from the provider to the
 * dependent; calls go from the dependent to the provider.
 */
export function flowsToProvider(kind: LinkKind): boolean {
  return kind !== "event";
}

export function sentence(kind: LinkKind, dependent: string, provider: string): string {
  if (kind === "event") return `${dependent} consumes events from ${provider}`;
  if (kind === "actor") return `${dependent} uses ${provider}`;
  if (kind === "a2a") return `${dependent} delegates to ${provider} via A2A`;
  return `${dependent} calls ${provider} via ${kind.toUpperCase()}`;
}

/** Pill width for a label (10px Bricolage averages ~5.9 px a glyph). */
export const pillWidth = (s: string) => Math.min(PILL_MAX, Math.round(s.length * 5.9 + 22));

/** The level that keeps the map readable: descriptions while a side holds at most six systems. */
export function defaultLevel(map: Pick<ContextMap, "actors" | "upstream" | "downstream">): Level {
  return Math.max(map.downstream.length + Math.ceil(map.actors.length / 2), map.upstream.length) <= 6 ? 2 : 1;
}

/** Horizontal tangent cubic from (x1,y1) to (x2,y2). */
function curve(x1: number, y1: number, x2: number, y2: number): string {
  const mx = (x1 + x2) / 2;
  return `C${mx},${y1} ${mx},${y2} ${x2},${y2}`;
}

export function layoutContextMap(map: ContextMap, level: Level, g: Geometry = GEOMETRY.regular): Layout {
  const ch = CARD_H[level];
  const { cardW, actorW, centerW, lane } = g;
  const left: CardNode[] = [];
  const right: CardNode[] = [];
  for (const a of map.actors) left.push({ key: `actor:${a.id}`, kind: "actor", side: "left", x: 0, y: 0, w: actorW, h: ACTOR_H, actor: a, name: a.name });
  for (const r of map.downstream) left.push({ key: `in:${r.system.id}`, kind: "system", side: "left", x: 0, y: 0, w: cardW, h: ch, rel: r, systemId: r.system.id, name: r.system.name });
  for (const r of map.upstream) right.push({ key: `out:${r.system.id}`, kind: "system", side: "right", x: 0, y: 0, w: cardW, h: ch, rel: r, systemId: r.system.id, name: r.system.name });

  const kindsOf = (n: CardNode): LinkKind[] => (n.kind === "actor" ? ["actor"] : linkKinds(n.rel!));
  const colH = (col: CardNode[]) => col.reduce((s, n) => s + n.h, 0) + Math.max(0, col.length - 1) * GAP_Y;
  const portsL = left.reduce((s, n) => s + kindsOf(n).length, 0);
  const portsR = right.reduce((s, n) => s + kindsOf(n).length, 0);
  const selfMin = 184; // the viewed system always shows its description, counts and domain
  const centerH0 = Math.max(selfMin, Math.max(portsL, portsR) * 18 + 56);
  const innerH = Math.max(colH(left), colH(right), centerH0);
  const centerH = Math.min(centerH0, innerH);

  const xL = PAD;
  const xC = PAD + cardW + lane;
  const xR = xC + centerW + lane;
  const width = xR + cardW + PAD;
  // every stub ends at the same x (after the widest pill), so the curves keep the cards' order: no crossings
  const labelOf = (n: CardNode, k: LinkKind) => linkLabel(k, messagesOf(n.rel, k).length);
  const widest = Math.max(0, ...[...left, ...right].flatMap((n) => kindsOf(n).map((k) => pillWidth(labelOf(n, k)))));
  const stubLen = Math.min(lane - 40, 14 + widest + 12);
  const height = innerH + PAD * 2;

  const place = (col: CardNode[], x: number, alignRight: boolean) => {
    let y = PAD + (innerH - colH(col)) / 2;
    for (const n of col) {
      n.x = alignRight ? x + cardW - n.w : x;
      n.y = y;
      y += n.h + GAP_Y;
    }
  };
  place(left, xL, true);
  place(right, xR, false);
  const center: CardNode = { key: `self:${map.system.id}`, kind: "self", side: "center", x: xC, y: PAD + (innerH - centerH) / 2, w: centerW, h: centerH, systemId: map.system.id, name: map.system.name };

  const edges: Edge[] = [];
  const route = (col: CardNode[], side: "left" | "right", ports: number) => {
    // ports along the viewed system's side, top to bottom in the order of the cards: no crossings
    const top = center.y + 44;
    const span = Math.max(0, center.y + center.h - 14 - top);
    let i = 0;
    for (const n of col) {
      const kinds = kindsOf(n);
      kinds.forEach((kind, j) => {
        const off = kinds.length === 1 ? 0 : (j - (kinds.length - 1) / 2) * (PILL_H + 6);
        const sy = n.y + n.h / 2 + off;
        const py = ports <= 1 ? center.y + center.h / 2 : top + (span * i) / (ports - 1);
        i += 1;
        const self = map.system.name;
        const other = n.name;
        // the dependent: a left card depends on the viewed system; the viewed system depends on a right card
        const dependent = side === "left" ? other : self;
        const provider = side === "left" ? self : other;
        const toProvider = flowsToProvider(kind);
        const toCenter = side === "left" ? toProvider : !toProvider;
        const label = labelOf(n, kind);
        const w = pillWidth(label);
        let d: string;
        let pill: Edge["pill"];
        if (side === "left") {
          const x1 = n.x + n.w;
          const stub = xC - lane + stubLen;
          d = `M${x1},${sy} H${stub} ${curve(stub, sy, xC, py)}`;
          pill = { x: xC - lane + 14, y: sy - PILL_H / 2, w };
        } else {
          const x1 = n.x;
          const stub = xR - stubLen;
          d = `M${x1},${sy} H${stub} ${curve(stub, sy, xC + centerW, py)}`;
          pill = { x: xR - 14 - w, y: sy - PILL_H / 2, w };
        }
        edges.push({ key: `${n.key}|${kind}`, card: n.key, kind, toCenter, label, sentence: sentence(kind, dependent, provider), messages: messagesOf(n.rel, kind), d, pill });
      });
    }
  };
  route(left, "left", portsL);
  route(right, "right", portsR);
  return { width, height, nodes: [...left, ...right], edges, center };
}

/** Zoom that shows the whole width, never above 1. */
export const fitWidth = (avail: number, width: number) => Math.min(1, Math.max(0.2, avail / width));
