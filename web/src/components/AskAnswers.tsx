// Renderers of the registry agent's answers (ADR 0015): a briefing, connection paths, integration options, an impact,
// search hits and capability matches, each as linked content (every element a router link). Shared by the Ask panel
// and the Agent console. Amber appears only on findings.
import type { ReactNode } from "react";
import type { Briefing, ConnectionPaths, DependencyMessage, DependencySummary, IntegrationOptions, Ref } from "../api/types";
import { byDistance, directionLabel, isMessageType, type AgentCapability, type AgentImpact, type AgentSearch, type SkillData } from "../lib/ask";
import { AUTHORITY_TITLE } from "../lib/agents";
import { typeLabel } from "../lib/format";
import { impactPath, refPath } from "../lib/paths";
import { RefChip, RefLink, SevBadge, SLink, TechTag, TypeBadge } from "./ui";
import "../styles/ask.css";

const enc = encodeURIComponent;
const SPEC_PAGE: Record<string, [string, string]> = { openapi: ["openapi", "OpenAPI"], asyncapi: ["asyncapi", "AsyncAPI"], mcp: ["mcp", "MCP"], a2a: ["agents", "A2A Agent Card"] };

function Authority({ level }: { level: string }) {
  const l = (["L1", "L2", "L3", "L4"].includes(level) ? level : "unknown") as keyof typeof AUTHORITY_TITLE;
  return (
    <span className={`auth auth--${l}`} title={AUTHORITY_TITLE[l]}>
      {l === "unknown" ? "undeclared" : l}
    </span>
  );
}

/** A message as a pill linking to its page. */
function MessagePill({ m }: { m: Ref | DependencyMessage }) {
  const to = refPath(m);
  const body = (
    <>
      <span className={`dot dot--${m.type}`} aria-hidden="true" />
      {m.name}
    </>
  );
  return to ? (
    <SLink to={to} className="apill" title={`${typeLabel(m.type)} ${m.id}`}>
      {body}
    </SLink>
  ) : (
    <span className="apill">{body}</span>
  );
}

function MessagePills({ messages, total }: { messages: (Ref | DependencyMessage)[]; total?: number }) {
  if (!messages.length) return <span className="muted">no message named</span>;
  const more = (total ?? messages.length) - messages.length;
  return (
    <span className="apills">
      {messages.map((m) => (
        <MessagePill key={`${m.type}:${m.id}`} m={m} />
      ))}
      {more > 0 && <span className="muted">+{more} more</span>}
    </span>
  );
}

function Section({ title, count, children, aside }: { title: string; count?: number; children: ReactNode; aside?: ReactNode }) {
  return (
    <section className="asec">
      <h4 className="asec__title">
        {title}
        {count !== undefined && <span className="asec__n">{count}</span>}
        {aside && <span className="asec__aside">{aside}</span>}
      </h4>
      {children}
    </section>
  );
}

function DependencyList({ rows, empty }: { rows: DependencySummary[]; empty: string }) {
  if (!rows.length) return <p className="muted asec__empty">{empty}</p>;
  return (
    <ul className="adeps">
      {rows.map((d) => (
        <li key={d.system.id} className="adep">
          <span className="adep__head">
            <RefLink r={d.system} className="adep__name" />
            <span className="adep__tech">
              {d.technologies.map((t) => (
                <TechTag key={t} t={t} />
              ))}
            </span>
          </span>
          <MessagePills messages={d.messages} total={d.messageCount} />
        </li>
      ))}
    </ul>
  );
}

const FACT_LINK: Record<string, (b: Briefing) => string | undefined> = {
  dependedOnBy: (b) => impactPath(`${b.subject.type}:${b.subject.id}`),
};

/** Facts by key, the last one of a repeated key winning (keys are meant to be unique). */
function uniqueFacts(facts: Briefing["facts"]): Briefing["facts"] {
  const m = new Map<string, Briefing["facts"][number]>();
  for (const f of facts) m.set(f.key, f);
  return [...m.values()];
}

