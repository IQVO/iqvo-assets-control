import { useMemo } from "react";
import { useSearchParams } from "react-router-dom";
import { useApi } from "../api/hooks";
import type { Finding, List } from "../api/types";
import { appPath, Async, Empty, eventPath, PageHeader, SevBadge, SLink } from "../components/ui";
import { evidenceUrl, shortSha } from "../lib/format";

const SEVS: Finding["severity"][] = ["error", "warning", "info"];

function Subject({ f }: { f: Finding }) {
  if (f.subjectType === "application") return <SLink to={appPath(f.subjectId)}>{f.subjectId}</SLink>;
  if (f.subjectType === "event") return <SLink to={eventPath(f.subjectId)}>{f.subjectId.split(".").pop()}</SLink>;
  return <span className="mono">{f.subjectId}</span>;
}

export default function Findings() {
  const [sp, setSp] = useSearchParams();
  const severity = sp.get("severity") ?? "";
  const code = sp.get("code") ?? "";
  const application = sp.get("application") ?? "";
  const all = useApi<List<Finding>>("/v1/findings");
  const setParam = (k: string, v: string) => {
    const next = new URLSearchParams(sp);
    if (v) next.set(k, v);
    else next.delete(k);
    setSp(next, { replace: true });
  };
  const codes = useMemo(() => [...new Set((all.data?.items ?? []).map((f) => f.code))].sort(), [all.data]);
  const apps = useMemo(() => [...new Set((all.data?.items ?? []).map((f) => f.applicationId).filter(Boolean) as string[])].sort(), [all.data]);
  const rows = (all.data?.items ?? []).filter((f) => (!severity || f.severity === severity) && (!code || f.code === code) && (!application || f.applicationId === application));
  const count = (s: Finding["severity"]) => (all.data?.items ?? []).filter((f) => f.severity === s).length;

  return (
    <>
      <PageHeader eyebrow="Analysis" title="Findings" sub="Drift and consistency facts computed at the end of each import: orphan events, dangling subscriptions, missing bundles, undeclared dependencies, forbidden sibling calls, cross-org events." />
      <div className="filters" role="search">
        <div className="field">
          <span>Severity</span>
          <div className="seg" role="group" aria-label="Severity">
            <button type="button" aria-pressed={!severity} onClick={() => setParam("severity", "")}>
              All
            </button>
            {SEVS.map((s) => (
              <button key={s} type="button" aria-pressed={severity === s} onClick={() => setParam("severity", s)}>
                {s} <span className="num">{all.data ? count(s) : ""}</span>
              </button>
            ))}
          </div>
        </div>
        <label className="field">
          <span>Code</span>
          <select className="select mono" value={code} onChange={(e) => setParam("code", e.target.value)}>
            <option value="">All codes</option>
            {codes.map((c) => (
              <option key={c} value={c}>
                {c}
              </option>
            ))}
          </select>
        </label>
        <label className="field">
          <span>Application</span>
          <select className="select" value={application} onChange={(e) => setParam("application", e.target.value)}>
            <option value="">All applications</option>
            {apps.map((a) => (
              <option key={a} value={a}>
                {a}
              </option>
            ))}
          </select>
        </label>
        {all.data && (
          <span className="filters__meta" role="status">
            {rows.length} of {all.data.items.length}
          </span>
        )}
      </div>
      <Async state={all}>
        {() =>
          rows.length === 0 ? (
            <Empty title={all.data?.items.length ? "No finding matches" : "No findings"}>{all.data?.items.length ? "Clear a filter to see more." : "The landscape is consistent with every rule."}</Empty>
          ) : (
            <div className="card card--flush">
              <div className="tbl-wrap">
                <table className="tbl">
                  <caption className="sr">Findings</caption>
                  <thead>
                    <tr>
                      <th>Severity</th>
                      <th>Finding</th>
                      <th className="hide-sm">Subject</th>
                      <th className="hide-md">Evidence</th>
                    </tr>
                  </thead>
                  <tbody>
                    {rows.slice(0, 400).map((f) => (
                      <tr key={f.id}>
                        <td>
                          <SevBadge s={f.severity} />
                        </td>
                        <td>
                          <span className="id">{f.code}</span>
                          <span className="sub">{f.message}</span>
                        </td>
                        <td className="hide-sm">
                          <Subject f={f} />
                          {f.applicationId && f.applicationId !== f.subjectId && (
                            <span className="sub">
                              in <SLink to={appPath(f.applicationId)}>{f.applicationId}</SLink>
                            </span>
                          )}
                        </td>
                        <td className="hide-md">
                          {f.evidence.map((e, i) => (
                            <a key={i} className="sub mono" href={evidenceUrl(e)} target="_blank" rel="noreferrer noopener" title={e.note}>
                              {e.path}
                              {e.commit ? `@${shortSha(e.commit)}` : ""}
                            </a>
                          ))}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              {rows.length > 400 && <p className="asset__empty">Showing the first 400 of {rows.length}; narrow the filters.</p>}
            </div>
          )
        }
      </Async>
    </>
  );
}
