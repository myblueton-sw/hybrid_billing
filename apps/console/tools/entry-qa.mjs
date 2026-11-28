import { createRequire } from "node:module";
const args = Object.fromEntries(process.argv.slice(2).flatMap((v, i, all) => (v.startsWith("--") ? [[v.slice(2), all[i + 1]]] : [])));
const { chromium } = createRequire(import.meta.url)(args["playwright-module"] || "playwright");
const base = (args.url || "http://127.0.0.1:8787").replace(/\/$/, "");
const browser = await chromium.launch({ headless: true, ...(args.chromium ? { executablePath: args.chromium } : {}) });
const page = await browser.newPage();
const results = [], errors = [], sent = [];
const check = (name, ok, detail = "") => { results.push(`${ok ? "PASS" : "FAIL"} ${name}${!ok && detail ? " " + String(detail).slice(0, 300) : ""}`); if (!ok) process.exitCode = 1; };
page.on("pageerror", (e) => errors.push(e.message));
page.on("request", (r) => { if (r.method() !== "GET" || !r.url().startsWith(base)) sent.push(r.method() + " " + r.url()); });
const secret = "SENSITIVE-EXAMPLE-NOT-A-REAL-SECRET", mail = "private-example@example.invalid";
const routes = [["/login", "method"], ["/login", "mfa"], ["/activate", "inv"], ["/recover", ""]];
try {
  for (const lang of ["en", "ko", "ar"]) for (const [path, view] of routes) {
    const at = `${path}${view ? "?" + view : ""} ${lang}`;
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto(`${base}/?lang=${lang}#${path}?lang=${lang}${view ? "&view=" + view : ""}`);
    await page.locator(".security-entry-access form").first().waitFor();
    const layout = await page.evaluate(() => {
      const a = document.querySelector(".security-entry-access").getBoundingClientRect(), c = document.querySelector(".security-entry .entry-intro").getBoundingClientRect();
      return { action: Math.round(a.width), context: Math.round(c.width), actionFirst: document.dir === "rtl" ? a.left > c.left : a.left < c.left, overflow: document.documentElement.scrollWidth - innerWidth };
    });
    check(`${at}: action column 440px before a 400px context column, no overflow`, layout.action === 440 && layout.context === 400 && layout.actionFirst && layout.overflow <= 1, JSON.stringify(layout));
    const submit = page.locator(".security-entry-access form button[type=submit]").first();
    await submit.focus(); await page.keyboard.press("Enter");
    const empty = await page.evaluate(() => {
      const box = document.querySelector(".security-entry-access");
      const invalid = [...box.querySelectorAll("[aria-invalid=true]")];
      const described = invalid.every((f) => (f.getAttribute("aria-describedby") ?? "").split(/\s+/).some((id) => (document.getElementById(id)?.textContent ?? "").trim()));
      return { invalid: invalid.length, described, focus: document.activeElement === invalid[0], alert: !!box.querySelector("[role=alert]")?.textContent.trim() };
    });
    check(`${at}: an empty check marks the fields, describes each, focuses the first and states the problem`, empty.invalid > 0 && empty.described && empty.focus && empty.alert, JSON.stringify(empty));
    const inputs = page.locator(".security-entry-access form input:visible");
    for (let i = 0; i < (await inputs.count()); i++) await inputs.nth(i).fill(i === 0 ? secret : mail);
    const selects = page.locator(".security-entry-access form select:visible");
    for (let i = 0; i < (await selects.count()); i++) await selects.nth(i).selectOption({ index: 1 });
    await page.waitForTimeout(100);
    const typed = await page.evaluate(() => document.querySelectorAll(".security-entry-access [aria-invalid=true]").length);
    check(`${at}: typing clears the invalid marks`, typed === 0, String(typed));
    await submit.focus(); await page.keyboard.press("Enter");
    const stored = await page.evaluate(() => JSON.stringify({ l: { ...localStorage }, s: { ...sessionStorage } }));
    check(`${at}: entered values are not stored in the browser`, !stored.includes("SENSITIVE-EXAMPLE") && !stored.includes("private-example"));
    await page.locator(".security-entry-access form button[type=button]").first().click();
    const cleared = await page.evaluate(() => [...document.querySelectorAll(".security-entry-access form input")].every((e) => !e.value));
    check(`${at}: clear empties every field`, cleared);
  }
  for (const [w, lang] of [[390, "en"], [1024, "ko"]]) {
    await page.setViewportSize({ width: w, height: 900 });
    await page.goto(`${base}/?lang=${lang}#/login?lang=${lang}`);
    await page.locator(".security-entry-access form").first().waitFor();
    const m = await page.evaluate(() => { const a = document.querySelector(".security-entry-access").getBoundingClientRect(), c = document.querySelector(".security-entry .entry-intro").getBoundingClientRect(); return { stacked: c.top >= a.bottom - 1, action: Math.round(a.width), overflow: document.documentElement.scrollWidth - innerWidth }; });
    check(`/login ${lang} ${w}: ${w < 1024 ? "columns stack" : "columns fit"} without overflow`, m.overflow <= 1 && (w < 1024 ? m.stacked : m.action <= 440), JSON.stringify(m));
  }
  check("no request other than a read of this origin was sent", sent.length === 0, sent.join(" | "));
  check("no page error", errors.length === 0, errors.join(" | "));
} catch (e) {
  check("the script ran to the end", false, e.stack || e.message);
} finally {
  await browser.close();
  for (const r of results) if (!args.quiet || r.startsWith("FAIL")) console.log(r);
  console.log(`RESULT ${results.filter((r) => r.startsWith("PASS")).length} passed ${results.filter((r) => r.startsWith("FAIL")).length} failed`);
}
