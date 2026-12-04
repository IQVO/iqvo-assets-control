// The Resources page of a resource (EventCatalog 5): every relationship it
// takes part in, with a Relationship column, Inbound / Outbound filters (shown
// when both directions exist), type filters (only for types present), a text
// filter, sortable columns and pagination. On top of EventCatalog: the
// provenances of every relationship.
import { useMemo, useState } from "react";
import { useApi } from "../api/hooks";
import type { ResourcesRow, ResourcesTable as Table } from "../api/types";
import { typeLabel } from "../lib/format";
import { graphPath, lensFor, refPath } from "../lib/paths";
import { Async, Empty, Pager, ProvChips, RefLink, Seg, SLink, SortTh, TypeBadge, usePaged, type SortState } from "./ui";

type Dir = "all" | "inbound" | "outbound";
type Key = "name" | "type" | "relationship" | "version";
const TYPE_ORDER = ["domain", "subdomain", "system", "service", "container", "event", "command", "query", "channel", "journey", "flow", "entity", "user", "team", "actor"];

export function filterRows(rows: ResourcesRow[], f: { dir: Dir; types: string[]; q: string }, sort: SortState<Key>): ResourcesRow[] {
  const q = f.q.trim().toLowerCase();
  const out = rows.filter(
    (r) => (f.dir === "all" || r.direction === f.dir) && (!f.types.length || f.types.includes(r.resource.type)) && (!q || r.resource.name.toLowerCase().includes(q) || r.resource.id.toLowerCase().includes(q)),
  );
  const val = (r: ResourcesRow) => (sort.key === "name" ? r.resource.name.toLowerCase() : sort.key === "type" ? String(TYPE_ORDER.indexOf(r.resource.type)).padStart(2, "0") : sort.key === "version" ? (r.resource.version ?? "") : r.relationship);
  return out.sort((a, b) => (val(a) < val(b) ? -sort.dir : val(a) > val(b) ? sort.dir : 0));
}

function Rows({ table }: { table: Table }) {
  const [dir, setDir] = useState<Dir>("all");
  const [types, setTypes] = useState<string[]>([]);
  const [q, setQ] = useState("");
  const [sort, setSort] = useState<SortState<Key>>({ key: "relationship", dir: 1 });
  const present = useMemo(() => TYPE_ORDER.filter((t) => table.items.some((r) => r.resource.type === t)), [table]);
  const both = table.items.some((r) => r.direction === "inbound") && table.items.some((r) => r.direction === "outbound");
  const rows = useMemo(() => filterRows(table.items, { dir, types, q }, sort), [table, dir, types, q, sort]);
  const { rows: page, pager, reset } = usePaged(rows, 25);
  if (!table.items.length) return <Empty title="No relationships">Nothing in this snapshot connects to {table.resource.name}.</Empty>;
  const count = (t: string) => table.items.filter((r) => r.resource.type === t && (dir === "all" || r.direction === dir)).length;
  return (
    <div className="restable">
      <div className="filters">
        {both && (
          <Seg
            label="Direction"
            value={dir}
            onChange={(d) => {
              setDir(d);
              reset();
            }}
            options={[
              { id: "all", label: `All ${table.items.length}` },
              { id: "inbound", label: `Inbound ${table.items.filter((r) => r.direction === "inbound").length}` },
              { id: "outbound", label: `Outbound ${table.items.filter((r) => r.direction === "outbound").length}` },
            ]}
          />
        )}
        {present.length > 1 && (
          <div className="chips" role="group" aria-label="Resource types">
            {present.map((t) => (
              <button
                key={t}
                type="button"
                className="chip chip--toggle"
                aria-pressed={types.includes(t)}
                onClick={() => {
                  setTypes((xs) => (xs.includes(t) ? xs.filter((x) => x !== t) : [...xs, t]));
                  reset();
                }}
              >
                <span className={`dot dot--${t}`} aria-hidden="true" />
                {typeLabel(t, true)} <span className="num">{count(t)}</span>
              </button>
            ))}
          </div>
        )}
        <label className="field field--grow">
          <span className="sr">Filter resources</span>
          <input
            className="input"
            placeholder="Filter…"
            value={q}
            onChange={(e) => {
              setQ(e.target.value);
              reset();
            }}
          />
        </label>
      </div>
      <div className="card card--flush">
        <div className="tbl-wrap">
          <table className="tbl">
            <caption className="sr">Resources connected to {table.resource.name}</caption>
            <thead>
              <tr>
                <SortTh k="name" sort={sort} onSort={setSort}>
                  Name
                </SortTh>
                <SortTh k="type" sort={sort} onSort={setSort}>
                  Type
                </SortTh>
                <SortTh k="relationship" sort={sort} onSort={setSort}>
                  Relationship
                </SortTh>
                <th className="hide-sm">Direction</th>
                <SortTh k="version" sort={sort} onSort={setSort} className="hide-md">
                  Version
                </SortTh>
                <th className="hide-sm">Provenance</th>
                <th>
                  <span className="sr">Actions</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {page.map((r) => (
                <tr key={`${r.relationshipId}|${r.direction}|${r.resource.type}:${r.resource.id}`}>
                  <td>
                    <RefLink r={r.resource} />
                    <span className="sub mono">{r.resource.id}</span>
                  </td>
                  <td>
                    <TypeBadge type={r.resource.type} />
                  </td>
                  <td className="nowrap">{r.relationship}</td>
                  <td className="hide-sm">
                    <span className={`dir dir--${r.direction}`}>{r.direction}</span>
                  </td>
                  <td className="hide-md mono">{r.resource.version ?? "—"}</td>
                  <td className="hide-sm">
                    <ProvChips ps={r.provenance} />
                  </td>
                  <td className="nowrap right">
                    {refPath(r.resource) && r.resource.type !== "flow" && r.resource.type !== "journey" && r.resource.type !== "entity" && (
                      <SLink className="rowlink" to={graphPath(`${r.resource.type}:${r.resource.id}`, lensFor(r.resource.type))} aria-label={`${r.resource.name} in the architecture graph`}>
                        graph
                      </SLink>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
      {!rows.length && <p className="muted pad">No row matches the filters.</p>}
      <Pager label="Resources" {...pager} />
    </div>
  );
}

/** GET /v1/resources/{type}/{id} as EventCatalog's Resources table. */
export function ResourcesTable({ type, id }: { type: string; id: string }) {
  const t = useApi<Table>(`/v1/resources/${type}/${encodeURIComponent(id)}`);
  return <Async state={t}>{(table) => <Rows table={table} />}</Async>;
}
