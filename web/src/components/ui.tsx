import { useState, type ReactNode } from "react";
import { Link, useSearchParams, type LinkProps } from "react-router-dom";
import { api, ApiError } from "../api/client";
import { invalidateAll, type ApiState } from "../api/hooks";
import type { ApplicationSummary, Finding, Provenance, Snapshot, Technology } from "../api/types";
import { KIND_LABEL, PROV_LABEL, TECH_LABEL } from "../lib/format";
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

export const appPath = (id: string) => `/applications/${encodeURIComponent(id)}`;
export const eventPath = (type: string) => `/events/${encodeURIComponent(type)}`;
export const domainPath = (id: string) => `/domains/${encodeURIComponent(id)}`;
export const impactPath = (target: string) => `/impact?target=${encodeURIComponent(target)}`;
export const graphFocusPath = (id: string, extra = "") => `/graph?focus=${encodeURIComponent(id)}&depth=1${extra}`;

// ---------- small badges ----------
export function DomainChip({ id, name, link = true }: { id: string; name?: string; link?: boolean }) {
  const cls = `chip chip--domain ${tintClass(id)}`;
  return link ? (
    <SLink className={cls} to={domainPath(id)}>
      {name ?? id}
    </SLink>
  ) : (
    <span className={cls}>{name ?? id}</span>
  );
}
export const TechTag = ({ t, prov }: { t: Technology; prov?: Provenance }) => <span className={`tech tech--${t}${prov ? ` prov--${prov}` : ""}`}>{TECH_LABEL[t]}</span>;
export const ProvTag = ({ p }: { p: Provenance }) => <span className={`prov prov--${p}`}>{PROV_LABEL[p]}</span>;
export const SevBadge = ({ s }: { s: Finding["severity"] }) => <span className={`sev sev--${s}`}>{s}</span>;
export const KindChip = ({ k }: { k: string }) => <span className="chip">{KIND_LABEL[k] ?? k}</span>;
const AK: Record<string, string> = { openapi: "API", asyncapi: "EVT", mcp: "MCP", a2a: "A2A" };
const AK_TITLE: Record<string, string> = { openapi: "OpenAPI (REST)", asyncapi: "AsyncAPI (events)", mcp: "MCP server", a2a: "A2A agent" };
export function AssetKinds({ kinds }: { kinds: ApplicationSummary["assetKinds"] }) {
  if (!kinds.length) return <span className="zero">—</span>;
  return (
    <span className="chips">
      {kinds.map((k) => (
        <abbr key={k} className={`akind akind--${k}`} title={AK_TITLE[k]}>
          {AK[k]}
        </abbr>
      ))}
    </span>
  );
}
export const Num = ({ n }: { n: number }) => <span className={n === 0 ? "num zero" : "num"}>{n.toLocaleString("en")}</span>;
export function StatusTag({ s }: { s: Snapshot["status"] }) {
  return <span className={`status status--${s}`}>{s}</span>;
}

// ---------- states ----------
export function Loading({ label = "Loading", rows = 4 }: { label?: string; rows?: number }) {
  return (
    <div className="loading" role="status" aria-live="polite">
      <span className="sr">{label}…</span>
      <div className="sk sk--h" />
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className={`sk ${i % 3 === 1 ? "sk--w80" : i % 3 === 2 ? "sk--w60" : ""}`} />
      ))}
    </div>
  );
}

export function RequestImportButton({ variant = "solid" }: { variant?: "solid" | "mint" | "ghost" }) {
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<string>();
  const run = async () => {
    setBusy(true);
    setMsg(undefined);
    try {
      const s = await api.post<Snapshot>("/v1/snapshots");
      setMsg(`Import ${s.id} requested (${s.status}).`);
      invalidateAll();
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
      <p>The registry has not completed an import of the fleet's contracts. An import reads the ecosystem catalog, every application's system bundle and pinned contracts from GitHub and freezes them as a snapshot.</p>
      <RequestImportButton />
    </section>
  );
}

export function ErrorState({ error, onRetry }: { error: ApiError; onRetry?: () => void }) {
  if (error.isNoSnapshot) return <EmptyLandscape />;
  return (
    <section className="state state--error" role="alert">
      <span className="state__code">{error.status ? `HTTP ${error.status}` : "network"}</span>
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

export function Empty({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div className="state">
      <h2>{title}</h2>
      {children && <p>{children}</p>}
    </div>
  );
}

/** Renders loading / error / empty-landscape for an ApiState, else children(data). */
export function Async<T>({ state, children, rows }: { state: ApiState<T>; children: (data: T) => ReactNode; rows?: number }) {
  if (state.error) return <ErrorState error={state.error} onRetry={state.reload} />;
  if (state.data === undefined) return <Loading rows={rows} />;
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
