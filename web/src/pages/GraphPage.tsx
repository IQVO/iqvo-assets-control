// Architecture graph (EventCatalog's /visualiser/graph): Lens picker, Detail
// control, search -> focus pill with Depth 1/2/3, "You are here", filters,
// legend with counts, URL state, click to focus and double-click to open the
// resource page; plus the Kiali-style Topology mode (ranking, sizes by inbound
// edges, layouts). At the fleet's scale the canvas caps the nodes it draws and
// says so.
import { useMemo, useRef, useState } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import { useApi } from "../api/hooks";
import type { Graph, GraphNode, SearchHit } from "../api/types";
import { GraphCanvas, type GraphCanvasHandle } from "../components/GraphCanvas";
import { IconClose, IconFit, IconMinus, IconPlus } from "../components/Icons";
import { SearchBox } from "../components/Search";
import { ErrorState, ProvTag, Seg, SLink, TypeBadge, withSnapshot } from "../components/ui";
import { typeLabel, PROVS } from "../lib/format";
import { typeCounts, type ViewModel } from "../lib/graphModel";
import { apiParams, CAPS, FILTER_TYPES, LENS_LAYERS, LENSES, PROVENANCES, readView, STREAMS, UI_DEFAULT_DETAIL, writeView, type GraphView } from "../lib/graphState";
import { impactPath, refPath } from "../lib/paths";

function Filters({ v, set }: { v: GraphView; set: (p: Partial<GraphView>) => void }) {
  const [open, setOpen] = useState(false);
  const n = v.types.length + v.prov.length + v.streams.length;
  const toggle = <T extends string>(xs: T[], x: T) => (xs.includes(x) ? xs.filter((y) => y !== x) : [...xs, x]);
  return (
    <div className="pop">
      <button type="button" className="btn btn--dark btn--sm" aria-expanded={open} onClick={() => setOpen((o) => !o)}>
        Filters{n ? ` · ${n}` : ""}
      </button>
      {open && (
        <div className="pop__panel" role="group" aria-label="Graph filters">
          <fieldset>
            <legend>Resource types</legend>
            {FILTER_TYPES.map((t) => (
              <label key={t} className="check">
                <input type="checkbox" checked={v.types.includes(t)} onChange={() => set({ types: toggle(v.types, t) })} />
                <span className={`dot dot--${t}`} aria-hidden="true" />
                {typeLabel(t, true)}
              </label>
            ))}
          </fieldset>
          <fieldset>
            <legend>Provenance</legend>
            {PROVENANCES.map((p) => (
              <label key={p} className="check">
                <input type="checkbox" checked={v.prov.includes(p)} onChange={() => set({ prov: toggle(v.prov, p) })} />
                <ProvTag p={p} />
              </label>
            ))}
          </fieldset>
          <fieldset>
            <legend>Streams</legend>
            {STREAMS.map((s) => (
              <label key={s} className="check">
                <input type="checkbox" checked={v.streams.includes(s)} onChange={() => set({ streams: toggle(v.streams, s) })} />
                {s}
              </label>
            ))}
          </fieldset>
          <p className="help">Nothing ticked = no filter. Types limit the lens's layers; provenance keeps relationships seen by one of them.</p>
          {n > 0 && (
            <button type="button" className="btn btn--dark btn--sm" onClick={() => set({ types: [], prov: [], streams: [] })}>
              Clear filters
            </button>
          )}
        </div>
      )}
    </div>
  );
}

function Legend({ vm }: { vm?: ViewModel }) {
  const [open, setOpen] = useState(() => typeof window === "undefined" || !window.matchMedia?.("(max-width: 1280px)").matches);
  const counts = vm ? typeCounts(vm.nodes) : [];
  return (
    <div className="gcard gcard--br legend" data-open={open}>
      <button type="button" className="legend__toggle" aria-expanded={open} onClick={() => setOpen((o) => !o)}>
        Legend
      </button>
      {open && (
        <div className="legend__body">
          <h3>Resources</h3>
          <ul>
            {counts.map(([t, n]) => (
              <li key={t}>
                <span className={`dot dot--${t}`} aria-hidden="true" />
                {typeLabel(t, true)} <span className="num">({n.toLocaleString("en")})</span>
              </li>
            ))}
          </ul>
          <details className="legend__more">
          <summary>Edges and provenance</summary>
          <h3>Edges</h3>
          <ul>
            <li><span className="ln ln--event" aria-hidden="true" />events</li>
            <li><span className="ln ln--rest" aria-hidden="true" />REST calls, commands</li>
            <li><span className="ln ln--query" aria-hidden="true" />queries</li>
            <li><span className="ln ln--owns" aria-hidden="true" />owns, triggers</li>
          </ul>
          <h3>Provenance</h3>
          <ul>
            {PROVS.map((p) => (
              <li key={p}>
                <ProvTag p={p} />
              </li>
            ))}
          </ul>
          <p className="help">Amber halo = the resource has findings.</p>
          </details>
        </div>
      )}
    </div>
  );
}

