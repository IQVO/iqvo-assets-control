import { useMemo, useState } from "react";
import { useParams, useSearchParams } from "react-router-dom";
import { useApi } from "../api/hooks";
import type { Message, MessageKind, MessageList, Ref } from "../api/types";
import { ResourcePage } from "../components/ResourcePage";
import { Async, DomainChip, Empty, Num, PageHeader, Pager, RefChips, RefLink, SLink, TypeBadge, usePaged } from "../components/ui";
import { shortType, typeLabel } from "../lib/format";
import { refPath, specLabel, specPath } from "../lib/paths";
import { DomainSelect, useUrlFilter } from "./Systems";
import { AskButton } from "../components/AskButton";

const SUB: Record<MessageKind, string> = {
  event: "Immutable facts: CloudEvents types published on Kafka channels. The id is the CloudEvents type.",
  command: "Intent that can be rejected: REST writes (POST/PUT/PATCH/DELETE), MCP tools and A2A skills that change state.",
  query: "Requests for information: REST reads (GET/HEAD/OPTIONS) and read-only MCP tools and A2A skills.",
};

export function MessagesIndex({ kind }: { kind: MessageKind }) {
  const f = useUrlFilter(["q", "domain", "system"]);
  const m = useApi<MessageList>("/v1/messages", { kind, domain: f.get("domain"), system: f.get("system"), q: f.get("q") });
  const { rows, pager } = usePaged(m.data?.items ?? [], 50);
  return (
    <>
      <PageHeader eyebrow="Messages" title={typeLabel(kind, true)} sub={SUB[kind]} />
      <div className="filters">
        <label className="field field--grow">
          <span>Filter</span>
          <input className="input" value={f.get("q")} placeholder="Name, id or summary" onChange={(e) => f.set("q", e.target.value)} />
        </label>
        <DomainSelect value={f.get("domain")} onChange={(v) => f.set("domain", v)} />
        {f.get("system") && (
          <span className="chip">
            system {f.get("system")}
            <button type="button" className="linkbtn" onClick={() => f.set("system", "")} aria-label="Clear the system filter">
              ×
            </button>
          </span>
        )}
        <span className="filters__meta">{m.data ? `${m.data.items.length.toLocaleString("en")} ${typeLabel(kind, true).toLowerCase()}` : ""}</span>
      </div>
      <Async state={m} skeleton="table">
        {(list) =>
          list.items.length ? (
            <>
              <div className="card card--flush">
                <div className="tbl-wrap">
                  <table className="tbl">
                    <caption className="sr">{typeLabel(kind, true)}</caption>
                    <thead>
                      <tr>
                        <th>{typeLabel(kind)}</th>
                        <th className="hide-sm">System</th>
                        <th className="hide-md">{kind === "event" ? "Channel" : "Operation"}</th>
                        <th className="num">Producers</th>
                        <th className="num">Consumers</th>
                      </tr>
                    </thead>
                    <tbody>
                      {rows.map((x) => (
                        <tr key={x.id}>
                          <td>
                            <RefLink r={{ type: x.kind, id: x.id, name: x.name }} />
                            <AskButton r={{ type: x.kind, id: x.id, name: x.name }} className="askbtn--row" />
                            {x.catalogKind && x.catalogKind !== x.kind && <span className="chip chip--note" title={`The catalog files it as a ${x.catalogKind}`}>catalog: {x.catalogKind}</span>}
                            <span className="sub mono">{kind === "event" ? shortType(x.id) : x.id}</span>
                          </td>
                          <td className="hide-sm">
                            <RefLink r={x.system} />
                            <span className="sub">{x.service.name}</span>
                          </td>
                          <td className="hide-md">
                            {x.http ? (
                              <span className="http">
                                <span className={`method method--${x.http.method}`}>{x.http.method}</span> <span className="mono">{x.http.path}</span>
                              </span>
                            ) : x.channels.length ? (
                              x.channels.map((c) => <RefLink key={c.id} r={c} mono />)
                            ) : (
                              <span className="zero">—</span>
                            )}
                          </td>
                          <td className="num">
                            <Num n={x.producers.length} />
                          </td>
                          <td className={`num${kind === "event" && !x.consumers.length ? (x.noConsumerReason ? " muted" : " attn-text") : ""}`} title={x.noConsumerReason}>
                            <Num n={x.consumers.length} />
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </div>
              <Pager label={typeLabel(kind, true)} {...pager} />
            </>
          ) : (
            <Empty title={`No ${typeLabel(kind, true).toLowerCase()} match`}>Clear a filter to see more.</Empty>
          )
        }
      </Async>
    </>
  );
}

function Column({ title, refs, none }: { title: string; refs: Ref[]; none: string }) {
  return (
    <div className="flowcol">
      <h3>{title}</h3>
      {refs.length ? (
        refs.map((r) => {
          const to = refPath(r);
          return to ? (
            <SLink key={`${r.type}:${r.id}`} to={to} className="flownode">
              <b>{r.name}</b>
              <small>
                {typeLabel(r.type)} · {r.id}
              </small>
            </SLink>
          ) : (
            <span key={r.id} className="flownode">
              <b>{r.name}</b>
            </span>
          );
        })
      ) : (
        <p className="flownone">{none}</p>
      )}
    </div>
  );
}

type JsonSchema = { type?: string | string[]; properties?: Record<string, JsonSchema>; required?: string[]; items?: JsonSchema; description?: string; enum?: unknown[]; const?: unknown; format?: string; $ref?: string };

function SchemaTree({ s, depth = 0 }: { s: JsonSchema; depth?: number }) {
  const props = s.properties ?? s.items?.properties;
  if (!props || depth > 5) return null;
  const req = new Set(s.required ?? s.items?.required ?? []);
  return (
    <ul>
      {Object.entries(props).map(([k, v]) => (
        <li key={k}>
          <span className="schema__name">{k}</span>
          <span className="schema__type">{v.$ref ? v.$ref.split("/").pop() : [v.type].flat().join(" | ") || "object"}{v.format ? ` (${v.format})` : ""}{v.items?.type ? `<${String(v.items.type)}>` : ""}</span>
          {req.has(k) && <span className="schema__req">required</span>}
          {v.const !== undefined && <span className="schema__desc">= {String(v.const)}</span>}
          {v.enum && <span className="schema__desc">one of {v.enum.map(String).join(", ")}</span>}
          {v.description && <span className="schema__desc">{v.description}</span>}
          <SchemaTree s={v} depth={depth + 1} />
        </li>
      ))}
    </ul>
  );
}

function Schema({ schema }: { schema?: Record<string, unknown> }) {
  const [raw, setRaw] = useState(false);
  if (!schema) return <p className="muted">No schema in this snapshot (the catalog and the specs carry none for this message).</p>;
  const tree = schema as JsonSchema;
  const hasTree = !!(tree.properties || tree.items?.properties);
  return (
    <div className="card">
      <div className="card__head">
        <h3>Payload schema</h3>
        {hasTree && (
          <button type="button" className="btn btn--ghost btn--sm" aria-pressed={raw} onClick={() => setRaw((r) => !r)}>
            {raw ? "Tree" : "Raw JSON"}
          </button>
        )}
      </div>
      {hasTree && !raw ? (
        <div className="schema">
          <SchemaTree s={tree} />
        </div>
      ) : (
        <pre className="code">{JSON.stringify(schema, null, 2)}</pre>
      )}
    </div>
  );
}

/** The contract a message is defined in: the specification document, where in it, and a link
 * to the rendered specification page of the system. */
function Contract({ x }: { x: Message }) {
  const s = x.spec;
  if (!s) {
    return x.http ? (
      <p className="httpop">
        <span className={`method method--${x.http.method}`}>{x.http.method}</span> <span className="mono">{x.http.path}</span> <span className="muted">operationId</span>{" "}
        <span className="mono">{x.http.operationId}</span>
      </p>
    ) : null;
  }
  const label = specLabel(s.kind);
  const locator = s.kind.startsWith("mcp") ? "tool" : s.kind === "a2a-agent-card" ? "skill" : "message";
  return (
    <section className="card contract" aria-label="Contract">
      <div className="contract__row">
        <span className="chip">{label}</span>
        <span className="mono contract__path">{s.path}</span>
        <span
          className="chip chip--note"
          title={s.source === "bundle" ? `The declared document of the System Assets bundle of ${s.repository}` : `The copy of ${s.repository} the ecosystem's EventCatalog carries`}
        >
          {s.source === "bundle" ? "declared bundle" : "ecosystem copy"}
        </span>
        <SLink to={specPath(x.system.id, s)} className="contract__open">
          Open the {label} specification →
        </SLink>
      </div>
      {x.http ? (
        <p className="httpop">
          <span className={`method method--${x.http.method}`}>{x.http.method}</span> <span className="mono">{x.http.path}</span> <span className="muted">operationId</span>{" "}
          <span className="mono">{x.http.operationId}</span>
        </p>
      ) : (
        <p className="contract__loc">
          <span className="muted">{locator}</span> <span className="mono">{x.name}</span>
        </p>
      )}
    </section>
  );
}

export default function MessagePage() {
  const { id = "" } = useParams();
  const [sp, setSp] = useSearchParams();
  const version = sp.get("version") ?? undefined;
  const m = useApi<Message>(`/v1/messages/${encodeURIComponent(id)}`, { version });
  const flowRefs = useMemo(() => m.data?.flows ?? [], [m.data]);
  return (
    <Async state={m} skeleton="page">
      {(x) => (
        <ResourcePage
          type={x.kind}
          id={x.id}
          name={x.name}
          version={version ?? x.version}
          versions={x.versions}
          onVersion={(v) => {
            const next = new URLSearchParams(sp);
            if (v === x.versions[x.versions.length - 1]) next.delete("version");
            else next.set("version", v);
            setSp(next);
          }}
          owners={x.owners}
          summary={x.summary}
          description={x.description}
          splitDescriptionText
          system={x.system.id}
          catalogUrl={x.catalogUrl}
          stats={[
            { label: "Producers", value: x.producers.length },
            { label: "Consumers", value: x.consumers.length, attn: x.kind === "event" && !x.consumers.length && !x.noConsumerReason },
            { label: "Channels", value: x.channels.length },
            { label: "Triggers", value: x.triggers.length },
            { label: "Flows", value: flowRefs.length },
          ]}
          quick={[
            { label: "Kind", value: x.catalogKind && x.catalogKind !== x.kind ? `${x.kind} (the catalog files it as a ${x.catalogKind})` : x.kind },
            { label: "Catalog id", value: x.catalogId && x.catalogId !== x.id ? <span className="mono">{x.catalogId}</span> : undefined },
            { label: "Domain", value: <DomainChip r={x.domain} /> },
            { label: "System", value: <RefLink r={x.system} /> },
            { label: "Service", value: <RefLink r={x.service} /> },
            // ADR 0009: the service's interface that owns the message (`facility-layout-api` for a REST query)
            { label: "Interface", value: x.interface ? <span className="mono">{x.interface}</span> : undefined },
            { label: "Entity", value: x.entity ? <RefLink r={x.entity} /> : undefined },
            { label: "Stream", value: x.stream },
            { label: "Channels", value: x.channels.length ? <RefChips refs={x.channels} /> : undefined },
            { label: "Versions", value: x.versions.length > 1 ? x.versions.join(", ") : undefined },
          ]}
        >
          <Contract x={x} />
          <section className="dark msgflow" aria-label="Producers, channels and consumers">
            <Column title="Producers" refs={x.producers} none="No producer in the snapshot." />
            <div className="flowmid">
              <TypeBadge type={x.kind} />
              <b>{x.name}</b>
              {x.channels.map((c) => (
                <SLink key={c.id} to={refPath(c)!} className="flowchan mono">
                  {c.name}
                </SLink>
              ))}
              <svg viewBox="0 0 120 14" aria-hidden="true" className={`flowarrow flowarrow--${x.kind === "event" ? "event" : "rest"}`}>
                <path d="M0 7h110" className="flowarrow__line" />
                <path d="M106 1l8 6-8 6z" className="flowarrow__head" />
              </svg>
              <span className="flowkind">{x.kind === "event" ? "asynchronous · consumers subscribe" : "synchronous · a REST call"}</span>
            </div>
            <Column title="Consumers" refs={x.consumers} none={x.kind === "event" ? (x.noConsumerReason ? "No consumer, on purpose." : "No consumer: nobody subscribes.") : "Nobody calls it."} />
          </section>
          {x.kind === "event" && !x.consumers.length && (
            <p className={`inline-note${x.noConsumerReason ? "" : " inline-note--attn"}`}>
              <strong>{x.noConsumerReason ? "No consumer reason" : "Orphan event"}</strong>
              <span>{x.noConsumerReason ?? "No system consumes this event and no x-no-consumer-reason explains why."}</span>
            </p>
          )}
          {x.kind === "command" && !x.triggers.length && x.noEventReason && (
            <p className="inline-note">
              <strong>No event, on purpose</strong>
              <span>{x.noEventReason}</span>
            </p>
          )}
          <div className="grid grid--2 section">
            <section className="card" aria-labelledby="trg-title">
              <h2 className="section-title" id="trg-title">
                Triggers <span className="count">{x.triggers.length}</span>
              </h2>
              <RefChips refs={x.triggers} empty="Triggers nothing." />
            </section>
            <section className="card" aria-labelledby="trgby-title">
              <h2 className="section-title" id="trgby-title">
                Triggered by <span className="count">{x.triggeredBy.length}</span>
              </h2>
              <RefChips refs={x.triggeredBy} empty="Nothing triggers it." />
            </section>
          </div>
          <section className="section" aria-labelledby="mflows-title">
            <h2 className="section-title" id="mflows-title">
              Flows it appears in <span className="count">{flowRefs.length}</span>
            </h2>
            <RefChips refs={flowRefs} max={30} empty="It appears in no flow." />
          </section>
          <section className="section" aria-labelledby="schema-title">
            <h2 className="section-title" id="schema-title">
              Schema
            </h2>
            <Schema schema={x.schema} />
          </section>
        </ResourcePage>
      )}
    </Async>
  );
}
