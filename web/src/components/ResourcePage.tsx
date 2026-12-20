// The resource page layout shared by every catalog resource, after
// EventCatalog's docs pages: a header (type badge, name, version picker,
// owners, badges), the summary, a row of key counts, Overview and Resources
// tabs, and a Quick Reference sidebar with the links (catalog page, Resources,
// architecture graph, impact).
//
// Layout (container queries on .rpage, so it follows the space the page really
// has, not the viewport): wide, the quick reference is a sticky column next to
// the content from the top; mid-width, a `wide` block (the system context map)
// takes the full row and the quick reference sits next to the rest; narrow, one
// column with the quick reference first as a compact grid.
import { lazy, Suspense, type ReactNode } from "react";
import { useSearchParams } from "react-router-dom";
import type { Ref } from "../api/types";
import { typeLabel } from "../lib/format";
import { catalogHref, graphPath, impactPath, lensFor } from "../lib/paths";
import { IconExternal } from "./Icons";
import { codeRuns, splitDescription } from "../lib/description";
import { ResourcesTable } from "./ResourcesTable";
import { DecisionRefs } from "./DecisionBits";
import { RefChips, SLink, TypeBadge } from "./ui";
import { AskButton } from "./AskButton";

const EmbeddedGraph = lazy(() => import("./EmbeddedGraph"));

export type QuickRef = { label: string; value: ReactNode };
/** A key count under the title (links to where the count comes from). */
export type PageStat = { label: string; value: number | string; to?: string; attn?: boolean };

const IMPACT_TYPES = ["system", "service", "event", "command", "query", "channel"];
const GRAPH_TYPES = ["domain", "subdomain", "system", "service", "event", "command", "query", "channel", "user", "team"];

/** The event storming view of a resource: a system's board, an event on the wall, a domain's wall. */
function stormLink(type: string, id: string): string | undefined {
  const enc = encodeURIComponent;
  if (type === "system") return `/event-storming/systems/${enc(id)}`;
  if (type === "event") return `/event-storming?level=events&focus=${enc(id)}`;
  if (type === "domain" || type === "subdomain") return `/event-storming?domain=${enc(id)}`;
  return undefined;
}

function Runs({ text }: { text: string }) {
  return (
    <>
      {codeRuns(text).map((r, i) => (r.code ? <code key={i} className="mono">{r.text}</code> : <span key={i}>{r.text}</span>))}
    </>
  );
}

/** Business sentences up front; the implementation detail (Kafka key, payload fields, outbox, migrations, ADRs) folded below. */
export function SplitDesc({ text, system }: { text: string; system?: string }) {
  const d = splitDescription(text);
  const hasTech = d.technical.length > 0 || d.decisions.length > 0;
  return (
    <div className="rdesc rsplit">
      <p>
        <Runs text={d.business.join(" ")} />
      </p>
      {hasTech && (
        <details className="rsplit__tech">
          <summary>Technical details</summary>
          {d.technical.length > 0 && (
            <ul>
              {d.technical.map((t) => (
                <li key={t}>
                  <Runs text={t} />
                </li>
              ))}
            </ul>
          )}
          {d.decisions.length > 0 && (
            <p className="muted">
              Decision records: <DecisionRefs texts={d.decisions} system={system} />
            </p>
          )}
        </details>
      )}
    </div>
  );
}

