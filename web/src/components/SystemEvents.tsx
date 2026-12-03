// A system's event interface at a glance: the events it consumes, grouped by
// the system that publishes them, and the events it publishes with the systems
// that consume each one. Consumed events come from the system's event
// dependencies (SystemRelationship.messages); published ones from the
// messages the system owns, so an event nobody consumes still shows (with its
// declared no-consumer reason).
import { useMemo } from "react";
import type { ApiState } from "../api/hooks";
import type { DependencyMessage, MessageList, Ref, System } from "../api/types";
import { Async, RefChip, RefLink } from "./ui";

export type ConsumedGroup = { producer: Ref; events: DependencyMessage[] };

/** The events a system consumes from other systems, one group per publisher (by name). */
export function consumedEvents(s: Pick<System, "dependsOn">): ConsumedGroup[] {
  return s.dependsOn
    .map((r) => ({ producer: r.system, events: r.messages.filter((m) => m.technology === "event") }))
    .filter((g) => g.events.length > 0)
    .sort((a, b) => a.producer.name.localeCompare(b.producer.name));
}

/** Per event the system publishes: the systems that consume it. */
export function consumersByEvent(s: Pick<System, "dependedOnBy">): Map<string, Ref[]> {
  const out = new Map<string, Ref[]>();
  for (const r of s.dependedOnBy)
    for (const m of r.messages)
      if (m.technology === "event") out.set(m.id, [...(out.get(m.id) ?? []), r.system].sort((a, b) => a.name.localeCompare(b.name)));
  return out;
}

const plural = (n: number, one: string, many = `${one}s`) => `${n.toLocaleString("en")} ${n === 1 ? one : many}`;

/** How many distinct events a system consumes from other systems. */
export const consumedCount = (groups: ConsumedGroup[]) => new Set(groups.flatMap((g) => g.events.map((e) => e.id))).size;

/** `published` is `GET /v1/messages?system=<id>&kind=event` (the page shares it with its stats). */
export function SystemEvents({ system, published }: { system: System; published: ApiState<MessageList> }) {
  const consumed = useMemo(() => consumedEvents(system), [system]);
  const consumers = useMemo(() => consumersByEvent(system), [system]);
  const nConsumed = consumedCount(consumed);
  return (
    <section className="section sysev" id="events" aria-labelledby="sysev-title">
      <h2 className="section-title" id="sysev-title">
        Events
        <span className="count">
          consumes {plural(nConsumed, "event")} · publishes {published.data ? published.data.items.length : "…"}
        </span>
      </h2>
      <div className="grid grid--2">
        <section className="card" aria-labelledby="sysev-in">
          <h3 className="sysev__title" id="sysev-in">
            Consumes <span className="count">{consumed.length ? `${plural(nConsumed, "event")} from ${plural(consumed.length, "system")}` : "0"}</span>
          </h3>
          {consumed.length ? (
            <ul className="sysev__list">
              {consumed.map((g) => (
                <li key={g.producer.id} className="sysev__row">
                  <span className="sysev__who">
                    <span className="muted">from</span> <RefLink r={g.producer} />
                    <span className="count">{g.events.length}</span>
                  </span>
                  <span className="chips">
                    {g.events.map((e) => (
                      <RefChip key={e.id} r={e} />
                    ))}
                  </span>
                </li>
              ))}
            </ul>
          ) : (
            <p className="muted">Consumes no event of another system in this snapshot.</p>
          )}
        </section>
        <section className="card" aria-labelledby="sysev-out">
          <h3 className="sysev__title" id="sysev-out">
            Publishes <span className="count">{published.data ? plural(published.data.items.length, "event") : ""}</span>
          </h3>
          <Async state={published} rows={3}>
            {(list) =>
              list.items.length ? (
                <ul className="sysev__list sysev__list--pub">
                  {[...list.items]
                    .sort((a, b) => a.name.localeCompare(b.name))
                    .map((m) => {
                      const to = consumers.get(m.id) ?? [];
                      return (
                        <li key={m.id} className="sysev__row sysev__row--pub">
                          <RefChip r={{ type: "event", id: m.id, name: m.name, version: m.version }} />
                          <span className="sysev__to">
                            {to.length ? (
                              <>
                                <span className="sysev__arrow" aria-hidden="true" title="consumed by">
                                  →
                                </span>
                                <span className="sr">consumed by</span>
                                <span className="sysev__cons">
                                  {to.map((c, i) => (
                                    <span key={c.id}>
                                      <RefLink r={c} />
                                      {i < to.length - 1 ? "," : ""}
                                    </span>
                                  ))}
                                </span>
                              </>
                            ) : (
                              <span className="muted" title={m.noConsumerReason}>
                                {m.noConsumerReason ? "no consumer (by design)" : "no consumer"}
                              </span>
                            )}
                          </span>
                        </li>
                      );
                    })}
                </ul>
              ) : (
                <p className="muted">Publishes no event.</p>
              )
            }
          </Async>
        </section>
      </div>
    </section>
  );
}
