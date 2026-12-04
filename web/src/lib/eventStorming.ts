// Event storming over a snapshot: the fleet's messages read as an EventStorming
// wall. Pure functions (no React), derived only from what the REST API already
// answers: every message with its `triggers` / `triggeredBy` (the business
// triggers the System Assets bundles declare), the systems with their domain,
// and the services (a consumer is a service; its system is who reacts).
//
// Vocabulary (EventStorming, Alberto Brandolini):
// - a pivotal event crosses a boundary: it is published by one context and
//   another context reacts to it (a policy: "whenever X, Y happens");
// - the causal rank of a pivotal message is its distance from the start of the
//   cascade (longest path, cycles broken where the walk first closes them), so
//   the wall reads left to right as time;
// - a story is the cascade one starting event sets off across contexts (the
//   breadth-first tree of the reactions), told step by step;
// - a hot spot is a question the model leaves open: an event nobody consumes
//   with no reason given, or a command that raises nothing.
import type { Domain, Message, Ref, Service, System } from "../api/types";

export type StickyKind = "event" | "command" | "query" | "policy" | "aggregate" | "hotspot" | "system" | "actor";

/** A message of one context that leads to a message of another context. */
export type Reaction = {
  from: string;
  to: string;
  /** "event": the target context reacts to a published event (asynchronous policy); "call": a command or query leads to a call. */
  via: "event" | "call";
};

export type HotspotKind = "no-listener" | "no-outcome";
export type Hotspot = { kind: HotspotKind; message: string; system: string; text: string };

export type Beat = { id: string; depth: number; parent?: string };

export type Story = {
  /** The id of the message that starts the cascade. */
  id: string;
  title: string;
  system: string;
  domain: string;
  /** Breadth-first: the starting event first, then each reaction under the message that caused it. */
  beats: Beat[];
  /** Systems in the order they enter the story. */
  systems: string[];
  domains: string[];
  /** The longest chain of reactions (0 = nobody reacts). */
  depth: number;
  hotspots: Hotspot[];
};

/** The reactions between two systems (the big picture at context level). */
export type ContextLink = { from: string; to: string; reactions: Reaction[] };

export type StormModel = {
  messages: Map<string, Message>;
  systems: Map<string, System>;
  domains: Map<string, Domain>;
  /** Every cross-context reaction, deduplicated. */
  reactions: Reaction[];
  out: Map<string, Reaction[]>;
  in: Map<string, Reaction[]>;
  /** Messages an event reaction starts from or leads to (the pivotal events, and the few calls they make). */
  pivotal: Set<string>;
  /** Causal rank of every pivotal message (0 = starts a cascade). */
  rank: Map<string, number>;
  /** Reactions that close a cycle (drawn backwards). Keys `${from}>${to}`. */
  back: Set<string>;
  stories: Story[];
  /** Stories by every message they contain. */
  storiesOf: Map<string, Story[]>;
  contextLinks: ContextLink[];
  hotspots: Hotspot[];
  hotspotsOf: Map<string, Hotspot[]>;
  /** The system a consumer service belongs to (the service id when unknown). */
  systemOfService: (serviceId: string) => string;
};

const key = (a: string, b: string) => `${a}>${b}`;

/** "CustomerOrderPlaced" -> "Customer order placed"; "placeOrder" -> "Place order"; acronyms kept. */
export function humanize(name: string): string {
  const spaced = name
    .replace(/([a-z0-9])([A-Z])/g, "$1 $2")
    .replace(/([A-Z]+)([A-Z][a-z])/g, "$1 $2")
    .replace(/[_\-.]+/g, " ")
    .trim();
  const words = spaced.split(/\s+/).filter(Boolean);
  if (!words.length) return name;
  return words
    .map((w, i) => {
      if (/^[A-Z0-9]{2,}$/.test(w)) return w; // ASN, SKU, PO
      const lower = w.toLowerCase();
      return i === 0 ? lower.charAt(0).toUpperCase() + lower.slice(1) : lower;
    })
    .join(" ");
}

