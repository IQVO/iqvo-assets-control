import { useCallback, useEffect, useMemo, useState, useSyncExternalStore } from "react";
import { useSearchParams } from "react-router-dom";
import { api, ApiError, buildUrl, type Params } from "./client";

// A tiny read cache: snapshots are immutable once completed, so caching by URL
// is safe for everything addressed by an explicit ?snapshot=<id>; "latest"
// reads are revalidated whenever the cache generation is bumped (new import).
const cache = new Map<string, unknown>();
let generation = 0;
const listeners = new Set<() => void>();

export function invalidateAll() {
  cache.clear();
  generation += 1;
  listeners.forEach((l) => l());
}
const subscribe = (l: () => void) => {
  listeners.add(l);
  return () => listeners.delete(l);
};
const getGeneration = () => generation;

export type ApiState<T> = { data?: T; error?: ApiError; loading: boolean; reload: () => void };

/** The snapshot the user is looking at (?snapshot=<id>; absent = latest). */
export function useSnapshotId(): string | undefined {
  const [sp] = useSearchParams();
  return sp.get("snapshot") ?? undefined;
}

export function useApi<T>(path: string | null, params: Params = {}, opts: { snapshot?: boolean } = {}): ApiState<T> {
  const snapshot = useSnapshotId();
  const gen = useSyncExternalStore(subscribe, getGeneration, getGeneration);
  const withSnap = opts.snapshot === false ? params : { ...params, snapshot };
  const key = path ? buildUrl(path, withSnap) : "";
  // eslint-disable-next-line react-hooks/exhaustive-deps -- key captures params
  const stableParams = useMemo(() => withSnap, [key]);
  const [state, setState] = useState<{ key: string; data?: T; error?: ApiError; loading: boolean }>(() => ({ key, data: cache.get(key) as T | undefined, loading: !!path && !cache.has(key) }));
  const [nonce, setNonce] = useState(0);

  useEffect(() => {
    if (!path) {
      setState({ key, loading: false });
      return;
    }
    if (cache.has(key) && nonce === 0) {
      setState({ key, data: cache.get(key) as T, loading: false });
      return;
    }
    const ctrl = new AbortController();
    setState((s) => ({ key, data: s.key === key ? s.data : undefined, loading: true }));
    api
      .get<T>(path, stableParams, ctrl.signal)
      .then((data) => {
        cache.set(key, data);
        setState({ key, data, loading: false });
      })
      .catch((e: unknown) => {
        if ((e as Error).name === "AbortError") return;
        setState({ key, error: e instanceof ApiError ? e : new ApiError(0, { title: "Unexpected error", detail: String(e) }), loading: false });
      });
    return () => ctrl.abort();
  }, [key, path, stableParams, nonce, gen]);

  const reload = useCallback(() => {
    cache.delete(key);
    setNonce((n) => n + 1);
  }, [key]);
  const fresh = state.key === key;
  return { data: fresh ? state.data : undefined, error: fresh ? state.error : undefined, loading: fresh ? state.loading : !!path, reload };
}
