import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, beforeEach } from "vitest";
import { invalidateAll } from "../api/hooks";
import { setConfig } from "../config";
import agents from "../mocks/agents.json";
import type { AgentFixtures } from "../mocks/agents";
import fixtures from "../mocks/fixtures.json";
import { createHandlers, type MockScenario } from "../mocks/handlers";
import type { Fixtures } from "../mocks/landscape";

export const API = "http://localhost/api/iqvo-assets-control";
export const A2A = "http://localhost/api/a2a";
export const agentFx = agents as unknown as AgentFixtures;
let scenario: MockScenario = "normal";
export const setScenario = (s: MockScenario) => {
  scenario = s;
};
export const fx = fixtures as unknown as Fixtures;
export const server = setupServer(...createHandlers(fx, { base: API, scenario: () => scenario, agents: agentFx, a2aBase: A2A }));

// jsdom gaps
class RO {
  observe() {}
  unobserve() {}
  disconnect() {}
}
(globalThis as unknown as { ResizeObserver: unknown }).ResizeObserver ??= RO;
if (!window.matchMedia) {
  window.matchMedia = ((q: string) => ({ matches: false, media: q, onchange: null, addListener() {}, removeListener() {}, addEventListener() {}, removeEventListener() {}, dispatchEvent: () => false })) as typeof window.matchMedia;
}
if (!Element.prototype.scrollIntoView) Element.prototype.scrollIntoView = () => {};
// ScrollRestoration scrolls on navigation; jsdom does not implement scrollTo
window.scrollTo = (() => {}) as typeof window.scrollTo;

beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
beforeEach(() => {
  setConfig({ apiBaseUrl: API, a2aBaseUrl: A2A });
  scenario = "normal";
  invalidateAll();
});
afterEach(() => {
  server.resetHandlers();
  cleanup();
});
afterAll(() => server.close());
