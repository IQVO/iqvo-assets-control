#!/usr/bin/env node
// Graph responsiveness check: opens architecture-graph views in Chromium,
// records every main-thread long task (PerformanceObserver "longtask") from
// navigation until the canvas is laid out and has finished animating, and
// optionally screenshots each view. Fails (exit 1) when a long task exceeds
// MAX_LONG_TASK_MS (default 200).
//
//   BASE_URL=http://localhost:5190 [MODE=live|mock] [WIDTHS=1920,1440] [OUT=dir] [PROFILE=1] [GPU=0] [REDUCED=1] node scripts/graph-perf.mjs [filter]
//
// MODE=mock appends ?mock=normal (run against `npm run dev:mock` / `preview:mock`).
// PROFILE=1 also writes a V8 CPU profile per view (<OUT>/<name>.cpuprofile)
// with the 15 hottest self-time functions printed, to root-cause a slow view.
import fs from "node:fs";
import path from "node:path";
import { chromium } from "playwright";

const BASE = (process.env.BASE_URL ?? "http://localhost:5190").replace(/\/$/, "");
const MOCK = (process.env.MODE ?? "live") === "mock";
const OUT = path.resolve(process.env.OUT ?? "perf");
const WIDTHS = (process.env.WIDTHS ?? "1920").split(",").map(Number);
const HEIGHT = { 1920: 1080, 1440: 900, 1024: 768, 390: 844 };
const LIMIT = Number(process.env.MAX_LONG_TASK_MS ?? 200);
const PROFILE = process.env.PROFILE === "1";
const SHOTS = process.env.SHOTS !== "0";
const READY_MS = Number(process.env.READY_MS ?? 60000);
const enc = encodeURIComponent;
const filter = process.argv[2];

const ROUTES = [
  ["systems-1", "/graph"],
  ["systems-2", "/graph?detail=2"],
  ["systems-4", "/graph?detail=4"],
  ["systems-all", "/graph?detail=all"],
  ["domains-all", "/graph?lens=domains&detail=all"],
  ["services-all", "/graph?lens=services&detail=all"],
  // ADR 0009: every service expanded into its C4 containers
  ["services-containers", "/graph?lens=services&cx=all"],
  ["services-all-containers", "/graph?lens=services&detail=all&cx=all"],
  ["message-flow", "/graph?lens=message-flow"],
  ["teams-all", "/graph?lens=teams&detail=all"],
  ["all", "/graph?lens=all"],
  ["focus-1", `/graph?focus=${enc("system:inventory-storage")}`],
  ["focus-2", `/graph?focus=${enc("system:inventory-storage")}&depth=2`],
  ["focus-3", `/graph?focus=${enc("system:inventory-storage")}&depth=3`],
  ["focus-all-2", `/graph?lens=all&focus=${enc("system:inventory-storage")}&depth=2`],
  ["topology", "/graph?mode=topology"],
  ["topology-flow", "/graph?mode=topology&layout=dagre"],
  // one page, many changes: detail 1 -> 2 -> 4 -> All, the all lens, a focus, depth 2 and 3, clear
  ["walk", "/graph", "walk"],
];

const ready = (page) =>
  page.waitForFunction(
    () => {
      const c = document.querySelector('.gpage [role="application"]');
      return !!c && c.getAttribute("aria-busy") === "false" && !document.querySelector(".gpage .gspin");
    },
    null,
    { timeout: READY_MS, polling: 100 },
  );

/** In-page changes, each waited for (the canvas tweens from the previous picture). */
async function walk(page, steps) {
  const click = async (group, name) => {
    await page.getByRole("group", { name: group }).getByRole("button", { name, exact: true }).click();
    await page.waitForTimeout(150);
    await ready(page);
    await page.waitForTimeout(700);
    steps.push(`${group}=${name}`);
  };
  await click("Detail", "2");
  await click("Detail", "4");
  await click("Detail", "All");
  await page.getByRole("combobox", { name: "Lens" }).selectOption("all");
  await page.waitForTimeout(150);
  await ready(page);
  await page.waitForTimeout(700);
  steps.push("lens=all");
  await page.getByRole("combobox", { name: "Search and focus" }).fill("Inventory Storage");
  await page.getByRole("option", { name: /Inventory Storage/ }).first().click();
  await page.waitForTimeout(150);
  await ready(page);
  await page.waitForTimeout(900);
  steps.push("focus");
  await click("Depth", "2");
  await click("Depth", "3");
  await click("Rest of the graph", "Faded");
  await page.getByRole("button", { name: "Clear focus" }).click();
  await page.waitForTimeout(150);
  await ready(page);
  await page.waitForTimeout(900);
  steps.push("clear");
}