/** Wraps a label into at most `lines` lines of `width` characters (word boundaries, ellipsis when cut). */
export function wrap(text: string, width: number, lines: number): string[] {
  const out: string[] = [];
  let cur = "";
  const words = text.split(/\s+/).filter(Boolean);
  for (let i = 0; i < words.length; i++) {
    let w = words[i];
    if (w.length > width) w = `${w.slice(0, width - 1)}…`;
    const next = cur ? `${cur} ${w}` : w;
    if (next.length <= width) {
      cur = next;
      continue;
    }
    out.push(cur);
    cur = w;
    if (out.length === lines) {
      const last = out[lines - 1];
      out[lines - 1] = last.length >= width ? `${last.slice(0, width - 1)}…` : `${last}…`;
      return out;
    }
  }
  if (cur) out.push(cur);
  return out;
}

/** The ids of a ref list (dedupes, keeps order). */
const ids = (refs: Ref[]) => [...new Set(refs.map((r) => r.id))];

/**
 * Longest-path ranks over a directed graph, cycles broken by a depth-first walk
 * (an edge to a node still on the walk's stack is a back edge and does not rank).
 */
export function causalRanks(nodes: string[], next: (id: string) => string[]): { rank: Map<string, number>; back: Set<string> } {
  const state = new Map<string, 1 | 2>(); // 1 on the stack, 2 done
  const order: string[] = [];
  const back = new Set<string>();
  const visit = (start: string) => {
    // iterative DFS: deep cascades never overflow the stack
    const stack: { id: string; i: number; out: string[] }[] = [{ id: start, i: 0, out: next(start) }];
    state.set(start, 1);
    while (stack.length) {
      const top = stack[stack.length - 1];
      if (top.i < top.out.length) {
        const n = top.out[top.i++];
        const s = state.get(n);
        if (s === 1) back.add(key(top.id, n));
        else if (!s) {
          state.set(n, 1);
          stack.push({ id: n, i: 0, out: next(n) });
        }
      } else {
        state.set(top.id, 2);
        order.push(top.id);
        stack.pop();
      }
    }
  };
  for (const n of [...nodes].sort()) if (!state.has(n)) visit(n);
  const rank = new Map<string, number>(nodes.map((n) => [n, 0]));
  for (const n of order.reverse()) {
    const r = rank.get(n) ?? 0;
    for (const m of next(n)) if (!back.has(key(n, m)) && (rank.get(m) ?? 0) < r + 1) rank.set(m, r + 1);
  }
  return { rank, back };
}

