// The decision records of the registry (ADR 0016): the architecture decision records of every
// repository, found from the system and service pages, listed fleet-wide under Catalog, and read
// next to the contracts they explain (OpenAPI, AsyncAPI, MCP, A2A).
import { useMemo } from "react";
import { useParams } from "react-router-dom";
import { seg } from "../api/client";
import { useDecision, useDecisions, useDecisionText } from "../api/decisions";
import { useApi } from "../api/hooks";
import { useSpecList } from "../api/specs";
import type { Decision, System } from "../api/types";
import { SpecTabs } from "../components/spec/SpecTabs";
import { StatusChip, statusMix } from "../components/DecisionBits";
import { Async, Empty, ErrorState, Loading, PageHeader, Pager, RefLink, SLink, usePaged } from "../components/ui";
import { byNumber, collectionLabel, decisionHref, incoming, RELATION_LABEL, STATUS_LABEL, STATUS_ORDER, systemDecisionsHref } from "../lib/decisions";
import { repoUrl } from "../lib/format";
import { Markdown } from "../lib/markdown";
import { specPath } from "../lib/paths";
import { useUrlFilter } from "./Systems";
import "../styles/decisions.css";

function DecisionRows({ items, collection }: { items: Decision[]; collection: boolean }) {
  return (
    <div className="card card--flush">
      <div className="tbl-wrap">
        <table className="tbl dtbl">
          <caption className="sr">Decision records</caption>
          <thead>
            <tr>
              {collection && <th className="hide-sm">Where</th>}
              <th className="num">ADR</th>
              <th>Decision</th>
              <th>Status</th>
              <th className="hide-sm">Date</th>
            </tr>
          </thead>
          <tbody>
            {items.map((d) => (
              <tr key={d.id} className={d.status === "superseded" || d.status === "rejected" || d.status === "deprecated" ? "dtbl__old" : undefined}>
                {collection && (
                  <td className="hide-sm">
                    {d.system ? <RefLink r={d.system} /> : <span className="mono">{d.collection}</span>}
                    {d.scope === "fleet" && <span className="chip chip--mono">fleet</span>}
                  </td>
                )}
                <td className="num mono">{d.number}</td>
                <td>
                  <SLink to={decisionHref(d.id)}>{d.title}</SLink>
                  {d.summary && <span className="sub clamp">{d.summary}</span>}
                </td>
                <td>
                  <StatusChip status={d.status} />
                </td>
                <td className="hide-sm mono">{d.date ?? "—"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}

/** Every decision record of the snapshot, filtered. */
export function DecisionsIndex() {
  const f = useUrlFilter(["q", "scope", "status", "system"]);
  const all = useDecisions({});
  const items = useMemo(() => all.data?.items ?? [], [all.data]);
  const systems = useMemo(() => {
    const m = new Map<string, string>();
    for (const d of items) if (d.system) m.set(d.system.id, d.system.name);
    return [...m.entries()].sort((a, b) => a[1].localeCompare(b[1]));
  }, [items]);
  const q = f.get("q").toLowerCase();
  const scope = f.get("scope");
  const status = f.get("status");
  const system = f.get("system");
  const rows = useMemo(
    () =>
      items.filter(
        (d) =>
          (!scope || d.scope === scope) &&
          (!status || d.status === status) &&
          (!system || d.system?.id === system || d.collection === system) &&
          (!q || d.id.toLowerCase().includes(q) || d.title.toLowerCase().includes(q) || d.summary?.toLowerCase().includes(q)),
      ),
    [items, q, scope, status, system],
  );
  const { rows: page, pager } = usePaged(rows, 50);
  const fleet = useMemo(() => [...new Set(items.filter((d) => d.scope === "fleet").map((d) => d.collection))].sort(), [items]);
  return (
    <>
      <PageHeader
        eyebrow="Catalog"
        title="Decision records"
        sub="The architecture decisions of every repository (docs/adr), with their status, in one place. Open one to read it next to the OpenAPI, AsyncAPI, MCP and A2A documents of its system."
      />
      <div className="filters">
        <label className="field field--grow">
          <span>Filter</span>
          <input className="input" value={f.get("q")} placeholder="Title, summary or id" onChange={(e) => f.set("q", e.target.value)} />
        </label>
        <label className="field">
          <span>System</span>
          <select className="select" value={f.get("system")} onChange={(e) => f.set("system", e.target.value)}>
            <option value="">All systems</option>
            {systems.map(([id, name]) => (
              <option key={id} value={id}>
                {name}
              </option>
            ))}
            {fleet.length > 0 && (
              <optgroup label="Fleet decisions">
                {fleet.map((c) => (
                  <option key={c} value={c}>
                    {c}
                  </option>
                ))}
              </optgroup>
            )}
          </select>
        </label>
        <label className="field">
          <span>Scope</span>
          <select className="select" value={f.get("scope")} onChange={(e) => f.set("scope", e.target.value)}>
            <option value="">Systems and fleet</option>
            <option value="system">A system's</option>
            <option value="fleet">Fleet-wide</option>
          </select>
        </label>
        <label className="field">
          <span>Status</span>
          <select className="select" value={f.get("status")} onChange={(e) => f.set("status", e.target.value)}>
            <option value="">Any status</option>
            {STATUS_ORDER.map((s) => (
              <option key={s} value={s}>
                {STATUS_LABEL[s]}
              </option>
            ))}
          </select>
        </label>
        <span className="filters__meta">{all.data ? `${rows.length} of ${items.length}` : ""}</span>
      </div>
      <Async state={all} skeleton="table">
        {() => (
          <>
            {rows.length > 0 && <DecisionRows items={page} collection />}
            {!rows.length && (
              <Empty title={items.length ? "No decision record matches the filters" : "No decision records in this snapshot"}>
                {items.length ? "Clear the filter, the system, the scope or the status to see more." : "Records are read from every repository's docs/adr at the next import."}
              </Empty>
            )}
            <Pager label="Decision records" {...pager} />
          </>
        )}
      </Async>
    </>
  );
}

/** The records of one system: the page the system's header links to. */
export function SystemDecisions() {
  const { id = "" } = useParams();
  const sys = useApi<System>(`/v1/systems/${seg(id)}`);
  const f = useUrlFilter(["status"]);
  const l = useDecisions({ system: id });
  const items = l.data?.items ?? [];
  const rows = items.filter((d) => !f.get("status") || d.status === f.get("status"));
  return (
    <Async state={sys} skeleton="page">
      {(s) => (
        <>
          <PageHeader eyebrow={<SLink to={`/systems/${seg(s.id)}`}>{s.name}</SLink>} title="Decision records" sub={`Why ${s.name} is the way it is: the architecture decisions its repository records, most recent last.`} />
          <SpecTabs system={s.id} active="decisions" />
          <div className="filters">
            <label className="field">
              <span>Status</span>
              <select className="select" value={f.get("status")} onChange={(e) => f.set("status", e.target.value)}>
                <option value="">Any status</option>
                {STATUS_ORDER.filter((x) => items.some((d) => d.status === x)).map((x) => (
                  <option key={x} value={x}>
                    {STATUS_LABEL[x]}
                  </option>
                ))}
              </select>
            </label>
            <span className="filters__meta">{l.data ? statusMix(items) : ""}</span>
          </div>
          <Async state={l} skeleton="table">
            {() =>
              rows.length ? (
                <DecisionRows items={rows} collection={false} />
              ) : (
                <Empty title={items.length ? "No record has that status" : "No decision records"}>{items.length ? "Choose another status." : `${s.name}'s repository holds no docs/adr records in this snapshot.`}</Empty>
              )
            }
          </Async>
        </>
      )}
    </Async>
  );
}

/** What each of the system's documents is called next to a record. */
const DOCUMENT_LABEL: Record<string, string> = {
  openapi: "OpenAPI",
  asyncapi: "AsyncAPI",
  "mcp-server-card": "MCP server card",
  "mcp-primitives": "MCP tools and resources",
  "a2a-agent-card": "A2A agent card",
};

/** One record: its text, what it says about itself, and the contracts and records around it. */
export function DecisionPage() {
  const { id = "" } = useParams();
  const d = useDecision(id);
  return (
    <Async state={d} skeleton="page">
      {(x) => <Record d={x} />}
    </Async>
  );
}

function Record({ d }: { d: Decision }) {
  const text = useDecisionText(d.id);
  const siblings = useDecisions({ collection: d.collection });
  const items = useMemo(() => siblings.data?.items ?? [], [siblings.data]);
  const nums = useMemo(() => byNumber(items), [items]);
  const links = useMemo(() => ({ adr: (n: string) => (nums.get(n) ? decisionHref(nums.get(n)!.id) : undefined) }), [nums]);
  const specs = useSpecList(d.system?.id ?? "");
  // what the record states, and what the others state about it; both sides often say the same thing
  const rel = [
    ...d.relations.filter((r) => RELATION_LABEL[r.kind]).map((r) => ({ kind: r.kind, number: r.number, decision: r.decision ? items.find((i) => i.id === r.decision) : undefined })),
    ...incoming(items, d.id).map((r) => ({ kind: r.kind, number: r.decision.number, decision: r.decision })),
  ].filter((r, i, all) => all.findIndex((o) => o.kind === r.kind && o.number === r.number) === i);
  const sorted = [...items].sort((a, b) => a.number.localeCompare(b.number));
  const at = sorted.findIndex((i) => i.id === d.id);
  const prev = at > 0 ? sorted[at - 1] : undefined;
  const next = at >= 0 ? sorted[at + 1] : undefined;
  const file = `${repoUrl(d.repository)}/blob/${d.commit || "HEAD"}/${d.path}`;
  return (
    <article className="rpage">
      <header className="rhead">
        <div className="ph__eyebrow">
          <SLink to="/decisions">Decision records</SLink>
          <span aria-hidden="true">/</span>
          {d.system ? <SLink to={systemDecisionsHref(d.system.id)}>{d.system.name}</SLink> : <span className="mono">{d.collection}</span>}
          <span aria-hidden="true">/</span>
          <span className="mono">{d.number}</span>
        </div>
        <div className="rhead__title">
          <span className="tbadge tbadge--decision">ADR {d.number}</span>
          <h1>{d.title}</h1>
          <StatusChip status={d.status} />
        </div>
        {d.summary && <p className="rhead__summary">{d.summary}</p>}
        {d.statusText && d.statusText !== STATUS_LABEL[d.status] && <p className="muted dstatus__text">{d.statusText}</p>}
        {d.status === "superseded" && (
          <p className="dnote" role="note">
            This record was replaced.
            {rel.filter((r) => r.kind === "superseded-by" && r.decision).map((r) => (
              <span key={r.decision!.id}>
                {" "}
                Read <SLink to={decisionHref(r.decision!.id)}>ADR {r.number}: {r.decision!.title}</SLink> instead.
              </span>
            ))}
          </p>
        )}
      </header>
      <div className="rbody">
        <div className="rmain">
          {text.loading && <Loading label="Loading the record" rows={6} />}
          {text.error && <ErrorState error={text.error} onRetry={text.reload} />}
          {text.data !== undefined && <Markdown source={text.data} links={links} />}
        </div>
        <aside className="quick" aria-label="Quick reference">
          <h2>Quick reference</h2>
          <dl className="kv kv--stack">
            <div className="contents-row">
              <dt>Status</dt>
              <dd>
                <StatusChip status={d.status} />
              </dd>
            </div>
            {d.date && (
              <div className="contents-row">
                <dt>Date</dt>
                <dd className="mono">{d.date}</dd>
              </div>
            )}
            <div className="contents-row">
              <dt>{d.system ? "System" : "Collection"}</dt>
              <dd>{d.system ? <RefLink r={d.system} /> : <span className="mono">{d.collection}</span>}</dd>
            </div>
            <div className="contents-row">
              <dt>Source</dt>
              <dd>
                <a href={file} target="_blank" rel="noopener noreferrer" className="mono">
                  {d.path}
                </a>
                {d.commit && <span className="sub mono">{d.repository} @ {d.commit.slice(0, 7)}</span>}
              </dd>
            </div>
          </dl>
          {d.system && (
            <>
              <h2>Contracts of {d.system.name}</h2>
              <ul className="quick__links dcontracts">
                {specs.data?.items.map((s) => (
                  <li key={`${s.source}|${s.path}`}>
                    <SLink to={specPath(d.system!.id, s)}>{DOCUMENT_LABEL[s.kind] ?? s.kind}</SLink>
                    <span className="sub mono">{s.path.split("/").pop()}</span>
                  </li>
                ))}
                {specs.data && specs.data.items.length === 0 && <li className="muted">This system publishes no specification document.</li>}
                <li>
                  <SLink to={`/services/${seg(d.system.id)}`}>Service, interfaces and containers</SLink>
                </li>
                <li>
                  <SLink to={`/systems/${seg(d.system.id)}`}>System overview</SLink>
                </li>
              </ul>
            </>
          )}
          {rel.length > 0 && (
            <>
              <h2>Related records</h2>
              <ul className="quick__links drel">
                {rel.map((r, i) => (
                  <li key={`${r.kind}${r.number}${i}`}>
                    <span className="muted">{RELATION_LABEL[r.kind]}</span>{" "}
                    {r.decision ? (
                      <SLink to={decisionHref(r.decision.id)} title={r.decision.title}>
                        ADR {r.number}
                      </SLink>
                    ) : (
                      <span>ADR {r.number}</span>
                    )}
                    {r.decision && <span className="sub clamp">{r.decision.title}</span>}
                  </li>
                ))}
              </ul>
            </>
          )}
          {(prev || next) && (
            <>
              <h2>In {collectionLabel(d)}</h2>
              <ul className="quick__links">
                {prev && (
                  <li>
                    <SLink to={decisionHref(prev.id)}>← ADR {prev.number}</SLink>
                    <span className="sub clamp">{prev.title}</span>
                  </li>
                )}
                {next && (
                  <li>
                    <SLink to={decisionHref(next.id)}>ADR {next.number} →</SLink>
                    <span className="sub clamp">{next.title}</span>
                  </li>
                )}
                <li>
                  <SLink to={d.system ? systemDecisionsHref(d.system.id) : `/decisions?system=${seg(d.collection)}`}>All {items.length || ""} records</SLink>
                </li>
              </ul>
            </>
          )}
        </aside>
      </div>
    </article>
  );
}
