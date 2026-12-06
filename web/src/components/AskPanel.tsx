// The Ask panel (ADR 0015): a right-side drawer about ONE element (`?ask=<type>:<id>`, so it is linkable and survives
// a reload) that talks A2A from the browser to the registry's own agent (ADR 0014: `<a2aBaseUrl>/iqvo-assets-control`,
// no relay). It opens with the element's briefing (explain_element), offers question chips per element type plus the
// briefing's suggestions, and runs free text as a catalog search (search_catalog). Every answer is computed from the
// snapshot: no language model, and the panel never pretends to be one.
import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from "react";
import { useLocation, useNavigate, useSearchParams } from "react-router-dom";
import { connect, failureText, fetchCard, send, type Answer } from "../api/a2a";
import type { Briefing, SearchHit } from "../api/types";
import { config } from "../config";
import { agentUrl, SELF_AGENT, type ShownPart } from "../lib/agents";
import { briefQuestion, fillPick, problemSentence, questionsFor, searchQuestion, skillDataOf, withSnapshotArg, type AskTarget, type Question, type SkillData } from "../lib/ask";
import { typeLabel } from "../lib/format";
import { refPath } from "../lib/paths";
import { SkillDataView } from "./AskAnswers";
import { IconClose, IconSearch, IconSparkle } from "./Icons";
import { SearchBox } from "./Search";
import { RefLink, TypeBadge } from "./ui";

type Client = Awaited<ReturnType<typeof connect>>;
const clients = new Map<string, Promise<Client>>();

/** One client per agent URL for the page's life: the card is read once. */
function clientFor(url: string): Promise<Client> {
  let c = clients.get(url);
  if (!c) {
    c = fetchCard(url).then((r) => {
      if (!r.ok) throw new Error(r.detail);
      return connect(url, r.card);
    });
    c.catch(() => clients.delete(url));
    clients.set(url, c);
  }
  return c;
}

type Turn = { id: string; q: Question; pending: boolean; data?: SkillData; problem?: ShownPart & { kind: "data" }; text?: string; raw?: unknown; error?: string };

function read(answer: Answer): Pick<Turn, "data" | "problem" | "text" | "raw"> {
  const parts = answer.kind === "message" ? answer.parts : [...answer.status, ...answer.artifacts.flatMap((a) => a.parts)];
  const data = parts.find((p): p is ShownPart & { kind: "data" } => p.kind === "data");
  const text = parts.find((p): p is ShownPart & { kind: "text" } => p.kind === "text")?.text;
  return { data: data && !data.problem ? skillDataOf(data.value) : undefined, problem: data?.problem ? data : undefined, text, raw: data?.value };
}

const FOCUSABLE = 'a[href], button:not([disabled]), input:not([disabled]), select, textarea, summary, [tabindex]:not([tabindex="-1"])';

