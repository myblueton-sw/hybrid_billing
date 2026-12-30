import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { planningScreens } from "../planning/registry";
import {
  interimEntries,
  interimFor,
  interimScreen,
  interimTab,
  hybridBillingSteps,
  mergedSteps,
} from "./interim-panels";
import InterimPanel from "./InterimPanel";
import { pageDescriptionOf, dataSourceDetailOf } from "./page-title";
import ServiceNavigation, { entryUnavailable } from "./ServiceNavigation";

const screen = (id: string) => planningScreens.find((s) => s.id === id);

test("every registered interim path names a pending HYB-492 step, a real screen and tab, and a live screen to use meanwhile", () => {
  const keys = new Set<string>();
  for (const e of interimEntries) {
    const key = e.screen + ":" + (e.tab ?? "");
    assert.equal(keys.has(key), false, key);
    keys.add(key);
    assert.ok((hybridBillingSteps as readonly string[]).includes(e.step), key);
    assert.equal(mergedSteps.includes(e.step), false, `${key} still shows the panel after ${e.step} merged`);
    assert.ok(screen(e.screen), key);
    if (e.tab) assert.ok(screen(e.screen)!.tabs.some((t) => t.key === e.tab), key);
    const target = screen(e.meanwhile);
    assert.ok(target, key);
    assert.equal(interimScreen(e.meanwhile), false, key);
    if (e.meanwhileView) {
      assert.ok(target!.tabs.some((t) => t.key === e.meanwhileView), key);
      assert.equal(interimTab(e.meanwhile, e.meanwhileView), false, key);
    }
    assert.match(e.purpose[1], /^This page will [a-z].*\.$/, key);
    for (const text of e.purpose) assert.doesNotMatch(text, /\bS\d+(\.\d+)?[a-c]?\b|HYB-/, key);
  }
});

test("paths that answered 404 or 501 because they are not built resolve to the interim panel on every tab", () => {
  for (const id of ["B11"]) {
    assert.ok(interimScreen(id), id);
    for (const t of screen(id)!.tabs) assert.ok(interimFor(id, t.key), `${id}:${t.key}`);
  }
  assert.ok(interimFor("B09", "recognition"));
  assert.equal(interimFor("B09", "pending"), undefined);
  assert.equal(interimTab("B10", "ledger"), false);
  assert.equal(interimTab("B09", "recognition"), true);
});

test("the interim panel is checked before any screen body, for internal users only, so it never replaces a permission refusal elsewhere", () => {
  const body = readFileSync(new URL("./ScreenBody.tsx", import.meta.url), "utf8");
  const ret = body.indexOf("return interim ? (");
  assert.ok(ret > 0);
  assert.ok(ret < body.indexOf("liveMeters ? ("));
  assert.match(body, /const interim = audience === "admin" \? interimFor\(screen\.id, tab\) : undefined;/);
  for (const e of interimEntries) assert.equal(e.screen === "B04" || e.screen === "B08", false, "403 permission refusals stay visible");
});