export function BriefingView({ b }: { b: Briefing }) {
  const facts = uniqueFacts(b.facts);
  const message = isMessageType(b.subject.type);
  const sev = b.findings;
  const findings = sev.error + sev.warning + sev.info;
  const sys = b.system ?? (b.subject.type === "system" ? b.subject : undefined);
  return (
    <div className="brief">
      <p className="brief__summary">{b.summary}</p>
      <div className="brief__refs">
        {b.domain && <RefChip r={b.domain} />}
        {b.system && b.system.id !== b.subject.id && <RefChip r={b.system} />}
        {b.owners.map((o) => (
          <RefChip key={`${o.type}:${o.id}`} r={o} />
        ))}
      </div>
      {facts.length > 0 && (
        <ul className="afacts" aria-label="Key facts">
          {facts.map((f) => {
            const to = FACT_LINK[f.key]?.(b);
            const body = (
              <>
                <span className="afact__n">{typeof f.value === "number" ? f.value.toLocaleString("en") : f.value}</span>
                <span className="afact__l">{f.label}</span>
              </>
            );
            return (
              <li key={f.key} className="afact">
                {to ? <SLink to={to}>{body}</SLink> : body}
              </li>
            );
          })}
        </ul>
      )}
      <Section title={message ? "Produced by" : "Depends on"} count={b.upstream.length}>
        <DependencyList rows={b.upstream} empty={message ? "No producing system is known." : "It depends on no other system."} />
      </Section>
      <Section title={message ? "Consumed by" : "Depended on by"} count={b.downstream.length} aside={b.impact.dependents > 0 && <SLink to={impactPath(`${b.subject.type}:${b.subject.id}`)}>{b.impact.dependents} dependents within {b.impact.depth} hops</SLink>}>
        <DependencyList rows={b.downstream} empty={message ? "No system consumes it." : "No system depends on it."} />
      </Section>
      {findings > 0 && (
        <Section title="Findings" count={findings} aside={<SLink to={sys ? `/findings?system=${enc(sys.id)}` : "/findings"}>All findings</SLink>}>
          <p className="afind__counts">
            {sev.error > 0 && <span className="sev sev--error">{sev.error} error</span>}
            {sev.warning > 0 && <span className="sev sev--warning">{sev.warning} warning</span>}
            {sev.info > 0 && <span className="sev sev--info">{sev.info} info</span>}
          </p>
          <ul className="afind">
            {sev.top.map((f) => (
              <li key={f.id}>
                <SevBadge s={f.severity} />
                <span className="afind__msg">{f.message}</span>
                <RefLink r={f.subject} className="afind__subject" />
              </li>
            ))}
          </ul>
        </Section>
      )}
      {(b.appearsIn.flows.length > 0 || b.appearsIn.journeys.length > 0) && (
        <Section title="Appears in">
          <span className="chips">
            {b.appearsIn.journeys.map((r) => (
              <RefChip key={`j:${r.id}`} r={r} />
            ))}
            {b.appearsIn.flows.map((r) => (
              <RefChip key={`f:${r.id}`} r={r} />
            ))}
          </span>
        </Section>
      )}
      {b.specifications.length > 0 && sys && (
        <Section title="Specifications">
          <span className="chips">
            {b.specifications.map((k) => (
              <SLink key={k} className="chip" to={`/systems/${enc(sys.id)}/${SPEC_PAGE[k]?.[0] ?? k}`}>
                {SPEC_PAGE[k]?.[1] ?? k}
              </SLink>
            ))}
          </span>
        </Section>
      )}
    </div>
  );
}

