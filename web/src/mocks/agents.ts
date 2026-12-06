// Mock A2A agents for the Agent console (ADR 0014), recorded by scripts/build-agent-fixtures.mjs: the snapshot's
// A2A skills (GET /v1/agent-surfaces), and per agent the card it serves at the edge plus a JSON-RPC endpoint that
// answers SendMessage like the fleet's a2a-go agents do (one Message: a Data part with the {skill, data|problem}
// envelope and a Text summary). An agent without a recorded card answers 404 at the edge, as on Docker Compose.
import { http, HttpResponse } from "msw";
import type { AgentSurface } from "../api/types";
import type { CardJson } from "../lib/agents";
import { questionKey } from "../lib/ask";

/** `answers`: the registry agent's recorded answers (wire parts), keyed by lib/ask.ts questionKey(skill, arguments). */
export type AgentFixtures = { surfaces: { snapshot: unknown; items: AgentSurface[] }; cards: Record<string, CardJson>; self: CardJson; answers?: Record<string, Record<string, unknown>[]> };

type Rpc = { jsonrpc?: string; id?: string | number | null; method?: string; params?: { message?: { contextId?: string; parts?: Record<string, unknown>[] } } };

const rpcError = (id: Rpc["id"], code: number, message: string) => HttpResponse.json({ jsonrpc: "2.0", id: id ?? null, error: { code, message } });

/** The skill request in the first part: a Data part, or a Text part holding the same JSON (the fleet convention). */
function skillRequest(part: Record<string, unknown> | undefined): { skill?: string; arguments?: unknown } | undefined {
  if (!part) return undefined;
  if (part.data && typeof part.data === "object") return part.data as { skill?: string };
  if (typeof part.text === "string") {
    try {
      return JSON.parse(part.text) as { skill?: string };
    } catch {
      return undefined;
    }
  }
  return undefined;
}

/** The agent edge's handlers (`<a2a>/<system>`); the registry's GET /v1/agent-surfaces lives in handlers.ts. */
export function agentHandlers(fx: AgentFixtures, a2aBase: string) {
  const a2a = a2aBase.replace(/\/$/, "");
  const cardOf = (system: string): CardJson | undefined => (system === "iqvo-assets-control" ? fx.self : fx.cards[system]);
  return [
    http.get(`${a2a}/:system/.well-known/agent-card.json`, ({ params }) => {
      const card = cardOf(String(params.system));
      if (!card) return HttpResponse.json({ error: "this deployment runs no such agent" }, { status: 404 });
      return HttpResponse.json(card);
    }),
    http.post(`${a2a}/:system`, async ({ request, params }) => {
      const card = cardOf(String(params.system));
      if (!card) return HttpResponse.json({ error: "this deployment runs no such agent" }, { status: 404 });
      const rpc = (await request.json().catch(() => ({}))) as Rpc;
      if (rpc.method !== "SendMessage") return rpcError(rpc.id, -32601, `method ${rpc.method} not found (mock agents answer SendMessage only)`);
      const msg = rpc.params?.message;
      const req = skillRequest(msg?.parts?.[0]);
      const known = new Set((card.skills ?? []).map((s) => s.id));
      const parts: Record<string, unknown>[] = [];
      if (!req?.skill) {
        const problem = { type: "https://errors.iqvo.dev/malformed-request", title: "Malformed request", status: 400, detail: 'the first message part is not a skill request: send {"skill": ..., "arguments": {...}}' };
        parts.push({ data: { problem } }, { text: `${problem.title} (400): ${problem.detail}` });
      } else if (!known.has(req.skill)) {
        const problem = { type: "https://errors.iqvo.dev/unknown-skill", title: "Unknown skill", status: 400, detail: `${req.skill} is not a skill of ${card.name}` };
        parts.push({ data: { skill: req.skill, problem } }, { text: `${problem.title} (400): ${problem.detail}` });
      } else if (card === fx.self) {
        // the registry's own agent answers what was recorded from the real one (ADR 0015), else says so
        const { snapshot: _snapshot, ...args } = (req.arguments ?? {}) as Record<string, unknown>;
        const recorded = fx.answers?.[questionKey(req.skill, args)];
        if (recorded) parts.push(...recorded);
        else {
          const problem = { type: "https://errors.iqvo.dev/not-recorded", title: "Not recorded in the mock", status: 404, detail: `no recorded answer of ${req.skill} for ${JSON.stringify(args)}` };
          parts.push({ data: { skill: req.skill, problem } }, { text: `${problem.title}: ${problem.detail}` });
        }
      } else {
        parts.push({ data: { skill: req.skill, data: { mock: true, agent: card.name, arguments: req.arguments ?? {} } } }, { text: `Mock answer from ${card.name} to ${req.skill}.` });
      }
      return HttpResponse.json({
        jsonrpc: "2.0",
        id: rpc.id ?? null,
        result: { message: { messageId: `mock-${Date.now()}`, contextId: msg?.contextId ?? "", role: "ROLE_AGENT", parts } },
      });
    }),
  ];
}
