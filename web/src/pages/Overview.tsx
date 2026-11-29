import { useApi, useSnapshotId } from "../api/hooks";
import type { ApplicationSummary, Domain, Finding, List, Snapshot } from "../api/types";
import { useSnapshots } from "../components/Shell";
import { appPath, Async, DomainChip, domainPath, EmptyLandscape, ErrorState, Loading, RequestImportButton, SevBadge, SLink, StatusTag } from "../components/ui";
import { ageHours, dateTime, plural, relativeTime, shortSha } from "../lib/format";

function Hero({ snap }: { snap: Snapshot }) {
  const s = snap.stats;
  const eco = snap.sources.find((x) => x.kind === "ecosystem");
  const pins = snap.sources.filter((x) => x.kind === "pinned-contracts").length;
  const bundles = snap.sources.filter((x) => x.kind === "system-bundle" || x.kind === "pushed-bundle").length;
  const stale = ageHours(snap.completedAt) > 24;
  const stats: [string, number | undefined, string][] = [
    ["Domains", s?.domains, "/domains"],
    ["Applications", s?.applications, "/applications"],
    ["Assets", s?.assets, "/applications"],
    ["Operations", s?.operations, "/applications"],
    ["Event types", s?.eventTypes, "/events"],
    ["Relations", s?.relations, "/graph"],
    ["Findings", s?.findings, "/findings"],
  ];
  return (
    <section className="dark hero" aria-labelledby="hero-title">
      <div className="hero__top">
        <div>
          <h1 id="hero-title">
            The IQVO fleet, <em>as designed</em>
          </h1>
          <p className="hero__meta">
            <span>
              Snapshot <span className="mono">{snap.id}</span>
            </span>
            <span>
              completed <time dateTime={snap.completedAt}>{relativeTime(snap.completedAt)}</time>
              {stale && <span className="attn-text"> · older than a day</span>}
            </span>
            {eco && (
              <span>
                ecosystem <span className="mono">@{shortSha(eco.commit)}</span>
              </span>
            )}
            <span>
              {plural(pins, "pinned-contracts repo")} · {plural(bundles, "system bundle")}
            </span>
          </p>
        </div>
        <RequestImportButton variant="mint" />
      </div>
      <div className="stats">
        {stats.map(([label, n, to]) => (
          <SLink key={label} to={to} className="stat">
            <span className="stat__n">{n?.toLocaleString("en") ?? "—"}</span>
            <span className="stat__l">{label}</span>
          </SLink>
        ))}
      </div>
    </section>
  );
}

function Coverage({ apps }: { apps: ApplicationSummary[] }) {
  const bundled = apps.filter((a) => a.standard.level === "bundle");
  const pct = apps.length ? Math.round((bundled.length / apps.length) * 100) : 0;
  return (
    <section className="card" aria-labelledby="cov-title">
      <div className="card__head">
        <h2 id="cov-title">Standard coverage</h2>
        <SLink to="/findings?code=MISSING_BUNDLE">Missing bundles</SLink>
      </div>
      <div className="coverage">
        <div className="coverage__big">
          <b>{pct}%</b>
          <span className="muted">
            {bundled.length} of {apps.length} applications publish a <code>system/&lt;version&gt;/</code> bundle
          </span>
        </div>
        <progress className="meter" max={apps.length || 1} value={bundled.length} aria-label="Applications with a system bundle" />
        <div className="chips">
          {bundled.map((a) => (
            <SLink key={a.id} className="chip chip--bundle chip--mono" to={appPath(a.id)}>
              {a.id} {a.standard.bundleVersion}
            </SLink>
          ))}
        </div>
        <p className="card__note">The rest are described by the ecosystem catalog only; their relations are derived or pinned, never declared with business facets.</p>
      </div>
    </section>
  );
}

function MostDepended({ apps }: { apps: ApplicationSummary[] }) {
  const top = [...apps].sort((a, b) => b.counts.inbound - a.counts.inbound || a.id.localeCompare(b.id)).slice(0, 8);
  const max = Math.max(1, ...top.map((a) => a.counts.inbound));
  return (
    <section className="card" aria-labelledby="dep-title">
      <div className="card__head">
        <h2 id="dep-title">Most depended-on</h2>
        <SLink to="/graph?rank=1">Ranked graph</SLink>
      </div>
      <ol className="rows">
        {top.map((a, i) => (
          <li key={a.id} className="row">
            <span className="num muted">{i + 1}</span>
            <span className="row__main">
              <SLink className="row__title" to={appPath(a.id)}>
                {a.name}
              </SLink>
              <span className="row__sub">
                {a.counts.inbound} inbound · {a.counts.publishes} event types published
              </span>
            </span>
            <progress className="meter bar" max={max} value={a.counts.inbound} aria-label={`${a.counts.inbound} inbound relations`} />
          </li>
        ))}
      </ol>
    </section>
  );
}

