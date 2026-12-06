import { lazy, Suspense, useEffect, useMemo, useState } from "react";
import { useNavigate, useParams, useSearchParams } from "react-router-dom";
import { api } from "../api/client";
import { useApi, useSnapshotId } from "../api/hooks";
import type { Flow, FlowList, FlowStep, Message, MessageList, SystemList } from "../api/types";
import { LinkSample } from "../components/ContextMap";
import { ResourcePage } from "../components/ResourcePage";
import { Async, Num, PageHeader, Pager, RefChips, RefLink, Seg, SLink, TypeBadge, usePaged, withSnapshot } from "../components/ui";
import { actorLabel, advance, back, GROUP_OPTIONS, groupCount, groupSteps, nextOf, ordered, owningIndex, roots, startWalk, type GroupBy, type Walk } from "../lib/flow";
import { refPath } from "../lib/paths";
import { DomainSelect, useUrlFilter } from "./Systems";
import { AskButton } from "../components/AskButton";

const FlowDiagram = lazy(() => import("../components/FlowDiagram").then((m) => ({ default: m.FlowDiagram })));

export function FlowsIndex() {
  const fl = useApi<FlowList>("/v1/flows");
  const f = useUrlFilter(["q", "domain", "system"]);
  const q = f.get("q").toLowerCase();
  const rows = useMemo(
    () =>
      (fl.data?.items ?? []).filter(
        (x) => (!q || x.id.includes(q) || x.name.toLowerCase().includes(q) || x.capability?.includes(q)) && (!f.get("domain") || x.domains.some((d) => d.id === f.get("domain"))) && (!f.get("system") || x.systems.some((s) => s.id === f.get("system"))),
      ),
    [fl.data, q, f],
  );
  const { rows: page, pager } = usePaged(rows, 50);
  return (
    <>
      <PageHeader eyebrow="Catalog" title="Flows" sub="Business workflows: ordered steps (actor → message → system → …) derived from the System Assets bundles' business processes, or authored in the catalog." />
      <div className="filters">
        <label className="field field--grow">
          <span>Filter</span>
          <input className="input" value={f.get("q")} placeholder="Name, process or capability" onChange={(e) => f.set("q", e.target.value)} />
        </label>
        <DomainSelect value={f.get("domain")} onChange={(v) => f.set("domain", v)} />
        <span className="filters__meta">{fl.data ? `${rows.length} of ${fl.data.items.length}` : ""}</span>
      </div>
      <Async state={fl} skeleton="table">
        {() => (
          <>
            <div className="card card--flush">
              <div className="tbl-wrap">
                <table className="tbl">
                  <caption className="sr">Flows</caption>
                  <thead>
                    <tr>
                      <th>Flow</th>
                      <th className="hide-md">Capability</th>
                      <th className="hide-sm">Systems</th>
                      <th className="num">Steps</th>
                    </tr>
                  </thead>
                  <tbody>
                    {page.map((x) => (
                      <tr key={x.id}>
                        <td>
                          <RefLink r={{ type: "flow", id: x.id, name: x.name }} />
                          <AskButton r={{ type: "flow", id: x.id, name: x.name }} className="askbtn--row" />
                          <span className="sub">
                            {x.source} · {x.domains.map((d) => d.name).join(", ")}
                          </span>
                        </td>
                        <td className="hide-md mono">{x.capability ?? "—"}</td>
                        <td className="hide-sm">
                          <RefChips refs={x.systems} max={3} />
                        </td>
                        <td className="num">
                          <Num n={x.steps.length} />
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
            <Pager label="Flows" {...pager} />
          </>
        )}
      </Async>
    </>
  );
}

/** Systems (and, for a catalog flow, the messages of its systems): who performs or owns each step (for Group by). */
function useOwning(flow: Flow | undefined, enabled: boolean) {
  const snapshot = useSnapshotId();
  const [idx, setIdx] = useState<{ msgs: Message[]; systems: SystemList["items"] }>();
  const ids = flow?.source === "catalog" ? flow.systems.map((s) => s.id).join(",") : "";
  useEffect(() => {
    if (!enabled || !flow) return;
    let live = true;
    Promise.all([
      api.get<SystemList>("/v1/systems", { snapshot }).then((r) => r.items),
      Promise.all((ids ? ids.split(",") : []).map((id) => api.get<MessageList>("/v1/messages", { system: id, snapshot }))).then((rs) => rs.flatMap((r) => r.items)),
    ])
      .then(([systems, msgs]) => live && setIdx({ systems, msgs }))
      .catch(() => live && setIdx({ systems: [], msgs: [] }));
    return () => {
      live = false;
    };
  }, [ids, enabled, snapshot, flow]);
  return useMemo(() => owningIndex(idx?.msgs ?? [], idx?.systems ?? []), [idx]);
}

function WalkCard({ flow, walk, setWalk }: { flow: Flow; walk?: Walk; setWalk: (w?: Walk) => void }) {
  const starts = roots(flow);
  const [start, setStart] = useState(starts[0]?.id ?? "");
  const cur = walk ? flow.steps.find((s) => s.id === walk.path[walk.path.length - 1]) : undefined;
  const opts = walk ? nextOf(flow, walk) : [];
  useEffect(() => {
    if (!walk) return;
    const onKey = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement | null;
      if (t && ["INPUT", "SELECT", "TEXTAREA"].includes(t.tagName)) return;
      if (e.key === "ArrowRight") setWalk(advance(flow, walk));
      else if (e.key === "ArrowLeft") setWalk(back(walk));
      else if (e.key === "Escape") setWalk(undefined);
      else if (/^[1-9]$/.test(e.key) && Number(e.key) <= opts.length) setWalk({ ...walk, choice: Number(e.key) - 1 });
      else return;
      e.preventDefault();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [walk, flow, opts.length, setWalk]);

  if (!walk || !cur) {
    return (
      <div className="walk" aria-label="Walk through this flow">
        <h3>Walk through this flow</h3>
        <p className="muted">Step by step, choosing the way on at each branch. Keys: → next, ← back, 1–9 pick a branch, Esc stop.</p>
        {starts.length > 1 && (
          <label className="field">
            <span>Start at ({starts.length} entry points)</span>
            <select className="select" value={start} onChange={(e) => setStart(e.target.value)}>
              {starts.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.title}
                </option>
              ))}
            </select>
          </label>
        )}
        <button type="button" className="btn btn--mint btn--sm" onClick={() => setWalk(startWalk(start || starts[0].id))}>
          Start
        </button>
      </div>
    );
  }
  const to = cur.resource ? refPath(cur.resource) : undefined;
  return (
    <div className="walk walk--on" role="region" aria-label="Walk-through" aria-live="polite">
      <p className="walk__pos mono">
        Step {walk.path.length}
        {cur.resource && (
          <>
            {" · "}
            <TypeBadge type={cur.resource.type} />
          </>
        )}
        {actorLabel(cur) && <span className="muted"> · {actorLabel(cur)}</span>}
      </p>
      <h3>{cur.title}</h3>
      {cur.useCase && <p className="muted">Use case <span className="mono">{cur.useCase}</span></p>}
      {cur.resource && to && (
        <p>
          <SLink to={to}>{cur.resource.name}</SLink>
        </p>
      )}
      {opts.length > 1 && (
        <label className="field">
          <span>The way on ({opts.length} branches)</span>
          <select className="select" value={walk.choice} onChange={(e) => setWalk({ ...walk, choice: Number(e.target.value) })}>
            {opts.map((o, i) => (
              <option key={o.stepId} value={i}>
                {i + 1}. {flow.steps.find((s) => s.id === o.stepId)?.title ?? o.stepId}
                {o.label && o.label !== "triggers" ? ` (${o.label})` : ""}
              </option>
            ))}
          </select>
        </label>
      )}
      <div className="walk__btns">
        <button type="button" className="btn btn--ghost btn--sm" disabled={walk.path.length < 2} onClick={() => setWalk(back(walk))}>
          Back
        </button>
        {opts.length ? (
          <button type="button" className="btn btn--mint btn--sm" onClick={() => setWalk(advance(flow, walk))}>
            Next
          </button>
        ) : (
          <>
            <span className="muted">End of the flow.</span>
            <button type="button" className="btn btn--ghost btn--sm" onClick={() => setWalk(startWalk(walk.path[0]))}>
              Restart
            </button>
            <button type="button" className="btn btn--solid btn--sm" onClick={() => setWalk(undefined)}>
              Finish
            </button>
          </>
        )}
      </div>
    </div>
  );
}

function StepsTable({ flow }: { flow: Flow }) {
  const steps = ordered(flow);
  const title = (id: string) => flow.steps.find((s) => s.id === id)?.title ?? id;
  return (
    <div className="card card--flush">
      <div className="tbl-wrap">
        <table className="tbl tbl--compact tbl--steps">
          <caption className="sr">Steps of {flow.name}</caption>
          <thead>
            <tr>
              <th className="num c-idx">#</th>
              <th className="c-step">Step</th>
              <th className="hide-sm c-res">Resource</th>
              <th className="hide-md c-next">Leads to</th>
            </tr>
          </thead>
          <tbody>
            {steps.map((s, i) => (
              <tr key={s.id}>
                <td className="num c-idx">{i + 1}</td>
                <td className="c-step">
                  <span className="step-title">{s.title}</span>
                  {(actorLabel(s) || s.useCase) && (
                    <span className="sub">
                      {actorLabel(s)}
                      {actorLabel(s) && s.useCase && " · "}
                      {s.useCase && <span className="mono">{s.useCase}</span>}
                    </span>
                  )}
                </td>
                <td className="hide-sm c-res">
                  {s.resource ? (
                    <>
                      <span className="res-line">
                        <TypeBadge type={s.resource.type} /> <RefLink r={s.resource} />
                      </span>
                      {s.resource.id !== s.resource.name && (
                        <span className="sub mono clip1" title={s.resource.id}>
                          {s.resource.id}
                        </span>
                      )}
                    </>
                  ) : (
                    <span className="zero">—</span>
                  )}
                </td>
                <td className="hide-md c-next">
                  {s.next.length ? (
                    <ul className="nextlist">
                      {s.next.map((n) => (
                        <li key={n.stepId}>
                          {title(n.stepId)}
                          {n.label && n.label !== "triggers" ? <span className="muted"> ({n.label})</span> : null}
                        </li>
                      ))}
                    </ul>
                  ) : (
                    <span className="zero">end</span>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}

/** The journeys a stage of which names this flow (ADR 0012); hidden when there is none. */
function PartOfJourneys({ flow }: { flow: Flow }) {
  return (
    <section className="section" aria-labelledby="pj-title">
      <h2 className="section-title" id="pj-title">
        Part of journeys <span className="count">{flow.journeys.length}</span>
      </h2>
      <p className="muted">The end-to-end business stories this flow is a stage of.</p>
      <ul className="pjlist">
        {flow.journeys.map((j) => (
          <li key={j.id}>
            <TypeBadge type="journey" /> <RefLink r={j} />
          </li>
        ))}
      </ul>
    </section>
  );
}

export function FlowPage() {
  const { id = "" } = useParams();
  const fl = useApi<Flow>(`/v1/flows/${encodeURIComponent(id)}`);
  const [sp, setSp] = useSearchParams();
  const group = (GROUP_OPTIONS.find((g) => g.id === sp.get("group"))?.id ?? "none") as GroupBy;
  const owning = useOwning(fl.data, group !== "none");
  const groups = useMemo(() => (fl.data ? groupSteps(fl.data, group, owning) : new Map()), [fl.data, group, owning]);
  const [walk, setWalk] = useState<Walk>();
  const [height, setHeight] = useState<number>();
  const navigate = useNavigate();
  const openStep = (s: FlowStep) => {
    const to = s.resource ? refPath(s.resource) : undefined;
    if (to) navigate(withSnapshot(to, sp.get("snapshot")));
  };
  const setGroup = (g: GroupBy) => {
    const next = new URLSearchParams(sp);
    if (g === "none") next.delete("group");
    else next.set("group", g);
    setSp(next, { replace: true });
  };
  return (
    <Async state={fl} skeleton="page">
      {(x) => (
        <ResourcePage
          type="flow"
          id={x.id}
          name={x.name}
          owners={x.owners}
          summary={x.summary ?? `${x.source === "derived" ? "Derived from the business process" : "Authored in the catalog"}${x.process ? ` ${x.process}` : ""}${x.capability ? ` (capability ${x.capability})` : ""}.`}
          graph={false}
          quick={[
            { label: "Source", value: x.source === "derived" ? "derived from System Assets bundles" : "EventCatalog flows/" },
            { label: "Process", value: x.process ? <span className="mono">{x.process}</span> : undefined },
            { label: "Capability", value: x.capability ? <span className="mono">{x.capability}</span> : undefined },
            { label: "Domains", value: <RefChips refs={x.domains} /> },
            { label: "Systems", value: <RefChips refs={x.systems} /> },
            { label: "Steps", value: String(x.steps.length) },
            { label: "Journeys", value: x.journeys?.length ? <RefChips refs={x.journeys} /> : undefined },
          ]}
        >
          {x.journeys?.length > 0 && <PartOfJourneys flow={x} />}
          <section className="section" aria-labelledby="diag-title">
            <div className="flowbar">
              <h2 className="section-title" id="diag-title">
                Flow diagram
              </h2>
              <div className="gfield gfield--light">
                <span>Group by</span>
                <Seg label="Group by" value={group} onChange={setGroup} options={GROUP_OPTIONS.map((g) => ({ id: g.id, label: g.label }))} />
                {group !== "none" && <span className="muted">{groupCount(groups)} groups</span>}
              </div>
            </div>
            <ul className="flowlegend" aria-label="Line styles">
              <li>
                <LinkSample kind="event" /> event delivered (async)
              </li>
              <li>
                <LinkSample kind="rest" /> calls via REST (sync)
              </li>
              <li>
                <LinkSample kind="actor" /> next step in the same system
              </li>
            </ul>
            <div className="flowview">
              <div className="fdiag" style={height ? { height } : undefined}>
                <Suspense fallback={<div className="sk sk--block sk--dark sk--fill" />}>
                  <FlowDiagram flow={x} groups={groups} walked={walk?.path ?? []} current={walk?.path[walk.path.length - 1]} onOpen={openStep} onHeight={setHeight} />
                </Suspense>
              </div>
              <WalkCard flow={x} walk={walk} setWalk={setWalk} />
            </div>
          </section>
          <section className="section" aria-labelledby="steps-title">
            <h2 className="section-title" id="steps-title">
              Steps <span className="count">{x.steps.length}</span>
            </h2>
            <StepsTable flow={x} />
          </section>
        </ResourcePage>
      )}
    </Async>
  );
}
