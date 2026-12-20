#!/usr/bin/env node
// Real-browser UI tests (Playwright Chromium): every screen, on a fresh load AND by in-app navigation,
// must render its content with no error boundary, no console error, no CSP violation and no failed
// (>= 400) request; plus the STALE-RELEASE scenario (a lazy chunk vanishes under an open tab).
//
//   npm run build:mock && npm run e2e
//       serves dist-mock (MSW over the recorded fixtures) the way the image's nginx does: SPA fallback,
//       index.html no-store, the production CSP with a per-response style nonce, /assets/ 404s.
//   E2E_BASE_URL=http://localhost:8088/assets-control/ npm run e2e
//       the same route checks against a running stack (read-only; the stale-release scenario needs
//       the served directory, so it runs only in mock mode).
//
// Env: E2E_DIST (default dist-mock), E2E_CONCURRENCY (fresh-load pages in parallel, default 4),
// E2E_ONLY (comma-separated route-name filters), PW_EXECUTABLE (a Chromium binary).
import { randomBytes } from "node:crypto";
import fs from "node:fs";
import http from "node:http";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { chromium } from "playwright";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const LIVE = process.env.E2E_BASE_URL;
const CONCURRENCY = Number(process.env.E2E_CONCURRENCY ?? 4);
const ONLY = (process.env.E2E_ONLY ?? "").split(",").filter(Boolean);
const TIMEOUT = Number(process.env.E2E_TIMEOUT ?? 45_000);
const enc = encodeURIComponent;
const EVENT = "com.retailnetwork.logistics.node-topology.node.NodeRegistered";
const PRODUCT_CLASSIFIED = "com.warehouse.wms.product-master.product.ProductClassified";
const t0 = Date.now();

/** The Ask panel is open on its briefing, with no problem answer. */
async function askReady(page) {
  await page.locator(".askpanel .brief").first().waitFor({ timeout: TIMEOUT });
  const problems = await page.locator(".askpanel .aproblem").allInnerTexts();
  assert(!problems.length, `ask panel problem: ${problems.join(" | ").slice(0, 160)}`);
  assert(await page.getByRole("dialog", { name: /./ }).locator(".askchip").count(), "ask panel: no question chips");
}

// ---------- routes ----------
// [name, path, check]: check is a CSS selector that must match inside <main> once the page is ready
// (the key content of the screen), or a function(page) for the few that need more.
const SPEC_PAGES = ["openapi", "asyncapi", "mcp", "agents"];
const VIEWER = { openapi: ".viewer--redoc .api-content", asyncapi: ".viewer--asyncapi #introduction", mcp: ".docpanel .pcard", agents: ".viewer--a2a" };
// Which system renders which specification page; every other spec page must show the empty state.
const RENDERED = LIVE
  ? { "exception-management": SPEC_PAGES, "facility-layout": SPEC_PAGES, checkout: ["openapi", "asyncapi"] }
  : { "inventory-storage": SPEC_PAGES };
const SPEC_SYSTEMS = LIVE ? ["exception-management", "facility-layout", "checkout", "landing-page"] : ["inventory-storage", "exception-management", "facility-layout", "landing-page"];

