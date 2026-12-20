import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { NavLink, Outlet, ScrollRestoration, useLocation, useNavigate, useSearchParams } from "react-router-dom";
import { useApi } from "../api/hooks";
import type { FindingList, SnapshotList } from "../api/types";
import { ageHours, dateTime, relativeTime, shortSha } from "../lib/format";
import mark from "../assets/img/iqvo-mark.svg";
import {
  IconAgents, IconChannels, IconChevron, IconCommands, IconDomains, IconEntities, IconEvents, IconFindings, IconFlows, IconGraph, IconEventStorming, IconImpact, IconJourneys, IconKeyboard, IconMenu, IconOverview,
  IconDecisions, IconOwners, IconQueries, IconSearch, IconServices, IconContainers, IconSnapshots, IconSystems,
} from "./Icons";
import { AskHost } from "./AskButton";
import { SearchDialog, useSlashShortcut } from "./Search";
import { withSnapshot } from "./ui";

export function useSnapshots() {
  return useApi<SnapshotList>("/v1/snapshots", {}, { snapshot: false });
}

/** Where `g` then a key goes (shown in the shortcuts dialog and the nav tooltips). */
export const GO_KEYS: { key: string; to: string; label: string }[] = [
  { key: "o", to: "/", label: "Overview" },
  { key: "a", to: "/graph", label: "Architecture graph" },
  { key: "d", to: "/domains", label: "Domains" },
  { key: "s", to: "/systems", label: "Systems" },
  { key: "v", to: "/services", label: "Services" },
  { key: "k", to: "/containers", label: "Containers" },
  { key: "e", to: "/events", label: "Events" },
  { key: "c", to: "/commands", label: "Commands" },
  { key: "q", to: "/queries", label: "Queries" },
  { key: "h", to: "/channels", label: "Channels" },
  { key: "f", to: "/flows", label: "Flows" },
  { key: "n", to: "/entities", label: "Entities" },
  { key: "w", to: "/owners", label: "Owners" },
  { key: "r", to: "/decisions", label: "Decisions" },
  { key: "j", to: "/journeys", label: "Journeys" },
  { key: "b", to: "/event-storming", label: "Event storming" },
  { key: "i", to: "/impact", label: "Impact" },
  { key: "x", to: "/findings", label: "Findings" },
  { key: "l", to: "/agents", label: "Agent console" },
  { key: "p", to: "/snapshots", label: "Snapshots" },
];
const goKey = (to: string) => GO_KEYS.find((g) => g.to === to)?.key;

function NavItem({ to, icon, children, count }: { to: string; icon: ReactNode; children: string; count?: ReactNode }) {
  const [sp] = useSearchParams();
  const k = goKey(to);
  return (
    <NavLink to={withSnapshot(to, sp.get("snapshot"))} end={to === "/"} data-tip={k ? `${children}  ·  g ${k}` : children}>
      {icon}
      <span className="nav__text">{children}</span>
      {count}
    </NavLink>
  );
}

function FindingsCount() {
  // the API filters one severity at a time: count errors and warnings here
  const f = useApi<FindingList>("/v1/findings");
  const n = (f.data?.items ?? []).filter((x) => x.severity !== "info").length;
  if (!n) return null;
  return (
    <span className="nav__count nav__count--attn" aria-label={`${n} findings need attention`}>
      {n}
    </span>
  );
}

/**
 * The snapshot being viewed. Short option labels ("latest", "2 hours ago ·
 * 04490ec4") and a select that sizes to its content, so the label is never
 * cut ("la" at 750 px was the bug); the full id is in the title.
 */
