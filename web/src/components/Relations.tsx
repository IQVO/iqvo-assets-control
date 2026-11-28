import type { Relation } from "../api/types";
import { evidenceUrl, relationLabel, shortSha, shortType } from "../lib/format";
import { appPath, eventPath, ProvTag, SLink, TechTag } from "./ui";

const BIZ: [keyof NonNullable<Relation["business"]>, string][] = [
  ["capability", "Capability"],
  ["process", "Process"],
  ["useCase", "Use case"],
  ["useCases", "Use cases"],
  ["projection", "Projection"],
  ["purpose", "Purpose"],
  ["criticality", "Criticality"],
  ["onFailure", "On failure"],
];

export function BusinessFacets({ b }: { b: NonNullable<Relation["business"]> }) {
  const rows = BIZ.filter(([k]) => b[k] !== undefined && b[k] !== "");
  if (!rows.length && !b.triggers?.length) return null;
  return (
    <dl className="rel__biz">
      {rows.map(([k, label]) => (
        <div key={k} className="contents-row">
          <dt>{label}</dt>
          <dd>{Array.isArray(b[k]) ? (b[k] as string[]).join(", ") : String(b[k])}</dd>
        </div>
      ))}
      {!!b.triggers?.length && (
        <>
          <dt>Triggers</dt>
          <dd>
            {b.triggers.map((t, i) => (
              <span key={i} className="mono">
                {t.kind}
                {t.via ? `/${t.via}` : ""} {t.ref} · {t.actor}
                {i < b.triggers!.length - 1 ? "; " : ""}
              </span>
            ))}
          </dd>
        </>
      )}
    </dl>
  );
}

/** One relation: who, technology+provenance, operation, business facets, evidence. */
export function RelationItem({ r, perspective }: { r: Relation; perspective?: "from" | "to" }) {
  const other = perspective === "from" ? r.to : perspective === "to" ? r.from : undefined;
  const types = r.operation.eventTypes ?? [];
  return (
    <li className="rel">
      <div className="rel__who">
        {other ? (
          <>
            <span className="muted">{perspective === "from" ? "→" : "←"}</span>
            <SLink to={appPath(other)}>{other}</SLink>
          </>
        ) : (
          <>
            <SLink to={appPath(r.from)}>{r.from}</SLink>
            <span className="muted" aria-label="to">
              →
            </span>
            <SLink to={appPath(r.to)}>{r.to}</SLink>
          </>
        )}
        <span className="muted">{r.kind}</span>
      </div>
      <div className="chips">
        <TechTag t={r.technology} prov={r.provenance} />
        <ProvTag p={r.provenance} />
      </div>
      <div className="rel__op">
        {relationLabel(r)}
        {r.technology === "event" && r.operation.operationId ? ` · ${r.operation.operationId}` : ""}
      </div>
      {types.length > 0 && (
        <div className="rel__types" aria-label="Event types">
          {types.slice(0, 12).map((t) => (
            <SLink key={t} to={eventPath(t)} title={t}>
              {shortType(t).split(".").slice(-2).join(".")}
            </SLink>
          ))}
          {types.length > 12 && <span className="muted">+{types.length - 12} more</span>}
        </div>
      )}
      {r.business && <BusinessFacets b={r.business} />}
      {r.evidence.length > 0 && (
        <div className="rel__ev">
          <span className="muted">Evidence</span>
          {r.evidence.map((e, i) => (
            <a key={i} href={evidenceUrl(e)} target="_blank" rel="noreferrer noopener" title={e.note}>
              {e.repository.replace(/^IQVO\//, "")}/{e.path}
              {e.commit ? `@${shortSha(e.commit)}` : ""}
            </a>
          ))}
          {r.evidence.some((e) => e.note) && <span className="muted">{r.evidence.find((e) => e.note)?.note}</span>}
        </div>
      )}
    </li>
  );
}

export function RelationList({ items, perspective, empty = "None." }: { items: Relation[]; perspective?: "from" | "to"; empty?: string }) {
  if (!items.length) return <p className="asset__empty">{empty}</p>;
  return (
    <ul>
      {items.map((r) => (
        <RelationItem key={r.id} r={r} perspective={perspective} />
      ))}
    </ul>
  );
}