const ROUTES = [
  ["overview", "/", ".hero h1"],
  ["graph", "/graph", "canvas"],
  ["graph-services", "/graph?lens=services", "canvas"],
  ["graph-service-containers", `/graph?lens=services&focus=${enc("service:facility-layout")}&cx=facility-layout`, "canvas"],
  ["domains", "/domains", "table, .card"],
  ["domain", "/domains/wms", ".rpage"],
  ["systems", "/systems", "table"],
  ["system", "/systems/facility-layout", "nav.spectabs"],
  ...SPEC_SYSTEMS.flatMap((s) => SPEC_PAGES.map((p) => [`spec-${s}-${p}`, `/systems/${s}/${p}`, (RENDERED[s] ?? []).includes(p) ? VIEWER[p] : ".spec-empty"])),
  ["services", "/services", "table"],
  ["service", "/services/facility-layout", ".rpage"],
  ["service-legacy-id", "/services/facility-layout-api", async (page) => assert(new URL(page.url()).pathname.endsWith("/services/facility-layout"), `old id landed on ${page.url()}`)],
  ["containers", "/containers", "table"],
  ["container", "/containers/facility-layout-agents", ".rpage"],
  ["events", "/events", "table"],
  ["event", `/events/${enc(EVENT)}`, ".rpage"],
  ["commands", "/commands", "table"],
  ["command", "/commands/amr-fleet-control-api-cancelLeg", ".rpage"],
  ["queries", "/queries", "table"],
  ["query", "/queries/amr-fleet-control-a2a-get_fleet", ".rpage"],
  ["channels", "/channels", "table"],
  ["channel", "/channels/amrFleetControlEvents", ".rpage"],
  ["flows", "/flows", "table, .card"],
  ["flow", "/flows/problem-solve-intake", ".rpage"],
  ["entities", "/entities", "table"],
  ["entity", `/entities/${enc("amr-fleet-control.fleet")}`, ".rpage"],
  ["owners", "/owners", "table, .card"],
  ["owner", "/owners/claudioed", ".rpage"],
  ["decisions", "/decisions", ".dtbl"],
  ["decision", "/decisions/inventory-storage%3A0003", ".md h3"],
  ["system-decisions", "/systems/inventory-storage/decisions", ".dtbl"],
  ["journeys", "/journeys", ".jgrid"],
  ["journey", "/journeys/customer-return", ".jstory .jlink"],
  ["impact", `/impact?target=${enc("system:inventory-storage")}&depth=3`, "table, .card"],
  ["findings", "/findings", ".codes"],
  ["snapshots", "/snapshots", "table"],
  ["agents", "/agents", ".agrid .reach--ok"],
  ["agent", "/agents/amr-fleet-control", ".skills .skill"],
  // the Ask panel (ADR 0015): the registry agent's briefing over A2A, outside <main> (a dialog)
  ["ask-system", `/systems/product-master?ask=${enc("system:product-master")}`, askReady],
  ["ask-message", `/events/${enc(PRODUCT_CLASSIFIED)}?ask=${enc(`event:${PRODUCT_CLASSIFIED}`)}`, askReady],
  ["ask-list-row", `/systems?ask=${enc("system:inbound-receiving")}`, askReady],
  ["not-found", "/no-such-page", ".notfound"],
].filter(([name]) => !ONLY.length || ONLY.some((f) => name.includes(f)));

function assert(ok, msg) {
  if (!ok) throw new Error(msg);
}

// ---------- the server (mock mode): nginx.conf + security-headers.conf, on a copy of the build ----------
const TYPES = { ".html": "text/html; charset=utf-8", ".js": "text/javascript", ".css": "text/css", ".json": "application/json", ".svg": "image/svg+xml", ".woff2": "font/woff2", ".txt": "text/plain" };
const csp = (nonce) => `default-src 'self'; img-src 'self' data:; style-src 'self' 'nonce-${nonce}'; script-src 'self'; connect-src 'self'; font-src 'self'; frame-ancestors 'none'`;

function serve(dir) {
  const hooks = { onDocument: () => {} };
  const counts = { documents: 0 };
  const server = http.createServer((req, res) => {
    const p = decodeURIComponent(new URL(req.url, "http://x").pathname);
    const nonce = randomBytes(16).toString("hex");
    const headers = { "Content-Security-Policy": csp(nonce), "X-Content-Type-Options": "nosniff" };
    let file = path.join(dir, p);
    const exists = file.startsWith(dir) && fs.existsSync(file) && fs.statSync(file).isFile();
    if (p.startsWith("/assets/")) {
      if (!exists) return res.writeHead(404, headers).end();
      return res.writeHead(200, { ...headers, "Content-Type": TYPES[path.extname(file)] ?? "application/octet-stream", "Cache-Control": "public, max-age=31536000, immutable" }).end(fs.readFileSync(file));
    }
    if (!exists || p === "/" || p === "/index.html") {
      counts.documents++;
      hooks.onDocument();
      file = path.join(dir, "index.html");
      const html = fs.readFileSync(file, "utf8").replaceAll("__CSP_NONCE__", nonce);
      return res.writeHead(200, { ...headers, "Content-Type": TYPES[".html"], "Cache-Control": "no-store" }).end(html);
    }
    res.writeHead(200, { ...headers, "Content-Type": TYPES[path.extname(file)] ?? "application/octet-stream", "Cache-Control": "no-cache" }).end(fs.readFileSync(file));
  });
  return { server, hooks, counts };
}

