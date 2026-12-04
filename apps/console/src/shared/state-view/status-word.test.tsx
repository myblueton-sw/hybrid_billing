import { test } from "node:test";
import assert from "node:assert/strict";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { StatusWord, statusLead, statusWords } from "./StatusWord";

test("every status word has three languages and renders as a leading strong word with a colon", () => {
  for (const kind of Object.keys(statusWords) as (keyof typeof statusWords)[]) {
    for (const l of ["en", "ko", "ar"] as const) {
      const lead = statusLead(l, kind);
      assert.ok(lead.length > 1 && lead.endsWith(":"), `${kind} ${l}`);
      const html = renderToStaticMarkup(createElement("p", null, createElement(StatusWord, { l, kind }), "Body"));
      assert.equal(html, `<p><strong class="status-word" data-status="${kind}">${lead}</strong> Body</p>`);
    }
  }
  assert.deepEqual(
    (["en", "ko", "ar"] as const).map((l) => (["blocked", "action", "failed", "notConnected", "note"] as const).map((kind) => statusLead(l, kind))),
    [
      ["Blocked:", "Needs action:", "Failed:", "Not connected:", "Note:"],
      ["차단:", "조치 필요:", "실패:", "연결되지 않음:", "참고:"],
      ["محظور:", "يلزم إجراء:", "تعذّر:", "غير متصل:", "ملاحظة:"],
    ],
  );
});
