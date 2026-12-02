import { render, screen, waitFor } from "@testing-library/react";
import { createMemoryRouter, RouterProvider } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { RouteError } from "../components/RouteError";
import { installStaleChunkRecovery, isStaleChunkError, page, reloadOnce } from "./staleChunk";

const CHROMIUM = new TypeError("Failed to fetch dynamically imported module: http://localhost:8088/assets-control/assets/SystemSpecs-BC_43nxZ.js");

describe("stale chunk recovery", () => {
  beforeEach(() => sessionStorage.clear());
  afterEach(() => vi.restoreAllMocks());

  it("recognises every engine's failed dynamic import, and nothing else", () => {
    expect(isStaleChunkError(CHROMIUM)).toBe(true);
    expect(isStaleChunkError(new TypeError("error loading dynamically imported module: x.js"))).toBe(true);
    expect(isStaleChunkError(new TypeError("Importing a module script failed."))).toBe(true);
    expect(isStaleChunkError(new Error("Unable to preload CSS for /assets/x.css"))).toBe(true);
    expect(isStaleChunkError(new Error("Cannot read properties of undefined"))).toBe(false);
    expect(isStaleChunkError(undefined)).toBe(false);
  });

  it("reloads once, then not again inside the guard window (no reload loop)", () => {
    const reload = vi.fn();
    expect(reloadOnce(1_000_000, reload)).toBe(true);
    expect(reloadOnce(1_010_000, reload)).toBe(false);
    expect(reload).toHaveBeenCalledTimes(1);
    expect(reloadOnce(1_040_001, reload)).toBe(true); // a later release may need another reload
    expect(reload).toHaveBeenCalledTimes(2);
  });

  it("vite:preloadError reloads and suppresses the error", () => {
    const target = new EventTarget() as unknown as Window;
    installStaleChunkRecovery(target);
    const reload = vi.spyOn(page, "reload").mockImplementation(() => {});
    const ev = new Event("vite:preloadError", { cancelable: true });
    target.dispatchEvent(ev);
    expect(ev.defaultPrevented).toBe(true);
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("the route error element explains a stale page instead of the developer default", async () => {
    const reload = vi.spyOn(page, "reload").mockImplementation(() => {});
    const router = createMemoryRouter(
      [{ path: "/", errorElement: <RouteError />, loader: () => Promise.reject(CHROMIUM), element: <p>never</p> }],
      { initialEntries: ["/"] },
    );
    render(<RouterProvider router={router} />);
    expect(await screen.findByRole("heading", { name: "A new version of Assets Control is available" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Reload" })).toBeInTheDocument();
    expect(screen.queryByText(/Unexpected Application Error/)).not.toBeInTheDocument();
    await waitFor(() => expect(reload).toHaveBeenCalledTimes(1)); // the effect reloads once, after commit
  });

  it("any other route error shows a recovery panel", async () => {
    const router = createMemoryRouter(
      [{ path: "/", errorElement: <RouteError />, loader: () => Promise.reject(new Error("boom")), element: <p>never</p> }],
      { initialEntries: ["/"] },
    );
    render(<RouterProvider router={router} />);
    expect(await screen.findByRole("alert")).toHaveTextContent(/This page could not be shown.*boom/);
  });
});
