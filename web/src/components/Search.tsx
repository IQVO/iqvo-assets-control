import { useEffect, useMemo, useRef, useState } from "react";
import { useLocation, useNavigate } from "react-router-dom";
import { api } from "../api/client";
import type { List, SearchItem } from "../api/types";
import { useSnapshotId } from "../api/hooks";
import { IconSearch } from "./Icons";
import { appPath, domainPath, eventPath, impactPath, withSnapshot } from "./ui";

const GROUPS: { type: SearchItem["type"]; label: string }[] = [
  { type: "application", label: "Applications" },
  { type: "event", label: "Event types" },
  { type: "domain", label: "Domains" },
  { type: "operation", label: "Operations" },
];

export function targetOf(item: SearchItem): string {
  switch (item.type) {
    case "application":
      return appPath(item.id);
    case "event":
      return eventPath(item.id);
    case "domain":
      return domainPath(item.id);
    default:
      return impactPath(`operation:${item.id}`);
  }
}

/** Global search (GET /v1/search). Opened with "/" or the top-bar button. */
export function SearchDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const [q, setQ] = useState("");
  const [items, setItems] = useState<SearchItem[]>([]);
  const [active, setActive] = useState(0);
  const [status, setStatus] = useState<"idle" | "loading" | "error">("idle");
  const input = useRef<HTMLInputElement>(null);
  const navigate = useNavigate();
  const snapshot = useSnapshotId();
  const restore = useRef<HTMLElement | null>(null);

  useEffect(() => {
    if (!open) return;
    restore.current = document.activeElement as HTMLElement | null;
    input.current?.focus();
    return () => restore.current?.focus?.();
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const term = q.trim();
    if (!term) {
      setItems([]);
      setStatus("idle");
      return;
    }
    const ctrl = new AbortController();
    setStatus("loading");
    const t = setTimeout(() => {
      api
        .get<List<SearchItem>>("/v1/search", { q: term, snapshot }, ctrl.signal)
        .then((r) => {
          setItems(r.items);
          setActive(0);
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
  }, [q, open, snapshot]);

  const ordered = useMemo(() => GROUPS.flatMap((g) => items.filter((i) => i.type === g.type)), [items]);
  if (!open) return null;

  const go = (item: SearchItem) => {
    onClose();
    setQ("");
    navigate(withSnapshot(targetOf(item), snapshot));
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
    } else if (e.key === "Enter" && ordered[active]) {
      e.preventDefault();
      go(ordered[active]);
    } else if (e.key === "Tab") {
      e.preventDefault(); // focus stays in the dialog
    }
  };

  return (
    <div className="dialog-backdrop" role="presentation" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div className="dialog" role="dialog" aria-modal="true" aria-label="Search the landscape">
        <div className="dialog__input">
          <IconSearch />
          <input
            ref={input}
            onKeyDown={onKey}
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="Applications, CloudEvents types, domains, operations…"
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
          {!q.trim() && <p className="dialog__empty">Type to search. Try an application id, an event name such as <code>StockAdjusted</code>, or an operationId.</p>}
          {GROUPS.map((g) => {
            const group = items.filter((i) => i.type === g.type);
            if (!group.length) return null;
            return (
              <div key={g.type} role="group" aria-label={g.label}>
                <div className="dialog__group">{g.label}</div>
                {group.map((it) => {
                  const me = ordered.indexOf(it);
                  return (
                    <div key={`${it.type}:${it.id}`} id={`sr-${me}`} role="option" tabIndex={-1} aria-selected={me === active} className="result" onMouseEnter={() => setActive(me)} onClick={() => go(it)} onKeyDown={(e) => e.key === "Enter" && go(it)}>
                      <span className="result__label">{it.label}</span>
                      <span className="result__id">{it.id}</span>
                    </div>
                  );
                })}
              </div>
            );
          })}
        </div>
        <div className="dialog__foot">
          <span>
            <kbd>↑</kbd> <kbd>↓</kbd> move
          </span>
          <span>
            <kbd>enter</kbd> open
          </span>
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
