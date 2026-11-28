import { createRequire } from "node:module";
import { inspectView } from "./view-measure.mjs";
const { chromium } = createRequire(import.meta.url)(process.argv[2]);
const b = await chromium.launch({ headless: true, executablePath: process.argv[3] });
const p = await b.newPage();
let pass = 0, fail = 0;
const routes = ["/invoices", "/billing-runs", "/connections/OTHER-ID", "/access", "/home"];
for (const [lang, w] of [["en",1440],["ko",1440],["ar",1440],["en",320],["ko",320],["ar",320]]) for (const route of routes) {
  await p.setViewportSize({ width: w, height: 900 });
  await p.goto(`http://127.0.0.1:8787/?lang=${lang}#${route}?lang=${lang}`); await p.waitForTimeout(800);
  const m = await p.evaluate(() => {
    const nav = document.querySelector(".page-header-crumbs"), cur = nav?.querySelector("[aria-current=page]");
    const seps = [...(nav?.querySelectorAll("li + li") ?? [])].map((li) => getComputedStyle(li, "::before").transform);
    return { nav: !!nav && !!nav.getAttribute("aria-label"), visible: !!nav && nav.getClientRects().length > 0, current: cur?.textContent ?? "", h1: document.querySelectorAll("h1").length, rtl: document.dir === "rtl", seps, gone: !!document.querySelector(".object-gone"), leak: (document.querySelector("main")?.innerText ?? "").includes("OTHER-ID") };
  });
  const f = await inspectView(p);
  const ltr = "matrix(0.707107, 0.707107, -0.707107, 0.707107, 0, 0)", rtl = "matrix(-0.707107, -0.707107, 0.707107, -0.707107, 0, 0)";
  const sepsOk = !m.visible || m.seps.every((t) => t === (m.rtl ? rtl : ltr));
  const ok = m.nav && m.current && m.h1 === 1 && sepsOk && f.overflow <= 1 && !f.clipped.length && !f.cut.length && !f.vcut.length && !f.low.length && (route.includes("OTHER-ID") ? m.gone && !m.leak : true);
  if (ok) pass++; else { fail++; console.log("FAIL", lang, w, route, JSON.stringify(m), JSON.stringify({ o: f.overflow, c: f.clipped.slice(0,1), v: f.vcut.slice(0,1), low: f.low.slice(0,1) })); }
  if (w === 1440 && route.includes("OTHER-ID")) await p.screenshot({ path: `${process.argv[4]}/${lang}-gone.png` });
}
console.log("RESULT", pass, "passed", fail, "failed");
await b.close();