export function ResourcePage({
  type,
  id,
  name,
  version,
  versions,
  onVersion,
  kind,
  owners,
  badges,
  summary,
  description,
  splitDescriptionText = false,
  system,
  quick,
  catalogUrl,
  graph = true,
  aside,
  stats,
  wide,
  nav,
  children,
}: {
  type: string;
  id: string;
  name: string;
  version?: string;
  versions?: string[];
  onVersion?: (v: string) => void;
  kind?: ReactNode;
  owners?: Ref[];
  badges?: string[];
  summary?: string;
  description?: string;
  /** Show the description as business text plus collapsed technical details (messages). */
  splitDescriptionText?: boolean;
  /** The system whose decision records the description's ADR references resolve against. */
  system?: string;
  quick: QuickRef[];
  catalogUrl?: string;
  graph?: boolean;
  aside?: ReactNode;
  stats?: PageStat[];
  /** A block that may take the full width (beside the quick reference only on wide screens). */
  wide?: ReactNode;
  /** Page-level navigation at the foot of the header (a system's specification pages). */
  nav?: ReactNode;
  children: ReactNode;
}) {
  const [sp, setSp] = useSearchParams();
  const tab = sp.get("tab") === "resources" ? "resources" : "overview";
  const setTab = (t: string) => {
    const next = new URLSearchParams(sp);
    if (t === "overview") next.delete("tab");
    else next.set("tab", t);
    setSp(next, { replace: true });
  };
  const key = `${type}:${id}`;
  const href = catalogHref(catalogUrl);
  const typePath = type === "subdomain" ? "/domains" : type === "user" || type === "team" ? "/owners" : `/${type === "entity" ? "entities" : type === "query" ? "queries" : `${type}s`}`;
  return (
    <article className="rpage">
      <header className="rhead">
        <div className="ph__eyebrow">
          <SLink to={typePath}>{typeLabel(type, true)}</SLink>
          <span aria-hidden="true">/</span>
          <span className="mono">{id}</span>
        </div>
        <div className="rhead__title">
          <TypeBadge type={type} />
          <h1>{name}</h1>
          {versions && versions.length > 1 && onVersion ? (
            <label className="vpick">
              <span className="sr">Version</span>
              <select className="select select--sm mono" value={version} onChange={(e) => onVersion(e.target.value)}>
                {versions.map((v) => (
                  <option key={v} value={v}>
                    v{v}
                  </option>
                ))}
              </select>
            </label>
          ) : version ? (
            <span className="chip chip--mono">v{version}</span>
          ) : null}
          {kind}
          <AskButton r={{ type, id, name }} label="Ask" className="rhead__ask" />
        </div>
        {(owners?.length || badges?.length) ? (
          <div className="rhead__meta">
            {owners && owners.length > 0 && (
              <span className="chips">
                <span className="muted">Owners</span>
                <RefChips refs={owners} />
              </span>
            )}
            {badges && badges.length > 0 && (
              <span className="chips">
                {badges.map((b) => (
                  <span key={b} className="chip chip--badge">
                    {b}
                  </span>
                ))}
              </span>
            )}
          </div>
        ) : null}
        {summary && <p className="rhead__summary">{summary}</p>}
        {stats && stats.length > 0 && (
          <ul className="rstats" aria-label="Key counts">
            {stats.map((st) => {
              const body = (
                <>
                  <span className="rstats__n">{typeof st.value === "number" ? st.value.toLocaleString("en") : st.value}</span>
                  <span className="rstats__l">{st.label}</span>
                </>
              );
              return (
                <li key={st.label} className={st.attn ? "rstats__item rstats__item--attn" : "rstats__item"}>
                  {st.to ? <SLink to={st.to}>{body}</SLink> : <span>{body}</span>}
                </li>
              );
            })}
          </ul>
        )}
        {nav}
      </header>
      <div className="tabs" role="tablist" aria-label={`${name} sections`}>
        <button type="button" role="tab" id="tab-overview" aria-controls="panel-overview" aria-selected={tab === "overview"} onClick={() => setTab("overview")}>
          Overview
        </button>
        <button type="button" role="tab" id="tab-resources" aria-controls="panel-resources" aria-selected={tab === "resources"} onClick={() => setTab("resources")}>
          Resources
        </button>
      </div>
      <div className={`rbody${wide && tab === "overview" ? " rbody--wide" : ""}`}>
        {wide && tab === "overview" && <div className="rwide">{wide}</div>}
        <div className="rmain fade-in" key={tab} role="tabpanel" id={`panel-${tab}`} aria-labelledby={`tab-${tab}`}>
          {tab === "resources" ? (
            <ResourcesTable type={type} id={id} />
          ) : (
            <>
              {description && description !== summary && (splitDescriptionText ? <SplitDesc text={description} system={system} /> : <p className="rdesc">{description}</p>)}
              {children}
              {graph && GRAPH_TYPES.includes(type) && (
                <section className="section" aria-labelledby="arch-title">
                  <h2 className="section-title" id="arch-title">
                    Architecture
                  </h2>
                  <Suspense fallback={<div className="mini sk-dark" />}>
                    <EmbeddedGraph focus={key} lens={lensFor(type)} name={name} />
                  </Suspense>
                </section>
              )}
            </>
          )}
        </div>
        <aside className="quick" aria-label="Quick reference">
          <h2>Quick reference</h2>
          <dl className="kv kv--stack">
            {quick
              .filter((q) => q.value !== undefined && q.value !== null && q.value !== "")
              .map((q) => (
                <div key={q.label} className="contents-row">
                  <dt>{q.label}</dt>
                  <dd>{q.value}</dd>
                </div>
              ))}
          </dl>
          <ul className="quick__links">
            <li>
              <button type="button" className="linkbtn" onClick={() => setTab("resources")}>
                Resources
              </button>
            </li>
            {GRAPH_TYPES.includes(type) && (
              <li>
                <SLink to={graphPath(key, lensFor(type))}>View in the architecture graph</SLink>
              </li>
            )}
            {IMPACT_TYPES.includes(type) && (
              <li>
                <SLink to={impactPath(key)}>Impact of a change</SLink>
              </li>
            )}
            {stormLink(type, id) && (
              <li>
                <SLink to={stormLink(type, id)!}>{type === "system" ? "Event storming board" : type === "event" ? "On the event storming wall" : "Event storming wall of the domain"}</SLink>
              </li>
            )}
            {href && (
              <li>
                <a href={href} target="_blank" rel="noreferrer">
                  EventCatalog page <IconExternal />
                </a>
              </li>
            )}
          </ul>
          {aside}
        </aside>
      </div>
    </article>
  );
}
