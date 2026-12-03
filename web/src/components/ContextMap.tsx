// System context map (C4 level 1), after EventCatalog's system context map:
// cards with a badge, title, version, description and counts; external systems
// dashed; actors as pills (never amber: amber means findings); one labelled line
// per way two systems talk: EVENT links dashed (publisher -> consumer), REST /
// MCP / A2A links solid (caller -> callee). Hover or focus a card to light its
// lines: dashes flow on event lines, a dot travels on solid ones (no motion
// under prefers-reduced-motion). Toolbar: fit, zoom, %, level L1-L3, legend.
// HTML cards over an SVG edge layer; positions are React style props (CSP-safe).
import { useCallback, useEffect, useId, useLayoutEffect, useMemo, useRef, useState, type PointerEvent as RPointerEvent, type ReactNode, type RefObject } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import { useApi } from "../api/hooks";
import type { ContextMap as CMap, DependencyMessage, System, SystemList, SystemRelationship } from "../api/types";
import { defaultLevel, fitWidth, GEOMETRY, isAsync, layoutContextMap, linkKinds, mapWidth, messagesOf, sentence, type CardNode, type Edge, type Level, type LinkKind } from "../lib/contextMap";
import { refPath } from "../lib/paths";
import { IconAgent, IconEntities, IconEvents, IconFindings, IconFit, IconMinus, IconPerson, IconPlus, IconServices } from "./Icons";
import { ProvChips, RefChip, RefLink, Seg, TechTag, withSnapshot } from "./ui";

/** prefers-reduced-motion, live. */
export function useReducedMotion(): boolean {
  const [still, setStill] = useState(() => typeof window !== "undefined" && !!window.matchMedia?.("(prefers-reduced-motion: reduce)").matches);
  useEffect(() => {
    const q = typeof window !== "undefined" ? window.matchMedia?.("(prefers-reduced-motion: reduce)") : undefined;
    if (!q) return;
    const on = () => setStill(q.matches);
    q.addEventListener?.("change", on);
    return () => q.removeEventListener?.("change", on);
  }, []);
  return still;
}

/** The element's content width, live. */
function useWidth<T extends HTMLElement>(): [RefObject<T | null>, number] {
  const ref = useRef<T>(null);
  const [w, setW] = useState(0);
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    setW(el.clientWidth);
    if (typeof ResizeObserver === "undefined") return;
    const ro = new ResizeObserver(() => setW(el.clientWidth));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  return [ref, w];
}

const KINDS: LinkKind[] = ["event", "rest", "mcp", "a2a", "actor"];
const KIND_NAME: Record<LinkKind, string> = { event: "Event (async)", rest: "REST (sync)", mcp: "MCP (sync)", a2a: "A2A (sync)", actor: "Actor" };

/** A short line in a link's style (legend, lists, small screens). */
export function LinkSample({ kind, reverse }: { kind: LinkKind; reverse?: boolean }) {
  return (
    <svg className={`lsample lsample--${kind}`} viewBox="0 0 34 10" width="34" height="10" aria-hidden="true">
      <path d={reverse ? "M32,5 H5" : "M2,5 H29"} className={`lsample__line${isAsync(kind) ? " lsample__line--async" : ""}`} />
      <path d={reverse ? "M8,1.5 L1,5 L8,8.5 z" : "M26,1.5 L33,5 L26,8.5 z"} className="lsample__head" />
    </svg>
  );
}

export function LinkLegend() {
  return (
    <ul className="cmlegend" aria-label="Line styles">
      {KINDS.map((k) => (
        <li key={k}>
          <LinkSample kind={k} />
          <span>{KIND_NAME[k]}</span>
        </li>
      ))}
      <li>
        <span className="cmlegend__ext" aria-hidden="true" />
        <span>External</span>
      </li>
    </ul>
  );
}

function Counts({ s }: { s?: System }) {
  if (!s) return null;
  const msgs = s.counts.sends + s.counts.receives;
  return (
    <span className="cmc__counts">
      <span title={`${s.services.length} services`}>
        <IconServices />
        {s.services.length}
      </span>
      <span title={`${msgs} messages sent or received`}>
        <IconEvents />
        {msgs}
      </span>
      <span title={`${s.entities.length} entities`}>
        <IconEntities />
        {s.entities.length}
      </span>
      {s.counts.findings > 0 && (
        <span className="cmc__find" title={`${s.counts.findings} findings`}>
          <IconFindings />
          {s.counts.findings}
        </span>
      )}
    </span>
  );
}

