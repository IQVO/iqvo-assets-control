// The Ask panel's model (ADR 0015): which element is asked about (`?ask=<type>:<id>`), the questions offered for it
// (question chips per element type plus the briefing's own suggestions), and how the registry agent's answers read.
// Pure functions without runtime imports: the panel and the mock agent use them, and so does the fixture recorder
// (scripts/build-agent-fixtures.mjs imports this file through Node's type stripping), so a chip and its recorded
// answer always carry the same arguments.
import type { Briefing, ConnectionPaths, IntegrationOptions } from "../api/types";

/** The registry's own A2A skills (cmd/a2a). */
export type AskSkill = "explain_element" | "assess_change_impact" | "trace_connection" | "plan_integration" | "search_catalog" | "find_capability";

export type AskTarget = { type: string; id: string };

/** Element types the agent can brief (explain_element's target types, as the UI names them). */
const BRIEFABLE = new Set(["domain", "subdomain", "system", "service", "container", "event", "command", "query", "channel", "flow", "journey", "entity", "user", "team", "agent-surface"]);
/** Types assess_change_impact accepts. */
const IMPACT = new Set(["system", "service", "event", "command", "query", "channel"]);
/** Types trace_connection resolves to a system. */
const TRACE = new Set(["system", "service", "container", "event", "command", "query", "channel"]);
const MESSAGE = new Set(["event", "command", "query"]);

export const isAskable = (type: string) => BRIEFABLE.has(type);
export const isMessageType = (type: string) => MESSAGE.has(type);

/** `system:product-master` -> {type, id}; ids may contain colons (agent surfaces), types never do. */
export function parseTarget(raw: string | null | undefined): AskTarget | undefined {
  if (!raw) return undefined;
  const i = raw.indexOf(":");
  if (i <= 0 || i === raw.length - 1) return undefined;
  const type = raw.slice(0, i);
  if (!isAskable(type)) return undefined;
  return { type, id: raw.slice(i + 1) };
}
export const targetKey = (t: AskTarget) => `${t.type}:${t.id}`;

/** A question: a skill call with its arguments, or one that first needs the user to pick an element. */
export type Question = {
  key: string;
  label: string;
  skill: AskSkill;
  arguments: Record<string, unknown>;
  /** The chip opens a picker; the picked element fills this argument. */
  pick?: { argument: "to" | "consumer"; label: string; types: string[] };
};

/** Same skill + same arguments = same question, whatever the key order. */
export function questionKey(skill: string, args: Record<string, unknown>): string {
  return `${skill} ${stableJson(args)}`;
}
export function stableJson(v: unknown): string {
  if (Array.isArray(v)) return `[${v.map(stableJson).join(",")}]`;
  if (v && typeof v === "object") {
    const o = v as Record<string, unknown>;
    return `{${Object.keys(o)
      .filter((k) => o[k] !== undefined)
      .sort()
      .map((k) => `${JSON.stringify(k)}:${stableJson(o[k])}`)
      .join(",")}}`;
  }
  return JSON.stringify(v);
}

const q = (label: string, skill: AskSkill, args: Record<string, unknown>, pick?: Question["pick"]): Question => ({ key: pick ? `${skill} pick:${pick.argument} ${stableJson(args)}` : questionKey(skill, args), label, skill, arguments: args, pick });

/** The first question: the briefing of the element. */
export const briefQuestion = (t: AskTarget): Question => q("What is it and how does it fit?", "explain_element", { target: targetKey(t) });

/** Questions offered for an element: a static set per type, then the briefing's suggestions not already offered. */
export function questionsFor(t: AskTarget, name: string, briefing?: Pick<Briefing, "suggestions" | "system">): Question[] {
  const target = targetKey(t);
  const out: Question[] = [];
  if (MESSAGE.has(t.type)) out.push(q("Who produces and consumes it?", "explain_element", { target }));
  if (IMPACT.has(t.type)) out.push(q("What breaks if it changes?", "assess_change_impact", { target, depth: 3 }));
  if (t.type === "system") {
    out.push(q("How do I integrate with it?", "plan_integration", { provider: t.id }));
    out.push(q("How would my system integrate with it?", "plan_integration", { provider: t.id }, { argument: "consumer", label: "Your system (the consumer)", types: ["system"] }));
  }
  if (TRACE.has(t.type)) out.push(q("How is it connected to…?", "trace_connection", { from: target, maxHops: 6 }, { argument: "to", label: "Connected to", types: [...TRACE] }));
  out.push(q("Find similar elements", "search_catalog", { q: name, limit: 20 }));
  out.push(q("Which agent tools touch it?", "find_capability", { q: name }));
  const seen = new Set(out.filter((x) => !x.pick).map((x) => questionKey(x.skill, x.arguments)));
  const seenSkill = new Set(out.filter((x) => !x.pick).map((x) => x.skill));
  for (const s of briefing?.suggestions ?? []) {
    const args = (s.arguments ?? {}) as Record<string, unknown>;
    const key = questionKey(s.skill, args);
    if (seen.has(key)) continue;
    // search_catalog / find_capability on the same element are the static "find similar" / "agent tools"
    if ((s.skill === "search_catalog" || s.skill === "find_capability") && seenSkill.has(s.skill)) continue;
    seen.add(key);
    out.push(q(s.label, s.skill as AskSkill, s.skill === "trace_connection" ? { ...args, maxHops: 6 } : args));
  }
  return dedupe(out);
}