// ---------- page checks ----------
const ERROR_TEXT = /Unexpected Application Error|Hey developer|This page could not be shown|A new version of Assets Control is available|The app could not start/;

// The Agent console probes every agent's card (ADR 0014): an agent this deployment does not run answers 404 at
// the edge by design ("not in this deployment"), and the browser logs that 404 as a console error.
const AGENT_PROBE = /\/api\/a2a\/[^/?#]+\/\.well-known\/agent-card\.json$/;
const isAgentProbe = (url = "") => AGENT_PROBE.test(url);

function watch(page, allow = () => false) {
  const problems = [];
  // requests in flight (documents, scripts, API calls): a page is settled when none is pending
  const pending = new Set();
  page.on("request", (r) => pending.add(r));
  page.on("requestfinished", (r) => pending.delete(r));
  page.on("requestfailed", (r) => pending.delete(r));
  problems.pending = pending;
  page.on("console", (m) => {
    const t = m.text();
    if (/^Failed to load resource/.test(t) && isAgentProbe(m.location()?.url)) return;
    if ((m.type() === "error" || /Content Security Policy|Refused to/.test(t)) && !allow(t)) problems.push(`console: ${t.slice(0, 240)}`);
  });
  page.on("pageerror", (e) => problems.push(`pageerror: ${e.message.slice(0, 240)}`));
  page.on("response", (r) => {
    if (r.status() === 404 && isAgentProbe(r.url())) return;
    if (r.status() >= 400 && !allow(r.url())) problems.push(`HTTP ${r.status()} ${r.url()}`);
  });
  page.on("requestfailed", (r) => {
    const f = r.failure()?.errorText ?? "";
    if (!/ERR_ABORTED/.test(f) && !allow(r.url())) problems.push(`request failed ${f} ${r.url()}`);
  });
  return problems;
}

const INIT = () => {
  window.__e2eCsp = [];
  document.addEventListener("securitypolicyviolation", (e) => window.__e2eCsp.push(`${e.violatedDirective} ${e.blockedURI}`));
};

// Ready = <main> has a heading, nothing is loading, every graph canvas has laid out.
async function ready(page) {
  await page.waitForFunction(
    () =>
      !!document.querySelector("main h1, main h2") &&
      !document.querySelector("main .loading, main .gspin, main .sk, main .skt") &&
      ![...document.querySelectorAll('[role="application"]')].some((c) => c.getAttribute("aria-busy") === "true") ||
      /Unexpected Application Error|A new version of Assets Control is available/.test(document.body.innerText),
    null,
    { timeout: TIMEOUT, polling: 100 },
  );
}

// Settled = no request in flight for 300 ms (the route's chunks and API calls are done).
async function settle(page, pending) {
  const until = Date.now() + TIMEOUT;
  let quietSince = Date.now();
  while (Date.now() < until) {
    if (pending.size) quietSince = Date.now();
    else if (Date.now() - quietSince >= 300) return;
    await page.waitForTimeout(50);
  }
}

async function verify(page, problems, check, expectH1) {
  try {
    await settle(page, problems.pending);
    await ready(page);
    // in-app navigation: the new screen, not the previous one still on screen, must be there
    if (expectH1) await page.waitForFunction((t) => document.querySelector("main h1")?.textContent?.trim() === t, expectH1, { timeout: TIMEOUT, polling: 100 });
  } catch {
    problems.push(`not ready${expectH1 ? ` (expected h1 "${expectH1}")` : ""} after ${TIMEOUT / 1000} s (h1: ${await page.locator("main h1, main h2").first().textContent({ timeout: 500 }).catch(() => "none")})`);
  }
  const body = await page.locator("body").innerText().catch(() => "");
  const bad = body.match(ERROR_TEXT);
  if (bad) problems.push(`error boundary: "${bad[0]}"`);
  if (await page.locator("main [role=alert]").count()) problems.push(`alert in main: ${(await page.locator("main [role=alert]").first().innerText()).slice(0, 160).replace(/\s+/g, " ")}`);
  if (!(await page.locator("nav.nav").count())) problems.push("the shell's navigation is missing");
  if (typeof check === "function") {
    await check(page).catch((e) => problems.push(e.message));
  } else if (check) {
    await page
      .locator(`main :is(${check})`)
      .first()
      .waitFor({ state: "attached", timeout: 15_000 })
      .catch(() => problems.push(`key content missing: main :is(${check})`));
  }
  const violations = await page.evaluate(() => window.__e2eCsp ?? []).catch(() => []);
  for (const v of violations) problems.push(`CSP violation: ${v}`);
  return (await page.evaluate(() => document.querySelector("main h1")?.textContent ?? "").catch(() => "")).trim();
}

// ---------- run ----------
let tmp;
let srv;
let base = LIVE;
if (!LIVE) {
  const dist = path.resolve(ROOT, process.env.E2E_DIST ?? "dist-mock");
  if (!fs.existsSync(path.join(dist, "index.html"))) {
    console.error(`e2e: ${dist} has no build; run \`npm run build:mock\` first`);
    process.exit(2);
  }
  tmp = fs.mkdtempSync(path.join(os.tmpdir(), "iac-e2e-"));
  fs.cpSync(dist, tmp, { recursive: true });
  srv = serve(tmp);
  await new Promise((r) => srv.server.listen(0, "127.0.0.1", r));
  base = `http://127.0.0.1:${srv.server.address().port}/`;
}
base = base.endsWith("/") ? base : `${base}/`;
const url = (p) => new URL(p.replace(/^\//, ""), base).href;
const appPath = (p) => new URL(base).pathname.replace(/\/$/, "") + p; // a route under the router basename

const browser = await chromium.launch(process.env.PW_EXECUTABLE ? { executablePath: process.env.PW_EXECUTABLE } : {});
const newContext = async () => {
  const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 }, reducedMotion: "reduce" });
  await ctx.addInitScript(INIT);
  return ctx;
};
const results = [];
let failed = 0;
const record = (suite, name, route, problems, h1, ms) => {
  results.push({ suite, name, route, ok: !problems.length, h1, ms, problems });
  if (problems.length) failed++;
  console.log(`${problems.length ? "FAIL" : "ok  "} ${suite.padEnd(6)} ${name.padEnd(34)} ${String(ms).padStart(6)}ms  ${h1.slice(0, 40)}${problems.length ? `\n       ${problems.join("\n       ")}` : ""}`);
};

