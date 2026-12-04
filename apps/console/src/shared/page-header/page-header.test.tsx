import { test } from "node:test";
import assert from "node:assert/strict";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

test("the breadcrumb is a labelled list whose last item is current and not a link", async () => {
  const { PageHeader } = await import("./PageHeader");
  for (const l of ["en", "ko", "ar"] as const) {
    const html = renderToStaticMarkup(createElement(PageHeader, { l, crumbs: [{ label: "Settlement" }, { label: "Invoices", href: "#/invoices" }, { label: "Item" }], title: "Invoices", devId: "I01" }));
    assert.match(html, /<nav class="crumb page-header-crumbs" aria-label="[^"]+"><ol>/);
    assert.match(html, /<span aria-current="page">Item<\/span>/);
    assert.match(html, /<a href="#\/invoices">Invoices<\/a>/);
    assert.match(html, /<span class="page-header-plain">Settlement<\/span>/);
    assert.equal((html.match(/<h1>/g) ?? []).length, 1);
    assert.match(html, /<bdi dir="ltr" class="crumb-id">I01<\/bdi>/);
    const crumbText = (html.match(/<ol>.*<\/ol>/)?.[0] ?? "").replace(/<[^>]+>/g, "|");
    assert.equal(/[›»>\/\\]/.test(crumbText), false, crumbText);
  }
});

test("status and secondary tags carry words with a cue, and actions sit after the heading", async () => {
  const { PageHeader } = await import("./PageHeader");
  const html = renderToStaticMarkup(createElement(PageHeader, { l: "en", crumbs: [{ label: "A" }], title: "T", status: { label: "BLK-1", cue: "code" }, tags: [{ label: "Review candidate", cue: "plain" }], actions: createElement("button", { type: "button" }, "Run") }));
  assert.match(html, /data-cue="code"><bdi dir="ltr">BLK-1<\/bdi>/);
  assert.ok(html.indexOf("<h1>") < html.indexOf("page-header-actions"));
});

test("row 1 keeps the title at inline-start and the review cluster after it; actions follow in row 2", async () => {
  const { PageHeader } = await import("./PageHeader");
  const html = renderToStaticMarkup(createElement(PageHeader, { l: "en", crumbs: [{ label: "A" }, { label: "B" }], title: "T", review: createElement("section", { className: "design-review" }, "R"), actions: createElement("button", { type: "button" }, "Run") }));
  const crumbs = html.indexOf("page-header-crumbs"), title = html.indexOf('class="page-header-title"'), h1 = html.indexOf("<h1>"), review = html.indexOf("page-header-review"), actions = html.indexOf("page-header-actions");
  assert.ok(crumbs >= 0 && crumbs < title && title < h1 && h1 < review && review < actions, html);
  const row = html.slice(title, actions);
  assert.match(row, /<div class="page-header-heading"><h1>T<\/h1><\/div><div class="page-header-review"><section class="design-review">R<\/section><\/div><\/div>/);
});

test("a header without crumbs renders no breadcrumb, and a description sits below the title row", async () => {
  const { PageHeader } = await import("./PageHeader");
  const html = renderToStaticMarkup(createElement(PageHeader, { l: "ko", crumbs: [], title: "로그인", description: "설명" }));
  assert.equal(html.includes("<nav"), false);
  assert.equal(html.includes("page-header-review"), false);
  assert.ok(html.indexOf("<h1>") < html.indexOf('class="page-header-description"'));
});

test("the unavailable view names no reason, shows no object data and offers one link back", async () => {
  const { ObjectGone } = await import("./ObjectGone");
  for (const l of ["en", "ko", "ar"] as const) {
    const html = renderToStaticMarkup(createElement(ObjectGone, { l, listHref: "#/invoices?lang=" + l, listLabel: "Invoices" }));
    assert.equal((html.match(/<a /g) ?? []).length, 1);
    assert.equal(/<button|deleted|unpublished|permission|삭제|권한|محذوف|صلاحية/.test(html), false);
    assert.match(html, /<h2 /);
  }
});

test("a parent crumb with the same label as the page is shown once, as the current page", async () => {
  const { PageHeader } = await import("./PageHeader");
  const html = renderToStaticMarkup(createElement(PageHeader, { l: "en", crumbs: [{ label: "Reports" }, { label: "Reports" }], title: "Report views" }));
  assert.equal(html.match(/<li>/g)?.length, 1);
  assert.match(html, /<li><span aria-current="page">Reports<\/span><\/li>/);
  const same = renderToStaticMarkup(createElement(PageHeader, { l: "en", crumbs: [{ label: "Reports" }, { label: "Reports" }], title: "Reports" }));
  assert.equal(same.includes("<li>"), false, same);
});

test("a single crumb that only repeats the title is not shown", async () => {
  const { PageHeader } = await import("./PageHeader");
  const html = renderToStaticMarkup(createElement(PageHeader, { l: "en", crumbs: [{ label: "Reports" }], title: "Reports" }));
  assert.equal(html.includes("page-header-crumbs"), false, html);
  const withId = renderToStaticMarkup(createElement(PageHeader, { l: "en", crumbs: [{ label: "Reports" }], title: "Reports", devId: "R01" }));
  assert.equal(withId.includes("<nav"), false, withId);
  const parent = renderToStaticMarkup(createElement(PageHeader, { l: "en", crumbs: [{ label: "Settlement" }], title: "Reports" }));
  assert.ok(parent.includes('<span aria-current="page">Settlement</span>'), parent);
});
