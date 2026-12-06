// Architecture graph (EventCatalog's /visualiser/graph): Lens picker, Detail
// control, search -> focus chip with Depth 1/2/3 and "rest hidden / faded",
// "You are here", filters, a legend with counts that filters resource types
// and edge kinds (dashed = async events, solid = REST / MCP / A2A), URL
// state, click to focus and double-click to open the resource page; plus the
// Kiali-style Topology mode (ranking, sizes by inbound edges, layouts). The
// WebGL canvas draws the whole fleet; the last graph stays drawn while the
// next one loads, so every change animates from the current picture.
import { useEffect, useMemo, useRef, useState } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import type { ContainerList } from "../api/containers";
import { useApi } from "../api/hooks";
import type { Graph, GraphNode, SearchHit } from "../api/types";
import { GraphCanvas, type GraphCanvasHandle } from "../components/GraphCanvas";
import { IconClose, IconFit, IconMinus, IconPlus } from "../components/Icons";
import { SearchBox } from "../components/Search";
import { ErrorState, ProvTag, Seg, SLink, TypeBadge, withSnapshot } from "../components/ui";
import { CONTAINER_KIND_LABEL, typeLabel } from "../lib/format";
import { ALL, withContainers, type ContainerNode } from "../lib/graphContainers";
import { type EdgeKind, type ViewModel } from "../lib/graphModel";
import { apiParams, CAPS, FILTER_TYPES, LENS_LAYERS, LENSES, PROVENANCES, readView, STREAMS, UI_DEFAULT_DETAIL, writeView, type GraphView } from "../lib/graphState";
import { containerStyle, EDGE_STYLE, nodeStyle } from "../lib/graphTheme";
import { impactPath, refPath } from "../lib/paths";
import "../styles/graph.css";
import { AskButton } from "../components/AskButton";

const toggle = <T extends string>(xs: T[], x: T) => (xs.includes(x) ? xs.filter((y) => y !== x) : [...xs, x]);

