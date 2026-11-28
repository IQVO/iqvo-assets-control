import { useEffect, useMemo, useState } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import { api } from "../api/client";
import { useApi, useSnapshotId } from "../api/hooks";
import type { Impact, List, SearchItem } from "../api/types";
import { appPath, Async, Empty, eventPath, PageHeader, SLink, TechTag, withSnapshot } from "../components/ui";
import { shortType } from "../lib/format";

type TargetType = "application" | "event" | "operation";

function Picker({ initialType, initialId, depth, onRun }: { initialType: TargetType; initialId: string; depth: number; onRun: (t: TargetType, id: string, depth: number) => void }) {
  const [type, setType] = useState<TargetType>(initialType);
  const [text, setText] = useState(initialId);
  const [d, setD] = useState(depth);
  const [items, setItems] = useState<SearchItem[]>([]);
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(0);
  const snapshot = useSnapshotId();
  useEffect(() => {
    setType(initialType);
    setText(initialId);
    setD(depth);
  }, [initialType, initialId, depth]);
  useEffect(() => {
    const term = text.trim();
    if (!open || term.length < 2) {
      setItems([]);
      return;
    }
    const ctrl = new AbortController();
    const t = setTimeout(() => {
      api
        .get<List<SearchItem>>("/v1/search", { q: term, snapshot }, ctrl.signal)
        .then((r) => {
          setItems(r.items.filter((i) => i.type === type).slice(0, 12));
          setActive(0);
        })
        .catch(() => undefined);
    }, 120);
    return () => {
      clearTimeout(t);
      ctrl.abort();
    };
  }, [text, type, open, snapshot]);
  const pick = (i: SearchItem) => {
    setText(i.id);
    setOpen(false);
    onRun(type, i.id, d);
  };
  return (
    <form
      className="card picker"
      onSubmit={(e) => {
        e.preventDefault();
        if (text.trim()) onRun(type, text.trim(), d);
        setOpen(false);
      }}
    >
      <label className="field">
        <span>Target</span>
        <select className="select" value={type} onChange={(e) => setType(e.target.value as TargetType)}>
          <option value="application">Application</option>
          <option value="event">Event type</option>
          <option value="operation">Operation</option>
        </select>
      </label>
      <div className="field field--grow">
        <label htmlFor="impact-target">
          <span className="field-label">{type === "operation" ? "assetId#operationId" : type === "event" ? "CloudEvents type" : "Application id"}</span>
        </label>
        <input
          id="impact-target"
          className="input mono"
          value={text}
          autoComplete="off"
          spellCheck={false}
          role="combobox"
          aria-expanded={open && items.length > 0}
          aria-controls="impact-suggest"
          aria-activedescendant={open && items[active] ? `is-${active}` : undefined}
          placeholder={type === "operation" ? "inventory-storage/openapi#adjustStock" : type === "event" ? "com.warehouse.wms.inventory-storage.stock.StockAdjusted" : "inventory-storage"}
          onChange={(e) => {
            setText(e.target.value);
            setOpen(true);
          }}
          onBlur={() => setTimeout(() => setOpen(false), 150)}
          onKeyDown={(e) => {
            if (!open || !items.length) return;
            if (e.key === "ArrowDown") setActive((a) => Math.min(a + 1, items.length - 1));
            else if (e.key === "ArrowUp") setActive((a) => Math.max(a - 1, 0));
            else if (e.key === "Enter") pick(items[active]);
            else if (e.key === "Escape") setOpen(false);
            else return;
            e.preventDefault();
          }}
        />
        {open && items.length > 0 && (
          <div className="suggest" id="impact-suggest" role="listbox">
            {items.map((i, n) => (
              <div
                key={i.id}
                id={`is-${n}`}
                role="option"
                tabIndex={-1}
                aria-selected={n === active}
                className="result"
                onMouseDown={(e) => {
                  e.preventDefault();
                  pick(i);
                }}
              >
                <span className="result__label">{i.label}</span>
                <span className="result__id">{i.id}</span>
              </div>
            ))}
          </div>
        )}
      </div>
      <label className="field">
        <span>Depth</span>
        <select className="select" value={d} onChange={(e) => setD(Number(e.target.value))}>
          {[1, 2, 3, 4, 5, 6].map((n) => (
            <option key={n} value={n}>
              {n} hop{n > 1 ? "s" : ""}
            </option>
          ))}
        </select>
      </label>
      <button type="submit" className="btn btn--solid">
        Analyse
      </button>
    </form>
  );
}