export function buildModel(input: { messages: Message[]; systems: System[]; domains: Domain[]; services: Service[] }): StormModel {
  const messages = new Map(input.messages.map((m) => [m.id, m]));
  const systems = new Map(input.systems.map((s) => [s.id, s]));
  const domains = new Map(input.domains.map((d) => [d.id, d]));
  const svc = new Map(input.services.map((s) => [s.id, s.system.id]));
  const systemOfService = (id: string) => svc.get(id) ?? id;

  // --- reactions: a trigger whose two ends live in different systems
  const reactions: Reaction[] = [];
  const out = new Map<string, Reaction[]>();
  const inn = new Map<string, Reaction[]>();
  const seen = new Set<string>();
  for (const m of input.messages) {
    for (const t of m.triggers) {
      const to = messages.get(t.id);
      if (!to || to.id === m.id || to.system.id === m.system.id || seen.has(key(m.id, to.id))) continue;
      seen.add(key(m.id, to.id));
      const r: Reaction = { from: m.id, to: to.id, via: m.kind === "event" ? "event" : "call" };
      reactions.push(r);
      out.set(m.id, [...(out.get(m.id) ?? []), r]);
      inn.set(to.id, [...(inn.get(to.id) ?? []), r]);
    }
  }
  const eventOut = (id: string) => (out.get(id) ?? []).filter((r) => r.via === "event").map((r) => r.to);

  const pivotal = new Set<string>();
  for (const r of reactions) {
    if (r.via !== "event") continue;
    pivotal.add(r.from);
    pivotal.add(r.to);
  }
  const { rank, back } = causalRanks([...pivotal], (id) => eventOut(id).filter((n) => pivotal.has(n)));

  // --- hot spots
  const hotspots: Hotspot[] = [];
  for (const m of input.messages) {
    if (m.kind === "event" && m.stream !== "analytics" && !m.noConsumerReason) {
      const listeners = new Set(m.consumers.map((c) => systemOfService(c.id)));
      listeners.delete(m.system.id);
      if (!listeners.size)
        hotspots.push({ kind: "no-listener", message: m.id, system: m.system.id, text: `Nobody consumes ${m.name} and no reason is declared: who needs to know?` });
    }
    if (m.kind === "command" && !m.triggers.length && !m.noEventReason)
      hotspots.push({ kind: "no-outcome", message: m.id, system: m.system.id, text: `${m.name} raises no declared event: what changes when it is called?` });
  }
  const hotspotsOf = new Map<string, Hotspot[]>();
  for (const h of hotspots) hotspotsOf.set(h.message, [...(hotspotsOf.get(h.message) ?? []), h]);

  // --- stories: one per starting event (every incoming event reaction closes a cycle)
  const starts = [...pivotal]
    .filter((id) => messages.get(id)?.kind === "event" && eventOut(id).length > 0)
    .filter((id) => (inn.get(id) ?? []).every((r) => r.via !== "event" || back.has(key(r.from, r.to))))
    .sort();
  const stories: Story[] = starts.map((id) => story(id));
  stories.sort((a, b) => b.beats.length - a.beats.length || a.title.localeCompare(b.title));

  function story(root: string): Story {
    const m = messages.get(root)!;
    const beats: Beat[] = [{ id: root, depth: 0 }];
    const inStory = new Set([root]);
    for (let i = 0; i < beats.length; i++) {
      const b = beats[i];
      if (messages.get(b.id)?.kind !== "event") continue; // a call ends its branch
      for (const n of eventOut(b.id).sort((x, y) => (messages.get(x)?.name ?? x).localeCompare(messages.get(y)?.name ?? y))) {
        if (inStory.has(n)) continue;
        inStory.add(n);
        beats.push({ id: n, depth: b.depth + 1, parent: b.id });
      }
    }
    const systemsIn: string[] = [];
    for (const b of beats) {
      const s = messages.get(b.id)!.system.id;
      if (!systemsIn.includes(s)) systemsIn.push(s);
    }
    const domainsIn = [...new Set(systemsIn.map((s) => systems.get(s)?.domain.id ?? messages.get(root)!.domain.id))];
    return {
      id: root,
      title: humanize(m.name),
      system: m.system.id,
      domain: systems.get(m.system.id)?.domain.id ?? m.domain.id,
      beats,
      systems: systemsIn,
      domains: domainsIn,
      depth: Math.max(...beats.map((b) => b.depth)),
      hotspots: beats.flatMap((b) => hotspotsOf.get(b.id) ?? []),
    };
  }
  const storiesOf = new Map<string, Story[]>();
  for (const s of stories) for (const b of s.beats) storiesOf.set(b.id, [...(storiesOf.get(b.id) ?? []), s]);

  // --- context links (big picture at context level)
  const links = new Map<string, ContextLink>();
  for (const r of reactions) {
    if (r.via !== "event") continue;
    const a = messages.get(r.from)!.system.id;
    const b = messages.get(r.to)!.system.id;
    const l = links.get(key(a, b)) ?? { from: a, to: b, reactions: [] };
    l.reactions.push(r);
    links.set(key(a, b), l);
  }

  return {
    messages,
    systems,
    domains,
    reactions,
    out,
    in: inn,
    pivotal,
    rank,
    back,
    stories,
    storiesOf,
    contextLinks: [...links.values()].sort((x, y) => y.reactions.length - x.reactions.length),
    hotspots,
    hotspotsOf,
    systemOfService,
  };
}

