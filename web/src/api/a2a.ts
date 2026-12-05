// The Agent console's A2A client (ADR 0014): the official A2A JS SDK (protocol 1.0, JSON-RPC binding), bound to
// the deployment's agent edge. Imported only by the console pages, so the SDK stays in their lazy chunk.
import { Role, taskStateToJSON, type Message, type Task } from "@a2a-js/sdk";
import { Client, JsonRpcTransportFactory } from "@a2a-js/sdk/client";
import { cardUrl, showPart, type CardJson, type Draft, type SdkPart, type ShownPart } from "../lib/agents";

/** Why a live card could not be read: the edge has no route (404), the network/CORS refused, or it is not a card. */
export type Reach = { ok: true; card: CardJson } | { ok: false; reason: "not-routed" | "unreachable" | "invalid"; detail: string };

export async function fetchCard(agent: string, signal?: AbortSignal): Promise<Reach> {
  let res: Response;
  try {
    res = await fetch(cardUrl(agent), { headers: { Accept: "application/json" }, signal, cache: "no-store" });
  } catch (e) {
    if ((e as Error).name === "AbortError") throw e;
    return { ok: false, reason: "unreachable", detail: `${agent} did not answer (${(e as Error).message}): the agent edge is down, or it refused this origin (CORS).` };
  }
  if (res.status === 404 || res.status === 502 || res.status === 503) {
    return { ok: false, reason: "not-routed", detail: `${agent} answered HTTP ${res.status}: this deployment does not run that agent.` };
  }
  if (!res.ok) return { ok: false, reason: "unreachable", detail: `${agent} answered HTTP ${res.status}.` };
  try {
    const card = (await res.json()) as CardJson;
    if (!card || typeof card !== "object" || !Array.isArray(card.skills)) return { ok: false, reason: "invalid", detail: "The answer is JSON but not an Agent Card (no skills)." };
    return { ok: true, card };
  } catch {
    return { ok: false, reason: "invalid", detail: "The answer is not JSON: the edge routed the request somewhere else." };
  }
}

/** A client whose JSON-RPC transport targets the edge URL, not the card's advertised (in-cluster) address. */
export async function connect(agent: string, card: CardJson): Promise<Client> {
  const c = card as unknown as ConstructorParameters<typeof Client>[1];
  const transport = await new JsonRpcTransportFactory().create(agent, c);
  return new Client(transport, c);
}

/** One answer as the transcript shows it. */
export type Answer =
  | { kind: "message"; parts: ShownPart[]; contextId?: string }
  | { kind: "task"; id: string; contextId?: string; state: string; status: ShownPart[]; artifacts: { name: string; parts: ShownPart[] }[] };

const shown = (parts: SdkPart[] = []) => parts.map(showPart).filter((p): p is ShownPart => !!p);

export function toAnswer(r: Message | Task): Answer {
  if ("status" in r && "id" in r) {
    const t = r as Task;
    return {
      kind: "task",
      id: t.id,
      contextId: t.contextId || undefined,
      state: taskStateToJSON(t.status?.state ?? 0),
      status: shown(t.status?.message?.parts as SdkPart[] | undefined),
      artifacts: (t.artifacts ?? []).map((a) => ({ name: a.name || a.artifactId, parts: shown(a.parts as SdkPart[]) })),
    };
  }
  const m = r as Message;
  return { kind: "message", parts: shown(m.parts as SdkPart[]), contextId: m.contextId || undefined };
}

/** The A2A Message the composer sends: one part, the conversation's contextId, a fresh messageId. */
export function userMessage(draft: Draft, contextId: string): Message {
  const part =
    draft.kind === "data"
      ? { content: { $case: "data" as const, value: draft.value }, mediaType: "application/json", filename: "", metadata: undefined }
      : { content: { $case: "text" as const, value: draft.value }, mediaType: "text/plain", filename: "", metadata: undefined };
  return { messageId: crypto.randomUUID(), contextId, taskId: "", role: Role.ROLE_USER, parts: [part], metadata: undefined, extensions: [], referenceTaskIds: [] } as Message;
}

export async function send(client: Client, draft: Draft, contextId: string, signal?: AbortSignal): Promise<Answer> {
  const r = await client.sendMessage({ message: userMessage(draft, contextId) } as Parameters<Client["sendMessage"]>[0], { signal });
  return toAnswer(r as Message | Task);
}

export async function getTask(client: Client, id: string, signal?: AbortSignal): Promise<Answer> {
  const t = await client.getTask({ id } as Parameters<Client["getTask"]>[0], { signal });
  return toAnswer(t as Task);
}

/** A transport or protocol failure (not an in-band problem answer), worded for the transcript. */
export function failureText(e: unknown): string {
  const err = e as Error & { reason?: string; envelopeCode?: number };
  const code = err.envelopeCode !== undefined ? ` (JSON-RPC ${err.envelopeCode}${err.reason ? `, ${err.reason}` : ""})` : "";
  return `${err.message || String(e)}${code}`;
}
