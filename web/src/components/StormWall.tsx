// The event storming wall: an SVG drawn from a laid-out Wall (lib/eventStorming).
// Lanes (domains) top to bottom, a row per system, time left to right (one
// column per causal step), stickies in the EventStorming colours, an arrow per
// reaction. Every sticky, row and lane label is a link (keyboard reachable);
// hovering or focusing a sticky lights its arrows and dims the rest.
import { useEffect, useMemo, useRef, useState } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import { routerBasename } from "../config";
import { edgePath, layoutWall, WALL, wrap, type Wall } from "../lib/eventStorming";
import { tintClass } from "../lib/theme";
import { withSnapshot } from "./ui";

const KIND_LABEL: Record<string, string> = { event: "Event", command: "Command", query: "Read model", system: "Bounded context", policy: "Policy", aggregate: "Aggregate", hotspot: "Hot spot", actor: "Actor" };

export function StormWall({ wall, label, focus, colLabel = (c) => (c === 0 ? "It starts" : `Then · ${c}`) }: { wall: Wall; label: string; focus?: string; colLabel?: (c: number) => string }) {
  const lay = useMemo(() => layoutWall(wall), [wall]);
  const [hover, setHover] = useState<string>();
  const navigate = useNavigate();
  const [sp] = useSearchParams();
  const host = useRef<HTMLDivElement>(null);
  const lit = hover ?? focus;
  const near = useMemo(() => {
    if (!lit) return undefined;
    const s = new Set([lit]);
    for (const e of wall.edges) {
      if (e.from === lit) s.add(e.to);
      if (e.to === lit) s.add(e.from);
    }
    return s;
  }, [lit, wall.edges]);

  useEffect(() => {
    if (!focus) return;
    const el = [...(host.current?.querySelectorAll<SVGElement>("[data-node]") ?? [])].find((x) => x.getAttribute("data-node") === focus);
    el?.scrollIntoView?.({ block: "center", inline: "center", behavior: "smooth" });
  }, [focus, lay]);

  const open = (to?: string) => (e: React.MouseEvent) => {
    if (!to || e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
    e.preventDefault();
    navigate(withSnapshot(to, sp.get("snapshot")));
  };
  const base = routerBasename();
  const href = (to?: string) => (to ? `${base === "/" ? "" : base}${withSnapshot(to, sp.get("snapshot"))}` : undefined);
  const { labelW, colW, headH } = WALL;

  return (
    <div className="eswall" ref={host}>
      <svg className="eswall__svg" width={lay.width} height={lay.height} viewBox={`0 0 ${lay.width} ${lay.height}`} role="group" aria-label={label}>
        <defs>
          <marker id="es-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
            <path d="M0,0 L10,5 L0,10 z" className="eswall__head" />
          </marker>
          <marker id="es-arrow-lit" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
            <path d="M0,0 L10,5 L0,10 z" className="eswall__head eswall__head--lit" />
          </marker>
        </defs>
        {/* time axis */}
        {Array.from({ length: wall.cols }, (_, c) => (
          <g key={c} className="eswall__col">
            <rect x={labelW + c * colW} y={0} width={colW} height={lay.height} className={c % 2 ? "eswall__band eswall__band--odd" : "eswall__band"} />
            <text x={labelW + c * colW + colW / 2} y={headH / 2 + 4} textAnchor="middle" className="eswall__colhead">
              {colLabel(c)}
            </text>
          </g>
        ))}
        {/* lanes and rows */}
        {lay.lanes.map((l) => (
          <g key={l.id} className={`eswall__lane ${tintClass(l.tint)}`}>
            <rect x={l.x + 2} y={l.y} width={l.w - 4} height={l.h} rx={10} className="eswall__lanebox" />
            <a href={href(l.to)} onClick={open(l.to)} aria-label={`Domain ${l.label}`}>
              <text x={l.x + 14} y={l.y + 19} className="eswall__lanelabel">
                {l.label.toUpperCase()}
              </text>
            </a>
          </g>
        ))}
        {lay.rows.map((r) => (
          <g key={r.id} className="eswall__row">
            <line x1={r.x + 12} x2={r.x + r.w - 12} y1={r.y + r.h} y2={r.y + r.h} className="eswall__rowline" />
            <a href={href(r.to)} onClick={open(r.to)} aria-label={r.label}>
              {wrap(r.label, 24, 2).map((line, i) => (
                <text key={i} x={r.x + 14} y={r.y + 24 + i * 15} className="eswall__rowlabel">
                  {line}
                </text>
              ))}
              {r.sub && (
                <text x={r.x + 14} y={r.y + 24 + Math.min(2, wrap(r.label, 24, 2).length) * 15} className="eswall__rowsub">
                  {r.sub}
                </text>
              )}
            </a>
          </g>
        ))}
        {/* arrows under the stickies */}
        <g className="eswall__edges">
          {wall.edges.map((e) => {
            const a = lay.nodes.get(e.from);
            const b = lay.nodes.get(e.to);
            if (!a || !b) return null;
            const on = !!lit && (e.from === lit || e.to === lit);
            const cls = `eswall__edge${e.back ? " eswall__edge--back" : ""}${e.dashed ? " eswall__edge--dashed" : ""}${on ? " eswall__edge--lit" : lit ? " eswall__edge--dim" : ""}`;
            return (
              <g key={`${e.from}>${e.to}`}>
                <path d={edgePath(a, b)} className={cls} markerEnd={on ? "url(#es-arrow-lit)" : "url(#es-arrow)"} />
                {e.label && (
                  <text x={(a.x + a.w + b.x) / 2} y={(a.y + b.y + a.h) / 2 - 4} textAnchor="middle" className={`eswall__edgelabel${lit && !on ? " eswall__edge--dim" : ""}`}>
                    {e.label}
                  </text>
                )}
              </g>
            );
          })}
        </g>
        {[...lay.nodes.values()].map((n) => {
          const lines = wrap(n.title, 23, n.sub ? 2 : 3);
          const dim = near && !near.has(n.id);
          return (
            <a
              key={n.id}
              data-node={n.id}
              href={href(n.to)}
              onClick={open(n.to)}
              onMouseEnter={() => setHover(n.id)}
              onMouseLeave={() => setHover(undefined)}
              onFocus={() => setHover(n.id)}
              onBlur={() => setHover(undefined)}
              aria-label={`${KIND_LABEL[n.kind] ?? n.kind}: ${n.title}${n.sub ? ` (${n.sub})` : ""}${n.hot ? ", has a hot spot" : ""}`}
              className={`sticky sticky--${n.kind}${dim ? " sticky--dim" : ""}${n.id === focus ? " sticky--focus" : ""}`}
            >
              <rect x={n.x} y={n.y} width={n.w} height={n.h} rx={3} className="sticky__paper" />
              {lines.map((line, i) => (
                <text key={i} x={n.x + 10} y={n.y + 20 + i * 15} className="sticky__title">
                  {line}
                </text>
              ))}
              {n.sub && (
                <text x={n.x + 10} y={n.y + n.h - 10} className="sticky__sub">
                  {n.sub.length > 26 ? `${n.sub.slice(0, 25)}…` : n.sub}
                </text>
              )}
              {n.hot && <path d={`M${n.x + n.w - 18},${n.y} h18 v18 z`} className="sticky__hot" />}
              <title>{`${KIND_LABEL[n.kind] ?? n.kind}: ${n.title}${n.hot ? " — hot spot" : ""}`}</title>
            </a>
          );
        })}
      </svg>
    </div>
  );
}

/** The sticky colours, as a legend (EventStorming notation). */
export function StickyLegend({ kinds = ["event", "command", "aggregate", "policy", "query", "system", "hotspot"] }: { kinds?: string[] }) {
  const text: Record<string, string> = {
    event: "Domain event — something that happened",
    command: "Command — a decision someone asks for",
    aggregate: "Aggregate — what decides and keeps the rules",
    policy: "Policy — whenever this happens, that context reacts",
    query: "Read model — what someone looks at to decide",
    system: "Bounded context — the system that owns it",
    hotspot: "Hot spot — an open question in the model",
  };
  return (
    <ul className="eslegend" aria-label="Sticky colours">
      {kinds.map((k) => (
        <li key={k}>
          <span className={`eslegend__sw sticky--${k}`} aria-hidden="true" />
          {text[k]}
        </li>
      ))}
    </ul>
  );
}
