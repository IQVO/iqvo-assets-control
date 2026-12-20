import { useMemo, useState } from "react";
import { useParams, useSearchParams } from "react-router-dom";
import type { ContainerList } from "../api/containers";
import { useDecisions } from "../api/decisions";
import { useApi } from "../api/hooks";
import { containerMix, ContainerGrid } from "../components/C4";
import type { ContextMap as CMap, DomainList, FlowList, MessageList, System, SystemList } from "../api/types";
import { ContextMap, RelationshipList } from "../components/ContextMap";
import { DecisionsSection } from "../components/DecisionBits";
import { ResourcePage } from "../components/ResourcePage";
import { consumedCount, consumedEvents, SystemEvents } from "../components/SystemEvents";
import { SpecTabs } from "../components/spec/SpecTabs";
import { Async, DomainChip, Empty, Num, PageHeader, Pager, RefChips, RefLink, SLink, SortTh, usePaged, type SortState } from "../components/ui";
import { systemDecisionsHref } from "../lib/decisions";
import { repoUrl, SYSTEM_KIND_LABEL } from "../lib/format";
import { AskButton } from "../components/AskButton";

type Key = "name" | "domain" | "services" | "dependsOn" | "dependedOnBy" | "findings";

export function useUrlFilter(keys: string[]) {
  const [sp, setSp] = useSearchParams();
  const get = (k: string) => sp.get(k) ?? "";
  const set = (k: string, v: string) => {
    const next = new URLSearchParams(sp);
    if (v) next.set(k, v);
    else next.delete(k);
    setSp(next, { replace: true });
  };
  return { get, set, active: keys.some((k) => sp.get(k)) };
}

