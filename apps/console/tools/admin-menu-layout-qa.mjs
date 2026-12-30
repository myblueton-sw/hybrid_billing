import { createRequire } from "node:module";
import { mkdir } from "node:fs/promises";
import assert from "node:assert/strict";
import { parseArgs } from "node:util";

const { values: options } = parseArgs({
  options: {
    url: { type: "string", default: "http://127.0.0.1:8831/" },
    "playwright-module": { type: "string" },
    chromium: { type: "string" },
    headed: { type: "boolean" },
    output: { type: "string" },
  },
});
const base = new URL(options.url);
assert.ok(["127.0.0.1", "localhost", "[::1]"].includes(base.hostname));
base.searchParams.set("service", "api");
const { chromium } = createRequire(import.meta.url)(options["playwright-module"] || "playwright");
const browser = await chromium.launch({ headless: !options.headed, executablePath: options.chromium });
try {
  const page = await browser.newPage();
  page.setDefaultTimeout(8000);
  const errors = [];
  page.on("pageerror", error => errors.push(error.name));
  if (options.output) await mkdir(options.output, { recursive: true });
  const visit = async (lang, route) => {
    base.searchParams.set("lang", lang);
    base.hash = "/" + route + "?practice=1&lang=" + lang;
    await page.goto(base.href);
  };
  await visit("ko", "connections");
  const demo = page.locator(".service-demo");
  await demo.waitFor();
  if (!await demo.evaluate(node => node.open)) await demo.locator("summary").click();
  await demo.locator(".service-demo-accounts button").filter({ hasText: "admin@example.invalid" }).click();
  const settlement = page.locator(".cloud-area > .im-panel");
  const sources = page.locator(".cloud-area > .section-rule.cloud-rest");
  await settlement.waitFor();
  for (const lang of ["ko", "en", "ar"]) {
    await visit(lang, "connections");
    await settlement.waitFor();
    assert.equal(await settlement.evaluate(node => node.open), false);
    for (const width of [1440, 390, 320]) {
      await page.setViewportSize({ width, height: 920 });
      const summary = settlement.locator(":scope > summary");
      await summary.press("Enter");
      const select = settlement.locator("select");
      await select.selectOption("demo-gcp");
      await summary.press("Space");
      assert.equal(await select.isVisible(), false);
      await summary.press("Enter");
      assert.equal(await select.inputValue(), "demo-gcp");
      assert.equal(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth), false);
      if (options.output) await page.screenshot({ path: options.output + "/" + lang + width + ".png", fullPage: true });
      await summary.press("Space");
    }
    await page.goto(base.href + "&view=connections");
    await sources.locator(".retained-connections-screen").waitFor();
    assert.ok((await sources.boundingBox()).y < (await page.locator(".cloud-hub").boundingBox()).y);
    await page.goBack();
    await page.waitForFunction(() => !document.querySelector(".cloud-area > .section-rule.cloud-rest")?.open);
    await visit(lang, "billing-runs");
    const names = page.locator(".b08r-row-link .b08r-name");
    await names.first().waitFor();
    assert.ok(await names.evaluateAll(nodes => nodes.every(node => node.offsetWidth > 0 && node.offsetHeight < 160)));
    const back = page.locator(".back-to-top");
    await back.waitFor();
    const route = page.url();
    await back.press("Enter");
    await page.waitForFunction(() => window.scrollY === 0 && document.activeElement === document.querySelector("main"));
    assert.equal(page.url(), route);
    console.log(lang, "passed");
  }
  assert.deepEqual(errors, []);
} finally {
  await browser.close();
}
