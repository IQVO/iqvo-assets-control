// The overview as a dashboard that uses the screen: the snapshot hero and its
// counts, then a 12-column grid of panels (domains, the latest import, most
// depended-on systems, findings, standard coverage, message mix, longest flows)
// that reflows to two columns and then one.
import { useMemo } from "react";
import { useApi } from "../api/hooks";
import type { DomainList, Finding, FindingList, FlowList, SystemList } from "../api/types";
import { useSnapshots } from "../components/Shell";
import { Async, DomainChip, Empty, RefLink, RequestImportButton, SevBadge, SLink, Stat } from "../components/ui";
import { dateTime, relativeTime, shortSha, SYSTEM_KIND_LABEL } from "../lib/format";
import { tintClass } from "../lib/theme";

const SEV: Finding["severity"][] = ["error", "warning", "info"];

function Panel({ id, title, link, span, children, note }: { id: string; title: string; link?: { to: string; label: string }; span: string; children: React.ReactNode; note?: React.ReactNode }) {
  return (
    <section className={`card panel ${span}`} aria-labelledby={id}>
      <div className="card__head">
        <h2 id={id}>{title}</h2>
        {link && <SLink to={link.to}>{link.label}</SLink>}
      </div>
      {children}
      {note && <p className="card__note">{note}</p>}
    </section>
  );
}

/** A horizontal bar made of parts (CSS widths via style props: CSP-safe). */
function Bar({ parts, label }: { parts: { n: number; cls: string; title: string }[]; label: string }) {
  const total = parts.reduce((s, p) => s + p.n, 0) || 1;
  return (
    <span className="sbar" role="img" aria-label={label}>
      {parts.map((p) => (p.n ? <i key={p.cls} className={p.cls} style={{ width: `${(100 * p.n) / total}%` }} title={p.title} /> : null))}
    </span>
  );
}

