import { useState } from "react";
import { useApi } from "../api/hooks";
import type { Changes, SnapshotDiff } from "../api/types";
import { useSnapshots } from "../components/Shell";
import { Async, PageHeader, RefLink, RequestImportButton, SevBadge, SLink, StatusTag } from "../components/ui";
import { dateTime, duration, relativeTime, shortSha } from "../lib/format";
import { refPath } from "../lib/paths";

const CATS: { key: keyof Pick<SnapshotDiff, "domains" | "systems" | "services" | "messages" | "channels" | "flows">; label: string; type: string }[] = [
  { key: "domains", label: "Domains", type: "domain" },
  { key: "systems", label: "Systems", type: "system" },
  { key: "services", label: "Services", type: "service" },
  { key: "messages", label: "Messages", type: "message" },
  { key: "channels", label: "Channels", type: "channel" },
  { key: "flows", label: "Flows", type: "flow" },
];

function idLink(type: string, id: string, link: boolean) {
  if (!link) return <span className="mono">{id}</span>;
  // a message id says nothing about its kind: a CloudEvents type is an event, the rest open as commands (the page resolves either)
  const t = type === "message" ? (/^com\.[a-z]+\./.test(id) ? "event" : "command") : type;
  const to = refPath({ type: t as "event", id });
  return to ? (
    <SLink to={to} className="mono">
      {id}
    </SLink>
  ) : (
    <span className="mono">{id}</span>
  );
}

function ChangeList({ c, type }: { c: Changes; type: string }) {
  const rows: [string, string, boolean][] = [...c.added.map((x) => ["+", x, true] as [string, string, boolean]), ...c.removed.map((x) => ["−", x, false] as [string, string, boolean]), ...c.changed.map((x) => ["~", x, true] as [string, string, boolean])];
  if (!rows.length) return <p className="muted">No change.</p>;
  return (
    <ul className="diff__list">
      {rows.map(([s, id, link]) => (
        <li key={`${s}${id}`}>
          <span className={s === "+" ? "plus" : s === "~" ? "tilde" : "minus"} aria-label={s === "+" ? "added" : s === "~" ? "changed" : "removed"}>
            {s}
          </span>
          {idLink(type, id, link)}
        </li>
      ))}
    </ul>
  );
}

function Diff({ to, from }: { to: string; from: string }) {
  const d = useApi<SnapshotDiff>(`/v1/snapshots/${encodeURIComponent(to)}/diff`, { against: from }, { snapshot: false });
  return (
    <Async state={d}>
      {(x) => (
        <div className="grid">
          <p className="muted">
            From <span className="mono">{x.from.id}</span> to <span className="mono">{x.to.id}</span>
          </p>
          <div className="diff">
            {CATS.map((c) => (
              <section key={c.key} className="diff__col card" aria-labelledby={`diff-${c.key}`}>
                <h3 id={`diff-${c.key}`}>
                  {c.label}
                  <span className="muted num">
                    +{x[c.key].added.length} −{x[c.key].removed.length} ~{x[c.key].changed.length}
                  </span>
                </h3>
                <ChangeList c={x[c.key]} type={c.type} />
              </section>
            ))}
            <section className="diff__col card" aria-labelledby="diff-rels">
              <h3 id="diff-rels">
                Relationships
                <span className="muted num">
                  +{x.relationships.added.length} −{x.relationships.removed.length}
                </span>
              </h3>
              <ul className="diff__list">
                {[...x.relationships.added.map((r) => ["+", r] as const), ...x.relationships.removed.map((r) => ["−", r] as const)].map(([s, r]) => (
                  <li key={`${s}${r.id}`}>
                    <span className={s === "+" ? "plus" : "minus"}>{s}</span>
                    <span>
                      <RefLink r={r.from} /> <span className="muted">{r.type}</span> <RefLink r={r.to} />
                    </span>
                  </li>
                ))}
              </ul>
            </section>
            <section className="diff__col card" aria-labelledby="diff-fnd">
              <h3 id="diff-fnd">
                Findings
                <span className="muted num">
                  opened {x.findings.opened.length} · resolved {x.findings.resolved.length}
                </span>
              </h3>
              <ul className="diff__list">
                {[...x.findings.opened.map((f) => ["+", f] as const), ...x.findings.resolved.map((f) => ["−", f] as const)].map(([s, f]) => (
                  <li key={`${s}${f.id}`}>
                    <span className={s === "+" ? "minus" : "plus"}>{s === "+" ? "opened" : "resolved"}</span>
                    <span>
                      <SevBadge s={f.severity} /> <span className="mono">{f.code}</span> {f.message}
                    </span>
                  </li>
                ))}
              </ul>
            </section>
          </div>
        </div>
      )}
    </Async>
  );
}

