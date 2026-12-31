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
const { chromium } = createRequire(import.meta.url)(
  options["playwright-module"] || "playwright",
);
const browser = await chromium.launch({
  headless: !options.headed,
  executablePath: options.chromium,
});
try {
  const page = await browser.newPage();
  page.setDefaultTimeout(8000);
  const errors = [];
  page.on("pageerror", (error) => errors.push(error.name));
  if (options.output) await mkdir(options.output, { recursive: true });
  const visit = async (lang, route) => {
    base.searchParams.set("lang", lang);
    base.hash =
      "/" +
      route +
      "?practice=1&lang=" +
      lang +
      (route === "billing-runs" ? "&exercise=1" : "");
    await page.goto(base.href);
  };
  await visit("ko", "connections");
  const demo = page.locator(".service-demo");
  await demo.waitFor();
  if (!(await demo.evaluate((node) => node.open)))
    await demo.locator("summary").click();
  await demo
    .locator(".service-demo-accounts button")
    .filter({ hasText: "admin@example.invalid" })
    .click();
  const task = (id) => page.locator('.connection-nav [data-task="' + id + '"]');
  const capture = async (name) => {
    await page.evaluate(() => document.fonts.ready);
    assert.equal(
      await page.evaluate(
        () => document.documentElement.scrollWidth > innerWidth,
      ),
      false,
      name,
    );
    if (options.output)
      await page.screenshot({ path: options.output + "/" + name + ".png" });
  };
  const list = page.locator(".cloud-hub-head a");
  const settlement = page.locator(".cloud-area .im-panel select");
  const resume = page
    .locator(".cloud-row-action .connection-secondary")
    .first();
  for (const lang of ["ko", "en", "ar"]) {
    await visit(lang, "connections");
    await list.waitFor();
    for (const width of [1440, 390, 320]) {
      await page.setViewportSize({ width, height: 920 });
      await resume.waitFor();
      assert.equal(
        await page
          .locator(
            ".invoice-entry:visible, .im-panel:visible, .retained-connections-screen:visible",
          )
          .count(),
        0,
      );
      assert.equal(await task("list").getAttribute("aria-current"), "page");
      assert.ok(
        (await task("list").boundingBox()).height >= (width < 880 ? 44 : 40),
      );
      assert.equal(
        await task("list").evaluate(
          (el) => getComputedStyle(el).borderBottomWidth,
        ),
        "0px",
      );
      if (width < 880) assert.ok((await page.locator(".cloud-row-action a").first().boundingBox()).height >= 44);
      await resume.press("Shift+Tab");
      await page.keyboard.press("Tab");
      assert.equal(
        await resume.evaluate(
          (el) =>
            document.activeElement === el &&
            getComputedStyle(el).outlineStyle !== "none",
        ),
        true,
      );
      if (width < 880) assert.ok((await list.boundingBox()).height >= 44);
      await page.mouse.move(0, 0);
      await page.evaluate(() => window.scrollTo(0, 0));
      await capture(lang + width + "-list");
      await task("settlement").press("Enter");
      await settlement.waitFor();
      await settlement.selectOption("demo-gcp");
      await task("list").press("Enter");
      await list.waitFor();
      assert.equal(await settlement.isVisible(), false);
      await task("settlement").press("Enter");
      await settlement.waitFor();
      assert.equal(await settlement.inputValue(), "demo-gcp");
      await task("sources").press("Enter");
      await page.locator(".retained-connections-screen").waitFor();
      assert.equal(await list.isVisible(), false);
      await page.goBack();
      await settlement.waitFor();
      assert.equal(await settlement.inputValue(), "demo-gcp");
      await task("list").click();
      await list.click();
      await page.locator(".connection-choice").waitFor();
      assert.equal(await page.locator("#content").evaluate(el => getComputedStyle(el).borderTopWidth), "0px");
      await capture(lang + width + "-choice");
      await page.locator(".connection-choice .connection-secondary").click();
      const row = page.locator(".df-table tr[data-provider]").first();
      await row.waitFor();
      assert.equal(await row.locator(":scope > *").count(), 3);
      await page.mouse.move(0, 0);
      assert.ok((await page.locator("[data-demo-service]").boundingBox()).width <= 320);
      await capture(lang + width + "-demo");
      if (width < 880) {
        const bounds = await row.locator(".df-action button").boundingBox();
        assert.ok(bounds.height >= 44 && bounds.width < width / 2);
      }
      await row.locator(".df-name").press("Enter");
      await page.locator(".df-metadata").waitFor();
      await row.locator(".df-name").press("Space");
      await page.goBack();
      await page.locator(".connection-choice .cloud-primary-link").click();
      await page.locator(".cloud-wizard").waitFor();
      await page.goBack();
      await page.locator(".connection-choice").waitFor();
      await page.goBack();
      await resume.click();
      await page.locator(".cloud-wiz-grid").waitFor();
      await page.goBack();
      await list.waitFor();
    }
    for (const id of ["capabilities", "security", "diagnostics"]) {
      await task(id).click();
      await page.locator(".retained-connections-screen").waitFor();
      assert.equal(await task(id).getAttribute("aria-current"),"page");
      await task("list").click();
      await list.waitFor();
    }
    await task("schedule").click();
    await page.locator(".fs-schedule").waitFor();
    await page.goBack();
    await task("invoices").click();
    await page.locator(".connection-invoices button").first().waitFor();
    await task("list").click();
    await task("history").click();
    await page.waitForURL(/#\/imports\?/);
    await page.goBack();
    await list.waitFor();
    await visit(lang, "billing-runs");
    const names = page.locator(".b08r-row-link .b08r-name");
    await names.first().waitFor();
    assert.ok(
      await names.evaluateAll((nodes) =>
        nodes.every((node) => node.offsetWidth > 0 && node.offsetHeight < 160),
      ),
    );
    const back = page.locator(".back-to-top");
    await back.waitFor();
    const route = page.url();
    await back.press("Enter");
    await page.waitForFunction(
      () =>
        window.scrollY === 0 &&
        document.activeElement === document.querySelector("main"),
    );
    assert.equal(page.url(), route);
    console.log(lang, "passed");
  }
  assert.deepEqual(errors, []);
} finally {
  await browser.close();
}
