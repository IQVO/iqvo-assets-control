// Event storming (Analysis): the snapshot's messages read as an EventStorming
// wall, at three depths that link into each other and into every catalog page.
//
//   /event-storming                 the big picture: pivotal events on a timeline,
//                                   domain lanes, a row per bounded context, an
//                                   arrow per reaction (level=events); by default one
//                                   card per context. domain= keeps a domain and its
//                                   neighbours; focus=<message id> lights one sticky.
//   /event-storming/stories/:id     one story: the cascade a starting event sets off,
//                                   told step by step and drawn as its own wall.
//   /event-storming/systems/:id     one context's board (process level): commands →
//                                   aggregate → events → the policies they set off.
//
// Derived only from what the API answers (lib/eventStorming.ts): no new endpoint.
import { useMemo, type ReactNode } from "react";
import { useParams, useSearchParams } from "react-router-dom";
import { useApi, type ApiState } from "../api/hooks";
import type { DomainList, Message, MessageList, ServiceList, SystemList } from "../api/types";
import { StickyLegend, StormWall } from "../components/StormWall";
import { Async, DomainChip, Empty, Num, PageHeader, Pager, RefLink, Seg, SLink, TypeBadge, usePaged } from "../components/ui";
import { plural } from "../lib/format";
import { graphPath, impactPath } from "../lib/paths";
import {
  bigPicture,
  board,
  buildModel,
  humanize,
  messagePath,
  quietListeners,
  raisedBy,
  stormPaths,
  storyWall,
  type Hotspot,
  type Reaction,
  type StormModel,
  type Story,
} from "../lib/eventStorming";
import { DomainSelect } from "./Systems";
import "../styles/eventstorming.css";

// ---------- data ----------

/** Messages, systems, domains and services of the viewed snapshot, as one model. */
function useStorm(): ApiState<StormModel> {
  const m = useApi<MessageList>("/v1/messages");
  const s = useApi<SystemList>("/v1/systems");
  const d = useApi<DomainList>("/v1/domains");
  const v = useApi<ServiceList>("/v1/services");
  const model = useMemo(
    () => (m.data && s.data && d.data && v.data ? buildModel({ messages: m.data.items, systems: s.data.items, domains: d.data.items, services: v.data.items }) : undefined),
    [m.data, s.data, d.data, v.data],
  );
  const error = m.error ?? s.error ?? d.error ?? v.error;
  return {
    data: model,
    error,
    loading: !model && !error,
    reload: () => [m, s, d, v].forEach((x) => x.reload()),
  };
}

// ---------- links ----------

/** A message as a link to its page, in plain words. */
function Msg({ model, id, raw }: { model: StormModel; id: string; raw?: boolean }) {
  const m = model.messages.get(id);
  if (!m) return <span className="mono">{id}</span>;
  return (
    <SLink to={messagePath(m)} className={`esref esref--${m.kind}`} title={`${m.kind} ${m.id}`}>
      {raw ? m.name : humanize(m.name)}
    </SLink>
  );
}

/** A system: its event storming board, with a second link to its catalog page. */
function Sys({ model, id, page }: { model: StormModel; id: string; page?: boolean }) {
  const s = model.systems.get(id);
  return (
    <span className="essys">
      <SLink to={stormPaths.system(id)} className="esref esref--system" title={`Event storming board of ${s?.name ?? id}`}>
        {s?.name ?? id}
      </SLink>
      {page && (
        <SLink to={`/systems/${encodeURIComponent(id)}`} className="essys__page" title={`${s?.name ?? id} in the catalog`}>
          ↗
        </SLink>
      )}
    </span>
  );
}

function Dom({ model, id }: { model: StormModel; id: string }) {
  const d = model.domains.get(id);
  return <DomainChip r={{ type: "domain", id, name: d?.name ?? id }} />;
}

/** "or"-joined links. */
function OrList({ items }: { items: ReactNode[] }) {
  return (
    <>
      {items.map((x, i) => (
        <span key={i}>
          {i > 0 && (i === items.length - 1 ? " or " : ", ")}
          {x}
        </span>
      ))}
    </>
  );
}

const domainOf = (model: StormModel, systemId: string) => model.systems.get(systemId)?.domain.id ?? "";

// ---------- the big picture ----------

