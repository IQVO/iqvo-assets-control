// The Agent console (ADR 0014): the fleet's A2A agents, talked to from the browser with the official A2A JS SDK
// through the deployment's agent edge. The index lists every agent the snapshot knows (plus this registry's own)
// with whether it answers here; an agent's page is a conversation with it. The one live page of the registry.
import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from "react";
import { useParams } from "react-router-dom";
import { connect, failureText, fetchCard, getTask, send, type Answer, type Reach } from "../api/a2a";
import { useApi } from "../api/hooks";
import { useSpecJSON, useSpecList } from "../api/specs";
import type { AgentSurfaceList, AuthorityLevel } from "../api/types";
import { SkillDataView } from "../components/AskAnswers";
import { Async, DomainChip, Empty, Loading, PageHeader, RefLink, SLink } from "../components/ui";
import { config } from "../config";
import {
  AUTHORITY_TITLE, SELF_AGENT, advertisedUrl, agentUrl, authorityOfDraft, cardDrift, draftFor, groupAgents, isTerminal, mergeSkills, needsConfirmation,
  parseDraft, selfEntry, skillsOfCard, stateLabel, type AgentEntry, type CardJson, type Draft, type ShownPart, type SkillView,
} from "../lib/agents";
import { skillDataOf } from "../lib/ask";
import "../styles/agents.css";

const EYEBROW = "Agents";

export function AuthorityTag({ level }: { level: AuthorityLevel }) {
  return (
    <span className={`auth auth--${level}`} title={AUTHORITY_TITLE[level]}>
      {level === "unknown" ? "undeclared" : level}
    </span>
  );
}

function NotConfigured() {
  return (
    <Empty title="The Agent console is off in this deployment">
      Its runtime configuration names no <code>a2aBaseUrl</code>, the address of the agent edge (<code>/api/a2a</code> on Docker Compose, the Agent Router on the cluster).
    </Empty>
  );
}

/** Reads every agent's live card through the edge, a few at a time. */
function useReach(urls: string[]): Map<string, Reach | "pending"> {
  const [state, setState] = useState(() => new Map<string, Reach | "pending">());
  const key = urls.join("|");
  useEffect(() => {
    const ctrl = new AbortController();
    const queue = [...urls];
    setState(new Map(urls.map((u) => [u, "pending" as const])));
    const worker = async () => {
      for (let u = queue.shift(); u; u = queue.shift()) {
        const url = u;
        try {
          const r = await fetchCard(url, ctrl.signal);
          setState((m) => new Map(m).set(url, r));
        } catch {
          return; // aborted
        }
      }
    };
    void Promise.all(Array.from({ length: 6 }, worker));
    return () => ctrl.abort();
    // eslint-disable-next-line react-hooks/exhaustive-deps -- key captures urls
  }, [key]);
  return state;
}

function ReachTag({ r }: { r: Reach | "pending" | undefined }) {
  if (!r || r === "pending") return <span className="reach reach--pending">checking…</span>;
  if (r.ok) return <span className="reach reach--ok" title="The agent answered with its Agent Card">answers{r.card.version ? ` · ${r.card.version}` : ""}</span>;
  if (r.reason === "not-routed") return <span className="reach reach--off" title={r.detail}>not in this deployment</span>;
  return <span className="reach reach--down" title={r.detail}>unreachable</span>;
}

function levelCounts(skills: SkillView[]) {
  const m = new Map<AuthorityLevel, number>();
  for (const s of skills) m.set(s.authority, (m.get(s.authority) ?? 0) + 1);
  return (["L1", "L2", "L3", "L4", "unknown"] as AuthorityLevel[]).filter((l) => m.has(l)).map((l) => [l, m.get(l)!] as const);
}

