import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { useSearchParams } from "react-router-dom";
import { useApi } from "../api/hooks";
import type { ApplicationSummary, Domain, Finding, Graph, GraphEdge, GraphNode, List, Relation } from "../api/types";
import { Boundary } from "../components/Boundary";
import { CytoGraph, type CytoHandle } from "../components/CytoGraph";
import { IconClose, IconFit, IconMinus, IconPanel, IconPlus } from "../components/Icons";
import { RelationList } from "../components/Relations";
import { appPath, AssetKinds, DomainChip, domainPath, ErrorState, eventPath, impactPath, KindChip, ProvTag, SLink, TechTag } from "../components/ui";
import { parse } from "../lib/expr";
import { KIND_LABEL, shortType, TECH_LABEL } from "../lib/format";
import { apiParams, LAYOUTS, PROVS, readView, STREAMS, TECHS, writeView, type GraphView } from "../lib/graphState";

function Pop({ label, children, right }: { label: ReactNode; children: ReactNode; right?: boolean }) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent | KeyboardEvent) => {
      if (e instanceof KeyboardEvent ? e.key === "Escape" : !ref.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", close);
    document.addEventListener("keydown", close);
    return () => {
      document.removeEventListener("mousedown", close);
      document.removeEventListener("keydown", close);
    };
  }, [open]);
  return (
    <div className="pop" ref={ref}>
      <button type="button" className="btn btn--dark btn--sm" aria-expanded={open} onClick={() => setOpen((o) => !o)}>
        {label} <span aria-hidden="true">▾</span>
      </button>
      {open && <div className={`pop__panel${right ? " pop__panel--right" : ""}`}>{children}</div>}
    </div>
  );
}

function ExprInput({ id, label, value, placeholder, onCommit }: { id: string; label: string; value: string; placeholder: string; onCommit: (v: string) => void }) {
  const [text, setText] = useState(value);
  useEffect(() => setText(value), [value]);
  useEffect(() => {
    if (text === value) return;
    const t = setTimeout(() => onCommit(text), 450);
    return () => clearTimeout(t);
  }, [text, value, onCommit]);
  const errors = parse(text).errors;
  return (
    <div className="gtool__grp gtool__find">
      <label className="gtool__label" htmlFor={id}>
        {label}
      </label>
      <input
        id={id}
        className={`input mono${errors.length ? " input--bad" : ""}`}
        value={text}
        placeholder={placeholder}
        spellCheck={false}
        aria-invalid={errors.length > 0}
        aria-describedby={errors.length ? `${id}-err` : "expr-help"}
        onChange={(e) => setText(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter") onCommit(text);
          if (e.key === "Escape") {
            setText("");
            onCommit("");
          }
        }}
      />
      {errors.length > 0 && (
        <span id={`${id}-err`} className="sr" role="status">
          {errors.join("; ")}
        </span>
      )}
    </div>
  );
}

function Legend() {
  const shape = (d: ReactNode) => (
    <span className="lg-shape" aria-hidden="true">
      <svg viewBox="0 0 20 20">{d}</svg>
    </span>
  );
  return (
    <div className="legend" role="region" aria-label="Legend">
      <div>
        <h3>Edges · technology</h3>
        <ul>
          {TECHS.map((t) => (
            <li key={t}>
              <TechTag t={t} />
              <span className="muted">{t === "rest" ? "caller → provider" : t === "event" ? "producer → consumer" : t === "mcp" ? "agent tool call" : "agent-to-agent"}</span>
            </li>
          ))}
        </ul>
      </div>
      <div>
        <h3>Edges · provenance</h3>
        <ul>
          <li>
            <ProvTag p="declared" /> <span className="muted">system bundle interactions.yaml</span>
          </li>
          <li>
            <ProvTag p="derived" /> <span className="muted">ecosystem AsyncAPI copies</span>
          </li>
          <li>
            <ProvTag p="pinned" /> <span className="muted">consumer's contracts/pinned.json</span>
          </li>
        </ul>
      </div>
      <div>
        <h3>Nodes</h3>
        <ul>
          <li>
            {shape(<circle className="lg-fill" cx="10" cy="10" r="7" />)} Bounded context <span className="muted">(thick ring = Core)</span>
          </li>
          <li>{shape(<rect className="lg-fill" x="3" y="4" width="14" height="12" rx="3" />)} Experience</li>
          <li>{shape(<path className="lg-fill" d="M6 3.5h8l4 6.5-4 6.5H6L2 10z" />)} Agent</li>
          <li>{shape(<path className="lg-fill" d="M10 2.5 17.5 10 10 17.5 2.5 10z" />)} Platform</li>
          <li>{shape(<circle className="lg-fill" cx="10" cy="10" r="7" strokeDasharray="3 2" />)} Test double</li>
          <li>{shape(<path className="lg-ev" d="M10 4 16 10 10 16 4 10z" />)} CloudEvents type (event graph)</li>
          <li>{shape(<rect className="lg-box" x="1.5" y="3" width="17" height="14" rx="3" />)} Domain box</li>
          <li>{shape(<circle className="lg-attn" cx="10" cy="10" r="6.5" />)} Has warning / error findings</li>
        </ul>
        <p className="help">Node size grows with inbound edges (Kiali ranking). Double-click a node for its detail graph.</p>
      </div>
    </div>
  );
}