export function EventStormingIndex() {
  const st = useStorm();
  return (
    <>
      <PageHeader
        eyebrow="Analysis"
        title="Event storming"
        sub="The fleet as an EventStorming wall: the events that cross a context boundary on one timeline, an arrow wherever another context reacts. Open a story to follow one cascade, or a context to see its own board."
      />
      <Async state={st} skeleton="map">
        {(model) => <BigPicture model={model} />}
      </Async>
    </>
  );
}

function BigPicture({ model }: { model: StormModel }) {
  const [sp, setSp] = useSearchParams();
  const level = sp.get("level") === "events" || sp.get("focus") ? "events" : "contexts";
  const domain = sp.get("domain") ?? "";
  const focus = sp.get("focus") ?? undefined;
  const set = (k: string, v: string) => {
    const next = new URLSearchParams(sp);
    if (v) next.set(k, v);
    else next.delete(k);
    setSp(next, { replace: true });
  };
  const wall = useMemo(() => bigPicture(model, level, domain || undefined), [model, level, domain]);
  const stories = useMemo(() => model.stories.filter((s) => !domain || s.domains.includes(domain)), [model, domain]);
  const reacting = new Set(model.contextLinks.flatMap((l) => [l.from, l.to]));

  if (!model.pivotal.size)
    return (
      <Empty title="No reactions in this snapshot">
        No message of one context triggers a message of another: the System Assets bundles declare no business triggers yet.
      </Empty>
    );
  return (
    <>
      <ul className="esstats" aria-label="The wall in numbers">
        <li>
          <Num n={[...model.pivotal].filter((id) => model.messages.get(id)?.kind === "event").length} /> pivotal events
        </li>
        <li>
          <Num n={model.reactions.filter((r) => r.via === "event").length} /> reactions across contexts
        </li>
        <li>
          <a href="#stories">
            <Num n={model.stories.length} /> stories
          </a>
        </li>
        <li>
          <a href="#contexts">
            <Num n={reacting.size} /> contexts in the conversation
          </a>
        </li>
        <li className={model.hotspots.length ? "esstats--attn" : ""}>
          <a href="#hotspots">
            <Num n={model.hotspots.length} /> hot spots
          </a>
        </li>
      </ul>

      <section className="section" aria-labelledby="wall-title">
        <div className="esbar">
          <h2 className="section-title" id="wall-title">
            The big picture
          </h2>
          <div className="esbar__controls">
            <Seg
              label="Level"
              value={level}
              onChange={(v) => set("level", v === "contexts" ? "" : v)}
              options={[
                { id: "contexts", label: "Contexts", title: "One card per bounded context, an arrow per pair that reacts" },
                { id: "events", label: "Events", title: "Every pivotal event on its context's row" },
              ]}
            />
            <DomainSelect value={domain} onChange={(v) => set("domain", v)} />
          </div>
        </div>
        <p className="muted esread">
          Time runs left to right: a column is one step of the cascade (a sticky sits one column after the event it reacts to; a dashed arrow closes a loop). Lanes are domains, rows are
          bounded contexts. Hover a sticky to trace it; click it to open it (a context opens its board, an event its page).{domain ? " The domain's contexts are shown with every context they exchange reactions with." : ""}
        </p>
        <StickyLegend kinds={level === "contexts" ? ["system", "hotspot"] : ["event", "command", "query", "hotspot"]} />
        {focus && <FocusCard model={model} id={focus} onClear={() => set("focus", "")} />}
        <StormWall
          wall={wall}
          focus={level === "events" ? focus : undefined}
          label={`Event storming wall${domain ? ` for ${model.domains.get(domain)?.name ?? domain}` : ""}: ${plural(wall.nodes.length, level === "events" ? "sticky" : "context", level === "events" ? "stickies" : "contexts")}, ${plural(wall.edges.length, "arrow")}`}
        />
      </section>

      <section className="section" id="stories" aria-labelledby="stories-title">
        <h2 className="section-title" id="stories-title">
          Stories <span className="count">{stories.length}</span>
        </h2>
        <p className="muted esread">Each story starts with an event no other context causes and follows every reaction it sets off, across contexts, until nobody reacts any more.</p>
        <StoryCards model={model} stories={stories} />
      </section>

      <section className="section" id="contexts" aria-labelledby="ctx-title">
        <h2 className="section-title" id="ctx-title">
          Contexts in the conversation <span className="count">{reacting.size}</span>
        </h2>
        <ContextsTable model={model} domain={domain} />
      </section>

      <section className="section" id="hotspots" aria-labelledby="hot-title">
        <h2 className="section-title" id="hot-title">
          Hot spots <span className="count">{model.hotspots.filter((h) => !domain || domainOf(model, h.system) === domain).length}</span>
        </h2>
        <HotspotList model={model} hotspots={model.hotspots.filter((h) => !domain || domainOf(model, h.system) === domain)} />
      </section>
    </>
  );
}

