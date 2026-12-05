import { randomBytes } from "node:crypto";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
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

// The production CSP (security-headers.conf): style-src names a per-response nonce, the value
// nginx also writes over the __CSP_NONCE__ placeholder of index.html (ADR 0008).
const csp = (nonce: string) =>
  `default-src 'self'; img-src 'self' data:; style-src 'self' 'nonce-${nonce}'; script-src 'self'; connect-src 'self'; font-src 'self'; frame-ancestors 'none'`;

// `vite preview` behaves like the image's nginx: every response carries the production CSP with a
// fresh nonce, and a page navigation gets index.html with the same nonce substituted (no-store).
function previewCspNonce(): Plugin {
  return {
    name: "iqvo-preview-csp-nonce",
    configurePreviewServer(server) {
      const indexHtml = join(server.config.root, server.config.build.outDir, "index.html");
      server.middlewares.use((req, res, next) => {
        const nonce = randomBytes(16).toString("hex");
        res.setHeader("Content-Security-Policy", csp(nonce));
        const path = req.url?.split("?")[0] ?? "";
        const navigation = req.method === "GET" && (req.headers.accept ?? "").includes("text/html") && !path.startsWith(`${BASE}assets/`);
        if (!navigation) return next();
        res.setHeader("Content-Type", "text/html; charset=utf-8");
        res.setHeader("Cache-Control", "no-store");
        res.end(readFileSync(indexHtml, "utf8").replaceAll("__CSP_NONCE__", nonce));
      });
    },
  };
}

// Redoc 2.5 is a prebuilt webpack bundle with two CSP gaps its `nonce` option does not cover
// (ADR 0008): the stylesheet it injects while the module loads (perfect-scrollbar's CSS, through
// style-loader, before RedocStandalone has set the nonce) and the sidebar's Redocly logo, an
// <img> from cdn.redoc.ly (img-src is 'self' data:). Both are patched at build time; a missing
// target fails the build, so a Redoc upgrade is re-checked rather than silently regressing.
const REDOC_BUNDLE = /node_modules\/redoc\/bundles\/redoc\.browser\.lib\.js$/;
const REDOC_PATCHES: [string, string][] = [
  [
    'e.exports=function(e){var t=r.nc;t&&e.setAttribute("nonce",t)}',
    'e.exports=function(e){var t=r.nc||document.querySelector(\'meta[name="sc-nonce"]\')?.getAttribute("content");t&&t!=="__CSP_NONCE__"&&e.setAttribute("nonce",t)}',
  ],
  ['src:"https://cdn.redoc.ly/redoc/logo-mini.svg"', `src:"data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='1' height='1'/%3E"`],
];
function redocCsp(): Plugin {
  return {
    name: "iqvo-redoc-csp",
    transform(code, id) {
      if (!REDOC_BUNDLE.test(id)) return undefined;
      let out = code;
      for (const [from, to] of REDOC_PATCHES) {
        if (!out.includes(from)) this.error(`redoc CSP patch: target not found (${from.slice(0, 60)}...): re-check ADR 0008 for this Redoc version`);
        out = out.replace(from, to);
      }
      return { code: out, map: null };
    },
  };
}

// The AsyncAPI viewer's parser-less build still imports the full parser and the schema-format
// parsers (constructed at module load, never used: the viewer gets a ready document). They resolve
// to a slim shim instead (ADR 0008): no Spectral/Ajv in the bundle, nothing that needs eval.
const ASYNCAPI_SHIM = fileURLToPath(new URL("./src/components/spec/viewers/asyncapiParserShim.ts", import.meta.url));
const ASYNCAPI_SPECS_SHIM = fileURLToPath(new URL("./src/components/spec/viewers/asyncapiSpecsShim.ts", import.meta.url));
const asyncapiAliases = [
  { find: /^@asyncapi\/specs$/, replacement: ASYNCAPI_SPECS_SHIM },
  { find: /^@asyncapi\/parser$/, replacement: ASYNCAPI_SHIM },
  { find: /^@asyncapi\/parser\/cjs\/document$/, replacement: "@asyncapi/parser/esm/document" },
  { find: /^@asyncapi\/(avro|openapi|protobuf)-schema-parser$/, replacement: ASYNCAPI_SHIM },
];

export default defineConfig({
  base: BASE,
  resolve: { alias: asyncapiAliases },
  plugins: [react(), mswWorker(), previewCspNonce(), redocCsp()],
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
          // exactly React, the router and the scheduler: a bare "node_modules/react" prefix would also pull
          // the viewers' react-markdown, react-tabs, ... into this eager chunk (ADR 0008)
          if (/node_modules\/(react|react-dom|react-router|react-router-dom|scheduler)\//.test(id)) return "react-vendor";
          return undefined;
        },
      },
    },
  },
  // `npm run dev` (no mock): /api goes to Kong on localhost:8000 (or API_PROXY).
  // API_STRIP=1 drops the Kong prefix, for a backend run locally (go run ./cmd/api, API_PROXY=http://localhost:18081),
  // and names it in X-Forwarded-Prefix like the Compose edge, so the API's 301s (ADR 0009) point back through the proxy.
  // A2A_PROXY: the Agent console's /api/a2a goes to the Agent Router edge (default localhost:8010); a cmd/a2a run
  // locally (A2A_PROXY=http://localhost:18093 A2A_STRIP=1) gets /api/a2a/iqvo-assets-control stripped like the edge does.
  server: {
    proxy: MOCK
      ? undefined
      : { "/api/a2a": { target: process.env.A2A_PROXY ?? "http://localhost:8010", changeOrigin: true, rewrite: process.env.A2A_STRIP ? (p: string) => p.replace(/^\/api\/a2a\/iqvo-assets-control/, "") || "/" : undefined },
          "/api": { target: process.env.API_PROXY ?? "http://localhost:8000", changeOrigin: true, rewrite: process.env.API_STRIP ? (p: string) => p.replace(/^\/api\/iqvo-assets-control/, "") : undefined, ...(process.env.API_STRIP ? { headers: { "X-Forwarded-Prefix": "/api/iqvo-assets-control" } } : {}) } },
  },
  // `vite preview` serves the built bundle with the production CSP (previewCspNonce) so a
  // CSP violation shows up in local QA, not first in the cluster.
});