function SnapshotSelect() {
  const snaps = useSnapshots();
  const [sp, setSp] = useSearchParams();
  const current = sp.get("snapshot") ?? "";
  const completed = (snaps.data?.items ?? []).filter((s) => s.status === "completed");
  const latest = completed[0];
  const shown = completed.find((s) => s.id === current) ?? latest;
  const age = ageHours(shown?.completedAt);
  const old = !!current && current !== latest?.id;
  const dot = old ? "snapsel__dot--old" : age > 24 ? "snapsel__dot--stale" : "";
  const short = (id: string) => id.replace(/^.*-/, "");
  return (
    <div className="snapsel" title={shown ? `Snapshot ${shown.id} · ${dateTime(shown.completedAt)} · ecosystem@${shortSha(shown.sources.find((x) => x.kind === "ecosystem")?.commit)}` : undefined}>
      <span className={`snapsel__dot ${dot}`} aria-hidden="true" />
      <label htmlFor="snapshot-select">Snapshot</label>
      <select
        id="snapshot-select"
        className={`select select--sm mono${old ? " select--old" : ""}`}
        value={current}
        disabled={!completed.length}
        onChange={(e) => {
          const next = new URLSearchParams(sp);
          if (e.target.value) next.set("snapshot", e.target.value);
          else next.delete("snapshot");
          setSp(next);
        }}
      >
        <option value="">{latest ? "latest" : snaps.error ? "unavailable" : snaps.data ? "none yet" : "…"}</option>
        {completed.slice(1).map((s) => (
          <option key={s.id} value={s.id}>
            {relativeTime(s.completedAt)} · {short(s.id)}
          </option>
        ))}
        {current && !completed.some((s) => s.id === current) && <option value={current}>{short(current)}</option>}
      </select>
      {shown && <span className="snapsel__age">{old ? short(shown.id) : relativeTime(shown.completedAt)}</span>}
    </div>
  );
}

const SHORTCUTS: [string[], string][] = [
  [["/"], "Search the catalog"],
  [["?"], "Show these shortcuts"],
  [["["], "Collapse or expand the sidebar"],
  [["Esc"], "Close a dialog, the menu or a walk-through"],
  [["g", "…"], "Go to a section (see below)"],
];

function ShortcutsDialog({ onClose }: { onClose: () => void }) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const restore = document.activeElement as HTMLElement | null;
    ref.current?.focus();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        onClose();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("keydown", onKey);
      restore?.focus?.();
    };
  }, [onClose]);
  return (
    <div className="dialog-backdrop" role="presentation" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div ref={ref} className="dialog dialog--keys" role="dialog" aria-modal="true" aria-labelledby="keys-title" tabIndex={-1}>
        <div className="dialog__head">
          <h2 id="keys-title">Keyboard shortcuts</h2>
          <button type="button" className="btn btn--ghost btn--sm" onClick={onClose}>
            Close <kbd>esc</kbd>
          </button>
        </div>
        <div className="keys">
          <dl className="keys__list">
            {SHORTCUTS.map(([ks, what]) => (
              <div key={what} className="keys__row">
                <dt>
                  {ks.map((k) => (
                    <kbd key={k}>{k}</kbd>
                  ))}
                </dt>
                <dd>{what}</dd>
              </div>
            ))}
          </dl>
          <dl className="keys__list keys__list--go" aria-label="Go to">
            {GO_KEYS.map((g) => (
              <div key={g.key} className="keys__row">
                <dt>
                  <kbd>g</kbd> <kbd>{g.key}</kbd>
                </dt>
                <dd>{g.label}</dd>
              </div>
            ))}
          </dl>
        </div>
      </div>
    </div>
  );
}

const typing = (t: EventTarget | null) => {
  const el = t as HTMLElement | null;
  return !!el && (el.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(el.tagName));
};

