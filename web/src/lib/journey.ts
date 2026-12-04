// Journeys (ADR 0012): plain-words helpers for the story view. A journey is an
// authored story of ordered stages; the hand-offs between adjacent stages are
// computed by the import: proven (a system tells the next stage), manual (a
// person or an agent starts it) or broken (nothing in the contracts links them).
import type { Journey, JourneyHandoff, JourneyHealth } from "../api/types";
import { TECH_LABEL } from "./format";

export type HandoffStatus = JourneyHandoff["status"];

/** What each hand-off status means, for readers who are not integration specialists. */
export const HANDOFF_TEXT: Record<HandoffStatus, { label: string; says: string }> = {
  proven: { label: "proven", says: "A system tells the next stage" },
  manual: { label: "manual", says: "A person or agent starts the next stage" },
  broken: { label: "broken", says: "No link found in the contracts" },
};

/** `returns-inspector` -> `returns inspector`. */
export const humanize = (s: string) => s.replace(/[-_]+/g, " ");

/** Who starts the journey, in words: "a person (shopper)", "the agent ops-agent", "the system checkout". */
export function actorText(a: NonNullable<Journey["actor"]> | { kind: string; name: string }): string {
  if (a.kind === "human") return humanize(a.name);
  if (a.kind === "agent") return `agent ${a.name}`;
  return a.name;
}
export const ACTOR_KIND_LABEL: Record<string, string> = { human: "person", agent: "agent", system: "system" };

/** The overall tone of a journey's health: any broken hand-off needs attention, a manual one is information, all proven is good. */
export function healthTone(h: JourneyHealth): "attn" | "info" | "ok" {
  if (h.broken > 0 || h.missingFlows > 0) return "attn";
  if (h.manual > 0) return "info";
  return "ok";
}
export const healthText = (h: JourneyHealth) => `${h.proven} proven · ${h.manual} manual · ${h.broken} broken`;

/**
 * The compact label of what carries a hand-off: the first proof's message and
 * technology ("CustomerOrderPlaced · Event"), else the first starter
 * ("returns inspector · inspectReturnLine"), with "+N more".
 */
export function carrierLabel(h: JourneyHandoff): { main: string; what: string; how: string; more: number } | undefined {
  if (h.proofs.length) {
    const p = h.proofs[0];
    const how = TECH_LABEL[p.technology] ?? p.technology;
    return { main: `${p.message.name} · ${how}`, what: p.message.name, how, more: h.proofs.length - 1 };
  }
  const starters = distinctStarters(h);
  if (starters.length) {
    const s = starters[0];
    return { main: `${humanize(s.actor.name)} · ${s.message.name}`, what: s.message.name, how: humanize(s.actor.name), more: starters.length - 1 };
  }
  return undefined;
}

/** Distinct starters of a hand-off by actor + command (the API lists one per flow). */
export function distinctStarters(h: JourneyHandoff) {
  const seen = new Set<string>();
  return h.starters.filter((s) => {
    const k = `${s.actor.kind}:${s.actor.name}|${s.message.id}`;
    if (seen.has(k)) return false;
    seen.add(k);
    return true;
  });
}

/** The stage a hand-off leaves and the one it reaches, by id. */
export function stageName(j: Journey, id: string): string {
  return j.stages.find((s) => s.id === id)?.name ?? id;
}
