import type { Evidence, Relation } from "../api/types";

export function relativeTime(iso?: string, now = Date.now()): string {
  if (!iso) return "—";
  const t = Date.parse(iso);
  if (Number.isNaN(t)) return "—";
  const s = Math.round((now - t) / 1000);
  const abs = Math.abs(s);
  const fmt = (n: number, u: string) => `${n} ${u}${n === 1 ? "" : "s"} ${s >= 0 ? "ago" : "from now"}`;
  if (abs < 60) return s >= 0 ? "just now" : "in a moment";
  if (abs < 3600) return fmt(Math.round(abs / 60), "minute");
  if (abs < 86400) return fmt(Math.round(abs / 3600), "hour");
  return fmt(Math.round(abs / 86400), "day");
}

export function ageHours(iso?: string, now = Date.now()): number {
  const t = iso ? Date.parse(iso) : Number.NaN;
  return Number.isNaN(t) ? Number.POSITIVE_INFINITY : (now - t) / 3_600_000;
}

export function dateTime(iso?: string): string {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "—";
  return d.toISOString().replace("T", " ").replace(/:\d\d(\.\d+)?Z$/, " UTC");
}

export function duration(fromIso?: string, toIso?: string): string {
  if (!fromIso || !toIso) return "—";
  const ms = Date.parse(toIso) - Date.parse(fromIso);
  if (!(ms >= 0)) return "—";
  if (ms < 60_000) return `${Math.round(ms / 1000)} s`;
  return `${Math.round(ms / 60_000)} min`;
}

export const shortSha = (sha?: string) => (sha ? sha.slice(0, 7) : "");

/** GitHub link for a piece of evidence (blob at the recorded commit). */
export function evidenceUrl(e: Evidence): string {
  const repo = e.repository.replace(/^https:\/\/github\.com\//, "");
  const ref = e.commit ?? "develop";
  const kind = e.path.endsWith("/") ? "tree" : "blob";
  return `https://github.com/${repo}/${kind}/${ref}/${e.path.replace(/\/$/, "")}`;
}

export const repoUrl = (repository: string) => (repository.startsWith("http") ? repository : `https://github.com/${repository}`);

export function plural(n: number, one: string, many = `${one}s`) {
  return `${n.toLocaleString("en")} ${n === 1 ? one : many}`;
}

/** Short CloudEvents type: drop the "com.<org>." prefix for dense lists. */
export const shortType = (t: string) => t.replace(/^com\.(warehouse|retailnetwork)\./, "");

export function relationLabel(r: Relation): string {
  const op = r.operation;
  if (r.technology === "event") return op.channel ?? op.assetId;
  if (op.method && op.path) return `${op.method} ${op.path}`;
  return op.operationId ? `${op.assetId}#${op.operationId}` : op.assetId;
}

export const TECH_LABEL: Record<Relation["technology"], string> = { rest: "REST", event: "Event", mcp: "MCP", a2a: "A2A" };
export const PROV_LABEL: Record<Relation["provenance"], string> = { declared: "declared", derived: "derived", pinned: "pinned" };
export const KIND_LABEL: Record<string, string> = {
  "bounded-context": "Bounded context",
  experience: "Experience",
  agent: "Agent",
  platform: "Platform",
  "test-double": "Test double",
};
