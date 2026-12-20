// Small pieces of the decision records (ADR 0016) the eager catalog pages use: the status chip, the
// section on a system's and a service's page, and the links of a message's ADR references. Apart
// from pages/Decisions.tsx so the system, service and message pages do not import a page that
// imports them back.
import { useMemo } from "react";
import { useDecisions } from "../api/decisions";
import type { Decision, DecisionStatus } from "../api/types";
import { adrNumber, byNumber, decisionHref, STATUS_HINT, STATUS_LABEL, STATUS_ORDER, systemDecisionsHref } from "../lib/decisions";
import { Async, SLink } from "./ui";
import "../styles/decisions.css";

export function StatusChip({ status }: { status: DecisionStatus }) {
  return (
    <span className={`dstatus dstatus--${status}`} title={STATUS_HINT[status]}>
      {STATUS_LABEL[status]}
    </span>
  );
}

/** "4 accepted · 1 superseded": how a collection of records stands. */
export function statusMix(items: Decision[]): string {
  const n = new Map<DecisionStatus, number>();
  for (const d of items) n.set(d.status, (n.get(d.status) ?? 0) + 1);
  return STATUS_ORDER.filter((s) => n.has(s))
    .map((s) => `${n.get(s)} ${STATUS_LABEL[s].toLowerCase()}`)
    .join(" · ");
}

/** The decision records of one system on its page (and its service's): the latest few, with the way to all of them. */
export function DecisionsSection({ system }: { system: string }) {
  const l = useDecisions({ system });
  const items = l.data?.items ?? [];
  if (l.error?.status === 404 && !l.error.isNoSnapshot) return null;
  const shown = [...items].sort((a, b) => b.number.localeCompare(a.number)).slice(0, 6);
  return (
    <section className="section" aria-labelledby="adr-title">
      <h2 className="section-title" id="adr-title">
        Decision records <span className="count">{l.data ? items.length : "…"}</span>
        {items.length > 0 && (
          <SLink className="section-title__link" to={systemDecisionsHref(system)}>
            All records →
          </SLink>
        )}
      </h2>
      <Async state={l} rows={3}>
        {() =>
          items.length ? (
            <>
              <p className="muted dsum">{statusMix(items)}. Each record explains why a contract of this system is the way it is.</p>
              <ul className="dlist">
                {shown.map((d) => (
                  <li key={d.id}>
                    <span className="mono dlist__n">{d.number}</span>
                    <SLink to={decisionHref(d.id)}>{d.title}</SLink>
                    <StatusChip status={d.status} />
                  </li>
                ))}
              </ul>
              {items.length > shown.length && <SLink to={systemDecisionsHref(system)}>{items.length - shown.length} more</SLink>}
            </>
          ) : (
            <p className="muted">This system's repository holds no decision records (docs/adr).</p>
          )
        }
      </Async>
    </section>
  );
}

/** ADR references of a message description ("ADR 0024 decision 3"), as links to the records of its system. */
export function DecisionRefs({ texts, system }: { texts: string[]; system?: string }) {
  const l = useDecisions({ system }, !!system);
  const nums = useMemo(() => byNumber(l.data?.items ?? []), [l.data]);
  return (
    <>
      {texts.map((t, i) => {
        const n = adrNumber(t);
        const d = n ? nums.get(n) : undefined;
        return (
          <span key={t}>
            {i > 0 && "; "}
            {d ? <SLink to={decisionHref(d.id)} title={d.title}>{t}</SLink> : t}
          </span>
        );
      })}
    </>
  );
}