test("the panel uses the plain copy, names itself by its heading, keeps the step out of the text and links the nearest live screen in a sentence", () => {
  const entry = interimFor("B11", "cases")!;
  for (const [l, title, sentence] of [
    ["en", "This page isn't available yet.", `Meanwhile, check each customer's payment terms in <a href="#/contracts?lang=en&amp;view=payment-terms">Contracts</a>.`],
    ["ko", "이 화면은 아직 사용할 수 없습니다.", `그동안 <a href="#/contracts?lang=ko&amp;view=payment-terms">계약</a>에서 고객별 납부 조건을 확인하세요.`],
    ["ar", "هذه الصفحة غير متاحة بعد.", `في الأثناء، تحقّق من شروط الدفع لكل عميل في <a href="#/contracts?lang=ar&amp;view=payment-terms">العقود</a>.`],
  ] as const) {
    const html = renderToStaticMarkup(createElement(InterimPanel, { l, entry, query: new URLSearchParams("lang=" + l) })).replaceAll("&#x27;", "'");
    assert.match(html, /<section class="interim-panel" data-layout="containers" data-step="S7\.3c" data-interim="B11" aria-labelledby="interim-title-B11"><h2 id="interim-title-B11">/);
    assert.doesNotMatch(html, /role="status"/);
    assert.ok(html.includes(`>${title}</h2>`), l);
    assert.ok(html.includes(sentence), l);
    const visible = html.replace(/<[^>]+>/g, " ");
    assert.doesNotMatch(visible, /S7\.3c|403|404|501|\{link\}/);
  }
  const tab = renderToStaticMarkup(createElement(InterimPanel, { l: "en", entry: interimFor("B09", "recognition")!, query: new URLSearchParams() }));
  assert.match(tab, /href="#\/approvals\?view=pending"/);
  assert.match(tab, /aria-labelledby="interim-title-B09-recognition"/);
  assert.equal(interimFor("I01", "documents"), undefined);
  assert.equal(interimFor("I03", "handoffs"), undefined);
  for (const e of interimEntries) for (const text of e.meanwhileText) assert.equal(text.split("{link}").length, 2, e.screen);
});

test("interim screens drop the purpose subtitle and say in About this data that the page is not built", () => {
  for (const id of interimEntries.filter((e) => !e.tab).map((e) => e.screen)) {
    for (const l of ["en", "ko", "ar"] as const) assert.equal(pageDescriptionOf(l, id), undefined, `${l} ${id}`);
    assert.equal(dataSourceDetailOf("en", id, "Work service not connected"), "This page is not built yet; other pages use demo data.");
  }
  assert.equal(dataSourceDetailOf("ko", "I02", "x"), "이 화면은 아직 만들어지지 않았습니다. 다른 화면은 데모 데이터를 사용합니다.");
  assert.equal(dataSourceDetailOf("ar", "B11", "x"), "هذه الصفحة لم تُبنَ بعد؛ تستخدم الصفحات الأخرى البيانات التجريبية.");
  assert.ok(pageDescriptionOf("en", "B09"));
  assert.equal(dataSourceDetailOf("en", "B09", "Approval review"), "Approval review");
  const app = readFileSync(new URL("./App.tsx", import.meta.url), "utf8");
  assert.match(app, /description=\{cycle \|\| privateAdmin \? undefined : pageDescriptionOf\(l, screen\.id, operating\.profile\)\}/);
  assert.equal(dataSourceDetailOf("en", undefined, "Customer inquiries"), "Customer inquiries");
  assert.match(app, /detail=\{dataSourceDetailOf\(l, caseAccess && screen\?\.id==="B11" \? undefined : screen\?\.id, environment\)\}/);
  assert.equal(app.includes("purposeOf("), false);
});

test("a menu entry carries the muted suffix only when it and every screen under it are interim", () => {
  const html = renderToStaticMarkup(
    createElement(ServiceNavigation, {
      locale: "en",
      entries: planningScreens,
      active: "U01",
      query: new URLSearchParams(),
      onNavigate: () => undefined,
      developer: false,
    }),
  );
  const anchors = [...html.matchAll(/<a href="#([^"]+)"[^>]*>(.*?)<\/a>/g)];
  assert.ok(anchors.length > 20);
  for (const [, path, inner] of anchors) {
    const id = planningScreens.find((s) => s.path === path)!.id;
    assert.equal(inner.includes('<span class="interim-suffix">(not yet available)</span>'), entryUnavailable(id), id);
  }
  assert.equal(entryUnavailable("R01"), false, "Reports is live");
  assert.equal(interimScreen("R01"), false, "R01 shows the live report");
  const css = readFileSync(new URL("./interim.css", import.meta.url), "utf8");
  assert.match(css, /\.interim-suffix \{[^}]*color: var\(--text-muted\);/);
  assert.doesNotMatch(css.slice(css.indexOf(".interim-suffix")), /border|background/);
  assert.doesNotMatch(css, /border-inline-start|border-left|var\(--(int|status)/);
});
