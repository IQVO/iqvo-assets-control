import { useEffect, useId, useMemo, useRef, useState } from "react";
import { useLocation, useNavigate } from "react-router-dom";
import { api } from "../api/client";
import { useSnapshotId } from "../api/hooks";
import type { SearchHit, SearchList } from "../api/types";
import { typeLabel } from "../lib/format";
import { refPath } from "../lib/paths";
import { AskButton, askEnabled, useAsk } from "./AskButton";
import { IconSearch } from "./Icons";
import { withSnapshot } from "./ui";

const ORDER = ["journey", "domain", "subdomain", "system", "service", "event", "command", "query", "channel", "flow", "user", "team"];

/** GET /v1/search, debounced; optionally restricted to some resource types. */
export function useSearch(q: string, enabled = true, types?: string[]) {
  const [items, setItems] = useState<SearchHit[]>([]);
  const [status, setStatus] = useState<"idle" | "loading" | "error">("idle");
  const snapshot = useSnapshotId();
  const typeKey = types?.join(",") ?? "";
  useEffect(() => {
    const term = q.trim();
    if (!enabled || !term) {
      setItems([]);
      setStatus("idle");
      return;
    }
    const ctrl = new AbortController();
    setStatus("loading");
    const t = setTimeout(() => {
      api
        .get<SearchList>("/v1/search", { q: term, snapshot }, ctrl.signal)
        .then((r) => {
          const only = typeKey ? typeKey.split(",") : undefined;
          setItems(only ? r.items.filter((h) => only.includes(h.type)) : r.items);
          setStatus("idle");
        })
        .catch((e: Error) => {
          if (e.name !== "AbortError") setStatus("error");
        });
    }, 120);
    return () => {
      clearTimeout(t);
      ctrl.abort();
    };
  }, [q, enabled, snapshot, typeKey]);
  return { items, status };
}