/** The commands (or other same-context messages) that raise a message inside its own context. */
export function raisedBy(model: StormModel, id: string): Message[] {
  const m = model.messages.get(id);
  if (!m) return [];
  return ids(m.triggeredBy)
    .map((t) => model.messages.get(t))
    .filter((x): x is Message => !!x && x.system.id === m.system.id && x.kind !== "event");
}

/** The systems that consume an event but declare no reaction to it (they keep their own state). */
export function quietListeners(model: StormModel, id: string): string[] {
  const m = model.messages.get(id);
  if (!m) return [];
  const reacting = new Set((model.out.get(id) ?? []).map((r) => model.messages.get(r.to)!.system.id));
  return [...new Set(m.consumers.map((c) => model.systemOfService(c.id)))].filter((s) => s !== m.system.id && !reacting.has(s)).sort();
}

// ---------- the board of one context (process level) ----------

export type BoardRow = {
  /** The aggregate (entity) the row is about; undefined for events without one. */
  aggregate?: Ref;
  commands: Message[];
  events: Message[];
  /** What triggers the row from outside: events of other contexts this context reacts to. */
  upstream: Reaction[];
  /** What the row's events set off in other contexts. */
  downstream: Reaction[];
  /** Consumers of the row's events that declare no reaction. */
  listeners: string[];
  hotspots: Hotspot[];
};

export type Board = {
  system: System;
  rows: BoardRow[];
  /** Commands that raise no event of this context (on no row). */
  idleCommands: Message[];
  queries: Message[];
  upstream: Reaction[];
  downstream: Reaction[];
  stories: Story[];
};

export function board(model: StormModel, systemId: string): Board | undefined {
  const system = model.systems.get(systemId);
  if (!system) return undefined;
  const mine = [...model.messages.values()].filter((m) => m.system.id === systemId);
  const events = mine.filter((m) => m.kind === "event").sort((a, b) => (model.rank.get(a.id) ?? 0) - (model.rank.get(b.id) ?? 0) || a.name.localeCompare(b.name));
  const byAggregate = new Map<string, Message[]>();
  for (const e of events) {
    const k = e.entity?.id ?? "";
    byAggregate.set(k, [...(byAggregate.get(k) ?? []), e]);
  }
  const onRow = new Set<string>();
  const rows: BoardRow[] = [...byAggregate.entries()]
    .sort(([a], [b]) => (a === "" ? 1 : b === "" ? -1 : a.localeCompare(b)))
    .map(([, evs]) => {
      const commands = new Map<string, Message>();
      for (const e of evs) for (const c of raisedBy(model, e.id)) commands.set(c.id, c);
      for (const c of commands.keys()) onRow.add(c);
      const upstream = evs.flatMap((e) => model.in.get(e.id) ?? []);
      const downstream = evs.flatMap((e) => (model.out.get(e.id) ?? []).filter((r) => r.via === "event"));
      return {
        aggregate: evs[0].entity,
        commands: [...commands.values()].sort((a, b) => a.name.localeCompare(b.name)),
        events: evs,
        upstream,
        downstream,
        listeners: [...new Set(evs.flatMap((e) => quietListeners(model, e.id)))].sort(),
        hotspots: evs.flatMap((e) => model.hotspotsOf.get(e.id) ?? []),
      };
    });
  const byName = (a: Message, b: Message) => a.name.localeCompare(b.name);
  return {
    system,
    rows,
    idleCommands: mine.filter((m) => m.kind === "command" && !onRow.has(m.id)).sort(byName),
    queries: mine.filter((m) => m.kind === "query").sort(byName),
    upstream: mine.flatMap((m) => model.in.get(m.id) ?? []),
    downstream: mine.flatMap((m) => model.out.get(m.id) ?? []),
    stories: model.stories.filter((s) => s.systems.includes(systemId)),
  };
}

