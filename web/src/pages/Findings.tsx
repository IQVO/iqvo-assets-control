import { useMemo } from "react";
import { useApi } from "../api/hooks";
import type { Finding, FindingList } from "../api/types";
import { Async, Empty, PageHeader, Pager, RefLink, SevBadge, TypeBadge, usePaged } from "../components/ui";
import { evidenceUrl, shortSha } from "../lib/format";
import { useUrlFilter } from "./Systems";
import { AskButton } from "../components/AskButton";

const SEV_ORDER: Record<Finding["severity"], number> = { error: 0, warning: 1, info: 2 };

export default function Findings() {
  const f = useUrlFilter(["severity", "code", "system", "q"]);
  const all = useApi<FindingList>("/v1/findings", { system: f.get("system") });
  const q = f.get("q").toLowerCase();
  const items = useMemo(
    () =>
      (all.data?.items ?? [])
        .filter((x) => (!f.get("severity") || x.severity === f.get("severity")) && (!f.get("code") || x.code === f.get("code")) && (!q || x.message.toLowerCase().includes(q) || x.subject.id.includes(q)))
        .sort((a, b) => SEV_ORDER[a.severity] - SEV_ORDER[b.severity] || a.code.localeCompare(b.code) || a.subject.id.localeCompare(b.subject.id)),
    [all.data, f, q],
  );
  const codes = useMemo(() => {
    const m = new Map<string, { n: number; sev: Finding["severity"] }>();
    for (const x of all.data?.items ?? []) m.set(x.code, { n: (m.get(x.code)?.n ?? 0) + 1, sev: x.severity });
    return [...m.entries()].sort((a, b) => SEV_ORDER[a[1].sev] - SEV_ORDER[b[1].sev] || b[1].n - a[1].n);
  }, [all.data]);
  const { rows, pager } = usePaged(items, 50);
  return (
    <>
      <PageHeader eyebrow="Analysis" title="Findings" sub="Drift and consistency facts computed at import time: catalog drift, kind mismatches, orphan events, dangling subscriptions, unowned resources…" />
      <Async state={all} skeleton="table">
        {() => (
          <>
            <div className="codes" role="group" aria-label="Finding codes">
              {codes.map(([code, { n, sev }]) => (
                <button key={code} type="button" className={`codebtn codebtn--${sev}`} aria-pressed={f.get("code") === code} onClick={() => f.set("code", f.get("code") === code ? "" : code)}>
                  <span className="mono">{code}</span>
                  <span className="num">{n}</span>
                </button>
              ))}
            </div>
            <div className="filters">
              <label className="field field--grow">
                <span>Filter</span>
                <input className="input" value={f.get("q")} placeholder="Message or subject" onChange={(e) => f.set("q", e.target.value)} />
              </label>
              <label className="field">
                <span>Severity</span>
                <select className="select" value={f.get("severity")} onChange={(e) => f.set("severity", e.target.value)}>
                  <option value="">All</option>
                  <option value="error">error</option>
                  <option value="warning">warning</option>
                  <option value="info">info</option>
                </select>
              </label>
              {f.get("system") && (
                <span className="chip">
                  system {f.get("system")}
                  <button type="button" className="linkbtn" onClick={() => f.set("system", "")} aria-label="Clear the system filter">
                    ×
                  </button>
                </span>
              )}
              <span className="filters__meta">{`${items.length} of ${all.data?.items.length ?? 0}`}</span>
            </div>
            {items.length ? (
              <>
                <ul className="findings">
                  {rows.map((x) => (
                    <li key={x.id} className="finding">
                      <div className="finding__head">
                        <SevBadge s={x.severity} />
                        <span className="mono finding__code">{x.code}</span>
                        <TypeBadge type={x.subject.type} />
                        <RefLink r={x.subject} />
                        <AskButton r={x.subject} className="askbtn--row" />
                        {x.system && x.system.id !== x.subject.id && (
                          <span className="muted">
                            in <RefLink r={x.system} />
                          </span>
                        )}
                      </div>
                      <p>{x.message}</p>
                      {x.evidence.length > 0 && (
                        <p className="evid">
                          {x.evidence.map((e, i) => (
                            <a key={i} href={evidenceUrl(e)} target="_blank" rel="noreferrer" title={e.note}>
                              {e.repository.replace(/^IQVO\//, "")}/{e.path}
                              {e.commit ? `@${shortSha(e.commit)}` : ""}
                            </a>
                          ))}
                        </p>
                      )}
                    </li>
                  ))}
                </ul>
                <Pager label="Findings" {...pager} />
              </>
            ) : (
              <Empty title="No findings match">Clear a filter to see more.</Empty>
            )}
          </>
        )}
      </Async>
    </>
  );
}
