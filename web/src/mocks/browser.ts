// Mock mode bootstrap (npm run dev:mock / build:mock). Only ever reached through
// the `import.meta.env.MODE === "mock"` branch in main.tsx, so a production
// build contains neither this module nor the fixtures.
import { setupWorker } from "msw/browser";
import agents from "./agents.json";
import type { AgentFixtures } from "./agents";
import fixtures from "./fixtures.json";
import { createHandlers, type MockScenario } from "./handlers";
import type { Fixtures } from "./landscape";

const KEY = "iqvo.mock.scenario";

export async function startMockWorker(apiBaseUrl: string, a2aBaseUrl?: string) {
  // ?mock=empty|error|slow|normal switches the scenario and sticks for the tab.
  const fromUrl = new URLSearchParams(window.location.search).get("mock");
  if (fromUrl) sessionStorage.setItem(KEY, fromUrl);
  const scenario = () => (sessionStorage.getItem(KEY) as MockScenario | null) ?? "normal";
  const worker = setupWorker(...createHandlers(fixtures as unknown as Fixtures, { base: apiBaseUrl, scenario, agents: agents as unknown as AgentFixtures, a2aBase: a2aBaseUrl }));
  await worker.start({
    serviceWorker: { url: `${import.meta.env.BASE_URL}mockServiceWorker.js`, options: { scope: import.meta.env.BASE_URL } },
    onUnhandledRequest: "bypass",
    quiet: true,
  });
}
