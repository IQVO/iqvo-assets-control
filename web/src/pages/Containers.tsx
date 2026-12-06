// Containers (C4, ADR 0009): what a service runs, read from git at design time: its deployments,
// workers, agents and frontend (`derived` from the app's Helm chart rendered with warehouse-infra's
// helm-values; `declared` in a release's System Assets bundle) and its data stores. The index and a
// resource page per container.
import { useMemo } from "react";
import { useParams } from "react-router-dom";
import { seg } from "../api/client";
import { CONTAINER_KINDS, guessInterfaceKind, portOf, provs, type Container, type ContainerList, type ServiceWithParts } from "../api/containers";
import { useApi } from "../api/hooks";
import { C4Prov, ContainerGrid, ContainerIcon, InterfaceBadge, InterfacesTable } from "../components/C4";
import { IconExternal } from "../components/Icons";
import { ResourcePage } from "../components/ResourcePage";
import { Async, DomainChip, Empty, PageHeader, Pager, RefLink, SLink, usePaged } from "../components/ui";
import { CONTAINER_KIND_LABEL, evidenceUrl, RUNTIME_LABEL } from "../lib/format";
import { containersGraphPath } from "../lib/paths";
import { interfacesOf } from "./Services";
import { DomainSelect, useUrlFilter } from "./Systems";
import { AskButton } from "../components/AskButton";

