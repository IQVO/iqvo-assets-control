// A service's interfaces and its C4 containers (ADR 0009): the Interfaces table (kind badge,
// exposure, the system's specification page, the containers serving it) and the container cards
// (kind pictogram, runtime, image, the interfaces it serves, provenance). Shared by the service,
// system and container pages.
import { seg } from "../api/client";
import { guessInterfaceKind, INTERFACE_KINDS, portOf, provs, specPageOfInterface, type Container, type ServiceInterface } from "../api/containers";
import type { Provenance } from "../api/types";
import { CONTAINER_KIND_LABEL, EXPOSURE_LABEL, INTERFACE_KIND_LABEL, PROV_LABEL, RUNTIME_LABEL } from "../lib/format";
import { ICONS } from "../lib/graphTheme";
import { catalogHref } from "../lib/paths";
import { specPage } from "../lib/specPages";
import { IconExternal } from "./Icons";
import { SLink } from "./ui";

/** Provenance of a container or interface: declared (bundle) or derived (the rendered chart). */
const C4_PROV_TITLE: Record<Provenance, string> = {
  catalog: "In the ecosystem's EventCatalog",
  declared: "Declared in the release's System Assets bundle (application.yaml containers)",
  derived: "Derived from the app's Helm chart, rendered with warehouse-infra's helm-values",
  pinned: "A consumer's contracts/pinned.json",
};

export function C4Prov({ p }: { p?: Provenance[] | Provenance }) {
  const ps = provs(p);
  if (!ps.length) return null;
  return (
    <span className="chips chips--tight">
      {ps.map((x) => (
        <span key={x} className={`prov prov--${x}`} title={C4_PROV_TITLE[x]}>
          {PROV_LABEL[x]}
        </span>
      ))}
    </span>
  );
}

export const InterfaceBadge = ({ kind }: { kind: string }) => <span className={`ikind ikind--${kind}`}>{INTERFACE_KIND_LABEL[kind] ?? kind}</span>;

export function ContainerIcon({ kind }: { kind: string }) {
  const d = ICONS[`container-${kind}`] ?? ICONS.container;
  return (
    <svg className={`cicon cicon--${CONTAINER_KIND_LABEL[kind] ? kind : "other"}`} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d={d} />
    </svg>
  );
}

const containerName = (id: string, containers: Container[]) => containers.find((c) => c.id === id)?.name ?? id;

