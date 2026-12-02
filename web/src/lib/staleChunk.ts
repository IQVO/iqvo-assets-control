// A tab opened before a release still runs the old index bundle; its lazy chunks (graph, specification
// viewers) carry content hashes the new image no longer serves, so the dynamic import 404s. Recover by
// reloading the page ONCE (index.html is no-store, so the reload picks up the new bundle); a guard in
// sessionStorage stops a reload loop when the chunk is genuinely missing.

const KEY = "iac:stale-chunk-reload";
const WINDOW_MS = 30_000;

// The messages each engine uses for a failed dynamic import or CSS preload.
const PATTERNS = [
  /Failed to fetch dynamically imported module/i, // Chromium
  /error loading dynamically imported module/i, // Firefox
  /Importing a module script failed/i, // Safari
  /Unable to preload CSS/i, // Vite's CSS preload helper
];

// Indirection so tests can observe reloads (jsdom's location.reload is not configurable).
export const page = { reload: (): void => window.location.reload() };

export function isStaleChunkError(err: unknown): boolean {
  const msg = err instanceof Error ? err.message : typeof err === "string" ? err : "";
  return PATTERNS.some((p) => p.test(msg));
}

// Reloads unless a reload already happened in the last WINDOW_MS; returns whether it reloaded.
export function reloadOnce(now: number = Date.now(), reload: () => void = page.reload): boolean {
  let last = 0;
  try {
    last = Number(sessionStorage.getItem(KEY) ?? 0);
  } catch {
    return false; // storage blocked: never risk a loop
  }
  if (now - last < WINDOW_MS) return false;
  try {
    sessionStorage.setItem(KEY, String(now));
  } catch {
    return false;
  }
  reload();
  return true;
}

// Vite fires vite:preloadError when a chunk's preload fails; reloading here fixes it before React sees it.
export function installStaleChunkRecovery(target: Window = window): void {
  target.addEventListener("vite:preloadError", (event) => {
    if (reloadOnce()) event.preventDefault();
  });
}