try {
  // 1. fresh load: every route in its own tab
  const ctx = await newContext();
  const queue = [...ROUTES];
  await Promise.all(
    Array.from({ length: CONCURRENCY }, async () => {
      for (let r = queue.shift(); r; r = queue.shift()) {
        const [name, route, check] = r;
        const page = await ctx.newPage();
        const problems = watch(page);
        const s = Date.now();
        await page.goto(url(route), { waitUntil: "domcontentloaded", timeout: TIMEOUT }).catch((e) => problems.push(`goto: ${e.message.split("\n")[0]}`));
        const h1 = await verify(page, problems, check);
        record("fresh", name, route, problems, h1, Date.now() - s);
        await page.close();
      }
    }),
  );
  await ctx.close();

  // 2. in-app navigation: ONE document; a visible link to the route is clicked when there is one
  // (sidebar, spec tabs), otherwise the router is driven through history (what Back/Forward does)
  {
    const nctx = await newContext();
    const page = await nctx.newPage();
    const problems = watch(page);
    await page.goto(url("/"), { waitUntil: "domcontentloaded", timeout: TIMEOUT });
    await verify(page, problems, ".hero h1");
    await page.evaluate(() => (window.__e2eDocument = "kept"));
    if (problems.length) record("nav", "boot", "/", problems.splice(0), "", 0);
    for (const [name, route, check] of ROUTES) {
      const s = Date.now();
      const target = appPath(route);
      const link = page.locator(`a[href="${target}"]:visible, a[href="${target.replace(/(.)\/$/, "$1")}"]:visible`).first();
      if (await link.count()) await link.click();
      else await page.evaluate((to) => (history.pushState({}, "", to), dispatchEvent(new PopStateEvent("popstate", { state: history.state }))), target);
      const fresh = results.find((r) => r.suite === "fresh" && r.name === name && r.ok);
      const h1 = await verify(page, problems, check, fresh?.h1);
      if (typeof check !== "function" && new URL(page.url()).pathname.replace(/\/$/, "") !== target.split("?")[0].replace(/\/$/, "")) problems.push(`landed on ${page.url()}`);
      if ((await page.evaluate(() => window.__e2eDocument).catch(() => undefined)) !== "kept") {
        problems.push("the document reloaded (not an in-app navigation)");
        await page.evaluate(() => (window.__e2eDocument = "kept")).catch(() => {});
      }
      record("nav", name, route, problems.splice(0), h1, Date.now() - s);
    }
    // search: "/" opens the dialog, typing finds resources, Enter opens the first hit in the app
    {
      const s = Date.now();
      await page.keyboard.press("Escape");
      await page.locator("body").click({ position: { x: 5, y: 5 } }).catch(() => {});
      await page.keyboard.press("/");
      const dialog = page.getByRole("dialog", { name: "Search the catalog" });
      await dialog.waitFor({ timeout: 10_000 }).catch(() => problems.push("'/' did not open the search dialog"));
      await page.keyboard.type("facility layout");
      const hit = dialog.getByRole("option").first();
      await hit.waitFor({ timeout: 15_000 }).catch(() => problems.push("search found nothing for 'facility layout'"));
      const label = ((await hit.textContent().catch(() => "")) ?? "").trim();
      await page.keyboard.press("Enter");
      await dialog.waitFor({ state: "detached", timeout: 10_000 }).catch(() => problems.push("Enter did not open the hit"));
      const h1 = await verify(page, problems, ".rpage");
      if (!/facility/i.test(page.url())) problems.push(`search hit "${label}" opened ${page.url()}`);
      if ((await page.evaluate(() => window.__e2eDocument).catch(() => undefined)) !== "kept") problems.push("the document reloaded (not an in-app navigation)");
      record("nav", "search", "/ (search dialog)", problems.splice(0), h1, Date.now() - s);
    }
    await nctx.close();
  }

  // 3. stale release (mock only): a lazy chunk the open tab still references disappears
  if (!LIVE) {
    const assets = path.join(tmp, "assets");
    const chunk = fs.readdirSync(assets).find((f) => /^SystemSpecs-.*\.js$/.test(f));
    assert(chunk, "no SystemSpecs-*.js chunk in the build");
    const hidden = path.join(tmp, `${chunk}.gone`);
    const hide = () => fs.renameSync(path.join(assets, chunk), hidden);
    const restore = () => fs.existsSync(hidden) && fs.renameSync(hidden, path.join(assets, chunk));
    const expected = (u) => u.includes(chunk) || /Failed to fetch dynamically imported module|404 \(Not Found\)/.test(u);
    const SPEC = "/systems/inventory-storage/openapi";

    const openStale = async () => {
      const sctx = await newContext();
      const page = await sctx.newPage();
      const problems = watch(page, expected);
      await page.goto(url("/systems/inventory-storage"), { waitUntil: "domcontentloaded", timeout: TIMEOUT });
      await verify(page, problems, "nav.spectabs");
      const loaded = await page.evaluate((c) => performance.getEntriesByType("resource").some((e) => e.name.includes(c)), chunk);
      assert(!loaded, "the spec chunk was loaded before the spec page was opened");
      return { sctx, page, problems, docs: srv.counts.documents };
    };
    // a missing reload is a test failure, not a crash: record it and go on checking what is on screen
    const clickExpectingReload = async (page, locator, problems, what) => {
      const loaded = page.waitForEvent("load", { timeout: 15_000 }).then(() => true, () => false);
      await locator.click();
      if (!(await loaded)) problems.push(what);
    };
    const reloadKey = (page) => page.evaluate(() => sessionStorage.getItem("iac:stale-chunk-reload"));

    // 3a. the release is out: the tab reloads ONCE and renders the spec page from the new bundle
    {
      const s = Date.now();
      const { sctx, page, problems, docs } = await openStale();
      hide();
      srv.hooks.onDocument = restore; // the reload's index.html is the new release, whose chunks exist
      await clickExpectingReload(page, page.locator(`nav.spectabs a[href="${appPath(SPEC)}"]`), problems, "opening the spec page did not reload the tab");
      const h1 = await verify(page, problems, VIEWER.openapi);
      await page.waitForTimeout(1500);
      if (srv.counts.documents - docs !== 1) problems.push(`expected exactly one reload, got ${srv.counts.documents - docs}`);
      if (!(await reloadKey(page))) problems.push("sessionStorage iac:stale-chunk-reload was not recorded");
      if (!new URL(page.url()).pathname.endsWith(SPEC)) problems.push(`landed on ${page.url()}`);
      record("stale", "reload-once-then-renders", SPEC, problems, h1, Date.now() - s);
      srv.hooks.onDocument = () => {};
      restore();
      await sctx.close();
    }

    // 3b. the chunk stays missing: one reload, then the in-shell panel with a Reload button, no loop
    {
      const s = Date.now();
      const { sctx, page, problems, docs } = await openStale();
      hide();
      await clickExpectingReload(page, page.locator(`nav.spectabs a[href="${appPath(SPEC)}"]`), problems, "opening the spec page did not reload the tab");
      const panel = page.getByRole("heading", { name: "A new version of Assets Control is available" });
      await panel.waitFor({ timeout: TIMEOUT }).catch(() => problems.push("the 'new version' panel did not appear"));
      await page.waitForTimeout(3000); // a loop would reload again within this window
      if (srv.counts.documents - docs !== 1) problems.push(`expected exactly one automatic reload, got ${srv.counts.documents - docs}`);
      const text = await page.locator("body").innerText();
      if (/Unexpected Application Error|Hey developer/.test(text)) problems.push("React Router's developer error page");
      if (!(await page.locator("main").getByRole("button", { name: "Reload" }).count())) problems.push("no Reload button");
      if (!(await page.locator("nav.nav").count())) problems.push("the panel is not inside the shell");
      if (!(await reloadKey(page))) problems.push("sessionStorage iac:stale-chunk-reload was not recorded");
      // the button reloads once more (the user asked), still no loop
      const before = srv.counts.documents;
      if (await page.locator("main").getByRole("button", { name: "Reload" }).count()) await clickExpectingReload(page, page.locator("main").getByRole("button", { name: "Reload" }), problems, "the Reload button did not reload");
      await panel.waitFor({ timeout: TIMEOUT }).catch(() => problems.push("the panel did not come back after Reload"));
      await page.waitForTimeout(2000);
      if (srv.counts.documents - before !== 1) problems.push(`Reload button: expected one document load, got ${srv.counts.documents - before}`);
      record("stale", "missing-chunk-shows-panel", SPEC, problems, "", Date.now() - s);
      restore();
      await sctx.close();
    }
  }
} finally {
  await browser.close();
  srv?.server.close();
  if (tmp) fs.rmSync(tmp, { recursive: true, force: true });
}

const out = process.env.E2E_REPORT;
if (out) fs.writeFileSync(out, JSON.stringify(results, null, 1));
const secs = ((Date.now() - t0) / 1000).toFixed(1);
console.log(`e2e: ${results.length - failed}/${results.length} passed in ${secs} s against ${LIVE ?? "dist-mock"}`);
process.exit(failed ? 1 : 0);
