import { createRequire } from "node:module";
import { readFile } from "node:fs/promises";

const args = Object.fromEntries(process.argv.slice(2).flatMap((v, i, all) => (v.startsWith("--") ? [[v.slice(2), all[i + 1]]] : [])));
const { chromium } = createRequire(import.meta.url)(args["playwright-module"] || "playwright");
const base = args.url || "http://127.0.0.1:8831";
const quiet = args.quiet === "1";
const browser = await chromium.launch({ headless: true, ...(args.chromium ? { executablePath: args.chromium } : {}) });
let passed = 0, failed = 0;
const check = (name, ok, detail = "") => { if (ok) { passed++; if (!quiet) console.log("PASS " + name); } else { failed++; console.log("FAIL " + name + (detail ? " " + detail : "")); } };

const context = await browser.newContext({ viewport: { width: 1440, height: 700 } });
const page = await context.newPage();
const errors = [];
page.on("pageerror", (e) => errors.push(String(e)));
const dialogs = [];
page.on("dialog", (d) => { dialogs.push(d.message()); void d.dismiss(); });
const password = "Qa-" + Math.random().toString(36).slice(2) + "-Zz9!";
const lines = (await readFile(args.activation, "utf8")).trim().split("\n");
const activation = new URL(lines.find((x) => x.startsWith("admin@example.invalid ")).split(" ")[1]);
await page.goto(`${base}/activate?lang=en${activation.hash}`);
await page.locator("#link-new").fill(password); await page.locator("#link-confirm").fill(password);
await page.locator("form button[type=submit]").click(); await page.locator("a.service-button-link").waitFor();
await page.goto(`${base}/?service=api&lang=en`);
await page.locator("#signin-workspace").fill("sample-workspace"); await page.locator("#signin-email").fill("admin@example.invalid");
await page.locator("#signin-password").fill(password); await page.locator("form button[type=submit]").click();
await page.locator(".service-session").waitFor();

const settle = () => page.waitForTimeout(400);
const focusedPlace = () => page.evaluate(() => document.activeElement?.closest("[data-place]")?.getAttribute("data-place") ?? "");
const hashOf = () => page.evaluate(() => location.hash);