function CardBody({ n, s, level, self }: { n: CardNode; s?: System; level: Level; self?: boolean }) {
  if (n.kind === "actor") {
    const a = n.actor!;
    return (
      <>
        <span className="cmc__icon" aria-hidden="true">
          {a.kind === "agent" ? <IconAgent /> : <IconPerson />}
        </span>
        <span className="cmc__who">
          <span className="cmc__title">{a.name}</span>
          <span className="cmc__badge cmc__badge--actor">{a.kind === "agent" ? "actor · agent" : "actor · person"}</span>
        </span>
      </>
    );
  }
  const external = s?.scope === "external";
  const version = s?.standard.level === "bundle" ? s.standard.bundleVersion : undefined;
  return (
    <>
      <span className="cmc__top">
        <span className={`cmc__badge${external ? " cmc__badge--ext" : ""}`}>
          {self ? "Viewing · " : ""}
          {external ? "External system" : "System"}
        </span>
        {version && (
          <span className="cmc__ver" title="System Assets bundle version">
            v{version}
          </span>
        )}
      </span>
      <span className="cmc__title">{n.name}</span>
      {(level >= 2 || self) && <span className="cmc__desc">{s?.summary ?? s?.description ?? (external ? "External system named by an interaction." : "")}</span>}
      {(level >= 3 || self) && s && (
        <span className="cmc__meta">
          <span>{s.domain.name}</span>
          <span>{s.standard.level === "bundle" ? "System Assets bundle" : "catalog only"}</span>
        </span>
      )}
      {(level >= 2 || self) && <Counts s={s} />}
    </>
  );
}

/** The line's sentence plus what it carries, for the hover title. */
const edgeTitle = (e: Edge) => (e.messages.length ? `${e.sentence}: ${e.messages.map((m) => m.name).join(", ")}` : e.sentence);

function EdgePath({ e, on, dim, still, ids }: { e: Edge; on: boolean; dim: boolean; still: boolean; ids: string }) {
  const cls = `cme cme--${e.kind}${isAsync(e.kind) ? " cme--async" : " cme--sync"}${e.toCenter ? "" : " cme--rev"}${on ? " is-on" : ""}${dim ? " is-dim" : ""}`;
  const marker = `url(#${ids}-${e.kind})`;
  return (
    <g className={cls} data-kind={e.kind}>
      <title>{edgeTitle(e)}</title>
      <path d={e.d} className="cme__line" markerEnd={e.toCenter ? marker : undefined} markerStart={e.toCenter ? undefined : marker} />
      {on && !still && !isAsync(e.kind) && (
        <circle r="3.6" className="cme__dot">
          <animateMotion dur="1.6s" repeatCount="indefinite" path={e.d} keyPoints={e.toCenter ? "0;1" : "1;0"} keyTimes="0;1" calcMode="linear" />
        </circle>
      )}
      <g className="cme__pill" transform={`translate(${e.pill.x},${e.pill.y})`}>
        <rect width={e.pill.w} height="20" rx="10" />
        <text x={e.pill.w / 2} y="13.5">
          {e.label}
        </text>
      </g>
    </g>
  );
}

type RowLink = { kind: LinkKind; text: string; toSelf: boolean };