function dedupe(qs: Question[]): Question[] {
  const seen = new Set<string>();
  return qs.filter((x) => (seen.has(x.key) ? false : (seen.add(x.key), true)));
}

/** A question filled from a picker: the picked element becomes its `to` (a target) or `consumer` (a system id). */
export function fillPick(question: Question, picked: AskTarget, pickedName: string): Question {
  if (!question.pick) return question;
  const value = question.pick.argument === "to" ? targetKey(picked) : picked.id;
  const args = { ...question.arguments, [question.pick.argument]: value };
  const label = question.pick.argument === "to" ? `How is it connected to ${pickedName}?` : `How would ${pickedName} integrate with it?`;
  return q(label, question.skill, args);
}

/** Free text in the panel: a catalog search (never a language model). */
export const searchQuestion = (text: string): Question => q(`Search: “${text.trim()}”`, "search_catalog", { q: text.trim(), limit: 20 });

/** Adds the selected snapshot to a call (omitted for the latest, so answers stay cacheable and the mock keys stable). */
export function withSnapshotArg(args: Record<string, unknown>, snapshot?: string | null): Record<string, unknown> {
  return snapshot ? { ...args, snapshot } : args;
}

// ---------- answers ----------
/** assess_change_impact's answer (the agent's own shape, flatter than REST's Impact). */
export type AgentImpact = {
  snapshot: string;
  target: string;
  depth: number;
  affected: { type: string; id: string; name: string; distance: number; technologies: string[]; path: string[] }[] | null;
};
/** find_capability's answer. */
export type AgentCapability = {
  snapshot: string;
  query: string;
  total: number;
  matches: { id: string; name: string; kind: string; authority: string; system: string; release?: string; endpoint?: string; description?: string }[] | null;
};
/** search_catalog's answer. */
export type AgentSearch = { snapshot: string; query: string; total: number; hits: { type: string; id: string; label: string; domainId?: string; systemId?: string }[] | null };

export type SkillData =
  | { kind: "briefing"; value: Briefing }
  | { kind: "paths"; value: ConnectionPaths }
  | { kind: "integration"; value: IntegrationOptions }
  | { kind: "impact"; value: AgentImpact }
  | { kind: "capability"; value: AgentCapability }
  | { kind: "search"; value: AgentSearch };

const KINDS = ["briefing", "paths", "integration", "impact", "capability", "search"] as const;

/** The typed payload of an envelope `{skill, data: {<kind>: ...}}`, if it is one of the registry agent's. */
export function skillDataOf(value: unknown): SkillData | undefined {
  if (!value || typeof value !== "object") return undefined;
  const data = (value as Record<string, unknown>).data;
  if (!data || typeof data !== "object") return undefined;
  const d = data as Record<string, unknown>;
  for (const k of KINDS) {
    if (d[k] && typeof d[k] === "object") return { kind: k, value: d[k] } as SkillData;
  }
  return undefined;
}

/** A problem answer in plain language. */
export function problemSentence(p: { title: string; status?: number; detail?: string; type?: string }): string {
  const slug = p.type?.split("/").pop() ?? "";
  const detail = p.detail ? p.detail.replace(/\.$/, "") : "";
  if (slug === "snapshot-not-found") return "That snapshot is gone or not completed yet. Pick the latest snapshot and ask again.";
  if (slug === "not-recorded") return `This answer is not in the mock data${detail ? ` (${detail})` : ""}. Ask the live registry for it.`;
  if (p.status === 404) return `The registry has no such element in this snapshot${detail ? `: ${detail}` : ""}.`;
  if (p.status === 400) return `The agent could not take that question${detail ? `: ${detail}` : ""}.`;
  return `${p.title}${detail ? `: ${detail}` : ""}.`;
}

/** Hop direction as the panel says it. */
export const directionLabel = (d: string) => (d === "depends-on" ? "depends on" : "is depended on by");

/** Impact rows grouped by distance (1, 2, 3...). */
export function byDistance<T extends { distance: number }>(rows: T[]): [number, T[]][] {
  const m = new Map<number, T[]>();
  for (const r of rows) m.set(r.distance, [...(m.get(r.distance) ?? []), r]);
  return [...m.entries()].sort((a, b) => a[0] - b[0]);
}