// ---------- the wall (big picture) ----------

export type WallLane = { id: string; label: string; to?: string; tint?: string };
export type WallRow = { id: string; lane: string; label: string; sub?: string; to?: string };
export type WallNode = { id: string; row: string; col: number; kind: StickyKind; title: string; sub?: string; to?: string; hot?: boolean };
export type WallEdge = { from: string; to: string; back?: boolean; label?: string; dashed?: boolean };
export type Wall = { lanes: WallLane[]; rows: WallRow[]; nodes: WallNode[]; edges: WallEdge[]; cols: number };

export const WALL = { labelW: 196, colW: 214, nodeW: 176, nodeH: 66, gap: 12, pad: 14, laneHead: 28, headH: 34 } as const;

export type Placed = { x: number; y: number; w: number; h: number };
export type WallLayout = {
  width: number;
  height: number;
  lanes: (WallLane & Placed)[];
  rows: (WallRow & Placed)[];
  nodes: Map<string, WallNode & Placed>;
};

/** Grid layout: lanes top to bottom, a row per lane member, one column per causal rank; stickies sharing a cell stack. */
export function layoutWall(w: Wall): WallLayout {
  const { labelW, colW, nodeW, nodeH, gap, pad, laneHead, headH } = WALL;
  const cell = new Map<string, WallNode[]>();
  for (const n of w.nodes) {
    const k = `${n.row}|${n.col}`;
    cell.set(k, [...(cell.get(k) ?? []), n]);
  }
  const nodes = new Map<string, WallNode & Placed>();
  const lanes: (WallLane & Placed)[] = [];
  const rows: (WallRow & Placed)[] = [];
  let y = headH;
  for (const lane of w.lanes) {
    const laneTop = y;
    y += laneHead;
    for (const row of w.rows.filter((r) => r.lane === lane.id)) {
      let tallest = 1;
      for (let c = 0; c < w.cols; c++) {
        const list = (cell.get(`${row.id}|${c}`) ?? []).sort((a, b) => a.title.localeCompare(b.title));
        tallest = Math.max(tallest, list.length);
        list.forEach((n, i) => nodes.set(n.id, { ...n, x: labelW + c * colW + (colW - nodeW) / 2, y: y + pad + i * (nodeH + gap), w: nodeW, h: nodeH }));
      }
      const h = pad * 2 + tallest * nodeH + (tallest - 1) * gap;
      rows.push({ ...row, x: 0, y, w: labelW + w.cols * colW, h });
      y += h;
    }
    lanes.push({ ...lane, x: 0, y: laneTop, w: labelW + w.cols * colW, h: y - laneTop });
    y += 10;
  }
  return { width: labelW + Math.max(1, w.cols) * colW, height: y, lanes, rows, nodes };
}

/** A cubic path from the right of one sticky to the left of another (looping over the top when it runs backwards). */
export function edgePath(a: Placed, b: Placed): string {
  const x1 = a.x + a.w;
  const y1 = a.y + a.h / 2;
  const x2 = b.x;
  const y2 = b.y + b.h / 2;
  if (x2 > x1 + 8) {
    const dx = Math.max(30, (x2 - x1) / 2);
    return `M${x1},${y1} C${x1 + dx},${y1} ${x2 - dx},${y2} ${x2},${y2}`;
  }
  // backwards or same column: leave right, loop above both, enter from the left
  const top = Math.min(a.y, b.y) - 22;
  return `M${x1},${y1} C${x1 + 60},${y1} ${x1 + 60},${top} ${(x1 + x2) / 2},${top} S${x2 - 60},${y2} ${x2},${y2}`;
}

const byRank = (model: StormModel) => (a: string, b: string) => (model.rank.get(a) ?? 0) - (model.rank.get(b) ?? 0) || a.localeCompare(b);

