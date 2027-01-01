import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { readFileSync } from "node:fs";
import { join } from "node:path";
const { chromium } = createRequire(import.meta.url)(
  process.env.HB_PROJECTION_QA_PLAYWRIGHT,
);
const { url, login: owner, password } = JSON.parse(readFileSync(0, "utf8"));
const { Policy: p, Plan: plan } = JSON.parse(process.env.HB_SETTINGS_INPUT);
const out = process.env.HB_SETTINGS_BROWSER;
async function session(login, review) {
  const role = review ? "reviewer" : "operator";
  const browser = await chromium.launch({
    headless: false,
    executablePath: process.env.HB_PROJECTION_QA_CHROMIUM,
  });
  const page = await browser.newPage({
    viewport: { width: 1440, height: 960 },
  });
  const errors = [];
  page.setDefaultTimeout(30000);
  page.on("pageerror", (e) => errors.push(e.name));
  page.on("response", async (r) => {
    if (r.url().includes("automation"))
      console.log(
        role,
        r.status(),
        r.request().method(),
        (await r.json().catch(() => ({}))).business_state ?? "",
      );
  });
  const field = (name) => page.locator(".invoice-settings [name=" + name + "]");
  const action = (name) => page.locator('[data-act="' + name + '"]');
  const state = (name) => page.locator('[data-policy-state="' + name + '"]');
  const shot = (name) => page.screenshot({ path: join(out, name + ".png") });
  const href = (lang) =>
    url + "/?service=api&lang=" + lang + "#/connections?practice=1&task=invoices&lang=" + lang;
  const pad = (n) => String(n).padStart(2, "0");
  async function checkSchedule() {
    const selection = await field("contract")
      .locator("option:checked")
      .textContent();
    for (const v of [p.Contract, p.First, p.Currency])
      assert.ok(selection.includes(v));
    assert.equal(
      await field("time").inputValue(),
      pad(plan.Hour) + ":" + pad(plan.Minute),
    );
    assert.equal(await field("last").inputValue(), p.Last);
    if (p.Currency === "USD")
      assert.equal(await field("zone").inputValue(), plan.Zone);
    else assert.equal(await field("zone").count(), 0);
    if (p.Route) {
      const s = p.Route.Scope;
      for (const [key, value] of Object.entries({
        connection: s.Connection,
        company: s.Company,
        partner: s.Customer,
        product: s.Product,
        tax: s.Tax,
        send: "yes",
        delivery: p.Route.PerLine ? "lines" : "aggregate",
      }))
        assert.equal(await field(key).inputValue(), String(value));
    }
  }
  async function fill() {
    if (p.Currency === "USD") {
      assert.equal(await field("zone").inputValue(), "UTC");
      await field("zone").selectOption(plan.Zone);
    }
    await field("day").fill(String(plan.Day));
    await field("time").fill(pad(plan.Hour) + ":" + pad(plan.Minute));
    await field("last").fill(p.Last);
    if (p.Route) {
      const s = p.Route.Scope;
      await field("delivery").selectOption(
        p.Route.PerLine ? "lines" : "aggregate",
      );
      assert.equal(await field("send").inputValue(), "no");
      await field("send").selectOption("yes");
      for (const [k, v] of Object.entries({
        connection: s.Connection,
        company: s.Company,
        partner: s.Customer,
        product: s.Product,
        tax: s.Tax,
      }))
        await field(k).fill(String(v));
    }
  }
  try {
    await page.goto(href("ko"));
    await page.locator("#signin-email").fill(login);
    await page.locator("#signin-password").fill(password);
    await page.locator(".service-submit").click();
    const open = page.locator(".invoice-settings-open");
    await open.waitFor();
    if (!review) {
      for (const lang of ["ko", "en", "ar"]) {
        await page.goto(href(lang));
        await open.click();
        await state("new").waitFor();
        await fill();
        await checkSchedule();
        for (const width of [1440, 390]) {
          await page.setViewportSize({ width, height: 960 });
          await page.waitForTimeout(150);
          assert.ok(
            await page
              .locator(".invoice-settings .modal-dialog-body")
              .evaluate((e) => e.scrollWidth <= e.clientWidth + 1),
          );
          await page
            .locator(".invoice-settings .modal-dialog-body")
            .evaluate((e) => (e.scrollTop = 0));
          await shot(lang + "-" + width);
        }
        await page.keyboard.press("Escape");
        await page.setViewportSize({ width: 1440, height: 960 });
      }
      await page.goto(href("ko"));
    }
    await open.click();
    await state(review ? "pending" : "new").waitFor();
    if (!review) await fill();
    else assert.ok(await field("day").isDisabled());
    await checkSchedule();
    if (review && p.Currency === "USD")
      assert.ok(await field("zone").isDisabled());
    await field("reason").fill("Verify approved monthly schedule");
    const submit = review ? "confirm" : "configure";
    if (p.Route) {
      assert.equal(await field("send").inputValue(), "yes");
      if (!review) {
        if (p.Currency === "USD") {
          assert.equal(p.First, "2026-10");
          assert.equal(plan.Zone, "America/Los_Angeles");
          await field("day").fill("1");
          await field("time").fill("01:30");
          await action("probe").click();
          await page.locator("[data-clock-help]").waitFor();
          assert.equal(await action(submit).count(), 0);
          await shot("clock");
          await field("day").fill(String(plan.Day));
          await field("time").fill(pad(plan.Hour) + ":" + pad(plan.Minute));
        }
        await field("tax").fill("987654321");
        await action("probe").click();
        await page
          .locator(".invoice-settings [role=alert]")
          .waitFor({ timeout: 21000 });
        await shot("invalid");
        assert.equal(await action(submit).count(), 0);
        await field("tax").fill(String(p.Route.Scope.Tax));
      }
      await action("probe").click();
      await action(submit).waitFor({ timeout: 21000 });
    }
    await shot(role);
    await action(submit).click();
    await state(review ? "active" : "pending").waitFor();
    if (!review) assert.equal(await action("confirm").count(), 0);
    if (p.Currency === "USD") assert.ok(await field("zone").isDisabled());
    await shot(review ? "active" : "pending");
    if (review) {
      await page.reload();
      await open.click();
      await state("active").waitFor();
      await checkSchedule();
      if (p.Currency === "USD") assert.ok(await field("zone").isDisabled());
      assert.equal(await field("day").inputValue(), String(plan.Day));
    }
    assert.deepEqual(errors, []);
    console.log("PASS", role, p.Currency);
  } catch (e) {
    console.log(
      "FAIL",
      role,
      e.name,
      e.stack
        .split("\n")
        .filter((line) => line.includes("invoice-settings-qa"))
        .at(0),
    );
    await shot("failure").catch(() => {});
    throw e;
  } finally {
    await browser.close();
  }
}
await session(owner, false);
await session(process.env.HB_SETTINGS_REVIEWER, true);
