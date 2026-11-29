import { useApi } from "../api/hooks";
import type { DomainList, FindingList, SystemList } from "../api/types";
import { useSnapshots } from "../components/Shell";
import { Async, DomainChip, RefLink, SevBadge, SLink, Stat } from "../components/ui";
import { relativeTime, shortSha } from "../lib/format";
import { tintClass } from "../lib/theme";

export default function Overview() {
  const snaps = useSnapshots();
  const domains = useApi<DomainList>("/v1/domains");
  const systems = useApi<SystemList>("/v1/systems");
  const findings = useApi<FindingList>("/v1/findings", { severity: "error,warning" });
  const latest = snaps.data?.items.find((s) => s.status === "completed");
  return (
    <>
      <section className="dark hero" aria-labelledby="hero-title">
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
          <SLink className="btn btn--mint" to="/graph">
            Open the architecture graph
          </SLink>
        </div>
        {latest?.stats && (
          <div className="stats">
            <Stat n={latest.stats.domains} label="Domains" to="/domains" />
            <Stat n={latest.stats.systems} label="Systems" to="/systems" />
            <Stat n={latest.stats.services} label="Services" to="/services" />
            <Stat n={latest.stats.messages} label="Messages" to="/events" />
            <Stat n={latest.stats.channels} label="Channels" to="/channels" />
            <Stat n={latest.stats.flows} label="Flows" to="/flows" />
            <Stat n={latest.stats.entities} label="Entities" to="/entities" />
            <Stat n={latest.stats.findings} label="Findings" to="/findings" attn={latest.stats.findings > 0} />
          </div>
        )}
      </section>
      <Async state={domains}>
        {(d) => (
          <section className="section" aria-labelledby="dom-title">
            <h2 className="section-title" id="dom-title">
              Domains <span className="count">{d.items.length}</span>
            </h2>
            <div className="grid grid--3">
              {d.items.map((x) => (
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
                      <b>{x.counts.commands + x.counts.queries}</b> commands &amp; queries
                    </span>
                  </span>
                </SLink>
              ))}
            </div>
          </section>
        )}
      </Async>
      <div className="grid grid--2 section">
        <section className="card" aria-labelledby="dep-title">
          <div className="card__head">
            <h2 id="dep-title">Most depended-on systems</h2>
            <SLink to="/systems">All systems</SLink>
          </div>
          <Async state={systems}>
            {(s) => {
              const top = [...s.items].sort((a, b) => b.dependedOnBy.length - a.dependedOnBy.length).slice(0, 8);
              const max = Math.max(1, top[0]?.dependedOnBy.length ?? 1);
              const bundles = s.items.filter((x) => x.standard.level === "bundle").length;
              return (
                <>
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
                  <p className="card__note">
                    Standard coverage: <b>{bundles}</b> of {s.items.length} systems publish a System Assets bundle; the rest are described by the catalog only.
                  </p>
                </>
              );
            }}
          </Async>
        </section>
        <section className="card" aria-labelledby="fnd-title">
          <div className="card__head">
            <h2 id="fnd-title">Findings that need attention</h2>
            <SLink to="/findings">All findings</SLink>
          </div>
          <Async state={findings}>
            {(f) =>
              f.items.length ? (
                <ul className="rows">
                  {f.items.slice(0, 8).map((x) => (
                    <li key={x.id} className="drow">
                      <span className="chips">
                        <SevBadge s={x.severity} />
                        <span className="mono">{x.code}</span>
                        <RefLink r={x.subject} />
                      </span>
                      <p>{x.message}</p>
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="muted">No warning or error findings in this snapshot.</p>
              )
            }
          </Async>
        </section>
      </div>
    </>
  );
}
