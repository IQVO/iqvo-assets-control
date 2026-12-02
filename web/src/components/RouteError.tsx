import { useEffect, type ReactNode } from "react";
import { isRouteErrorResponse, useRouteError } from "react-router-dom";
import { isStaleChunkError, page, reloadOnce } from "../lib/staleChunk";
import { SLink } from "./ui";

// The router's error element: replaces React Router's developer default ("Unexpected Application Error!").
// A stale lazy chunk after a release reloads the page once; anything else gets a plain recovery panel.
// Inside the shell it renders into the shell's <main>; `standalone` (the shell itself failed) brings its own.
export function RouteError({ standalone = false }: { standalone?: boolean }) {
  const frame = (body: ReactNode) => (standalone ? <main className="content">{body}</main> : body);
  const error = useRouteError();
  const stale = isStaleChunkError(error);

  useEffect(() => {
    if (stale) reloadOnce();
  }, [stale]);

  if (stale) {
    return frame(
      <section className="state" role="status">
        <h2>A new version of Assets Control is available</h2>
        <p>This page was opened before the last release, so part of it no longer exists. Reload to get the new version.</p>
        <button type="button" className="btn btn--solid" onClick={() => page.reload()}>
          Reload
        </button>
      </section>,
    );
  }

  const detail = isRouteErrorResponse(error) ? `${error.status} ${error.statusText}` : error instanceof Error ? error.message : String(error);
  return frame(
    <section className="state" role="alert">
      <h2>This page could not be shown</h2>
      <p>{detail}</p>
      <SLink className="btn btn--solid" to="/">
        Back to the overview
      </SLink>
    </section>,
  );
}
