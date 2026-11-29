import { useMemo } from "react";
import { useParams } from "react-router-dom";
import { useApi } from "../api/hooks";
import type { MessagePointer, Service, ServiceKind, ServiceList } from "../api/types";
import { ResourcePage } from "../components/ResourcePage";
import { SpecLink } from "../components/spec/SpecTabs";
import { Async, DomainChip, Num, PageHeader, Pager, ProvChips, RefLink, TypeBadge, usePaged } from "../components/ui";
import { SERVICE_KIND_LABEL } from "../lib/format";
import { DomainSelect, useUrlFilter } from "./Systems";

const KINDS: ServiceKind[] = ["api", "events", "mcp", "a2a", "web", "worker"];

export function ServicesIndex() {
  const f = useUrlFilter(["q", "domain", "kind", "system"]);
  const s = useApi<ServiceList>("/v1/services", { domain: f.get("domain"), kind: f.get("kind"), system: f.get("system") });
  const q = f.get("q").toLowerCase();
  const rows = useMemo(() => (s.data?.items ?? []).filter((x) => !q || x.id.includes(q) || x.name.toLowerCase().includes(q) || x.system.id.includes(q)), [s.data, q]);
  const { rows: page, pager } = usePaged(rows, 50);
  return (
    <>
      <PageHeader eyebrow="Catalog" title="Services" sub="Deployable or implementation components inside a system: its REST API, its event side, its MCP server or A2A agent. The catalog's ids, so links into EventCatalog work." />
      <div className="filters">
        <label className="field field--grow">
          <span>Filter</span>
          <input className="input" value={f.get("q")} placeholder="Name, id or system" onChange={(e) => f.set("q", e.target.value)} />
        </label>
        <DomainSelect value={f.get("domain")} onChange={(v) => f.set("domain", v)} />
        <label className="field">
          <span>Kind</span>
          <select className="select" value={f.get("kind")} onChange={(e) => f.set("kind", e.target.value)}>
            <option value="">All kinds</option>
            {KINDS.map((k) => (
              <option key={k} value={k}>
                {SERVICE_KIND_LABEL[k]}
              </option>
            ))}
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
                  <caption className="sr">Services</caption>
                  <thead>
                    <tr>
                      <th>Service</th>
                      <th>Kind</th>
                      <th className="hide-sm">System</th>
                      <th className="hide-md">Domain</th>
                      <th className="hide-md">Exposure</th>
                      <th className="num">Sends</th>
                      <th className="num">Receives</th>
                    </tr>
                  </thead>
                  <tbody>
                    {page.map((x) => (
                      <tr key={x.id}>
                        <td>
                          <RefLink r={{ type: "service", id: x.id, name: x.name }} />
                          <span className="sub mono">
                            {x.id} · v{x.version}
                          </span>
                        </td>
                        <td>
                          <span className={`skind skind--${x.kind}`}>{SERVICE_KIND_LABEL[x.kind]}</span>
                        </td>
                        <td className="hide-sm">
                          <RefLink r={x.system} />
                        </td>
                        <td className="hide-md">
                          <DomainChip r={x.domain} />
                        </td>
                        <td className="hide-md mono">{x.exposure ?? "—"}</td>
                        <td className="num">
                          <Num n={x.sends.length} />
                        </td>
                        <td className="num">
                          <Num n={x.receives.length} />
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
            {!rows.length && <p className="muted pad">No service matches the filters.</p>}
            <Pager label="Services" {...pager} />
          </>
        )}
      </Async>
    </>
  );
}

export function PointerTable({ items, label, empty }: { items: MessagePointer[]; label: string; empty: string }) {
  const { rows, pager } = usePaged(items, 25);
  if (!items.length) return <p className="muted">{empty}</p>;
  return (
    <>
      <div className="card card--flush">
        <div className="tbl-wrap">
          <table className="tbl tbl--compact">
            <caption className="sr">{label}</caption>
            <thead>
              <tr>
                <th>Message</th>
                <th>Type</th>
                <th className="hide-sm">Channel</th>
                <th className="hide-sm">Provenance</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((p) => (
                <tr key={`${p.message.type}:${p.message.id}|${p.channel?.id ?? ""}`}>
                  <td>
                    <RefLink r={p.message} />
                    <span className="sub mono">{p.message.id}</span>
                  </td>
                  <td>
                    <TypeBadge type={p.message.type} />
                  </td>
                  <td className="hide-sm">{p.channel ? <RefLink r={p.channel} mono /> : <span className="zero">—</span>}</td>
                  <td className="hide-sm">
                    <ProvChips ps={p.provenance} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
      <Pager label={label} {...pager} />
    </>
  );
}

export default function ServicePage() {
  const { id = "" } = useParams();
  const s = useApi<Service>(`/v1/services/${encodeURIComponent(id)}`);
  return (
    <Async state={s} skeleton="page">
      {(x) => (
        <ResourcePage
          type="service"
          id={x.id}
          name={x.name}
          version={x.version}
          owners={x.owners}
          badges={x.badges}
          summary={x.summary}
          catalogUrl={x.catalogUrl}
          kind={<span className={`skind skind--${x.kind}`}>{SERVICE_KIND_LABEL[x.kind]}</span>}
          stats={[
            { label: "Sends", value: x.sends.length },
            { label: "Receives", value: x.receives.length },
            { label: "Specifications", value: x.specifications.length },
          ]}
          quick={[
            { label: "System", value: <RefLink r={x.system} /> },
            { label: "Domain", value: <DomainChip r={x.domain} /> },
            { label: "Kind", value: SERVICE_KIND_LABEL[x.kind] },
            { label: "Exposure", value: x.exposure },
            { label: "Versions", value: x.versions && x.versions.length > 1 ? x.versions.join(", ") : undefined },
            {
              label: "Specifications",
              value: x.specifications.length ? (
                <ul className="speclist">
                  {x.specifications.map((sp) => (
                    <li key={sp.path}>
                      <span className="chip chip--mono">{sp.type}</span> <span className="mono">{sp.path}</span>
                      {sp.version && <span className="muted"> v{sp.version}</span>}
                    </li>
                  ))}
                </ul>
              ) : undefined,
            },
            { label: "Sends / receives", value: `${x.sends.length} / ${x.receives.length}` },
            { label: "Specification", value: <SpecLink service={x} /> },
          ]}
        >
          <section className="section" aria-labelledby="sends-title">
            <h2 className="section-title" id="sends-title">
              Sends <span className="count">{x.sends.length}</span>
            </h2>
            <PointerTable items={x.sends} label="Messages it sends" empty="It sends no message." />
          </section>
          <section className="section" aria-labelledby="recv-title">
            <h2 className="section-title" id="recv-title">
              Receives <span className="count">{x.receives.length}</span>
            </h2>
            <PointerTable items={x.receives} label="Messages it receives" empty="It receives no message." />
          </section>
        </ResourcePage>
      )}
    </Async>
  );
}
