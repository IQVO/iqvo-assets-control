import { useState } from "react";
import { useParams } from "react-router-dom";
import { useApi } from "../api/hooks";
import type { EventDetail as Detail } from "../api/types";
import { IconCopy } from "../components/Icons";
import { RelationList } from "../components/Relations";
import { appPath, Async, DomainChip, impactPath, PageHeader, SLink } from "../components/ui";

type Schema = { type?: string | string[]; properties?: Record<string, Schema>; required?: string[]; items?: Schema; allOf?: Schema[]; oneOf?: Schema[]; anyOf?: Schema[]; description?: string; const?: unknown; enum?: unknown[]; format?: string; $ref?: string };

function typeOf(s: Schema): string {
  if (s.$ref) return `→ ${s.$ref.split("/").pop()}`;
  if (s.const !== undefined) return `= ${JSON.stringify(s.const)}`;
  if (s.enum) return `enum(${s.enum.slice(0, 5).map((x) => JSON.stringify(x)).join("|")}${s.enum.length > 5 ? "|…" : ""})`;
  const t = Array.isArray(s.type) ? s.type.join("|") : s.type;
  if (t === "array" && s.items) return `${typeOf(s.items)}[]`;
  return [t ?? (s.properties ? "object" : ""), s.format ? `(${s.format})` : ""].join("");
}

function flatten(s: Schema): Schema {
  if (!s.allOf) return s;
  const parts = s.allOf.map(flatten);
  return {
    ...s,
    allOf: undefined,
    type: "object",
    properties: Object.assign({}, ...parts.map((p) => p.properties ?? {}), s.properties ?? {}),
    required: [...new Set(parts.flatMap((p) => p.required ?? []).concat(s.required ?? []))],
  };
}

function SchemaTree({ schema, depth = 0 }: { schema: Schema; depth?: number }) {
  const s = flatten(schema);
  const props = s.properties ?? (s.items ? flatten(s.items).properties : undefined);
  if (!props || depth > 5) return null;
  const req = new Set(s.required ?? (s.items ? flatten(s.items).required : []) ?? []);
  return (
    <ul>
      {Object.entries(props).map(([name, p]) => {
        const f = flatten(p);
        return (
          <li key={name}>
            <span className="schema__name">{name}</span>
            <span className="schema__type">{typeOf(f)}</span>
            {req.has(name) && <span className="schema__req">required</span>}
            {f.description && <span className="schema__desc">{f.description}</span>}
            <SchemaTree schema={f} depth={depth + 1} />
          </li>
        );
      })}
    </ul>
  );
}

export default function EventDetail() {
  const { type = "" } = useParams();
  const ev = useApi<Detail>(`/v1/events/${encodeURIComponent(type)}`);
  const [raw, setRaw] = useState(false);
  const [copied, setCopied] = useState(false);
  return (
    <Async state={ev} rows={8}>
      {(e) => {
        const provOf = new Map<string, string[]>();
        for (const r of e.subscriptions) provOf.set(r.to, [...new Set([...(provOf.get(r.to) ?? []), r.provenance])]);
        return (
          <>
            <PageHeader
              eyebrow={
                <>
                  <SLink to="/events">Events</SLink> <span aria-hidden="true">/</span> <span>{e.entity}</span>
                </>
              }
              title={e.name}
              sub={e.summary}
              actions={
                <>
                  <SLink className="btn btn--solid" to={impactPath(`event:${e.type}`)}>
                    Impact analysis
                  </SLink>
                  <SLink className="btn btn--ghost" to={`/graph?g=event&focus=${encodeURIComponent(`event:${e.type}`)}&depth=1`}>
                    Open in graph
                  </SLink>
                </>
              }
            />
            <div className="chips section-title">
              <code>{e.type}</code>
              <button
                type="button"
                className="btn btn--ghost btn--sm"
                onClick={() => {
                  void navigator.clipboard?.writeText(e.type).then(() => setCopied(true));
                }}
              >
                <IconCopy /> {copied ? "Copied" : "Copy type"}
              </button>
              <DomainChip id={e.domainId} />
              <span className="chip">{e.stream}</span>
              {e.version && <span className="chip chip--mono">spec v{e.version}</span>}
            </div>

            <section className="dark flow" aria-label="Producer, channel and consumers">
              <div className="flow__col">
                <SLink className="flow__node" to={appPath(e.producerId)}>
                  <small>producer</small>
                  <b>{e.producerId}</b>
                </SLink>
              </div>
              <div className="flow__channel">
                <svg viewBox="0 0 120 14" aria-hidden="true">
                  <path d="M2 7h110" stroke="currentColor" strokeWidth="2" />
                  <path d="m108 2 8 5-8 5" fill="currentColor" />
                </svg>
                <span>{e.channel}</span>
              </div>
              <div className="flow__col">
                {e.consumerIds.length === 0 ? (
                  <div className={`flow__none${e.noConsumerReason ? "" : " flow__none--attn"}`}>{e.noConsumerReason ? "No consumer — reason recorded below." : "No consumer and no written reason (ORPHAN_EVENT)."}</div>
                ) : (
                  e.consumerIds.map((c) => {
                    const provs = provOf.get(c);
                    return (
                      <SLink key={c} className="flow__node" to={appPath(c)}>
                        <small>consumer{provs ? ` · ${provs.join(" + ")}` : ""}</small>
                        <b>{c}</b>
                      </SLink>
                    );
                  })
                )}
              </div>
            </section>

            {e.noConsumerReason && (
              <div className="inline-note section">
                <strong>No-consumer reason</strong>
                <span>{e.noConsumerReason}</span>
              </div>
            )}

            <div className="grid grid--2 section">
              <section className="card" aria-labelledby="schema-title">
                <div className="card__head">
                  <h2 id="schema-title">Payload schema</h2>
                  {e.schema && (
                    <button type="button" className="btn btn--ghost btn--sm" aria-pressed={raw} onClick={() => setRaw((r) => !r)}>
                      {raw ? "Tree" : "Raw JSON"}
                    </button>
                  )}
                </div>
                {!e.schema ? (
                  <p className="muted">The producer's AsyncAPI declares no payload schema for this type.</p>
                ) : raw ? (
                  // oxlint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- scrollable region must be keyboard reachable
                  <pre className="code" tabIndex={0} role="region" aria-label="Payload schema as JSON">
                    {JSON.stringify(e.schema, null, 2)}
                  </pre>
                ) : (
                  <div className="schema">
                    <SchemaTree schema={e.schema as Schema} />
                  </div>
                )}
              </section>
              <section className="card" aria-labelledby="desc-title">
                <div className="card__head">
                  <h2 id="desc-title">Description</h2>
                </div>
                {e.description ? <p>{e.description}</p> : <p className="muted">No description.</p>}
              </section>
            </div>

            <section className="section" aria-labelledby="subs-title">
              <h2 className="section-title" id="subs-title">
                Subscriptions <span className="count">{e.subscriptions.length}</span>
              </h2>
              <div className="card card--flush">
                <RelationList items={e.subscriptions} empty="No subscription relation carries this type." />
              </div>
            </section>
          </>
        );
      }}
    </Async>
  );
}
