import type { Evidence, Provenance, ResourcesRow, ResourceType, ServiceKind } from "../api/types";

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

export const TYPE_LABEL: Record<ResourceType | "container", [string, string]> = {
  domain: ["Domain", "Domains"],
  subdomain: ["Subdomain", "Subdomains"],
  system: ["System", "Systems"],
  service: ["Service", "Services"],
  event: ["Event", "Events"],
  command: ["Command", "Commands"],
  query: ["Query", "Queries"],
  channel: ["Channel", "Channels"],
  flow: ["Flow", "Flows"],
  entity: ["Entity", "Entities"],
  user: ["User", "Users"],
  team: ["Team", "Teams"],
  actor: ["Actor", "Actors"],
  container: ["Container", "Containers"],
  "agent-surface": ["Agent surface", "Agent surfaces"],
  journey: ["Journey", "Journeys"],
};
export const typeLabel = (t: string, many = false) => TYPE_LABEL[t as ResourceType]?.[many ? 1 : 0] ?? t;

// ADR 0009: a service's interfaces and its C4 containers
export const INTERFACE_KIND_LABEL: Record<string, string> = { rest: "REST", events: "Events", mcp: "MCP", a2a: "A2A", web: "Web", worker: "Worker" };
export const EXPOSURE_LABEL: Record<string, string> = { kong: "Kong", kafka: "Kafka", "agent-router": "Agent Router", "web-gateway": "Web gateway", internal: "internal" };
export const CONTAINER_KIND_LABEL: Record<string, string> = { application: "Application", worker: "Worker", frontend: "Frontend", agent: "Agent", database: "Database", cache: "Cache" };
export const RUNTIME_LABEL: Record<string, string> = { deployment: "Deployment", statefulset: "StatefulSet", daemonset: "DaemonSet", cronjob: "CronJob", job: "Job", managed: "managed" };

/** A relationship's provenance on a Resources row: the graph's four, plus `config` (a journey row, ADR 0012). */
export type RowProvenance = ResourcesRow["provenance"][number];
export const PROV_LABEL: Record<RowProvenance, string> = { catalog: "catalog", declared: "declared", derived: "derived", pinned: "pinned", config: "config" };
export const PROV_TITLE: Record<RowProvenance, string> = {
  catalog: "EventCatalog front matter (ecosystem)",
  declared: "Declared in a System Assets bundle",
  derived: "Derived from the ecosystem's spec copies",
  pinned: "A consumer's contracts/pinned.json",
  config: "Assets Control's own config (config/journeys)",
};
export const PROVS: Provenance[] = ["catalog", "declared", "derived", "pinned"];
export const TECH_LABEL: Record<string, string> = { rest: "REST", event: "Event", mcp: "MCP", a2a: "A2A" };
export const SERVICE_KIND_LABEL: Record<ServiceKind | "context", string> = { context: "Bounded context", api: "API", events: "Events", mcp: "MCP", a2a: "A2A", web: "Web", worker: "Worker" };
export const SYSTEM_KIND_LABEL: Record<string, string> = {
  "bounded-context": "Bounded context",
  experience: "Experience",
  agent: "Agent",
  platform: "Platform",
  "test-double": "Test double",
};

