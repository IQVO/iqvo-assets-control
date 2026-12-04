import { useEffect, useRef, useState, type ReactNode } from "react";
import { Link, useSearchParams, type LinkProps } from "react-router-dom";
import { api, ApiError } from "../api/client";
import { invalidateAll, type ApiState } from "../api/hooks";
import type { Finding, Provenance, Ref, Snapshot, Technology } from "../api/types";
import { PROV_LABEL, PROV_TITLE, TECH_LABEL, typeLabel, type RowProvenance } from "../lib/format";
import { refPath } from "../lib/paths";
import { tintClass } from "../lib/theme";
import mark from "../assets/img/iqvo-mark.svg";

// ---------- links that keep the selected snapshot ----------
export function withSnapshot(to: string, snapshot?: string | null): string {
  if (!snapshot) return to;
  const [path, hash] = to.split("#");
  const sep = path.includes("?") ? "&" : "?";
  return `${path}${sep}snapshot=${encodeURIComponent(snapshot)}${hash ? `#${hash}` : ""}`;
}
export function useTo() {
  const [sp] = useSearchParams();
  const snap = sp.get("snapshot");
  return (to: string) => withSnapshot(to, snap);
}
export function SLink({ to, ...rest }: Omit<LinkProps, "to"> & { to: string }) {
  const t = useTo();
  return <Link to={t(to)} {...rest} />;
}

// ---------- resource badges ----------
/** The resource type as a coloured badge (one hue per type). */
export function TypeBadge({ type, label }: { type: string; label?: string }) {
  return <span className={`tbadge tbadge--${type}`}>{label ?? typeLabel(type)}</span>;
}

/** A link to a resource page (plain text for actors, which have no page). */
export function RefLink({ r, mono, className, children }: { r: Ref; mono?: boolean; className?: string; children?: ReactNode }) {
  const to = refPath(r);
  const cls = `${className ?? ""}${mono ? " mono" : ""}`.trim() || undefined;
  if (!to) return <span className={cls}>{children ?? r.name}</span>;
  return (
    <SLink to={to} className={cls}>
      {children ?? r.name}
    </SLink>
  );
}

/** A compact chip: type dot + name, linking to the resource. */
export function RefChip({ r }: { r: Ref }) {
  const to = refPath(r);
  const body = (
    <>
      <span className={`dot dot--${r.type}`} aria-hidden="true" />
      {r.name}
    </>
  );
  return to ? (
    <SLink to={to} className="chip" title={`${typeLabel(r.type)} ${r.id}`}>
      {body}
    </SLink>
  ) : (
    <span className="chip">{body}</span>
  );
}
export function RefChips({ refs, empty = "—", max = 12 }: { refs: Ref[]; empty?: ReactNode; max?: number }) {
  if (!refs.length) return <span className="zero">{empty}</span>;
  return (
    <span className="chips">
      {refs.slice(0, max).map((r) => (
        <RefChip key={`${r.type}:${r.id}`} r={r} />
      ))}
      {refs.length > max && <span className="muted">+{refs.length - max} more</span>}
    </span>
  );
}

export function DomainChip({ r, link = true }: { r: Pick<Ref, "id" | "name" | "type">; link?: boolean }) {
  const cls = `chip chip--domain ${tintClass(r.id)}`;
  return link ? (
    <SLink className={cls} to={refPath({ type: r.type, id: r.id })!}>
      {r.name}
    </SLink>
  ) : (
    <span className={cls}>{r.name}</span>
  );
}

export const ProvTag = ({ p }: { p: Provenance | RowProvenance }) => (
  <span className={`prov prov--${p}`} title={PROV_TITLE[p]}>
    {PROV_LABEL[p]}
  </span>
);
export function ProvChips({ ps }: { ps: (Provenance | RowProvenance)[] }) {
  if (!ps.length) return <span className="zero">—</span>;
  return (
    <span className="chips chips--tight">
      {ps.map((p) => (
        <ProvTag key={p} p={p} />
      ))}
    </span>
  );
}
export const TechTag = ({ t }: { t: Technology | string }) => <span className={`tech tech--${t}`}>{TECH_LABEL[t] ?? t}</span>;
export const SevBadge = ({ s }: { s: Finding["severity"] }) => <span className={`sev sev--${s}`}>{s}</span>;
export const Num = ({ n }: { n: number }) => <span className={n === 0 ? "num zero" : "num"}>{n.toLocaleString("en")}</span>;
export function StatusTag({ s }: { s: Snapshot["status"] }) {
  return <span className={`status status--${s}`}>{s}</span>;
}

// ---------- states ----------
export type SkeletonKind = "lines" | "table" | "page" | "cards" | "map";

