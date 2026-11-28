import { test } from "node:test";
import assert from "node:assert/strict";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type { Locale } from "../types";
import { pick } from "../state-view/copy";
import { EvidenceLink, type Evidence } from "./EvidenceLink";
import { kinds, words } from "./copy";

const ev = (over: Record<string, unknown>): Evidence => ({ reference: "ev-12", label: "Invoice source file", kind: "original", view: "allowed", originalExport: "allowed", ...over }) as Evidence;
const render = (l: Locale, e: Evidence, download = true) => renderToStaticMarkup(createElement(EvidenceLink, { l, evidence: e, onView: () => undefined, onDownload: download ? () => undefined : undefined }));

test("viewing and original download are separate permissions, in every language", () => {
  for (const l of ["en", "ko", "ar"] as Locale[]) {
    const both = render(l, ev({}));
    assert.ok(both.includes(pick(l, words.view)) && both.includes(pick(l, words.download)) && both.includes(pick(l, words.downloadNote)), l);
    const viewOnly = render(l, ev({ originalExport: "denied" }));
    assert.ok(viewOnly.includes(pick(l, words.view)) && !viewOnly.includes(pick(l, words.download)) && viewOnly.includes(pick(l, words.exportBlocked)), l);
    const exportOnly = render(l, ev({ view: "denied" }));
    assert.ok(exportOnly.includes(pick(l, words.viewDenied)) && exportOnly.includes(pick(l, words.download)), l);
    assert.ok(render(l, ev({ kind: "safe-copy", originalExport: undefined })).includes(pick(l, kinds["safe-copy"])), l);
  }
});

test("only an original can be downloaded, and only when export is allowed and wired", () => {
  for (const kind of ["candidate", "safe-copy", "confirmed"] as const) {
    const html = render("en", ev({ kind, originalExport: undefined }));
    assert.equal(html.includes(pick("en", words.download)) || html.includes(pick("en", words.exportBlocked)), false, kind);
  }
  assert.ok(render("en", ev({ originalExport: "retention-blocked" })).includes(pick("en", words.exportBlocked)));
  assert.equal(render("en", ev({}), false).includes(pick("en", words.download)), false);
});
