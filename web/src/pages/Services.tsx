import { useMemo } from "react";
import { Navigate, useLocation, useParams } from "react-router-dom";
import { INTERFACE_KINDS, legacyContextId, type InterfaceKind, type ContainerList, type ServiceInterface, type ServiceWithParts, type ViaPointer } from "../api/containers";
import { useApi } from "../api/hooks";
import type { ServiceList } from "../api/types";
import { containerMix, ContainerGrid, InterfaceBadge, InterfacesTable } from "../components/C4";
import { DecisionsSection } from "../components/DecisionBits";
import { ResourcePage } from "../components/ResourcePage";
import { Async, DomainChip, Num, PageHeader, Pager, ProvChips, RefLink, SLink, TypeBadge, usePaged } from "../components/ui";
import { EXPOSURE_LABEL, INTERFACE_KIND_LABEL } from "../lib/format";
import { containersGraphPath } from "../lib/paths";
import { DomainSelect, useUrlFilter } from "./Systems";
import { AskButton } from "../components/AskButton";

/** The interface kind a v1 service kind names (`?kind=api` filters REST). */
const LEGACY_KIND: Partial<Record<string, InterfaceKind>> = { api: "rest", events: "events", mcp: "mcp", a2a: "a2a", web: "web", worker: "worker" };

/** A service's interfaces; a service without any (an external system's) reads as its one interface. */
export function interfacesOf(x: ServiceWithParts): ServiceInterface[] {
  if (x.interfaces?.length) return x.interfaces;
  const kind = LEGACY_KIND[x.kind];
  return kind ? [{ id: x.id, kind, name: x.name, exposure: x.exposure, specifications: x.specifications, catalogUrl: x.catalogUrl, servedBy: [], provenance: [] }] : [];
}

export function InterfaceBadges({ items }: { items: ServiceInterface[] }) {
  const kinds = [...new Set(items.map((i) => i.kind))].sort((a, b) => INTERFACE_KINDS.indexOf(a as never) - INTERFACE_KINDS.indexOf(b as never));
  return (
    <span className="chips chips--tight">
      {kinds.map((k) => (
        <InterfaceBadge key={k} kind={k} />
      ))}
    </span>
  );
}