/** A placeholder shaped like what is coming (role=status, announced once). */
export function Loading({ label = "Loading", rows = 4, kind = "lines" }: { label?: string; rows?: number; kind?: SkeletonKind }) {
  const lines = (n: number) => Array.from({ length: n }, (_, i) => <div key={i} className={`sk ${i % 3 === 1 ? "sk--w80" : i % 3 === 2 ? "sk--w60" : ""}`} />);
  let body: ReactNode;
  if (kind === "table") {
    body = (
      <div className="skt">
        <div className="skt__head" />
        {Array.from({ length: Math.max(rows, 8) }, (_, i) => (
          <div key={i} className="skt__row">
            <span className={`sk ${i % 2 ? "sk--w60" : "sk--w80"}`} />
            <span className="sk sk--w60" />
            <span className="sk sk--w40" />
            <span className="sk sk--w20" />
          </div>
        ))}
      </div>
    );
  } else if (kind === "page") {
    body = (
      <>
        <div className="sk sk--sm sk--w20" />
        <div className="sk sk--h" />
        <div className="sk sk--w60" />
        <div className="skstats">
          {Array.from({ length: 6 }, (_, i) => (
            <div key={i} className="sk sk--stat" />
          ))}
        </div>
        <div className="skpage">
          <div className="loading">
            <div className="sk sk--block sk--dark" />
            {lines(rows)}
          </div>
          <div className="sk sk--side" />
        </div>
      </>
    );
  } else if (kind === "cards") {
    body = (
      <div className="skcards">
        {Array.from({ length: Math.max(rows, 6) }, (_, i) => (
          <div key={i} className="sk sk--card" />
        ))}
      </div>
    );
  } else if (kind === "map") {
    body = <div className="sk sk--block sk--dark sk--map" />;
  } else {
    body = (
      <>
        <div className="sk sk--h" />
        {lines(rows)}
      </>
    );
  }
  return (
    <div className={`loading loading--${kind}`} role="status" aria-live="polite">
      <span className="sr">{label}…</span>
      {body}
    </div>
  );
}

/** Keyboard key(s) as shown in the UI. */
export const Kbd = ({ children }: { children: ReactNode }) => <kbd>{children}</kbd>;