/** The focused message: where it sits, what raises it, what it sets off, the stories it is in. */
function FocusCard({ model, id, onClear }: { model: StormModel; id: string; onClear: () => void }) {
  const m = model.messages.get(id);
  if (!m)
    return (
      <p className="muted" role="status">
        {id} is not in this snapshot.{" "}
        <button type="button" className="linkbtn" onClick={onClear}>
          Clear
        </button>
      </p>
    );
  const stories = model.storiesOf.get(id) ?? [];
  const sets = model.out.get(id) ?? [];
  const from = model.in.get(id) ?? [];
  return (
    <aside className="esfocus" aria-label={`Focus: ${m.name}`}>
      <div className="esfocus__head">
        <TypeBadge type={m.kind} /> <Msg model={model} id={id} raw /> <span className="muted">in</span> <Sys model={model} id={m.system.id} page /> <Dom model={model} id={domainOf(model, m.system.id)} />
        <button type="button" className="btn btn--ghost btn--sm" onClick={onClear}>
          Clear focus
        </button>
      </div>
      <dl className="kv">
        {!!raisedBy(model, id).length && (
          <>
            <dt>Raised by</dt>
            <dd>
              <OrList items={raisedBy(model, id).map((c) => <Msg key={c.id} model={model} id={c.id} raw />)} />
            </dd>
          </>
        )}
        {!!from.length && (
          <>
            <dt>Reacts to</dt>
            <dd>
              <OrList items={from.map((r) => <Msg key={r.from} model={model} id={r.from} />)} />
            </dd>
          </>
        )}
        {!!sets.length && (
          <>
            <dt>Sets off</dt>
            <dd>
              <OrList items={sets.map((r) => <Msg key={r.to} model={model} id={r.to} />)} />
            </dd>
          </>
        )}
        <dt>In stories</dt>
        <dd>{stories.length ? <OrList items={stories.map((s) => <SLink key={s.id} to={stormPaths.story(s.id)}>{s.title}</SLink>)} /> : <span className="zero">none</span>}</dd>
      </dl>
    </aside>
  );
}

function StoryCards({ model, stories }: { model: StormModel; stories: Story[] }) {
  const { rows, pager } = usePaged(stories, 24);
  if (!stories.length) return <Empty title="No story in this domain" />;
  return (
    <>
      <ul className="esstories">
        {rows.map((s) => {
          const firstReactions = s.beats.filter((b) => b.depth === 1).slice(0, 3);
          return (
            <li key={s.id} className="esstory">
              <h3>
                <SLink to={stormPaths.story(s.id)}>{s.title}</SLink>
              </h3>
              <p className="esstory__start">
                Starts in <Sys model={model} id={s.system} /> <Dom model={model} id={s.domain} />
              </p>
              <p className="esstory__then">
                then{" "}
                <OrList
                  items={firstReactions.map((b) => (
                    <span key={b.id}>
                      <Sys model={model} id={model.messages.get(b.id)!.system.id} /> → <Msg model={model} id={b.id} />
                    </span>
                  ))}
                />
                {s.beats.filter((b) => b.depth === 1).length > 3 && <span className="muted"> …</span>}
              </p>
              <p className="esstory__meta mono">
                {plural(s.beats.length, "event")} · {plural(s.depth, "step")} · {plural(s.systems.length, "context")}
                {s.hotspots.length > 0 && <span className="esstory__hot"> · {plural(s.hotspots.length, "hot spot")}</span>}
              </p>
            </li>
          );
        })}
      </ul>
      <Pager label="Stories" {...pager} />
    </>
  );
}

