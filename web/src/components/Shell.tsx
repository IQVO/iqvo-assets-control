import { useCallback, useEffect, useState, type ReactNode } from "react";
import { NavLink, Outlet, useLocation, useNavigate, useSearchParams } from "react-router-dom";
import { useApi } from "../api/hooks";
import type { FindingList, SnapshotList } from "../api/types";
import { ageHours, relativeTime, shortSha } from "../lib/format";
import mark from "../assets/img/iqvo-mark.svg";
import {
  IconChannels, IconCommands, IconDomains, IconEntities, IconEvents, IconFindings, IconFlows, IconGraph, IconImpact, IconMenu, IconOverview,
  IconOwners, IconQueries, IconSearch, IconServices, IconSnapshots, IconSystems,
} from "./Icons";
import { SearchDialog, useSlashShortcut } from "./Search";
import { withSnapshot } from "./ui";

export function useSnapshots() {
  return useApi<SnapshotList>("/v1/snapshots", {}, { snapshot: false });
}

function NavItem({ to, icon, children, count, match }: { to: string; icon: ReactNode; children: ReactNode; count?: ReactNode; match?: string }) {
  const [sp] = useSearchParams();
  const loc = useLocation();
  const active = match ? loc.pathname.startsWith(match) : undefined;
  return (
    <NavLink to={withSnapshot(to, sp.get("snapshot"))} end={to === "/"} aria-current={active ? "page" : undefined}>
      {icon}
      <span>{children}</span>
      {count}
    </NavLink>
  );
}

function FindingsCount() {
  const f = useApi<FindingList>("/v1/findings", { severity: "error,warning" });
  const n = f.data?.items.length ?? 0;
  if (!n) return null;
  return (
    <span className="nav__count nav__count--attn" aria-label={`${n} findings need attention`}>
      {n}
    </span>
  );
}

function SnapshotSelect() {
  const snaps = useSnapshots();
  const [sp, setSp] = useSearchParams();
  const current = sp.get("snapshot") ?? "";
  const completed = (snaps.data?.items ?? []).filter((s) => s.status === "completed");
  const latest = completed[0];
  const shown = completed.find((s) => s.id === current) ?? latest;
  const age = ageHours(shown?.completedAt);
  const dot = current && current !== latest?.id ? "snapsel__dot--old" : age > 24 ? "snapsel__dot--stale" : "";
  return (
    <div className="snapsel">
      <span className={`snapsel__dot ${dot}`} aria-hidden="true" />
      <label htmlFor="snapshot-select">Snapshot</label>
      <select
        id="snapshot-select"
        className="select mono"
        value={current}
        disabled={!completed.length}
        onChange={(e) => {
          const next = new URLSearchParams(sp);
          if (e.target.value) next.set("snapshot", e.target.value);
          else next.delete("snapshot");
          setSp(next);
        }}
      >
        <option value="">{latest ? `latest · ${latest.id}` : snaps.error ? "unavailable" : snaps.data ? "none yet" : "…"}</option>
        {completed.slice(1).map((s) => (
          <option key={s.id} value={s.id}>
            {s.id} · {relativeTime(s.completedAt)}
          </option>
        ))}
        {current && !completed.some((s) => s.id === current) && <option value={current}>{current}</option>}
      </select>
      {shown && (
        <span className="snapsel__age" title={`ecosystem@${shortSha(shown.sources.find((x) => x.kind === "ecosystem")?.commit)}`}>
          {relativeTime(shown.completedAt)}
        </span>
      )}
    </div>
  );
}

export function Shell() {
  const [navOpen, setNavOpen] = useState(false);
  const [searchOpen, setSearchOpen] = useState(false);
  const loc = useLocation();
  const navigate = useNavigate();
  const openSearch = useCallback(() => setSearchOpen(true), []);
  useSlashShortcut(openSearch);
  useEffect(() => setNavOpen(false), [loc.pathname]);
  useEffect(() => {
    if (!navOpen) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setNavOpen(false);
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [navOpen]);
  const bleed = loc.pathname === "/graph";
  return (
    <div className="app" data-nav={navOpen ? "open" : "closed"}>
      <a className="skip" href="#main">
        Skip to content
      </a>
      <aside className="side" aria-label="Primary">
        <a
          className="brand"
          aria-label="IQVO Assets Control — overview"
          href={import.meta.env.BASE_URL}
          onClick={(e) => {
            e.preventDefault();
            navigate("/");
          }}
        >
          <img className="brand__mark" src={mark} alt="" width="30" height="33" />
          <span className="brand__text">
            <span className="brand__name">Assets Control</span>
            <span className="brand__sub">IQVO · design time</span>
          </span>
        </a>
        <nav className="nav" aria-label="Sections">
          <NavItem to="/" icon={<IconOverview />}>
            Overview
          </NavItem>
          <NavItem to="/graph" icon={<IconGraph />}>
            Architecture graph
          </NavItem>
          <span className="nav__label">Catalog</span>
          <NavItem to="/domains" icon={<IconDomains />}>
            Domains
          </NavItem>
          <NavItem to="/systems" icon={<IconSystems />}>
            Systems
          </NavItem>
          <NavItem to="/services" icon={<IconServices />}>
            Services
          </NavItem>
          <span className="nav__label nav__label--sub">Messages</span>
          <NavItem to="/events" icon={<IconEvents />}>
            Events
          </NavItem>
          <NavItem to="/commands" icon={<IconCommands />}>
            Commands
          </NavItem>
          <NavItem to="/queries" icon={<IconQueries />}>
            Queries
          </NavItem>
          <NavItem to="/channels" icon={<IconChannels />}>
            Channels
          </NavItem>
          <NavItem to="/flows" icon={<IconFlows />}>
            Flows
          </NavItem>
          <NavItem to="/entities" icon={<IconEntities />}>
            Entities
          </NavItem>
          <NavItem to="/owners" icon={<IconOwners />}>
            Owners
          </NavItem>
          <span className="nav__label">Analysis</span>
          <NavItem to="/impact" icon={<IconImpact />}>
            Impact
          </NavItem>
          <NavItem to="/findings" icon={<IconFindings />} count={<FindingsCount />}>
            Findings
          </NavItem>
          <NavItem to="/snapshots" icon={<IconSnapshots />}>
            Snapshots
          </NavItem>
        </nav>
        <div className="side__foot">
          <span>Read from contracts in git, never from the cluster.</span>
        </div>
      </aside>
      {navOpen && <button type="button" className="scrim" aria-label="Close menu" onClick={() => setNavOpen(false)} />}
      <div className="main">
        <header className="topbar">
          <button type="button" className="iconbtn topbar__menu" aria-expanded={navOpen} aria-label="Open menu" onClick={() => setNavOpen((o) => !o)}>
            <IconMenu />
          </button>
          <a
            className="topbar__brand"
            href={import.meta.env.BASE_URL}
            onClick={(e) => {
              e.preventDefault();
              navigate("/");
            }}
          >
            <img src={mark} alt="" width="22" height="24" />
            <span className="sr">IQVO Assets Control</span>
          </a>
          <button type="button" className="search-trigger" onClick={openSearch} aria-label="Search (press /)">
            <IconSearch />
            <span>Search systems, services, events, commands, queries…</span>
            <kbd>/</kbd>
          </button>
          <SnapshotSelect />
        </header>
        <main id="main" className={bleed ? "content content--bleed" : "content"} tabIndex={-1}>
          <Outlet />
        </main>
      </div>
      <SearchDialog open={searchOpen} onClose={() => setSearchOpen(false)} />
    </div>
  );
}
