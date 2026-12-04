import { createRequire } from "node:module";
import assert from "node:assert/strict";
const args = Object.fromEntries(process.argv.slice(2).flatMap((v, i, a) => (v.startsWith("--") ? [[v.slice(2), a[i + 1]]] : [])));
const { chromium } = createRequire(import.meta.url)(args["playwright-module"] || "playwright");
const base = (args.url || "").replace(/\/$/, "");
assert.ok(base);
const screens = [
  ["P01", "/installation", "p01-denied"],
  ["P02", "/integrations", "p02-denied"],
  ["O01", "/organizations", "o01-denied"],
  ["P03", "/recovery", "p03-denied"],
  ["P04", "/retention", "p04-denied"],
  ["P05", "/release-evidence", "p05-denied"],
  ["O02", "/organization-changes", "o02-denied"],
  ["O03", "/contracts", "o03-denied"],
  ["M01", "/users", "live-denied"],
  ["M02", "/authentication?view=policies", "policy-denied"],
  ["M03", "/access?view=grants", "access-denied"],
];
const browser = await chromium.launch({ headless: true, ...(args.chromium ? { executablePath: args.chromium } : {}) });
const errors = [];
let answer = 403;
try {
  for (const lang of ["en", "ar"]) {
    for (const width of [1440, 390]) {
      const page = await browser.newPage({ viewport: { width, height: 900 } });
      page.on("pageerror", (e) => errors.push(`${lang} ${width} ${e.message}`));
      await page.route("**/api/v1/**", async (route) => {
        const path = new URL(route.request().url()).pathname;
        if (path === "/api/v1/session") {
          await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ user: "member@example.invalid", workspace: "sample-workspace", role: "member", login: "qa", csrf_token: "x" }) });
          return;
        }
        const code = answer === 403 ? "permission_denied" : "service_unavailable";
        await route.fulfill({ status: answer, contentType: "application/json", headers: { "x-request-id": "req-qa" }, body: JSON.stringify({ code, error: code, request_id: "req-qa" }) });
      });
      answer = 403;
      await page.goto(`${base}/?service=api&lang=${lang}#${screens[0][1]}?lang=${lang}`);
      for (const [id, path, anchor] of screens) {
        answer = 403;
        await page.evaluate(([p, l]) => { location.hash = `${p}${p.includes("?") ? "&" : "?"}lang=${l}`; }, [path, lang]);
        const denied = page.locator(`#${anchor}`);
        await denied.waitFor({ timeout: 15000 }).catch((e) => { throw new Error(`${id} ${lang} ${width}: no denied state; page errors: ${errors.join(" | ") || "none"}; ${e.message.split("\n")[0]}`); });
        assert.equal(await page.locator(".command-diagnostics").count(), 0, id);
        assert.ok((await page.locator("main").innerText()).length > 0, id);
        const whole = ["P01", "P02", "P03", "P04", "O01", "O02", "O03"].includes(id);
        if (whole) {
          assert.equal(await page.locator(".planning-tabs").isVisible(), false, `${id} tab bar hidden`);
          assert.equal(await page.locator(".service-related").count(), 0, `${id} related work hidden`);
        }
        answer = 503;
        await denied.locator(".state-view-actions button").click();
        const cleared = await page.waitForFunction((a) => !document.getElementById(a), anchor, { timeout: 15000 }).then(() => true, () => false);
        if (whole) {
          assert.ok(cleared, `${id} recheck to a failed read leaves the denied state`);
          await page.waitForFunction(() => document.activeElement?.tagName === "H1", null, { timeout: 5000 });
        }
        if (whole) {
          assert.equal(await page.locator(".planning-tabs").isVisible(), true, `${id} tab bar back after the denial ends`);
          if (id === "P01") assert.equal(await page.locator(".service-related").count(), 1, `${id} related work back after the denial ends`);
        }
        assert.ok((await page.locator("main").innerText()).length > 0, `${id} after recheck`);
        assert.deepEqual(errors, [], id);
      }
      await page.close();
    }
  }
  console.log("PASS: 11 live screens, EN and AR at 1440 and 390: denied state on a refused read, tab bar and related work hidden on P01-P04 and O01-O03, recheck to a failed read in the same mount clears the denial on P01-P04 and O01-O03, focuses the page heading and brings the tab bar back, navigation between them, no page errors");
} finally {
  await browser.close();
}
assert.deepEqual(errors, []);
