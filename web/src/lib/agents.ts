// The Agent console's model (ADR 0014): which A2A agents the registry lists, what each skill declares,
// when a send needs a human confirmation, and how the agent's answer reads. Pure functions only: the
// SDK and the network live in api/a2a.ts, so this file is tested without either.
import type { AgentSurface, AuthorityLevel, Ref } from "../api/types";

/** The registry's own agent (cmd/a2a). It has no System Assets bundle, so the snapshot never lists it. */
export const SELF_AGENT = "iqvo-assets-control";

/** An Agent Card as JSON (A2A 1.0), only the fields the console reads. */
export type CardSkill = { id: string; name?: string; description?: string; tags?: string[]; examples?: string[]; inputModes?: string[] };
export type CardJson = {
  name?: string;
  description?: string;
  version?: string;
  provider?: { organization?: string; org?: string; url?: string };
  supportedInterfaces?: { url?: string; protocolBinding?: string; protocolVersion?: string }[];
  url?: string;
  capabilities?: { streaming?: boolean; pushNotifications?: boolean };
  skills?: CardSkill[];
};

export type SkillView = {
  id: string;
  name: string;
  description: string;
  authority: AuthorityLevel;
  examples: string[];
};

export type AgentEntry = {
  id: string;
  name: string;
  domain?: Ref;
  release?: string;
  /** The address the released card advertises (verbatim; in-cluster for the fleet). */
  advertised?: string;
  skills: SkillView[];
  self?: boolean;
};

const LEVELS: AuthorityLevel[] = ["L1", "L2", "L3", "L4", "unknown"];

/** The level an `authority:Lx` tag declares; anything else is `unknown` (never inferred, ADR 0010). */
export function authorityOfTags(tags: string[] = []): AuthorityLevel {
  for (const t of tags) {
    const m = /^authority:(L[1-4])$/.exec(t.trim());
    if (m) return m[1] as AuthorityLevel;
  }
  return "unknown";
}

/** L1 inform and L2 recommend change nothing; L3, L4 and an undeclared level may change state. */
export function needsConfirmation(level: AuthorityLevel): boolean {
  return level !== "L1" && level !== "L2";
}

/** The most powerful level among the skills (undeclared counts as the most powerful: it may be a write). */
export function highestAuthority(skills: Pick<SkillView, "authority">[]): AuthorityLevel {
  let best = -1;
  for (const s of skills) best = Math.max(best, LEVELS.indexOf(s.authority));
  return best < 0 ? "unknown" : LEVELS[best];
}

export const AUTHORITY_TITLE: Record<AuthorityLevel, string> = {
  L1: "L1 inform: reads facts, changes nothing",
  L2: "L2 recommend: returns a proposal, changes nothing",
  L3: "L3 act on approval: changes state after a human confirms",
  L4: "L4 act within an envelope: changes state without per-call approval",
  unknown: "No authority declared: it may change state",
};

/** One agent per system, from the snapshot's A2A skills (GET /v1/agent-surfaces?kind=a2a-skill). */
export function groupAgents(surfaces: AgentSurface[]): AgentEntry[] {
  const by = new Map<string, AgentEntry>();
  for (const s of surfaces) {
    if (s.kind !== "a2a-skill") continue;
    let a = by.get(s.system.id);
    if (!a) {
      a = { id: s.system.id, name: s.system.name, domain: s.domain, release: s.release, advertised: s.endpoint, skills: [] };
      by.set(s.system.id, a);
    }
    a.skills.push({ id: s.name, name: s.name, description: s.description ?? "", authority: s.authority, examples: [] });
  }
  const out = [...by.values()];
  for (const a of out) a.skills.sort((x, y) => x.id.localeCompare(y.id));
  return out.sort((x, y) => x.name.localeCompare(y.name));
}

/** Skills as a card declares them. */
export function skillsOfCard(card: CardJson | undefined): SkillView[] {
  return (card?.skills ?? []).map((s) => ({
    id: s.id,
    name: s.name || s.id,
    description: s.description ?? "",
    authority: authorityOfTags(s.tags),
    examples: s.examples ?? [],
  }));
}

/** The registry's own agent, known from its live card only. */
export function selfEntry(card?: CardJson): AgentEntry {
  return { id: SELF_AGENT, name: "IQVO Assets Control", release: card?.version, advertised: advertisedUrl(card), skills: skillsOfCard(card), self: true };
}

/** The skills the console offers: the live card's when the agent answered (examples included), else the release's. */
export function mergeSkills(released: SkillView[], live?: SkillView[]): SkillView[] {
  if (!live?.length) return released;
  const rel = new Map(released.map((s) => [s.id, s]));
  return live.map((s) => ({ ...s, description: s.description || rel.get(s.id)?.description || "" }));
}

/** Where the browser reaches the agent of a system: the deployment's edge, never the card's address. */
export function agentUrl(a2aBaseUrl: string, system: string): string {
  return `${a2aBaseUrl.replace(/\/+$/, "")}/${encodeURIComponent(system)}`;
}
export const cardUrl = (agent: string) => `${agent}/.well-known/agent-card.json`;

