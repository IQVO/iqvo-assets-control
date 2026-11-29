#!/usr/bin/env node
// Proves the app works when served UNDER A PATH PREFIX (the web gateway routes
// /assets-control/ to the nginx pod). Builds with VITE_BASE=/assets-control/,
// serves dist the way nginx.conf does (prefix rewritten, SPA fallback) and
// checks that index.html, config.json and every referenced asset load under
// the prefix, deep links (incl. dotted CloudEvents types) fall back to the SPA,
// and the bundle's router basename is the prefix.
//
//   npm run verify:base            (VITE_BASE defaults to /assets-control/)
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import http from "node:http";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const BASE = process.env.VITE_BASE ?? "/assets-control/";
const OUT = path.join(ROOT, "dist-base");
execFileSync("npx", ["vite", "build", "--outDir", OUT, "--emptyOutDir", "--logLevel", "warn"], { cwd: ROOT, stdio: "inherit", env: { ...process.env, VITE_BASE: BASE } });

const fail = (m) => {
  console.error(`verify-base: FAIL ${m}`);
  process.exit(1);
};
const html = fs.readFileSync(path.join(OUT, "index.html"), "utf8");
const refs = [...html.matchAll(/(?:src|href)="([^"]+)"/g)].map((m) => m[1]);
if (!refs.length) fail("index.html references nothing");
for (const r of refs) if (!r.startsWith(BASE)) fail(`index.html reference ${r} is not under ${BASE}`);
if (/<style|style="/.test(html)) fail("inline style in index.html (CSP style-src 'self')");
if ([...html.matchAll(/<script(?![^>]*\bsrc=)[^>]*>/g)].length) fail("inline script in index.html (CSP script-src 'self')");
// The style nonce (ADR 0008): nginx's sub_filter replaces this placeholder with the response's
// $request_id, the value style-src names; without it the viewers' <style> tags are refused.
if ([...html.matchAll(/<meta name="sc-nonce" content="__CSP_NONCE__"/g)].length !== 1) fail("index.html must carry exactly one <meta name=\"sc-nonce\" content=\"__CSP_NONCE__\"> (security-headers.conf substitutes it)");

const TYPES = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".json": "application/json", ".svg": "image/svg+xml", ".woff2": "font/woff2", ".txt": "text/plain" };
const server = http.createServer((req, res) => {
  let p = decodeURIComponent(new URL(req.url, "http://x").pathname);
  if (p.startsWith(BASE)) p = `/${p.slice(BASE.length)}`; // nginx: rewrite ^/assets-control/(.*)$ /$1
  let file = path.join(OUT, p);
  if (!file.startsWith(OUT) || !fs.existsSync(file) || fs.statSync(file).isDirectory()) {
    if (p.startsWith("/assets/")) return res.writeHead(404).end();
    file = path.join(OUT, "index.html"); // try_files $uri /index.html
  }
  res.writeHead(200, { "Content-Type": TYPES[path.extname(file)] ?? "application/octet-stream" }).end(fs.readFileSync(file));
});
await new Promise((r) => server.listen(0, "127.0.0.1", r));
const origin = `http://127.0.0.1:${server.address().port}`;
const get = async (u) => {
  const r = await fetch(origin + u);
  return { status: r.status, type: r.headers.get("content-type") ?? "", body: await r.text() };
};
try {
  const checks = [BASE, `${BASE}config.json`, ...refs, `${BASE}graph?g=domain`, `${BASE}events/${encodeURIComponent("com.warehouse.wms.inventory-storage.stock.StockRelocated")}`];
  for (const u of checks) {
    const r = await get(u);
    if (r.status !== 200) fail(`${u} -> HTTP ${r.status}`);
  }
  const cfg = await get(`${BASE}config.json`);
  if (!cfg.type.includes("json") || !JSON.parse(cfg.body).apiBaseUrl) fail("config.json is not the runtime config");
  const deep = await get(`${BASE}events/com.warehouse.wms.x.y.Z`);
  if (!deep.body.includes('id="root"')) fail("deep link with dots did not fall back to index.html");
  // every lazily imported chunk must resolve under the prefix too
  const js = fs.readdirSync(path.join(OUT, "assets")).filter((f) => f.endsWith(".js"));
  for (const f of js) {
    const r = await get(`${BASE}assets/${f}`);
    if (r.status !== 200) fail(`chunk ${f} -> HTTP ${r.status}`);
  }
  const entry = fs.readFileSync(path.join(OUT, "assets", js.find((f) => f.startsWith("index-"))), "utf8");
  if (!entry.includes(BASE)) fail(`entry chunk does not carry the base ${BASE} (router basename / config.json URL)`);
  console.log(`verify-base: OK — ${checks.length + js.length} requests under ${BASE} answered, deep links fall back, no inline script/style`);
} finally {
  server.close();
  fs.rmSync(OUT, { recursive: true, force: true });
}
