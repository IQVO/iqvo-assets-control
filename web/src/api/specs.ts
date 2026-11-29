// Reads of the specification resources (ADR 0008): the list of a system's documents, a document
// as JSON (the API converts YAML) and a document's raw bytes in its stored media type.
import { useEffect, useState } from "react";
import { buildUrl, seg, type Params } from "./client";
import { useApi, useSnapshotId, type ApiState } from "./hooks";
import { ApiError } from "./client";
import type { SpecificationDocumentRef, SpecificationList } from "./types";

export const specListPath = (system: string) => `/v1/systems/${seg(system)}/specifications`;

export function useSpecList(system: string): ApiState<SpecificationList> {
  return useApi<SpecificationList>(system ? specListPath(system) : null);
}

/** The path and query of a document's self link (the snapshot is added by the caller). */
export function splitSelf(self: string): { path: string; params: Params } {
  const [path, query = ""] = self.split("?");
  const params: Params = {};
  new URLSearchParams(query).forEach((v, k) => {
    if (k !== "snapshot") params[k] = v;
  });
  return { path, params };
}

/** The document as JSON. */
export function useSpecJSON(ref?: SpecificationDocumentRef): ApiState<unknown> {
  const s = ref ? splitSelf(ref.links.self) : undefined;
  return useApi<unknown>(s?.path ?? null, s?.params ?? {});
}

/** The URL that downloads the document as stored. */
export function useRawUrl(ref?: SpecificationDocumentRef): string | undefined {
  const snapshot = useSnapshotId();
  if (!ref) return undefined;
  const s = splitSelf(ref.links.self);
  return buildUrl(s.path, { ...s.params, snapshot });
}

const rawCache = new Map<string, string>();

/** The document's bytes as text, fetched only when enabled (the raw view is opened). */
export function useRawText(ref: SpecificationDocumentRef | undefined, enabled: boolean): ApiState<string> {
  const url = useRawUrl(ref);
  const [state, setState] = useState<{ url?: string; data?: string; error?: ApiError; loading: boolean }>({ loading: false });
  const [nonce, setNonce] = useState(0);
  useEffect(() => {
    if (!url || !enabled || !ref) return;
    if (rawCache.has(url)) {
      setState({ url, data: rawCache.get(url), loading: false });
      return;
    }
    const ctrl = new AbortController();
    setState({ url, loading: true });
    fetch(url, { headers: { Accept: `${ref.mediaType}, text/plain;q=0.5` }, signal: ctrl.signal })
      .then(async (res) => {
        if (!res.ok) throw new ApiError(res.status, { title: `HTTP ${res.status}`, detail: await res.text() });
        const text = await res.text();
        rawCache.set(url, text);
        setState({ url, data: text, loading: false });
      })
      .catch((e: unknown) => {
        if ((e as Error).name === "AbortError") return;
        setState({ url, error: e instanceof ApiError ? e : new ApiError(0, { title: "API unreachable", detail: String(e) }), loading: false });
      });
    return () => ctrl.abort();
  }, [url, enabled, ref, nonce]);
  const fresh = state.url === url;
  return {
    data: fresh ? state.data : undefined,
    error: fresh ? state.error : undefined,
    loading: enabled && (!fresh || state.loading),
    reload: () => {
      if (url) rawCache.delete(url);
      setNonce((n) => n + 1);
    },
  };
}
