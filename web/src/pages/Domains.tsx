import { useParams } from "react-router-dom";
import { useApi } from "../api/hooks";
import type { Domain, DomainList, SystemList } from "../api/types";
import { ResourcePage } from "../components/ResourcePage";
import { Async, DomainChip, PageHeader, RefChips, RefLink, SLink } from "../components/ui";
import { SYSTEM_KIND_LABEL } from "../lib/format";
import { tintClass } from "../lib/theme";
import { AskButton } from "../components/AskButton";

const COUNTS: [keyof Domain["counts"], string, string][] = [
  ["systems", "systems", "/systems"],
  ["services", "services", "/services"],
  ["events", "events", "/events"],
  ["commands", "commands", "/commands"],
  ["queries", "queries", "/queries"],
  ["channels", "channels", "/channels"],
  ["flows", "flows", "/flows"],
  ["findings", "findings", "/findings"],
];

export function DomainsIndex() {
  const d = useApi<DomainList>("/v1/domains");
  return (
    <>
      <PageHeader eyebrow="Catalog" title="Domains" sub="Business boundaries of the fleet (EventCatalog domains), each with the systems that implement it." />
      <Async state={d} skeleton="cards">
        {(list) => (
          <div className="dgrid dgrid--lg">
            {list.items.map((x) => (
              <article key={x.id} className={`card dcard ${tintClass(x.id)}`} aria-labelledby={`d-${x.id}`}>
                <h2 id={`d-${x.id}`} className="dcard__name">
                  <SLink to={`/domains/${encodeURIComponent(x.id)}`}>{x.name}</SLink>
                  <span className="chip chip--mono">v{x.version}</span>
                </h2>
                {x.summary && <p className="dcard__sum">{x.summary}</p>}
                <dl className="dcard__grid">
                  {COUNTS.map(([k, label, base]) => (
                    <div key={k} className={k === "findings" && x.counts.findings ? "attn-text" : undefined}>
                      <dt>{label}</dt>
                      <dd>
                        <SLink to={k === "findings" ? base : `${base}?domain=${encodeURIComponent(x.id)}`}>{x.counts[k].toLocaleString("en")}</SLink>
                      </dd>
                    </div>
                  ))}
                </dl>
                {x.subdomains.length > 0 && (
                  <p className="chips">
                    <span className="muted">Subdomains</span>
                    <RefChips refs={x.subdomains} />
                  </p>
                )}
              </article>
            ))}
          </div>
        )}
      </Async>
    </>
  );
}

export default function DomainPage() {
  const { id = "" } = useParams();
  const d = useApi<Domain>(`/v1/domains/${encodeURIComponent(id)}`);
  const systems = useApi<SystemList>("/v1/systems", { domain: id });
  return (
    <Async state={d} skeleton="page">
      {(x) => (
        <ResourcePage
          type={x.parent ? "subdomain" : "domain"}
          id={x.id}
          name={x.name}
          version={x.version}
          owners={x.owners}
          summary={x.summary}
          description={x.description}
          stats={COUNTS.map(([k, label, base]) => ({ label: label[0].toUpperCase() + label.slice(1), value: x.counts[k], to: k === "findings" ? base : `${base}?domain=${encodeURIComponent(x.id)}`, attn: k === "findings" && x.counts.findings > 0 }))}
          quick={[
            { label: "Parent", value: x.parent ? <DomainChip r={x.parent} /> : undefined },
            { label: "Subdomains", value: x.subdomains.length ? <RefChips refs={x.subdomains} /> : undefined },
          ]}
        >
          <section className="section" aria-labelledby="sys-title">
            <h2 className="section-title" id="sys-title">
              Systems <span className="count">{x.counts.systems}</span>
            </h2>
            <Async state={systems}>
              {(s) => (
                <ul className="cardlist">
                  {s.items.map((y) => (
                    <li key={y.id} className="card cardlist__item">
                      <span className="row__head">
                        <RefLink r={{ type: "system", id: y.id, name: y.name }} className="row__title" />
                        <AskButton r={{ type: "system", id: y.id, name: y.name }} className="askbtn--row" />
                      </span>
                      <span className="chips">
                        {y.kind && <span className="chip">{SYSTEM_KIND_LABEL[y.kind] ?? y.kind}</span>}
                        {y.classification && <span className="chip">{y.classification}</span>}
                        <span className="muted">{y.services.length} services</span>
                      </span>
                      {y.summary && <p className="clamp muted">{y.summary}</p>}
                    </li>
                  ))}
                </ul>
              )}
            </Async>
          </section>
        </ResourcePage>
      )}
    </Async>
  );
}
