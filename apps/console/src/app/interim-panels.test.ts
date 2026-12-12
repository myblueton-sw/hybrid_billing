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
import ServiceNavigation from "./ServiceNavigation";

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
  for (const id of ["B10", "B11", "O04"]) {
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

test("the panel uses the plain copy, keeps the step out of the text and links to the nearest live screen", () => {
  const entry = interimFor("B11", "cases")!;
  for (const [l, title, meanwhile, link] of [
    ["en", "Not available in this build yet.", "Meanwhile:", "Approvals"],
    ["ko", "이 빌드에서는 아직 사용할 수 없습니다.", "그동안:", "승인함"],
    ["ar", "غير متاح في هذا الإصدار بعد.", "في الأثناء:", "الموافقات"],
  ] as const) {
    const html = renderToStaticMarkup(createElement(InterimPanel, { l, entry, query: new URLSearchParams("lang=" + l) }));
    assert.match(html, /<section class="interim-panel" data-layout="containers" data-step="S7\.3c" data-interim="B11" role="status"><h2>/);
    assert.ok(html.includes(`<h2>${title}</h2>`), l);
    assert.ok(html.includes(meanwhile), l);
    assert.ok(html.includes(`<a href="#/approvals?lang=${l}">${link}</a>.`), l);
    const visible = html.replace(/<[^>]+>/g, " ");
    assert.doesNotMatch(visible, /S7\.3c|403|404|501/);
  }
  const tab = renderToStaticMarkup(createElement(InterimPanel, { l: "en", entry: interimFor("B09", "recognition")!, query: new URLSearchParams() }));
  assert.match(tab, /href="#\/approvals\?view=pending"/);
});

test("menu entries of interim screens carry the muted suffix, and no other entry does", () => {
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
    assert.equal(inner.includes('<span class="interim-suffix">(not yet available)</span>'), interimScreen(id), id);
  }
  const css = readFileSync(new URL("./interim.css", import.meta.url), "utf8");
  assert.match(css, /\.interim-suffix \{[^}]*color: var\(--text-muted\);/);
  assert.doesNotMatch(css.slice(css.indexOf(".interim-suffix")), /border|background/);
  assert.doesNotMatch(css, /border-inline-start|border-left|var\(--(int|status)/);
});
