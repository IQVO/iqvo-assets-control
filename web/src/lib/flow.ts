// Flow logic (EventCatalog "Explore flows"): the order of the steps, the
// groups they belong to (Group by domain / system / team / domain then
// system), and the walk-through state machine (choose the way on at each
// branch).
import type { Flow, FlowStep, Message, System } from "../api/types";

export type GroupBy = "none" | "domain" | "system" | "team" | "domain-system";
export const GROUP_OPTIONS: { id: GroupBy; label: string }[] = [
  { id: "none", label: "Nothing" },
  { id: "domain", label: "Domain" },
  { id: "system", label: "System" },
  { id: "team", label: "Team" },
  { id: "domain-system", label: "Domain, then system" },
];
export type Group = { key: string; label: string; parent?: Group };
export type Owning = { system?: { id: string; name: string }; domain?: { id: string; name: string }; owner?: { id: string; name: string } };

/** Steps nobody leads to: where the flow starts (several when it has several entry points). */
export function roots(f: Flow): FlowStep[] {
  const target = new Set(f.steps.flatMap((s) => s.next.map((n) => n.stepId)));
  const r = f.steps.filter((s) => !target.has(s.id));
  return r.length ? r : f.steps.slice(0, 1);
}

/** The numbered steps list: the API lists the steps rank by rank (entry points first). */
export const ordered = (f: Flow): FlowStep[] => f.steps;

/** Owning system / domain / owner (a team first) of the flow's systems and of their messages. */
export function owningIndex(messages: Message[], systems: System[] = []): Map<string, Owning> {
  const m = new Map<string, Owning>();
  const owner = (o: { type: string; id: string; name: string }[]) => o.find((x) => x.type === "team") ?? o[0];
  for (const x of systems) m.set(`system:${x.id}`, { system: { id: x.id, name: x.name }, domain: x.domain, owner: owner(x.owners) });
  for (const x of messages) m.set(`${x.kind}:${x.id}`, { system: x.system, domain: x.domain, owner: owner(x.owners) });
  return m;
}

/**
 * The group of each step. A step belongs to the system that performs it
 * (step.system, else a system it is about), to that system's domain or owning
 * team; a catalog step on a message to the message's owner. A person's or an
 * agent's step, and a derived step no system performs, is "External"
 * (EventCatalog's rule for actors and external systems); anything else takes
 * the group of the step before it.
 */
export function groupSteps(f: Flow, by: GroupBy, owning: Map<string, Owning>): Map<string, Group | undefined> {
  const out = new Map<string, Group | undefined>();
  if (by === "none") return out;
  const external: Group = { key: "g:external", label: "External" };
  const own = (s: FlowStep): Owning | undefined => {
    const sys = s.system ?? (s.resource?.type === "system" ? (f.systems.find((x) => x.id === s.resource!.id) ?? s.resource) : undefined);
    if (sys) return owning.get(`system:${sys.id}`) ?? { system: sys };
    if (f.source === "derived" || !s.resource) return undefined;
    return owning.get(`${s.resource.type}:${s.resource.id}`);
  };
  const groupOf = (o: Owning): Group | undefined => {
    const d = o.domain ? { key: `g:domain:${o.domain.id}`, label: o.domain.name } : undefined;
    const sys = o.system ? { key: `g:system:${o.system.id}`, label: o.system.name } : undefined;
    switch (by) {
      case "domain":
        return d;
      case "system":
        return sys;
      case "team":
        return o.owner ? { key: `g:team:${o.owner.id}`, label: o.owner.name } : undefined;
      default:
        return sys ? { ...sys, parent: d } : d;
    }
  };
  const prev = new Map<string, string>();
  for (const s of f.steps) for (const n of s.next) if (!prev.has(n.stepId)) prev.set(n.stepId, s.id);
  for (const s of f.steps) {
    const o = own(s);
    if (o) out.set(s.id, groupOf(o));
    else if (f.source === "derived" || (s.actor && s.actor.kind !== "system")) out.set(s.id, external);
    else out.set(s.id, prev.has(s.id) ? out.get(prev.get(s.id)!) : undefined);
  }
  return out;
}

