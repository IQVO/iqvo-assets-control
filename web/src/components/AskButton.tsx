// The Ask button (ADR 0015): a sparkle icon on an element that opens the Ask panel about it. The panel's state is
// the URL (`?ask=<type>:<id>`), so the button only sets the parameter; the panel itself (and the A2A SDK) is a lazy
// chunk mounted by the Shell. No button when the deployment names no agent edge (`a2aBaseUrl` empty).
import { lazy, Suspense } from "react";
import { useSearchParams } from "react-router-dom";
import { config } from "../config";
import { isAskable, parseTarget, targetKey } from "../lib/ask";
import { IconSparkle } from "./Icons";
import "../styles/ask.css";

export function askEnabled(): boolean {
  try {
    return !!config().a2aBaseUrl;
  } catch {
    return false;
  }
}

/** Opens the Ask panel about an element (pushes `?ask=<type>:<id>` onto the current page). */
export function useAsk() {
  const [sp, setSp] = useSearchParams();
  return (r: { type: string; id: string }) => {
    const next = new URLSearchParams(sp);
    next.set("ask", `${r.type}:${r.id}`);
    setSp(next, { preventScrollReset: true, state: { askOpened: true } });
  };
}

export function AskButton({ r, label, className, onAsk }: { r: { type: string; id: string; name: string }; /** Show a text label next to the icon. */ label?: string; className?: string; onAsk?: () => void }) {
  const ask = useAsk();
  if (!askEnabled() || !isAskable(r.type)) return null;
  const open = (e: React.MouseEvent) => {
    e.preventDefault();
    e.stopPropagation();
    onAsk?.();
    ask(r);
  };
  return (
    <button
      type="button"
      className={`askbtn${label ? " askbtn--label" : ""}${className ? ` ${className}` : ""}`}
      aria-label={`Ask the architecture agent about ${r.name}`}
      title="Ask the agent"
      aria-haspopup="dialog"
      onClick={open}
    >
      <IconSparkle />
      {label && <span aria-hidden="true">{label}</span>}
    </button>
  );
}

const AskPanel = lazy(() => import("./AskPanel"));

/** Mounted once by the Shell: the Ask panel while the URL asks about an element (`?ask=<type>:<id>`). */
export function AskHost() {
  const [sp] = useSearchParams();
  const target = parseTarget(sp.get("ask"));
  if (!target || !askEnabled()) return null;
  return (
    <Suspense fallback={null}>
      <AskPanel key={targetKey(target)} target={target} />
    </Suspense>
  );
}