function AppPanel({ node, onFocus }: { node: GraphNode; onFocus: () => void }) {
  const app = useApi<ApplicationSummary & { purpose?: string }>(`/v1/applications/${encodeURIComponent(node.id)}`);
  return (
    <>
      <div>
        <div className="id">{node.id}</div>
        <h2>{node.label}</h2>
      </div>
      <div className="chips">
        {node.domainId && <DomainChip id={node.domainId} />}
        {node.kind && <KindChip k={node.kind} />}
        {node.classification && <span className="chip">{node.classification}</span>}
        {app.data && <AssetKinds kinds={app.data.assetKinds} />}
      </div>
      <Metrics n={node} />
      {app.data?.purpose && <p className="muted">{app.data.purpose}</p>}
      <div className="links">
        <SLink className="btn btn--solid btn--sm" to={appPath(node.id)}>
          Open application
        </SLink>
        <button type="button" className="btn btn--ghost btn--sm" onClick={onFocus}>
          Detail graph
        </button>
        <SLink className="btn btn--ghost btn--sm" to={impactPath(`application:${node.id}`)}>
          Impact
        </SLink>
      </div>
    </>
  );
}

function Metrics({ n }: { n: GraphNode }) {
  return (
    <div className="metrics">
      <div>
        <b>{n.metrics.inbound}</b>
        <span>inbound</span>
      </div>
      <div>
        <b>{n.metrics.outbound}</b>
        <span>outbound</span>
      </div>
      <div>
        <b>{n.metrics.rank ? `#${n.metrics.rank}` : "—"}</b>
        <span>rank</span>
      </div>
      <div>
        <b>{n.findings}</b>
        <span>findings</span>
      </div>
    </div>
  );
}

function EdgePanel({ edge, nodes }: { edge: GraphEdge; nodes: Map<string, GraphNode> }) {
  const appEnds = !edge.from.startsWith("event:") && !edge.to.startsWith("event:") && nodes.get(edge.from)?.type === "application";
  const rel = useApi<List<Relation>>(appEnds ? "/v1/relations" : null, { from: edge.from, to: edge.to, technology: edge.technology });
  const label = (id: string) => nodes.get(id)?.label ?? id;
  const items = (rel.data?.items ?? []).filter((r) => edge.relationIds.includes(r.id));
  return (
    <>
      <div>
        <div className="id">{edge.technology} edge</div>
        <h2>
          {label(edge.from)} → {label(edge.to)}
        </h2>
      </div>
      <div className="chips">
        <TechTag t={edge.technology} />
        {edge.provenance.map((p) => (
          <ProvTag key={p} p={p} />
        ))}
      </div>
      <p className="muted">
        {edge.weight} relation{edge.weight === 1 ? "" : "s"} merged{edge.label ? ` · ${edge.label}` : ""}.
      </p>
      {edge.from.startsWith("event:") && (
        <p>
          <SLink to={eventPath(edge.from.slice(6))}>{shortType(edge.from.slice(6))}</SLink> consumed by <SLink to={appPath(edge.to)}>{edge.to}</SLink>
        </p>
      )}
      {edge.to.startsWith("event:") && (
        <p>
          <SLink to={appPath(edge.from)}>{edge.from}</SLink> publishes <SLink to={eventPath(edge.to.slice(6))}>{shortType(edge.to.slice(6))}</SLink>
        </p>
      )}
      {appEnds && rel.error && <ErrorState error={rel.error} />}
      {appEnds && items.length > 0 && (
        <div className="card card--flush">
          <RelationList items={items} />
        </div>
      )}
    </>
  );
}

