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

test("the unavailable view names no reason, shows no object data and offers one link back", async () => {
  const { ObjectGone } = await import("./ObjectGone");
  for (const l of ["en", "ko", "ar"] as const) {
    const html = renderToStaticMarkup(createElement(ObjectGone, { l, listHref: "#/invoices?lang=" + l, listLabel: "Invoices" }));
    assert.equal((html.match(/<a /g) ?? []).length, 1);
    assert.equal(/<button|deleted|unpublished|permission|삭제|권한|محذوف|صلاحية/.test(html), false);
    assert.match(html, /<h2 /);
  }
});