const ringRadius = (d: number, max: number, R: number) => (max === 1 ? R * 0.8 : 115 + ((R - 115) * (d - 1)) / (max - 1));

function labelProps(x: number, y: number) {
  const dx = x - 300;
  const dy = y - 300;
  const len = Math.hypot(dx, dy) || 1;
  const cos = dx / len;
  if (cos > 0.35) return { x: x + 10, y: y + 4, textAnchor: "start" as const };
  if (cos < -0.35) return { x: x - 10, y: y + 4, textAnchor: "end" as const };
  return { x, y: dy < 0 ? y - 11 : y + 19, textAnchor: "middle" as const };
}

function Rings({ impact, onOpen }: { impact: Impact; onOpen: (id: string) => void }) {
  const layout = useMemo(() => {
    const max = Math.max(1, ...impact.affected.map((a) => a.distance));
    const R = 270;
    const pos = new Map<string, { x: number; y: number; angle: number }>();
    pos.set("__target", { x: 300, y: 300, angle: 0 });
    const byD = new Map<number, Impact["affected"]>();
    impact.affected.forEach((a) => byD.set(a.distance, [...(byD.get(a.distance) ?? []), a]));
    for (let d = 1; d <= max; d++) {
      const ring = byD.get(d) ?? [];
      const parentAngle = (a: Impact["affected"][number]) => pos.get(a.path[a.path.length - 2])?.angle ?? 0;
      ring.sort((a, b) => parentAngle(a) - parentAngle(b) || a.applicationId.localeCompare(b.applicationId));
      const r = ringRadius(d, max, R);
      ring.forEach((a, i) => {
        const angle = (i / ring.length) * Math.PI * 2 - Math.PI / 2 + (d % 2 ? 0 : Math.PI / Math.max(ring.length, 1));
        pos.set(a.applicationId, { x: 300 + r * Math.cos(angle), y: 300 + r * Math.sin(angle), angle });
      });
    }
    return { max, R, pos, byD };
  }, [impact]);
  const origin = impact.target.type === "application" ? impact.target.id : impact.affected[0]?.path[0];
  const label = impact.target.type === "event" ? shortType(impact.target.id).split(".").pop()! : impact.target.id.split("#").pop()!;
  return (
    <div className="dark rings">
      <svg viewBox="-90 -10 780 620" role="img" aria-label={`Blast radius: ${impact.affected.length} affected applications over ${layout.max} rings. The table lists them.`}>
        {Array.from({ length: layout.max }, (_, i) => (
          <g key={i}>
            <circle className="rings__ring" cx="300" cy="300" r={ringRadius(i + 1, layout.max, layout.R)} />
            <text className="rings__label" x={304} y={300 - ringRadius(i + 1, layout.max, layout.R) - 6}>
              hop {i + 1}
            </text>
          </g>
        ))}
        {impact.affected.map((a) => {
          const p = layout.pos.get(a.applicationId)!;
          const parentId = a.path[a.path.length - 2];
          const q = parentId === origin ? layout.pos.get("__target")! : (layout.pos.get(parentId) ?? layout.pos.get("__target")!);
          return <line key={`l-${a.applicationId}`} className={`rings__link l-${a.technologies[0] ?? "event"}`} x1={q.x} y1={q.y} x2={p.x} y2={p.y} />;
        })}
        <g className="rings__node rings__target">
          <circle cx="300" cy="300" r="14" />
          <text x="300" y="334" textAnchor="middle">
            {label.length > 28 ? `${label.slice(0, 27)}…` : label}
          </text>
        </g>
        {impact.affected.map((a) => {
          const p = layout.pos.get(a.applicationId)!;
          const crowded = (layout.byD.get(a.distance)?.length ?? 0) > 22;
          return (
            <g key={a.applicationId} className="rings__node" onClick={() => onOpen(a.applicationId)}>
              <title>{`${a.applicationId} · distance ${a.distance} · ${a.technologies.join(", ")}`}</title>
              <circle className={`d${Math.min(a.distance, 6)}`} cx={p.x} cy={p.y} r={crowded ? 5 : 7} />
              {!crowded && <text {...labelProps(p.x, p.y)}>{a.applicationId.length > 24 ? `${a.applicationId.slice(0, 23)}…` : a.applicationId}</text>}
            </g>
          );
        })}
      </svg>
    </div>
  );
}