/** `?` shortcuts, `[` sidebar, `g` + key navigation (ignored while typing or with a modifier). */
function useShortcuts({ onHelp, onToggleSide }: { onHelp: () => void; onToggleSide: () => void }) {
  const navigate = useNavigate();
  const [sp] = useSearchParams();
  const snapshot = sp.get("snapshot");
  useEffect(() => {
    let pending = 0;
    const onKey = (e: KeyboardEvent) => {
      if (e.metaKey || e.ctrlKey || e.altKey || typing(e.target) || document.querySelector('[aria-modal="true"]')) return;
      if (pending && Date.now() - pending < 1200) {
        pending = 0;
        const g = GO_KEYS.find((x) => x.key === e.key.toLowerCase());
        if (g) {
          e.preventDefault();
          navigate(withSnapshot(g.to, snapshot));
        }
        return;
      }
      if (e.key === "g") pending = Date.now();
      else if (e.key === "?") {
        e.preventDefault();
        onHelp();
      } else if (e.key === "[") {
        e.preventDefault();
        onToggleSide();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [navigate, snapshot, onHelp, onToggleSide]);
}

const SIDE_KEY = "iqvo-assets-control.sidebar";
function readSide(): boolean {
  try {
    return window.localStorage.getItem(SIDE_KEY) === "collapsed";
  } catch {
    return false;
  }
}

export function Shell() {
  const [navOpen, setNavOpen] = useState(false);
  const [searchOpen, setSearchOpen] = useState(false);
  const [keysOpen, setKeysOpen] = useState(false);
  const [collapsed, setCollapsed] = useState(readSide);
  const loc = useLocation();
  const navigate = useNavigate();
  const openSearch = useCallback(() => setSearchOpen(true), []);
  const openKeys = useCallback(() => setKeysOpen(true), []);
  const toggleSide = useCallback(() => {
    setCollapsed((c) => {
      try {
        window.localStorage.setItem(SIDE_KEY, c ? "expanded" : "collapsed");
      } catch {
        /* private mode: the choice lasts for the session */
      }
      return !c;
    });
  }, []);
  useSlashShortcut(openSearch);
  useShortcuts({ onHelp: openKeys, onToggleSide: toggleSide });
  useEffect(() => setNavOpen(false), [loc.pathname]);
  useEffect(() => {
    if (!navOpen) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setNavOpen(false);
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [navOpen]);
  const bleed = loc.pathname === "/graph";
  return (
    <div className="app" data-nav={navOpen ? "open" : "closed"} data-side={collapsed ? "collapsed" : "expanded"}>
      <ScrollRestoration />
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
          <NavItem to="/containers" icon={<IconContainers />}>
            Containers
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
          <NavItem to="/decisions" icon={<IconDecisions />}>
            Decisions
          </NavItem>
          <span className="nav__label">Analysis</span>
          <NavItem to="/journeys" icon={<IconJourneys />}>
            Journeys
          </NavItem>
          <NavItem to="/event-storming" icon={<IconEventStorming />}>
            Event storming
          </NavItem>
          <NavItem to="/impact" icon={<IconImpact />}>
            Impact
          </NavItem>
          <NavItem to="/findings" icon={<IconFindings />} count={<FindingsCount />}>
            Findings
          </NavItem>
          <NavItem to="/snapshots" icon={<IconSnapshots />}>
            Snapshots
          </NavItem>
          <span className="nav__label">Live</span>
          <NavItem to="/agents" icon={<IconAgents />}>
            Agent console
          </NavItem>
        </nav>
        <div className="side__foot">
          <span className="side__note">Read from contracts in git; only the Agent console talks to running agents.</span>
          <div className="side__tools">
            <button type="button" className="sidebtn" onClick={openKeys} data-tip="Keyboard shortcuts  ·  ?">
              <IconKeyboard />
              <span className="nav__text">Shortcuts</span>
              <kbd>?</kbd>
            </button>
            <button type="button" className="sidebtn sidebtn--collapse" onClick={toggleSide} aria-expanded={!collapsed} aria-label={collapsed ? "Expand the sidebar" : "Collapse the sidebar"} data-tip={collapsed ? "Expand the sidebar  ·  [" : "Collapse the sidebar  ·  ["}>
              <IconChevron />
              <span className="nav__text">{collapsed ? "Expand" : "Collapse"}</span>
              <kbd>[</kbd>
            </button>
          </div>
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
          <button type="button" className="iconbtn topbar__keys" onClick={openKeys} aria-label="Keyboard shortcuts (press ?)" title="Keyboard shortcuts (?)">
            <IconKeyboard />
          </button>
        </header>
        <main id="main" className={bleed ? "content content--bleed" : "content"} tabIndex={-1}>
          <div className="route" key={loc.pathname}>
            <Outlet />
          </div>
        </main>
      </div>
      <SearchDialog open={searchOpen} onClose={() => setSearchOpen(false)} />
      {keysOpen && <ShortcutsDialog onClose={() => setKeysOpen(false)} />}
      <AskHost />
    </div>
  );
}