export default function Snapshots() {
  const s = useSnapshots();
  const completed = (s.data?.items ?? []).filter((x) => x.status === "completed");
  const [to, setTo] = useState<string>();
  const [from, setFrom] = useState<string>();
  const toId = to ?? completed[0]?.id;
  const fromId = from ?? completed.find((x) => x.id !== toId)?.id;
  return (
    <>
      <PageHeader eyebrow="Analysis" title="Snapshots" sub="Every import of the sources, frozen: what was read at which commit, what it found, and what changed between two of them." actions={<RequestImportButton variant="ghost" />} />
      <Async state={s} skeleton="table">
        {(list) => (
          <>
            <div className="card card--flush">
              <div className="tbl-wrap">
                <table className="tbl">
                  <caption className="sr">Snapshots, newest request first</caption>
                  <thead>
                    <tr>
                      <th>Snapshot</th>
                      <th>Status</th>
                      <th className="hide-sm">Sources</th>
                      <th className="hide-md">Stats</th>
                      <th>Compare</th>
                    </tr>
                  </thead>
                  <tbody>
                    {list.items.map((x) => (
                      <tr key={x.id}>
                        <td>
                          <span className="mono">{x.id}</span>
                          <span className="sub">
                            {dateTime(x.requestedAt)} · {relativeTime(x.completedAt ?? x.requestedAt)} · took {duration(x.startedAt ?? x.requestedAt, x.completedAt)}
                          </span>
                        </td>
                        <td>
                          <StatusTag s={x.status} />
                          {x.failureReason && <span className="sub attn-text">{x.failureReason}</span>}
                        </td>
                        <td className="hide-sm">
                          <span className="sub">
                            ecosystem@<span className="mono">{shortSha(x.sources.find((y) => y.kind === "ecosystem")?.commit) || "—"}</span>
                          </span>
                          <span className="sub">{x.sources.filter((y) => y.kind === "system-bundle" || y.kind === "pushed-bundle").length} bundles · {x.sources.filter((y) => y.kind === "pinned-contracts").length} pin files</span>
                        </td>
                        <td className="hide-md">
                          {x.stats ? (
                            <span className="sub">
                              {x.stats.systems} systems · {x.stats.services} services · {(x.stats as { containers?: number }).containers !== undefined && `${(x.stats as { containers?: number }).containers} containers · `}{x.stats.messages.toLocaleString("en")} messages · {x.stats.relationships.toLocaleString("en")} relationships · {x.stats.findings} findings
                            </span>
                          ) : (
                            <span className="zero">—</span>
                          )}
                        </td>
                        <td className="nowrap">
                          {x.status === "completed" && (
                            <span className="chips">
                              <label className="radio">
                                <input type="radio" name="diff-from" checked={fromId === x.id} onChange={() => setFrom(x.id)} /> from
                              </label>
                              <label className="radio">
                                <input type="radio" name="diff-to" checked={toId === x.id} onChange={() => setTo(x.id)} /> to
                              </label>
                            </span>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
            <section className="section" aria-labelledby="diff-title">
              <h2 className="section-title" id="diff-title">
                What changed
              </h2>
              {toId && fromId && toId !== fromId ? <Diff to={toId} from={fromId} /> : <p className="muted">Pick two completed snapshots to compare.</p>}
            </section>
          </>
        )}
      </Async>
    </>
  );
}