export function AgentsIndex() {
  const base = config().a2aBaseUrl;
  const list = useApi<AgentSurfaceList>("/v1/agent-surfaces", { kind: "a2a-skill" });
  const [q, setQ] = useState("");
  const [only, setOnly] = useState(false);
  const agents = useMemo(() => [selfEntry(), ...groupAgents(list.data?.items ?? [])], [list.data]);
  const urls = useMemo(() => (base && list.data ? agents.map((a) => agentUrl(base, a.id)) : []), [agents, base, list.data]);
  const reach = useReach(urls);
  const reachOf = (a: AgentEntry) => (base ? reach.get(agentUrl(base, a.id)) : undefined);
  const term = q.trim().toLowerCase();
  const shown = agents.filter((a) => {
    const r = reachOf(a);
    if (only && !(r && r !== "pending" && r.ok)) return false;
    return !term || a.name.toLowerCase().includes(term) || a.id.includes(term) || a.skills.some((s) => s.id.includes(term) || s.description.toLowerCase().includes(term));
  });
  const answering = urls.filter((u) => {
    const r = reach.get(u);
    return r && r !== "pending" && r.ok;
  }).length;
  return (
    <>
      <PageHeader
        eyebrow={EYEBROW}
        title="Agent console"
        sub="Ask the fleet's A2A agents directly: your browser sends A2A messages to the running agents through this deployment's agent edge. Unlike the rest of the registry, this page talks to live systems."
      />
      {!base ? (
        <NotConfigured />
      ) : (
        <Async state={list} skeleton="cards">
          {() => (
            <>
              <div className="filters">
                <label className="field field--grow">
                  <span>Filter</span>
                  <input className="input" value={q} placeholder="Agent, skill or what it does" onChange={(e) => setQ(e.target.value)} />
                </label>
                <label className="check">
                  <input type="checkbox" checked={only} onChange={(e) => setOnly(e.target.checked)} />
                  <span>Answering here only</span>
                </label>
                <span className="filters__meta">
                  {shown.length} of {agents.length} agents · {answering} answering here
                </span>
              </div>
              {shown.length ? (
                <ul className="agrid">
                  {shown.map((a) => (
                    <li key={a.id} className="card acard">
                      <div className="acard__head">
                        <SLink className="acard__name" to={`/agents/${encodeURIComponent(a.id)}`}>
                          {a.name}
                        </SLink>
                        <ReachTag r={reachOf(a)} />
                      </div>
                      <div className="acard__meta">
                        {a.self ? <span className="chip">this registry</span> : a.domain && <DomainChip r={a.domain} />}
                        {a.release && !a.self && <span className="muted">release {a.release}</span>}
                      </div>
                      <ul className="acard__skills">
                        {(a.self ? skillsOfCard(liveCard(reachOf(a))) : a.skills).slice(0, 5).map((s) => (
                          <li key={s.id}>
                            <span className="mono">{s.id}</span>
                            <AuthorityTag level={s.authority} />
                          </li>
                        ))}
                      </ul>
                      <div className="acard__foot">
                        <span className="chips chips--tight">
                          {levelCounts(a.self ? skillsOfCard(liveCard(reachOf(a))) : a.skills).map(([l, n]) => (
                            <span key={l} className={`auth auth--${l}`} title={AUTHORITY_TITLE[l]}>
                              {n} × {l === "unknown" ? "undeclared" : l}
                            </span>
                          ))}
                        </span>
                        <SLink to={`/agents/${encodeURIComponent(a.id)}`}>Open console →</SLink>
                      </div>
                    </li>
                  ))}
                </ul>
              ) : (
                <Empty title="No agent matches">Clear the filter to see every agent.</Empty>
              )}
            </>
          )}
        </Async>
      )}
    </>
  );
}

const liveCard = (r: Reach | "pending" | undefined): CardJson | undefined => (r && r !== "pending" && r.ok ? r.card : undefined);

/** The released card from the snapshot's specification documents (ADR 0008), when the bundle has one. */
function useReleasedCard(system: string, enabled: boolean): CardJson | undefined {
  const list = useSpecList(enabled ? system : "");
  const ref = list.data?.items.find((d) => d.kind === "a2a-agent-card");
  const doc = useSpecJSON(ref);
  return doc.data as CardJson | undefined;
}

type Turn = { id: string; draft: Draft; skill?: string; level: AuthorityLevel; at: Date; answer?: Answer; error?: string; pending: boolean };

function PartView({ p }: { p: ShownPart }) {
  if (p.kind === "text") return <p className="turn__text">{p.text}</p>;
  if (p.kind === "file") return <p className="turn__text">File {p.url ? <a href={p.url}>{p.name}</a> : p.name}{p.mediaType ? ` (${p.mediaType})` : ""}</p>;
  // the registry agent's answers (ADR 0015) read like the Ask panel's; the JSON stays one click away
  const rich = p.problem ? undefined : skillDataOf(p.value);
  return (
    <>
      {rich && (
        <div className="turn__rich">
          <SkillDataView d={rich} />
        </div>
      )}
      {p.problem && (
        <div className="turn__problem" role="note">
          <strong>{p.problem.title}</strong>
          {p.problem.status ? <span className="mono"> {p.problem.status}</span> : null}
          {p.problem.detail && <p>{p.problem.detail}</p>}
        </div>
      )}
      <details className="turn__data" open={!p.problem && !rich}>
        <summary>Data part (JSON)</summary>
        <pre className="jsonblock">{JSON.stringify(p.value, null, 2)}</pre>
      </details>
    </>
  );
}

