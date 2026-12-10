import { test } from "node:test";
import assert from "node:assert/strict";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

test("the view renders only the actions it is given, offers cancel only when cancellable, and never turns guidance into a control", async () => {
  const { StateView, offeredActions } = await import("./StateView");
  const cancel = { label: "Request cancellation", cancel: true };
  const view = { label: "View job" };
  assert.deepEqual(offeredActions({ kind: "loading", cancellable: false }, [cancel, view]), [view]);
  assert.deepEqual(offeredActions({ kind: "loading" }, [cancel, view]), [view]);
  assert.deepEqual(offeredActions({ kind: "loading", cancellable: true }, [cancel, view]), [cancel, view]);
  assert.deepEqual(offeredActions({ kind: "failure" }, [cancel]), []);
  const bare = renderToStaticMarkup(createElement(StateView, { l: "en", evidence: { kind: "blocked", code: "BLK-1" } }));
  assert.equal(/<button|<a /.test(bare), false);
  assert.match(bare, /role="status"/);
  const acted = renderToStaticMarkup(createElement(StateView, { l: "en", evidence: { kind: "failure" }, fromAction: true }));
  assert.match(acted, /role="alert"/);
  assert.match(acted, /tabindex="-1"/);
});

test("the six inline value marks render with six different texts and markers", async () => {
  const { ValueMark } = await import("./ValueMark");
  const values = [{ mark: "verified-zero", value: "0 KRW", basis: "no usage" }, { mark: "none" }, { mark: "not-aggregated" }, { mark: "unmeasurable" }, { mark: "unsupported" }, { mark: "outcome-unknown" }] as const;
  for (const l of ["en", "ko", "ar"] as const) {
    const html = values.map((value) => renderToStaticMarkup(createElement(ValueMark, { l, value })));
    assert.equal(new Set(html).size, 6);
    assert.equal(new Set(html.map((h) => h.match(/data-mark="([^"]+)"/)?.[1])).size, 6);
    assert.ok(html.every((h) => !/^<span[^>]*>0<\/span>$/.test(h) && h.replace(/<[^>]+>/g, "").trim().length > 0));
  }
});

test("loading shows a hidden static skeleton beside its text, and other states have none", async () => {
  const { StateView } = await import("./StateView");
  const loading = renderToStaticMarkup(createElement(StateView, { l: "en", evidence: { kind: "loading", scope: "May" } }));
  assert.match(loading, /<div class="state-view-skeleton" aria-hidden="true"><span><\/span><span><\/span><span><\/span><\/div>/);
  assert.match(loading, /aria-busy="true"/);
  for (const kind of ["none", "failure", "denied", "signed-out"] as const) {
    const html = renderToStaticMarkup(createElement(StateView, { l: "en", evidence: { kind } }));
    assert.equal(html.includes("state-view-skeleton"), false);
  }
});

test("the state sentence renders once under the title, and states without a pattern render none", async () => {
  const { StateView } = await import("./StateView");
  const loading = renderToStaticMarkup(createElement(StateView, { l: "en", evidence: { kind: "loading", scope: "May" } }));
  assert.match(loading, /<\/div><p class="state-view-sentence">Loading May\. No value is shown until the read finishes\.<\/p><div class="state-view-skeleton"/);
  const empty = renderToStaticMarkup(createElement(StateView, { l: "ko", evidence: { kind: "none" } }));
  assert.equal(empty.match(/state-view-sentence/g)?.length, 1);
  const blocked = renderToStaticMarkup(createElement(StateView, { l: "en", evidence: { kind: "blocked", code: "B-1" } }));
  assert.equal(blocked.includes("state-view-sentence"), false);
});