export default function Overview() {
  const snaps = useSnapshots();
  const domains = useApi<DomainList>("/v1/domains");
  const systems = useApi<SystemList>("/v1/systems");
  // the API filters one severity at a time: read them all, split here
  const findings = useApi<FindingList>("/v1/findings");
  const flows = useApi<FlowList>("/v1/flows");
  const latest = snaps.data?.items.find((s) => s.status === "completed");
  const attention = useMemo(() => (findings.data?.items ?? []).filter((x) => x.severity !== "info").sort((a, b) => SEV.indexOf(a.severity) - SEV.indexOf(b.severity)), [findings.data]);
  return (
    <div className="dash">
      <section className="dark hero dash__full" aria-labelledby="hero-title">
        <div className="hero__top">
          <div>
            <h1 id="hero-title">
              The IQVO fleet, <em>as designed</em>
            </h1>
            <p className="hero__meta">
              <span>Modelled in EventCatalog's terms — domains, systems, services, messages, channels, flows — with provenance, findings and impact on top.</span>
            </p>
            {latest && (
              <p className="hero__meta">
                <span>
                  Snapshot <span className="mono">{latest.id}</span> · {relativeTime(latest.completedAt)}
                </span>
                <span>
                  ecosystem@<span className="mono">{shortSha(latest.sources.find((s) => s.kind === "ecosystem")?.commit)}</span>
                </span>
                <span>{latest.sources.filter((s) => s.kind === "system-bundle").length} system bundles</span>
              </p>
            )}
          </div>
          <div className="hero__actions">
            <SLink className="btn btn--mint" to="/graph">
              Open the architecture graph
            </SLink>
            <span className="hero__hint">
              <kbd>/</kbd> search · <kbd>?</kbd> shortcuts
            </span>
          </div>
        </div>
        {latest?.stats ? (
          <div className="stats">
            <Stat n={latest.stats.domains} label="Domains" to="/domains" />
            <Stat n={latest.stats.systems} label="Systems" to="/systems" />
            <Stat n={latest.stats.services} label="Services" to="/services" />
            {(latest.stats as { containers?: number }).containers !== undefined && <Stat n={(latest.stats as { containers?: number }).containers!} label="Containers" to="/containers" />}
            <Stat n={latest.stats.messages} label="Messages" to="/events" />
            <Stat n={latest.stats.channels} label="Channels" to="/channels" />
            <Stat n={latest.stats.flows} label="Flows" to="/flows" />
            <Stat n={latest.stats.entities} label="Entities" to="/entities" />
            <Stat n={latest.stats.findings} label="Findings" to="/findings" attn={attention.length > 0} />
          </div>
        ) : (
          !snaps.error && !snaps.data && <div className="stats stats--sk" aria-hidden="true" />
        )}
      </section>

      <Async state={domains} skeleton="cards">
        {(d) => (
          <section className="dash__wide" aria-labelledby="dom-title">
            <h2 className="section-title" id="dom-title">
              Domains <span className="count">{d.items.length}</span>
              <SLink className="section-title__link" to="/domains">
                All domains
              </SLink>
            </h2>
            <div className="dgrid">
              {d.items.map((x) => {
                const cq = x.counts.commands + x.counts.queries;
                return (
                  <SLink key={x.id} to={`/domains/${encodeURIComponent(x.id)}`} className={`card dcard ${tintClass(x.id)}`}>
                    <span className="dcard__name">{x.name}</span>
                    <span className="dcard__counts">
                      <span>
                        <b>{x.counts.systems}</b> systems
                      </span>
                      <span>
                        <b>{x.counts.services}</b> services
                      </span>
                      <span>
                        <b>{x.counts.events}</b> events
                      </span>
                      <span>
                        <b>{cq}</b> commands &amp; queries
                      </span>
                    </span>
                    <Bar
                      label={`${x.counts.events} events, ${x.counts.commands} commands, ${x.counts.queries} queries`}
                      parts={[
                        { n: x.counts.events, cls: "sbar__event", title: `${x.counts.events} events` },
                        { n: x.counts.commands, cls: "sbar__command", title: `${x.counts.commands} commands` },
                        { n: x.counts.queries, cls: "sbar__query", title: `${x.counts.queries} queries` },
                      ]}
                    />
                  </SLink>
                );
              })}
            </div>
          </section>
        )}
      </Async>

      <Panel id="snap-title" title="Latest import" span="dash__side" link={{ to: "/snapshots", label: "All snapshots" }}>
        {latest ? (
          <dl className="kv kv--dash">
            <dt>Snapshot</dt>
            <dd className="mono">{latest.id}</dd>
            <dt>Completed</dt>
            <dd>
              {relativeTime(latest.completedAt)} <span className="muted">· {dateTime(latest.completedAt)}</span>
            </dd>
            <dt>Ecosystem</dt>
            <dd className="mono">{shortSha(latest.sources.find((s) => s.kind === "ecosystem")?.commit)}</dd>
            <dt>Sources</dt>
            <dd>
              {latest.sources.filter((s) => s.kind === "system-bundle" || s.kind === "pushed-bundle").length} bundles · {latest.sources.filter((s) => s.kind === "pinned-contracts").length} pin files
            </dd>
            {latest.stats && (
              <>
                <dt>Relationships</dt>
                <dd className="num">{latest.stats.relationships.toLocaleString("en")}</dd>
                <dt>Owners</dt>
                <dd className="num">{latest.stats.owners}</dd>
              </>
            )}
          </dl>
        ) : (
          <p className="muted">No completed import yet.</p>
        )}
        <RequestImportButton variant="ghost" />
      </Panel>

      <Panel id="dep-title" title="Most depended-on systems" span="dash__third" link={{ to: "/systems", label: "All systems" }}>
        <Async state={systems} rows={8}>
          {(s) => {
            const top = [...s.items].sort((a, b) => b.dependedOnBy.length - a.dependedOnBy.length).slice(0, 10);
            const max = Math.max(1, top[0]?.dependedOnBy.length ?? 1);
            return (
              <ol className="rows">
                {top.map((x) => (
                  <li key={x.id} className="row">
                    <span className="row__main">
                      <RefLink r={{ type: "system", id: x.id, name: x.name }} className="row__title" />
                      <span className="row__sub">
                        <DomainChip r={x.domain} link={false} />
                      </span>
                    </span>
                    <progress className="meter meter--sm" max={max} value={x.dependedOnBy.length} aria-label={`${x.dependedOnBy.length} dependents`} />
                    <span className="num">{x.dependedOnBy.length}</span>
                  </li>
                ))}
              </ol>
            );
          }}
        </Async>
      </Panel>

      <Panel id="fnd-title" title="Findings that need attention" span="dash__third" link={{ to: "/findings", label: "All findings" }}>
        <Async state={findings} rows={6}>
          {(f) => {
            const bySev = SEV.map((s) => ({ s, n: f.items.filter((x) => x.severity === s).length }));
            const codes = new Map<string, number>();
            for (const x of f.items) codes.set(x.code, (codes.get(x.code) ?? 0) + 1);
            const top = [...codes.entries()].sort((a, b) => b[1] - a[1]).slice(0, 5);
            const max = Math.max(1, top[0]?.[1] ?? 1);
            return (
              <>
                <p className="sevrow">
                  {bySev.map(({ s, n }) => (
                    <SLink key={s} to={`/findings?severity=${s}`} className="sevrow__item">
                      <SevBadge s={s} /> <b className="num">{n}</b>
                    </SLink>
                  ))}
                </p>
                <ul className="rows rows--tight">
                  {top.map(([code, n]) => (
                    <li key={code} className="row">
                      <SLink to={`/findings?code=${encodeURIComponent(code)}`} className="row__main mono row__code">
                        {code}
                      </SLink>
                      <progress className="meter meter--sm" max={max} value={n} aria-label={`${n} findings`} />
                      <span className="num">{n}</span>
                    </li>
                  ))}
                </ul>
                {attention.length ? (
                  <ul className="rows">
                    {attention.slice(0, 4).map((x) => (
                      <li key={x.id} className="drow">
                        <span className="chips">
                          <SevBadge s={x.severity} />
                          <span className="mono">{x.code}</span>
                          <RefLink r={x.subject} />
                        </span>
                        <p className="clamp">{x.message}</p>
                      </li>
                    ))}
                  </ul>
                ) : (
                  <p className="muted">No warning or error findings in this snapshot.</p>
                )}
              </>
            );
          }}
        </Async>
      </Panel>

      <Panel id="cov-title" title="Standard coverage" span="dash__third" link={{ to: "/systems", label: "Systems" }}>
        <Async state={systems} rows={6}>
          {(s) => {
            const internal = s.items.filter((x) => x.scope === "internal");
            const bundles = internal.filter((x) => x.standard.level === "bundle").length;
            const kinds = new Map<string, number>();
            for (const x of s.items) kinds.set(x.kind ? (SYSTEM_KIND_LABEL[x.kind] ?? x.kind) : "Unclassified", (kinds.get(x.kind ? (SYSTEM_KIND_LABEL[x.kind] ?? x.kind) : "Unclassified") ?? 0) + 1);
            const pct = internal.length ? Math.round((100 * bundles) / internal.length) : 0;
            return (
              <div className="coverage">
                <p className="coverage__big">
                  <b>{pct}%</b>
                  <span className="muted">
                    of internal systems publish a System Assets bundle ({bundles} of {internal.length})
                  </span>
                </p>
                <progress className="meter" max={Math.max(1, internal.length)} value={bundles} aria-label={`${bundles} of ${internal.length} internal systems have a bundle`} />
                <dl className="kv kv--dash">
                  <dt>Internal / external</dt>
                  <dd className="num">
                    {internal.length} / {s.items.length - internal.length}
                  </dd>
                  {[...kinds.entries()]
                    .sort((a, b) => b[1] - a[1])
                    .map(([k, n]) => (
                      <div key={k} className="contents-row">
                        <dt>{k}</dt>
                        <dd className="num">{n}</dd>
                      </div>
                    ))}
                </dl>
              </div>
            );
          }}
        </Async>
      </Panel>

      <Panel id="mix-title" title="Message mix by domain" span="dash__half" note="Events are asynchronous facts; commands and queries are synchronous REST operations classified by HTTP method.">
        <Async state={domains} rows={6}>
          {(d) => {
            const max = Math.max(1, ...d.items.map((x) => x.counts.events + x.counts.commands + x.counts.queries));
            return (
              <ul className="mix">
                {d.items.map((x) => {
                  const total = x.counts.events + x.counts.commands + x.counts.queries;
                  return (
                    <li key={x.id} className="mix__row">
                      <SLink to={`/domains/${encodeURIComponent(x.id)}`} className="mix__name">
                        {x.name}
                      </SLink>
                      <span className="mix__bar" style={{ width: `${Math.max(2, (100 * total) / max)}%` }}>
                        <Bar
                          label={`${x.name}: ${x.counts.events} events, ${x.counts.commands} commands, ${x.counts.queries} queries`}
                          parts={[
                            { n: x.counts.events, cls: "sbar__event", title: `${x.counts.events} events` },
                            { n: x.counts.commands, cls: "sbar__command", title: `${x.counts.commands} commands` },
                            { n: x.counts.queries, cls: "sbar__query", title: `${x.counts.queries} queries` },
                          ]}
                        />
                      </span>
                      <span className="num">{total.toLocaleString("en")}</span>
                    </li>
                  );
                })}
                <li className="mix__legend" aria-hidden="true">
                  <span className="sbar__key sbar__event" /> events <span className="sbar__key sbar__command" /> commands <span className="sbar__key sbar__query" /> queries
                </li>
              </ul>
            );
          }}
        </Async>
      </Panel>

      <Panel id="flows-title" title="Longest flows" span="dash__half" link={{ to: "/flows", label: "All flows" }}>
        <Async state={flows} rows={6}>
          {(f) => {
            const top = [...f.items].sort((a, b) => b.steps.length - a.steps.length).slice(0, 8);
            if (!top.length) return <Empty title="No flows">No business process in this snapshot.</Empty>;
            const max = Math.max(1, top[0].steps.length);
            return (
              <ol className="rows">
                {top.map((x) => (
                  <li key={x.id} className="row">
                    <span className="row__main">
                      <RefLink r={{ type: "flow", id: x.id, name: x.name }} className="row__title" />
                      <span className="row__sub">
                        {x.systems.length} systems · {x.domains.map((dd) => dd.name).join(", ")}
                      </span>
                    </span>
                    <progress className="meter meter--sm" max={max} value={x.steps.length} aria-label={`${x.steps.length} steps`} />
                    <span className="num">{x.steps.length}</span>
                  </li>
                ))}
              </ol>
            );
          }}
        </Async>
      </Panel>
    </div>
  );
}
