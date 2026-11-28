import { useMemo, useState } from "react";
import { useSearchParams } from "react-router-dom";
import { useApi } from "../api/hooks";
import type { ApplicationSummary, Domain, List } from "../api/types";
import { appPath, AssetKinds, Async, DomainChip, Empty, Num, PageHeader, SLink } from "../components/ui";
import { KIND_LABEL } from "../lib/format";

type SortKey = "id" | "domainId" | "kind" | "publishes" | "consumes" | "inbound" | "outbound" | "findings";
const COLS: { key: SortKey; label: string; num?: boolean; cls?: string }[] = [
  { key: "id", label: "Application" },
  { key: "domainId", label: "Domain", cls: "hide-sm" },
  { key: "kind", label: "Kind", cls: "hide-md" },
  { key: "publishes", label: "Publishes", num: true, cls: "hide-md" },
  { key: "consumes", label: "Consumes", num: true, cls: "hide-md" },
  { key: "inbound", label: "In", num: true },
  { key: "outbound", label: "Out", num: true, cls: "hide-sm" },
  { key: "findings", label: "Findings", num: true, cls: "hide-sm" },
];

const val = (a: ApplicationSummary, k: SortKey): string | number => (k === "id" || k === "domainId" || k === "kind" ? a[k] : a.counts[k]);

export default function Applications() {
  const [sp, setSp] = useSearchParams();
  const q = sp.get("q") ?? "";
  const domain = sp.get("domain") ?? "";
  const kind = sp.get("kind") ?? "";
  const standard = sp.get("standard") ?? "";
  const [sort, setSort] = useState<{ key: SortKey; desc: boolean }>({ key: "id", desc: false });
  const apps = useApi<List<ApplicationSummary>>("/v1/applications", { domain, kind });
  const domains = useApi<List<Domain>>("/v1/domains");
  const setParam = (k: string, v: string) => {
    const next = new URLSearchParams(sp);
    if (v) next.set(k, v);
    else next.delete(k);
    setSp(next, { replace: true });
  };
  const rows = useMemo(() => {
    const t = q.trim().toLowerCase();
    const xs = (apps.data?.items ?? []).filter((a) => (!standard || a.standard.level === standard) && (!t || a.id.includes(t) || a.name.toLowerCase().includes(t) || (a.purpose ?? "").toLowerCase().includes(t)));
    return xs.sort((a, b) => {
      const x = val(a, sort.key);
      const y = val(b, sort.key);
      const c = typeof x === "number" && typeof y === "number" ? x - y : String(x).localeCompare(String(y));
      return (sort.desc ? -c : c) || a.id.localeCompare(b.id);
    });
  }, [apps.data, sort, standard, q]);
  const domainName = (id: string) => domains.data?.items.find((d) => d.id === id)?.name ?? id;

  return (
    <>
      <PageHeader eyebrow="Landscape" title="Applications" sub="Every application of the fleet: bounded contexts from the ecosystem catalog plus the experiences, agents, platform pieces and test doubles around them." />
      <div className="filters" role="search">
        <label className="field field--grow">
          <span>Filter</span>
          <input className="input" type="search" value={q} placeholder="id, name or purpose" onChange={(e) => setParam("q", e.target.value)} />
        </label>
        <label className="field">
          <span>Domain</span>
          <select className="select" value={domain} onChange={(e) => setParam("domain", e.target.value)}>
            <option value="">All domains</option>
            {(domains.data?.items ?? []).map((d) => (
              <option key={d.id} value={d.id}>
                {d.name}
              </option>
            ))}
          </select>
        </label>
        <label className="field">
          <span>Kind</span>
          <select className="select" value={kind} onChange={(e) => setParam("kind", e.target.value)}>
            <option value="">All kinds</option>
            {Object.entries(KIND_LABEL).map(([k, l]) => (
              <option key={k} value={k}>
                {l}
              </option>
            ))}
          </select>
        </label>
        <label className="field">
          <span>Standard</span>
          <select className="select" value={standard} onChange={(e) => setParam("standard", e.target.value)}>
            <option value="">Any</option>
            <option value="bundle">System bundle</option>
            <option value="catalog">Catalog only</option>
          </select>
        </label>
        {apps.data && (
          <span className="filters__meta" role="status">
            {rows.length} of {apps.data.items.length}
          </span>
        )}
      </div>
      <Async state={apps}>
        {() =>
          rows.length === 0 ? (
            <Empty title="No application matches">Clear a filter to see more.</Empty>
          ) : (
            <div className="card card--flush">
              <div className="tbl-wrap">
                <table className="tbl">
                  <caption className="sr">Applications, sortable by column</caption>
                  <thead>
                    <tr>
                      {COLS.map((c) => (
                        <th key={c.key} className={`${c.num ? "num " : ""}${c.cls ?? ""}`} aria-sort={sort.key === c.key ? (sort.desc ? "descending" : "ascending") : "none"}>
                          <button type="button" onClick={() => setSort((s) => ({ key: c.key, desc: s.key === c.key ? !s.desc : !!c.num }))}>
                            {c.label}
                            <span aria-hidden="true">{sort.key === c.key ? (sort.desc ? "↓" : "↑") : ""}</span>
                          </button>
                        </th>
                      ))}
                      <th className="hide-md">Assets</th>
                    </tr>
                  </thead>
                  <tbody>
                    {rows.map((a) => (
                      <tr key={a.id}>
                        <td>
                          <SLink to={appPath(a.id)}>{a.name}</SLink>
                          <span className="sub id">
                            {a.id}
                            {a.standard.level === "bundle" ? ` · bundle ${a.standard.bundleVersion ?? ""}` : ""}
                          </span>
                        </td>
                        <td className="hide-sm">
                          <DomainChip id={a.domainId} name={domainName(a.domainId)} />
                        </td>
                        <td className="hide-md nowrap">
                          {KIND_LABEL[a.kind]}
                          {a.classification && <span className="sub">{a.classification}</span>}
                        </td>
                        <td className="num hide-md">
                          <Num n={a.counts.publishes} />
                        </td>
                        <td className="num hide-md">
                          <Num n={a.counts.consumes} />
                        </td>
                        <td className="num">
                          <Num n={a.counts.inbound} />
                        </td>
                        <td className="num hide-sm">
                          <Num n={a.counts.outbound} />
                        </td>
                        <td className="num hide-sm">
                          <Num n={a.counts.findings} />
                        </td>
                        <td className="hide-md">
                          <AssetKinds kinds={a.assetKinds} />
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          )
        }
      </Async>
    </>
  );
}