/** Small screens: the same links as a list, each drawn in its line style. */
function Stacked({ map, systems, go }: { map: CMap; systems: Map<string, System>; go: (href?: string) => void }) {
  const self = map.system.name;
  const row = (key: string, name: string, s: System | undefined, href: string | undefined, links: RowLink[], badge?: ReactNode) => (
    <li key={key} className={`cmrow${s?.scope === "external" ? " cmrow--ext" : ""}${badge ? " cmrow--actor" : ""}`}>
      <span className="cmrow__head">
        {href ? (
          <a
            href={href}
            className="cmrow__name"
            onClick={(e) => {
              e.preventDefault();
              go(href);
            }}
          >
            {name}
          </a>
        ) : (
          <span className="cmrow__name">{name}</span>
        )}
        {badge}
        {s?.scope === "external" && <span className="cmc__badge cmc__badge--ext">external</span>}
      </span>
      <ul className="cmrow__links">
        {links.map((l) => (
          <li key={l.kind}>
            <LinkSample kind={l.kind} reverse={!l.toSelf} />
            <span>{l.text}</span>
          </li>
        ))}
      </ul>
    </li>
  );
  return (
    <div className="cmstack">
      {(map.actors.length > 0 || map.downstream.length > 0) && (
        <section>
          <h3>
            Use {self} <span className="num">{map.actors.length + map.downstream.length}</span>
          </h3>
          <ul>
            {map.actors.map((a) => row(a.id, a.name, undefined, undefined, [{ kind: "actor", text: sentence("actor", a.name, self), toSelf: true }], <span className="cmc__badge cmc__badge--actor">{a.kind === "agent" ? "agent" : "person"}</span>))}
            {map.downstream.map((r) => row(r.system.id, r.system.name, systems.get(r.system.id), refPath(r.system), linkKinds(r).map((k) => ({ kind: k, text: sentence(k, r.system.name, self), toSelf: k !== "event" }))))}
          </ul>
        </section>
      )}
      <p className="cmstack__self">
        <span className="cmc__badge">Viewing · system</span>
        <b>{self}</b>
      </p>
      {map.upstream.length > 0 && (
        <section>
          <h3>
            {self} depends on <span className="num">{map.upstream.length}</span>
          </h3>
          <ul>{map.upstream.map((r) => row(r.system.id, r.system.name, systems.get(r.system.id), refPath(r.system), linkKinds(r).map((k) => ({ kind: k, text: sentence(k, self, r.system.name), toSelf: k === "event" }))))}</ul>
        </section>
      )}
    </div>
  );
}

/** Below this width the map turns into the stacked list. */
export const STACK_BELOW = 680;

