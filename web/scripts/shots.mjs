#!/usr/bin/env node
// Visual QA: screenshots every screen at 1440 / 1024 / 390 CSS px with
// Playwright's Chromium and reports horizontal overflow, console errors and
// CSP violations.
//
//   BASE_URL=http://localhost:5181 OUT=../shots [PW_EXECUTABLE=<chromium>] node scripts/shots.mjs [filter]
//
// Run against `npm run preview:mock` (production-like bundle + the production
// CSP header + mock API) or `npm run dev:mock`.
import fs from "node:fs";
import path from "node:path";
import { chromium } from "playwright";

const BASE = (process.env.BASE_URL ?? "http://localhost:5181").replace(/\/$/, "");
const OUT = path.resolve(process.env.OUT ?? "shots");
const filter = process.argv[2];
const WIDTHS = (process.env.WIDTHS ?? "1440,1024,390").split(",").map(Number);
const HEIGHT = { 1440: 900, 1024: 768, 390: 844 };

const ROUTES = [
  ["overview", "/"],
  ["graph-application", "/graph"],
  ["graph-domain", "/graph?g=domain"],
  ["graph-event", "/graph?g=event&domains=wms"],
  ["graph-focus", "/graph?focus=inventory-storage&depth=1&sel=inventory-storage&labels=1"],
  ["graph-find", "/graph?find=inbound%20%3E%3D%205&rank=1&hide=kind%20%3D%20platform"],
  ["applications", "/applications"],
  ["application-detail", "/applications/warehouse-planning"],
  ["application-relations", "/applications/warehouse-planning#inbound"],
  ["events", "/events?q=Stock"],
  ["event-detail", `/events/${encodeURIComponent("com.warehouse.wms.inventory-storage.stock.StockRelocated")}`],
  ["domains", "/domains"],
  ["domain-detail", "/domains/wes"],
  ["impact", `/impact?target=${encodeURIComponent("application:product-master")}&depth=3`],
  ["findings", "/findings"],
  ["snapshots", "/snapshots"],
  ["search", "/applications"],
  ["empty", "/?mock=empty"],
  ["error", "/applications?mock=error"],
];

fs.mkdirSync(OUT, { recursive: true });
const browser = await chromium.launch(process.env.PW_EXECUTABLE ? { executablePath: process.env.PW_EXECUTABLE } : {});
const report = [];
for (const width of WIDTHS) {
  const ctx = await browser.newContext({ viewport: { width, height: HEIGHT[width] ?? 900 }, deviceScaleFactor: 1, reducedMotion: "reduce" });
  for (const [name, route] of ROUTES) {
    if (filter && !name.includes(filter)) continue;
    const page = await ctx.newPage();
    const problems = [];
    page.on("console", (m) => {
      if (m.type() === "error" || /Content Security Policy|Refused to/.test(m.text())) problems.push(m.text().slice(0, 300));
    });
    page.on("pageerror", (e) => problems.push(`pageerror: ${e.message}`));
    // reset mock scenario per page (it sticks in sessionStorage)
    const url = `${BASE}${route.includes("mock=") ? route : `${route}${route.includes("?") ? "&" : "?"}mock=normal`}`;
    await page.goto(url, { waitUntil: "networkidle" });
    await page.waitForTimeout(name.startsWith("graph") ? 2500 : 600);
    if (name === "search") {
      await page.keyboard.press("/");
      await page.keyboard.type("inventory");
      await page.waitForTimeout(700);
    }
    if (name === "application-relations") {
      await page.getByRole("tab", { name: /Depended on by/ }).click();
      await page.waitForTimeout(300);
    }
    const m = await page.evaluate(() => ({ sw: document.documentElement.scrollWidth, cw: document.documentElement.clientWidth, h: document.documentElement.scrollHeight }));
    const file = path.join(OUT, `${name}-${width}.png`);
    await page.screenshot({ path: file, fullPage: !name.startsWith("graph") && name !== "search" });
    report.push({ name, width, overflow: m.sw > m.cw ? m.sw - m.cw : 0, problems, file });
    await page.close();
  }
  await ctx.close();
}
await browser.close();
for (const r of report) console.log(`${r.overflow ? "OVERFLOW " + r.overflow + "px " : ""}${r.problems.length ? "PROBLEMS " : ""}${r.name}@${r.width} ${r.problems.join(" | ")}`);
fs.writeFileSync(path.join(OUT, "report.json"), JSON.stringify(report, null, 1));
