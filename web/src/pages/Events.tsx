import { useMemo } from "react";
import { useSearchParams } from "react-router-dom";
import { useApi } from "../api/hooks";
import type { Domain, EventSummary, List } from "../api/types";
import { appPath, Async, Empty, eventPath, PageHeader, SLink } from "../components/ui";
import { shortType } from "../lib/format";
import { tintClass } from "../lib/theme";

export default function Events() {
  const [sp, setSp] = useSearchParams();
  const q = sp.get("q") ?? "";
  const domain = sp.get("domain") ?? "";
  const stream = sp.get("stream") ?? "events";
  const consumers = sp.get("consumers") ?? "";
  const producer = sp.get("producer") ?? "";
  const events = useApi<List<EventSummary>>("/v1/events", { domain, stream: stream === "all" ? "" : stream, producer });
  const domains = useApi<List<Domain>>("/v1/domains");
  const setParam = (k: string, v: string) => {
    const next = new URLSearchParams(sp);
    if (v) next.set(k, v);
    else next.delete(k);
    setSp(next, { replace: true });
  };
  const filtered = useMemo(() => {
    const t = q.trim().toLowerCase();
    return (events.data?.items ?? []).filter(
      (e) =>
        (!t || e.type.toLowerCase().includes(t) || (e.summary ?? "").toLowerCase().includes(t)) &&
        (!consumers || (consumers === "none" ? e.consumerIds.length === 0 : consumers === "unreasoned" ? e.consumerIds.length === 0 && !e.noConsumerReason : e.consumerIds.length > 0)),
    );
  }, [events.data, q, consumers]);
  const grouped = useMemo(() => {
    const byDomain = new Map<string, Map<string, EventSummary[]>>();
    for (const e of filtered) {
      if (!byDomain.has(e.domainId)) byDomain.set(e.domainId, new Map());
      const m = byDomain.get(e.domainId)!;
      if (!m.has(e.producerId)) m.set(e.producerId, []);
      m.get(e.producerId)!.push(e);
    }
    return [...byDomain.entries()].map(([d, m]) => [d, [...m.entries()].sort((a, b) => a[0].localeCompare(b[0]))] as const);
  }, [filtered]);
  const domainName = (id: string) => domains.data?.items.find((d) => d.id === id)?.name ?? id;
  const narrow = !!q.trim() || !!producer || !!consumers;

  return (
    <>
      <PageHeader eyebrow="Landscape" title="Events" sub="The CloudEvents catalog: every type a context publishes on a topic it owns, who consumes it, and why a type without consumers may be fine." />
      <div className="filters" role="search">
        <label className="field field--grow">
          <span>Filter</span>
          <input className="input mono" type="search" value={q} placeholder="type or summary, e.g. StockAdjusted" onChange={(e) => setParam("q", e.target.value)} />
        </label>
        <label className="field">
          <span>Domain</span>
          <select className="select" value={domain} onChange={(e) => setParam("domain", e.target.value)}>
            <option value="">All domains</option>
            {(domains.data?.items ?? []).map((d) => (
              <option key={d.id} value={d.id}>
                {d.name}
              </option>
            ))}
          </select>
        </label>
        <label className="field">
          <span>Stream</span>
          <select className="select" value={stream} onChange={(e) => setParam("stream", e.target.value === "events" ? "" : e.target.value)}>
            <option value="events">Integration (.events)</option>
            <option value="analytics">Analytics only</option>
            <option value="all">All streams</option>
          </select>
        </label>
        <label className="field">
          <span>Consumers</span>
          <select className="select" value={consumers} onChange={(e) => setParam("consumers", e.target.value)}>
            <option value="">Any</option>
            <option value="some">With consumers</option>
            <option value="none">Without consumers</option>
            <option value="unreasoned">Without consumers or reason</option>
          </select>
        </label>
        {producer && (
          <button type="button" className="btn btn--ghost btn--sm" onClick={() => setParam("producer", "")}>
            Producer: {producer} ×
          </button>
        )}
        {events.data && (
          <span className="filters__meta" role="status">
            {filtered.length} of {events.data.items.length} types
          </span>
        )}
      </div>
      <Async state={events}>
        {() =>
          filtered.length === 0 ? (
            <Empty title="No event type matches">Clear a filter to see more.</Empty>
          ) : (
            <div>
              {grouped.map(([d, producers]) => (
                <section key={d} className={`evgroup ${tintClass(d)}`} aria-labelledby={`evd-${d}`}>
                  <header>
                    <h2 id={`evd-${d}`}>{domainName(d)}</h2>
                    <span className="count">
                      {producers.reduce((n, [, xs]) => n + xs.length, 0)} types · {producers.length} producers
                    </span>
                  </header>
                  {producers.map(([p, xs]) => {
                    const orphans = xs.filter((e) => !e.consumerIds.length);
                    const unreasoned = orphans.filter((e) => !e.noConsumerReason).length;
                    return (
                      <details key={p} className="producer" open={narrow}>
                        <summary>
                          <b>{p}</b>
                          <span className="counts">
                            <span>{xs.length} types</span>
                            <span>{orphans.length} without consumers</span>
                            {unreasoned > 0 && <span className="attn-text">{unreasoned} unreasoned</span>}
                          </span>
                        </summary>
                        <div className="tbl-wrap">
                          <table className="tbl tbl--compact">
                            <thead>
                              <tr>
                                <th>Event</th>
                                <th className="hide-md">Entity</th>
                                <th className="hide-sm">Channel</th>
                                <th>Consumers</th>
                              </tr>
                            </thead>
                            <tbody>
                              {xs.map((e) => (
                                <tr key={e.type}>
                                  <td>
                                    <SLink to={eventPath(e.type)}>{e.name}</SLink>
                                    <span className="sub cell-type hide-sm">{shortType(e.type)}</span>
                                  </td>
                                  <td className="hide-md mono">{e.entity}</td>
                                  <td className="hide-sm cell-type">{e.channel}</td>
                                  <td>
                                    {e.consumerIds.length ? (
                                      <span className="chips">
                                        {e.consumerIds.slice(0, 4).map((c) => (
                                          <SLink key={c} className="chip chip--mono" to={appPath(c)}>
                                            {c}
                                          </SLink>
                                        ))}
                                        {e.consumerIds.length > 4 && <span className="muted">+{e.consumerIds.length - 4}</span>}
                                      </span>
                                    ) : e.noConsumerReason ? (
                                      <span className="muted" title={e.noConsumerReason}>
                                        none · reasoned
                                      </span>
                                    ) : (
                                      <span className="attn-text">none · no reason</span>
                                    )}
                                  </td>
                                </tr>
                              ))}
                            </tbody>
                          </table>
                        </div>
                      </details>
                    );
                  })}
                </section>
              ))}
            </div>
          )
        }
      </Async>
    </>
  );
}
