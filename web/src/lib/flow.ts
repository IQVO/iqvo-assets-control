// Flow logic (EventCatalog "Explore flows"): the order of the steps, the
// groups they belong to (Group by domain / system / team / domain then
// system), and the walk-through state machine (choose the way on at each
// branch).
import type { Flow, FlowStep, Message } from "../api/types";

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

/** Breadth-first order from the roots (the numbered steps list). */
export function ordered(f: Flow): FlowStep[] {
  const byId = new Map(f.steps.map((s) => [s.id, s]));
  const seen = new Set<string>();
  const out: FlowStep[] = [];
  const queue = roots(f).map((s) => s.id);
  while (queue.length) {
    const id = queue.shift()!;
    if (seen.has(id) || !byId.has(id)) continue;
    seen.add(id);
    out.push(byId.get(id)!);
    for (const n of byId.get(id)!.next) queue.push(n.stepId);
  }
  for (const s of f.steps) if (!seen.has(s.id)) out.push(s);
  return out;
}

/** Owning system / domain / owner of every message a flow's systems own. */
export function owningIndex(messages: Message[]): Map<string, Owning> {
  const m = new Map<string, Owning>();
  for (const x of messages) m.set(`${x.kind}:${x.id}`, { system: x.system, domain: x.domain, owner: x.owners.find((o) => o.type === "team") ?? x.owners[0] });
  return m;
}

/**
 * The group of each step. A step on a message belongs to the message's owning
 * system / domain / team; a step on a system to that system; an actor-only
 * step to "External" (EventCatalog's rule for actors and external systems);
 * anything unknown takes the group of the step before it.
 */
export function groupSteps(f: Flow, by: GroupBy, owning: Map<string, Owning>): Map<string, Group | undefined> {
  const out = new Map<string, Group | undefined>();
  if (by === "none") return out;
  const external: Group = { key: "g:external", label: "External" };
  const own = (s: FlowStep): Owning | undefined => {
    if (!s.resource) return undefined;
    if (s.resource.type === "system") {
      const sys = f.systems.find((x) => x.id === s.resource!.id) ?? s.resource;
      return { system: sys };
    }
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
  for (const s of ordered(f)) for (const n of s.next) if (!prev.has(n.stepId)) prev.set(n.stepId, s.id);
  for (const s of ordered(f)) {
    const o = own(s);
    if (o) out.set(s.id, groupOf(o));
    else if (!s.resource && s.actor && s.actor.kind !== "system") out.set(s.id, external);
    else out.set(s.id, prev.has(s.id) ? out.get(prev.get(s.id)!) : undefined);
  }
  return out;
}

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