export function ServicesIndex() {
  const f = useUrlFilter(["q", "domain", "interface", "system"]);
  const s = useApi<ServiceList>("/v1/services", { domain: f.get("domain"), system: f.get("system") });
  const q = f.get("q").toLowerCase();
  // ?kind=api (the old per-interface filter) reads as the REST interface
  const legacyKind = LEGACY_KIND[f.get("kind")] ?? "";
  const iface = f.get("interface") || legacyKind;
  const items = useMemo(() => (s.data?.items ?? []) as unknown as ServiceWithParts[], [s.data]);
  const rows = useMemo(
    () => items.filter((x) => (!q || x.id.includes(q) || x.name.toLowerCase().includes(q) || x.system.id.includes(q) || interfacesOf(x).some((i) => i.id.includes(q))) && (!iface || interfacesOf(x).some((i) => i.kind === iface))),
    [items, q, iface],
  );
  const { rows: page, pager } = usePaged(rows, 50);
  return (
    <>
      <PageHeader eyebrow="Catalog" title="Services" sub="One service per bounded context, with the interfaces it offers (REST, events, MCP, A2A) and the containers it runs. External systems keep their one service. The catalog's ids, so links into EventCatalog work." />
      <div className="filters">
        <label className="field field--grow">
          <span>Filter</span>
          <input className="input" value={f.get("q")} placeholder="Name, id, interface or system" onChange={(e) => f.set("q", e.target.value)} />
        </label>
        <DomainSelect value={f.get("domain")} onChange={(v) => f.set("domain", v)} />
        <label className="field">
          <span>Interface</span>
          <select className="select" value={iface} onChange={(e) => f.set("interface", e.target.value)}>
            <option value="">All interfaces</option>
            {INTERFACE_KINDS.map((k) => (
              <option key={k} value={k}>
                {INTERFACE_KIND_LABEL[k]}
              </option>
            ))}
          </select>
        </label>
        <span className="filters__meta">{s.data ? `${rows.length} of ${items.length}` : ""}</span>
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
                      <th>Interfaces</th>
                      <th className="num hide-sm">Containers</th>
                      <th className="hide-sm">System</th>
                      <th className="hide-md">Domain</th>
                      <th className="num">Sends</th>
                      <th className="num">Receives</th>
                    </tr>
                  </thead>
                  <tbody>
                    {page.map((x) => (
                      <tr key={x.id}>
                        <td>
                          <RefLink r={{ type: "service", id: x.id, name: x.name }} />
                          <AskButton r={{ type: "service", id: x.id, name: x.name }} className="askbtn--row" />
                          <span className="sub mono">
                            {x.id} · v{x.version}
                          </span>
                        </td>
                        <td>
                          <InterfaceBadges items={interfacesOf(x)} />
                        </td>
                        <td className="num hide-sm">
                          <Num n={x.containers?.length ?? 0} />
                        </td>
                        <td className="hide-sm">
                          <RefLink r={x.system} />
                        </td>
                        <td className="hide-md">
                          <DomainChip r={x.domain} />
                        </td>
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

export function PointerTable({ items, label, empty, interfaces }: { items: ViaPointer[]; label: string; empty: string; interfaces?: ServiceInterface[] }) {
  const { rows, pager } = usePaged(items, 25);
  const via = items.some((p) => p.via);
  const kindOf = (id?: string) => interfaces?.find((i) => i.id === id)?.kind;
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
                {via && <th className="hide-sm">Interface</th>}
                <th className="hide-sm">Channel</th>
                <th className="hide-sm">Provenance</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((p) => (
                <tr key={`${p.message.type}:${p.message.id}|${p.channel?.id ?? ""}|${p.via ?? ""}`}>
                  <td>
                    <RefLink r={p.message} />
                    <span className="sub mono">{p.message.id}</span>
                  </td>
                  <td>
                    <TypeBadge type={p.message.type} />
                  </td>
                  {via && (
                    <td className="hide-sm">
                      {p.via ? (
                        <span className="iserve" title={p.via}>
                          {kindOf(p.via) && <InterfaceBadge kind={kindOf(p.via)!} />}
                          <span className="mono">{p.via}</span>
                        </span>
                      ) : (
                        <span className="zero">—</span>
                      )}
                    </td>
                  )}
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

/** The containers of a service: on the service itself, else GET /v1/services/{id}/containers. */
function useContainers(x?: ServiceWithParts) {
  const sub = useApi<ContainerList>(x && !x.containers ? `/v1/services/${encodeURIComponent(x.id)}/containers` : null);
  return x?.containers ?? sub.data?.items ?? [];
}

export default function ServicePage() {
  const { id = "" } = useParams();
  const loc = useLocation();
  const s = useApi<ServiceWithParts>(`/v1/services/${encodeURIComponent(id)}`);
  const containers = useContainers(s.data);
  // an old per-interface id (`<ctx>-api`): the API answers the merged service (301 followed) -> its URL
  if (s.data && s.data.id !== id) return <Navigate replace to={`/services/${encodeURIComponent(s.data.id)}${loc.search}`} />;
  const ctx = legacyContextId(id);
  if (s.error && !s.error.isNoSnapshot && s.error.status !== 0 && ctx) return <Navigate replace to={`/services/${encodeURIComponent(ctx)}${loc.search}`} />;
  return (
    <Async state={s} skeleton="page">
      {(x) => {
        const ifaces = interfacesOf(x);
        const exposures = [...new Set(ifaces.map((i) => i.exposure).filter(Boolean))] as string[];
        return (
          <ResourcePage
            type="service"
            id={x.id}
            name={x.name}
            version={x.version}
            owners={x.owners}
            badges={x.badges}
            summary={x.summary}
            catalogUrl={x.catalogUrl}
            kind={<InterfaceBadges items={ifaces} />}
            stats={[
              { label: "Interfaces", value: ifaces.length },
              { label: "Containers", value: containers.length },
              { label: "Sends", value: x.sends.length },
              { label: "Receives", value: x.receives.length },
              { label: "Specifications", value: x.specifications.length },
            ]}
            quick={[
              { label: "System", value: <RefLink r={x.system} /> },
              { label: "Domain", value: <DomainChip r={x.domain} /> },
              { label: "Interfaces", value: <InterfaceBadges items={ifaces} /> },
              { label: "Exposure", value: exposures.length ? exposures.map((e) => EXPOSURE_LABEL[e] ?? e).join(", ") : undefined },
              { label: "Containers", value: containers.length ? <SLink to={containersGraphPath(x.id)}>{containerMix(containers)}</SLink> : undefined },
              { label: "Versions", value: x.versions && x.versions.length > 1 ? x.versions.join(", ") : undefined },
              {
                label: "Specifications",
                value: x.specifications.length ? (
                  <ul className="speclist">
                    {x.specifications.map((sp, i) => (
                      <li key={`${sp.path}|${i}`}>
                        <span className="chip chip--mono">{sp.type}</span> <span className="mono">{sp.path}</span>
                        {sp.version && <span className="muted"> v{sp.version}</span>}
                      </li>
                    ))}
                  </ul>
                ) : undefined,
              },
              { label: "Sends / receives", value: `${x.sends.length} / ${x.receives.length}` },
            ]}
          >
            <section className="section" aria-labelledby="if-title">
              <h2 className="section-title" id="if-title">
                Interfaces <span className="count">{ifaces.length}</span>
              </h2>
              <InterfacesTable interfaces={ifaces} system={x.system.id} containers={containers} />
            </section>
            <section className="section" aria-labelledby="ct-title">
              <h2 className="section-title" id="ct-title">
                Containers <span className="count">{containers.length}</span>
                {containers.length > 0 && (
                  <SLink className="section-title__link" to={containersGraphPath(x.id)}>
                    In the architecture graph →
                  </SLink>
                )}
              </h2>
              <ContainerGrid containers={containers} interfaces={ifaces} />
            </section>
            <section className="section" aria-labelledby="sends-title">
              <h2 className="section-title" id="sends-title">
                Sends <span className="count">{x.sends.length}</span>
              </h2>
              <PointerTable items={x.sends} interfaces={ifaces} label="Messages it sends" empty="It sends no message." />
            </section>
            <section className="section" aria-labelledby="recv-title">
              <h2 className="section-title" id="recv-title">
                Receives <span className="count">{x.receives.length}</span>
              </h2>
              <PointerTable items={x.receives} interfaces={ifaces} label="Messages it receives" empty="It receives no message." />
            </section>
            <DecisionsSection system={x.system.id} />
          </ResourcePage>
        );
      }}
    </Async>
  );
}