export function ContextMap({ map }: { map: CMap }) {
  const navigate = useNavigate();
  const [sp] = useSearchParams();
  const ids = `cm${useId().replace(/[^a-zA-Z0-9]/g, "")}`;
  const still = useReducedMotion();
  const sysList = useApi<SystemList>("/v1/systems");
  const systems = useMemo(() => new Map((sysList.data?.items ?? []).map((s) => [s.id, s])), [sysList.data]);
  const [level, setLevel] = useState<Level>(() => defaultLevel(map));
  const [wrap, avail] = useWidth<HTMLDivElement>();
  // the compact geometry when the regular one would shrink the text below ~85%
  const geometry = avail && avail < mapWidth(GEOMETRY.regular) * 0.85 ? "compact" : "regular";
  const L = useMemo(() => layoutContextMap(map, level, GEOMETRY[geometry]), [map, level, geometry]);
  const [view, setView] = useState<{ k: number; x: number; y: number }>({ k: 1, x: 0, y: 0 });
  const [active, setActive] = useState<string>();
  const [dragging, setDragging] = useState(false);
  const drag = useRef<{ x: number; y: number; vx: number; vy: number } | undefined>(undefined);
  const go = useCallback((href?: string) => href && navigate(withSnapshot(href, sp.get("snapshot"))), [navigate, sp]);

  const kFit = fitWidth(avail - 2, L.width);
  // grow with the map (the page scrolls) up to a bit more than a screen; drag or zoom past that
  const maxH = typeof window !== "undefined" ? Math.max(560, Math.round(window.innerHeight * 1.1)) : 900;
  const viewH = Math.round(Math.min(L.height * kFit, maxH));

  const fit = useCallback(() => {
    if (!avail) return;
    const k = Math.min(kFit, viewH / L.height);
    setView({ k, x: (avail - L.width * k) / 2, y: (viewH - L.height * k) / 2 });
  }, [avail, kFit, viewH, L.width, L.height]);
  useEffect(fit, [fit]);

  const zoom = (f: number) =>
    setView((v) => {
      const k = Math.max(0.2, Math.min(2, v.k * f));
      const cx = avail / 2;
      const cy = viewH / 2;
      return { k, x: cx - ((cx - v.x) * k) / v.k, y: cy - ((cy - v.y) * k) / v.k };
    });

  const onDown = (e: RPointerEvent<HTMLDivElement>) => {
    if ((e.target as HTMLElement).closest("a, button, [tabindex]")) return;
    drag.current = { x: e.clientX, y: e.clientY, vx: view.x, vy: view.y };
    setDragging(true);
    e.currentTarget.setPointerCapture?.(e.pointerId);
  };
  const onMove = (e: RPointerEvent<HTMLDivElement>) => {
    const d = drag.current;
    if (d) setView((v) => ({ ...v, x: d.vx + e.clientX - d.x, y: d.vy + e.clientY - d.y }));
  };
  const onUp = () => {
    drag.current = undefined;
    setDragging(false);
  };

  const selfKey = L.center.key;
  const edgeOn = (e: Edge) => !!active && (active === e.card || active === selfKey);
  const nodeDim = (key: string) => !!active && active !== key && active !== selfKey;
  const stacked = avail > 0 && avail < STACK_BELOW;
  const label = `System context of ${map.system.name}: ${map.actors.length} actors, ${map.downstream.length} systems depend on it, it depends on ${map.upstream.length}`;
  const light = (key: string) => ({ onMouseEnter: () => setActive(key), onMouseLeave: () => setActive(undefined), onFocus: () => setActive(key), onBlur: () => setActive(undefined) });

  const card = (n: CardNode) => {
    const s = n.systemId ? systems.get(n.systemId) : undefined;
    const href = n.kind === "system" && n.rel ? refPath(n.rel.system) : undefined;
    const cls = `cmc cmc--${n.kind}${s?.scope === "external" ? " cmc--ext" : ""} cmc--l${level}${nodeDim(n.key) ? " is-dim" : ""}${active === n.key ? " is-on" : ""}`;
    const pos = { left: n.x, top: n.y, width: n.w, height: n.h };
    const tip = n.kind === "actor" ? `${n.name} (${n.actor!.kind}) uses ${map.system.name}` : `${n.name}: ${L.edges.filter((e) => e.card === n.key).map(edgeTitle).join("; ")}`;
    return href ? (
      <a
        key={n.key}
        href={href}
        className={cls}
        style={pos}
        title={tip}
        {...light(n.key)}
        onClick={(e) => {
          e.preventDefault();
          go(href);
        }}
      >
        <CardBody n={n} s={s} level={level} />
      </a>
    ) : (
      // oxlint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- focusable so a keyboard user can light its lines
      <div key={n.key} className={cls} style={pos} title={tip} tabIndex={0} {...light(n.key)}>
        <CardBody n={n} s={s} level={level} />
      </div>
    );
  };

  return (
    <figure className="cmap">
      <div className="cmap__bar">
        {!stacked && (
        <div className="cmap__tools" role="toolbar" aria-label="Context map view">
          <button type="button" className="iconbtn iconbtn--sm" onClick={fit}>
            <IconFit label="Fit to view" />
          </button>
          <button type="button" className="iconbtn iconbtn--sm" onClick={() => zoom(0.8)}>
            <IconMinus label="Zoom out" />
          </button>
          <output className="cmap__pct num" aria-label="Zoom level">
            {Math.round(view.k * 100)}%
          </output>
          <button type="button" className="iconbtn iconbtn--sm" onClick={() => zoom(1.25)}>
            <IconPlus label="Zoom in" />
          </button>
          <Seg
            dark
            label="Detail level"
            value={String(level) as "1" | "2" | "3"}
            onChange={(v) => setLevel(Number(v) as Level)}
            options={[
              { id: "1", label: "L1", title: "Names" },
              { id: "2", label: "L2", title: "Descriptions and counts" },
              { id: "3", label: "L3", title: "Domain and standard too" },
            ]}
          />
        </div>
        )}
        <LinkLegend />
      </div>
      <div ref={wrap} className="cmap__wrap">
        {stacked ? (
          <Stacked map={map} systems={systems} go={go} />
        ) : (
          <div
            className={`cmap__view${dragging ? " is-drag" : ""}`}
            style={{ height: viewH }}
            onPointerDown={onDown}
            onPointerMove={onMove}
            onPointerUp={onUp}
            onPointerCancel={onUp}
            onWheel={(e) => {
              if (!e.ctrlKey && !e.metaKey) return; // the wheel scrolls the page; ctrl/cmd + wheel zooms
              e.preventDefault();
              zoom(e.deltaY < 0 ? 1.1 : 0.9);
            }}
          >
            <div className="cmap__stage" style={{ width: L.width, height: L.height, transform: `translate(${view.x}px, ${view.y}px) scale(${view.k})` }}>
              <svg className="cmap__edges" width={L.width} height={L.height} viewBox={`0 0 ${L.width} ${L.height}`} role="img" aria-label={label}>
                <defs>
                  {KINDS.map((k) => (
                    <marker key={k} id={`${ids}-${k}`} viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
                      <path d="M0,0 L10,5 L0,10 z" className={`cme__head cme__head--${k}`} />
                    </marker>
                  ))}
                </defs>
                {L.edges.map((e) => (
                  <EdgePath key={e.key} e={e} on={edgeOn(e)} dim={!!active && !edgeOn(e)} still={still} ids={ids} />
                ))}
              </svg>
              {L.nodes.map(card)}
              {/* oxlint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- focus lights every line of the viewed system */}
              <div className={`cmc cmc--self cmc--l${level}${active === selfKey ? " is-on" : ""}`} style={{ left: L.center.x, top: L.center.y, width: L.center.w, height: L.center.h }} tabIndex={0} title={`${map.system.name}: hover or focus to light every link`} {...light(selfKey)}>
                <CardBody n={L.center} s={systems.get(map.system.id)} level={level} self />
              </div>
            </div>
          </div>
        )}
      </div>
      <figcaption className="cmap__hint">
        <span aria-hidden="true">{stacked ? "Dashed: events (async). Solid: calls (sync)." : "Drag to pan · ctrl/⌘ + wheel to zoom · hover or focus a card to trace its links"}</span>
        <span className="sr">
          {L.edges.map((e) => `${e.sentence} (${isAsync(e.kind) ? "asynchronous" : "synchronous"}).`).join(" ")}
        </span>
      </figcaption>
    </figure>
  );
}