function DomainPanel({ id, label, onOnly, onDrill }: { id: string; label: string; onOnly: () => void; onDrill: () => void }) {
  const d = useApi<List<Domain>>("/v1/domains");
  const dom = d.data?.items.find((x) => x.id === id);
  return (
    <>
      <div>
        <div className="id">domain · {id}</div>
        <h2>{label}</h2>
      </div>
      {dom && (
        <>
          <p className="muted">{dom.summary}</p>
          <div className="metrics">
            <div>
              <b>{dom.applicationCount}</b>
              <span>apps</span>
            </div>
            <div>
              <b>{dom.eventTypeCount}</b>
              <span>events</span>
            </div>
            <div>
              <b>{dom.typeOrg === "retailnetwork" ? "RN" : "WH"}</b>
              <span>org</span>
            </div>
            <div>
              <b>—</b>
              <span>&nbsp;</span>
            </div>
          </div>
        </>
      )}
      <div className="links">
        <SLink className="btn btn--solid btn--sm" to={domainPath(id)}>
          Open domain
        </SLink>
        <button type="button" className="btn btn--ghost btn--sm" onClick={onOnly}>
          Only this domain
        </button>
        <button type="button" className="btn btn--ghost btn--sm" onClick={onDrill}>
          Applications
        </button>
      </div>
    </>
  );
}

function Summary({ graph, onPick }: { graph: Graph; onPick: (id: string) => void }) {
  const leaf = graph.nodes.filter((n) => !(n.type === "domain" && graph.nodes.some((m) => m.parent === n.id)));
  const ranked = leaf.filter((n) => n.type !== "event").sort((a, b) => a.metrics.rank - b.metrics.rank || a.label.localeCompare(b.label));
  const byTech = TECHS.map((t) => [t, graph.edges.filter((e) => e.technology === t).length] as const);
  return (
    <>
      <div>
        <div className="id">graph · {graph.snapshot.id}</div>
        <h2>
          {leaf.length} nodes · {graph.edges.length} edges
        </h2>
      </div>
      <div className="techsum">
        {byTech.map(([t, n]) => (
          <div key={t}>
            <TechTag t={t} />
            <span className="num">{n}</span>
          </div>
        ))}
      </div>
      <div>
        <div className="gpanel__title">Ranked by inbound edges</div>
        <ul className="nodelist" aria-label="Nodes ranked by inbound edges">
          {ranked.slice(0, 60).map((n) => (
            <li key={n.id}>
              <button type="button" onClick={() => onPick(n.id)}>
                <span className="rank">#{n.metrics.rank}</span>
                <span className="lbl">{n.label}</span>
                <span className="in">{n.metrics.inbound} in</span>
              </button>
            </li>
          ))}
        </ul>
      </div>
      <p className="help muted">Click a node or edge to inspect it; double-click (or Enter on the canvas) opens its detail graph.</p>
    </>
  );
}

