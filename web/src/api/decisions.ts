// Reads of the decision records (ADR 0016): the list (filtered), one record and its Markdown text.
import { useEffect, useState } from "react";
import { ApiError, buildUrl, seg, type Params } from "./client";
import { useApi, useSnapshotId, type ApiState } from "./hooks";
import type { Decision, DecisionList } from "./types";

export const decisionsPath = "/v1/decisions";
export const decisionPath = (id: string) => `${decisionsPath}/${seg(id)}`;

/** The decisions that match the filters (every record of the snapshot when none is set). */
export function useDecisions(params: Params = {}, enabled = true): ApiState<DecisionList> {
  return useApi<DecisionList>(enabled ? decisionsPath : null, params);
}

export function useDecision(id: string): ApiState<Decision> {
  return useApi<Decision>(id ? decisionPath(id) : null);
}

const textCache = new Map<string, string>();

/** The record's Markdown. */
export function useDecisionText(id: string): ApiState<string> {
  const snapshot = useSnapshotId();
  const url = id ? buildUrl(`${decisionPath(id)}/text`, { snapshot }) : "";
  const [state, setState] = useState<{ url?: string; data?: string; error?: ApiError; loading: boolean }>({ loading: false });
  const [nonce, setNonce] = useState(0);
  useEffect(() => {
    if (!url) return;
    if (textCache.has(url)) {
      setState({ url, data: textCache.get(url), loading: false });
      return;
    }
    const ctrl = new AbortController();
    setState({ url, loading: true });
    fetch(url, { headers: { Accept: "text/markdown, text/plain;q=0.5" }, signal: ctrl.signal })
      .then(async (res) => {
        if (!res.ok) throw new ApiError(res.status, { title: `HTTP ${res.status}`, detail: await res.text() });
        const text = await res.text();
        textCache.set(url, text);
        setState({ url, data: text, loading: false });
      })
      .catch((e: unknown) => {
        if ((e as Error).name === "AbortError") return;
        setState({ url, error: e instanceof ApiError ? e : new ApiError(0, { title: "API unreachable", detail: String(e) }), loading: false });
      });
    return () => ctrl.abort();
  }, [url, nonce]);
  const fresh = state.url === url;
  return {
    data: fresh ? state.data : undefined,
    error: fresh ? state.error : undefined,
    loading: !!url && (!fresh || state.loading),
    reload: () => {
      textCache.delete(url);
      setNonce((n) => n + 1);
    },
  };
}
