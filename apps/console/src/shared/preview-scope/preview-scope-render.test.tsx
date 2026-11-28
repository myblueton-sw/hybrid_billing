import { test } from "node:test";
import assert from "node:assert/strict";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type { Locale } from "../types";
import { pick } from "../state-view/copy";
import { PreviewScope } from "./PreviewScope";
import { words } from "./copy";
import type { PreviewInput } from "./preview-scope-model";

const render = (l: Locale, preview: PreviewInput) => renderToStaticMarkup(createElement(PreviewScope, { l, preview }));

test("a passing sample is never shown as the whole set passing, in every language", () => {
  for (const l of ["en", "ko", "ar"] as Locale[]) {
    const partial = render(l, { shown: 50, total: 100000, check: { state: "finished", checked: 50, failed: 0 } });
    assert.ok(partial.includes(pick(l, words.sampleNote)), l);
    assert.ok(partial.includes("100,000") && partial.includes("50"), l);
    const passedLine = pick(l, words.passed).replace("{total}", "100,000");
    assert.equal(partial.includes(passedLine), false, l);
    assert.match(partial, /data-check="incomplete"/);
    const whole = render(l, { shown: 50, total: 100000, check: { state: "finished", checked: 100000, failed: 0 } });
    assert.match(whole, /data-check="passed"/);
    assert.ok(whole.includes(passedLine), l);
  }
});

test("an unknown total says so and an invalid count shows no sample line", () => {
  const open = render("ko", { shown: 50, total: null, check: { state: "not-run" } });
  assert.ok(open.includes("전체 수량은 아직 확인되지 않음") && open.includes(pick("ko", words.notRun)));
  const off = render("en", { shown: 60, total: 50, check: { state: "not-run" } });
  assert.ok(off.includes(pick("en", words.countsOff)) && !off.includes("Showing"));
});
