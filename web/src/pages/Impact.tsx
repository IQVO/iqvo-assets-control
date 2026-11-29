import { useMemo } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import { useApi } from "../api/hooks";
import type { Impact, Relationship } from "../api/types";
import { SearchBox } from "../components/Search";
import { Async, Empty, PageHeader, Pager, ProvChips, RefLink, TechTag, TypeBadge, usePaged, withSnapshot } from "../components/ui";
import { evidenceUrl, plural, shortSha, typeLabel } from "../lib/format";
import { refPath } from "../lib/paths";

const TARGET_TYPES = ["system", "service", "event", "command", "query", "channel"];

/** Blast radius: one ring per distance, every affected system on its ring. */
function Rings({ impact }: { impact: Impact }) {
  const navigate = useNavigate();
  const [sp] = useSearchParams();
  const max = Math.max(1, ...impact.affected.map((a) => a.distance));
  const S = 560;
  const c = S / 2;
  const ringR = (d: number) => 46 + (d * (c - 70)) / max;
  const byDist = new Map<number, typeof impact.affected>();
  for (const a of impact.affected) byDist.set(a.distance, [...(byDist.get(a.distance) ?? []), a]);
  return (
    <figure className="dark rings">
      <svg viewBox={`0 0 ${S} ${S}`} role="img" aria-label={`${plural(impact.affected.length, "system")} affected by a change to ${impact.target.name}, on ${max} ring${max > 1 ? "s" : ""} by distance`}>
        {Array.from({ length: max }, (_, i) => (
          <g key={i}>
            <circle cx={c} cy={c} r={ringR(i + 1)} className="rings__ring" />
            <text x={c + 4} y={c - ringR(i + 1) + 12} className="rings__label">
              {i + 1}
            </text>
          </g>
        ))}
        {[...byDist.entries()].flatMap(([d, list]) =>
          list.map((a, i) => {
            const ang = (2 * Math.PI * i) / list.length - Math.PI / 2 + d * 0.35;
            const x = c + ringR(d) * Math.cos(ang);
            const y = c + ringR(d) * Math.sin(ang);
            const to = refPath(a.resource)!;
            return (
              <a
                key={a.resource.id}
                href={to}
                className="rings__node"
                onClick={(e) => {
                  e.preventDefault();
                  navigate(withSnapshot(to, sp.get("snapshot")));
                }}
              >
                <circle cx={x} cy={y} r={7} className={`d${Math.min(d, 6)}`} />
                <text x={x + 10} y={y + 3}>
                  {a.resource.name.length > 22 ? `${a.resource.name.slice(0, 21)}…` : a.resource.name}
                </text>
                <title>{`${a.resource.name} — distance ${d}`}</title>
              </a>
            );
          }),
        )}
        <g className="rings__target">
          <circle cx={c} cy={c} r={14} />
          <text x={c} y={c + 30} textAnchor="middle">
            {impact.target.name.length > 30 ? `${impact.target.name.slice(0, 29)}…` : impact.target.name}
          </text>
        </g>
      </svg>
    </figure>
  );
}