export function PathsView({ p }: { p: ConnectionPaths }) {
  const paths = p.paths ?? [];
  return (
    <div className="apaths">
      <p className="brief__summary">{p.summary}</p>
      {(p.from.id !== p.fromSystem.id || p.to.id !== p.toSystem.id || paths.length === 0) && (
      <p className="apaths__ends">
        <RefChip r={p.from} />
        {p.from.id !== p.fromSystem.id && (
          <span className="muted">
            in <RefLink r={p.fromSystem} />
          </span>
        )}
        <span aria-hidden="true" className="apaths__to">
          ⇢
        </span>
        <RefChip r={p.to} />
        {p.to.id !== p.toSystem.id && (
          <span className="muted">
            in <RefLink r={p.toSystem} />
          </span>
        )}
      </p>
      )}
      {paths.map((path, i) => (
        <section key={i} className={`apath apath--${path.kind}`} aria-label={`Path ${i + 1}: ${path.length} hop${path.length === 1 ? "" : "s"}`}>
          <h4 className="asec__title">
            {path.kind === "dependency" ? "Dependency chain" : "Related through shared neighbours"}
            <span className="asec__n">
              {path.length} hop{path.length === 1 ? "" : "s"}
            </span>
          </h4>
          <ol className="ahops">
            <li className="ahop__node">
              <RefLink r={path.hops[0]?.from ?? p.fromSystem} />
            </li>
            {path.hops.map((h, j) => (
              <li key={j} className="ahop">
                <div className={`ahop__edge ahop__edge--${h.direction}`}>
                  <span className="ahop__arrow" aria-hidden="true">
                    {h.direction === "depends-on" ? "↓" : "↑"}
                  </span>
                  <span className="ahop__dir">{directionLabel(h.direction)}</span>
                  <span className="adep__tech">
                    {h.technologies.map((t) => (
                      <TechTag key={t} t={t} />
                    ))}
                  </span>
                  <MessagePills messages={h.messages} total={h.messageCount} />
                </div>
                <div className="ahop__node">
                  <RefLink r={h.to} />
                </div>
              </li>
            ))}
          </ol>
        </section>
      ))}
    </div>
  );
}

export function IntegrationView({ x }: { x: IntegrationOptions }) {
  return (
    <div className="aint">
      <p className="brief__summary">{x.summary}</p>
      {x.existing && x.consumer && (
        <p className="aint__existing">
          <RefLink r={x.consumer} /> already depends on <RefLink r={x.provider} />{" "}
          {x.existing.technologies.map((t) => (
            <TechTag key={t} t={t} />
          ))}{" "}
          <MessagePills messages={x.existing.messages} total={x.existing.messageCount} />
        </p>
      )}
      {x.recommendations.length > 0 && (
        <Section title="Recommendations">
          <ul className="arecs">
            {x.recommendations.map((r) => (
              <li key={r}>{r}</li>
            ))}
          </ul>
        </Section>
      )}
      <Section title="Events it publishes" count={x.events.length}>
        {x.events.length ? (
          <ul className="arows">
            {x.events.map((e) => (
              <li key={e.message.id} className="arow">
                <span className="arow__head">
                  <MessagePill m={e.message} />
                  <span className="muted">
                    {e.consumers} consumer{e.consumers === 1 ? "" : "s"}
                  </span>
                  {e.consumedByConsumer && <span className="atag">already consumed</span>}
                  {e.channels.map((c) => (
                    <RefLink key={c.id} r={c} mono className="arow__chan" />
                  ))}
                </span>
                {e.summary && <span className="arow__sub">{e.summary}</span>}
              </li>
            ))}
          </ul>
        ) : (
          <p className="muted asec__empty">It publishes no event.</p>
        )}
      </Section>
      <Section title="Operations it offers" count={x.operations.length}>
        {x.operations.length ? (
          <ul className="arows arows--cols">
            {x.operations.map((o) => (
              <li key={o.message.id} className="arow arow__head">
                <MessagePill m={o.message} />
                <TechTag t={o.technology} />
                {o.usedByConsumer && <span className="atag">already called</span>}
              </li>
            ))}
          </ul>
        ) : (
          <p className="muted asec__empty">It offers no command or query.</p>
        )}
      </Section>
      <Section title="Agent tools and skills" count={x.agentSurfaces.length}>
        {x.agentSurfaces.length ? (
          <ul className="arows arows--cols">
            {x.agentSurfaces.map((s) => (
              <li key={s.id} className="arow arow__head">
                <span className="mono arow__name">{s.name}</span>
                <span className="muted">{s.kind === "a2a-skill" ? "A2A skill" : "MCP tool"}</span>
                <Authority level={s.authority} />
              </li>
            ))}
          </ul>
        ) : (
          <p className="muted asec__empty">It exposes no MCP tool or A2A skill.</p>
        )}
        {x.agentSurfaces.some((s) => s.kind === "a2a-skill") && (
          <p className="asec__more">
            <SLink to={`/agents/${enc(x.provider.id)}`}>Talk to its agent</SLink>
          </p>
        )}
      </Section>
    </div>
  );
}