export function DomainSelect({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const d = useApi<DomainList>("/v1/domains");
  return (
    <label className="field">
      <span>Domain</span>
      <select className="select" value={value} onChange={(e) => onChange(e.target.value)}>
        <option value="">All domains</option>
        {(d.data?.items ?? []).map((x) => (
          <option key={x.id} value={x.id}>
            {x.name}
          </option>
        ))}
      </select>
    </label>
  );
}

export function SystemsIndex() {
  const f = useUrlFilter(["q", "domain", "scope"]);
  const s = useApi<SystemList>("/v1/systems", { domain: f.get("domain"), scope: f.get("scope") });
  const [sort, setSort] = useState<SortState<Key>>({ key: "name", dir: 1 });
  const q = f.get("q").toLowerCase();
  const rows = useMemo(() => {
    const val = (x: System): string | number => (sort.key === "name" ? x.name.toLowerCase() : sort.key === "domain" ? x.domain.name : sort.key === "services" ? x.services.length : sort.key === "dependsOn" ? x.dependsOn.length : sort.key === "dependedOnBy" ? x.dependedOnBy.length : x.counts.findings);
    return (s.data?.items ?? [])
      .filter((x) => !q || x.id.includes(q) || x.name.toLowerCase().includes(q) || x.summary?.toLowerCase().includes(q))
      .sort((a, b) => (val(a) < val(b) ? -sort.dir : val(a) > val(b) ? sort.dir : 0));
  }, [s.data, q, sort]);
  const { rows: page, pager } = usePaged(rows, 50);
  return (
    <>
      <PageHeader eyebrow="Catalog" title="Systems" sub="One per application, repository or bounded context; external systems an interaction names. Each contains services, entities and flows." />
      <div className="filters">
        <label className="field field--grow">
          <span>Filter</span>
          <input className="input" value={f.get("q")} placeholder="Name, id or summary" onChange={(e) => f.set("q", e.target.value)} />
        </label>
        <DomainSelect value={f.get("domain")} onChange={(v) => f.set("domain", v)} />
        <label className="field">
          <span>Scope</span>
          <select className="select" value={f.get("scope")} onChange={(e) => f.set("scope", e.target.value)}>
            <option value="">Internal and external</option>
            <option value="internal">Internal</option>
            <option value="external">External</option>
          </select>
        </label>
        <span className="filters__meta">{s.data ? `${rows.length} of ${s.data.items.length}` : ""}</span>
      </div>
      <Async state={s} skeleton="table">
        {() => (
          <>
            <div className="card card--flush">
              <div className="tbl-wrap">
                <table className="tbl">
                  <caption className="sr">Systems</caption>
                  <thead>
                    <tr>
                      <SortTh k="name" sort={sort} onSort={setSort}>
                        System
                      </SortTh>
                      <SortTh k="domain" sort={sort} onSort={setSort} className="hide-sm">
                        Domain
                      </SortTh>
                      <th className="hide-md">Kind</th>
                      <th className="hide-md">Standard</th>
                      <SortTh k="services" sort={sort} onSort={setSort} className="num">
                        Services
                      </SortTh>
                      <SortTh k="dependsOn" sort={sort} onSort={setSort} className="num hide-sm">
                        Depends on
                      </SortTh>
                      <SortTh k="dependedOnBy" sort={sort} onSort={setSort} className="num hide-sm">
                        Depended on by
                      </SortTh>
                      <SortTh k="findings" sort={sort} onSort={setSort} className="num">
                        Findings
                      </SortTh>
                    </tr>
                  </thead>
                  <tbody>
                    {page.map((x) => (
                      <tr key={x.id}>
                        <td>
                          <RefLink r={{ type: "system", id: x.id, name: x.name }} />
                          <AskButton r={{ type: "system", id: x.id, name: x.name }} className="askbtn--row" />
                          {x.scope === "external" && <span className="chip chip--ext">external</span>}
                          {x.summary && <span className="sub clamp">{x.summary}</span>}
                        </td>
                        <td className="hide-sm">
                          <DomainChip r={x.domain} />
                        </td>
                        <td className="hide-md">
                          {x.kind ? SYSTEM_KIND_LABEL[x.kind] : "—"}
                          {x.classification && <span className="sub">{x.classification}</span>}
                        </td>
                        <td className="hide-md">{x.standard.level === "bundle" ? <span className="chip chip--bundle">bundle {x.standard.bundleVersion}</span> : <span className="muted">catalog</span>}</td>
                        <td className="num">
                          <Num n={x.services.length} />
                        </td>
                        <td className="num hide-sm">
                          <Num n={x.dependsOn.length} />
                        </td>
                        <td className="num hide-sm">
                          <Num n={x.dependedOnBy.length} />
                        </td>
                        <td className={`num${x.counts.findings ? " attn-text" : ""}`}>
                          <Num n={x.counts.findings} />
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
            {!rows.length && <Empty title="No system matches the filters">Clear the filter, the domain or the scope to see more.</Empty>}
            <Pager label="Systems" {...pager} />
          </>
        )}
      </Async>
    </>
  );
}

function SystemFlows({ id }: { id: string }) {
  const flows = useApi<FlowList>("/v1/flows");
  return (
    <Async state={flows} rows={2}>
      {(f) => {
        const mine = f.items.filter((x) => x.systems.some((s) => s.id === id));
        return mine.length ? <RefChips refs={mine.map((x) => ({ type: "flow", id: x.id, name: x.name }))} max={30} /> : <p className="muted">No flow involves this system.</p>;
      }}
    </Async>
  );
}

export default function SystemPage() {
  const { id = "" } = useParams();
  const s = useApi<System>(`/v1/systems/${encodeURIComponent(id)}`);
  const cm = useApi<CMap>("/v1/context-map", { system: id });
  // ADR 0009: what the system's services run (an API without containers yet answers 404: none shown)
  const cs = useApi<ContainerList>("/v1/containers", { system: id });
  const containers = cs.data?.items ?? [];
  const published = useApi<MessageList>("/v1/messages", { system: id, kind: "event" });
  const decisions = useDecisions({ system: id });
  return (
    <Async state={s} skeleton="page">
      {(x) => (
        <ResourcePage
          type="system"
          id={x.id}
          name={x.name}
          owners={x.owners}
          summary={x.summary}
          description={x.description}
          kind={x.scope === "external" ? <span className="chip chip--ext">external</span> : undefined}
          nav={<SpecTabs system={x.id} active="overview" />}
          stats={[
            { label: "Services", value: x.services.length },
            { label: "Containers", value: cs.data ? containers.length : cs.error ? "—" : "…" },
            { label: "Depends on", value: x.dependsOn.length },
            { label: "Depended on by", value: x.dependedOnBy.length },
            { label: "Events consumed", value: consumedCount(consumedEvents(x)) },
            { label: "Events published", value: published.data ? published.data.items.length : published.error ? "—" : "…" },
            { label: "Entities", value: x.entities.length },
            { label: "Decisions", value: decisions.data ? decisions.data.items.length : decisions.error ? "—" : "…", to: systemDecisionsHref(x.id) },
            { label: "Findings", value: x.counts.findings, to: `/findings?system=${encodeURIComponent(x.id)}`, attn: x.counts.findings > 0 },
          ]}
          wide={
            <section className="section section--first" aria-labelledby="ctx-title">
              <h2 className="section-title" id="ctx-title">
                System context
                <span className="count">
                  {x.actors.length} actors · {x.dependedOnBy.length} depend on it · depends on {x.dependsOn.length}
                </span>
              </h2>
              <Async state={cm} skeleton="map">
                {(m) => (m.actors.length + m.upstream.length + m.downstream.length ? <ContextMap map={m} /> : <Empty title="No context to draw">No actors and no relationships with other systems in this snapshot.</Empty>)}
              </Async>
            </section>
          }
          quick={[
            { label: "Domain", value: <DomainChip r={x.domain} /> },
            { label: "Subdomain", value: x.subdomain ? <DomainChip r={x.subdomain} /> : undefined },
            { label: "Scope", value: x.scope },
            { label: "Kind", value: x.kind ? SYSTEM_KIND_LABEL[x.kind] : undefined },
            { label: "Classification", value: x.classification },
            { label: "Tier", value: x.tier },
            { label: "Standard", value: x.standard.level === "bundle" ? `System Assets bundle ${x.standard.bundleVersion ?? ""}` : "catalog only" },
            { label: "Repository", value: x.repository ? <a href={repoUrl(x.repository)} target="_blank" rel="noreferrer">{x.repository.replace(/^https:\/\/github\.com\//, "")}</a> : undefined },
            { label: "Containers", value: containers.length ? containerMix(containers) : undefined },
            { label: "Sends / receives", value: `${x.counts.sends} / ${x.counts.receives}` },
            { label: "Findings", value: x.counts.findings ? <SLink to={`/findings?system=${encodeURIComponent(x.id)}`}>{x.counts.findings}</SLink> : "0" },
          ]}
        >
          <SystemEvents system={x} published={published} />
          <section className="section" aria-labelledby="svc-title">
            <h2 className="section-title" id="svc-title">
              Services <span className="count">{x.services.length}</span>
            </h2>
            <RefChips refs={x.services} max={40} empty="No services." />
          </section>
          {x.scope !== "external" && <DecisionsSection system={x.id} />}
          {containers.length > 0 && (
            <section className="section" aria-labelledby="sys-ct-title">
              <h2 className="section-title" id="sys-ct-title">
                Containers <span className="count">{containers.length}</span>
              </h2>
              <ContainerGrid containers={containers} showService={x.services.length > 1} />
            </section>
          )}
          <div className="grid grid--2 section">
            <section className="card" aria-labelledby="up-title">
              <h2 id="up-title" className="section-title">
                Depends on <span className="count">{x.dependsOn.length}</span>
              </h2>
              <RelationshipList items={x.dependsOn} empty="Depends on no other system." side="dependsOn" self={x.name} />
            </section>
            <section className="card" aria-labelledby="down-title">
              <h2 id="down-title" className="section-title">
                Depended on by <span className="count">{x.dependedOnBy.length}</span>
              </h2>
              <RelationshipList items={x.dependedOnBy} empty="No system depends on it." side="dependedOnBy" self={x.name} />
            </section>
          </div>
          <section className="section" aria-labelledby="ent-title">
            <h2 className="section-title" id="ent-title">
              Entities <span className="count">{x.entities.length}</span>
            </h2>
            <RefChips refs={x.entities} max={40} empty="No entities." />
          </section>
          {x.actors.length > 0 && (
            <section className="section" aria-labelledby="act-title">
              <h2 className="section-title" id="act-title">
                Actors <span className="count">{x.actors.length}</span>
              </h2>
              <span className="chips">
                {x.actors.map((a) => (
                  <span key={a.id} className="chip">
                    <span className={`dot dot--actor`} aria-hidden="true" />
                    {a.name} <span className="muted">{a.kind}</span>
                  </span>
                ))}
              </span>
            </section>
          )}
          <section className="section" aria-labelledby="flow-title">
            <h2 className="section-title" id="flow-title">
              Flows
            </h2>
            <SystemFlows id={x.id} />
          </section>
        </ResourcePage>
      )}
    </Async>
  );
}
