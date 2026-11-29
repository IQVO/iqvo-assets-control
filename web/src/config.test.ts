import { describe, expect, it } from "vitest";
import { loadConfig, parseConfig, routerBasename } from "./config";

describe("runtime config", () => {
  it("validates apiBaseUrl and strips the trailing slash", () => {
    expect(parseConfig({ apiBaseUrl: "/api/iqvo-assets-control/" })).toEqual({ apiBaseUrl: "/api/iqvo-assets-control" });
    expect(() => parseConfig({})).toThrow(/apiBaseUrl/);
    expect(() => parseConfig(null)).toThrow(/object/);
  });
  it("keeps an optional catalogOrigin for the EventCatalog deep links", () => {
    expect(parseConfig({ apiBaseUrl: "/api", catalogOrigin: "https://catalog.example/" })).toEqual({ apiBaseUrl: "/api", catalogOrigin: "https://catalog.example" });
    expect(parseConfig({ apiBaseUrl: "/api", catalogOrigin: "" })).toEqual({ apiBaseUrl: "/api" });
  });
  it("loads config.json relative to the base path", async () => {
    const calls: string[] = [];
    const fetcher = (async (url: string) => {
      calls.push(url);
      return new Response(JSON.stringify({ apiBaseUrl: "/api/x" }), { headers: { "content-type": "application/json" } });
    }) as unknown as typeof fetch;
    await expect(loadConfig(fetcher, "/assets-control/")).resolves.toEqual({ apiBaseUrl: "/api/x" });
    expect(calls).toEqual(["/assets-control/config.json"]);
  });
  it("refuses an HTML fallback instead of JSON", async () => {
    const fetcher = (async () => new Response("<!doctype html>", { headers: { "content-type": "text/html" } })) as unknown as typeof fetch;
    await expect(loadConfig(fetcher, "/")).rejects.toThrow(/must be JSON/);
  });
  it("derives the router basename from the Vite base", () => {
    expect(routerBasename("/")).toBe("/");
    expect(routerBasename("/assets-control/")).toBe("/assets-control");
  });
});
