// Journeys (ADR 0012): end-to-end business stories over the flows. The list
// shows each story with its health; the journey page tells the story as stage
// cards from left to right, with a connector per hand-off (proven solid, manual
// dashed with a person, broken in the warning colour), the details of every
// hand-off and the journey's findings.
import { useMemo } from "react";
import { useParams } from "react-router-dom";
import { useApi } from "../api/hooks";
import type { FindingList, Journey, JourneyHandoff, JourneyList, JourneyStage } from "../api/types";
import { IconAgent, IconPerson } from "../components/Icons";
import { Async, DomainChip, Empty, PageHeader, RefChip, RefChips, RefLink, SevBadge, SLink, TechTag, TypeBadge } from "../components/ui";
import { evidenceUrl, plural, shortSha } from "../lib/format";
import { ACTOR_KIND_LABEL, actorText, carrierLabel, distinctStarters, HANDOFF_TEXT, healthText, healthTone, humanize, stageName } from "../lib/journey";
import { DomainSelect, useUrlFilter } from "./Systems";
import { AskButton } from "../components/AskButton";

const enc = encodeURIComponent;

function ActorIcon({ kind }: { kind: string }) {
  if (kind === "agent") return <IconAgent />;
  if (kind === "human") return <IconPerson />;
  return null;
}

/** "6 proven · 1 manual · 0 broken", coloured by the worst: broken = attention, manual = information, all proven = good. */
export function HealthBadge({ j }: { j: Journey }) {
  const h = j.health;
  const tone = healthTone(h);
  return (
    <span className="jhealth-wrap">
      <span className={`jhealth jhealth--${tone}`} title={`${plural(h.handoffs, "hand-off")} between ${plural(h.stages, "stage")}`}>
        {healthText(h)}
      </span>
      {h.missingFlows > 0 && <span className="jhealth jhealth--attn">{plural(h.missingFlows, "missing flow")}</span>}
    </span>
  );
}

/** One small segment per hand-off, in story order (list cards). */
function MiniStrip({ j }: { j: Journey }) {
  return (
    <ol className="jmini" aria-label={`Hand-offs of ${j.name}`}>
      {j.handoffs.map((h, i) => (
        <li key={`${h.fromStage}>${h.toStage}`} className={`jmini__seg jmini__seg--${h.status}`} title={`${stageName(j, h.fromStage)} → ${stageName(j, h.toStage)}: ${HANDOFF_TEXT[h.status].says}`}>
          <span className="sr">
            Hand-off {i + 1}, {HANDOFF_TEXT[h.status].label}
          </span>
        </li>
      ))}
    </ol>
  );
}

export function JourneysIndex() {
  const jl = useApi<JourneyList>("/v1/journeys");
  const f = useUrlFilter(["q", "domain"]);
  const q = f.get("q").toLowerCase();
  const domain = f.get("domain");
  const rows = useMemo(
    () => (jl.data?.items ?? []).filter((x) => (!domain || x.domains.some((d) => d.id === domain)) && (!q || x.id.includes(q) || x.name.toLowerCase().includes(q) || x.summary?.toLowerCase().includes(q) || x.systems.some((s) => s.name.toLowerCase().includes(q)))),
    [jl.data, q, domain],
  );
  return (
    <>
      <PageHeader
        eyebrow="Analysis"
        title="Journeys"
        sub="A journey is an end-to-end business story told as ordered stages over the flows; every hand-off between two stages is read from the contracts (proven, manual or broken), never written by hand."
      />
      <div className="filters">
        <label className="field field--grow">
          <span>Filter</span>
          <input className="input" value={f.get("q")} placeholder="Name, summary or system" onChange={(e) => f.set("q", e.target.value)} />
        </label>
        <DomainSelect value={domain} onChange={(v) => f.set("domain", v)} />
        <span className="filters__meta">{jl.data ? `${rows.length} of ${jl.data.items.length}` : ""}</span>
      </div>
      <Async state={jl} skeleton="cards">
        {(list) =>
          !list.items.length ? (
            <Empty title="No journeys in this snapshot">Journeys are written in Assets Control's config/journeys and arrive with its next import.</Empty>
          ) : !rows.length ? (
            <Empty title="No journey matches">Clear the filter to see every journey.</Empty>
          ) : (
            <ul className="jgrid" aria-label="Journeys">
              {rows.map((j) => (
                <li key={j.id} className="card jcard" aria-labelledby={`j-${j.id}`}>
                  <h2 id={`j-${j.id}`} className="jcard__name">
                    <SLink to={`/journeys/${enc(j.id)}`}>{j.name}</SLink>
                    <AskButton r={{ type: "journey", id: j.id, name: j.name }} className="askbtn--row" />
                  </h2>
                  {j.summary && <p className="jcard__sum">{j.summary}</p>}
                  <dl className="jcard__facts">
                    {j.actor && (
                      <div>
                        <dt>Started by</dt>
                        <dd className="jactor">
                          <ActorIcon kind={j.actor.kind} />
                          {j.actor.kind === "system" ? (j.systems.find((x) => x.id === j.actor?.name)?.name ?? j.actor.name) : actorText(j.actor)}
                        </dd>
                      </div>
                    )}
                    <div>
                      <dt>Stages</dt>
                      <dd className="mono">{j.health.stages}</dd>
                    </div>
                    <div>
                      <dt>Systems</dt>
                      <dd className="mono">{j.systems.length}</dd>
                    </div>
                  </dl>
                  <RefChips refs={j.systems} max={4} />
                  <div className="jcard__foot">
                    <MiniStrip j={j} />
                    <HealthBadge j={j} />
                  </div>
                </li>
              ))}
            </ul>
          )
        }
      </Async>
    </>
  );
}