const refOfKey = (key: string, name?: string): Ref => {
  const i = key.indexOf(":");
  return { type: key.slice(0, i) as Ref["type"], id: key.slice(i + 1), name: name ?? key.slice(i + 1) };
};

export function ImpactView({ x }: { x: AgentImpact }) {
  const rows = x.affected ?? [];
  const names = new Map(rows.map((a) => [`${a.type}:${a.id}`, a.name]));
  return (
    <div className="aimpact">
      <p className="brief__summary">
        {rows.length ? `${rows.length} element${rows.length === 1 ? "" : "s"} depend on it within ${x.depth} hops.` : `Nothing depends on it within ${x.depth} hops.`}{" "}
        <SLink to={`${impactPath(x.target)}&depth=${x.depth}`}>Open the impact page</SLink>
      </p>
      {byDistance(rows).map(([d, group]) => (
        <Section key={d} title={d === 1 ? "Directly" : `${d} hops away`} count={group.length}>
          <ul className="arows">
            {group.map((a) => (
              <li key={`${a.type}:${a.id}`} className="arow arow__head">
                <RefChip r={{ type: a.type as Ref["type"], id: a.id, name: a.name }} />
                {a.technologies.map((t) => (
                  <TechTag key={t} t={t} />
                ))}
                {a.path.length > 2 && (
                  <span className="muted arow__via">
                    via{" "}
                    {a.path.slice(1, -1).map((k, i) => (
                      <span key={k}>
                        {i > 0 && ", "}
                        <RefLink r={refOfKey(k, names.get(k))} />
                      </span>
                    ))}
                  </span>
                )}
              </li>
            ))}
          </ul>
        </Section>
      ))}
    </div>
  );
}

export function SearchView({ x }: { x: AgentSearch }) {
  const hits = x.hits ?? [];
  return (
    <div className="asearch">
      <p className="brief__summary">
        {hits.length ? `${x.total} match${x.total === 1 ? "" : "es"} for “${x.query}”${x.total > hits.length ? `, the first ${hits.length} shown` : ""}.` : `Nothing in the catalog matches “${x.query}”.`}
      </p>
      {hits.length > 0 && (
        <ul className="arows">
          {hits.map((h) => (
            <li key={`${h.type}:${h.id}`} className="arow arow__head">
              <TypeBadge type={h.type} />
              <RefLink r={{ type: h.type as Ref["type"], id: h.id, name: h.label }} className="arow__name" />
              {h.systemId && h.systemId !== h.id && (
                <span className="muted">
                  in <RefLink r={{ type: "system", id: h.systemId, name: h.systemId }} />
                </span>
              )}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

export function CapabilityView({ x }: { x: AgentCapability }) {
  const rows = x.matches ?? [];
  return (
    <div className="acap">
      <p className="brief__summary">{rows.length ? `${x.total} agent tool${x.total === 1 ? "" : "s"} and skill${x.total === 1 ? "" : "s"} match “${x.query}”${x.total > rows.length ? `, the best ${rows.length} shown` : ""}.` : `No MCP tool or A2A skill matches “${x.query}”.`}</p>
      {rows.length > 0 && (
        <ul className="arows">
          {rows.map((m) => (
            <li key={m.id} className="arow">
              <span className="arow__head">
                <span className="mono arow__name">{m.name}</span>
                <span className="muted">{m.kind === "a2a-skill" ? "A2A skill" : "MCP tool"}</span>
                <Authority level={m.authority} />
                <RefLink r={{ type: "system", id: m.system, name: m.system }} />
                {m.kind === "a2a-skill" && <SLink to={`/agents/${enc(m.system)}`}>console</SLink>}
              </span>
              {m.description && <span className="arow__sub clamp">{m.description}</span>}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

/** The rich view of a registry-agent answer. */
export function SkillDataView({ d }: { d: SkillData }) {
  switch (d.kind) {
    case "briefing":
      return <BriefingView b={d.value} />;
    case "paths":
      return <PathsView p={d.value} />;
    case "integration":
      return <IntegrationView x={d.value} />;
    case "impact":
      return <ImpactView x={d.value} />;
    case "search":
      return <SearchView x={d.value} />;
    case "capability":
      return <CapabilityView x={d.value} />;
  }
}