function ContextsTable({ model, domain }: { model: StormModel; domain: string }) {
  const rows = useMemo(() => {
    const ids = new Set(model.contextLinks.flatMap((l) => [l.from, l.to]));
    return [...ids]
      .filter((s) => !domain || domainOf(model, s) === domain)
      .map((s) => ({
        id: s,
        name: model.systems.get(s)?.name ?? s,
        sets: model.contextLinks.filter((l) => l.from === s).reduce((n, l) => n + l.reactions.length, 0),
        reacts: model.contextLinks.filter((l) => l.to === s).reduce((n, l) => n + l.reactions.length, 0),
        stories: model.stories.filter((x) => x.systems.includes(s)).length,
        hot: model.hotspots.filter((h) => h.system === s).length,
      }))
      .sort((a, b) => b.sets + b.reacts - (a.sets + a.reacts) || a.name.localeCompare(b.name));
  }, [model, domain]);
  const { rows: page, pager } = usePaged(rows, 25);
  return (
    <>
      <div className="card card--flush">
        <div className="tbl-wrap">
          <table className="tbl tbl--compact">
            <caption className="sr">Bounded contexts that publish or react to pivotal events</caption>
            <thead>
              <tr>
                <th>Context</th>
                <th className="hide-sm">Domain</th>
                <th className="num">Sets off</th>
                <th className="num">Reacts to</th>
                <th className="num">Stories</th>
                <th className="num hide-sm">Hot spots</th>
              </tr>
            </thead>
            <tbody>
              {page.map((r) => (
                <tr key={r.id}>
                  <td>
                    <Sys model={model} id={r.id} page />
                  </td>
                  <td className="hide-sm">
                    <Dom model={model} id={domainOf(model, r.id)} />
                  </td>
                  <td className="num">
                    <Num n={r.sets} />
                  </td>
                  <td className="num">
                    <Num n={r.reacts} />
                  </td>
                  <td className="num">
                    <Num n={r.stories} />
                  </td>
                  <td className="num hide-sm">
                    <Num n={r.hot} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
      <Pager label="Contexts" {...pager} />
    </>
  );
}

function HotspotList({ model, hotspots }: { model: StormModel; hotspots: Hotspot[] }) {
  const { rows, pager } = usePaged(hotspots, 20);
  if (!hotspots.length) return <p className="zero">No open question: every event has a listener or a reason, every command raises an event.</p>;
  return (
    <>
      <ul className="eshots">
        {rows.map((h) => (
          <li key={`${h.kind}:${h.message}`} className="eshot">
            <span className="eshot__kind">{h.kind === "no-listener" ? "Nobody listens" : "No outcome"}</span>
            <span>
              <Msg model={model} id={h.message} raw /> <span className="muted">in</span> <Sys model={model} id={h.system} />
            </span>
            <span className="muted">{h.text}</span>
          </li>
        ))}
      </ul>
      <Pager label="Hot spots" {...pager} />
    </>
  );
}

// ---------- one story ----------

export function EventStormingStory() {
  const { id = "" } = useParams();
  const st = useStorm();
  return <Async state={st} skeleton="page">{(model) => <StoryView model={model} id={id} />}</Async>;
}

function StoryView({ model, id }: { model: StormModel; id: string }) {
  const s = model.stories.find((x) => x.id === id);
  const wall = useMemo(() => (s ? storyWall(model, s) : undefined), [model, s]);
  if (!s || !wall) {
    const containing = model.storiesOf.get(id) ?? [];
    return (
      <>
        <PageHeader eyebrow={<SLink to={stormPaths.index}>Event storming</SLink>} title="No story starts here" />
        <Empty title={model.messages.has(id) ? `${model.messages.get(id)!.name} does not start a story` : "This message is not in the snapshot"}>
          {containing.length ? "It is part of the stories below." : "Open the big picture to find a story."}
        </Empty>
        {containing.length > 0 && <StoryCards model={model} stories={containing} />}
      </>
    );
  }
  const root = model.messages.get(s.id)!;
  const byDepth = new Map<number, typeof s.beats>();
  for (const b of s.beats) byDepth.set(b.depth, [...(byDepth.get(b.depth) ?? []), b]);
  const parents = new Set(s.beats.map((b) => b.parent).filter(Boolean));
  const leaves = s.beats.filter((b) => !parents.has(b.id));
  const related = [...new Set(s.beats.flatMap((b) => model.storiesOf.get(b.id) ?? []))].filter((x) => x.id !== s.id).sort((a, b) => b.beats.length - a.beats.length);
  const shared = (x: Story) => x.beats.filter((b) => s.beats.some((y) => y.id === b.id)).length;
  const starters = raisedBy(model, s.id);

  return (
    <>
      <PageHeader
        eyebrow={
          <>
            <SLink to={stormPaths.index}>Event storming</SLink> · story
          </>
        }
        title={s.title}
        sub={`A cascade of ${plural(s.beats.length, "event")} over ${plural(s.depth, "step")}, across ${plural(s.systems.length, "bounded context")} in ${plural(s.domains.length, "domain")}.`}
        actions={
          <>
            <SLink className="btn btn--ghost btn--sm" to={stormPaths.focus(s.id, s.domain)}>
              On the big picture
            </SLink>
            <SLink className="btn btn--ghost btn--sm" to={graphPath(`event:${s.id}`, "message-flow")}>
              Architecture graph
            </SLink>
            <SLink className="btn btn--ghost btn--sm" to={impactPath(`event:${s.id}`)}>
              Impact of a change
            </SLink>
          </>
        }
      />
      <p className="eschips">
        {s.domains.map((d) => (
          <Dom key={d} model={model} id={d} />
        ))}
        {s.systems.map((x) => (
          <Sys key={x} model={model} id={x} />
        ))}
      </p>

      <section className="section" aria-labelledby="tale-title">
        <h2 className="section-title" id="tale-title">
          The story
        </h2>
        <ol className="estale">
          <li>
            <span className="estale__step">It starts</span>
            <p>
              In <Sys model={model} id={s.system} page /> (<Dom model={model} id={s.domain} />)
              {starters.length > 0 && (
                <>
                  , when someone calls <OrList items={starters.map((c) => <Msg key={c.id} model={model} id={c.id} raw />)} />
                </>
              )}
              : <Msg model={model} id={s.id} />
              {root.entity && (
                <>
                  {" "}
                  on the <RefLink r={root.entity} /> aggregate
                </>
              )}
              .
            </p>
          </li>
          {[...byDepth.entries()]
            .filter(([d]) => d > 0)
            .map(([d, beats]) => (
              <li key={d}>
                <span className="estale__step">Then · {d}</span>
                <ul>
                  {beats.map((b) => {
                    const m = model.messages.get(b.id)!;
                    const p = model.messages.get(b.parent!)!;
                    return (
                      <li key={b.id}>
                        Whenever <Msg model={model} id={p.id} /> happens in <Sys model={model} id={p.system.id} />, <Sys model={model} id={m.system.id} /> reacts {m.kind === "event" ? "and records" : "and calls"}{" "}
                        <Msg model={model} id={m.id} />
                        {m.entity && (
                          <>
                            {" "}
                            (<RefLink r={m.entity} />)
                          </>
                        )}
                        .{model.hotspotsOf.has(m.id) && <span className="estale__hot"> Hot spot.</span>}
                      </li>
                    );
                  })}
                </ul>
              </li>
            ))}
          <li>
            <span className="estale__step">It ends</span>
            <p>
              with <OrList items={leaves.map((b) => <Msg key={b.id} model={model} id={b.id} />)} />.
              {leaves.some((b) => quietListeners(model, b.id).length) && (
                <>
                  {" "}
                  Also listening, with no declared reaction:{" "}
                  <OrList items={[...new Set(leaves.flatMap((b) => quietListeners(model, b.id)))].map((x) => <Sys key={x} model={model} id={x} />)} />.
                </>
              )}
            </p>
          </li>
        </ol>
      </section>

      <section className="section" aria-labelledby="swall-title">
        <h2 className="section-title" id="swall-title">
          The story on the wall
        </h2>
        <StickyLegend kinds={["event", "command", "query", "hotspot"]} />
        <StormWall wall={wall} label={`The ${s.title} story: ${plural(s.beats.length, "sticky", "stickies")}`} colLabel={(c) => (c === 0 ? "It starts" : `Then · ${c}`)} />
      </section>

      {(root.flows.length > 0 || root.channels.length > 0) && (
        <section className="section" aria-labelledby="more-title">
          <h2 className="section-title" id="more-title">
            Where else it is told
          </h2>
          <p className="eschips">
            {root.flows.map((f) => (
              <RefLink key={f.id} r={f} className="chip" />
            ))}
            {root.channels.map((c) => (
              <RefLink key={c.id} r={c} className="chip" />
            ))}
          </p>
        </section>
      )}

      {s.hotspots.length > 0 && (
        <section className="section" aria-labelledby="shot-title">
          <h2 className="section-title" id="shot-title">
            Hot spots <span className="count">{s.hotspots.length}</span>
          </h2>
          <HotspotList model={model} hotspots={s.hotspots} />
        </section>
      )}

      {related.length > 0 && (
        <section className="section" aria-labelledby="rel-title">
          <h2 className="section-title" id="rel-title">
            Stories it meets <span className="count">{related.length}</span>
          </h2>
          <ul className="eslinks">
            {related.slice(0, 30).map((x) => (
              <li key={x.id}>
                <SLink to={stormPaths.story(x.id)}>{x.title}</SLink> <span className="muted">— shares {plural(shared(x), "event")}, starts in</span> <Sys model={model} id={x.system} />
              </li>
            ))}
          </ul>
        </section>
      )}
    </>
  );
}

// ---------- one context's board ----------

export function EventStormingSystem() {
  const { id = "" } = useParams();
  const st = useStorm();
  return <Async state={st} skeleton="page">{(model) => <BoardView model={model} id={id} />}</Async>;
}

function Policies({ model, reactions, dir }: { model: StormModel; reactions: Reaction[]; dir: "in" | "out" }) {
  if (!reactions.length) return <span className="zero">—</span>;
  return (
    <ul className="esstack">
      {reactions.map((r) => {
        const other = model.messages.get(dir === "in" ? r.from : r.to)!;
        return (
          <li key={`${r.from}>${r.to}`} className="note note--policy">
            {dir === "in" ? (
              <>
                Whenever <Msg model={model} id={r.from} /> <span className="note__from">in <Sys model={model} id={other.system.id} /></span>
              </>
            ) : (
              <>
                <Sys model={model} id={other.system.id} /> reacts: <Msg model={model} id={r.to} />
              </>
            )}
          </li>
        );
      })}
    </ul>
  );
}

function Note({ m, kind, model, children }: { m: Message; kind: string; model: StormModel; children?: ReactNode }) {
  return (
    <li className={`note note--${kind}`}>
      <Msg model={model} id={m.id} raw={kind !== "event"} />
      {m.http && (
        <span className="note__http mono">
          {m.http.method} {m.http.path}
        </span>
      )}
      {children}
    </li>
  );
}

function BoardView({ model, id }: { model: StormModel; id: string }) {
  const b = useMemo(() => board(model, id), [model, id]);
  const { rows: queries, pager } = usePaged(b?.queries ?? [], 24);
  if (!b)
    return (
      <>
        <PageHeader eyebrow={<SLink to={stormPaths.index}>Event storming</SLink>} title="Unknown context" />
        <Empty title={`${id} is not a system of this snapshot`} />
      </>
    );
  const sys = b.system;
  return (
    <>
      <PageHeader
        eyebrow={
          <>
            <SLink to={stormPaths.index}>Event storming</SLink> · <SLink to={stormPaths.domain(sys.domain.id)}>{sys.domain.name}</SLink> · board
          </>
        }
        title={sys.name}
        sub={sys.summary}
        actions={
          <>
            <SLink className="btn btn--ghost btn--sm" to={`/systems/${encodeURIComponent(sys.id)}`}>
              System page
            </SLink>
            <SLink className="btn btn--ghost btn--sm" to={graphPath(`system:${sys.id}`, "systems")}>
              Architecture graph
            </SLink>
            <SLink className="btn btn--ghost btn--sm" to={impactPath(`system:${sys.id}`)}>
              Impact of a change
            </SLink>
          </>
        }
      />
      <p className="eschips">
        <Dom model={model} id={sys.domain.id} />
        {sys.classification && <span className="chip">{sys.classification}</span>}
        {sys.kind && <span className="chip">{sys.kind}</span>}
        {sys.owners.map((o) => (
          <RefLink key={o.id} r={o} className="chip" />
        ))}
      </p>

      <section className="section" aria-labelledby="up-title">
        <h2 className="section-title" id="up-title">
          What it reacts to <span className="count">{b.upstream.length}</span>
        </h2>
        <p className="muted esread">The policies of this context: events of other contexts that make it act.</p>
        <Policies model={model} reactions={b.upstream} dir="in" />
      </section>

      <section className="section" aria-labelledby="board-title">
        <h2 className="section-title" id="board-title">
          The board <span className="count">{plural(b.rows.length, "aggregate")}</span>
        </h2>
        <StickyLegend kinds={["command", "aggregate", "event", "policy", "hotspot"]} />
        {b.rows.length === 0 ? (
          <Empty title="This context publishes no event" />
        ) : (
          <div className="esboard" role="table" aria-label={`Event storming board of ${sys.name}`}>
            <div className="esboard__row esboard__row--head" role="row">
              <span role="columnheader">Commands</span>
              <span role="columnheader">Aggregate</span>
              <span role="columnheader">Events</span>
              <span role="columnheader">Sets off (policies elsewhere)</span>
              <span role="columnheader">Hot spots</span>
            </div>
            {b.rows.map((r) => (
              <div key={r.aggregate?.id ?? "none"} className="esboard__row" role="row">
                <ul className="esstack" role="cell">
                  {r.commands.length ? r.commands.map((c) => <Note key={c.id} m={c} kind="command" model={model} />) : <li className="zero">raised by reactions only</li>}
                </ul>
                <div role="cell">
                  {r.aggregate ? (
                    <span className="note note--aggregate">
                      <RefLink r={r.aggregate} />
                    </span>
                  ) : (
                    <span className="zero">no aggregate declared</span>
                  )}
                </div>
                <ul className="esstack" role="cell">
                  {r.events.map((e) => (
                    <Note key={e.id} m={e} kind="event" model={model}>
                      <span className="note__links">
                        {model.pivotal.has(e.id) && <SLink to={stormPaths.focus(e.id, sys.domain.id)}>on the wall</SLink>}
                        {(model.storiesOf.get(e.id) ?? []).slice(0, 2).map((s) => (
                          <SLink key={s.id} to={stormPaths.story(s.id)}>
                            story: {s.title}
                          </SLink>
                        ))}
                        {e.stream === "analytics" && <span className="muted">analytics</span>}
                      </span>
                    </Note>
                  ))}
                </ul>
                <div role="cell">
                  <Policies model={model} reactions={r.downstream} dir="out" />
                  {r.listeners.length > 0 && (
                    <p className="note__quiet">
                      Also listening: <OrList items={r.listeners.map((x) => <Sys key={x} model={model} id={x} />)} />
                    </p>
                  )}
                </div>
                <ul className="esstack" role="cell">
                  {r.hotspots.map((h) => (
                    <li key={`${h.kind}:${h.message}`} className="note note--hotspot">
                      {h.text}
                    </li>
                  ))}
                </ul>
              </div>
            ))}
          </div>
        )}
      </section>

      {b.idleCommands.length > 0 && (
        <section className="section" aria-labelledby="idle-title">
          <h2 className="section-title" id="idle-title">
            Commands with no declared event <span className="count">{b.idleCommands.length}</span>
          </h2>
          <ul className="esgrid">
            {b.idleCommands.map((c) => (
              <Note key={c.id} m={c} kind="command" model={model}>
                {model.hotspotsOf.has(c.id) && <span className="note__flag">hot spot</span>}
              </Note>
            ))}
          </ul>
        </section>
      )}

      {b.queries.length > 0 && (
        <section className="section" aria-labelledby="rm-title">
          <h2 className="section-title" id="rm-title">
            Read models <span className="count">{b.queries.length}</span>
          </h2>
          <ul className="esgrid">
            {queries.map((q) => (
              <Note key={q.id} m={q} kind="query" model={model} />
            ))}
          </ul>
          <Pager label="Read models" {...pager} />
        </section>
      )}

      <section className="section" aria-labelledby="sst-title">
        <h2 className="section-title" id="sst-title">
          Stories it takes part in <span className="count">{b.stories.length}</span>
        </h2>
        {b.stories.length ? <StoryCards model={model} stories={b.stories} /> : <p className="zero">No cross-context story reaches this context.</p>}
      </section>
    </>
  );
}
