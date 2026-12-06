#!/usr/bin/env node
// Visual QA: screenshots every screen at 1440 / 1024 / 390 (WIDTHS=1920,... adds the full-width bar) CSS px with
// Playwright's Chromium and reports horizontal overflow, console errors and
// CSP violations.
//
//   BASE_URL=http://localhost:5181 OUT=../shots MODE=mock [PW_EXECUTABLE=<chromium>] node scripts/shots.mjs [filter[,filter...]]
//
// MODE=mock (default) runs against `npm run preview:mock` / `dev:mock` and
// adds ?mock=normal; MODE=live against the real API (`npm run dev` with
// API_PROXY + API_STRIP, or the cluster).
import fs from "node:fs";
import path from "node:path";
import { chromium } from "playwright";

const BASE = (process.env.BASE_URL ?? "http://localhost:5181").replace(/\/$/, "");
const OUT = path.resolve(process.env.OUT ?? "shots");
const MOCK = (process.env.MODE ?? "mock") === "mock";
const filters = (process.argv[2] ?? "").split(",").filter(Boolean);
const WIDTHS = (process.env.WIDTHS ?? "1440,1024,390").split(",").map(Number);
const HEIGHT = { 1920: 1080, 1440: 900, 1024: 768, 390: 844 };
const enc = encodeURIComponent;
const EVENT = "com.retailnetwork.logistics.node-topology.node.NodeRegistered";
const PRODUCT_CLASSIFIED = "com.warehouse.wms.product-master.product.ProductClassified";

/** Runs the Ask panel's questions of an ask-* screen and waits for each answer. */
async function askFlow(page, name, problems) {
  const dlg = page.locator(".askpanel");
  const settle = async (n) => page.waitForFunction((k) => document.querySelectorAll(".askpanel .aturn").length >= k && !document.querySelector(".askpanel .aturn__a--pending"), n, { timeout: 20000 }).catch(() => problems.push(`ask: answer ${n} missing`));
  if (name === "ask-graph") {
    await page.locator(".here").getByRole("button", { name: /Ask the architecture agent/ }).click();
  }
  if (name === "ask-console") {
    await page.getByRole("button", { name: /explain_element/ }).click();
    await page.getByRole("button", { name: "Send" }).click();
    await page.locator(".turn__rich .brief").waitFor({ timeout: 15000 }).catch(() => problems.push("console: no rich answer"));
    return;
  }
  await settle(1);
  const chip = (label) => dlg.getByRole("button", { name: label, exact: true }).click();
  const pick = async (label, q, option) => {
    await chip(label);
    await dlg.locator(".askpick input").fill(q);
    await dlg.locator(".askpick [role=option]", { hasText: option }).first().click({ timeout: 10000 });
  };
  if (name === "ask-trace") {
    await pick("How is it connected to…?", "product master", "Product Master");
    await settle(2);
  } else if (name === "ask-integrate") {
    await pick("How would my system integrate with it?", "yard", "Yard Management");
    await settle(2);
  } else if (name === "ask-impact") {
    await chip("What breaks if it changes?");
    await settle(2);
  } else if (name === "ask-search") {
    await dlg.locator(".askfree input").fill("dock");
    await dlg.locator(".askfree button").click();
    await settle(2);
  }
  const bad = await dlg.locator(".aproblem").allInnerTexts();
  if (bad.length) problems.push(`ask: ${bad.join(" | ").slice(0, 200)}`);
  await page.waitForTimeout(400);
}