export function InterfacesTable({ interfaces, system, containers }: { interfaces: ServiceInterface[]; system: string; containers: Container[] }) {
  if (!interfaces.length) return <p className="muted">No interface is recorded for this service.</p>;
  const order = (k: string) => (INTERFACE_KINDS.indexOf(k as never) + 1 || 9);
  const sorted = [...interfaces].sort((a, b) => order(a.kind) - order(b.kind) || (a.id < b.id ? -1 : 1));
  return (
    <div className="card card--flush">
      <div className="tbl-wrap">
        <table className="tbl tbl--compact itbl">
          <caption className="sr">Interfaces</caption>
          <thead>
            <tr>
              <th>Interface</th>
              <th>Exposure</th>
              <th>Specification</th>
              <th className="hide-sm">Served by</th>
              <th className="hide-md">Provenance</th>
            </tr>
          </thead>
          <tbody>
            {sorted.map((i) => {
              const page = specPageOfInterface(i.kind);
              const href = catalogHref(i.catalogUrl);
              const served = i.servedBy ?? containers.filter((c) => c.serves?.includes(i.id)).map((c) => c.id);
              return (
                <tr key={i.id}>
                  <td>
                    <span className="iname">
                      <InterfaceBadge kind={i.kind} />
                      <span className="mono">{i.id}</span>
                    </span>
                  </td>
                  <td>{i.exposure ? <span className={`expo expo--${i.exposure}`}>{EXPOSURE_LABEL[i.exposure] ?? i.exposure}</span> : <span className="zero">—</span>}</td>
                  <td>
                    <span className="ilinks">
                      {page && (
                        <SLink to={`/systems/${seg(system)}/${page}`}>
                          {specPage(page).label}
                          {i.specifications?.length ? <span className="muted"> · {i.specifications.length} doc{i.specifications.length === 1 ? "" : "s"}</span> : null}
                        </SLink>
                      )}
                      {href && (
                        <a href={href} target="_blank" rel="noreferrer" className="muted">
                          EventCatalog <IconExternal />
                        </a>
                      )}
                      {!page && !href && <span className="zero">—</span>}
                    </span>
                  </td>
                  <td className="hide-sm">
                    {served.length ? (
                      <span className="chips chips--tight">
                        {served.map((id) => (
                          <SLink key={id} className="chip" to={`/containers/${seg(id)}`}>
                            <span className="dot dot--container" aria-hidden="true" />
                            {containerName(id, containers)}
                          </SLink>
                        ))}
                      </span>
                    ) : (
                      <span className="zero" title="No container serves this interface">—</span>
                    )}
                  </td>
                  <td className="hide-md">
                    <C4Prov p={i.provenance} />
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </div>
  );
}

export function ContainerCard({ c, interfaces, showService }: { c: Container; interfaces?: ServiceInterface[]; showService?: boolean }) {
  const kind = c.kind || "application";
  const serves = (c.serves ?? []).map((id) => interfaces?.find((i) => i.id === id) ?? { id, kind: guessInterfaceKind(id, c.service?.id) });
  const ports = (c.ports ?? []).map(portOf).filter(Boolean);
  return (
    <li className={`ccard ccard--${CONTAINER_KIND_LABEL[kind] ? kind : "other"}`}>
      <div className="ccard__head">
        <ContainerIcon kind={kind} />
        <div className="ccard__title">
          <SLink to={`/containers/${seg(c.id)}`} className="ccard__name">
            {c.name}
          </SLink>
          <span className="ccard__kind">
            {CONTAINER_KIND_LABEL[kind] ?? kind}
            {c.runtime && <> · {RUNTIME_LABEL[c.runtime] ?? c.runtime}</>}
          </span>
        </div>
      </div>
      <dl className="ccard__kv">
        {showService && c.service && (
          <div>
            <dt>Service</dt>
            <dd>
              <SLink to={`/services/${seg(c.service.id)}`}>{c.service.name}</SLink>
            </dd>
          </div>
        )}
        <div>
          <dt>Image</dt>
          <dd className="mono clip1" title={c.image}>
            {c.image ?? <span className="zero">{kind === "database" || kind === "cache" ? "managed" : "—"}</span>}
          </dd>
        </div>
        {(c.technology || ports.length > 0) && (
          <div>
            <dt>Runs</dt>
            <dd>
              {c.technology}
              {ports.length > 0 && <span className="mono muted"> :{ports.join(", :")}</span>}
            </dd>
          </div>
        )}
        <div>
          <dt>Serves</dt>
          <dd>
            {serves.length ? (
              <span className="chips chips--tight">
                {serves.map((i) => (
                  <span key={i.id} className="iserve" title={i.id}>
                    {i.kind ? <InterfaceBadge kind={i.kind} /> : null}
                    <span className="mono">{i.id}</span>
                  </span>
                ))}
              </span>
            ) : (
              <span className="zero">{kind === "database" ? "its service's data" : "no interface"}</span>
            )}
          </dd>
        </div>
        {provs(c.provenance).length > 0 && (
          <div>
            <dt>Source</dt>
            <dd>
              <C4Prov p={c.provenance} />
            </dd>
          </div>
        )}
      </dl>
    </li>
  );
}

export function ContainerGrid({ containers, interfaces, showService, empty = "No container is recorded for this service." }: { containers: Container[]; interfaces?: ServiceInterface[]; showService?: boolean; empty?: string }) {
  if (!containers.length) return <p className="muted">{empty}</p>;
  return (
    <ul className="cgrid" aria-label="Containers">
      {containers.map((c) => (
        <ContainerCard key={c.id} c={c} interfaces={interfaces} showService={showService} />
      ))}
    </ul>
  );
}

/** "3 containers: 1 application, 1 worker, 1 database" for a quick reference. */
export function containerMix(cs: Container[]): string {
  const m = new Map<string, number>();
  for (const c of cs) m.set(c.kind, (m.get(c.kind) ?? 0) + 1);
  return [...m.entries()].map(([k, n]) => `${n} ${(CONTAINER_KIND_LABEL[k] ?? k).toLowerCase()}${n === 1 ? "" : "s"}`).join(", ");
}