/** Lanes (domains) in the order their first pivotal message happens, then by name. */
function laneOrder(model: StormModel, domainOf: Map<string, string[]>): string[] {
  const first = (d: string) => Math.min(...(domainOf.get(d) ?? []).map((id) => model.rank.get(id) ?? 0));
  return [...domainOf.keys()].sort((a, b) => first(a) - first(b) || (model.domains.get(a)?.name ?? a).localeCompare(model.domains.get(b)?.name ?? b));
}

const systemPath = (id: string) => `/event-storming/systems/${encodeURIComponent(id)}`;
export const stormPaths = {
  index: "/event-storming",
  system: systemPath,
  story: (id: string) => `/event-storming/stories/${encodeURIComponent(id)}`,
  focus: (id: string, domain?: string) => `/event-storming?level=events&${domain ? `domain=${encodeURIComponent(domain)}&` : ""}focus=${encodeURIComponent(id)}`,
  domain: (id: string) => `/event-storming?domain=${encodeURIComponent(id)}`,
};

const messagePath = (m: Pick<Message, "kind" | "id">) => `/${m.kind === "event" ? "events" : m.kind === "command" ? "commands" : "queries"}/${encodeURIComponent(m.id)}`;
export { messagePath };

/**
 * The big picture as a wall. `level` "events": every pivotal message is a sticky
 * on its system's row, in its rank's column, arrows for every reaction.
 * "contexts": one card per reacting system (in the column of its earliest pivotal
 * message), one arrow per pair of systems with the number of reactions.
 * `domain` keeps that domain's systems and every system they exchange reactions with.
 */
export function bigPicture(model: StormModel, level: "events" | "contexts", domain?: string): Wall {
  const sysOf = (id: string) => model.messages.get(id)!.system.id;
  const domainOfSystem = (s: string) => model.systems.get(s)?.domain.id ?? "other";
  let keep = [...model.pivotal];
  if (domain) {
    const home = new Set(keep.filter((id) => domainOfSystem(sysOf(id)) === domain));
    const near = new Set(home);
    for (const r of model.reactions) {
      if (r.via !== "event") continue;
      if (home.has(r.from)) near.add(r.to);
      if (home.has(r.to)) near.add(r.from);
    }
    keep = [...near];
  }
  keep.sort(byRank(model));
  const kept = new Set(keep);
  const cols = keep.length ? Math.max(...keep.map((id) => model.rank.get(id) ?? 0)) + 1 : 1;

  const systemsOf = new Map<string, string[]>(); // domain -> pivotal ids
  for (const id of keep) {
    const d = domainOfSystem(sysOf(id));
    systemsOf.set(d, [...(systemsOf.get(d) ?? []), id]);
  }
  const lanes: WallLane[] = laneOrder(model, systemsOf).map((d) => ({ id: d, label: model.domains.get(d)?.name ?? d, to: stormPaths.domain(d), tint: d }));

  if (level === "contexts") {
    // Contexts ranked on their own reaction graph (who reacts to whom), cycles broken.
    const sysIds = [...new Set(keep.map(sysOf))];
    const keptLinks = model.contextLinks.filter((l) => l.reactions.some((r) => kept.has(r.from) && kept.has(r.to)));
    const nextSys = (s: string) => keptLinks.filter((l) => l.from === s && l.to !== s).map((l) => l.to);
    const { rank: sysRank, back: sysBack } = causalRanks(sysIds, nextSys);
    const firstCol = new Map(sysIds.map((s) => [s, sysRank.get(s) ?? 0]));
    const ctxCols = Math.max(0, ...firstCol.values()) + 1;
    const rows: WallRow[] = lanes.map((l) => ({ id: `lane:${l.id}`, lane: l.id, label: `${l.label}`, sub: "domain", to: `/domains/${encodeURIComponent(l.id)}` }));
    const nodes: WallNode[] = [...firstCol.entries()].map(([s, col]) => {
      const sys = model.systems.get(s);
      const n = keep.filter((id) => sysOf(id) === s).length;
      const hot = model.hotspots.some((h) => h.system === s);
      return { id: `system:${s}`, row: `lane:${domainOfSystem(s)}`, col, kind: "system", title: sys?.name ?? s, sub: `${n} pivotal message${n === 1 ? "" : "s"}`, to: systemPath(s), hot };
    });
    const edges: WallEdge[] = keptLinks
      .filter((l) => l.from !== l.to)
      .map((l) => ({
        from: `system:${l.from}`,
        to: `system:${l.to}`,
        label: String(l.reactions.length),
        back: sysBack.has(key(l.from, l.to)) || (firstCol.get(l.to) ?? 0) <= (firstCol.get(l.from) ?? 0),
      }));
    return { lanes, rows, nodes, edges, cols: ctxCols };
  }

  const rowIds = new Map<string, string>(); // system -> lane
  for (const id of keep) rowIds.set(sysOf(id), domainOfSystem(sysOf(id)));
  const firstRank = (s: string) => Math.min(...keep.filter((id) => sysOf(id) === s).map((id) => model.rank.get(id) ?? 0));
  const rows: WallRow[] = [...rowIds.entries()]
    .sort(([a], [b]) => firstRank(a) - firstRank(b) || (model.systems.get(a)?.name ?? a).localeCompare(model.systems.get(b)?.name ?? b))
    .map(([s, lane]) => ({ id: s, lane, label: model.systems.get(s)?.name ?? s, sub: model.systems.get(s)?.classification, to: systemPath(s) }));
  const nodes: WallNode[] = keep.map((id) => {
    const m = model.messages.get(id)!;
    return {
      id,
      row: m.system.id,
      col: model.rank.get(id) ?? 0,
      kind: m.kind === "event" ? "event" : m.kind === "command" ? "command" : "query",
      title: humanize(m.name),
      sub: m.entity?.name,
      to: messagePath(m),
      hot: model.hotspotsOf.has(id),
    };
  });
  const edges: WallEdge[] = model.reactions
    .filter((r) => r.via === "event" && kept.has(r.from) && kept.has(r.to))
    .map((r) => ({ from: r.from, to: r.to, back: model.back.has(key(r.from, r.to)) }));
  return { lanes, rows, nodes, edges, cols };
}