fs.mkdirSync(OUT, { recursive: true });
// GPU=1 (default): full Chromium in new headless mode, which renders WebGL on
// the real GPU (the old headless shell falls back to SwiftShader, a CPU
// rasteriser that turns GPU work into main-thread time). GPU=0: SwiftShader.
const GPU = process.env.GPU !== "0";
const browser = await chromium.launch({
  ...(process.env.PW_EXECUTABLE ? { executablePath: process.env.PW_EXECUTABLE } : GPU ? { channel: "chromium" } : {}),
  args: GPU ? ["--ignore-gpu-blocklist"] : ["--enable-unsafe-swiftshader", "--use-angle=swiftshader", "--ignore-gpu-blocklist"],
});
const report = [];
let failed = false;
for (const width of WIDTHS) {
  const ctx = await browser.newContext({ viewport: { width, height: HEIGHT[width] ?? 900 }, deviceScaleFactor: 1, reducedMotion: process.env.REDUCED === "1" ? "reduce" : "no-preference" });
  await ctx.addInitScript(() => {
    window.__long = [];
    try {
      new PerformanceObserver((l) => {
        for (const e of l.getEntries()) window.__long.push({ start: Math.round(e.startTime), ms: Math.round(e.duration) });
      }).observe({ type: "longtask", buffered: true });
    } catch {
      /* not supported */
    }
  });
  for (const [name, route, kind] of ROUTES) {
    if (filter ? !name.includes(filter) : kind === "walk" && process.env.WALK === "0") continue;
    const page = await ctx.newPage();
    const problems = [];
    page.on("console", (m) => {
      if (m.type() === "error" || /Content Security Policy|Refused to/.test(m.text())) problems.push(m.text().slice(0, 300));
    });
    page.on("pageerror", (e) => problems.push(`pageerror: ${e.message}`));
    let cdp;
    if (PROFILE) {
      cdp = await ctx.newCDPSession(page);
      await cdp.send("Profiler.enable");
      await cdp.send("Profiler.setSamplingInterval", { interval: 200 });
      await cdp.send("Profiler.start");
    }
    const url = `${BASE}${MOCK ? `${route}${route.includes("?") ? "&" : "?"}mock=normal` : route}`;
    const t0 = Date.now();
    let readyMs = -1;
    try {
      await page.goto(url, { waitUntil: "load", timeout: READY_MS });
      await ready(page);
      readyMs = Date.now() - t0;
      // let the tween and camera animation finish
      await page.waitForTimeout(1500);
      if (kind === "walk") {
        const steps = [];
        await walk(page, steps).catch((e) => problems.push(`walk stopped after ${steps.join(", ")}: ${String(e.message).split("\n")[0]}`));
      }
    } catch (e) {
      problems.push(`not ready: ${String(e.message).split("\n")[0]}`);
    }
    let longTasks = [];
    let drawn = null;
    try {
      longTasks = await page.evaluate(() => window.__long, null, { timeout: 15000 });
      drawn = await page.evaluate(() => document.querySelector(".gpage [role='application']")?.getAttribute("data-drawn"));
    } catch (e) {
      problems.push(`evaluate failed: ${String(e.message).split("\n")[0]}`);
    }
    if (PROFILE && cdp) {
      try {
        const { profile } = await cdp.send("Profiler.stop");
        fs.writeFileSync(path.join(OUT, `${name}-${width}.cpuprofile`), JSON.stringify(profile));
        const self = new Map();
        const dt = profile.timeDeltas;
        const byId = new Map(profile.nodes.map((n) => [n.id, n]));
        profile.samples.forEach((id, i) => {
          const n = byId.get(id);
          const k = `${n.callFrame.functionName || "(anon)"} ${n.callFrame.url.split("/").pop()}:${n.callFrame.lineNumber}`;
          self.set(k, (self.get(k) ?? 0) + (dt[i] ?? 0) / 1000);
        });
        const top = [...self.entries()].sort((a, b) => b[1] - a[1]).slice(0, 15);
        console.log(`-- ${name}@${width} hottest self time`);
        for (const [k, ms] of top) console.log(`   ${ms.toFixed(0).padStart(7)} ms  ${k}`);
      } catch (e) {
        problems.push(`profile failed: ${String(e.message).split("\n")[0]}`);
      }
    }
    const file = path.join(OUT, `${name}-${width}.png`);
    if (SHOTS) await page.screenshot({ path: file, timeout: 30000 }).catch((e) => problems.push(`screenshot failed: ${String(e.message).split("\n")[0]}`));
    const max = longTasks.reduce((m, t) => Math.max(m, t.ms), 0);
    const total = longTasks.reduce((s, t) => s + t.ms, 0);
    if (max > LIMIT || readyMs < 0) failed = true;
    report.push({ name, width, readyMs, drawn, longTasks: longTasks.length, maxLongTaskMs: max, totalLongTaskMs: total, problems, file: SHOTS ? file : undefined });
    await page.close().catch(() => {});
  }
  await ctx.close();
}
await browser.close();
for (const r of report) console.log(`${r.maxLongTaskMs > LIMIT ? "SLOW " : ""}${r.problems.length ? "PROBLEMS " : ""}${r.name}@${r.width} ready=${r.readyMs}ms drawn=${r.drawn} longtasks=${r.longTasks} max=${r.maxLongTaskMs}ms total=${r.totalLongTaskMs}ms ${r.problems.join(" | ")}`);
fs.writeFileSync(path.join(OUT, "perf.json"), JSON.stringify(report, null, 1));
process.exit(failed ? 1 : 0);