const ROUTES = [
  ["overview", "/"],
  ["graph-systems", "/graph"],
  ["graph-systems-detail2", "/graph?detail=2"],
  ["graph-domains", "/graph?lens=domains"],
  ["graph-services", "/graph?lens=services"],
  ["graph-services-containers", "/graph?lens=services&cx=all"],
  ["graph-service-containers-focus", `/graph?lens=services&focus=${enc("service:facility-layout")}&cx=facility-layout`],
  ["graph-service-containers-only", "/graph?lens=services&cx=facility-layout"],
  ["graph-message-flow", "/graph?lens=message-flow"],
  ["graph-teams", "/graph?lens=teams"],
  ["graph-all", "/graph?lens=all"],
  ["graph-focus", `/graph?focus=${enc("system:inventory-storage")}&depth=2`],
  ["graph-focus-event", `/graph?lens=message-flow&focus=${enc(`event:${EVENT}`)}`],
  ["graph-topology", "/graph?mode=topology"],
  ["domains", "/domains"],
  ["domain-detail", "/domains/wms"],
  ["systems", "/systems"],
  ["system-detail", "/systems/inventory-storage"],
  ["system-events", "/systems/warehouse-planning"],
  ["system-resources", "/systems/inventory-storage?tab=resources"],
  ["services", "/services"],
  ["service-detail", "/services/facility-layout"],
  ["service-legacy-url", "/services/facility-layout-api"],
  ["service-resources", "/services/facility-layout?tab=resources"],
  ["containers", "/containers"],
  ["container-detail", "/containers/facility-layout-agents"],
  ["system-containers", "/systems/facility-layout"],
  ["events", "/events"],
  ["event-detail", `/events/${enc(EVENT)}`],
  ["event-resources", `/events/${enc(EVENT)}?tab=resources`],
  ["commands", "/commands"],
  ["command-detail", "/commands/amr-fleet-control-api-cancelLeg"],
  ["queries", "/queries"],
  ["channels", "/channels"],
  ["channel-detail", "/channels/amrFleetControlEvents"],
  ["journeys", "/journeys"],
  ["journey-detail", "/journeys/warehouse-order-to-shipment"],
  ["journey-detail-broken", "/journeys/customer-return"],
  ["flows", "/flows"],
  ["flow-detail", "/flows/problem-solve-intake?group=system"],
  ["flow-detail-ungrouped", "/flows/problem-solve-intake"],
  ["flow-detail-chain", "/flows/trailer-movement?group=system"],
  ["flow-walk", "/flows/acknowledgement-and-inbound-observation"],
  ["entities", "/entities"],
  ["entity-detail", `/entities/${enc("amr-fleet-control.fleet")}`],
  ["owners", "/owners"],
  ["owner-detail", "/owners/claudioed"],
  ["impact", `/impact?target=${enc("system:inventory-storage")}&depth=3`],
  ["findings", "/findings"],
  ["snapshots", "/snapshots"],
  ["search", "/systems"],
  ["agents", "/agents"],
  ["agent-console", "/agents/iqvo-assets-control"],
  ...(MOCK ? [["agent-confirm", "/agents/fulfillment-execution"]] : []),
  // the Ask panel (ADR 0015); ask-* screens run their questions below
  ["ask-system", `/systems/product-master?ask=${enc("system:product-master")}`],
  ["ask-message", `/events/${enc(PRODUCT_CLASSIFIED)}?ask=${enc(`event:${PRODUCT_CLASSIFIED}`)}`],
  ["ask-trace", `/systems/pick-face-replenishment?ask=${enc("system:pick-face-replenishment")}`],
  ["ask-integrate", `/systems/inbound-receiving?ask=${enc("system:inbound-receiving")}`],
  ["ask-impact", `/systems?ask=${enc("system:product-master")}`],
  ["ask-search", `/systems?ask=${enc("system:checkout")}`],
  ["ask-graph", `/graph?focus=${enc("system:product-master")}`],
  ["ask-console", "/agents/iqvo-assets-control"],
  ...(MOCK ? [["empty", "/?mock=empty"], ["error", "/systems?mock=error"]] : []),
];

