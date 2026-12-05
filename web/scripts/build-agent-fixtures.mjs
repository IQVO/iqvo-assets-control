// Records the Agent console's mock data (ADR 0014) from a running API and the registry's own agent:
//   API_URL=http://127.0.0.1:18080 A2A_URL=http://127.0.0.1:18093 node scripts/build-agent-fixtures.mjs
// writes src/mocks/agents.json: the snapshot's A2A skills, each agent's released Agent Card (the bundle's
// a2a/agent-card.json as the API serves it) and this registry's live card. The mock agents answer from it.
import { writeFileSync } from "node:fs";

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
const out = { recordedAt: new Date().toISOString(), surfaces: { snapshot: surfaces.snapshot, items: surfaces.items }, cards, self };
writeFileSync(new URL("../src/mocks/agents.json", import.meta.url), `${JSON.stringify(out, null, 1)}\n`);
console.log(`agents.json: ${surfaces.items.length} skills, ${Object.keys(cards).length} cards, self ${self.name} ${self.version}`);