async function o03(width, lang) {
  const at = `O03 ${lang} ${width}`;
  await page.setViewportSize({ width, height: 700 });
  await page.goto(`${base}/?service=api&lang=${lang}#/contracts?lang=${lang}&view=list`);
  await page.locator("[data-place]").first().waitFor();
  const rows = page.locator("[data-place]");
  const count = await rows.count();
  check(`${at}: the list has at least three rows, so the restored row is not simply the first`, count >= 3, String(count));
  const pick = rows.nth(Math.min(count - 1, 2));
  const id = await pick.getAttribute("data-place");
  await page.evaluate(() => { document.body.style.minHeight = "3000px"; });
  await pick.scrollIntoViewIfNeeded();
  await page.evaluate(() => scrollBy(0, -120));
  const before = await pick.evaluate((e) => Math.round(e.getBoundingClientRect().top));
  const length = await page.evaluate(() => history.length);
  await pick.locator("button.live-open").click();
  await settle();
  check(`${at}: opening adds one history entry and carries the contract`, (await page.evaluate((n) => history.length === n + 1 || (n >= 50 && history.state?.hb === "object"), length)) && (await page.evaluate(() => history.state?.hb === "object")) && (await hashOf()).includes(`contract=${encodeURIComponent(id)}`));
  const back = page.locator(".o03-panel .live-back, .o03-show-all").first();
  await back.click();
  await settle();
  const after = await page.locator(`[data-place="${id}"]`).evaluate((e) => Math.round(e.getBoundingClientRect().top));
  const hash = await hashOf();
  check(`${at}: the close control returns to the list`, !hash.includes("contract=") && hash.includes("view=list"), hash);
  check(`${at}: focus returns to the row that was opened`, (await focusedPlace()) === id, await focusedPlace());
  check(`${at}: the row is back at its earlier position`, Math.abs(after - before) <= 2, `${before} -> ${after}`);
  await pick.locator("button.live-open").click();
  await settle();
  await page.goBack();
  await settle();
  check(`${at}: browser Back closes the contract`, !(await hashOf()).includes("contract=") && (await hashOf()).includes("view=list"));
  check(`${at}: browser Back also returns focus to the row`, (await focusedPlace()) === id, await focusedPlace());
  await pick.locator("button.live-open").click();
  await settle();
  await page.evaluate((lg) => { location.hash = `#/organizations?lang=${lg}`; }, lang);
  await settle();
  await page.evaluate(() => (document.activeElement instanceof HTMLElement ? document.activeElement.blur() : undefined));
  await page.evaluate((lg) => { location.hash = `#/contracts?lang=${lg}&view=list`; }, lang);
  await page.locator("[data-place]").first().waitFor();
  await settle();
  check(`${at}: a fresh visit from another screen restores nothing`, (await focusedPlace()) === "", await focusedPlace());
  await page.goto(`${base}/?service=api&lang=${lang}#/contracts?lang=${lang}&view=list&state=active`);
  await page.locator("[data-place]").first().waitFor();
  await page.locator("[data-place] button.live-open").first().click();
  await settle();
  await page.locator(".o03-panel .live-back, .o03-show-all").first().click();
  await settle();
  check(`${at}: closing keeps the list filter`, (await hashOf()).includes("state=active") && !(await hashOf()).includes("contract="), await hashOf());
  await page.locator("[data-place] button.live-open").first().click();
  await settle();
  await page.goBack();
  await settle();
  check(`${at}: browser Back keeps the list filter`, (await hashOf()).includes("state=active") && !(await hashOf()).includes("contract="), await hashOf());
  await page.goto(`${base}/?service=api&lang=${lang}#/contracts?lang=${lang}&view=list`);
  await page.locator("[data-place]").first().waitFor();
  await page.locator("[data-place] button.live-open").nth(2).click();
  await settle();
  const other = lang === "ko" ? "en" : "ko";
  await page.evaluate((lg) => { location.hash = location.hash.replace(/lang=[a-z]+/g, `lang=${lg}`); }, other);
  await settle();
  await page.evaluate((lg) => { location.hash = `#/organizations?lang=${lg}`; }, other);
  await settle();
  await page.evaluate(() => (document.activeElement instanceof HTMLElement ? document.activeElement.blur() : undefined));
  await page.evaluate((lg) => { location.hash = `#/contracts?lang=${lg}&view=list`; }, other);
  await page.locator("[data-place]").first().waitFor();
  await settle();
  check(`${at}: a language change while a contract is open is not taken for a return`, (await focusedPlace()) === "", await focusedPlace());
  await page.goto(`${base}/?service=api&lang=${lang}#/organizations?lang=${lang}`);
  await settle();
  await page.evaluate((lg) => { location.hash = `#/contracts?lang=${lg}&view=list`; }, lang);
  await page.locator("[data-place]").first().waitFor();
  await page.locator("[data-place] button.live-open").nth(1).click();
  await settle();
  await page.locator(".o03-panel .live-back, .o03-show-all").first().evaluate((b) => { b.click(); b.click(); });
  await page.waitForTimeout(800);
  const landed = await hashOf();
  check(`${at}: a double close stays in the app on the list`, landed.startsWith("#/contracts") && !landed.includes("contract="), landed);
  const keys = await page.evaluate(() => ({ s: Object.keys(sessionStorage), l: Object.keys(localStorage).filter((k) => /place|list/i.test(k)) }));
  check(`${at}: nothing is written to browser storage`, keys.s.length === 0 && keys.l.length === 0, JSON.stringify(keys));
}

for (const [w, lang] of [[1440, "en"], [1440, "ko"], [390, "ar"], [390, "en"]]) await o03(w, lang);

async function o03Language() {
  const at = "O03 language change over an open contract";
  await page.setViewportSize({ width: 1440, height: 700 });
  await page.goto(`${base}/?service=api&lang=en#/organizations?lang=en`);
  await settle();
  await page.evaluate(() => { location.hash = "#/contracts?lang=en&view=list"; });
  await page.locator("[data-place] button.live-open").first().waitFor();
  await page.locator("[data-place] button.live-open").nth(1).click();
  await settle();
  await page.locator("#language").click();
  await page.locator("#language-options [role=option]", { hasText: "한국어" }).click();
  await settle();
  check(`${at}: the contract stays open in the new language`, (await hashOf()).includes("contract=") && (await hashOf()).includes("lang=ko"), await hashOf());
  check(`${at}: the entry keeps its marker`, await page.evaluate(() => history.state?.hb === "object"));
  await page.locator(".o03-panel .live-back, .o03-show-all").first().click();
  await settle();
  check(`${at}: closing returns to the list in the new language`, !(await hashOf()).includes("contract=") && (await hashOf()).includes("lang=ko"), await hashOf());
  await page.goBack();
  await settle();
  check(`${at}: browser Back from the list does not reopen the contract`, !(await hashOf()).includes("contract="), await hashOf());
}
await o03Language();

