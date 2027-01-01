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
  const list = page.locator(".pj-overview .cloud-primary-link");
  const more = async () => {
    const menu = page.locator(".connection-nav details");
    if (!(await menu.evaluate((el) => el.open)))
      await menu.locator("summary").click();
  };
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
      if (width < 880)
        assert.ok(
          (await page.locator(".cloud-row-action a").first().boundingBox())
            .height >= 44,
        );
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
      await more();
      await task("settlement").press("Enter");
      await settlement.waitFor();
      await settlement.selectOption("demo-gcp");
      await task("list").press("Enter");
      await list.waitFor();
      assert.equal(await settlement.isVisible(), false);
      await more();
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
      assert.equal(
        await page
          .locator("#content")
          .evaluate((el) => getComputedStyle(el).borderTopWidth),
        "0px",
      );
      await capture(lang + width + "-choice");
      await page.locator(".connection-choice .connection-secondary").click();
      const row = page.locator(".df-table tr[data-provider]").first();
      await row.waitFor();
      assert.equal(await row.locator(":scope > *").count(), 3);
      await page.mouse.move(0, 0);
      assert.ok(
        (await page.locator("[data-demo-service]").boundingBox()).width <= 320,
      );
      await capture(lang + width + "-demo");
      if (width < 880) {
        const bounds = await row.locator(".df-action button").boundingBox();
        assert.ok(bounds.height >= 44 && bounds.width < width / 2);
      }
      await row.locator(".df-name").press("Enter");
      await page.locator(".df-metadata").waitFor();
      await row.locator(".df-name").press("Space");
      await page.goBack();
      const services = page.locator("[data-connector]");
      assert.equal(await services.count(), 21);
      const search = page.locator(".connection-choice input[type=search]");
      await search.fill("Azure");
      assert.equal(await services.count(), 1);
      await page.locator('[data-connector="azure"]').click();
      await page.locator(".pj-focus").waitFor();
      assert.equal(
        await page.locator(".pj-focus .cloud-primary-link").count(),
        0,
      );
      await capture(lang + width + "-azure");
      await page.goBack();
      await search.fill("");
      await page.locator('[data-connector="aws"]').click();
      await page.locator(".connection-choice .pj-export").click();
      await page.locator(".cloud-wizard").waitFor();
      await page.goBack();
      await page.locator(".connection-choice").waitFor();
      await page.goBack();
      await search.waitFor();
      await page.goBack();
      await resume.click();
      await page.locator(".cloud-wiz-grid").waitFor();
      await page.goBack();
      await list.waitFor();
    }
    for (const id of ["capabilities", "security", "diagnostics"]) {
      await more();
      await task(id).click();
      await page.locator(".retained-connections-screen").waitFor();
      assert.equal(await task(id).getAttribute("aria-current"), "page");
      await task("list").click();
      await list.waitFor();
    }
    await task("schedule").click();
    await page.locator(".fs-schedule").waitFor();
    await page.goBack();
    await more();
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
  const scheduleApi = "**/api/v1/demo/focus-schedule";
  const methods = [];
  let failure = false;
  let conflict = true;
  let activated = false;
  let coverage = "both";
  const fixture = (id, account) => ({
    id,
    account,
    pin: "a".repeat(64),
    status: "ready",
    revision: 1,
    seconds: 3600,
    attempts: 0,
    next: 0,
    enabled: false,
    start: "2026-01-01",
    end: "2026-02-01",
  });
  await page.route(scheduleApi, (route) => {
    methods.push(route.request().method());
    if (route.request().method() === "POST") {
      assert.deepEqual(route.request().postDataJSON(), {
        action: "start",
        provider: "gcp--west",
        revision: 1,
        pin: "a".repeat(64),
      });
      if (conflict) return route.fulfill({ status: 409, json: {} });
      activated = true;
    }
    return failure
      ? route.fulfill({ status: 403, json: {} })
      : route.fulfill({
          json: {
            items:
              coverage === "empty"
                ? []
                : [
                    ...(coverage !== "west"
                      ? [fixture("gcp--east", "1234")]
                      : []),
                    ...(coverage === "east"
                      ? []
                      : [
                          {
                            ...fixture("gcp--west", "5678"),
                            ...(activated
                              ? { status: "queued", enabled: true, revision: 2 }
                              : {}),
                          },
                        ]),
                    { id: "azure", status: "approval" },
                  ],
          },
        });
  });
  await visit("ko", "connections");
  await page.locator(".pj-row").first().waitFor();
  assert.equal(await page.locator(".pj-row").count(), 2);
  await list.click();
  await page.locator('[data-connector="gcp"]').click();
  const accounts = page.locator('[data-field="activation-account"]');
  await accounts.waitFor();
  assert.equal(await accounts.inputValue(), "");
  const start = page.locator('[data-action="activate"]');
  assert.equal(await start.count(), 0);
  await accounts.selectOption("gcp--west");
  assert.deepEqual([...new Set(methods)], ["GET"]);
  await start.click();
  await page.locator(".pj-focus [role=alert]").waitFor();
  assert.equal(await start.count(), 0);
  coverage = "east";
  await page.locator(".pj-focus [role=alert] button").click();
  await accounts.waitFor();
  assert.equal(await accounts.inputValue(), "");
  assert.equal(await accounts.locator("option").count(), 2);
  await accounts.selectOption("gcp--east");
  coverage = "empty";
  await page.locator(".pj-activation [data-action=refresh]").click();
  await page.getByText(/승인된 계정이 없습니다/).waitFor();
  coverage = "west";
  await page.locator(".pj-focus .pj-line button").click();
  await accounts.waitFor();
  assert.equal(await accounts.inputValue(), "");
  assert.equal(await start.count(), 0);
  await accounts.selectOption("gcp--west");
  conflict = false;
  coverage = "both";
  await start.click();
  await page.locator('.pj-activation [data-state="queued"]').waitFor();
  assert.equal(await start.count(), 0);
  await page.locator('.pj-activation [data-schedule-id="gcp--west"]').click();
  const account = page.locator('[data-field="account"]');
  await account.waitFor();
  assert.equal(await account.inputValue(), "gcp--west");
  await account.selectOption("gcp--east");
  await page.waitForURL(/connection=gcp--east/);
  assert.match(page.url(), /practice=1/);
  assert.ok(!page.url().includes("a".repeat(64)));
  await page.goto(page.url().replace("gcp--east", "gcp--missing"));
  await page.locator(".fs-schedule [role=status] button").waitFor();
  assert.equal(await page.locator("[data-action=start]").count(), 0);
  await visit("ko", "onboarding");
  await page.locator('[data-connector="azure"]').click();
  await page.getByText(/승인된 계정이 없습니다/).waitFor();
  assert.equal(await accounts.count(), 0);
  failure = true;
  await page.locator(".pj-focus .pj-line button").click();
  await page.locator(".pj-focus [role=alert]").waitFor();
  assert.equal(await accounts.count(), 0);
  assert.equal(methods.filter((m) => m === "POST").length, 2);
  await page.unroute(scheduleApi);
  assert.deepEqual(errors, []);
} finally {
  await browser.close();
}
