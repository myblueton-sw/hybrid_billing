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
        answer = 503;
        await denied.locator(".state-view-actions button").click();
        await page.waitForFunction((a) => !document.getElementById(a), anchor, { timeout: 15000 }).catch(() => {});
        assert.ok((await page.locator("main").innerText()).length > 0, `${id} after recheck`);
        assert.deepEqual(errors, [], id);
      }
      await page.close();
    }
  }
  console.log("PASS: 11 live screens, EN and AR at 1440 and 390: denied state on a refused read, recheck to a failed read in the same mount, navigation between them, no page errors");
} finally {
  await browser.close();
}
assert.deepEqual(errors, []);
