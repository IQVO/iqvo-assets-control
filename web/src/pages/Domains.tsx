import { useParams } from "react-router-dom";
import { useApi } from "../api/hooks";
import type { Domain, DomainDetail, List } from "../api/types";
import { appPath, AssetKinds, Async, Num, PageHeader, SLink } from "../components/ui";
import { KIND_LABEL } from "../lib/format";
import { tintClass } from "../lib/theme";

export function DomainsIndex() {
  const d = useApi<List<Domain>>("/v1/domains");
  return (
    <>
      <PageHeader eyebrow="Landscape" title="Domains" sub="EventCatalog domains and the fleet-level groupings around them. Each one is a box in the graph." />
      <Async state={d}>
        {(data) => (
          <div className="grid grid--3">
            {data.items.map((x) => (
              <section key={x.id} className={`card ${tintClass(x.id)}`} aria-labelledby={`d-${x.id}`}>
                <div className="card__head">
                  <h2 id={`d-${x.id}`}>
                    <SLink to={`/domains/${encodeURIComponent(x.id)}`}>{x.name}</SLink>
                  </h2>
                  <span className="chip chip--domain chip--mono">{x.id}</span>
                </div>
                <p className="muted">{x.summary}</p>
                <p className="section num">
                  {x.applicationCount} applications · {x.eventTypeCount} event types{x.typeOrg ? ` · ${x.typeOrg}` : ""}
                </p>
              </section>
            ))}
          </div>
        )}
      </Async>
    </>
  );
}

export default function DomainPage() {
  const { id = "" } = useParams();
  const d = useApi<DomainDetail>(`/v1/domains/${encodeURIComponent(id)}`);
  return (
    <Async state={d} rows={6}>
      {(x) => (
        <>
          <PageHeader
            eyebrow={
              <>
                <SLink to="/domains">Domains</SLink> <span aria-hidden="true">/</span> <span className="mono">{x.id}</span>
              </>
            }
            title={x.name}
            sub={x.summary}
            actions={
              <>
                <SLink className="btn btn--solid" to={`/graph?domains=${encodeURIComponent(x.id)}`}>
                  Domain in graph
                </SLink>
                <SLink className="btn btn--ghost" to={`/events?domain=${encodeURIComponent(x.id)}`}>
                  Its events
                </SLink>
              </>
            }
          />
          <div className={`dark hero ${tintClass(x.id)}`}>
            {x.description && <p>{x.description}</p>}
            <div className="stats">
              {(
                [
                  ["Applications", x.applicationCount],
                  ["Event types", x.eventTypeCount],
                  ["Inbound relations", x.inbound],
                  ["Outbound relations", x.outbound],
                ] as const
              ).map(([l, n]) => (
                <div key={l} className="stat">
                  <span className="stat__n">{n}</span>
                  <span className="stat__l">{l}</span>
                </div>
              ))}
            </div>
          </div>
          <div className="card card--flush">
            <div className="tbl-wrap">
              <table className="tbl">
                <caption className="sr">Applications in {x.name}</caption>
                <thead>
                  <tr>
                    <th>Application</th>
                    <th className="hide-md">Kind</th>
                    <th className="num">Publishes</th>
                    <th className="num hide-sm">Consumes</th>
                    <th className="num">In</th>
                    <th className="num hide-sm">Out</th>
                    <th className="hide-md">Assets</th>
                  </tr>
                </thead>
                <tbody>
                  {x.applications.map((a) => (
                    <tr key={a.id}>
                      <td>
                        <SLink to={appPath(a.id)}>{a.name}</SLink>
                        <span className="sub clamp">{a.purpose}</span>
                      </td>
                      <td className="hide-md nowrap">
                        {KIND_LABEL[a.kind]}
                        {a.classification && <span className="sub">{a.classification}</span>}
                      </td>
                      <td className="num">
                        <Num n={a.counts.publishes} />
                      </td>
                      <td className="num hide-sm">
                        <Num n={a.counts.consumes} />
                      </td>
                      <td className="num">
                        <Num n={a.counts.inbound} />
                      </td>
                      <td className="num hide-sm">
                        <Num n={a.counts.outbound} />
                      </td>
                      <td className="hide-md">
                        <AssetKinds kinds={a.assetKinds} />
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        </>
      )}
    </Async>
  );
}