export default function ImpactPage() {
  const [sp, setSp] = useSearchParams();
  const navigate = useNavigate();
  const target = sp.get("target") ?? "";
  const depth = Number(sp.get("depth") ?? 3) || 3;
  const m = /^(application|event|operation):(.+)$/.exec(target);
  const impact = useApi<Impact>(m ? "/v1/impact" : null, { target, depth });
  const run = (t: TargetType, id: string, d: number) => {
    const next = new URLSearchParams(sp);
    next.set("target", `${t}:${id}`);
    next.set("depth", String(d));
    setSp(next);
  };
  return (
    <>
      <PageHeader eyebrow="Analysis" title="Impact" sub="Who depends on the target: callers of a provider's REST, MCP and A2A operations, and consumers of a producer's events — directly and transitively." />
      <Picker initialType={(m?.[1] as TargetType) ?? "application"} initialId={m?.[2] ?? ""} depth={depth} onRun={run} />
      {!m ? (
        <Empty title="Pick a target">Choose an application, a CloudEvents type or an operation to see its blast radius. Tip: every application and event page links here.</Empty>
      ) : (
        <Async state={impact} rows={6}>
          {(im) => {
            const byD = new Map<number, number>();
            im.affected.forEach((a) => byD.set(a.distance, (byD.get(a.distance) ?? 0) + 1));
            return im.affected.length === 0 ? (
              <Empty title="Nothing depends on this target">No caller and no consumer within {depth} hops in snapshot {im.snapshot.id}.</Empty>
            ) : (
              <div className="impact-grid">
                <Rings impact={im} onOpen={(id) => navigate(withSnapshot(appPath(id), sp.get("snapshot")))} />
                <section className="card card--flush" aria-labelledby="aff-title">
                  <div className="card__head">
                    <h2 id="aff-title">
                      {im.affected.length} affected application{im.affected.length === 1 ? "" : "s"}
                    </h2>
                    <span className="card__note">
                      {[...byD.entries()].map(([d, n]) => `${n} at ${d}`).join(" · ")} · {im.relations.length} relations
                    </span>
                  </div>
                  <div className="tbl-wrap">
                    <table className="tbl tbl--compact">
                      <thead>
                        <tr>
                          <th>Hop</th>
                          <th>Application</th>
                          <th className="hide-sm">Via</th>
                          <th className="hide-md">Path</th>
                        </tr>
                      </thead>
                      <tbody>
                        {im.affected.map((a) => (
                          <tr key={a.applicationId}>
                            <td>
                              <span className={`dist d${Math.min(a.distance, 6)}`}>{a.distance}</span>
                            </td>
                            <td>
                              <SLink to={appPath(a.applicationId)}>{a.applicationId}</SLink>
                            </td>
                            <td className="hide-sm">
                              <span className="chips">
                                {a.technologies.map((t) => (
                                  <TechTag key={t} t={t as never} />
                                ))}
                              </span>
                            </td>
                            <td className="hide-md">
                              <span className="path">
                                {a.path.map((p, i) => (
                                  <span key={`${p}-${i}`} className="chips">
                                    {i > 0 && <span aria-hidden="true">→</span>}
                                    {i === 0 && im.target.type === "event" ? <SLink to={eventPath(im.target.id)}>{p}</SLink> : <SLink to={appPath(p)}>{p}</SLink>}
                                  </span>
                                ))}
                              </span>
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                </section>
              </div>
            );
          }}
        </Async>
      )}
    </>
  );
}