function AnswerView({ a }: { a: Answer }) {
  if (a.kind === "message") return <>{a.parts.map((p, i) => <PartView key={i} p={p} />)}</>;
  return (
    <>
      <p className="turn__task">
        Task <span className="mono">{a.id}</span> <span className={`tstate tstate--${isTerminal(a.state) ? "done" : "live"}`}>{stateLabel(a.state)}</span>
      </p>
      {a.status.map((p, i) => <PartView key={`s${i}`} p={p} />)}
      {a.artifacts.map((art, i) => (
        <div key={`a${i}`} className="turn__artifact">
          <span className="turn__label">Artifact {art.name}</span>
          {art.parts.map((p, j) => <PartView key={j} p={p} />)}
        </div>
      ))}
    </>
  );
}

export function AgentConsole() {
  const { id = "" } = useParams();
  const base = config().a2aBaseUrl;
  const isSelf = id === SELF_AGENT;
  const list = useApi<AgentSurfaceList>("/v1/agent-surfaces", { kind: "a2a-skill" });
  const entry = useMemo(() => (isSelf ? undefined : groupAgents(list.data?.items ?? []).find((a) => a.id === id)), [list.data, id, isSelf]);
  const released = useReleasedCard(id, !isSelf);
  const url = base ? agentUrl(base, id) : "";
  const [reach, setReach] = useState<Reach | "pending">("pending");
  useEffect(() => {
    if (!url) return;
    const ctrl = new AbortController();
    setReach("pending");
    fetchCard(url, ctrl.signal).then(setReach, () => undefined);
    return () => ctrl.abort();
  }, [url]);
  const live = liveCard(reach);
  const skills = useMemo(() => mergeSkills(isSelf ? [] : (entry?.skills ?? []).map((s) => ({ ...s, examples: released?.skills?.find((r) => r.id === s.id)?.examples ?? [] })), skillsOfCard(live)), [entry, released, live, isSelf]);
  const drift = live && entry ? cardDrift(entry.skills.map((s) => s.id), live) : [];

  if (!base) {
    return (
      <>
        <PageHeader eyebrow={EYEBROW} title={id} />
        <NotConfigured />
      </>
    );
  }
  if (!isSelf && list.data && !entry) {
    return (
      <>
        <PageHeader eyebrow={EYEBROW} title={id} />
        <Empty title="No A2A agent with this id" action={<SLink to="/agents">All agents</SLink>}>
          The snapshot lists no A2A skill for system {id}.
        </Empty>
      </>
    );
  }
  const name = isSelf ? "IQVO Assets Control" : (entry?.name ?? id);
  return (
    <>
      <PageHeader
        eyebrow={
          <>
            <SLink to="/agents">{EYEBROW}</SLink> · live
          </>
        }
        title={name}
        sub={live?.description ?? (isSelf ? "This registry's own read-only agent (ADR 0010)." : undefined)}
        actions={<ReachTag r={reach} />}
      />
      {!isSelf && list.loading && !list.data ? (
        <Loading kind="page" />
      ) : (
        <div className="grid grid--main aconsole">
          <Conversation key={url} agent={url} system={id} name={name} card={live} reach={reach} skills={skills} />
          <aside className="aside">
            <section className="card">
              <div className="card__head">
                <h2>Agent</h2>
              </div>
              <dl className="kv">
                <dt>System</dt>
                <dd>{isSelf ? "iqvo-assets-control" : <RefLink r={{ type: "system", id, name }} />}</dd>
                {entry?.domain && (
                  <>
                    <dt>Domain</dt>
                    <dd>
                      <DomainChip r={entry.domain} />
                    </dd>
                  </>
                )}
                {entry?.release && (
                  <>
                    <dt>Release</dt>
                    <dd>{entry.release}</dd>
                  </>
                )}
                <dt>Live card</dt>
                <dd className="mono">{live ? (live.version ?? "no version") : reach === "pending" ? "checking…" : "—"}</dd>
                <dt>Reached at</dt>
                <dd className="mono">{url}</dd>
                <dt>Advertised</dt>
                <dd className="mono">{advertisedUrl(live) ?? entry?.advertised ?? "—"}</dd>
              </dl>
              {drift.length > 0 && (
                <ul className="adrift">
                  {drift.map((d) => (
                    <li key={d}>{d}</li>
                  ))}
                </ul>
              )}
              {!isSelf && (
                <p className="card__note">
                  <SLink to={`/systems/${encodeURIComponent(id)}/agents`}>Released Agent Card</SLink>
                </p>
              )}
            </section>
            {reach !== "pending" && !reach.ok && (
              <section className="card card--warn" role="note">
                <h2>{reach.reason === "not-routed" ? "Not in this deployment" : "Not reachable"}</h2>
                <p>{reach.detail}</p>
              </section>
            )}
          </aside>
        </div>
      )}
    </>
  );
}