export function advertisedUrl(card?: CardJson): string | undefined {
  return card?.supportedInterfaces?.find((i) => i.url)?.url ?? card?.url;
}

/** Skills the running agent's card adds or no longer offers, against the snapshot's release. Versions are not
 * compared: fleet cards carry their image tag as `version`, the snapshot the bundle's release number. */
export function cardDrift(releasedSkills: string[], live: CardJson): string[] {
  const out: string[] = [];
  const liveIds = new Set((live.skills ?? []).map((s) => s.id));
  const relIds = new Set(releasedSkills);
  const added = [...liveIds].filter((x) => !relIds.has(x)).sort();
  const gone = [...relIds].filter((x) => !liveIds.has(x)).sort();
  if (added.length) out.push(`live card adds ${added.join(", ")}`);
  if (gone.length) out.push(`live card no longer offers ${gone.join(", ")}`);
  return out;
}

/** The composer's starting text for a skill: its first card example, pretty-printed, else the fleet envelope. */
export function draftFor(skill: Pick<SkillView, "id" | "examples">): string {
  for (const ex of skill.examples) {
    try {
      return JSON.stringify(JSON.parse(ex), null, 2);
    } catch {
      /* a prose example: try the next */
    }
  }
  return JSON.stringify({ skill: skill.id, arguments: {} }, null, 2);
}

export type Draft = { kind: "data"; value: unknown } | { kind: "text"; value: string };

/** The composer's text as the part it sends: a JSON object goes as a Data part, anything else as Text. */
export function parseDraft(text: string): Draft {
  const t = text.trim();
  if (t.startsWith("{") || t.startsWith("[")) {
    try {
      return { kind: "data", value: JSON.parse(t) };
    } catch {
      /* not JSON after all: send the words */
    }
  }
  return { kind: "text", value: text };
}

/** The skill a draft names (`{"skill": ...}`, the fleet convention), if any. */
export function skillOfDraft(d: Draft): string | undefined {
  if (d.kind !== "data" || !d.value || typeof d.value !== "object" || Array.isArray(d.value)) return undefined;
  const s = (d.value as Record<string, unknown>).skill;
  return typeof s === "string" ? s : undefined;
}

/** The authority that gates sending this draft: the named skill's, else the agent's highest. */
export function authorityOfDraft(d: Draft, skills: SkillView[]): { level: AuthorityLevel; skill?: string } {
  const id = skillOfDraft(d);
  const s = id ? skills.find((x) => x.id === id) : undefined;
  if (s) return { level: s.authority, skill: s.id };
  return { level: highestAuthority(skills), skill: id };
}

/** One part of an answer, as the transcript shows it. */
export type ShownPart = { kind: "text"; text: string } | { kind: "data"; value: unknown; problem?: Problem } | { kind: "file"; name: string; url?: string; mediaType?: string };
export type Problem = { title: string; status?: number; detail?: string; type?: string };

/** An RFC 7807-shaped `problem` in the fleet's answer envelope (`{skill, data, problem}`). */
export function problemOf(value: unknown): Problem | undefined {
  if (!value || typeof value !== "object") return undefined;
  const p = (value as Record<string, unknown>).problem;
  if (!p || typeof p !== "object") return undefined;
  const r = p as Record<string, unknown>;
  if (typeof r.title !== "string") return undefined;
  return { title: r.title, status: typeof r.status === "number" ? r.status : undefined, detail: typeof r.detail === "string" ? r.detail : undefined, type: typeof r.type === "string" ? r.type : undefined };
}

/** A part as the SDK hands it over (protobuf-ts oneof: `content.$case`). */
export type SdkPart = { content?: { $case: string; value: unknown }; filename?: string; mediaType?: string };

export function showPart(p: SdkPart): ShownPart | undefined {
  const c = p.content;
  if (!c) return undefined;
  switch (c.$case) {
    case "text":
      return { kind: "text", text: String(c.value ?? "") };
    case "data":
      return { kind: "data", value: c.value, problem: problemOf(c.value) };
    case "url":
      return { kind: "file", name: p.filename || String(c.value), url: String(c.value), mediaType: p.mediaType || undefined };
    case "raw":
      return { kind: "file", name: p.filename || "attachment", mediaType: p.mediaType || undefined };
    default:
      return undefined;
  }
}

/** Task states the console stops polling at (A2A 1.0 TaskState names). */
const TERMINAL = new Set(["TASK_STATE_COMPLETED", "TASK_STATE_FAILED", "TASK_STATE_CANCELED", "TASK_STATE_REJECTED", "TASK_STATE_INPUT_REQUIRED", "TASK_STATE_AUTH_REQUIRED"]);
export const isTerminal = (state: string) => TERMINAL.has(state);
/** `TASK_STATE_INPUT_REQUIRED` -> `input required`. */
export const stateLabel = (state: string) => state.replace(/^TASK_STATE_/, "").replaceAll("_", " ").toLowerCase();
