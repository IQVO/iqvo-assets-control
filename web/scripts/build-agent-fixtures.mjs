// Records the Agent console's mock data (ADR 0014) from a running API and the registry's own agent:
//   API_URL=http://127.0.0.1:18080 A2A_URL=http://127.0.0.1:18093 node scripts/build-agent-fixtures.mjs
// writes src/mocks/agents.json: the snapshot's A2A skills, each agent's released Agent Card (the bundle's
// a2a/agent-card.json as the API serves it), this registry's live card, and the registry agent's answers to the Ask
// panel's questions (ADR 0015) for a handful of elements the tests and screenshots use. The questions come from
// src/lib/ask.ts itself (Node strips its types), so a chip and its recorded answer carry the same arguments; the mock
// agent answers any other question with a "not recorded in the mock" problem.
import { writeFileSync } from "node:fs";
import { briefQuestion, fillPick, questionKey, questionsFor, searchQuestion } from "../src/lib/ask.ts";

const API = (process.env.API_URL ?? "http://127.0.0.1:18080").replace(/\/$/, "");
const A2A = (process.env.A2A_URL ?? "http://127.0.0.1:18093").replace(/\/$/, "");

const get = async (url) => {
  const res = await fetch(url, { headers: { Accept: "application/json" } });
  if (!res.ok) throw new Error(`${url}: HTTP ${res.status}`);
  return res.json();
};

const surfaces = await get(`${API}/v1/agent-surfaces?kind=a2a-skill`);
const systems = [...new Set(surfaces.items.map((s) => s.system.id))].sort();
const cards = {};
for (const id of systems) {
  const list = await get(`${API}/v1/systems/${encodeURIComponent(id)}/specifications`);
  const ref = list.items.find((d) => d.kind === "a2a-agent-card");
  if (ref) cards[id] = await get(`${API}${ref.links.self.split("?")[0]}`);
}
const self = await get(`${A2A}/.well-known/agent-card.json`);

// ---------- the registry agent's answers (A2A 1.0 JSON-RPC SendMessage, wire shapes) ----------
let n = 0;
async function call(skill, args) {
  const body = { jsonrpc: "2.0", id: ++n, method: "SendMessage", params: { message: { messageId: `rec-${n}`, role: "ROLE_USER", parts: [{ data: { skill, arguments: args } }] } } };
  const res = await fetch(`${A2A}/`, { method: "POST", headers: { "Content-Type": "application/json", "A2A-Version": "1.0" }, body: JSON.stringify(body) });
  const rpc = await res.json();
  if (rpc.error) throw new Error(`${skill} ${JSON.stringify(args)}: ${rpc.error.message}`);
  return rpc.result.message.parts;
}
const answers = {};
const record = async (q) => {
  const key = questionKey(q.skill, q.arguments);
  if (!answers[key]) answers[key] = await call(q.skill, q.arguments);
  return answers[key];
};
const split = (t) => ({ type: t.slice(0, t.indexOf(":")), id: t.slice(t.indexOf(":") + 1) });
const PRODUCT_CLASSIFIED = "event:com.warehouse.wms.product-master.product.ProductClassified";
// Elements whose panel answers every chip in the mock: the briefing, then each question that needs no picker.
const TARGETS = ["system:product-master", "system:checkout", "system:inbound-receiving", "system:pick-face-replenishment", PRODUCT_CLASSIFIED, "domain:wms"];
for (const t of TARGETS) {
  const target = split(t);
  const parts = await record(briefQuestion(target));
  const briefing = parts.find((p) => p.data)?.data?.data?.briefing;
  for (const q of questionsFor(target, briefing?.subject.name ?? target.id, briefing)) if (!q.pick) await record(q);
}
// Picked questions the tests and screenshots use (connected to..., integrate as a consumer) and one free-text search.
const pickOf = (t, arg) => questionsFor(split(t), "").find((q) => q.pick?.argument === arg);
const traces = [
  ["system:pick-face-replenishment", "system:product-master", "Product Master"],
  ["system:checkout", "system:product-master", "Product Master"],
  [PRODUCT_CLASSIFIED, "system:yard-management", "Yard Management"],
];
for (const [from, to, toName] of traces) await record(fillPick(pickOf(from, "to"), split(to), toName));
await record(fillPick(pickOf("system:inbound-receiving", "consumer"), split("system:yard-management"), "Yard Management"));
await record(searchQuestion("dock"));

const out = { recordedAt: new Date().toISOString(), surfaces: { snapshot: surfaces.snapshot, items: surfaces.items }, cards, self, answers };
writeFileSync(new URL("../src/mocks/agents.json", import.meta.url), `${JSON.stringify(out, null, 1)}\n`);
console.log(`agents.json: ${surfaces.items.length} skills, ${Object.keys(cards).length} cards, self ${self.name} ${self.version}, ${Object.keys(answers).length} recorded answers`);