export function RequestImportButton({ variant = "solid" }: { variant?: "solid" | "mint" | "ghost" }) {
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<string>();
  const alive = useRef(true);
  useEffect(
    () => () => {
      alive.current = false;
    },
    [],
  );
  const run = async () => {
    setBusy(true);
    setMsg(undefined);
    try {
      const s = await api.post<Snapshot>("/v1/snapshots");
      setMsg(`Import ${s.id} requested (${s.status}). The page refreshes when it completes.`);
      // the import runs in the background: poll it, then refresh every view once
      const poll = async (tries: number) => {
        if (!alive.current || tries <= 0) return;
        const cur = await api.get<Snapshot>(`/v1/snapshots/${encodeURIComponent(s.id)}`).catch(() => undefined);
        if (cur?.status === "completed") invalidateAll();
        else if (cur?.status === "failed") setMsg(`Import ${s.id} failed${cur.failureReason ? `: ${cur.failureReason}` : ""}.`);
        else window.setTimeout(() => void poll(tries - 1), 3000);
      };
      window.setTimeout(() => void poll(200), 3000);
    } catch (e) {
      setMsg(e instanceof ApiError ? `${e.problem.title}${e.problem.detail ? `: ${e.problem.detail}` : ""}` : String(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <span className="chips">
      <button type="button" className={`btn btn--${variant}`} onClick={run} disabled={busy}>
        {busy ? "Requesting…" : "Request an import"}
      </button>
      <span role="status" className="muted">
        {msg}
      </span>
    </span>
  );
}

export function EmptyLandscape() {
  return (
    <section className="state state--empty" aria-labelledby="empty-title">
      <img className="state__art" src={mark} alt="" />
      <h2 id="empty-title">No snapshot yet — request an import</h2>
      <p>
        No completed import matches. An import reads the ecosystem's EventCatalog (domains, services, messages, channels), every system's System Assets bundle and pinned contracts from GitHub, and freezes them as a snapshot.
      </p>
      <RequestImportButton />
    </section>
  );
}

export function ErrorState({ error, onRetry }: { error: ApiError; onRetry?: () => void }) {
  if (error.isNoSnapshot) return <EmptyLandscape />;
  return (
    <section className="state state--error" role="alert">
      <span className="state__code">
        {error.status ? `HTTP ${error.status}` : "network"}
        {error.problem.code ? ` · ${error.problem.code}` : ""}
      </span>
      <h2>{error.problem.title}</h2>
      {error.problem.detail && <p>{error.problem.detail}</p>}
      {onRetry && (
        <button type="button" className="btn btn--ghost" onClick={onRetry}>
          Try again
        </button>
      )}
    </section>
  );
}

export function Empty({ title, children, action }: { title: string; children?: ReactNode; action?: ReactNode }) {
  return (
    <div className="state state--soft">
      <span className="state__glyph" aria-hidden="true" />
      <h2>{title}</h2>
      {children && <p>{children}</p>}
      {action}
    </div>
  );
}

/** Renders loading / error / empty-landscape for an ApiState, else children(data). */
export function Async<T>({ state, children, rows, skeleton }: { state: ApiState<T>; children: (data: T) => ReactNode; rows?: number; skeleton?: SkeletonKind }) {
  if (state.error) return <ErrorState error={state.error} onRetry={state.reload} />;
  if (state.data === undefined) return <Loading rows={rows} kind={skeleton} />;
  return <>{children(state.data)}</>;
}

export function PageHeader({ eyebrow, title, sub, actions }: { eyebrow?: ReactNode; title: ReactNode; sub?: ReactNode; actions?: ReactNode }) {
  return (
    <header className="ph">
      <div className="ph__main">
        {eyebrow && <div className="ph__eyebrow">{eyebrow}</div>}
        <h1>{title}</h1>
        {sub && <p className="ph__sub">{sub}</p>}
      </div>
      {actions && <div className="ph__actions">{actions}</div>}
    </header>
  );
}

/** Segmented control (aria-pressed buttons). */
export function Seg<T extends string>({ value, options, onChange, label, dark }: { value: T; options: { id: T; label: ReactNode; title?: string }[]; onChange: (v: T) => void; label: string; dark?: boolean }) {
  return (
    <div className={`seg${dark ? " seg--dark" : ""}`} role="group" aria-label={label}>
      {options.map((o) => (
        <button key={o.id} type="button" aria-pressed={value === o.id} title={o.title} onClick={() => onChange(o.id)}>
          {o.label}
        </button>
      ))}
    </div>
  );
}

/** Client-side pagination footer. */
export function Pager({ page, pages, total, per, onPage, onPer, label }: { page: number; pages: number; total: number; per: number; onPage: (p: number) => void; onPer?: (n: number) => void; label: string }) {
  if (total <= 10 && !onPer) return null;
  const from = total ? page * per + 1 : 0;
  const to = Math.min(total, (page + 1) * per);
  return (
    <nav className="pager" aria-label={`${label} pages`}>
      <span className="muted">
        {from.toLocaleString("en")}–{to.toLocaleString("en")} of {total.toLocaleString("en")}
      </span>
      {onPer && (
        <label className="pager__per">
          <span>Per page</span>
          <select className="select select--sm" value={per} onChange={(e) => onPer(Number(e.target.value))}>
            {[10, 25, 50, 100].map((n) => (
              <option key={n} value={n}>
                {n}
              </option>
            ))}
          </select>
        </label>
      )}
      <span className="pager__btns">
        <button type="button" className="btn btn--ghost btn--sm" disabled={page <= 0} onClick={() => onPage(page - 1)}>
          Previous
        </button>
        <span className="num">
          {page + 1} / {Math.max(pages, 1)}
        </span>
        <button type="button" className="btn btn--ghost btn--sm" disabled={page >= pages - 1} onClick={() => onPage(page + 1)}>
          Next
        </button>
      </span>
    </nav>
  );
}

export function usePaged<T>(items: T[], perDefault = 25) {
  const [page, setPage] = useState(0);
  const [per, setPer] = useState(perDefault);
  const pages = Math.max(1, Math.ceil(items.length / per));
  const p = Math.min(page, pages - 1);
  return {
    rows: items.slice(p * per, (p + 1) * per),
    pager: { page: p, pages, total: items.length, per, onPage: setPage, onPer: (n: number) => { setPer(n); setPage(0); } },
    reset: () => setPage(0),
  };
}

/** A sortable column header (aria-sort on the th). */
export type SortState<K extends string> = { key: K; dir: 1 | -1 };
export function SortTh<K extends string>({ k, sort, onSort, children, className }: { k: K; sort: SortState<K>; onSort: (s: SortState<K>) => void; children: ReactNode; className?: string }) {
  const active = sort.key === k;
  return (
    <th className={className} aria-sort={active ? (sort.dir === 1 ? "ascending" : "descending") : "none"}>
      <button type="button" onClick={() => onSort({ key: k, dir: active ? (sort.dir === 1 ? -1 : 1) : 1 })}>
        {children}
        <span aria-hidden="true" className="sortmark">
          {active ? (sort.dir === 1 ? "▲" : "▼") : ""}
        </span>
      </button>
    </th>
  );
}

export function Stat({ n, label, to, attn }: { n: number | string; label: string; to?: string; attn?: boolean }) {
  const body = (
    <>
      <span className="stat__n">{typeof n === "number" ? n.toLocaleString("en") : n}</span>
      <span className="stat__l">{label}</span>
    </>
  );
  return to ? (
    <SLink className={`stat${attn ? " stat--attn" : ""}`} to={to}>
      {body}
    </SLink>
  ) : (
    <div className={`stat${attn ? " stat--attn" : ""}`}>{body}</div>
  );
}
