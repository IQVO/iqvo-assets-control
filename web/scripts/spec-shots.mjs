#!/usr/bin/env node
// Visual + CSP QA of the specification pages (ADR 0008): the system page's header links and every viewer (Redoc, AsyncAPI, MCP,
// A2A) of one system at 1920 / 1440 / 1024 / 390 CSS px, served by the production nginx config
// (web/nginx.conf + security-headers.conf, per-response style nonce). Reports console errors,
// CSP violations (securitypolicyviolation events) and horizontal overflow, and fails on any.
//
//   BASE_URL=http://localhost:8097/assets-control OUT=shots SYSTEM=inventory-storage node scripts/spec-shots.mjs
import fs from "node:fs";
import path from "node:path";
import { chromium } from "playwright";

const BASE = (process.env.BASE_URL ?? "http://localhost:8097/assets-control").replace(/\/$/, "");
const OUT = path.resolve(process.env.OUT ?? "shots");
const SYSTEM = process.env.SYSTEM ?? "inventory-storage";
const WIDTHS = (process.env.WIDTHS ?? "1920,1440,1024,390").split(",").map(Number);
const HEIGHT = { 1920: 1080, 1440: 900, 1024: 768, 390: 844 };
const PAGES = [
  ["overview", ".rhead .spectabs a[aria-current=page]"],
  ["openapi", ".viewer--redoc .api-content, .viewer--redoc [role=navigation]"],
  ["asyncapi", ".viewer--asyncapi #introduction, .viewer--asyncapi .aui-root"],
  ["mcp", ".prims .ptool"],
  ["agents", ".viewer--a2a .a2a-root"],
];

fs.mkdirSync(OUT, { recursive: true });
const browser = await chromium.launch({ executablePath: process.env.PW_EXECUTABLE || undefined });
let failures = 0;
const report = [];
for (const [page, ready] of PAGES) {
  for (const width of WIDTHS) {
    const ctx = await browser.newContext({ viewport: { width, height: HEIGHT[width] ?? 900 }, deviceScaleFactor: 1 });
    const p = await ctx.newPage();
    const errors = [];
    p.on("console", (m) => {
      if (m.type() === "error" || /Content Security Policy/i.test(m.text())) errors.push(`console.${m.type()}: ${m.text()}`);
    });
    p.on("pageerror", (e) => errors.push(`pageerror: ${e.message}`));
    await p.addInitScript(() => {
      window.__csp = [];
      document.addEventListener("securitypolicyviolation", (e) => window.__csp.push(`${e.violatedDirective} ${e.blockedURI || "inline"} ${e.sourceFile}:${e.lineNumber}`));
    });
    const res = await p.goto(`${BASE}/systems/${SYSTEM}${page === "overview" ? "" : `/${page}`}`, { waitUntil: "networkidle" });
    const header = res?.headers()["content-security-policy"] ?? "";
    let rendered = true;
    try {
      await p.waitForSelector(ready, { timeout: 20000 });
    } catch {
      rendered = false;
    }
    await p.waitForTimeout(800);
    const nonce = await p.evaluate(() => document.querySelector('meta[name="sc-nonce"]')?.getAttribute("content") ?? "");
    const csp = await p.evaluate(() => window.__csp);
    const overflow = await p.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
    const styles = await p.evaluate(() => [...document.querySelectorAll("style")].map((s) => (s.nonce ? "nonce" : "none")));
    const file = path.join(OUT, `${page}-${width}.png`);
    await p.screenshot({ path: file });
    const ok = rendered && !errors.length && !csp.length && overflow <= 1 && header.includes(`'nonce-${nonce}'`);
    if (!ok) failures++;
    report.push({ page, width, file, rendered, nonceInHeader: header.includes(`'nonce-${nonce}'`), styleTags: styles.length, styleTagsWithoutNonce: styles.filter((s) => s === "none").length, overflow, csp, errors });
    await ctx.close();
  }
}
await browser.close();
fs.writeFileSync(path.join(OUT, "spec-shots.json"), JSON.stringify(report, null, 2));
for (const r of report) {
  console.log(`${r.rendered && !r.csp.length && !r.errors.length && r.overflow <= 1 ? "ok  " : "FAIL"} ${r.page.padEnd(9)} ${String(r.width).padStart(4)}  styles=${r.styleTags} (no nonce: ${r.styleTagsWithoutNonce}) overflow=${r.overflow} nonce-in-header=${r.nonceInHeader}`);
  for (const c of r.csp) console.log(`       csp: ${c}`);
  for (const e of r.errors) console.log(`       ${e.slice(0, 300)}`);
}
process.exit(failures ? 1 : 0);
