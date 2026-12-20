// Mock mode's decision records (ADR 0016): a compact sample set for two systems and the fleet's docs,
// so the pages can be exercised without the API. The real records are the repositories' docs/adr.
import type { Decision } from "../api/types";

type Sample = Omit<Decision, "sha256" | "size" | "relations" | "repository" | "path" | "commit" | "scope" | "collection" | "system"> & {
  collection: string;
  system?: { id: string; name: string };
  slug: string;
  relations?: Decision["relations"];
  text: string;
};

const COMMIT = "06ec0ed57a8dde252777c91f15831c51cf31ab9b";

const SAMPLES: Sample[] = [
  {
    id: "inventory-storage:0001",
    collection: "inventory-storage",
    system: { id: "inventory-storage", name: "Inventory Storage" },
    number: "0001",
    slug: "hexagonal-ports-and-adapters",
    title: "Hexagonal ports and adapters",
    status: "accepted",
    statusText: "Accepted (2026-09-02).",
    date: "2026-09-02",
    summary: "The domain depends on nothing; Postgres, Kafka and HTTP are adapters wired in cmd/.",
    text: `---
id: 0001-hexagonal-ports-and-adapters
title: "1. Hexagonal ports and adapters"
---

# 1. Hexagonal ports and adapters

## Status

Accepted (2026-09-02).

## Context

Stock rules must survive a change of database or broker.

## Decision

The domain layer imports nothing outside the domain. Adapters implement the ports:

- **inbound**: REST, MCP and A2A;
- **outbound**: Postgres and Kafka.

\`\`\`go
// cmd/api wires the layers
svc := usecases.New(repo, publisher)
\`\`\`
`,
  },
  {
    id: "inventory-storage:0002",
    collection: "inventory-storage",
    system: { id: "inventory-storage", name: "Inventory Storage" },
    number: "0002",
    slug: "chaotic-storage-over-fixed-slotting",
    title: "Chaotic storage over fixed slotting",
    status: "superseded",
    statusText: "Accepted (2026-09-09). Superseded by ADR 0003.",
    date: "2026-09-09",
    summary: "Stock goes to the nearest bin with room, not to a fixed slot per SKU.",
    relations: [{ kind: "superseded-by", number: "0003", decision: "inventory-storage:0003" }],
    text: `# 2. Chaotic storage over fixed slotting

## Status

Accepted (2026-09-09). Superseded by [ADR 0003](./0003-slotting-follows-demand.md).

## Context

Fixed slots left bins empty while receiving queued.

## Decision

| Option | Fill rate | Walk distance |
| --- | --- | --- |
| Fixed slot | 61% | short |
| Chaotic | 88% | longer |
`,
  },
  {
    id: "inventory-storage:0003",
    collection: "inventory-storage",
    system: { id: "inventory-storage", name: "Inventory Storage" },
    number: "0003",
    slug: "slotting-follows-demand",
    title: "Slotting follows demand",
    status: "accepted",
    statusText: "Accepted (2026-11-12). Supersedes ADR 0002.",
    date: "2026-11-12",
    summary: "Fast movers are slotted near the pack stations; the rest stay chaotic. The slotting plan arrives as an event.",
    relations: [{ kind: "supersedes", number: "0002", decision: "inventory-storage:0002" }],
    text: `# 3. Slotting follows demand

## Status

Accepted (2026-11-12). Supersedes ADR 0002.

## Context

ADR 0002 ignored demand. The \`SlotPlanApproved\` event now carries the plan, see the AsyncAPI document.

## Decision

1. Consume \`SlotPlanApproved\`.
2. Slot the top decile near the stations.
   - ties go to the lower walk distance
3. Keep everything else chaotic.
`,
  },
  {
    id: "dock-scheduling:0001",
    collection: "dock-scheduling",
    system: { id: "dock-scheduling", name: "Dock Scheduling" },
    number: "0001",
    slug: "dock-scheduling-bounded-context",
    title: "dock-scheduling is a bounded context",
    status: "accepted",
    statusText: "Accepted (2026-10-20).",
    date: "2026-10-20",
    summary: "Appointments, doors and carriers are one context with its own store.",
    text: `# 1. dock-scheduling is a bounded context

## Status

Accepted (2026-10-20).

## Context

Door time is the scarce resource of inbound.

## Decision

Create the context and publish appointment events as a Published Language.
`,
  },
  {
    id: "dock-scheduling:0002",
    collection: "dock-scheduling",
    system: { id: "dock-scheduling", name: "Dock Scheduling" },
    number: "0002",
    slug: "reschedule-window",
    title: "Reschedule window",
    status: "proposed",
    statusText: "Proposed (2026-12-01).",
    date: "2026-12-01",
    summary: "A carrier may move an appointment up to two hours before it.",
    text: `# 2. Reschedule window

## Status

Proposed (2026-12-01).

## Decision

Allow a reschedule until two hours before the slot.
`,
  },
  {
    id: "warehouse-docs:0001",
    collection: "warehouse-docs",
    number: "0001",
    slug: "cloudevents-everywhere",
    title: "CloudEvents on every Kafka message",
    status: "accepted",
    statusText: "Accepted (2026-09-20).",
    date: "2026-09-20",
    summary: "Every context publishes the same envelope, so a consumer reads any event the same way.",
    text: `# 1. CloudEvents on every Kafka message

## Status

Accepted (2026-09-20).

## Decision

Publish CloudEvents 1.0 on every topic. See [the standard](https://cloudevents.io).
`,
  },
  {
    id: "warehouse-docs.network:0001",
    collection: "warehouse-docs.network",
    number: "0001",
    slug: "retail-network-domain",
    title: "The retail network is a domain of ten contexts",
    status: "accepted",
    statusText: "Accepted (2026-10-01).",
    date: "2026-10-01",
    summary: "The retail network is modelled as ten bounded contexts under one domain.",
    text: `# 1. The retail network is a domain of ten contexts

## Status

Accepted (2026-10-01).
`,
  },
];

const raw = (s: Sample) => s.text;

/** The sample records, as the API lists them (fixtures recorded before ADR 0016 have none). */
export const sampleDecisions: Decision[] = SAMPLES.map((s) => ({
  id: s.id,
  collection: s.collection,
  scope: s.system ? "system" : "fleet",
  system: s.system ? { type: "system", id: s.system.id, name: s.system.name } : undefined,
  number: s.number,
  title: s.title,
  status: s.status,
  statusText: s.statusText,
  date: s.date,
  summary: s.summary,
  relations: s.relations ?? [],
  path: `docs/adr/${s.number}-${s.slug}.md`,
  repository: `IQVO/${s.collection.split(".")[0]}`,
  commit: COMMIT,
  sha256: s.id.replace(/\W/g, "").padEnd(64, "0").slice(0, 64),
  size: raw(s).length,
}));

/** The Markdown of a sample record. */
export const decisionText = (id: string): string | undefined => {
  const s = SAMPLES.find((x) => x.id === id);
  return s ? raw(s) : undefined;
};