export default function GraphPage() {
  const [sp, setSp] = useSearchParams();
  const view = useMemo(() => readView(sp), [sp]);
  const set = (patch: Partial<GraphView>) => setSp(writeView({ ...view, ...patch }, sp), { replace: false });
  const setRef = useRef(set);
  useEffect(() => {
    setRef.current = set;
  });
  const commitFind = useMemo(() => (v: string) => setRef.current({ find: v }), []);
  const commitHide = useMemo(() => (v: string) => setRef.current({ hide: v, sel: undefined }), []);
  const graph = useApi<Graph>("/v1/graph", apiParams(view));
  const domains = useApi<List<Domain>>("/v1/domains");
  const attn = useApi<List<Finding>>("/v1/findings", { severity: "error,warning" });
  const attention = useMemo(() => new Set((attn.data?.items ?? []).map((f) => f.applicationId ?? f.subjectId)), [attn.data]);
  const find = useMemo(() => parse(view.find).expr, [view.find]);
  const hide = useMemo(() => parse(view.hide).expr, [view.hide]);
  const cy = useRef<CytoHandle>(null);
  const [stats, setStats] = useState({ visibleNodes: 0, visibleEdges: 0, found: 0 });
  const [legend, setLegend] = useState(false);
  const [lastGraph, setLastGraph] = useState<Graph>();
  useEffect(() => {
    if (graph.data) setLastGraph(graph.data);
  }, [graph.data]);
  const shown = graph.data ?? lastGraph;
  const nodes = useMemo(() => new Map((shown?.nodes ?? []).map((n) => [n.id, n])), [shown]);
  const edges = useMemo(() => new Map((shown?.edges ?? []).map((e) => [`e:${e.id}`, e])), [shown]);
  const boxIds = useMemo(() => new Set((shown?.nodes ?? []).filter((n) => n.parent).map((n) => n.parent!)), [shown]);
  const selNode = view.sel ? nodes.get(view.sel) : undefined;
  const selEdge = view.sel ? edges.get(view.sel) : undefined;

  const focusOn = (n: GraphNode) => {
    if (n.type === "domain" && boxIds.has(n.id)) set({ domains: [n.id], sel: undefined, focus: undefined });
    else set({ focus: n.id, depth: view.focus === n.id ? view.depth : 1, sel: n.id });
  };
  const toggle = <T extends string>(xs: T[], x: T) => (xs.includes(x) ? xs.filter((y) => y !== x) : [...xs, x]);
  const focusLabel = view.focus ? (nodes.get(view.focus)?.label ?? view.focus) : undefined;

  return (
    <div className="gpage">
      <h1 className="sr">Landscape graph</h1>
      <div className="gtool" role="toolbar" aria-label="Graph controls">
        <div className="gtool__grp">
          <span className="gtool__label" id="gran-label">
            Graph
          </span>
          <div className="seg" role="group" aria-labelledby="gran-label">
            {(["domain", "application", "event"] as const).map((g) => (
              <button key={g} type="button" aria-pressed={view.granularity === g} onClick={() => set({ granularity: g, focus: undefined, sel: undefined })}>
                {g === "domain" ? "Domains" : g === "application" ? "Applications" : "Events"}
              </button>
            ))}
          </div>
        </div>
        <Pop label={`Display`}>
          <fieldset>
            <legend>Technology</legend>
            {TECHS.map((t) => (
              <label key={t} className="check">
                <input type="checkbox" checked={view.tech.includes(t)} onChange={() => set({ tech: toggle(view.tech, t) })} />
                <TechTag t={t} />
              </label>
            ))}
          </fieldset>
          <fieldset>
            <legend>Provenance</legend>
            {PROVS.map((p) => (
              <label key={p} className="check">
                <input type="checkbox" checked={view.prov.includes(p)} onChange={() => set({ prov: toggle(view.prov, p) })} />
                <ProvTag p={p} />
              </label>
            ))}
          </fieldset>
          <fieldset>
            <legend>Event streams</legend>
            {STREAMS.map((s) => (
              <label key={s} className="check">
                <input type="checkbox" checked={view.streams.includes(s)} onChange={() => set({ streams: toggle(view.streams, s) })} />
                <span>{s === "events" ? "Integration (.events)" : "Analytics (.analytics)"}</span>
              </label>
            ))}
          </fieldset>
          <fieldset>
            <legend>Show</legend>
            <label className="check">
              <input type="checkbox" checked={view.boxes} onChange={() => set({ boxes: !view.boxes })} disabled={view.granularity === "domain"} />
              <span>Domain boxes</span>
            </label>
            <label className="check">
              <input type="checkbox" checked={view.labels} onChange={() => set({ labels: !view.labels })} />
              <span>Edge labels</span>
            </label>
            <label className="check">
              <input type="checkbox" checked={view.rank} onChange={() => set({ rank: !view.rank })} />
              <span>Rank badges</span>
            </label>
          </fieldset>
        </Pop>
        <Pop label={view.domains.length ? `Domains · ${view.domains.length}` : "All domains"}>
          <fieldset>
            <legend>Domains</legend>
            {(domains.data?.items ?? []).map((d) => (
              <label key={d.id} className="check">
                <input type="checkbox" checked={view.domains.includes(d.id)} onChange={() => set({ domains: toggle(view.domains, d.id), focus: undefined })} />
                <span>
                  {d.name} <span className="muted">· {d.applicationCount}</span>
                </span>
              </label>
            ))}
          </fieldset>
          {view.domains.length > 0 && (
            <button type="button" className="btn btn--dark btn--sm" onClick={() => set({ domains: [] })}>
              Clear domain filter
            </button>
          )}
        </Pop>
        <div className="gtool__grp">
          <label className="gtool__label" htmlFor="layout-select">
            Layout
          </label>
          <select id="layout-select" className="select" value={view.layout} onChange={(e) => set({ layout: e.target.value as GraphView["layout"] })}>
            {LAYOUTS.map((l) => (
              <option key={l.id} value={l.id}>
                {l.label}
              </option>
            ))}
          </select>
        </div>
        <ExprInput id="find" label="Find" value={view.find} placeholder="name = order-management, inbound > 5" onCommit={commitFind} />
        <ExprInput id="hide" label="Hide" value={view.hide} placeholder="kind = platform or tech = mcp" onCommit={commitHide} />
        <Pop label="?" right>
          <div className="help" id="expr-help">
            <p>
              <b>Find</b> highlights, <b>Hide</b> removes. Combine clauses with <code>and</code> / <code>or</code>, negate with <code>!</code>.
            </p>
            <p>
              Nodes: <code>name</code> <code>domain</code> <code>kind</code> <code>classification</code> <code>inbound</code> <code>outbound</code> <code>rank</code> <code>findings</code> <code>orphan</code>
            </p>
            <p>
              Edges: <code>tech</code> <code>prov</code> <code>weight</code> <code>from</code> <code>to</code>
            </p>
            <p>
              Operators: <code>=</code> <code>!=</code> <code>&gt;</code> <code>&lt;</code> <code>&gt;=</code> <code>&lt;=</code> <code>~</code> (contains). Bare text matches names.
            </p>
            <p>
              e.g. <code>domain = wes and inbound &gt;= 4</code>, <code>prov = pinned</code>, <code>!kind = bounded-context</code>
            </p>
          </div>
        </Pop>
        {view.focus && (
          <div className="focuschip" role="group" aria-label="Node detail graph">
            <span>Focus</span>
            <b title={view.focus}>{focusLabel}</b>
            <label className="sr" htmlFor="depth-select">
              Depth
            </label>
            <select id="depth-select" className="select" value={view.depth} onChange={(e) => set({ depth: Number(e.target.value) })}>
              {[1, 2, 3, 4].map((d) => (
                <option key={d} value={d}>
                  {d} hop{d > 1 ? "s" : ""}
                </option>
              ))}
            </select>
            <button type="button" className="iconbtn" onClick={() => set({ focus: undefined })}>
              <IconClose label="Leave detail graph" />
            </button>
          </div>
        )}
      </div>

      <div className="gbody">
        <div className="canvas-wrap">
          <Boundary fallback={(err) => <div className="goverlay"><div className="state state--error" role="alert"><h2>The graph could not be drawn</h2><p>{err.message}</p></div></div>}>
          {shown && (
            <CytoGraph
              ref={cy}
              graph={shown}
              layout={view.layout}
              boxes={view.boxes && view.granularity !== "domain" && view.layout !== "concentric"}
              edgeLabels={view.labels || view.granularity === "domain"}
              rankBadges={view.rank}
              attention={attention}
              find={find}
              hide={hide}
              selected={view.sel}
              focus={view.focus}
              ariaLabel={`Landscape graph, ${view.granularity} granularity, ${shown.nodes.length} nodes and ${shown.edges.length} edges. Arrow keys pan, plus and minus zoom, 0 fits, Enter opens the detail graph of the selected node. The side panel lists every node.`}
              onSelect={(id) => set({ sel: id, panel: id ? true : view.panel })}
              onFocus={focusOn}
              onStats={setStats}
            />
          )}
          </Boundary>
          <div className="gstatus" aria-live="polite">
            {shown && (
              <>
                <b>{stats.visibleNodes}</b> nodes · <b>{stats.visibleEdges}</b> edges{view.find && ` · ${stats.found} found`} · {shown.snapshot.id}
              </>
            )}
          </div>
          {graph.loading && (
            <div className="goverlay" aria-hidden={!!shown}>
              <div className="gspin" role="status" aria-label="Loading graph" />
            </div>
          )}
          {graph.error && (
            <div className="goverlay">
              <ErrorState error={graph.error} onRetry={graph.reload} />
            </div>
          )}
          {graph.data && graph.data.edges.length === 0 && graph.data.nodes.length === 0 && (
            <div className="goverlay">
              <div className="state">
                <h2>Nothing to draw</h2>
                <p>No node matches these filters. Re-enable a technology, provenance or domain.</p>
              </div>
            </div>
          )}
          <button type="button" className="btn btn--dark btn--sm legend-btn" aria-expanded={legend} onClick={() => setLegend((l) => !l)}>
            Legend
          </button>
          {legend && <Legend />}
          <div className="zoom">
            <button type="button" className="iconbtn" onClick={() => cy.current?.zoomIn()}>
              <IconPlus label="Zoom in" />
            </button>
            <button type="button" className="iconbtn" onClick={() => cy.current?.zoomOut()}>
              <IconMinus label="Zoom out" />
            </button>
            <button type="button" className="iconbtn" onClick={() => cy.current?.fit()}>
              <IconFit label="Fit to screen" />
            </button>
          </div>
        </div>

        <aside className="gpanel" data-open={view.panel} aria-label="Selection details">
          <div className="gpanel__head">
            {view.panel && <span className="gpanel__title">{selNode ? (selNode.type === "domain" ? "Domain" : selNode.type === "event" ? "Event type" : (KIND_LABEL[selNode.kind ?? ""] ?? "Node")) : selEdge ? `${TECH_LABEL[selEdge.technology]} edge` : "Graph summary"}</span>}
            {view.panel && view.sel && (
              <button type="button" className="iconbtn" onClick={() => set({ sel: undefined })}>
                <IconClose label="Clear selection" />
              </button>
            )}
            <button type="button" className="iconbtn" aria-expanded={view.panel} onClick={() => set({ panel: !view.panel })}>
              <IconPanel label={view.panel ? "Collapse side panel" : "Expand side panel"} flip={view.panel} />
            </button>
            {!view.panel && <span className="gpanel__title sr">Side panel collapsed</span>}
          </div>
          {view.panel && shown && (
            <div className="gpanel__body">
              {selNode?.type === "application" && <AppPanel node={selNode} onFocus={() => focusOn(selNode)} />}
              {selNode?.type === "event" && (
                <>
                  <div>
                    <div className="id">{selNode.id.slice(6)}</div>
                    <h2>{selNode.label}</h2>
                  </div>
                  <Metrics n={selNode} />
                  <div className="links">
                    <SLink className="btn btn--solid btn--sm" to={eventPath(selNode.id.slice(6))}>
                      Open event type
                    </SLink>
                    <SLink className="btn btn--ghost btn--sm" to={impactPath(`event:${selNode.id.slice(6)}`)}>
                      Impact
                    </SLink>
                    <button type="button" className="btn btn--ghost btn--sm" onClick={() => focusOn(selNode)}>
                      Detail graph
                    </button>
                  </div>
                </>
              )}
              {selNode?.type === "domain" && (
                <DomainPanel
                  id={selNode.id}
                  label={selNode.label}
                  onOnly={() => set({ domains: [selNode.id], sel: undefined })}
                  onDrill={() => set({ granularity: "application", domains: [selNode.id], sel: undefined, focus: undefined })}
                />
              )}
              {selEdge && <EdgePanel edge={selEdge} nodes={nodes} />}
              {!selNode && !selEdge && (
                <Summary
                  graph={shown}
                  onPick={(id) => {
                    set({ sel: id });
                    cy.current?.center(id);
                  }}
                />
              )}
            </div>
          )}
        </aside>
      </div>
    </div>
  );
}