export function ContainersIndex() {
  const f = useUrlFilter(["q", "domain", "kind", "system", "service"]);
  const s = useApi<ContainerList>("/v1/containers", { kind: f.get("kind"), system: f.get("system"), service: f.get("service") });
  const q = f.get("q").toLowerCase();
  const dom = f.get("domain");
  const rows = useMemo(
    () => (s.data?.items ?? []).filter((x) => (!dom || x.domain?.id === dom) && (!q || x.id.includes(q) || x.name.toLowerCase().includes(q) || (x.image ?? "").includes(q) || (x.service?.id ?? "").includes(q))),
    [s.data, q, dom],
  );
  const { rows: page, pager } = usePaged(rows, 50);
  return (
    <>
      <PageHeader
        eyebrow="Catalog"
        title="Containers"
        sub="What each service runs (C4 containers): its application, workers, agents, frontend and database. Derived from the app's Helm chart as warehouse-infra deploys it, or declared in a release's System Assets bundle — read from git, never from the cluster."
      />
      <div className="filters">
        <label className="field field--grow">
          <span>Filter</span>
          <input className="input" value={f.get("q")} placeholder="Name, id, image or service" onChange={(e) => f.set("q", e.target.value)} />
        </label>
        <DomainSelect value={dom} onChange={(v) => f.set("domain", v)} />
        <label className="field">
          <span>Kind</span>
          <select className="select" value={f.get("kind")} onChange={(e) => f.set("kind", e.target.value)}>
            <option value="">All kinds</option>
            {CONTAINER_KINDS.map((k) => (
              <option key={k} value={k}>
                {CONTAINER_KIND_LABEL[k]}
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
                  <caption className="sr">Containers</caption>
                  <thead>
                    <tr>
                      <th>Container</th>
                      <th>Kind</th>
                      <th className="hide-sm">Service</th>
                      <th className="hide-md">Image</th>
                      <th className="hide-sm">Serves</th>
                      <th className="hide-md">Provenance</th>
                    </tr>
                  </thead>
                  <tbody>
                    {page.map((x) => (
                      <tr key={x.id}>
                        <td>
                          <SLink to={`/containers/${seg(x.id)}`}>{x.name}</SLink>
                          <AskButton r={{ type: "container", id: x.id, name: x.name }} className="askbtn--row" />
                          {x.name !== x.id && <span className="sub mono">{x.id}</span>}
                        </td>
                        <td>
                          <span className="ckind">
                            <ContainerIcon kind={x.kind} />
                            {CONTAINER_KIND_LABEL[x.kind] ?? x.kind}
                          </span>
                          {x.runtime && <span className="sub">{RUNTIME_LABEL[x.runtime] ?? x.runtime}</span>}
                        </td>
                        <td className="hide-sm">{x.service ? <RefLink r={x.service} /> : <span className="zero">—</span>}</td>
                        <td className="hide-md mono clip1" title={x.image}>
                          {x.image ?? <span className="zero">—</span>}
                        </td>
                        <td className="hide-sm">
                          <ServesChips c={x} />
                        </td>
                        <td className="hide-md">
                          <C4Prov p={x.provenance} />
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
            {!rows.length && <Empty title="No container matches the filters">Clear the filter, the domain or the kind to see more.</Empty>}
            <Pager label="Containers" {...pager} />
          </>
        )}
      </Async>
    </>
  );
}

/** The interfaces a container serves, as interface kinds (the id in the tooltip). */
function ServesChips({ c }: { c: Container }) {
  if (!c.serves?.length) return <span className="zero">—</span>;
  return (
    <span className="chips chips--tight">
      {c.serves.map((id) => {
        const k = guessInterfaceKind(id, c.service?.id);
        return (
          <span key={id} className="iserve" title={id}>
            {k ? <InterfaceBadge kind={k} /> : <span className="mono">{id}</span>}
          </span>
        );
      })}
    </span>
  );
}

export default function ContainerPage() {
  const { id = "" } = useParams();
  const c = useApi<Container>(`/v1/containers/${encodeURIComponent(id)}`);
  const svc = useApi<ServiceWithParts>(c.data?.service ? `/v1/services/${encodeURIComponent(c.data.service.id)}` : null);
  const siblings = useApi<ContainerList>(c.data?.service && svc.data && !svc.data.containers ? `/v1/services/${encodeURIComponent(c.data.service.id)}/containers` : null);
  return (
    <Async state={c} skeleton="page">
      {(x) => {
        const ifaces = svc.data ? interfacesOf(svc.data) : [];
        const served = ifaces.filter((i) => x.serves?.includes(i.id));
        const others = (svc.data?.containers ?? siblings.data?.items ?? []).filter((o) => o.id !== x.id);
        const ports = (x.ports ?? []).map(portOf).filter(Boolean);
        const prov = provs(x.provenance);
        return (
          <ResourcePage
            type="container"
            id={x.id}
            name={x.name}
            graph={false}
            kind={
              <span className="ckind ckind--head">
                <ContainerIcon kind={x.kind} />
                {CONTAINER_KIND_LABEL[x.kind] ?? x.kind}
              </span>
            }
            stats={[
              { label: "Serves", value: x.serves?.length ?? 0 },
              { label: "Ports", value: ports.length },
              { label: "Sibling containers", value: others.length },
            ]}
            quick={[
              { label: "Service", value: x.service ? <RefLink r={x.service} /> : undefined },
              { label: "System", value: x.system ? <RefLink r={x.system} /> : undefined },
              { label: "Domain", value: x.domain ? <DomainChip r={x.domain} /> : undefined },
              { label: "Kind", value: CONTAINER_KIND_LABEL[x.kind] ?? x.kind },
              { label: "Runtime", value: x.runtime ? (RUNTIME_LABEL[x.runtime] ?? x.runtime) : undefined },
              { label: "Image", value: x.image ? <span className="mono">{x.image}</span> : undefined },
              { label: "Technology", value: x.technology },
              { label: "Ports", value: ports.length ? <span className="mono">{ports.join(", ")}</span> : undefined },
              { label: "Provenance", value: prov.length ? <C4Prov p={prov} /> : undefined },
              { label: "Architecture graph", value: x.service ? <SLink to={containersGraphPath(x.service.id)}>{x.service.name} and its containers</SLink> : undefined },
            ]}
          >
            <section className="section" aria-labelledby="serves-title">
              <h2 className="section-title" id="serves-title">
                Interfaces it serves <span className="count">{x.serves?.length ?? 0}</span>
              </h2>
              {x.serves?.length ? (
                <Async state={svc} rows={2}>
                  {() => <InterfacesTable interfaces={served} system={x.system?.id ?? ""} containers={[x, ...others]} />}
                </Async>
              ) : (
                <p className="muted">{x.kind === "database" ? "A data store: it serves its service's containers, not an interface." : "It serves no interface of its service (a worker, a scheduled job or an internal component)."}</p>
              )}
            </section>
            {x.service && (
              <section className="section" aria-labelledby="sib-title">
                <h2 className="section-title" id="sib-title">
                  Other containers of {x.service.name} <span className="count">{others.length}</span>
                </h2>
                <ContainerGrid containers={others} interfaces={ifaces} empty="It is the service's only container." />
              </section>
            )}
            <section className="section" aria-labelledby="ev-title">
              <h2 className="section-title" id="ev-title">
                Evidence <span className="count">{x.evidence?.length ?? 0}</span>
              </h2>
              {x.evidence?.length ? (
                <ul className="evlist">
                  {x.evidence.map((e) => (
                    <li key={`${e.repository}|${e.path}`}>
                      <a href={evidenceUrl(e)} target="_blank" rel="noreferrer" className="mono">
                        {e.repository.replace(/^https:\/\/github\.com\//, "")}/{e.path} <IconExternal />
                      </a>
                      {e.note && <span className="muted"> — {e.note}</span>}
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="muted">No evidence recorded.</p>
              )}
            </section>
          </ResourcePage>
        );
      }}
    </Async>
  );
}