/** A search combobox (input + listbox) that hands the picked hit back. */
export function SearchBox({ onPick, placeholder, label, types, dark, autoFocus, limit = 30 }: { onPick: (h: SearchHit) => void; placeholder: string; label: string; types?: string[]; dark?: boolean; autoFocus?: boolean; limit?: number }) {
  const [q, setQ] = useState("");
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(0);
  const { items, status } = useSearch(q, true, types);
  const shown = items.slice(0, limit);
  const id = useId();
  const pick = (h: SearchHit) => {
    setQ("");
    setOpen(false);
    onPick(h);
  };
  return (
    <div className={`sbox${dark ? " sbox--dark" : ""}`}>
      <IconSearch />
      <input
        className="input"
        value={q}
        placeholder={placeholder}
        aria-label={label}
        role="combobox"
        aria-expanded={open && shown.length > 0}
        aria-controls={`${id}-list`}
        aria-autocomplete="list"
        aria-activedescendant={open && shown[active] ? `${id}-${active}` : undefined}
        autoComplete="off"
        spellCheck={false}
        // oxlint-disable-next-line jsx-a11y/no-autofocus -- opened on purpose by the user
        autoFocus={autoFocus}
        onChange={(e) => {
          setQ(e.target.value);
          setOpen(true);
          setActive(0);
        }}
        onFocus={() => setOpen(true)}
        onBlur={() => setTimeout(() => setOpen(false), 150)}
        onKeyDown={(e) => {
          if (e.key === "ArrowDown") {
            e.preventDefault();
            setActive((a) => Math.min(a + 1, shown.length - 1));
          } else if (e.key === "ArrowUp") {
            e.preventDefault();
            setActive((a) => Math.max(a - 1, 0));
          } else if (e.key === "Enter" && shown[active]) {
            e.preventDefault();
            pick(shown[active]);
          } else if (e.key === "Escape") setOpen(false);
        }}
      />
      {open && q.trim() && (
        <div className="sbox__list" id={`${id}-list`} role="listbox" aria-label={`${label} results`}>
          {status === "idle" && !shown.length && <p className="sbox__empty">Nothing matches “{q.trim()}”.</p>}
          {status === "error" && <p className="sbox__empty">Search failed.</p>}
          {shown.map((h, i) => (
            <div key={`${h.type}:${h.id}`} id={`${id}-${i}`} role="option" tabIndex={-1} aria-selected={i === active} className="result" onMouseDown={(e) => e.preventDefault()} onClick={() => pick(h)} onKeyDown={(e) => e.key === "Enter" && pick(h)} onMouseEnter={() => setActive(i)}>
              <span className={`dot dot--${h.type}`} aria-hidden="true" />
              <span className="result__label">{h.label}</span>
              <span className="result__type">{typeLabel(h.type)}</span>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

/** Global search (GET /v1/search). Opened with "/" or the top-bar button. */
export function SearchDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const [q, setQ] = useState("");
  const [active, setActive] = useState(0);
  const { items, status } = useSearch(q, open);
  const input = useRef<HTMLInputElement>(null);
  const navigate = useNavigate();
  const snapshot = useSnapshotId();
  const restore = useRef<HTMLElement | null>(null);
  const ask = useAsk();

  useEffect(() => {
    if (!open) return;
    restore.current = document.activeElement as HTMLElement | null;
    input.current?.focus();
    return () => restore.current?.focus?.();
  }, [open]);

  const groups = useMemo(() => {
    const out: { type: string; hits: SearchHit[] }[] = [];
    for (const t of ORDER) {
      const hits = items.filter((i) => i.type === t).slice(0, 8);
      if (hits.length) out.push({ type: t, hits });
    }
    return out;
  }, [items]);
  const ordered = useMemo(() => groups.flatMap((g) => g.hits), [groups]);
  useEffect(() => setActive(0), [items]);
  if (!open) return null;

  const go = (h: SearchHit) => {
    const to = refPath(h);
    if (!to) return;
    onClose();
    setQ("");
    navigate(withSnapshot(to, snapshot));
  };
  const onKey = (e: React.KeyboardEvent) => {
    if (e.key === "Escape") {
      e.preventDefault();
      onClose();
    } else if (e.key === "ArrowDown") {
      e.preventDefault();
      setActive((a) => Math.min(a + 1, ordered.length - 1));
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setActive((a) => Math.max(a - 1, 0));
    } else if (e.key === "Enter" && (e.metaKey || e.ctrlKey) && ordered[active] && askEnabled()) {
      e.preventDefault();
      const h = ordered[active];
      onClose();
      setQ("");
      ask(h);
    } else if (e.key === "Enter" && ordered[active]) {
      e.preventDefault();
      go(ordered[active]);
    } else if (e.key === "Tab") {
      e.preventDefault(); // focus stays in the dialog
    }
  };

  return (
    <div className="dialog-backdrop" role="presentation" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div className="dialog" role="dialog" aria-modal="true" aria-label="Search the catalog">
        <div className="dialog__input">
          <IconSearch />
          <input
            ref={input}
            onKeyDown={onKey}
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="Domains, systems, services, events, commands, queries, channels, flows…"
            aria-label="Search"
            role="combobox"
            aria-expanded={ordered.length > 0}
            aria-controls="search-results"
            aria-activedescendant={ordered[active] ? `sr-${active}` : undefined}
            autoComplete="off"
            spellCheck={false}
          />
          <kbd>esc</kbd>
        </div>
        <div className="dialog__results" id="search-results" role="listbox" aria-label="Results">
          {status === "error" && <p className="dialog__empty">Search failed. Try again.</p>}
          {q.trim() && status === "idle" && ordered.length === 0 && <p className="dialog__empty">Nothing matches “{q.trim()}”.</p>}
          {!q.trim() && (
            <p className="dialog__empty">
              Type to search. Try a system such as <code>inventory-storage</code>, an event such as <code>StockReserved</code>, or an operationId.
            </p>
          )}
          {groups.map((g) => (
            <div key={g.type} role="group" aria-label={typeLabel(g.type, true)}>
              <div className="dialog__group">{typeLabel(g.type, true)}</div>
              {g.hits.map((it) => {
                const me = ordered.indexOf(it);
                return (
                  <div key={`${it.type}:${it.id}`} id={`sr-${me}`} role="option" tabIndex={-1} aria-selected={me === active} className="result" onMouseEnter={() => setActive(me)} onClick={() => go(it)} onKeyDown={(e) => e.key === "Enter" && go(it)}>
                    <span className={`dot dot--${it.type}`} aria-hidden="true" />
                    <span className="result__label">{it.label}</span>
                    <span className="result__id">{it.id}</span>
                    <AskButton r={{ type: it.type, id: it.id, name: it.label }} className="askbtn--row" onAsk={() => { onClose(); setQ(""); }} />
                  </div>
                );
              })}
            </div>
          ))}
        </div>
        <div className="dialog__foot">
          <span>
            <kbd>↑</kbd> <kbd>↓</kbd> move
          </span>
          <span>
            <kbd>enter</kbd> open
          </span>
          {askEnabled() && (
            <span>
              <kbd>ctrl</kbd> <kbd>enter</kbd> ask the agent
            </span>
          )}
          <span>
            <kbd>/</kbd> search from anywhere
          </span>
        </div>
      </div>
    </div>
  );
}

/** "/" opens search unless the user is typing somewhere. */
export function useSlashShortcut(open: () => void) {
  const loc = useLocation();
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "/" || e.metaKey || e.ctrlKey || e.altKey) return;
      const t = e.target as HTMLElement | null;
      if (t && (t.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(t.tagName))) return;
      e.preventDefault();
      open();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, loc.pathname]);
}