export default function AskPanel({ target }: { target: AskTarget }) {
  const base = config().a2aBaseUrl ?? "";
  const url = agentUrl(base, SELF_AGENT);
  const [sp, setSp] = useSearchParams();
  const loc = useLocation();
  const navigate = useNavigate();
  const snapshot = sp.get("snapshot");
  const [contextId] = useState(() => crypto.randomUUID());
  const [turns, setTurns] = useState<Turn[]>([]);
  const [picking, setPicking] = useState<Question>();
  const [text, setText] = useState("");
  const panel = useRef<HTMLElement>(null);
  const body = useRef<HTMLDivElement>(null);
  const alive = useRef(true);
  const started = useRef(false);
  const first = turns[0];
  const briefing = first?.data?.kind === "briefing" ? (first.data.value as Briefing) : undefined;
  const name = briefing?.subject.name ?? target.id;
  const settled = !!first && !first.pending;
  const questions = useMemo(() => (settled ? questionsFor(target, name, briefing) : []), [settled, target, name, briefing]);

  const close = useCallback(() => {
    if ((loc.state as { askOpened?: boolean } | null)?.askOpened) {
      navigate(-1);
      return;
    }
    const next = new URLSearchParams(sp);
    next.delete("ask");
    setSp(next, { replace: true, preventScrollReset: true });
  }, [loc.state, navigate, setSp, sp]);

  const ask = useCallback(
    async (q: Question) => {
      const id = crypto.randomUUID();
      setTurns((ts) => [...ts, { id, q, pending: true }]);
      const patch = (p: Partial<Turn>) => alive.current && setTurns((ts) => ts.map((t) => (t.id === id ? { ...t, ...p } : t)));
      try {
        const client = await clientFor(url);
        const answer = await send(client, { kind: "data", value: { skill: q.skill, arguments: withSnapshotArg(q.arguments, snapshot) } }, contextId);
        patch({ ...read(answer), pending: false });
      } catch (e) {
        patch({ error: failureText(e), pending: false });
      }
    },
    [url, snapshot, contextId],
  );

  // open: brief the element; keep the focus inside, restore it on close
  useEffect(() => {
    alive.current = true;
    const restore = document.activeElement as HTMLElement | null;
    panel.current?.focus();
    if (!started.current) {
      started.current = true;
      void ask(briefQuestion(target));
    }
    return () => {
      alive.current = false;
      restore?.focus?.();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once per element (the host keys the panel by target)
  }, []);

  // a new question scrolls its turn into view (not the opening briefing)
  const count = turns.length;
  useEffect(() => {
    if (count < 2) return;
    const still = window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;
    body.current?.querySelector(".aturn:last-of-type")?.scrollIntoView?.({ block: "start", behavior: still ? "auto" : "smooth" });
  }, [count]);

  // Esc closes (or first cancels an open picker); Tab cycles inside the panel (a modal dialog)
  const keys = useRef({ close, picking, setPicking });
  useEffect(() => {
    keys.current = { close, picking, setPicking };
  }, [close, picking]);
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const el = panel.current;
      if (!el) return;
      if (e.key === "Escape") {
        e.preventDefault();
        if (keys.current.picking && (e.target as HTMLElement | null)?.closest?.(".askpick")) keys.current.setPicking(undefined);
        else keys.current.close();
        return;
      }
      if (e.key !== "Tab") return;
      const els = [...el.querySelectorAll<HTMLElement>(FOCUSABLE)].filter((x) => x.getClientRects().length > 0);
      if (!els.length) return;
      const firstEl = els[0];
      const lastEl = els[els.length - 1];
      const active = document.activeElement;
      if (!el.contains(active)) {
        e.preventDefault();
        firstEl.focus();
      } else if (e.shiftKey && (active === firstEl || active === el)) {
        e.preventDefault();
        lastEl.focus();
      } else if (!e.shiftKey && active === lastEl) {
        e.preventDefault();
        firstEl.focus();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  const choose = (q: Question) => {
    if (q.pick) {
      setPicking(q);
      return;
    }
    setPicking(undefined);
    void ask(q);
  };
  const picked = (h: SearchHit) => {
    if (!picking) return;
    const q = fillPick(picking, { type: h.type, id: h.id }, h.label);
    setPicking(undefined);
    void ask(q);
  };
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!text.trim()) return;
    void ask(searchQuestion(text));
    setText("");
  };
  const busy = turns.some((t) => t.pending);
  const subject = briefing?.subject ?? { type: target.type as Briefing["subject"]["type"], id: target.id, name: target.id };

  return (
    <div className="askwrap" role="presentation" onMouseDown={(e) => e.target === e.currentTarget && close()}>
      <aside ref={panel} className="askpanel" role="dialog" aria-modal="true" aria-labelledby="ask-title" aria-describedby="ask-note" tabIndex={-1}>
        <header className="askpanel__head">
          <span className="askpanel__mark" aria-hidden="true">
            <IconSparkle />
          </span>
          <div className="askpanel__who">
            <span className="askpanel__eyebrow">Ask the architecture agent</span>
            <h2 id="ask-title" className="askpanel__title">
              <TypeBadge type={target.type} />
              {refPath(subject) ? <RefLink r={subject} /> : <span>{subject.name}</span>}
            </h2>
          </div>
          <button type="button" className="iconbtn askpanel__close" onClick={close} title="Close (Esc)">
            <IconClose label="Close the Ask panel" />
          </button>
        </header>
        <p id="ask-note" className="askpanel__note">
          Answers come from this registry's own A2A agent, computed from {briefing ? <span className="mono">snapshot {briefing.snapshot}</span> : "the selected snapshot"}: grounded in the catalog, no language model.
        </p>
        <div className="askpanel__body" ref={body}>
          <ol className="aturns" aria-live="polite" aria-busy={busy}>
            {turns.map((t, i) => (
              <li key={t.id} className="aturn">
                {i > 0 && (
                  <p className="aturn__q">
                    <span>{t.q.label}</span>
                    <span className="aturn__skill mono">{t.q.skill}</span>
                  </p>
                )}
                <TurnAnswer t={t} />
              </li>
            ))}
          </ol>
          {settled && (
            <section className="asknext" aria-labelledby="asknext-title">
              <h3 id="asknext-title" className="asknext__title">
                Ask next about {name}
              </h3>
              <div className="askchips" role="group" aria-label="Questions">
                {questions.map((q) => (
                  <button key={q.key} type="button" className="askchip" aria-pressed={picking?.key === q.key} disabled={busy && !q.pick} onClick={() => choose(q)}>
                    {q.label}
                  </button>
                ))}
              </div>
              {picking?.pick && (
                <div className="askpick">
                  <span className="askpick__label">{picking.pick.label}</span>
                  <SearchBox autoFocus onPick={picked} label={picking.pick.label} placeholder={`Search a ${picking.pick.types.map((t) => typeLabel(t).toLowerCase()).slice(0, 3).join(", ")}…`} types={picking.pick.types} limit={12} />
                  <button type="button" className="btn btn--ghost btn--sm" onClick={() => setPicking(undefined)}>
                    Cancel
                  </button>
                </div>
              )}
            </section>
          )}
        </div>
        <form className="askfree" onSubmit={submit} role="search">
          <IconSearch />
          <input className="input" value={text} onChange={(e) => setText(e.target.value)} placeholder="Search the architecture…" aria-label="Search the architecture (a catalog search, not a chat)" autoComplete="off" spellCheck={false} />
          <button type="submit" className="btn btn--solid btn--sm" disabled={!text.trim()}>
            Search
          </button>
        </form>
      </aside>
    </div>
  );
}

function TurnAnswer({ t }: { t: Turn }) {
  if (t.pending) {
    return (
      <div className="aturn__a aturn__a--pending" role="status">
        <span className="sr">Asking the agent…</span>
        <div className="sk sk--w80" />
        <div className="sk sk--w60" />
        <div className="sk sk--w40" />
      </div>
    );
  }
  return (
    <div className="aturn__a">
      {t.error && (
        <p className="aproblem" role="alert">
          The agent did not answer: {t.error}
        </p>
      )}
      {t.problem?.problem && (
        <p className="aproblem" role="note">
          <strong>{t.problem.problem.title}.</strong> {problemSentence(t.problem.problem)}
        </p>
      )}
      {t.data ? <SkillDataView d={t.data} /> : !t.problem && !t.error && t.text ? <p className="brief__summary">{t.text}</p> : null}
      {t.raw !== undefined && (
        <details className="aturn__raw">
          <summary>Show data</summary>
          <pre>{JSON.stringify(t.raw, null, 2)}</pre>
        </details>
      )}
    </div>
  );
}
