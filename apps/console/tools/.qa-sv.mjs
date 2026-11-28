import { createRequire } from "node:module";
import { inspectView } from "./view-measure.mjs";
const { chromium } = createRequire(import.meta.url)(process.argv[2]);
const b = await chromium.launch({ headless: true, executablePath: process.argv[3] });
const p = await b.newPage();
const scenarios = ["loading","verified-zero","empty","not-received","unsupported","denied","stale","blocked","outcome-unknown","partial","error","revoked"];
let pass = 0, fail = 0;
for (const [lang, w] of [["en",1440],["ko",1440],["ar",1440],["en",320],["ko",320],["ar",320]]) {
  await p.setViewportSize({ width: w, height: 900 });
  for (const s of scenarios) {
    await p.goto(`http://127.0.0.1:8787/?lang=${lang}&review=1#/onboarding?lang=${lang}&review=1`); await p.waitForTimeout(500);
    const sel = p.locator("select").filter({ has: p.locator('option[value="error"]') }).first();
    if (!(await sel.count())) { console.log("no selector"); fail++; continue; }
    await sel.evaluate((e, v) => { const d = e.closest("details"); if (d) d.open = true; Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, "value").set.call(e, v); e.dispatchEvent(new Event("change", { bubbles: true })); }, s); await p.waitForTimeout(400);
    await p.evaluate(() => document.querySelectorAll("details").forEach((d) => { if (d.querySelector("option[value=error]")) d.open = false; }));
    const m = await p.evaluate(() => {
      const v = document.querySelector(".state-view") ?? document.querySelector(".planning-state");
      if (!v) return null;
      const c = getComputedStyle(v);
      return { kind: v.getAttribute("data-kind") ?? "plain", role: v.getAttribute("role"), title: v.querySelector("h2,h3")?.textContent?.trim(), edge: c.borderInlineStartWidth === c.borderInlineEndWidth, buttons: v.querySelectorAll("button").length, links: [...v.querySelectorAll("a")].map((a) => a.textContent.trim()) };
    });
    const f = await inspectView(p);
    const ok = !!m && m.title && m.role === "status" && m.edge && f.overflow <= 1 && !f.clipped.length && !f.cut.length && !f.vcut.length && !f.low.length && (s === "revoked" ? m.links.length === 1 : m.buttons === 0);
    if (ok) pass++; else { fail++; console.log("FAIL", lang, w, s, JSON.stringify(m), JSON.stringify({ o: f.overflow, low: f.low.slice(0,2), v: f.vcut.slice(0,2), c: f.clipped.slice(0,2) })); }
    if (w === 1440 && lang === "en" && ["partial","blocked","outcome-unknown"].includes(s)) await p.screenshot({ path: `${process.argv[4]}/sv-${s}.png` });
    if (w === 320 && lang === "ar" && s === "blocked") await p.screenshot({ path: `${process.argv[4]}/sv-ar320-blocked.png` });
  }
}
console.log("RESULT", pass, "passed", fail, "failed");
await b.close();
