// Recorded fixtures older than the `messages` field of a system dependency get
// it derived here, with the backend's own rule (internal/domain/fleet,
// LinkDependencyMessages): an event dependency carries the events the
// dependent receives that the provider sends; a REST/MCP/A2A dependency the
// commands and queries the dependent sends that the provider receives, over
// the technology both ends name. Copy on write, and a no-op on fixtures
// re-recorded from a backend that answers the field.
import type { DependencyMessage, Ref, SystemRelationship } from "../api/types";
import type { Fixtures } from "./landscape";

type End = { system: string; technology: string };
const depKey = (from: string, to: string, tech: string) => `${from}|${to}|${tech}`;

export function dependencyMessages(fx: Pick<Fixtures, "graph">): Map<string, DependencyMessage[]> {
  const refs = new Map<string, Ref>();
  const systemOf = new Map<string, string>();
  for (const [k, name, version, parent] of fx.graph.nodes) {
    const i = k.indexOf(":");
    refs.set(k, { type: k.slice(0, i) as Ref["type"], id: k.slice(i + 1), name, ...(version ? { version } : {}) });
    if (k.startsWith("service:") && parent.startsWith("system:")) systemOf.set(k, parent.slice("system:".length));
  }
  const senders = new Map<string, End[]>();
  const receivers = new Map<string, End[]>();
  const push = (m: Map<string, End[]>, k: string, e: End) => m.set(k, [...(m.get(k) ?? []), e]);
  for (const [from, to, type, technology] of fx.graph.edges) {
    if (!technology) continue;
    if (type === "sends" && systemOf.has(from)) push(senders, to, { system: systemOf.get(from)!, technology });
    if (type === "receives" && systemOf.has(to)) push(receivers, from, { system: systemOf.get(to)!, technology });
  }
  const out = new Map<string, DependencyMessage[]>();
  for (const [msg, ss] of senders) {
    const ref = refs.get(msg);
    if (!ref) continue;
    for (const s of ss) {
      for (const r of receivers.get(msg) ?? []) {
        if (s.system === r.system || s.technology !== r.technology) continue;
        const k = s.technology === "event" ? depKey(r.system, s.system, "event") : depKey(s.system, r.system, s.technology);
        const list = out.get(k) ?? [];
        if (!list.some((x) => x.type === ref.type && x.id === ref.id)) list.push({ ...ref, technology: s.technology as DependencyMessage["technology"] });
        out.set(k, list);
      }
    }
  }
  return out;
}

const cmp = (a: string, b: string) => (a < b ? -1 : a > b ? 1 : 0);

function carried(all: Map<string, DependencyMessage[]>, from: string, to: string, r: SystemRelationship): SystemRelationship {
  const messages = r.technologies.flatMap((t) => all.get(depKey(from, to, t)) ?? []);
  messages.sort((a, b) => cmp(a.technology, b.technology) || cmp(a.name, b.name) || cmp(a.id, b.id));
  return { ...r, messages };
}

export function withDependencyMessages<T extends Fixtures>(fx: T): T {
  const missing = fx.systems.some((s) => [...s.dependsOn, ...s.dependedOnBy].some((r) => !Array.isArray(r.messages)));
  if (!missing) return fx;
  const all = dependencyMessages(fx);
  return {
    ...fx,
    systems: fx.systems.map((s) => ({
      ...s,
      dependsOn: s.dependsOn.map((r) => carried(all, s.id, r.system.id, r)),
      dependedOnBy: s.dependedOnBy.map((r) => carried(all, r.system.id, s.id, r)),
    })),
  };
}
