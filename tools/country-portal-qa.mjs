import assert from "node:assert/strict";
import {createRequire} from "node:module";
import {mkdir, readFile} from "node:fs/promises";

const {chromium} = createRequire(import.meta.url)(process.env.HB_PROJECTION_QA_PLAYWRIGHT);
const output = process.env.HB_COUNTRY_QA_OUTPUT;
await mkdir(output, {recursive: true});
let body = "";
for await (const chunk of process.stdin) body += chunk;
const {url, login, password, cases} = JSON.parse(body);
const headed = process.env.HB_COUNTRY_QA_HEADED === "1";
const browser = await chromium.launch({
  executablePath: process.env.HB_PROJECTION_QA_CHROMIUM,
  headless: !headed,
  slowMo: headed ? 15 : 0
});

async function journey(lang, width) {
  const page = await browser.newPage({viewport: {width, height: 900}});
  if (headed) await page.bringToFront();
  page.setDefaultTimeout(10000);
  const snap = name => page.screenshot({path: output + "/" + name + "-" + lang + "-" + width + ".png"});
  const root = url + "/?service=api&lang=" + lang + "#/portal/";
  const detail = page.locator("#customer-invoice");
  const download = page.locator(".recipient-download");
  const input = page.locator("#invoice-search");
  const picker = page.locator(".recipient-picker");
  const rows = page.locator("#invoice-options button[aria-pressed]");
  const errors = [];
  page.on("pageerror", error => errors.push(error.name));
  const layout = async () => {
    assert.equal(await page.locator(".recipient").getAttribute("dir"), lang === "ar" ? "rtl" : "ltr");
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
  };
  const filter = async text => {
    if (!await input.isVisible() && await picker.isVisible()) await picker.click();
    await input.fill(text);
  };
  const choose = async doc => {
    await filter(doc.Number);
    assert.equal(await rows.count(), 1);
    await rows.press("Enter");
    assert.equal(await detail.locator("dl dd").nth(1).textContent(), doc.Number);
    assert.ok(await detail.evaluate(el => document.activeElement === el));
  };
  let stage = "login";
  try {
    await page.goto(root + "overview?lang=" + lang);
    await page.locator("#signin-email").fill(login);
    await page.locator("#signin-password").fill(password);
    const [response] = await Promise.all([
      page.waitForResponse(r => r.url() === url + "/api/v1/portal/invoices" && r.status() === 200),
      page.locator(".service-submit").click()
    ]);
    const data = await response.json();
    const ids = cases.Issued.map(v => v.Number).sort();
    for (const expected of cases.Issued) {
      assert.deepEqual(data.invoices.find(v => v.Number === expected.Number), expected);
    }
    assert.deepEqual(data.invoices.map(v => v.Number).sort(), ids);
    assert.deepEqual(Object.keys(data.csv_documents).sort(), ids);
    stage = "overview";
    await detail.waitFor();
    await layout();
    const last = cases.Issued.at(-1);
    await choose(last);
    await snap("overview");
    await page.locator('nav a[href*="portal/documents"]').click();
    await page.locator('nav a[aria-current="page"][href*="portal/documents"]').waitFor();
    await page.mouse.move(1, 1);
    await detail.waitFor();
    const active = page.locator("nav a[aria-current]");
    assert.equal(await active.count(), 1);
    assert.equal(await page.locator(".recipient-title h1").textContent(), await active.textContent());
    assert.equal(await detail.locator("dl dd").nth(1).textContent(), last.Number);
    await snap("history");
    stage = "locale";
    const language = page.locator(".recipient header select");
    for (const locale of [lang === "en" ? "ar" : "en", lang]) {
      await language.selectOption(locale);
      await page.locator('.recipient[lang="' + locale + '"] #customer-invoice').waitFor();
      assert.equal(await detail.locator("dl dd").nth(1).textContent(), last.Number);
    }
    stage = "filter";
    await filter("unavailable");
    assert.equal(await rows.count(), 0);
    assert.equal(await download.count(), 0);
    await snap("search");
    await page.locator(".recipient-search-feedback button").click();
    assert.ok(await input.evaluate(el => document.activeElement === el));
    await filter(lang === "ar" ? "٢٠٢٦-١٠" : "2026-10");
    assert.equal(await rows.count(), 12);
    for (const doc of cases.Issued) {
      stage = doc.Number;
      await choose(doc);
      await layout();
      assert.deepEqual(await detail.locator("dl dd").allTextContents(), [doc.Issuer, doc.Number, doc.Issued]);
      assert.deepEqual(await detail.locator("tbody th").allTextContents(), doc.Lines.map(line => line.Service));
      if (doc.Number.endsWith("-000001")) {
        const outline = () => detail.evaluate(el => getComputedStyle(el).outlineStyle);
        assert.notEqual(await outline(), "none");
        await page.keyboard.press("Tab");
        await page.waitForFunction(() => document.activeElement.id !== "customer-invoice");
        assert.equal(await outline(), "none");
        await page.evaluate(() => window.scrollTo({top: 0, behavior: "instant"}));
        await snap(doc.Currency);
      }
      const amounts = [...doc.Lines.map(line => line.Amount), doc.Tax, doc.Total];
      const visible = await detail.locator("tbody td, tfoot td").allTextContents();
      assert.deepEqual(visible.map(s => s.replace(/[,\s]/g, "")), amounts.map(n => n + doc.Currency));
      if (doc === cases.Issued[0]) {
        await page.context().setOffline(true);
        await download.click();
        await detail.locator(".recipient-actions [role=alert]").waitFor();
        await page.context().setOffline(false);
      }
      const chromiumBurstSize = 10;
      const burstRecoveryMs = 1200;
      if (doc === cases.Issued[chromiumBurstSize]) await page.waitForTimeout(burstRecoveryMs);
      const [file] = await Promise.all([page.waitForEvent("download"), download.click()]);
      assert.equal(file.suggestedFilename(), "invoice-" + doc.Number + ".csv");
      const csv = await readFile(await file.path(), "utf8");
      const lines = csv.trim().split("\r\n").slice(1).map(row => row.split(","));
      assert.deepEqual(lines.map(row => row[10]), amounts);
      assert.deepEqual(lines.map(row => row[8]), [...doc.Lines.map(() => "Line"), "Tax", "Total"]);
      assert.deepEqual(lines.slice(0, -2).map(row => row[9]), doc.Lines.map(line => line.Service));
      for (const row of lines) {
        assert.deepEqual(row.slice(0, 6), [doc.Number, doc.Issuer, data.recipient, doc.Period, doc.Issued, doc.Currency]);
      }
    }
    const missing = page.locator(".recipient-unavailable");
    for (const id of [...cases.Blocked, "", "bad&invoice=" + last.Number]) {
      stage = "missing " + id;
      const route = id ? "documents" : "overview";
      const [res] = await Promise.all([
        page.waitForResponse(r => r.url() === url + "/api/v1/portal/invoices" && r.status() === 200),
        page.goto(root + route + "?lang=" + lang + "&invoice=" + id)
      ]);
      await res.finished();
      await page.locator(".recipient-unavailable h2:focus").waitFor();
      assert.equal(await missing.locator("h2").textContent(), {
        en: "Invoice not available", ko: "청구서를 볼 수 없습니다", ar: "الفاتورة غير متاحة"
      }[lang]);
      assert.equal(await page.locator("#customer-invoice, .recipient-download").count(), 0);
    }
    await page.locator(".recipient-unavailable h2:focus").waitFor();
    await layout();
    await snap("missing");
    stage = "recovery";
    await missing.locator("a").click();
    await detail.waitFor();
    await page.locator(".recipient header button").click();
    await page.locator("#signin-email").waitFor();
    assert.deepEqual(errors, []);
    console.log(lang, width, "12 downloads, 40 blocked, 2 malformed, retry and logout passed");
  } catch (error) {
    console.log(lang, width, stage, error.name, error.stack.split("\n").find(v => v.includes("country-portal-qa.mjs")));
    throw error;
  } finally {
    await page.close();
  }
}

try {
  for (const lang of ["en", "ko", "ar"]) {
    for (const width of [1440, 390]) await journey(lang, width);
  }
} finally {
  await browser.close();
}