async function o01(lang) {
  const at = `O01 ${lang} 390`;
  await page.setViewportSize({ width: 390, height: 360 });
  const url = `${base}/?service=api&lang=${lang}#/organizations?lang=${lang}&view=accounts`;
  await page.goto(url);
  const rows = page.locator("#o01-list .live-open[data-id]");
  await rows.first().waitFor();
  const count = await rows.count();
  check(`${at}: the account list has at least three rows`, count >= 3, String(count));
  const pick = rows.nth(Math.min(count - 1, 2));
  const id = await pick.getAttribute("data-id");
  await pick.scrollIntoViewIfNeeded();
  await page.evaluate(() => scrollBy(0, -60));
  check(`${at}: the list scrolls, so its position can be lost`, (await page.evaluate(() => scrollY)) > 0, String(await page.evaluate(() => scrollY)));
  await page.waitForLoadState("networkidle");
  await settle();
  const before = await pick.evaluate((e) => Math.round(e.getBoundingClientRect().top));
  await pick.evaluate((e) => e.click());
  await settle();
  check(`${at}: stepping into an account adds a marked history entry`, (await page.evaluate(() => history.state?.hb === "object" && history.state?.screen === "O01")) && (await hashOf()).includes("o01-step=detail"), await hashOf());
  await page.evaluate(() => scrollTo({ top: 0, behavior: "instant" }));
  await page.locator(".live-back").first().click();
  await settle();
  const focusedId = () => page.evaluate(() => document.activeElement?.getAttribute("data-id") ?? "");
  const after = await page.locator(`#o01-list .live-open[data-id="${id}"]`).evaluate((e) => Math.round(e.getBoundingClientRect().top));
  check(`${at}: the back control returns to the list`, !(await hashOf()).includes("o01-step=") && (await page.locator("#o01-list").count()) === 1);
  check(`${at}: focus returns to the opened account`, (await focusedId()) === id, await focusedId());
  check(`${at}: the account is back at its earlier position`, Math.abs(after - before) <= 2, `${before} -> ${after}`);
  await page.locator(`#o01-list .live-open[data-id="${id}"]`).click();
  await settle();
  await page.evaluate(() => scrollTo({ top: 0, behavior: "instant" }));
  const beforeBack = await page.evaluate(() => scrollY);
  await page.goBack();
  await settle();
  const afterBack = await page.locator(`#o01-list .live-open[data-id="${id}"]`).evaluate((e) => Math.round(e.getBoundingClientRect().top));
  check(`${at}: browser Back puts the account back at its earlier position`, Math.abs(afterBack - before) <= 2, `${before} -> ${afterBack} (detail scroll ${beforeBack})`);
  await settle();
  check(`${at}: browser Back leaves the detail for the list`, !(await hashOf()).includes("o01-step=") && (await page.locator("#o01-list").count()) === 1, await hashOf());
  check(`${at}: browser Back also returns focus to the account`, (await focusedId()) === id, await focusedId());
  await page.locator(`#o01-list .live-open[data-id="${id}"]`).click();
  await settle();
  await page.evaluate((lg) => { location.hash = `#/contracts?lang=${lg}&view=list`; }, lang);
  await settle();
  await page.evaluate(() => (document.activeElement instanceof HTMLElement ? document.activeElement.blur() : undefined));
  await page.evaluate((lg) => { location.hash = `#/organizations?lang=${lg}&view=accounts`; }, lang);
  await rows.first().waitFor();
  await settle();
  check(`${at}: a fresh visit restores nothing`, (await focusedId()) === "", await focusedId());
}

for (const lang of ["en", "ko", "ar"]) await o01(lang);

async function o01Stale(lang) {
  const at = `O01 ${lang} 390 stale step`;
  await page.setViewportSize({ width: 390, height: 360 });
  await page.goto(`${base}/?service=api&lang=${lang}#/organizations?lang=${lang}&view=accounts&o01-step=detail`);
  const rows = page.locator("#o01-list .live-open[data-id]");
  await rows.first().waitFor();
  await settle();
  check(`${at}: a leftover step parameter is removed on arrival`, !(await hashOf()).includes("o01-step="), await hashOf());
  await rows.nth(1).click();
  await settle();
  await page.goBack();
  await settle();
  check(`${at}: browser Back still returns to the list`, (await page.locator("#o01-list").count()) === 1 && !(await hashOf()).includes("o01-step="), await hashOf());
}
for (const lang of ["en", "ar"]) await o01Stale(lang);

