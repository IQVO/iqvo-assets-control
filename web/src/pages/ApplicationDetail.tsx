import { lazy, Suspense, useState } from "react";
import { useParams } from "react-router-dom";
import { useApi } from "../api/hooks";
import type { ApplicationDetail as Detail, Asset, EventSummary, Finding } from "../api/types";
import { Boundary } from "../components/Boundary";
import { RelationList } from "../components/Relations";
import { Async, DomainChip, eventPath, graphFocusPath, impactPath, KindChip, PageHeader, SevBadge, SLink } from "../components/ui";
import { evidenceUrl, repoUrl, shortType } from "../lib/format";

const MiniGraph = lazy(() => import("../components/MiniGraph"));

function AssetBlock({ a, open }: { a: Asset; open: boolean }) {
  const ops = a.operations;
  return (
    <details className="asset" open={open}>
      <summary>
        <span className={`akind akind--${a.kind}`}>{a.kind === "openapi" ? "API" : a.kind === "asyncapi" ? "EVT" : a.kind.toUpperCase()}</span>
        <span className="asset__id">{a.id}</span>
        <span className="asset__meta">
          {a.version && <span>v{a.version}</span>}
          {a.specVersion && (
            <span>
              {a.kind} {a.specVersion}
            </span>
          )}
          {a.exposure && <span>via {a.exposure}</span>}
          <span>
            {ops.length} operation{ops.length === 1 ? "" : "s"}
          </span>
        </span>
      </summary>
      <div className="asset__body">
        {a.documents.length > 0 && <p className="asset__empty mono">{a.documents.join(" · ")}</p>}
        {ops.length === 0 ? (
          <p className="asset__empty">No operations recorded for this asset in this snapshot (it is declared without a published operation list).</p>
        ) : (
          <div className="tbl-wrap">
            <table className="tbl tbl--compact">
              <thead>
                <tr>
                  <th>Operation</th>
                  <th>What</th>
                  <th className="hide-sm">Summary</th>
                  <th className="hide-sm">Effect</th>
                </tr>
              </thead>
              <tbody>
                {ops.map((o) => (
                  <tr key={o.id}>
                    <td className="id">{o.id}</td>
                    <td>
                      {o.kind === "http" ? (
                        <span className="mono http">
                          <span className={`method method--${o.method}`}>{o.method}</span> {o.path}
                        </span>
                      ) : o.channel ? (
                        <span className="mono">
                          {o.kind === "event-send" ? "publish " : "consume "}
                          {o.channel}
                          {o.eventTypes?.length ? <span className="sub">{o.eventTypes.length} types</span> : null}
                        </span>
                      ) : (
                        <span className="mono">{o.kind}</span>
                      )}
                    </td>
                    <td className="hide-sm">{o.summary ?? <span className="zero">—</span>}</td>
                    <td className="hide-sm nowrap">
                      {o.effect ?? "—"}
                      {o.authority ? ` · ${o.authority}` : ""}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </details>
  );
}

function EventTable({ items, show }: { items: EventSummary[]; show: "consumers" | "producer" }) {
  if (!items.length) return <p className="asset__empty">None.</p>;
  return (
    <div className="tbl-wrap">
      <table className="tbl tbl--compact">
        <thead>
          <tr>
            <th>Event</th>
            <th className="hide-sm">Channel</th>
            <th className={show === "consumers" ? "num" : ""}>{show === "consumers" ? "Consumers" : "Producer"}</th>
          </tr>
        </thead>
        <tbody>
          {items.map((e) => (
            <tr key={e.type}>
              <td>
                <SLink to={eventPath(e.type)}>{e.name}</SLink>
                <span className="sub cell-type">{shortType(e.type)}</span>
              </td>
              <td className="hide-sm cell-type">{e.channel}</td>
              <td className={show === "consumers" ? "num" : ""}>
                {show === "consumers" ? e.consumerIds.length === 0 ? <span className={e.noConsumerReason ? "zero" : "attn-text"}>{e.noConsumerReason ? "0 · reasoned" : "0"}</span> : <span className="num">{e.consumerIds.length}</span> : <SLink to={`/applications/${encodeURIComponent(e.producerId)}`}>{e.producerId}</SLink>}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function FindingsList({ items }: { items: Finding[] }) {
  if (!items.length) return <p className="asset__empty">No findings for this application.</p>;
  return (
    <ul className="rows">
      {items.map((f) => (
        <li key={f.id} className="row">
          <SevBadge s={f.severity} />
          <span className="row__main">
            <span className="row__title mono">{f.code}</span>
            <span className="row__sub">{f.message}</span>
            {f.evidence.map((e, i) => (
              <a key={i} className="row__sub mono" href={evidenceUrl(e)} target="_blank" rel="noreferrer noopener">
                {e.repository}/{e.path}
              </a>
            ))}
          </span>
        </li>
      ))}
    </ul>
  );
}

type Tab = "assets" | "outbound" | "inbound" | "published" | "consumed" | "findings";

export default function ApplicationDetail() {
  const { id = "" } = useParams();
  const app = useApi<Detail>(`/v1/applications/${encodeURIComponent(id)}`);
  const [tab, setTab] = useState<Tab>("assets");
  return (
    <Async state={app} rows={8}>
      {(a) => {
        const tabs: [Tab, string, number][] = [
          ["assets", "Assets", a.assets.length],
          ["outbound", "Outbound", a.outbound.length],
          ["inbound", "Inbound", a.inbound.length],
          ["published", "Publishes", a.eventsPublished.length],
          ["consumed", "Consumes", a.eventsConsumed.length],
          ["findings", "Findings", a.findings.length],
        ];
        return (
          <>
            <PageHeader
              eyebrow={
                <>
                  <SLink to="/applications">Applications</SLink> <span aria-hidden="true">/</span> <span className="mono">{a.id}</span>
                </>
              }
              title={a.name}
              sub={a.purpose}
              actions={
                <>
                  <SLink className="btn btn--solid" to={graphFocusPath(a.id)}>
                    Open in graph
                  </SLink>
                  <SLink className="btn btn--ghost" to={impactPath(`application:${a.id}`)}>
                    Impact analysis
                  </SLink>
                </>
              }
            />
            <div className="grid grid--main">
              <section className="card" aria-labelledby="id-title">
                <div className="card__head">
                  <h2 id="id-title">Identity</h2>
                  <div className="chips">
                    <DomainChip id={a.domainId} />
                    <KindChip k={a.kind} />
                    {a.classification && <span className="chip">{a.classification}</span>}
                    {a.standard.level === "bundle" ? <span className="chip chip--bundle">bundle {a.standard.bundleVersion}</span> : <span className="chip">catalog only</span>}
                  </div>
                </div>
                <dl className="kv">
                  <dt>Repository</dt>
                  <dd>
                    <a href={repoUrl(a.repository)} target="_blank" rel="noreferrer noopener" className="mono">
                      {a.repository.replace("https://github.com/", "")}
                    </a>
                  </dd>
                  {a.tier && (
                    <>
                      <dt>Tier</dt>
                      <dd>{a.tier}</dd>
                    </>
                  )}
                  {a.description && (
                    <>
                      <dt>Description</dt>
                      <dd>{a.description}</dd>
                    </>
                  )}
                  {a.publishes.length > 0 && (
                    <>
                      <dt>Topics owned</dt>
                      <dd className="mono">{a.publishes.join(", ")}</dd>
                    </>
                  )}
                  {a.owners.length > 0 && (
                    <>
                      <dt>Owners</dt>
                      <dd>{a.owners.join(", ")}</dd>
                    </>
                  )}
                  {a.tags.length > 0 && (
                    <>
                      <dt>Tags</dt>
                      <dd className="chips">
                        {a.tags.map((t) => (
                          <span key={t} className="chip chip--mono">
                            {t}
                          </span>
                        ))}
                      </dd>
                    </>
                  )}
                </dl>
                <div className="metrics section">
                  <div>
                    <b>{a.counts.publishes}</b>
                    <span>publishes</span>
                  </div>
                  <div>
                    <b>{a.counts.consumes}</b>
                    <span>consumes</span>
                  </div>
                  <div>
                    <b>{a.counts.inbound}</b>
                    <span>inbound</span>
                  </div>
                  <div>
                    <b>{a.counts.outbound}</b>
                    <span>outbound</span>
                  </div>
                </div>
              </section>
              <section aria-label="Focus graph">
                <Boundary fallback={(err) => <div className="mini"><p className="mini__foot">Graph unavailable: {err.message}</p></div>}>
                  <Suspense fallback={<div className="mini" />}>
                    <MiniGraph focus={a.id} />
                  </Suspense>
                </Boundary>
              </section>
            </div>

            <div className="section">
              <div className="tabs" role="tablist" aria-label="Application details">
                {tabs.map(([k, label, n]) => (
                  <button key={k} type="button" role="tab" id={`tab-${k}`} aria-selected={tab === k} aria-controls={`panel-${k}`} tabIndex={tab === k ? 0 : -1} onClick={() => setTab(k)}
                    onKeyDown={(e) => {
                      const i = tabs.findIndex((t) => t[0] === tab);
                      if (e.key === "ArrowRight") setTab(tabs[(i + 1) % tabs.length][0]);
                      if (e.key === "ArrowLeft") setTab(tabs[(i - 1 + tabs.length) % tabs.length][0]);
                    }}
                  >
                    {label}
                    <span className="count">{n}</span>
                  </button>
                ))}
              </div>
              <div role="tabpanel" id={`panel-${tab}`} aria-labelledby={`tab-${tab}`}>
                {tab === "assets" && (a.assets.length ? a.assets.map((x, i) => <AssetBlock key={x.id} a={x} open={i === 0} />) : <p className="asset__empty">No assets recorded.</p>)}
                {tab === "outbound" && (
                  <div className="card card--flush">
                    <RelationList items={a.outbound} perspective="from" empty="No outbound relation: it calls nothing and no one consumes its events." />
                  </div>
                )}
                {tab === "inbound" && (
                  <div className="card card--flush">
                    <RelationList items={a.inbound} perspective="to" empty="No inbound relation: no caller, and it consumes no event." />
                  </div>
                )}
                {tab === "published" && (
                  <div className="card card--flush">
                    <EventTable items={a.eventsPublished} show="consumers" />
                  </div>
                )}
                {tab === "consumed" && (
                  <div className="card card--flush">
                    <EventTable items={a.eventsConsumed} show="producer" />
                  </div>
                )}
                {tab === "findings" && (
                  <div className="card">
                    <FindingsList items={a.findings} />
                  </div>
                )}
              </div>
            </div>
          </>
        );
      }}
    </Async>
  );
}
