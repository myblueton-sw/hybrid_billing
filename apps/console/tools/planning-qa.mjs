import { createRequire } from "node:module";
import { mkdir, readFile, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
const args = Object.fromEntries(
  process.argv
    .slice(2)
    .reduce(
      (a, v, i, all) =>
        v.startsWith("--") ? [...a, [v.slice(2), all[i + 1]]] : a,
      [],
    ),
);
const { chromium } = createRequire(import.meta.url)(
  args["playwright-module"] || "playwright",
);
const browser = await chromium.launch({
  headless: true,
  ...(args.chromium ? { executablePath: args.chromium } : {}),
});
const page = await browser.newPage();
const errors = [];
page.on("pageerror", (e) => errors.push(e.message));
const registry = JSON.parse(
  await readFile("../../docs/features/HB-72/screen-registry.json", "utf8"),
);
const url = args.url || "http://127.0.0.1:8792/";
let renders = 0,
  tabs = 0;
await mkdir("qa-output/planning", { recursive: true });
const audienceControl = () =>
  page
    .locator("select")
    .filter({ has: page.locator('option[value="customer"]') });
const setAudience = async (a) => {
  if ((await audienceControl().count()) === 0) {
    await page.goto(url + "?audience-reset=" + Date.now() + "#/design/screens?review=1&lang=en");
    await audienceControl().waitFor({ state: "attached" });
  }
  const select = audienceControl();
  if ((await select.inputValue()) !== a) {
    await page
      .locator(".planning-review-tools")
      .evaluate((e) => (e.open = true));
    await select.selectOption(a);
  }
};
try {
  await page.goto(url + "#/design/screens?review=1&lang=ko");
  await page.locator(".planning-directory").waitFor();
  assert.equal(await page.locator(".planning-directory>button").count(), 49);
  if (!args.quick)
    for (const lang of ["ko", "en", "ar"])
      for (const width of [1440, 390]) {
        await page.setViewportSize({ width, height: 1000 });
        for (const s of registry.screens) {
          await setAudience(
            s.audience === "prelogin"
              ? "unauthenticated"
              : s.audience === "portal"
                ? "customer"
                : "admin",
          );
          await page.goto(url + "#" + s.path + "?review=1&lang=" + lang);
          await page.locator("#content").waitFor();
          await page.waitForTimeout(30);
          assert.ok(
            (await page.locator("#content").innerText()).trim().length > 20,
            s.id + " blank",
          );
          assert.ok(
            !/React implementation pending|React 구현 대기/.test(
              await page.locator("#content").innerText(),
            ),
            s.id + " placeholder",
          );
          assert(
            await page.evaluate(
              () => document.documentElement.scrollWidth <= innerWidth + 1,
            ),
            s.id + " " + lang + " " + width + " page overflow",
          );
          const reviewText =
            lang === "ko"
              ? "검수 확인"
              : lang === "en"
                ? "Confirm screen review"
                : "تأكيد مراجعة الشاشة";
          assert.ok(
            (await page.getByText(reviewText, { exact: true }).count()) > 0,
            s.id + " review control",
          );
          if (
            [
              "U01",
              "U02",
              "O01",
              "S02",
              "S06",
              "B04",
              "B09",
              "I01",
              "I04",
              "M03",
              "P03",
              "A01",
              "C01",
              "C02",
            ].includes(s.id)
          )
            await page.screenshot({
              path: `qa-output/planning/${s.id}-${lang}-${width}.png`,
              fullPage: true,
            });
          if (lang === "en" && width === 1440 && s.audience !== "prelogin") {
            const count = await page.locator(".planning-tabs button").count();
            for (let i = 1; i < count; i++) {
              await page.locator(".planning-tabs button").nth(i).click();
              await page.waitForTimeout(10);
              assert.ok(
                (await page.locator("#content").innerText()).trim().length > 20,
                s.id + " tab blank",
              );
              tabs++;
            }
          }
          renders++;
        }
      }
  await setAudience("customer");
  for (const path of [
    "/users",
    "/rates",
    "/evidence",
    "/home",
    "index-approval",
    "supplier-aws",
  ]) {
    await page.goto(url + "#" + path + "?review=1&lang=en");
    await page.waitForTimeout(30);
    assert.equal(await page.locator(".planning-sidebar").count(), 0);
    assert.ok(
      (await page.locator("h1").first().innerText()).includes(
        "My settlement home",
      ),
    );
  }
  await page.goto(url + "#/tasks?review=1&lang=en");
  await page.locator("#content").waitFor();
  assert.doesNotMatch(
    await page.locator("#content").innerText(),
    /Job \/ import|secret-ref/i,
  );
  await setAudience("admin");
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.goto(url + "#/onboarding?review=1&lang=en");
  await page.getByRole("button", { name: "Review draft", exact: true }).click();
  await page.locator(".planning-form input").first().fill("DEMO dirty");
  page.once("dialog", (d) => d.dismiss());
  await page.locator('.planning-sidebar a[href*="/users"]').click();
  assert.ok(page.url().includes("/onboarding"));
  page.once("dialog", (d) => d.accept());
  await page.locator('.planning-sidebar a[href*="/users"]').click();
  assert.ok(page.url().includes("/users"));
  await page.goto(url + "#/reconciliation?review=1&lang=en");
  await page.locator(".planning-link").first().click();
  await page.locator(".planning-detail[open]").waitFor();
  assert(
    await page
      .locator(".planning-detail")
      .evaluate((e) => e.contains(document.activeElement)),
  );
  await page.keyboard.press("Escape");
  assert.equal(await page.locator(".planning-detail").count(), 0);
  await page.goto(url + "#/users?review=1&lang=en&mode=unconnected");
  assert.equal(await page.locator(".planning-table tbody tr").count(), 0);

  await page.goto(
    url + "#/invoices?review=1&lang=en&view=body&period=2000-01&le=DEMO-ORG-02",
  );
  assert.equal(await page.locator(".planning-document").count(), 0);
  assert.doesNotMatch(await page.locator("#content").innerText(), /USD 110/);
  await page.goto(
    url + "#/reports?review=1&lang=en&view=summary&ccy=EUR&le=DEMO-ORG-02",
  );
  assert.equal(await page.locator(".planning-chart").count(), 0);
  await page.goto(url + "#/evidence?review=1&lang=en&view=documents&le=DEMO-ORG-02");
  assert.doesNotMatch(
    await page.locator("#content").innerText(),
    /DEMO-STATEMENT|DEMO-HASH/,
  );
  await page.goto(url + "#/access?review=1&lang=en&view=effects&le=DEMO-ORG-02");
  assert.equal(await page.locator(".planning-table tbody tr").count(), 0);
  await page.goto(url + "#/reconciliation/OTHER-ID?review=1&lang=en");
  assert.match(
    await page.locator("#content").innerText(),
    /can't be shown here/,
  );
  assert.equal((await page.locator("#content").innerText()).includes("OTHER-ID"), false);
  await page.goto(url + "#/rates?review=1&lang=en");
  await page.locator("#confirm-review").click();
  assert.match(
    await page.locator("dialog[open]").innerText(),
    /B04:scope:source-row/,
  );
  assert.match(await page.locator("dialog[open]").innerText(), /B04:data:source-row-identity/);
  await page.keyboard.press("Escape");
  await page.goto(url + "#/reconciliation?review=1&lang=en");
  await page.locator(".planning-link").first().click();
  await page.goto(url + "#/reconciliation?review=1&lang=en&ccy=EUR");
  assert.equal(await page.locator(".planning-detail").count(), 0);
  await page.goto(url + "#/users?review=1&lang=en");
  await page.goto(url + "#/onboarding?review=1&lang=en");
  await page.getByRole("button", { name: "Review draft", exact: true }).click();
  await page.locator(".planning-form input").first().fill("unsaved");
  const keepDraft = (d) => void d.dismiss();
  page.on("dialog", keepDraft);
  await page
    .getByRole("button", { name: "Review draft", exact: true })
    .first()
    .click();
  await page.waitForTimeout(100);
  page.off("dialog", keepDraft);
  assert.equal(
    await page.locator(".planning-form input").first().inputValue(),
    "unsaved",
  );
  page.once("dialog", (d) => d.dismiss());
  await page.evaluate(() => history.back());
  await page.waitForTimeout(100);
  assert.ok(page.url().includes("/onboarding"));
  assert.equal(
    await page.locator(".planning-form input").first().inputValue(),
    "unsaved",
  );
  page.once("dialog", (d) => d.accept());
  await page.locator('.planning-sidebar a[href*="/users"]').click();
  await page.setViewportSize({ width: 390, height: 1000 });
  await page.goto(url + "#/reconciliation?review=1&lang=ar");
  await page.locator(".planning-scope:not([open])").waitFor();
  assert.equal(await page.locator(".planning-scope[open]").count(), 0);
  assert((await page.locator(".shell-header").boundingBox()).height <= 104);
  await page.locator(".planning-menu-button").click();
  await page.locator("#service-nav:not([hidden])").waitFor();
  assert.equal(await page.locator("#service-nav #language").count(), 1);
  await page.locator("#screen-search").focus();
  await page.keyboard.press("Escape");
  await page.locator("#service-nav[hidden]").waitFor({ state: "attached" });
  assert.deepEqual(errors, []);
  await writeFile(
    "qa-output/planning/result.json",
    JSON.stringify({ renders, tabs, errors }, null, 2),
  );
  console.log(JSON.stringify({ pass: true, renders, tabs }));
} finally {
  await browser.close();
}
