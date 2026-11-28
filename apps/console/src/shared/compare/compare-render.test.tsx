import { test } from "node:test";
import assert from "node:assert/strict";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type { Locale } from "../types";
import { pick } from "../state-view/copy";
import { Compare, type CompareRow } from "./Compare";
import { refusal, type Side } from "./compare-model";
import { words } from "./copy";

const side = (over: Partial<Side>): Side => ({ label: "Before", revision: "r1", readAt: "2026-11-29T09:00:00Z", scope: "le-1", ...over });
const rows: CompareRow[] = [{ key: "a", label: "Rate", before: "1.00", after: "1.20", change: "+0.20" }, { key: "b", label: "Fee", before: null, after: "5.00" }];

test("both sides show their fixed revision and read time, and absent values are named, in every language", () => {
  for (const l of ["en", "ko", "ar"] as Locale[]) {
    const html = renderToStaticMarkup(createElement(Compare, { l, before: side({}), after: side({ label: "After", revision: "r2", readAt: "2026-11-29T10:00:00Z" }), rows }));
    assert.ok(html.includes("r1") && html.includes("r2"), l);
    assert.ok(html.includes(pick(l, words.readAt)) && html.includes(pick(l, words.absent)) && html.includes(pick(l, words.noChange)), l);
    assert.ok(html.includes("+0.20") && html.includes("1.20"), l);
    assert.equal(/data-refused/.test(html), false, l);
  }
});

test("no comparison is shown without two different fixed revisions of the same scope", () => {
  assert.equal(refusal(side({}), side({ revision: " " })), "missing-revision");
  assert.equal(refusal(side({}), side({})), "same-revision");
  assert.equal(refusal(side({}), side({ revision: "r2", scope: "le-2" })), "other-scope");
  assert.equal(refusal(side({}), side({ revision: "r2" })), null);
  for (const [after, key] of [[side({ revision: "" }), "missingRevision"], [side({}), "sameRevision"], [side({ revision: "r2", scope: "le-9" }), "otherScope"]] as const) {
    const html = renderToStaticMarkup(createElement(Compare, { l: "en", before: side({}), after, rows }));
    assert.ok(html.includes(pick("en", words[key])), key);
    assert.equal(html.includes("+0.20") || html.includes("<table"), false, key);
  }
});

test("the compare part computes no differences", async () => {
  const { readFileSync } = await import("node:fs");
  for (const f of ["Compare.tsx", "compare-model.ts"]) assert.equal(/parseFloat|Number\(|Math\.|\s[-+*/]\s*\d/.test(readFileSync(new URL(f, import.meta.url), "utf8")), false, f);
});
