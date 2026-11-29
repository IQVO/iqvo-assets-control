import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { defineConfig, type Plugin } from "vite";
import react from "@vitejs/plugin-react";

// Object form on purpose (fleet rule): never the callback form. The mode and
// base are derived statically from argv/env instead.
//
//   VITE_BASE   public path prefix the app is served under (default "/"). In the
//               cluster the web gateway routes /assets-control/ here, so the
//               image is built with VITE_BASE=/assets-control/. The router
//               basename follows import.meta.env.BASE_URL.
//   --mode mock dev/QA only: MSW intercepts ${apiBaseUrl}/v1/... in the browser
//               with fixtures generated from the real ecosystem. A production
//               build (default mode) never contains the mocks: src/main.tsx
//               guards the dynamic import with import.meta.env.MODE, which Vite
//               replaces statically, so the branch and its chunk are dropped.
const MOCK = process.argv.includes("mock");
const rawBase = process.env.VITE_BASE ?? "/";
const BASE = rawBase.endsWith("/") ? rawBase : `${rawBase}/`;

// Serves (dev) or emits (mock build) MSW's service worker. It is never in
// public/, so it can never ship in a production image.
function mswWorker(): Plugin {
  const require = createRequire(import.meta.url);
  const workerPath = () => require.resolve("msw/mockServiceWorker.js");
  return {
    name: "iqvo-msw-worker",
    configureServer(server) {
      if (!MOCK) return;
      server.middlewares.use((req, res, next) => {
        if (req.url?.split("?")[0] === `${BASE}mockServiceWorker.js`) {
          res.setHeader("Content-Type", "application/javascript");
          res.end(readFileSync(workerPath()));
          return;
        }
        next();
      });
    },
    generateBundle() {
      if (!MOCK) return;
      this.emitFile({ type: "asset", fileName: "mockServiceWorker.js", source: readFileSync(workerPath()) });
    },
  };
}

const CSP =
  "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; connect-src 'self'; font-src 'self'; frame-ancestors 'none'";

export default defineConfig({
  base: BASE,
  plugins: [react(), mswWorker()],
  // The graph layout runs in a module worker (src/lib/layout.worker.ts).
  worker: { format: "es" },
  build: {
    target: "es2023",
    sourcemap: false,
    // mock builds carry ~2 MB of fixtures in their own lazy chunk
    chunkSizeWarningLimit: MOCK ? 2500 : 700,
    rollupOptions: {
      output: {
        manualChunks(id: string) {
          if (id.includes("node_modules/cytoscape") || id.includes("node_modules/dagre") || id.includes("node_modules/graphlib")
            || id.includes("node_modules/cose-base") || id.includes("node_modules/layout-base") || id.includes("node_modules/@dagrejs")) {
            return "graph-vendor";
          }
          if (id.includes("node_modules/react") || id.includes("node_modules/scheduler")) return "react-vendor";
          return undefined;
        },
      },
    },
  },
  // `npm run dev` (no mock): /api goes to Kong on localhost:8000 (or API_PROXY).
  // API_STRIP=1 drops the Kong prefix, for a backend run locally (go run ./cmd/api, API_PROXY=http://localhost:18081).
  server: {
    proxy: MOCK
      ? undefined
      : { "/api": { target: process.env.API_PROXY ?? "http://localhost:8000", changeOrigin: true, rewrite: process.env.API_STRIP ? (p: string) => p.replace(/^\/api\/iqvo-assets-control/, "") : undefined } },
  },
  // `vite preview` serves the built bundle with the production CSP so a
  // CSP violation shows up in local QA, not first in the cluster.
  preview: { headers: { "Content-Security-Policy": CSP } },
});