// ---------- the journey page ----------

function StageCard({ s, n }: { s: JourneyStage; n: number }) {
  return (
    <article className="jstage" aria-labelledby={`st-${s.id}`}>
      <header className="jstage__head">
        <span className="jstage__n" aria-hidden="true">
          {n}
        </span>
        <h3 id={`st-${s.id}`}>
          <span className="sr">Stage {n}: </span>
          {s.name}
        </h3>
      </header>
      {s.summary && <p className="jstage__sum">{s.summary}</p>}
      <div className="jstage__part">
        <span className="jstage__label">Flows</span>
        <ul className="jstage__flows">
          {s.flows.map((f) => (
            <li key={f.id}>
              <RefLink r={f} />
              <AskButton r={f} className="askbtn--row" />
            </li>
          ))}
          {s.missingFlows.map((id) => (
            <li key={id} className="jstage__missing" title="No flow of this snapshot has this id (JOURNEY_UNKNOWN_FLOW)">
              <span className="mono">{id}</span> <span className="jtag jtag--attn">missing</span>
            </li>
          ))}
        </ul>
      </div>
      {s.systems.length > 0 && (
        <div className="jstage__part">
          <span className="jstage__label">Systems</span>
          <RefChips refs={s.systems} max={6} />
        </div>
      )}
    </article>
  );
}

/** The arrow between two stages: its style says the status, its label what carries the work. */
function Connector({ j, h }: { j: Journey; h: JourneyHandoff }) {
  const c = carrierLabel(h);
  const t = HANDOFF_TEXT[h.status];
  const from = stageName(j, h.fromStage);
  const to = stageName(j, h.toStage);
  return (
    <div className={`jlink jlink--${h.status}`}>
      <span className="jlink__line" role="img" aria-label={`Hand-off from ${from} to ${to}: ${h.status}. ${t.says}${c ? ` (${c.main}${c.more ? `, ${c.more} more` : ""})` : ""}.`}>
        {h.status === "manual" && (
          <span className="jlink__icon">
            <IconPerson />
          </span>
        )}
        {h.status === "broken" && (
          <span className="jlink__icon jlink__icon--warn" aria-hidden="true">
            !
          </span>
        )}
      </span>
      <span className="jlink__status" aria-hidden="true">
        {t.label}
      </span>
      <span className="jlink__carrier" aria-hidden="true">
        {c ? (
          <>
            <span className="jlink__msg" title={c.what}>
              {c.what}
            </span>
            <span>
              {c.how}
              {c.more > 0 && <span className="muted"> · +{c.more} more</span>}
            </span>
          </>
        ) : (
          <span className="jlink__says">{t.says}</span>
        )}
      </span>
    </div>
  );
}

function Story({ j }: { j: Journey }) {
  return (
    <ol className="jstory" aria-label={`The stages of ${j.name}`}>
      {j.stages.map((s, i) => {
        const h = j.handoffs.find((x) => x.fromStage === s.id);
        return (
          <li key={s.id} className="jstory__item">
            <StageCard s={s} n={i + 1} />
            {h && i < j.stages.length - 1 && <Connector j={j} h={h} />}
          </li>
        );
      })}
    </ol>
  );
}

function FromTo({ system, flow }: { system: JourneyHandoff["proofs"][number]["from"]["system"]; flow: JourneyHandoff["proofs"][number]["from"]["flow"] }) {
  return (
    <>
      <RefLink r={system} />
      <span className="sub">
        in <RefLink r={flow} />
      </span>
    </>
  );
}