function Conversation({ agent, system, name, card, reach, skills }: { agent: string; system: string; name: string; card?: CardJson; reach: Reach | "pending"; skills: SkillView[] }) {
  const [contextId, setContextId] = useState(() => crypto.randomUUID());
  const [turns, setTurns] = useState<Turn[]>([]);
  const [text, setText] = useState("");
  const [skill, setSkill] = useState("");
  const [confirm, setConfirm] = useState<{ draft: Draft; level: AuthorityLevel; skill?: string }>();
  const clientRef = useRef<Promise<Awaited<ReturnType<typeof connect>>> | undefined>(undefined);
  const alive = useRef(true);
  const confirmBtn = useRef<HTMLButtonElement>(null);
  // the confirmation takes the focus, so Enter/Escape-free keyboard users land on the decision
  useEffect(() => {
    if (confirm) confirmBtn.current?.focus();
  }, [confirm]);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);
  useEffect(() => {
    clientRef.current = card ? connect(agent, card) : undefined;
  }, [agent, card]);
  // Pre-fill the composer with the first skill's example once the skills are known.
  useEffect(() => {
    if (!skill && skills.length) {
      setSkill(skills[0].id);
      setText(draftFor(skills[0]));
    }
  }, [skills, skill]);

  const patch = useCallback((id: string, p: Partial<Turn>) => setTurns((ts) => ts.map((t) => (t.id === id ? { ...t, ...p } : t))), []);

  const run = async (draft: Draft, level: AuthorityLevel, skillId?: string) => {
    const turn: Turn = { id: crypto.randomUUID(), draft, skill: skillId, level, at: new Date(), pending: true };
    setTurns((ts) => [...ts, turn]);
    try {
      const client = await clientRef.current;
      if (!client) throw new Error("The agent's card could not be read, so there is no client.");
      let answer = await send(client, draft, contextId);
      if (!alive.current) return;
      patch(turn.id, { answer, pending: answer.kind === "task" && !isTerminal(answer.state) });
      for (let i = 0; answer.kind === "task" && !isTerminal(answer.state) && i < 40; i++) {
        await new Promise((r) => setTimeout(r, 1500));
        if (!alive.current) return;
        answer = await getTask(client, answer.id);
        patch(turn.id, { answer, pending: answer.kind === "task" && !isTerminal(answer.state) });
      }
    } catch (e) {
      if (alive.current) patch(turn.id, { error: failureText(e), pending: false });
    }
  };

  const submit = (e?: FormEvent) => {
    e?.preventDefault();
    if (!text.trim()) return;
    const draft = parseDraft(text);
    const { level, skill: s } = authorityOfDraft(draft, skills);
    if (needsConfirmation(level)) setConfirm({ draft, level, skill: s });
    else void run(draft, level, s);
  };

  const pick = (id: string) => {
    setSkill(id);
    const s = skills.find((x) => x.id === id);
    if (s) setText(draftFor(s));
  };
  const draft = parseDraft(text);
  const gate = authorityOfDraft(draft, skills);
  const ready = reach !== "pending" && reach.ok;
  const busy = turns.some((t) => t.pending);

  return (
    <div className="convo">
      <section className="card convo__skills" aria-label="Skills">
        <div className="card__head">
          <h2>Skills</h2>
          <span className="card__note">{skills.length ? "Pick one to load its example" : "The agent's card lists no skill"}</span>
        </div>
        <ul className="skills">
          {skills.map((s) => (
            <li key={s.id}>
              <button type="button" className="skill" aria-pressed={skill === s.id} onClick={() => pick(s.id)}>
                <span className="skill__head">
                  <span className="mono skill__id">{s.id}</span>
                  <AuthorityTag level={s.authority} />
                </span>
                {s.description && <span className="skill__desc">{s.description}</span>}
              </button>
            </li>
          ))}
        </ul>
      </section>

      <section className="card convo__thread" aria-label="Conversation">
        <div className="card__head">
          <h2>Conversation</h2>
          <span className="chips">
            <span className="card__note mono" title="The A2A contextId every message of this conversation carries">
              context {contextId.slice(0, 8)}
            </span>
            <button
              type="button"
              className="btn btn--ghost btn--sm"
              disabled={!turns.length || busy}
              onClick={() => {
                setTurns([]);
                setContextId(crypto.randomUUID());
              }}
            >
              New conversation
            </button>
          </span>
        </div>
        {turns.length === 0 ? (
          <p className="muted convo__empty">Nothing asked yet. Messages go to {name} at {agent}.</p>
        ) : (
          <ol className="turns" aria-live="polite">
            {turns.map((t) => (
              <li key={t.id} className="turn">
                <div className="turn__you">
                  <span className="turn__label">
                    You{t.skill ? <> · <span className="mono">{t.skill}</span></> : null} <AuthorityTag level={t.level} />
                    <span className="muted"> {t.at.toLocaleTimeString("en")}</span>
                  </span>
                  {t.draft.kind === "data" ? <pre className="jsonblock jsonblock--you">{JSON.stringify(t.draft.value, null, 2)}</pre> : <p className="turn__text">{t.draft.value}</p>}
                </div>
                <div className={`turn__agent${t.error ? " turn__agent--err" : ""}`}>
                  <span className="turn__label">{name}</span>
                  {t.answer && <AnswerView a={t.answer} />}
                  {t.error && (
                    <p className="turn__text" role="alert">
                      The call failed: {t.error}
                    </p>
                  )}
                  {t.pending && <p className="muted">{t.answer ? "Working…" : "Waiting for the agent…"}</p>}
                </div>
              </li>
            ))}
          </ol>
        )}

        {confirm ? (
          <div className="confirm" role="alertdialog" aria-labelledby="confirm-title" aria-describedby="confirm-body">
            <h3 id="confirm-title">
              Confirm a {confirm.level === "unknown" ? "call with no declared authority" : `${confirm.level} call`}
            </h3>
            <p id="confirm-body">
              {confirm.skill ? (
                <>
                  <span className="mono">{confirm.skill}</span> on <strong>{system}</strong>
                </>
              ) : (
                <>
                  A message with no known skill to <strong>{system}</strong>, whose most powerful skill is <AuthorityTag level={confirm.level} />
                </>
              )}
              : {AUTHORITY_TITLE[confirm.level]}. The fleet has no authentication; this confirmation is the human approval.
            </p>
            <span className="chips">
              <button
                type="button"
                className="btn btn--solid"
                ref={confirmBtn}
                onClick={() => {
                  const c = confirm;
                  setConfirm(undefined);
                  void run(c.draft, c.level, c.skill);
                }}
              >
                Confirm and send
              </button>
              <button type="button" className="btn btn--ghost" onClick={() => setConfirm(undefined)}>
                Cancel
              </button>
            </span>
          </div>
        ) : (
          <form className="composer" onSubmit={submit}>
            <label className="field">
              <span>Message</span>
              <textarea
                className="input composer__text mono"
                rows={8}
                value={text}
                spellCheck={false}
                onChange={(e) => setText(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) submit();
                }}
              />
            </label>
            <div className="composer__bar">
              <span className="muted">
                Sends a {draft.kind === "data" ? "Data part (JSON)" : "Text part"}
                {gate.skill ? <> for <span className="mono">{gate.skill}</span></> : null} · <AuthorityTag level={gate.level} />
                {needsConfirmation(gate.level) ? " · asks for confirmation" : ""}
              </span>
              <button type="submit" className="btn btn--mint" disabled={!ready || !text.trim()} title="Send  ·  Ctrl/⌘ + Enter">
                Send
              </button>
            </div>
          </form>
        )}
      </section>
    </div>
  );
}
