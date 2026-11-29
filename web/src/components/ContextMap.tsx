// System context diagram (C4 level 1, EventCatalog's system "Diagram" at L1):
// the system in the middle, its actors and the systems that depend on it on
// the left, the systems it depends on on the right, every arrow labelled with
// the relationship. Plain SVG (attributes, no inline styles: CSP).
import { useNavigate, useSearchParams } from "react-router-dom";
import type { ContextMap as Map, SystemRelationship } from "../api/types";
import { refPath } from "../lib/paths";
import { ProvChips, RefLink, TechTag, withSnapshot } from "./ui";

const W = 980;
const BOX_W = 230;
const BOX_H = 46;
const GAP = 14;
const LX = 16;
const RX = W - BOX_W - 16;
const CW = 220;
const CX = (W - CW) / 2;

const cut = (s: string, n = 28) => (s.length > n ? `${s.slice(0, n - 1)}…` : s);

type Item = { key: string; label: string; sub: string; kind: "actor" | "system"; href?: string; rel?: SystemRelationship; dir: "in" | "out" };

export function ContextMap({ map }: { map: Map }) {
  const navigate = useNavigate();
  const [sp] = useSearchParams();
  const left: Item[] = [
    ...map.actors.map((a) => ({ key: a.id, label: a.name, sub: a.kind === "agent" ? "agent" : "person", kind: "actor" as const, dir: "in" as const })),
    ...map.downstream.map((r) => ({ key: `d:${r.system.id}`, label: r.system.name, sub: r.label, kind: "system" as const, href: refPath(r.system), rel: r, dir: "in" as const })),
  ];
  const right: Item[] = map.upstream.map((r) => ({ key: `u:${r.system.id}`, label: r.system.name, sub: r.label, kind: "system" as const, href: refPath(r.system), rel: r, dir: "out" as const }));
  const rows = Math.max(left.length, right.length, 1);
  const H = rows * (BOX_H + GAP) + 60;
  const CH = 84;
  const CY = H / 2 - CH / 2;
  const y = (i: number, n: number) => H / 2 - (n * (BOX_H + GAP) - GAP) / 2 + i * (BOX_H + GAP);
  const go = (href?: string) => href && navigate(withSnapshot(href, sp.get("snapshot")));

  const box = (it: Item, x: number, i: number, n: number) => {
    const top = y(i, n);
    const body = (
      <>
        <rect x={x} y={top} width={BOX_W} height={BOX_H} rx={it.kind === "actor" ? 23 : 9} className={`cm__box cm__box--${it.kind}`} />
        <text x={x + 14} y={top + 19} className="cm__name">
          {cut(it.label)}
        </text>
        <text x={x + 14} y={top + 35} className="cm__sub">
          {cut(it.kind === "actor" ? it.sub : it.rel ? it.rel.technologies.join(" · ").toUpperCase() || it.sub : it.sub, 34)}
        </text>
        <title>{`${it.label} — ${it.sub}`}</title>
      </>
    );
    return it.href ? (
      <a
        key={it.key}
        href={it.href}
        className="cm__link"
        onClick={(e) => {
          e.preventDefault();
          go(it.href);
        }}
      >
        {body}
      </a>
    ) : (
      <g key={it.key}>{body}</g>
    );
  };
  const arrow = (it: Item, i: number, n: number, side: "l" | "r") => {
    const ty = y(i, n) + BOX_H / 2;
    const cy = CY + CH / 2;
    const [x1, y1, x2, y2] = side === "l" ? [LX + BOX_W, ty, CX, cy] : [CX + CW, cy, RX, ty];
    const mx = (x1 + x2) / 2;
    const d = `M${x1},${y1} C${mx},${y1} ${mx},${y2} ${x2},${y2}`;
    const tech = it.rel?.technologies[0] ?? "actor";
    const labelX = side === "l" ? x1 + 8 : x2 - 8;
    return (
      <g key={`a:${it.key}`}>
        <path d={d} className={`cm__edge cm__edge--${tech}`} markerEnd="url(#cm-arrow)" />
        <text x={labelX} y={(side === "l" ? y1 : y2) - 6} className={`cm__elabel${side === "r" ? " cm__elabel--end" : ""}`}>
          {cut(it.kind === "actor" ? "uses" : it.sub, 30)}
        </text>
      </g>
    );
  };

  return (
    <figure className="cm">
      <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label={`System context of ${map.system.name}: ${map.actors.length} actors, ${map.downstream.length} systems depend on it, it depends on ${map.upstream.length}`}>
        <defs>
          <marker id="cm-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
            <path d="M0,0 L10,5 L0,10 z" className="cm__head" />
          </marker>
        </defs>
        <text x={LX} y={20} className="cm__col">
          ACTORS · DEPENDED ON BY ({map.downstream.length})
        </text>
        <text x={RX + BOX_W} y={20} className="cm__col cm__col--end">
          DEPENDS ON ({map.upstream.length})
        </text>
        {left.map((it, i) => arrow(it, i, left.length, "l"))}
        {right.map((it, i) => arrow(it, i, right.length, "r"))}
        {left.map((it, i) => box(it, LX, i, left.length))}
        {right.map((it, i) => box(it, RX, i, right.length))}
        <rect x={CX} y={CY} width={CW} height={CH} rx={12} className="cm__self" />
        <text x={CX + CW / 2} y={CY + 30} className="cm__selfkind">
          VIEWING
        </text>
        <text x={CX + CW / 2} y={CY + 54} className="cm__selfname">
          {cut(map.system.name, 24)}
        </text>
      </svg>
      <figcaption className="sr">The same relationships are listed below.</figcaption>
    </figure>
  );
}

/** The relationships as a table (and the context map on small screens). */
export function RelationshipList({ items, empty }: { items: SystemRelationship[]; empty: string }) {
  if (!items.length) return <p className="muted">{empty}</p>;
  return (
    <ul className="rels">
      {items.map((r) => (
        <li key={r.system.id} className="rel">
          <span className="rel__who">
            <RefLink r={r.system} />
            <span className="muted">{r.label}</span>
          </span>
          <span className="chips">
            {r.technologies.map((t) => (
              <TechTag key={t} t={t} />
            ))}
            <ProvChips ps={r.provenance} />
          </span>
        </li>
      ))}
    </ul>
  );
}