function TopFindings() {
  const f = useApi<List<Finding>>("/v1/findings");
  return (
    <section className="card" aria-labelledby="find-title">
      <div className="card__head">
        <h2 id="find-title">Top findings</h2>
        <SLink to="/findings">All findings</SLink>
      </div>
      <Async state={f} rows={3}>
        {(d) => {
          const counts = { error: 0, warning: 0, info: 0 };
          d.items.forEach((x) => (counts[x.severity] += 1));
          const groups = new Map<string, { code: string; severity: Finding["severity"]; n: number; sample: Finding }>();
          for (const x of d.items) {
            const g = groups.get(x.code);
            if (g) g.n += 1;
            else groups.set(x.code, { code: x.code, severity: x.severity, n: 1, sample: x });
          }
          const order = { error: 0, warning: 1, info: 2 } as const;
          const top = [...groups.values()].sort((a, b) => order[a.severity] - order[b.severity] || b.n - a.n).slice(0, 6);
          return (
            <>
              <p className="chips">
                <SevBadge s="error" /> <span className="num">{counts.error}</span>
                <SevBadge s="warning" /> <span className="num">{counts.warning}</span>
                <SevBadge s="info" /> <span className="num">{counts.info}</span>
              </p>
              {counts.error + counts.warning === 0 && <p className="card__note section">Nothing needs attention: no drift warning or error in this snapshot.</p>}
              <ul className="rows section">
                {top.map((g) => (
                  <li key={g.code} className="row">
                    <SevBadge s={g.severity} />
                    <span className="row__main">
                      <SLink className="row__title mono" to={`/findings?code=${encodeURIComponent(g.code)}`}>
                        {g.code}
                      </SLink>{" "}
                      <span className="muted num">× {g.n}</span>
                      <span className="row__sub">e.g. {g.sample.message}</span>
                    </span>
                  </li>
                ))}
              </ul>
            </>
          );
        }}
      </Async>
    </section>
  );
}

function Domains() {
  const d = useApi<List<Domain>>("/v1/domains");
  return (
    <section className="card" aria-labelledby="dom-title">
      <div className="card__head">
        <h2 id="dom-title">Domains</h2>
        <SLink to="/graph?g=domain">Domain graph</SLink>
      </div>
      <Async state={d} rows={4}>
        {(data) => (
          <ul className="rows">
            {data.items.map((x) => (
              <li key={x.id} className="drow">
                <DomainChip id={x.id} name={x.name} />
                <span className="num nowrap muted">
                  {x.applicationCount} apps · {x.eventTypeCount} event types
                </span>
                <p>{x.summary}</p>
              </li>
            ))}
          </ul>
        )}
      </Async>
    </section>
  );
}

function RecentSnapshots({ items }: { items: Snapshot[] }) {
  return (
    <section className="card" aria-labelledby="snap-title">
      <div className="card__head">
        <h2 id="snap-title">Snapshot freshness</h2>
        <SLink to="/snapshots">History &amp; diff</SLink>
      </div>
      <ul className="rows">
        {items.slice(0, 5).map((s) => (
          <li key={s.id} className="row">
            <StatusTag s={s.status} />
            <span className="row__main">
              <span className="row__title mono">{s.id}</span>
              <span className="row__sub">{s.status === "failed" ? s.failureReason : s.completedAt ? `completed ${dateTime(s.completedAt)}` : `requested ${relativeTime(s.requestedAt)}`}</span>
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}

export default function Overview() {
  const snaps = useSnapshots();
  const latestId = snaps.data?.items.find((s) => s.status === "completed")?.id;
  const apps = useApi<List<ApplicationSummary>>(latestId ? "/v1/applications" : null);
  const snapState = useApi<Snapshot>(latestId ? `/v1/snapshots/${encodeURIComponent(latestId)}` : null, {}, { snapshot: false });
  // ?snapshot= wins over latest for the hero
  const selected = useSnapshotId();
  const sel = useApi<Snapshot>(selected ? `/v1/snapshots/${encodeURIComponent(selected)}` : null, {}, { snapshot: false });

  if (snaps.error) return <ErrorState error={snaps.error} onRetry={snaps.reload} />;
  if (!snaps.data) return <Loading rows={6} />;
  if (!latestId) {
    return (
      <>
        <EmptyLandscape />
        {snaps.data.items.length > 0 && (
          <div className="section">
            <RecentSnapshots items={snaps.data.items} />
          </div>
        )}
      </>
    );
  }
  const snap = (selected ? sel.data : snapState.data) ?? undefined;
  return (
    <>
      {snap ? <Hero snap={snap} /> : <Loading rows={3} />}
      <div className="grid grid--main">
        <div className="grid">
          {apps.error ? <ErrorState error={apps.error} onRetry={apps.reload} /> : apps.data ? <MostDepended apps={apps.data.items} /> : <Loading />}
          <TopFindings />
        </div>
        <div className="grid">
          {apps.data && <Coverage apps={apps.data.items} />}
          <Domains />
          <RecentSnapshots items={snaps.data.items} />
        </div>
      </div>
      <p className="section muted">
        Every fact here comes from versioned files in git — the ecosystem catalog, system bundles and pinned contracts — never from the running cluster. Open <SLink to={domainPath("wes")}>a domain</SLink> or the <SLink to="/graph">graph</SLink> to explore.
      </p>
    </>
  );
}
