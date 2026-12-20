// Presentation helpers of the decision records (ADR 0016).
import type { Decision, DecisionStatus } from "../api/types";

const enc = encodeURIComponent;

/** The page of a decision record. */
export const decisionHref = (id: string) => `/decisions/${enc(id)}`;
/** A system's list of decision records. */
export const systemDecisionsHref = (system: string) => `/systems/${enc(system)}/decisions`;

export const STATUS_LABEL: Record<DecisionStatus, string> = {
  accepted: "Accepted",
  proposed: "Proposed",
  amended: "Amended",
  superseded: "Superseded",
  deprecated: "Deprecated",
  rejected: "Rejected",
  unknown: "No status",
};
export const STATUS_ORDER: DecisionStatus[] = ["accepted", "proposed", "amended", "superseded", "deprecated", "rejected", "unknown"];

/** What each status means for a reader deciding whether to rely on the record. */
export const STATUS_HINT: Record<DecisionStatus, string> = {
  accepted: "In force.",
  proposed: "Not decided yet: do not rely on it.",
  amended: "In force, changed by a later record.",
  superseded: "Replaced by a later record: read that one.",
  deprecated: "No longer recommended.",
  rejected: "Considered and not adopted.",
  unknown: "The record's Status section names none of the statuses.",
};

export const RELATION_LABEL: Record<string, string> = {
  supersedes: "Supersedes",
  "superseded-by": "Superseded by",
  amends: "Amends",
  "amended-by": "Amended by",
  extends: "Extends",
  follows: "Follows",
  implements: "Implements",
  "extended-by": "Extended by",
  "followed-by": "Followed by",
  "implemented-by": "Implemented by",
};

/** The incoming relation that mirrors a stated one (A supersedes B -> B is superseded by A). */
export const MIRROR: Record<string, string> = {
  supersedes: "superseded-by",
  "superseded-by": "supersedes",
  amends: "amended-by",
  "amended-by": "amends",
  extends: "extended-by",
  follows: "followed-by",
  implements: "implemented-by",
};

/** Where a record sits: its system's name, or the folder of the fleet's docs. */
export function collectionLabel(d: Pick<Decision, "collection" | "scope" | "system">): string {
  return d.scope === "system" && d.system ? d.system.name : d.collection;
}

/** The records of one collection by number: what an `ADR 0003` mention resolves against. */
export function byNumber(items: Decision[]): Map<string, Decision> {
  const out = new Map<string, Decision>();
  for (const d of items) if (!out.has(d.number)) out.set(d.number, d);
  return out;
}

/** Records that state a relation to `id`, as the relation seen from `id` (incoming). */
export function incoming(items: Decision[], id: string): { kind: string; decision: Decision }[] {
  const out: { kind: string; decision: Decision }[] = [];
  for (const d of items) {
    if (d.id === id) continue;
    for (const r of d.relations) if (r.decision === id && MIRROR[r.kind]) out.push({ kind: MIRROR[r.kind], decision: d });
  }
  return out;
}

/** The ADR number a reference such as "ADR 0024 decision 3" names. */
export function adrNumber(text: string): string | undefined {
  return /\bADR[ -]?(\d{4})\b/i.exec(text)?.[1];
}