function HandoffItem({ j, h, n }: { j: Journey; h: JourneyHandoff; n: number }) {
  const t = HANDOFF_TEXT[h.status];
  const starters = distinctStarters(h);
  const from = stageName(j, h.fromStage);
  const to = stageName(j, h.toStage);
  return (
    <li className={`jho jho--${h.status}`}>
      <details open={h.status === "broken"}>
        <summary>
          <span className="jho__n mono">
            {n} → {n + 1}
          </span>
          <span className="jho__stages">
            {from} <span aria-hidden="true">→</span>
            <span className="sr"> to </span> {to}
          </span>
          <span className={`jtag jtag--${h.status}`}>{t.label}</span>
          <span className="jho__says">{t.says}</span>
          <span className="jho__counts muted">
            {h.proofs.length > 0 && plural(h.proofs.length, "message")}
            {h.proofs.length > 0 && starters.length > 0 && " · "}
            {starters.length > 0 && plural(starters.length, "starter")}
          </span>
        </summary>
        <div className="jho__body">
          {h.status === "broken" && (
            <p className="jho__note">
              No event a system publishes in <b>{from}</b> is handled in <b>{to}</b>, no operation a system calls in <b>{from}</b> is served by a system working in <b>{to}</b>, and no person or agent starts <b>{to}</b>. This is a finding the teams of these systems can fix in their System Assets bundles.
            </p>
          )}
          {h.proofs.length > 0 && (
            <>
              <h4>A system tells the next stage</h4>
              <div className="tbl-wrap">
                <table className="tbl tbl--compact">
                  <caption className="sr">
                    Messages that carry the work from {from} to {to}
                  </caption>
                  <thead>
                    <tr>
                      <th>Message</th>
                      <th>Technology</th>
                      <th>From</th>
                      <th>To</th>
                    </tr>
                  </thead>
                  <tbody>
                    {h.proofs.map((p) => (
                      <tr key={`${p.message.id}|${p.technology}|${p.from.system.id}|${p.from.flow.id}|${p.to.system.id}|${p.to.flow.id}`}>
                        <td>
                          <TypeBadge type={p.message.type} /> <RefLink r={p.message} />
                        </td>
                        <td>
                          <TechTag t={p.technology} />
                        </td>
                        <td>
                          <FromTo {...p.from} />
                        </td>
                        <td>
                          <FromTo {...p.to} />
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </>
          )}
          {h.starters.length > 0 && (
            <>
              <h4>{h.status === "proven" ? "People and agents who also start the next stage" : "A person or agent starts the next stage"}</h4>
              <div className="tbl-wrap">
                <table className="tbl tbl--compact">
                  <caption className="sr">Who starts {to}</caption>
                  <thead>
                    <tr>
                      <th>Who</th>
                      <th>Command</th>
                      <th>Technology</th>
                      <th>System</th>
                      <th>Flow</th>
                    </tr>
                  </thead>
                  <tbody>
                    {h.starters.map((s) => (
                      <tr key={`${s.actor.kind}:${s.actor.name}|${s.message.id}|${s.system.id}|${s.flow.id}`}>
                        <td>
                          <span className="jactor">
                            <ActorIcon kind={s.actor.kind} />
                            {humanize(s.actor.name)}
                          </span>
                          <span className="sub">{ACTOR_KIND_LABEL[s.actor.kind] ?? s.actor.kind}</span>
                        </td>
                        <td>
                          <RefLink r={s.message} />
                        </td>
                        <td>
                          <TechTag t={s.technology} />
                        </td>
                        <td>
                          <RefLink r={s.system} />
                        </td>
                        <td>
                          <RefLink r={s.flow} />
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </>
          )}
        </div>
      </details>
    </li>
  );
}

function JourneyFindings({ j }: { j: Journey }) {
  const all = useApi<FindingList>("/v1/findings");
  return (
    <section className="section" aria-labelledby="jf-title">
      <h2 className="section-title" id="jf-title">
        Findings{" "}
        {all.data && <span className="count">{all.data.items.filter((x) => x.subject.type === "journey" && x.subject.id === j.id).length}</span>}
      </h2>
      <Async state={all}>
        {(list) => {
          const items = list.items.filter((x) => x.subject.type === "journey" && x.subject.id === j.id);
          if (!items.length) return <p className="muted">No findings: every stage names existing flows and every hand-off is proven or started by a person or agent.</p>;
          return (
            <>
              <ul className="findings">
                {items.map((x) => (
                  <li key={x.id} className="finding">
                    <div className="finding__head">
                      <SevBadge s={x.severity} />
                      <span className="mono finding__code">{x.code}</span>
                    </div>
                    <p>{x.message}</p>
                    {x.evidence.length > 0 && (
                      <p className="evid">
                        {x.evidence.map((e, i) => (
                          <a key={i} href={evidenceUrl(e)} target="_blank" rel="noreferrer" title={e.note}>
                            {e.repository.replace(/^IQVO\//, "")}/{e.path}
                            {e.commit ? `@${shortSha(e.commit)}` : ""}
                          </a>
                        ))}
                      </p>
                    )}
                  </li>
                ))}
              </ul>
              <p className="jfind__more">
                <SLink to={`/findings?q=${enc(j.id)}`}>See them on the Findings page</SLink>
              </p>
            </>
          );
        }}
      </Async>
    </section>
  );
}

export function JourneyPage() {
  const { journeyId = "" } = useParams();
  const jr = useApi<Journey>(`/v1/journeys/${enc(journeyId)}`);
  return (
    <Async state={jr} skeleton="page">
      {(j) => {
        const h = j.health;
        return (
          <article className="jpage">
            <header className="rhead">
              <div className="ph__eyebrow">
                <SLink to="/journeys">Journeys</SLink>
                <span aria-hidden="true">/</span>
                <span className="mono">{j.id}</span>
              </div>
              <div className="rhead__title">
                <TypeBadge type="journey" />
                <h1>{j.name}</h1>
                <HealthBadge j={j} />
                <AskButton r={{ type: "journey", id: j.id, name: j.name }} label="Ask" className="rhead__ask" />
              </div>
              {j.summary && <p className="rhead__summary">{j.summary}</p>}
              <dl className="jfacts">
                {j.actor && (
                  <div>
                    <dt>Started by</dt>
                    <dd className="jactor">
                      <ActorIcon kind={j.actor.kind} />
                      {j.actor.kind === "system" ? <RefLink r={j.systems.find((x) => x.id === j.actor?.name) ?? { type: "system", id: j.actor.name, name: j.actor.name }} /> : actorText(j.actor)}
                      <span className="muted">({ACTOR_KIND_LABEL[j.actor.kind] ?? j.actor.kind})</span>
                    </dd>
                  </div>
                )}
                {j.outcome && (
                  <div>
                    <dt>Outcome</dt>
                    <dd>{j.outcome}</dd>
                  </div>
                )}
                {j.owners.length > 0 && (
                  <div>
                    <dt>Owners</dt>
                    <dd>
                      <RefChips refs={j.owners} />
                    </dd>
                  </div>
                )}
                {j.domains.length > 0 && (
                  <div>
                    <dt>Domains</dt>
                    <dd className="chips">
                      {j.domains.map((d) => (
                        <DomainChip key={d.id} r={d} />
                      ))}
                    </dd>
                  </div>
                )}
                <div>
                  <dt>Systems</dt>
                  <dd>
                    <span className="chips">
                      {j.systems.map((s) => (
                        <RefChip key={s.id} r={s} />
                      ))}
                    </span>
                  </dd>
                </div>
              </dl>
              <ul className="rstats" aria-label="Key counts">
                {[
                  { n: h.stages, l: "stages" },
                  { n: h.flows, l: "flows" },
                  { n: h.proven, l: "proven" },
                  { n: h.manual, l: "manual" },
                  { n: h.broken, l: "broken", attn: h.broken > 0 },
                  ...(h.missingFlows ? [{ n: h.missingFlows, l: "missing flows", attn: true }] : []),
                ].map(({ n, l, attn }) => (
                  <li key={l} className={attn ? "rstats__item rstats__item--attn" : "rstats__item"}>
                    <span>
                      <span className="rstats__n">{n}</span>
                      <span className="rstats__l">{l}</span>
                    </span>
                  </li>
                ))}
              </ul>
            </header>

            <section className="section" aria-labelledby="story-title">
              <h2 className="section-title" id="story-title">
                The story <span className="count">{plural(j.stages.length, "stage")}</span>
              </h2>
              <ul className="jlegend" aria-label="How to read the arrows">
                <li>
                  <span className="jlegend__line jlegend__line--proven" aria-hidden="true" /> {HANDOFF_TEXT.proven.says}
                </li>
                <li>
                  <span className="jlegend__line jlegend__line--manual" aria-hidden="true" /> {HANDOFF_TEXT.manual.says}
                </li>
                <li>
                  <span className="jlegend__line jlegend__line--broken" aria-hidden="true" /> {HANDOFF_TEXT.broken.says}
                </li>
              </ul>
              <Story j={j} />
            </section>

            <section className="section" aria-labelledby="ho-title">
              <h2 className="section-title" id="ho-title">
                Hand-offs <span className="count">{j.handoffs.length}</span>
              </h2>
              <p className="muted jho__intro">How the work passes from one stage to the next, read from the contracts: the messages a system sends, and the people or agents who start the next stage.</p>
              <ol className="jhos" aria-label="Hand-offs">
                {j.handoffs.map((x) => (
                  <HandoffItem key={`${x.fromStage}>${x.toStage}`} j={j} h={x} n={j.stages.findIndex((s) => s.id === x.fromStage) + 1} />
                ))}
              </ol>
            </section>

            <JourneyFindings j={j} />

            <p className="muted jsource">
              Written in <span className="mono">{j.path}</span> (Assets Control's own config); stages, hand-offs and findings are computed for this snapshot.
            </p>
          </article>
        );
      }}
    </Async>
  );
}