/** One story as a wall: a row per system (in the order they enter), a column per step. */
export function storyWall(model: StormModel, s: Story): Wall {
  const domainOfSystem = (x: string) => model.systems.get(x)?.domain.id ?? "other";
  const laneIds = [...new Set(s.systems.map(domainOfSystem))];
  const lanes: WallLane[] = laneIds.map((d) => ({ id: d, label: model.domains.get(d)?.name ?? d, to: stormPaths.domain(d), tint: d }));
  const rows: WallRow[] = s.systems.map((x) => ({ id: x, lane: domainOfSystem(x), label: model.systems.get(x)?.name ?? x, sub: model.systems.get(x)?.classification, to: systemPath(x) }));
  const nodes: WallNode[] = s.beats.map((b) => {
    const m = model.messages.get(b.id)!;
    return {
      id: b.id,
      row: m.system.id,
      col: b.depth,
      kind: m.kind === "event" ? "event" : m.kind === "command" ? "command" : "query",
      title: humanize(m.name),
      sub: m.entity?.name,
      to: messagePath(m),
      hot: model.hotspotsOf.has(b.id),
    };
  });
  const edges: WallEdge[] = s.beats.filter((b) => b.parent).map((b) => ({ from: b.parent!, to: b.id }));
  // reactions between beats that are not the tree's own edges: the cascade joins itself
  const inStory = new Set(s.beats.map((b) => b.id));
  const tree = new Set(edges.map((e) => key(e.from, e.to)));
  for (const b of s.beats)
    for (const r of model.out.get(b.id) ?? [])
      if (r.via === "event" && inStory.has(r.to) && !tree.has(key(r.from, r.to))) edges.push({ from: r.from, to: r.to, dashed: true, back: model.back.has(key(r.from, r.to)) });
  return { lanes, rows, nodes, edges, cols: s.depth + 1 };
}
