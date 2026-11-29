// Runtime configuration: one image serves every environment. The SPA fetches
// `${BASE_URL}config.json` (mounted from a ConfigMap in the cluster) before it
// mounts; every API call then goes to `${apiBaseUrl}/v1/...`.
export type RuntimeConfig = { apiBaseUrl: string };

let current: RuntimeConfig | undefined;

export function parseConfig(raw: unknown): RuntimeConfig {
  if (!raw || typeof raw !== "object") throw new Error("Runtime configuration must be a JSON object.");
  const apiBaseUrl = (raw as Record<string, unknown>).apiBaseUrl;
  if (typeof apiBaseUrl !== "string" || !apiBaseUrl.trim()) throw new Error("Runtime configuration needs a non-empty string apiBaseUrl.");
  return { apiBaseUrl: apiBaseUrl.replace(/\/+$/, "") };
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
