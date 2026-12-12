import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type { DemoLoadView } from "../service/demo-load";

const noop = () => undefined;
const steps = [{ status: "ok", text: "cloud setup: setup-1 \"Demo billed export\", outcome aws.billed" }, { status: "done", text: "demo data: loaded for 2027-01" }];

async function render(view: DemoLoadView | null, l: "en" | "ko" | "ar" = "en", unreachable = false, busy = false) {
  const { DemoDataView } = await import("./DemoData");
  return renderToStaticMarkup(createElement(DemoDataView, { l, view, unreachable, busy, onStart: noop, onReload: noop }));
}

test("the header action is named in every design language and announces progress politely", async () => {
  for (const [l, name] of [["en", "Generate demo data"], ["ko", "데모 데이터 생성"], ["ar", "إنشاء بيانات العرض التجريبي"]] as const) {
    const html = await render({ state: "idle", steps: [] }, l);
    assert.match(html, new RegExp(`<button type="button" class="header-control header-demo-start" aria-describedby="header-demo-status">${name}</button>`));
    assert.match(html, /<p class="header-demo-status" id="header-demo-status" role="status"><\/p>/);
    assert.doesNotMatch(html, /header-demo-steps|header-demo-reload/);
  }
});

test("a running load disables the action and counts finished steps", async () => {
  const html = await render({ state: "running", steps: [steps[0], { status: "skip", text: "attribution activation" }] });
  assert.match(html, /class="header-control header-demo-start" disabled=""/);
  assert.match(html, /role="status">Generating demo data… 2 steps done<\/p>/);
  assert.doesNotMatch(html, /header-demo-steps/);
  assert.match(await render(null, "en", false, true), /disabled=""/);
});

test("a finished load offers a reload and lists its steps left to right", async () => {
  const html = await render({ state: "done", steps });
  assert.match(html, /disabled=""/);
  assert.match(html, /role="status">Demo data is ready\. Reload the screen to see it\.<\/p>/);
  assert.match(html, /<button type="button" class="header-control header-demo-reload">Reload screen<\/button>/);
  assert.match(html, /<details class="header-demo-steps"><summary>Steps<\/summary><ol><li><bdi dir="ltr">ok cloud setup: setup-1 &quot;Demo billed export&quot;, outcome aws.billed<\/bdi><\/li>/);
  const ko = await render({ state: "done", steps }, "ko");
  assert.match(ko, /화면 다시 불러오기/);
});

test("a failed or unreachable load lets the person try again without a reload", async () => {
  const failed = await render({ state: "failed", steps: [{ status: "fail", text: "upload: 422 invalid_request" }] }, "ar");
  assert.doesNotMatch(failed, /disabled=""|header-demo-reload/);
  assert.match(failed, /تعذّر إنشاء بيانات العرض التجريبي/);
  assert.match(failed, /<bdi dir="ltr">fail upload: 422 invalid_request<\/bdi>/);
  const unreachable = await render(null, "en", true);
  assert.match(unreachable, /role="status">The demo data service did not answer\. Try again\.<\/p>/);
  assert.doesNotMatch(unreachable, /disabled=""/);
});

test("data loaded before this page collapses the banner to one status line without actions", async () => {
  const { DemoDataView } = await import("./DemoData");
  for (const [l, text] of [["en", "Demo data is loaded."], ["ko", "데모 데이터가 로드되어 있습니다."], ["ar", "تم تحميل بيانات العرض التجريبي."]] as const) {
    const html = renderToStaticMarkup(createElement(DemoDataView, { l, view: { state: "done", steps }, unreachable: false, busy: false, loaded: true, onStart: noop, onReload: noop }));
    assert.match(html, /^<div class="header-demo header-demo-loaded">/);
    assert.ok(html.includes(text), l);
    assert.doesNotMatch(html, /header-demo-start|header-demo-reload|Reload the screen/);
    assert.equal([...html.matchAll(/<p /g)].length, 1);
  }
  assert.match(await render({ state: "done", steps }), /Reload the screen to see it/);
});

test("the header badge names one data source per session, the same on every screen", async () => {
  const { dataSourceKind, dataSourceLabel, DataSource } = await import("./DataSource");
  assert.equal(dataSourceKind(true, true), "demo");
  assert.equal(dataSourceKind(true, false), "service");
  assert.equal(dataSourceKind(false, true), "preview");
  assert.equal(dataSourceLabel("en", "demo"), "Demo data");
  assert.equal(dataSourceLabel("ko", "service"), "서비스 데이터");
  assert.equal(dataSourceLabel("ar", "preview"), "بيانات المعاينة");
  const a = renderToStaticMarkup(createElement(DataSource, { l: "en", source: "demo", detail: "Work service not connected" }));
  const b = renderToStaticMarkup(createElement(DataSource, { l: "en", source: "demo", detail: "Collected FOCUS samples" }));
  const badge = (h: string) => /<span class="data-source-badge"[^>]*>([^<]*)<\/span>/.exec(h)![1];
  assert.equal(badge(a), "Demo data");
  assert.equal(badge(a), badge(b));
  assert.doesNotMatch(a + b, /Sample data|>Not connected</);
  const app = readFileSync(new URL("./App.tsx", import.meta.url), "utf8");
  assert.match(app, /source=\{dataSourceKind\(!!serviceSession, demoServer\)\}/);
  assert.equal(app.includes("sampleData"), false);
});
