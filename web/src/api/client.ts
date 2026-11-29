import { config } from "../config";
import type { Problem } from "./types";

/** An RFC 9457 problem as received (a network failure has no type or code). */
export type ApiProblem = Partial<Problem> & { title: string };

export class ApiError extends Error {
  readonly status: number;
  readonly problem: ApiProblem;
  constructor(status: number, problem: ApiProblem) {
    super(problem.title);
    this.status = status;
    this.problem = problem;
  }
  /** The backend answers 404 snapshot-not-found on every read until a first import completed. */
  get isNoSnapshot(): boolean {
    if (this.status !== 404) return false;
    if (this.problem.code) return this.problem.code === "snapshot-not-found";
    return /no (completed )?snapshot/i.test(`${this.problem.title} ${this.problem.detail ?? ""}`);
  }
}

export type Params = Record<string, string | number | undefined | null | false>;

export function buildUrl(path: string, params: Params = {}): string {
  const qs = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v === undefined || v === null || v === false || v === "") continue;
    qs.set(k, String(v));
  }
  const s = qs.toString();
  return `${config().apiBaseUrl}${path}${s ? `?${s}` : ""}`;
}

async function toError(res: Response): Promise<ApiError> {
  let problem: ApiProblem = { title: `HTTP ${res.status}`, status: res.status };
  try {
    const type = res.headers.get("content-type") ?? "";
    if (type.includes("json")) {
      const body = (await res.json()) as Partial<Problem>;
      problem = { ...problem, ...body, title: body.title ?? problem.title };
    }
  } catch {
    /* keep the generic problem */
  }
  return new ApiError(res.status, problem);
}

export async function request<T>(method: "GET" | "POST", path: string, params?: Params, body?: unknown, signal?: AbortSignal): Promise<T> {
  let res: Response;
  try {
    res = await fetch(buildUrl(path, params), {
      method,
      signal,
      headers: { Accept: "application/json, application/problem+json", ...(body ? { "Content-Type": "application/json" } : {}) },
      body: body ? JSON.stringify(body) : undefined,
    });
  } catch (e) {
    if ((e as Error).name === "AbortError") throw e;
    throw new ApiError(0, { title: "API unreachable", detail: `${config().apiBaseUrl} did not answer (${(e as Error).message}).` });
  }
  if (!res.ok) throw await toError(res);
  const type = res.headers.get("content-type") ?? "";
  if (!type.includes("json")) {
    throw new ApiError(res.status, { title: "Unexpected response from the API", detail: `${config().apiBaseUrl}${path} answered ${type || "without a content type"}, not JSON. Check apiBaseUrl in config.json.` });
  }
  return (await res.json()) as T;
}

export const api = {
  get: <T>(path: string, params?: Params, signal?: AbortSignal) => request<T>("GET", path, params, undefined, signal),
  post: <T>(path: string, body?: unknown) => request<T>("POST", path, undefined, body ?? {}),
};

/** Path segment encoding: CloudEvents types contain dots, ids may contain '/'. */
export const seg = (s: string) => encodeURIComponent(s);