/** The relationships as a list: one line in its style per way the two systems talk, with what it carries. */
export function RelationshipList({ items, empty, side, self }: { items: SystemRelationship[]; empty: string; side: "dependsOn" | "dependedOnBy"; self: string }) {
  if (!items.length) return <p className="muted">{empty}</p>;
  return (
    <ul className="rels">
      {items.map((r) => (
        <li key={r.system.id} className="rel">
          <span className="rel__who">
            <RefLink r={r.system} />
            <ProvChips ps={r.provenance} />
          </span>
          <ul className="rel__links">
            {linkKinds(r).map((k) => (
              <li key={k}>
                <span className="rel__line">
                  <LinkSample kind={k} />
                  <TechTag t={k} />
                  <span className="muted">{side === "dependsOn" ? sentence(k, self, r.system.name) : sentence(k, r.system.name, self)}</span>
                </span>
                <CarriedMessages messages={messagesOf(r, k)} kind={k} />
              </li>
            ))}
          </ul>
        </li>
      ))}
    </ul>
  );
}

const CARRIED_MAX = 8;

/** The events (or operations) one line carries, as chips; long lists fold behind "Show all". */
export function CarriedMessages({ messages, kind }: { messages: DependencyMessage[]; kind: LinkKind }) {
  const [all, setAll] = useState(false);
  if (!messages.length) return <span className="rel__msgs muted">{kind === "event" ? "No event named in this snapshot." : "No operation named in this snapshot."}</span>;
  const shown = all ? messages : messages.slice(0, CARRIED_MAX);
  return (
    <span className="rel__msgs chips" aria-label={`${messages.length} ${kind === "event" ? "events" : "operations"}`}>
      {shown.map((m) => (
        <RefChip key={`${m.type}:${m.id}`} r={m} />
      ))}
      {messages.length > CARRIED_MAX && (
        <button type="button" className="linkbtn" aria-expanded={all} onClick={() => setAll(!all)}>
          {all ? "Show fewer" : `Show all ${messages.length}`}
        </button>
      )}
    </span>
  );
}