const plan = (n) => ({ id: `qa-return-${n}`, state: "sealed", created: "2026-11-24T00:00:00Z", proposer: "sample-admin-2", proposer_login: "admin2@example.invalid", reason: "synthetic return check", change: { kind: "hierarchy", member: `sample-acct-0${n}`, action: "move", target: "", from: "2026-12-01" }, member_name: `Account 0${n} (sample)`, base: 1, kinds: [], violations: [], members: [], impact: {} });
await page.route((u) => u.pathname === "/api/v1/organizations/plans", async (route) => {
  const response = await route.fetch();
  const body = await response.json();
  body.plans = [...(Array.isArray(body.plans) ? body.plans : []), ...[1, 2, 3, 4, 5, 6].map(plan)];
  await route.fulfill({ response, json: body });
});

async function o02(lang) {
  const at = `O02 ${lang} 390`;
  await page.setViewportSize({ width: 390, height: 360 });
  await page.goto(`${base}/?service=api&lang=${lang}#/organization-changes?lang=${lang}&view=impact`);
  const rows = page.locator(".live-list [data-plan]");
  await rows.first().waitFor();
  const count = await rows.count();
  check(`${at}: the plan list has at least three rows`, count >= 3, String(count));
  const pick = rows.nth(Math.min(count - 1, 3));
  const id = await pick.getAttribute("data-plan");
  await pick.scrollIntoViewIfNeeded();
  await page.evaluate(() => scrollBy(0, -60));
  check(`${at}: the list scrolls, so its position can be lost`, (await page.evaluate(() => scrollY)) > 0);
  await page.waitForLoadState("networkidle");
  await settle();
  const before = await pick.evaluate((e) => Math.round(e.getBoundingClientRect().top));
  await pick.evaluate((e) => e.click());
  await settle();
  check(`${at}: opening a plan adds a marked history entry`, (await page.evaluate(() => history.state?.hb === "object" && history.state?.screen === "O02")) && (await hashOf()).includes(`plan=${encodeURIComponent(id)}`), await hashOf());
  const focusedPlan = () => page.evaluate(() => document.activeElement?.getAttribute("data-plan") ?? "");
  const at2 = async (label) => {
    await settle();
    const after = await page.locator(`.live-list [data-plan="${id}"]`).evaluate((e) => Math.round(e.getBoundingClientRect().top));
    check(`${at}: ${label} returns to the list without the plan`, !(await hashOf()).includes("plan="), await hashOf());
    check(`${at}: ${label} returns focus to the plan`, (await focusedPlan()) === id, await focusedPlan());
    check(`${at}: ${label} puts the plan back at its earlier position`, Math.abs(after - before) <= 2, `${before} -> ${after}`);
  };
  await page.evaluate(() => scrollTo({ top: 0, behavior: "instant" }));
  await page.locator(".live-back").first().click();
  await at2("the back control");
  await page.locator(`.live-list [data-plan="${id}"]`).click();
  await settle();
  await page.evaluate(() => scrollTo({ top: 0, behavior: "instant" }));
  await page.goBack();
  await at2("browser Back");
}
for (const lang of ["en", "ko", "ar"]) await o02(lang);

async function o02Resize(lang) {
  const at = `O02 ${lang} wide to narrow`;
  await page.setViewportSize({ width: 1440, height: 700 });
  await page.goto(`${base}/?service=api&lang=${lang}#/organization-changes?lang=${lang}&view=impact`);
  const rows = page.locator(".live-list [data-plan]");
  await rows.first().waitFor();
  await rows.nth(0).click();
  await settle();
  await page.setViewportSize({ width: 390, height: 360 });
  await settle();
  check(`${at}: the list shows after narrowing, with the earlier plan still in the address`, (await page.locator(".live-list").count()) >= 1 && (await hashOf()).includes("plan="), await hashOf());
  const other = await rows.nth(2).getAttribute("data-plan");
  await rows.nth(2).click();
  await settle();
  check(`${at}: the other plan opens`, (await hashOf()).includes(`plan=${encodeURIComponent(other)}`), await hashOf());
  await page.goBack();
  await settle();
  check(`${at}: browser Back returns to the list, not the earlier plan`, (await page.locator(".live-list [data-plan]").count()) >= 3 && !(await hashOf()).includes("plan="), await hashOf());
}
for (const lang of ["en", "ar"]) await o02Resize(lang);

