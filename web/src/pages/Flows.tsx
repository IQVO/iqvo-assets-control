import { lazy, Suspense, useEffect, useMemo, useState } from "react";
import { useNavigate, useParams, useSearchParams } from "react-router-dom";
import { api } from "../api/client";
import { useApi, useSnapshotId } from "../api/hooks";
import type { Flow, FlowList, FlowStep, Message, MessageList } from "../api/types";
import { ResourcePage } from "../components/ResourcePage";
import { Async, Num, PageHeader, Pager, RefChips, RefLink, Seg, SLink, TypeBadge, usePaged, withSnapshot } from "../components/ui";
import { advance, back, GROUP_OPTIONS, groupCount, groupSteps, nextOf, ordered, owningIndex, roots, startWalk, type GroupBy, type Walk } from "../lib/flow";
import { refPath } from "../lib/paths";
import { DomainSelect, useUrlFilter } from "./Systems";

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
      <Async state={fl}>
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

/** Messages of the flow's systems: who owns each step's message (for Group by). */
function useOwning(flow: Flow | undefined, enabled: boolean) {
  const snapshot = useSnapshotId();
  const [msgs, setMsgs] = useState<Message[]>();
  const ids = flow?.systems.map((s) => s.id).join(",") ?? "";
  useEffect(() => {
    if (!enabled || !ids) return;
    let live = true;
    Promise.all(ids.split(",").map((id) => api.get<MessageList>("/v1/messages", { system: id, snapshot })))
      .then((rs) => live && setMsgs(rs.flatMap((r) => r.items)))
      .catch(() => live && setMsgs([]));
    return () => {
      live = false;
    };
  }, [ids, enabled, snapshot]);
  return useMemo(() => owningIndex(msgs ?? []), [msgs]);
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
        {cur.actor && <span className="muted"> · {cur.actor.kind} {cur.actor.name}</span>}
      </p>
      <h3>{cur.title}</h3>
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
        <table className="tbl tbl--compact tbl--wrap">
          <caption className="sr">Steps of {flow.name}</caption>
          <thead>
            <tr>
              <th className="num">#</th>
              <th>Step</th>
              <th className="hide-sm">Resource</th>
              <th className="hide-md">Leads to</th>
            </tr>
          </thead>
          <tbody>
            {steps.map((s, i) => (
              <tr key={s.id}>
                <td className="num">{i + 1}</td>
                <td>
                  {s.title}
                  {s.actor && <span className="sub">{s.actor.kind}: {s.actor.name}</span>}
                </td>
                <td className="hide-sm">{s.resource ? <><TypeBadge type={s.resource.type} /> <RefLink r={s.resource} /></> : <span className="zero">—</span>}</td>
                <td className="hide-md">{s.next.length ? s.next.map((n) => title(n.stepId)).join(" · ") : <span className="zero">end</span>}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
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
    <Async state={fl}>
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
          ]}
        >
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
            <div className="flowview">
              <div className="mini mini--flow">
                <Suspense fallback={null}>
                  <FlowDiagram flow={x} groups={groups} walked={walk?.path ?? []} current={walk?.path[walk.path.length - 1]} onOpen={openStep} />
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