/** Who performs a step, in words ("person: floor-lead", "agent: bot", a system's name), unless its title already starts with it. */
export function actorLabel(s: FlowStep): string | undefined {
  if (!s.actor || (s.actor.kind === "system" && s.title.startsWith(`${s.actor.name} `))) return undefined;
  if (s.actor.kind === "system") return s.actor.name;
  return `${s.actor.kind === "human" ? "person" : s.actor.kind}: ${s.actor.name}`;
}

// ---------- diagram sizing ----------
/** Below this zoom the 12 px step labels stop being readable. */
export const MIN_ZOOM = 0.72;
export const MAX_ZOOM = 1.1;
export const DIAGRAM_PAD = 28;
export const NODE_W = 212;
const CHARS_PER_LINE = 28;

/** Height of a step box: enough lines for its wrapped title. */
export const stepHeight = (title: string) => Math.max(50, 24 + Math.ceil(title.length / CHARS_PER_LINE) * 15);

/** The zoom that fits a diagram's width in the canvas, clamped to the readable range. */
export const fitZoom = (canvasWidth: number, graphWidth: number) => Math.max(MIN_ZOOM, Math.min(MAX_ZOOM, (canvasWidth - 2 * DIAGRAM_PAD) / Math.max(graphWidth, 1)));

/**
 * Top to bottom, unless that is too wide to read at the canvas width and left
 * to right fits it at a larger zoom (a flow with many entry points side by side).
 */
export function pickDirection(canvasWidth: number, tb: { w: number }, lr: { w: number }): "TB" | "LR" {
  const z = (w: number) => Math.min(MAX_ZOOM, (canvasWidth - 2 * DIAGRAM_PAD) / Math.max(w, 1));
  return z(tb.w) < MIN_ZOOM && z(lr.w) > z(tb.w) ? "LR" : "TB";
}

/** The canvas height that shows a diagram at a zoom (capped lower on phones, so the page still scrolls). */
export const canvasHeight = (graphHeight: number, zoom: number, phone = false) =>
  Math.round(Math.max(300, Math.min(phone ? 640 : 2000, graphHeight * zoom + 2 * DIAGRAM_PAD)));

export function groupCount(groups: Map<string, Group | undefined>): number {
  return new Set([...groups.values()].filter(Boolean).map((g) => g!.key)).size;
}

// ---------- walk-through ----------
export type Walk = { path: string[]; choice: number };
export const startWalk = (first: string): Walk => ({ path: [first], choice: 0 });
export function nextOf(f: Flow, w: Walk): FlowStep["next"] {
  const cur = f.steps.find((s) => s.id === w.path[w.path.length - 1]);
  return cur?.next ?? [];
}
export function advance(f: Flow, w: Walk): Walk {
  const opts = nextOf(f, w);
  const pick = opts[Math.min(w.choice, opts.length - 1)];
  return pick ? { path: [...w.path, pick.stepId], choice: 0 } : w;
}
export const back = (w: Walk): Walk => (w.path.length > 1 ? { path: w.path.slice(0, -1), choice: 0 } : w);

/**
 * How one step leads to the next, for the line style (owner rule: asynchronous
 * EVENT links dashed, synchronous calls solid). The same event on both steps
 * ("X publishes E" -> "Y handles E") is an event delivery; a step that calls a
 * command or a query is a synchronous REST call; anything else is the order of
 * the steps inside one system.
 */
export type StepLink = "event" | "rest" | "step";
export function stepLink(from: FlowStep, to: FlowStep): StepLink {
  const a = from.resource;
  const b = to.resource;
  if (a && b && a.type === "event" && b.type === "event" && a.id === b.id) return "event";
  if (b && (b.type === "command" || b.type === "query")) return "rest";
  return "step";
}
export const STEP_LINK_LABEL: Record<StepLink, string> = { event: "consumes event", rest: "calls via REST", step: "" };
