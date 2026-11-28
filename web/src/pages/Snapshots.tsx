import { useSearchParams } from "react-router-dom";
import { useApi } from "../api/hooks";
import type { Finding, Relation, Snapshot, SnapshotDiff } from "../api/types";
import { RelationItem } from "../components/Relations";
import { useSnapshots } from "../components/Shell";
import { appPath, Async, Empty, eventPath, Loading, ErrorState, PageHeader, RequestImportButton, SevBadge, SLink, StatusTag } from "../components/ui";
import { dateTime, duration, shortSha, shortType } from "../lib/format";

function DiffList<T>({ title, plus, minus, render, empty = "none" }: { title: string; plus: T[]; minus: T[]; render: (x: T) => React.ReactNode; empty?: string }) {
  return (
    <div className="diff__col">
      <h3>
        {title}
        <span className="plus">+{plus.length}</span>
        <span className="minus">−{minus.length}</span>
      </h3>
      {plus.length + minus.length === 0 ? (
        <p className="muted">{empty}</p>
      ) : (
        <ul className="diff__list">
          {plus.map((x, i) => (
            <li key={`p${i}`}>
              <span className="plus" aria-label="added">
                +
              </span>
              <span>{render(x)}</span>
            </li>
          ))}
          {minus.map((x, i) => (
            <li key={`m${i}`}>
              <span className="minus" aria-label="removed">
                −
              </span>
              <span>{render(x)}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function DiffView({ from, to }: { from: string; to: string }) {
  const d = useApi<SnapshotDiff>(`/v1/snapshots/${encodeURIComponent(to)}/diff`, { against: from }, { snapshot: false });
  return (
    <Async state={d} rows={6}>
      {(x) => {
        const total = x.applications.added.length + x.applications.removed.length + x.applications.changed.length + x.eventTypes.added.length + x.eventTypes.removed.length + x.relations.added.length + x.relations.removed.length + x.findings.opened.length + x.findings.resolved.length;
        return (
          <section className="card" aria-labelledby="diff-title">
            <div className="card__head">
              <h2 id="diff-title">
                <span className="mono">{x.from.id}</span> → <span className="mono">{x.to.id}</span>
              </h2>
              <span className="card__note">{total === 0 ? "identical landscapes" : `${total} changes`}</span>
            </div>
            <div className="diff">
              <div className="diff__col">
                <h3>
                  Applications <span className="plus">+{x.applications.added.length}</span>
                  <span className="minus">−{x.applications.removed.length}</span>
                  <span className="tilde">~{x.applications.changed.length}</span>
                </h3>
                <ul className="diff__list">
                  {x.applications.added.map((a) => (
                    <li key={`a${a}`}>
                      <span className="plus">+</span>
                      <SLink to={appPath(a)}>{a}</SLink>
                    </li>
                  ))}
                  {x.applications.removed.map((a) => (
                    <li key={`r${a}`}>
                      <span className="minus">−</span>
                      <span className="mono">{a}</span>
                    </li>
                  ))}
                  {x.applications.changed.map((a) => (
                    <li key={`c${a}`}>
                      <span className="tilde">~</span>
                      <SLink to={appPath(a)}>{a}</SLink>
                    </li>
                  ))}
                  {x.applications.added.length + x.applications.removed.length + x.applications.changed.length === 0 && <li className="muted">none</li>}
                </ul>
              </div>
              <DiffList title="Event types" plus={x.eventTypes.added} minus={x.eventTypes.removed} render={(t: string) => <SLink to={eventPath(t)} className="mono">{shortType(t)}</SLink>} />
              <DiffList
                title="Relations"
                plus={x.relations.added}
                minus={x.relations.removed}
                render={(r: Relation) => (
                  <span className="mono">
                    {r.from} → {r.to} · {r.technology}/{r.provenance}
                  </span>
                )}
              />
              <DiffList
                title="Findings"
                plus={x.findings.opened}
                minus={x.findings.resolved}
                render={(f: Finding) => (
                  <span>
                    <SevBadge s={f.severity} /> <span className="mono">{f.code}</span> {f.subjectId}
                  </span>
                )}
              />
            </div>
            {x.relations.added.some((r) => r.business) && (
              <div className="section">
                <h3 className="section-title">New declared relations</h3>
                <ul className="card card--flush">
                  {x.relations.added
                    .filter((r) => r.business)
                    .slice(0, 5)
                    .map((r) => (
                      <RelationItem key={r.id} r={r} />
                    ))}
                </ul>
              </div>
            )}
          </section>
        );
      }}
    </Async>
  );
}

export default function Snapshots() {
  const snaps = useSnapshots();
  const [sp, setSp] = useSearchParams();
  if (snaps.error) return <ErrorState error={snaps.error} onRetry={snaps.reload} />;
  if (!snaps.data) return <Loading rows={6} />;
  const items: Snapshot[] = snaps.data.items;
  const completed = items.filter((s) => s.status === "completed");
  const to = sp.get("to") ?? completed[0]?.id;
  const from = sp.get("from") ?? completed[1]?.id;
  const setPair = (k: "from" | "to", v: string) => {
    const next = new URLSearchParams(sp);
    next.set(k, v);
    if (k === "to" && !next.get("from") && from) next.set("from", from);
    if (k === "from" && !next.get("to") && to) next.set("to", to);
    setSp(next, { replace: true });
  };
  return (
    <>
      <PageHeader eyebrow="History" title="Snapshots" sub="Each import freezes the landscape. Completed snapshots never change; pick two to see what moved between them." actions={<RequestImportButton />} />
      {items.length === 0 ? (
        <Empty title="No snapshot yet — request an import">The first import reads the ecosystem catalog, system bundles and pinned contracts from GitHub.</Empty>
      ) : (
        <div className="card card--flush">
          <div className="tbl-wrap">
            <table className="tbl">
              <caption className="sr">Snapshot history, newest first</caption>
              <thead>
                <tr>
                  <th>Snapshot</th>
                  <th>Status</th>
                  <th className="hide-sm">Completed</th>
                  <th className="hide-md">Took</th>
                  <th className="hide-md num">Apps</th>
                  <th className="hide-md num">Events</th>
                  <th className="hide-md num">Relations</th>
                  <th className="hide-sm num">Findings</th>
                  <th>Compare</th>
                </tr>
              </thead>
              <tbody>
                {items.map((s) => {
                  const eco = s.sources.find((x) => x.kind === "ecosystem");
                  return (
                    <tr key={s.id}>
                      <td>
                        {s.status === "completed" ? <SLink to={`/?snapshot=${encodeURIComponent(s.id)}`} className="id">{s.id}</SLink> : <span className="id">{s.id}</span>}
                        <span className="sub">
                          requested {dateTime(s.requestedAt)}
                          {eco ? ` · ecosystem@${shortSha(eco.commit)}` : ""}
                        </span>
                        {s.failureReason && <span className="sub attn-text">{s.failureReason}</span>}
                      </td>
                      <td>
                        <StatusTag s={s.status} />
                      </td>
                      <td className="hide-sm nowrap">{s.status === "completed" ? dateTime(s.completedAt) : "—"}</td>
                      <td className="hide-md nowrap">{duration(s.startedAt, s.completedAt || undefined)}</td>
                      <td className="hide-md num">{s.stats?.applications ?? "—"}</td>
                      <td className="hide-md num">{s.stats?.eventTypes ?? "—"}</td>
                      <td className="hide-md num">{s.stats?.relations ?? "—"}</td>
                      <td className="hide-sm num">{s.stats?.findings ?? "—"}</td>
                      <td className="nowrap">
                        {s.status === "completed" && (
                          <span className="chips">
                            <label className="radio">
                              <input type="radio" name="from" checked={from === s.id} onChange={() => setPair("from", s.id)} aria-label={`Compare from ${s.id}`} />
                              from
                            </label>
                            <label className="radio">
                              <input type="radio" name="to" checked={to === s.id} onChange={() => setPair("to", s.id)} aria-label={`Compare to ${s.id}`} />
                              to
                            </label>
                          </span>
                        )}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </div>
      )}
      <div className="section">
        {from && to && from !== to ? (
          <DiffView from={from} to={to} />
        ) : completed.length < 2 ? (
          <Empty title="Nothing to compare yet">A diff needs two completed snapshots.</Empty>
        ) : (
          <Empty title="Pick two different snapshots">Choose a “from” and a “to” snapshot in the table.</Empty>
        )}
      </div>
    </>
  );
}