function Evidence({ r }: { r: Relationship }) {
  if (!r.evidence.length) return <span className="zero">—</span>;
  return (
    <span className="evid">
      {r.evidence.map((e, i) => (
        <a key={i} href={evidenceUrl(e)} target="_blank" rel="noreferrer" title={e.note}>
          {e.repository.replace(/^IQVO\//, "")}/{e.path}
          {e.commit ? `@${shortSha(e.commit)}` : ""}
        </a>
      ))}
    </span>
  );
}

function RelTable({ rels }: { rels: Relationship[] }) {
  const { rows, pager } = usePaged(rels, 25);
  return (
    <>
      <div className="card card--flush">
        <div className="tbl-wrap">
          <table className="tbl tbl--compact">
            <caption className="sr">Relationships that carry the impact</caption>
            <thead>
              <tr>
                <th>From</th>
                <th>Relationship</th>
                <th>To</th>
                <th className="hide-sm">Provenance</th>
                <th className="hide-md">Evidence</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((r) => (
                <tr key={r.id}>
                  <td>
                    <RefLink r={r.from} />
                    <span className="sub">{typeLabel(r.from.type)}</span>
                  </td>
                  <td className="nowrap">
                    {r.type} {r.technology && <TechTag t={r.technology} />}
                    {r.business?.process && <span className="sub mono">{r.business.process}</span>}
                  </td>
                  <td>
                    <RefLink r={r.to} />
                    <span className="sub">{typeLabel(r.to.type)}</span>
                  </td>
                  <td className="hide-sm">
                    <ProvChips ps={r.provenance} />
                  </td>
                  <td className="hide-md">
                    <Evidence r={r} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
      <Pager label="Relationships" {...pager} />
    </>
  );
}

export default function ImpactPage() {
  const [sp, setSp] = useSearchParams();
  const target = sp.get("target") ?? "";
  const depth = Math.min(6, Math.max(1, Number(sp.get("depth") ?? 3) || 3));
  const im = useApi<Impact>(target ? "/v1/impact" : null, { target, depth });
  const set = (k: string, v: string) => {
    const next = new URLSearchParams(sp);
    next.set(k, v);
    setSp(next);
  };
  const byDistance = useMemo(() => {
    const m = new Map<number, number>();
    for (const a of im.data?.affected ?? []) m.set(a.distance, (m.get(a.distance) ?? 0) + 1);
    return [...m.entries()].sort((a, b) => a[0] - b[0]);
  }, [im.data]);
  return (
    <>
      <PageHeader eyebrow="Analysis" title="Impact" sub="Who depends on it: the consumers of an event, the callers of a command or query, the dependents of a system — directly (distance 1) and transitively." />
      <div className="card picker">
        <div className="field field--grow">
          <span className="field-label" id="impact-target">
            Target
          </span>
          <SearchBox onPick={(h) => set("target", `${h.type}:${h.id}`)} label="Impact target" placeholder="A system, service, event, command, query or channel…" types={TARGET_TYPES} />
        </div>
        <label className="field">
          <span>Depth</span>
          <select className="select" value={depth} onChange={(e) => set("depth", e.target.value)}>
            {[1, 2, 3, 4, 5, 6].map((d) => (
              <option key={d} value={d}>
                {d} hop{d > 1 ? "s" : ""}
              </option>
            ))}
          </select>
        </label>
      </div>
      {!target ? (
        <Empty title="Pick a target">Search for a system, a service, an event, a command, a query or a channel to see what a change to it would hit.</Empty>
      ) : (
        <Async state={im}>
          {(x) => (
            <>
              <div className="impact-head">
                <TypeBadge type={x.target.type} />
                <h2>
                  <RefLink r={x.target} />
                </h2>
                <span className="muted">
                  {plural(x.affected.length, "system")} affected · {byDistance.map(([d, n]) => `${n} at distance ${d}`).join(" · ") || "nothing depends on it"}
                </span>
              </div>
              {x.affected.length > 0 ? (
                <div className="impact-grid">
                  <Rings impact={x} />
                  <div className="card card--flush">
                    <div className="tbl-wrap">
                      <table className="tbl tbl--compact">
                        <caption className="sr">Affected systems</caption>
                        <thead>
                          <tr>
                            <th className="num">Dist.</th>
                            <th>System</th>
                            <th className="hide-sm">Path</th>
                            <th>Via</th>
                          </tr>
                        </thead>
                        <tbody>
                          {x.affected.map((a) => (
                            <tr key={a.resource.id}>
                              <td className="num">
                                <span className={`dist d${Math.min(a.distance, 6)}`}>{a.distance}</span>
                              </td>
                              <td>
                                <RefLink r={a.resource} />
                              </td>
                              <td className="hide-sm">
                                <span className="path">
                                  {a.path.map((p, i) => (
                                    <span key={`${p.type}:${p.id}`} className="path__step">
                                      {i > 0 && <span aria-hidden="true">→</span>}
                                      <RefLink r={p} />
                                    </span>
                                  ))}
                                </span>
                              </td>
                              <td>
                                <span className="chips chips--tight">
                                  {a.technologies.filter(Boolean).map((t) => (
                                    <TechTag key={t} t={t} />
                                  ))}
                                </span>
                              </td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                  </div>
                </div>
              ) : (
                <Empty title="Nothing depends on it">No system consumes, calls or depends on {x.target.name} in this snapshot.</Empty>
              )}
              {x.relationships.length > 0 && (
                <section className="section" aria-labelledby="imp-rels">
                  <h2 className="section-title" id="imp-rels">
                    Relationships that carry it <span className="count">{x.relationships.length}</span>
                  </h2>
                  <RelTable rels={x.relationships} />
                </section>
              )}
            </>
          )}
        </Async>
      )}
    </>
  );
}