function Filters({ v, set }: { v: GraphView; set: (p: Partial<GraphView>) => void }) {
  const [open, setOpen] = useState(false);
  const n = v.types.length + v.prov.length + v.streams.length;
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
          <p className="help">Nothing ticked = no filter. Types limit the lens's layers (ask the server); the legend hides what is already drawn.</p>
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

/** A legend line: the edge kind's colour, solid or dashed, with an arrowhead. */
function LineSwatch({ kind }: { kind: EdgeKind }) {
  const st = EDGE_STYLE[kind];
  return (
    <svg className="gln" viewBox="0 0 34 10" aria-hidden="true">
      <line x1="1" y1="5" x2="26" y2="5" stroke={st.color} strokeWidth={kind === "owns" ? 1.4 : 2} strokeDasharray={st.dashed ? "4 3" : undefined} />
      <path d="M25 1.5 32 5l-7 3.5z" fill={st.color} />
    </svg>
  );
}

function Legend({ vm, v, set, open, setOpen }: { vm?: ViewModel; v: GraphView; set: (p: Partial<GraphView>) => void; open: boolean; setOpen: (o: boolean) => void }) {
  const types = vm?.typeTotals ?? [];
  const kinds = vm?.kindTotals ?? [];
  return (
    <div className="gcard legend" data-open={open}>
      <button type="button" className="legend__toggle" aria-expanded={open} onClick={() => setOpen(!open)}>
        Legend {open ? "▾" : "▸"}
      </button>
      {open && (
        <div className="legend__body">
          <h3>
            Resources
            {v.hide.length > 0 && (
              <button type="button" className="linkbtn" onClick={() => set({ hide: [] })}>
                show all
              </button>
            )}
          </h3>
          <ul aria-label="Resource types (click to hide or show)">
            {types.map(([t, n]) => {
              const st = nodeStyle(t);
              const shown = !v.hide.includes(t);
              return (
                <li key={t}>
                  <button type="button" className="lgi" aria-pressed={shown} title={shown ? `Hide ${typeLabel(t, true)}` : `Show ${typeLabel(t, true)}`} onClick={() => set({ hide: toggle(v.hide, t) })}>
                    <span className="gsw" style={{ background: st.fill, borderColor: st.ring }} aria-hidden="true" />
                    <span className="lgi__name">{typeLabel(t, true)}</span>
                    <span className="num">{n.toLocaleString("en")}</span>
                  </button>
                </li>
              );
            })}
          </ul>
          <ContainerKinds vm={vm} />
          <h3>
            Edges
            {v.kinds.length > 0 && (
              <button type="button" className="linkbtn" onClick={() => set({ kinds: [] })}>
                show all
              </button>
            )}
          </h3>
          <ul aria-label="Edge kinds (click to hide or show)">
            {kinds.map(([k, n]) => {
              const shown = !v.kinds.includes(k);
              return (
                <li key={k}>
                  <button type="button" className="lgi" aria-pressed={shown} title={`${EDGE_STYLE[k].hint}. Click to ${shown ? "hide" : "show"}.`} onClick={() => set({ kinds: toggle(v.kinds, k) })}>
                    <LineSwatch kind={k} />
                    <span className="lgi__name">{EDGE_STYLE[k].label}</span>
                    <span className="num">{n.toLocaleString("en")}</span>
                  </button>
                </li>
              );
            })}
          </ul>
          <p className="help">Dashed = asynchronous (events). Solid = synchronous call. The arrow points along the call or the flow.</p>
          <details className="legend__more">
            <summary>Provenance and findings</summary>
            <ul className="legend__prov">
              <li>Bold, bright: declared in a System Assets bundle</li>
              <li>Normal: in the EventCatalog</li>
              <li>Faint: derived or pinned only</li>
              <li>Amber ring: the resource has findings</li>
              <li>Mint ring: the focus</li>
            </ul>
          </details>
        </div>
      )}
    </div>
  );
}

/** The kinds of the containers drawn (ADR 0009): each its own colour and pictogram. */
function ContainerKinds({ vm }: { vm?: ViewModel }) {
  const kinds = useMemo(() => {
    const m = new Map<string, number>();
    for (const n of vm?.nodes ?? []) if (n.type === "container" && !n.rest) {
      const k = (n.node as ContainerNode).containerKind ?? "application";
      m.set(k, (m.get(k) ?? 0) + 1);
    }
    return [...m.entries()].sort((a, b) => a[0].localeCompare(b[0]));
  }, [vm]);
  if (!kinds.length) return null;
  return (
    <ul className="legend__sub" aria-label="Container kinds">
      {kinds.map(([k, n]) => {
        return (
          <li key={k}>
            <span className={`gsw gsw--sm gsw--c-${containerStyle(k) === containerStyle() && k !== "application" ? "application" : k}`} aria-hidden="true" />
            <span className="lgi__name">{CONTAINER_KIND_LABEL[k] ?? k}</span>
            <span className="num">{n.toLocaleString("en")}</span>
          </li>
        );
      })}
    </ul>
  );
}

function NodeList({ vm, onFocus }: { vm?: ViewModel; onFocus: (n: GraphNode) => void }) {
  const live = useMemo(() => (vm ? vm.nodes.filter((n) => !n.rest) : []), [vm]);
  const top = useMemo(() => [...live].sort((a, b) => b.inbound + b.outbound - (a.inbound + a.outbound)).slice(0, 60), [live]);
  if (!vm) return null;
  return (
    <details className="gnodes">
      <summary>
        Resources in view <span className="num">{live.length.toLocaleString("en")}</span>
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

/** Keeps the last answer while the next one loads (the canvas animates from it instead of blanking). */
function useLatest<T>(x: T | undefined): T | undefined {
  const [last, setLast] = useState<T | undefined>(x);
  useEffect(() => {
    if (x !== undefined) setLast(x);
  }, [x]);
  return x ?? last;
}

export default function GraphPage() {
  const [sp, setSp] = useSearchParams();
  const v = readView(sp);
  const navigate = useNavigate();
  const canvas = useRef<GraphCanvasHandle>(null);
  const [vm, setVm] = useState<ViewModel>();
  const [legendOpen, setLegendOpen] = useState(() => typeof window === "undefined" || !window.matchMedia?.("(max-width: 1280px)").matches);
  const set = (p: Partial<GraphView>) => setSp(writeView({ ...v, ...p }, sp));
  const g = useApi<Graph>("/v1/graph", apiParams(v));
  // rest: faded -> the unfocused lens graph too (its nodes outside the neighbourhood are drawn faded)
  const ctx = useApi<Graph>(v.focus && v.rest === "fade" ? "/v1/graph" : null, apiParams({ ...v, focus: undefined }));
  // services lens: the services expanded into their containers (client side, from GET /v1/containers)
  const cl = useApi<ContainerList>(v.lens === "services" && v.cx.length ? "/v1/containers" : null);
  const answer = useLatest(g.data);
  const cxKey = v.cx.join(",");
  const data = useMemo(() => (answer && v.lens === "services" ? withContainers(answer, cl.data?.items, cxKey.split(",").filter(Boolean)) : answer), [answer, cl.data, v.lens, cxKey]);
  const context = v.focus && v.rest === "fade" ? ctx.data : undefined;
  const layers = LENS_LAYERS[v.lens];
  const lens = LENSES.find((l) => l.id === v.lens)!;
  const focusRef = g.data?.focus ?? (v.focus ? data?.focus : undefined);
  const snap = sp.get("snapshot");
  // the toolbar cards float over the canvas on wide screens (a toolbar above it on narrow ones)
  const wide = typeof window !== "undefined" && window.matchMedia?.("(min-width: 1101px)").matches;
  const live = vm ? vm.nodes.filter((n) => !n.rest).length : 0;

  const focusOn = (key: string) => set({ focus: key });
  const toggleCx = (serviceId: string) => set({ cx: v.cx.includes(serviceId) ? v.cx.filter((x) => x !== serviceId) : [...v.cx.filter((x) => x !== ALL), serviceId] });
  // a container focuses its service (the API's graph has no container focus) and keeps it expanded
  const tap = (n: GraphNode) => {
    if (n.ref.type === "container" && n.parent) {
      const sid = n.parent.slice(n.parent.indexOf(":") + 1);
      set({ focus: n.parent, cx: v.cx.includes(ALL) || v.cx.includes(sid) ? v.cx : [...v.cx, sid] });
    } else focusOn(n.id);
  };
  const open = (n: GraphNode) => {
    const to = refPath(n.ref);
    if (to) navigate(withSnapshot(to, snap));
  };
  const pick = (h: SearchHit) => focusOn(`${h.type}:${h.id}`);
  const focusKey = data?.focus ? `${data.focus.type}:${data.focus.id}` : undefined;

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
          {v.lens === "services" && (
            <div className="gfield">
              <span>Containers</span>
              <Seg
                dark
                label="Containers"
                value={v.cx.includes(ALL) ? "all" : v.cx.length ? "some" : "off"}
                onChange={(x) => set({ cx: x === "all" ? [ALL] : [] })}
                options={[
                  { id: "off", label: "Off", title: "Services only" },
                  { id: "all", label: "All", title: "Every service expanded into the containers it runs (deployments, workers, agents, databases)" },
                ]}
              />
            </div>
          )}
          <Filters v={v} set={set} />
          {vm && (
            <span className="gstat" role="status" aria-live="polite">
              <b>{live.toLocaleString("en")}</b> resources · <b>{vm.edges.length.toLocaleString("en")}</b> links{g.loading && data ? " · loading…" : ""}
            </span>
          )}
        </div>
        <div className="gcard gcard--tr">
          {v.focus ? (
            <>
              <div className="focuspill" role="group" aria-label="Focused resource">
                <span className={`dot dot--${focusRef?.type ?? v.focus.split(":")[0]}`} aria-hidden="true" />
                <b>{focusRef?.name ?? v.focus.slice(v.focus.indexOf(":") + 1)}</b>
                <span className="focuspill__type">
                  {typeLabel(focusRef?.type ?? v.focus.split(":")[0])} · {lens.label}
                </span>
                {focusRef && <AskButton r={focusRef} className="askbtn--dark" />}
                <button type="button" className="iconbtn iconbtn--sm" onClick={() => set({ focus: undefined, depth: 1, rest: "hide" })}>
                  <IconClose label="Clear focus" />
                </button>
              </div>
              <div className="gfocus__row">
                <div className="gfield">
                  <span>Depth</span>
                  <Seg dark label="Depth" value={String(v.depth)} onChange={(d) => set({ depth: Number(d) })} options={["1", "2", "3"].map((d) => ({ id: d, label: d, title: `${d} hop${d === "1" ? "" : "s"} from the focus` }))} />
                </div>
                <div className="gfield">
                  <span>Rest</span>
                  <Seg dark label="Rest of the graph" value={v.rest} onChange={(r) => set({ rest: r })} options={[{ id: "hide", label: "Hidden" }, { id: "fade", label: "Faded" }]} />
                </div>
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
        ) : data ? (
          <GraphCanvas
            ref={canvas}
            graph={data}
            lens={data.lens ?? v.lens}
            mode={v.mode}
            layout={v.mode === "topology" ? v.layout : "fcose"}
            focus={focusKey}
            max={v.cap}
            hiddenTypes={v.hide}
            hiddenKinds={v.kinds}
            context={context}
            ariaLabel={`Architecture graph, ${lens.label} lens${focusRef ? `, focused on ${focusRef.name}, depth ${v.depth}` : ""}. Click a node to focus it, double-click to open its page.`}
            onTap={tap}
            onOpen={open}
            onModel={setVm}
            topInset={wide ? 96 : 0}
            rightInset={wide && legendOpen ? 262 : 0}
          />
        ) : (
          <div className="goverlay" role="status">
            <span className="gspin" aria-hidden="true" />
            <span className="sr">Loading the graph…</span>
          </div>
        )}
        {vm?.capped && (
          <div className="gnotice" role="status">
            Showing <b>{live.toLocaleString("en")}</b> of <b>{vm.total.toLocaleString("en")}</b> resources (the best-connected). Lower the detail, focus a resource or filter types to read the rest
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
              {(g.data?.breadcrumb ?? data?.breadcrumb ?? []).map((r) => (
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
              <AskButton r={focusRef} label="Ask" className="askbtn--dark" />
              {focusRef.type === "service" && v.lens === "services" && !v.cx.includes(ALL) && (
                <button type="button" className="btn btn--dark btn--sm" aria-pressed={v.cx.includes(focusRef.id)} onClick={() => toggleCx(focusRef.id)}>
                  {v.cx.includes(focusRef.id) ? "Hide containers" : "Show containers"}
                </button>
              )}
              {["system", "service", "event", "command", "query", "channel"].includes(focusRef.type) && (
                <SLink className="btn btn--dark btn--sm" to={impactPath(`${focusRef.type}:${focusRef.id}`)}>
                  Impact
                </SLink>
              )}
            </div>
          </div>
        )}
        <Legend vm={vm} v={v} set={set} open={legendOpen} setOpen={setLegendOpen} />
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
      <NodeList vm={vm} onFocus={tap} />
    </div>
  );
}
