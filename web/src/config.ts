// Runtime configuration: one image serves every environment. The SPA fetches
// `${BASE_URL}config.json` (mounted from a ConfigMap in the cluster) before it
// mounts; every API call then goes to `${apiBaseUrl}/v1/...`. `catalogOrigin`
// (optional) is the origin of the ecosystem's EventCatalog site that the API's
// relative `catalogUrl`s are resolved against; empty = the page's own origin
// (the web gateway serves the catalog at /catalog/ next to this UI).
// `a2aBaseUrl` (optional) is where the Agent console reaches the fleet's A2A
// agents, `${a2aBaseUrl}/<system>` (ADR 0014); absent = the console is off.
export type RuntimeConfig = { apiBaseUrl: string; catalogOrigin?: string; a2aBaseUrl?: string };

let current: RuntimeConfig | undefined;

export function parseConfig(raw: unknown): RuntimeConfig {
  if (!raw || typeof raw !== "object") throw new Error("Runtime configuration must be a JSON object.");
  const { apiBaseUrl, catalogOrigin, a2aBaseUrl } = raw as Record<string, unknown>;
  if (typeof apiBaseUrl !== "string" || !apiBaseUrl.trim()) throw new Error("Runtime configuration needs a non-empty string apiBaseUrl.");
  const out: RuntimeConfig = { apiBaseUrl: apiBaseUrl.replace(/\/+$/, "") };
  if (typeof catalogOrigin === "string" && catalogOrigin.trim()) out.catalogOrigin = catalogOrigin.replace(/\/+$/, "");
  if (a2aBaseUrl !== undefined && typeof a2aBaseUrl !== "string") throw new Error("Runtime configuration a2aBaseUrl must be a string.");
  if (typeof a2aBaseUrl === "string" && a2aBaseUrl.trim()) out.a2aBaseUrl = a2aBaseUrl.trim().replace(/\/+$/, "");
  return out;
}

export async function loadConfig(fetcher: typeof fetch = fetch, base = import.meta.env.BASE_URL): Promise<RuntimeConfig> {
  const res = await fetcher(`${base}config.json`, { cache: "no-store" });
  if (!res.ok) throw new Error(`Runtime configuration ${base}config.json returned HTTP ${res.status}.`);
  const type = res.headers.get("content-type") ?? "";
  if (!type.includes("json")) throw new Error(`Runtime configuration must be JSON, received ${type || "no content type"}.`);
  current = parseConfig(await res.json());
  return current;
}

export function setConfig(c: RuntimeConfig) {
  current = c;
}

export function config(): RuntimeConfig {
  if (!current) throw new Error("Runtime configuration not loaded.");
  return current;
}

/** Router basename from Vite's base ("/" or "/assets-control/"). */
export function routerBasename(base = import.meta.env.BASE_URL): string {
  const b = base.replace(/\/+$/, "");
  return b === "" ? "/" : b;
}