fs.mkdirSync(OUT, { recursive: true });
const browser = await chromium.launch(process.env.PW_EXECUTABLE ? { executablePath: process.env.PW_EXECUTABLE } : {});
const report = [];
for (const width of WIDTHS) {
  const ctx = await browser.newContext({ viewport: { width, height: HEIGHT[width] ?? 900 }, deviceScaleFactor: 1, reducedMotion: "reduce" });
  for (const [name, route] of ROUTES) {
    if (filters.length && !filters.some((f) => name.includes(f))) continue;
    const page = await ctx.newPage();
    const problems = [];
    page.on("console", (m) => {
      // the Agent console's probe of an agent this deployment does not run answers 404 by design (ADR 0014)
      if (/^Failed to load resource/.test(m.text()) && /\/api\/a2a\/[^/]+\/\.well-known\/agent-card\.json$/.test(m.location()?.url ?? "")) return;
      if (m.type() === "error" || /Content Security Policy|Refused to/.test(m.text())) problems.push(m.text().slice(0, 300));
    });
    page.on("pageerror", (e) => problems.push(`pageerror: ${e.message}`));
    const url = `${BASE}${!MOCK || route.includes("mock=") ? route : `${route}${route.includes("?") ? "&" : "?"}mock=normal`}`;
    const t0 = Date.now();
    await page.goto(url, { waitUntil: "networkidle", timeout: 60000 });
    // ready = the page has its heading, no loading skeleton or spinner, and every graph canvas laid out
    await page
      .waitForFunction(
        () => !!document.querySelector("main h1, main h2") && !document.querySelector(".gspin, .loading") && ![...document.querySelectorAll('[role="application"]')].some((c) => c.getAttribute("aria-busy") === "true"),
        null,
        { timeout: 60000 },
      )
      .catch(() => problems.push("still loading after 60 s"));
    await page.waitForTimeout(name.startsWith("graph") ? 600 : 300);
    const ms = Date.now() - t0;
    if (name === "search") {
      await page.keyboard.press("/");
      await page.keyboard.type("stock");
      await page.waitForTimeout(800);
    }
    if (name === "agent-console") {
      // one real exchange: send the first skill's example and wait for the answer
      await page.getByRole("button", { name: "Send" }).click();
      await page.locator(".turn__agent .turn__label").first().waitFor({ timeout: 15000 }).catch(() => problems.push("no answer"));
      await page.waitForFunction(() => !document.querySelector(".turn__agent")?.textContent?.includes("Waiting"), null, { timeout: 15000 }).catch(() => problems.push("still waiting"));
    }
    if (name === "agent-confirm") {
      await page.getByRole("button", { name: /complete_task/ }).click();
      await page.getByRole("button", { name: "Send" }).click();
      await page.getByRole("alertdialog").waitFor({ timeout: 5000 }).catch(() => problems.push("no confirmation"));
    }
    if (name.startsWith("ask-")) await askFlow(page, name, problems);
    if (name === "flow-walk") {
      await page.getByRole("button", { name: "Start" }).click();
      await page.getByRole("button", { name: "Next" }).click().catch(() => {});
      await page.waitForTimeout(500);
    }
    const m = await page.evaluate(() => ({ sw: document.documentElement.scrollWidth, cw: document.documentElement.clientWidth }));
    const file = path.join(OUT, `${name}-${width}.png`);
    await page.screenshot({ path: file, fullPage: !name.startsWith("graph") && name !== "search" && !name.startsWith("ask-") });
    report.push({ name, width, ms, at: new URL(page.url()).pathname, overflow: m.sw > m.cw ? m.sw - m.cw : 0, problems, file });
    await page.close();
  }
  await ctx.close();
}
await browser.close();
for (const r of report) console.log(`${r.overflow ? `OVERFLOW ${r.overflow}px ` : ""}${r.problems.length ? "PROBLEMS " : ""}${r.name}@${r.width} ${r.ms}ms ${r.at} ${r.problems.join(" | ")}`);
fs.writeFileSync(path.join(OUT, "report.json"), JSON.stringify(report, null, 1));