function NodeList({ vm, onFocus }: { vm?: ViewModel; onFocus: (n: GraphNode) => void }) {
  const top = useMemo(() => (vm ? [...vm.nodes].filter((n) => !n.box || n.hub).sort((a, b) => b.inbound + b.outbound - (a.inbound + a.outbound)).slice(0, 60) : []), [vm]);
  if (!vm) return null;
  return (
    <details className="gnodes">
      <summary>
        Resources in view <span className="num">{vm.nodes.length.toLocaleString("en")}</span>
      </summary>
      <p className="help">The best-connected first. Focus one, or open its page.</p>
      <ul className="nodelist">
        {top.map((n) => (
          <li key={n.id}>
            <button type="button" onClick={() => onFocus(n.node)}>
              <span className={`dot dot--${n.type}`} aria-hidden="true" />
              <span className="lbl">{n.label}</span>
              <span className="in" title="inbound / outbound edges">
                {n.inbound}/{n.outbound}
              </span>
            </button>
            {refPath(n.node.ref) && (
              <SLink to={refPath(n.node.ref)!} className="nodelist__open" aria-label={`Open ${n.label}`}>
                Open
              </SLink>
            )}
          </li>
        ))}
      </ul>
    </details>
  );
}

export default function GraphPage() {
  const [sp, setSp] = useSearchParams();
  const v = readView(sp);
  const navigate = useNavigate();
  const canvas = useRef<GraphCanvasHandle>(null);
  const [vm, setVm] = useState<ViewModel>();
  const set = (p: Partial<GraphView>) => setSp(writeView({ ...v, ...p }, sp));
  const g = useApi<Graph>("/v1/graph", apiParams(v));
  const layers = LENS_LAYERS[v.lens];
  const lens = LENSES.find((l) => l.id === v.lens)!;
  const focusRef = g.data?.focus;
  const snap = sp.get("snapshot");
  // the toolbar cards float over the canvas on wide screens (a toolbar above it on narrow ones)
  const wide = typeof window !== "undefined" && window.matchMedia?.("(min-width: 1101px)").matches;

  const focusOn = (key: string) => set({ focus: key });
  const open = (n: GraphNode) => {
    const to = refPath(n.ref);
    if (to) navigate(withSnapshot(to, snap));
  };
  const pick = (h: SearchHit) => focusOn(`${h.type}:${h.id}`);

  return (
    <div className="gpage">
      <h1 className="sr">Architecture graph</h1>
      <div className="gbar">
        <div className="gcard gcard--tl">
          <label className="gfield">
            <span>Lens</span>
            <select className="select select--dark" value={v.lens} title={lens.hint} onChange={(e) => set({ lens: e.target.value, detail: UI_DEFAULT_DETAIL[e.target.value], types: [] })}>
              {LENSES.map((l) => (
                <option key={l.id} value={l.id}>
                  {l.label}
                </option>
              ))}
            </select>
          </label>
          {layers > 1 && (
            <div className="gfield">
              <span id="detail-label">Detail</span>
              <Seg
                dark
                label="Detail"
                value={v.detail}
                onChange={(d) => set({ detail: d })}
                options={[...Array.from({ length: layers }, (_, i) => ({ id: String(i + 1), label: String(i + 1), title: `${i + 1} layer${i ? "s" : ""} out from the lens hubs` })), { id: "all", label: "All", title: "Everything the lens can show" }]}
              />
            </div>
          )}
          <div className="gfield">
            <span>View</span>
            <Seg dark label="View mode" value={v.mode} onChange={(m) => set({ mode: m })} options={[{ id: "map", label: "Map" }, { id: "topology", label: "Topology", title: "Kiali-style: ranking by inbound edges, sizes, edge weights" }]} />
          </div>
          {v.mode === "topology" && (
            <label className="gfield">
              <span>Layout</span>
              <select className="select select--dark" value={v.layout} onChange={(e) => set({ layout: e.target.value as GraphView["layout"] })}>
                <option value="fcose">Clustered</option>
                <option value="dagre">Flow (left → right)</option>
                <option value="concentric">Rank rings</option>
              </select>
            </label>
          )}
          <Filters v={v} set={set} />
        </div>
        <div className="gcard gcard--tr">
          {v.focus ? (
            <>
              <div className="focuspill" role="group" aria-label="Focused resource">
                <span className={`dot dot--${focusRef?.type ?? v.focus.split(":")[0]}`} aria-hidden="true" />
                <b>{focusRef?.name ?? v.focus.slice(v.focus.indexOf(":") + 1)}</b>
                <span className="focuspill__type">{typeLabel(focusRef?.type ?? v.focus.split(":")[0])}</span>
                <button type="button" className="iconbtn iconbtn--sm" onClick={() => set({ focus: undefined, depth: 1 })}>
                  <IconClose label="Clear focus" />
                </button>
              </div>
              <div className="gfield">
                <span>Depth</span>
                <Seg dark label="Depth" value={String(v.depth)} onChange={(d) => set({ depth: Number(d) })} options={["1", "2", "3"].map((d) => ({ id: d, label: d }))} />
              </div>
            </>
          ) : (
            <SearchBox dark onPick={pick} label="Search and focus" placeholder="Search & focus…" types={["domain", "subdomain", "system", "service", "event", "command", "query", "channel", "user", "team"]} />
          )}
        </div>
      </div>
      <div className="gcanvas canvas-wrap">
        {g.error ? (
          <div className="goverlay">
            <ErrorState error={g.error} onRetry={g.reload} />
          </div>
        ) : g.data ? (
          <GraphCanvas ref={canvas} graph={g.data} lens={v.lens} mode={v.mode} layout={v.mode === "topology" ? v.layout : "fcose"} focus={g.data.focus ? `${g.data.focus.type}:${g.data.focus.id}` : undefined} max={v.cap} ariaLabel={`Architecture graph, ${lens.label} lens${focusRef ? `, focused on ${focusRef.name}` : ""}. Click a node to focus it, double-click to open its page.`} onTap={(n) => focusOn(n.id)} onOpen={open} onModel={setVm} topInset={wide ? 80 : 0} />
        ) : (
          <div className="goverlay" role="status">
            <span className="gspin" aria-hidden="true" />
            <span className="sr">Loading the graph…</span>
          </div>
        )}
        {vm?.capped && (
          <div className="gnotice" role="status">
            Showing <b>{vm.nodes.length.toLocaleString("en")}</b> of <b>{vm.total.toLocaleString("en")}</b> resources (the best-connected). Lower the detail, focus a resource or filter types to read the rest
            {v.cap < CAPS[CAPS.length - 1] && (
              <>
                {", or "}
                <button type="button" className="linkbtn" onClick={() => set({ cap: CAPS[CAPS.indexOf(v.cap) + 1] })}>
                  raise the limit to {CAPS[CAPS.indexOf(v.cap) + 1].toLocaleString("en")}
                </button>
              </>
            )}
            .
          </div>
        )}
        {focusRef && (
          <div className="gcard gcard--bl here" aria-label="You are here">
            <h2>You are here</h2>
            <ol className="here__crumbs">
              {(g.data?.breadcrumb ?? []).map((r) => (
                <li key={`${r.type}:${r.id}`}>
                  <button type="button" className="linkbtn" onClick={() => focusOn(`${r.type}:${r.id}`)}>
                    <span className={`dot dot--${r.type}`} aria-hidden="true" />
                    {r.name}
                  </button>
                </li>
              ))}
              <li aria-current="location">
                <span className={`dot dot--${focusRef.type}`} aria-hidden="true" />
                <b>{focusRef.name}</b> <TypeBadge type={focusRef.type} />
              </li>
            </ol>
            <div className="here__links">
              {refPath(focusRef) && (
                <SLink className="btn btn--mint btn--sm" to={refPath(focusRef)!}>
                  Open page
                </SLink>
              )}
              {["system", "service", "event", "command", "query", "channel"].includes(focusRef.type) && (
                <SLink className="btn btn--dark btn--sm" to={impactPath(`${focusRef.type}:${focusRef.id}`)}>
                  Impact
                </SLink>
              )}
            </div>
          </div>
        )}
        <Legend vm={vm} />
        <div className="zoom" role="group" aria-label="Zoom">
          <button type="button" className="iconbtn" onClick={() => canvas.current?.zoomIn()}>
            <IconPlus label="Zoom in" />
          </button>
          <button type="button" className="iconbtn" onClick={() => canvas.current?.zoomOut()}>
            <IconMinus label="Zoom out" />
          </button>
          <button type="button" className="iconbtn" onClick={() => canvas.current?.fit()}>
            <IconFit label="Fit to screen" />
          </button>
        </div>
      </div>
      <NodeList vm={vm} onFocus={(n) => focusOn(n.id)} />
    </div>
  );
}
