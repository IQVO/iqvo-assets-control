import { useMemo } from "react";
import { useParams } from "react-router-dom";
import { useApi } from "../api/hooks";
import type { Channel, ChannelList, Entity, EntityList, Owner, OwnerList } from "../api/types";
import { ResourcePage } from "../components/ResourcePage";
import { Async, DomainChip, Num, PageHeader, Pager, RefChips, RefLink, usePaged } from "../components/ui";
import { useUrlFilter } from "./Systems";
import { AskButton } from "../components/AskButton";

// ---------- channels ----------
export function ChannelsIndex() {
  const c = useApi<ChannelList>("/v1/channels");
  const f = useUrlFilter(["q", "stream"]);
  const q = f.get("q").toLowerCase();
  const rows = useMemo(() => (c.data?.items ?? []).filter((x) => (!q || x.address.includes(q) || x.id.toLowerCase().includes(q)) && (!f.get("stream") || x.stream === f.get("stream"))), [c.data, q, f]);
  const { rows: page, pager } = usePaged(rows, 50);
  return (
    <>
      <PageHeader eyebrow="Catalog" title="Channels" sub="Kafka topics, the messages they transport, and who produces and consumes on them." />
      <div className="filters">
        <label className="field field--grow">
          <span>Filter</span>
          <input className="input" value={f.get("q")} placeholder="Address or id" onChange={(e) => f.set("q", e.target.value)} />
        </label>
        <label className="field">
          <span>Stream</span>
          <select className="select" value={f.get("stream")} onChange={(e) => f.set("stream", e.target.value)}>
            <option value="">Events and analytics</option>
            <option value="events">events</option>
            <option value="analytics">analytics</option>
          </select>
        </label>
        <span className="filters__meta">{c.data ? `${rows.length} of ${c.data.items.length}` : ""}</span>
      </div>
      <Async state={c} skeleton="table">
        {() => (
          <>
            <div className="card card--flush">
              <div className="tbl-wrap">
                <table className="tbl">
                  <caption className="sr">Channels</caption>
                  <thead>
                    <tr>
                      <th>Address</th>
                      <th className="hide-sm">Owner</th>
                      <th className="hide-md">Stream</th>
                      <th className="num">Messages</th>
                      <th className="num">Producers</th>
                      <th className="num">Consumers</th>
                    </tr>
                  </thead>
                  <tbody>
                    {page.map((x) => (
                      <tr key={x.id}>
                        <td>
                          <RefLink r={{ type: "channel", id: x.id, name: x.address }} mono />
                          <AskButton r={{ type: "channel", id: x.id, name: x.address }} className="askbtn--row" />
                          <span className="sub mono">{x.id}</span>
                        </td>
                        <td className="hide-sm">{x.owner ? <RefLink r={x.owner} /> : <span className="zero">—</span>}</td>
                        <td className="hide-md">{x.stream}</td>
                        <td className="num">
                          <Num n={x.messages.length} />
                        </td>
                        <td className="num">
                          <Num n={x.producers.length} />
                        </td>
                        <td className="num">
                          <Num n={x.consumers.length} />
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
            <Pager label="Channels" {...pager} />
          </>
        )}
      </Async>
    </>
  );
}

export function ChannelPage() {
  const { id = "" } = useParams();
  const c = useApi<Channel>(`/v1/channels/${encodeURIComponent(id)}`);
  return (
    <Async state={c} skeleton="page">
      {(x) => (
        <ResourcePage
          type="channel"
          id={x.id}
          name={x.address}
          summary={`${x.protocol} topic on the ${x.stream} stream${x.owner ? `, published by ${x.owner.name}` : ""}.`}
          quick={[
            { label: "Address", value: <span className="mono">{x.address}</span> },
            { label: "Protocol", value: x.protocol },
            { label: "Stream", value: x.stream },
            { label: "Owner", value: x.owner ? <RefLink r={x.owner} /> : undefined },
            { label: "Messages", value: String(x.messages.length) },
          ]}
        >
          <section className="section" aria-labelledby="cm-title">
            <h2 className="section-title" id="cm-title">
              Messages <span className="count">{x.messages.length}</span>
            </h2>
            <RefChips refs={x.messages} max={60} empty="It transports no message." />
          </section>
          <div className="grid grid--2 section">
            <section className="card" aria-labelledby="cp-title">
              <h2 className="section-title" id="cp-title">
                Producers <span className="count">{x.producers.length}</span>
              </h2>
              <RefChips refs={x.producers} max={40} empty="No producer." />
            </section>
            <section className="card" aria-labelledby="cc-title">
              <h2 className="section-title" id="cc-title">
                Consumers <span className="count">{x.consumers.length}</span>
              </h2>
              <RefChips refs={x.consumers} max={40} empty="No consumer." />
            </section>
          </div>
        </ResourcePage>
      )}
    </Async>
  );
}

// ---------- entities ----------
export function EntitiesIndex() {
  const e = useApi<EntityList>("/v1/entities");
  const f = useUrlFilter(["q"]);
  const q = f.get("q").toLowerCase();
  const rows = useMemo(() => (e.data?.items ?? []).filter((x) => !q || x.id.includes(q)), [e.data, q]);
  const { rows: page, pager } = usePaged(rows, 50);
  return (
    <>
      <PageHeader eyebrow="Catalog" title="Entities" sub="Aggregates and entities named by the CloudEvents types (com.<org>.<domain>.<system>.<entity>.<Event>), with the messages about them." />
      <div className="filters">
        <label className="field field--grow">
          <span>Filter</span>
          <input className="input" value={f.get("q")} placeholder="Entity or system" onChange={(ev) => f.set("q", ev.target.value)} />
        </label>
        <span className="filters__meta">{e.data ? `${rows.length} of ${e.data.items.length}` : ""}</span>
      </div>
      <Async state={e} skeleton="table">
        {() => (
          <>
            <div className="card card--flush">
              <div className="tbl-wrap">
                <table className="tbl">
                  <caption className="sr">Entities</caption>
                  <thead>
                    <tr>
                      <th>Entity</th>
                      <th>System</th>
                      <th className="hide-sm">Domain</th>
                      <th className="num">Messages</th>
                    </tr>
                  </thead>
                  <tbody>
                    {page.map((x) => (
                      <tr key={x.id}>
                        <td>
                          <RefLink r={{ type: "entity", id: x.id, name: x.name }} />
                          <AskButton r={{ type: "entity", id: x.id, name: x.name }} className="askbtn--row" />
                          <span className="sub mono">{x.id}</span>
                        </td>
                        <td>
                          <RefLink r={x.system} />
                        </td>
                        <td className="hide-sm">
                          <DomainChip r={x.domain} />
                        </td>
                        <td className="num">
                          <Num n={x.messages.length} />
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
            <Pager label="Entities" {...pager} />
          </>
        )}
      </Async>
    </>
  );
}

export function EntityPage() {
  const { id = "" } = useParams();
  const e = useApi<Entity>(`/v1/entities/${encodeURIComponent(id)}`);
  return (
    <Async state={e} skeleton="page">
      {(x) => (
        <ResourcePage
          type="entity"
          id={x.id}
          name={x.name}
          summary={`An entity of ${x.system.name}, named by ${x.messages.length} message${x.messages.length === 1 ? "" : "s"}.`}
          quick={[
            { label: "System", value: <RefLink r={x.system} /> },
            { label: "Domain", value: <DomainChip r={x.domain} /> },
            { label: "Messages", value: String(x.messages.length) },
          ]}
        >
          <section className="section" aria-labelledby="em-title">
            <h2 className="section-title" id="em-title">
              Messages about it <span className="count">{x.messages.length}</span>
            </h2>
            <RefChips refs={x.messages} max={80} />
          </section>
        </ResourcePage>
      )}
    </Async>
  );
}

// ---------- owners ----------
function OwnerCard({ o }: { o: Owner }) {
  return (
    <article className="card ocard">
      <h2>
        <RefLink r={{ type: o.type, id: o.id, name: o.name }} />
        <AskButton r={{ type: o.type, id: o.id, name: o.name }} />
      </h2>
      <p className="muted">
        {o.type === "team" ? "Team" : "User"}
        {o.role ? ` · ${o.role}` : ""}
      </p>
      {o.email && <p className="mono">{o.email}</p>}
      {o.members && o.members.length > 0 && <RefChips refs={o.members} />}
    </article>
  );
}

export function OwnersIndex() {
  const o = useApi<OwnerList>("/v1/owners");
  return (
    <>
      <PageHeader eyebrow="Catalog" title="Owners" sub="Users and teams from the catalog's users/ and teams/, owners of domains, systems, services and messages." />
      <Async state={o} skeleton="table">
        {(list) => (
          <>
            {(["team", "user"] as const).map((t) => {
              const xs = list.items.filter((x) => x.type === t);
              return (
                <section key={t} className="section" aria-labelledby={`own-${t}`}>
                  <h2 className="section-title" id={`own-${t}`}>
                    {t === "team" ? "Teams" : "Users"} <span className="count">{xs.length}</span>
                  </h2>
                  {xs.length ? (
                    <div className="grid grid--3">
                      {xs.map((x) => (
                        <OwnerCard key={x.id} o={x} />
                      ))}
                    </div>
                  ) : (
                    <p className="muted">{t === "team" ? "The catalog defines no teams yet (teams/*.mdx)." : "No users."}</p>
                  )}
                </section>
              );
            })}
          </>
        )}
      </Async>
    </>
  );
}

export function OwnerPage() {
  const { id = "" } = useParams();
  const o = useApi<Owner>(`/v1/owners/${encodeURIComponent(id)}`);
  return (
    <Async state={o} skeleton="page">
      {(x) => (
        <ResourcePage
          type={x.type}
          id={x.id}
          name={x.name}
          summary={x.role}
          quick={[
            { label: "Type", value: x.type },
            { label: "Role", value: x.role },
            { label: "Email", value: x.email ? <a href={`mailto:${x.email}`}>{x.email}</a> : undefined },
            { label: "Slack", value: x.slack },
            { label: "Members", value: x.members?.length ? <RefChips refs={x.members} /> : undefined },
          ]}
        >
          <p className="muted">What {x.name} owns is on the Resources tab (Owns rows); the teams lens of the architecture graph draws the footprint.</p>
        </ResourcePage>
      )}
    </Async>
  );
}