async function o02Search(lang) {
  const at = `O02 ${lang} closed search`;
  await page.setViewportSize({ width: 1440, height: 700 });
  await page.goto(`${base}/?service=api&lang=${lang}#/organization-changes?lang=${lang}&view=result&hq=acct`);
  await page.locator("#o02-closed-q").waitFor();
  check(`${at}: the search from the address fills the field`, (await page.locator("#o02-closed-q").inputValue()) === "acct");
  check(`${at}: the applied search is stated`, (await page.locator(".o02-closed-applied").count()) === 1);
  await page.locator(".o02-closed-clear").click();
  await settle();
  check(`${at}: clearing the search removes it from the address`, !(await hashOf()).includes("hq="), await hashOf());
}
for (const lang of ["en", "ko"]) await o02Search(lang);

async function m01(lang) {
  const at = `M01 ${lang} 390`;
  await page.setViewportSize({ width: 390, height: 360 });
  await page.goto(`${base}/?service=api&lang=${lang}#/users?lang=${lang}`);
  const rows = page.locator(".live-open[data-user-id]");
  await rows.first().waitFor();
  const count = await rows.count();
  check(`${at}: the user list has at least three rows`, count >= 3, String(count));
  const pick = rows.nth(Math.min(count - 1, 2));
  const id = await pick.getAttribute("data-user-id");
  await pick.scrollIntoViewIfNeeded();
  await page.evaluate(() => scrollBy(0, -60));
  check(`${at}: the list scrolls, so its position can be lost`, (await page.evaluate(() => scrollY)) > 0);
  await page.waitForLoadState("networkidle");
  await settle();
  const before = await pick.evaluate((e) => Math.round(e.getBoundingClientRect().top));
  await pick.evaluate((e) => e.click());
  await settle();
  check(`${at}: opening a user adds a marked history entry`, (await page.evaluate(() => history.state?.hb === "object" && history.state?.screen === "M01")) && (await hashOf()).includes("m01-step=detail"), await hashOf());
  const focusedUser = () => page.evaluate(() => document.activeElement?.getAttribute("data-user-id") ?? "");
  const back = async (label) => {
    await settle();
    const after = await page.locator(`.live-open[data-user-id="${id}"]`).evaluate((e) => Math.round(e.getBoundingClientRect().top));
    check(`${at}: ${label} returns to the list`, !(await hashOf()).includes("m01-step=") && (await rows.count()) >= 3, await hashOf());
    check(`${at}: ${label} returns focus to the user`, (await focusedUser()) === id, await focusedUser());
    check(`${at}: ${label} puts the user back at its earlier position`, Math.abs(after - before) <= 2, `${before} -> ${after}`);
  };
  await page.evaluate(() => scrollTo({ top: 0, behavior: "instant" }));
  await page.locator(".live-back").first().click();
  await back("the back control");
  await page.locator(`.live-open[data-user-id="${id}"]`).click();
  await settle();
  await page.evaluate(() => scrollTo({ top: 0, behavior: "instant" }));
  await page.goBack();
  await back("browser Back");
}
for (const lang of ["en", "ko", "ar"]) await m01(lang);

async function m01Stale(lang) {
  const at = `M01 ${lang} 390 stale step`;
  await page.setViewportSize({ width: 390, height: 360 });
  await page.goto(`${base}/?service=api&lang=${lang}#/users?lang=${lang}&m01-step=detail`);
  const rows = page.locator(".live-open[data-user-id]");
  await rows.first().waitFor();
  await settle();
  check(`${at}: a leftover step parameter is removed on arrival`, !(await hashOf()).includes("m01-step="), await hashOf());
  await rows.nth(1).click();
  await settle();
  await page.goBack();
  await settle();
  check(`${at}: browser Back still returns to the list`, (await rows.count()) >= 3 && !(await hashOf()).includes("m01-step="), await hashOf());
}
for (const lang of ["en", "ar"]) await m01Stale(lang);
check("no page errors", errors.length === 0, JSON.stringify(errors.slice(0, 3)));
check("no confirmation dialog appeared", dialogs.length === 0, JSON.stringify(dialogs.slice(0, 3)));
console.log(`RESULT ${passed} passed ${failed} failed`);
await browser.close();
process.exit(failed ? 1 : 0);
