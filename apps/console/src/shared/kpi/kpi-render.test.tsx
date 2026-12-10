import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { renderToStaticMarkup } from "react-dom/server";
import { KpiGroup, KpiTile, figureOverflows } from "./KpiTile";
import { balancedColumns, columnVars } from "./columns";
import { kpiCopy } from "./copy";

const langs = ["en", "ko", "ar"] as const;
const text = (h: string) => h.replace(/<[^>]+>/g, " ").replace(/\s+/g, " ").trim();
const boxes = readFileSync(fileURLToPath(new URL("../boxes.css", import.meta.url)), "utf8");
const rule = (selector: string) => {
  const at = boxes.indexOf(`\n${selector} {`);
  assert.ok(at >= 0, selector);
  return boxes.slice(at, boxes.indexOf("}", at));
};

test("kpi: the value keeps the exact supplied string and shows its unit next to it", () => {
  const html = renderToStaticMarkup(<KpiTile locale="en" label="Source cost" value="USD 1234567.890000000000000001" unit="per month" />);
  assert.match(html, /<span class="kpi-value">USD 1234567\.890000000000000001<\/span><span class="kpi-unit">per month<\/span>/);
  assert.equal(text(html), "Source cost USD 1234567.890000000000000001 per month");
});

test("kpi: zero renders as 0 and unknown renders as Not available, never as 0", () => {
  const zero = renderToStaticMarkup(<KpiTile locale="en" label="Held" value={0} />);
  assert.equal(text(zero), "Held 0");
  for (const l of langs) {
    const unknown = renderToStaticMarkup(<KpiTile locale={l} label="Held" state="unavailable" />);
    assert.doesNotMatch(text(unknown), /\b0\b/);
    assert.doesNotMatch(unknown, /kpi-value/);
    assert.match(unknown, /data-kpi-message="unavailable"/);
  }
  assert.equal(text(renderToStaticMarkup(<KpiTile locale="en" label="Held" state="unavailable" />)), "Held Not available");
  assert.equal(text(renderToStaticMarkup(<KpiTile locale="ko" label="Held" state="unavailable" />)), "Held 확인 불가");
  assert.equal(text(renderToStaticMarkup(<KpiTile locale="en" label="Rows" state="empty" message="No matching rows" />)), "Rows No matching rows");
});

test("kpi: the error state is worded with an Error lead, not colour alone", () => {
  assert.equal(text(renderToStaticMarkup(<KpiTile locale="en" label="Held" state="error" />)), "Held Error: Could not be read");
  assert.equal(text(renderToStaticMarkup(<KpiTile locale="ar" label="Held" state="error" message="x" />)), "Held خطأ: x");
});

test("kpi: a delta states direction in words with the supplied signed value and comparison", () => {
  const up = text(renderToStaticMarkup(<KpiTile locale="en" label="Cost" value="USD 10.00" delta={{ direction: "increase", value: "+2.50", comparison: "from October" }} />));
  assert.equal(up, "Cost USD 10.00 Increase +2.50 from October");
  const down = renderToStaticMarkup(<KpiTile locale="ko" label="Cost" value="1" delta={{ direction: "decrease", value: "-1", comparison: "전월 대비" }} />);
  assert.match(text(down), /감소 -1 전월 대비/);
  assert.match(down, /data-direction="decrease"/);
  assert.match(text(renderToStaticMarkup(<KpiTile locale="ar" label="C" value="1" delta={{ direction: "unchanged", value: "0", comparison: "" }} />)), /دون تغيير 0/);
  assert.doesNotMatch(renderToStaticMarkup(<KpiTile locale="en" label="C" state="unavailable" delta={{ direction: "increase", value: "+1", comparison: "" }} />), /kpi-delta/);
  assert.doesNotMatch(renderToStaticMarkup(<KpiTile locale="en" label="C" value="1" />), /kpi-delta/);
});

test("kpi: loading shows a static skeleton with a visually hidden word and a busy group", () => {
  for (const l of langs) {
    const html = renderToStaticMarkup(<KpiTile locale={l} label="Held" state="loading" value="9" />);
    assert.match(html, /aria-busy="true"/);
    assert.match(html, /<span class="kpi-skeleton" aria-hidden="true"><\/span>/);
    assert.match(html, /class="sr-only"/);
    assert.doesNotMatch(html, />9</);
  }
  assert.doesNotMatch(rule(".kpi-skeleton"), /animation/);
  assert.doesNotMatch(boxes, /@keyframes (?!kpi-edge-fade)/);
});

test("kpi: each tile is a group named by its label, and the value is not repeated in a name", () => {
  const html = renderToStaticMarkup(
    <KpiGroup label="Cost summary">
      <KpiTile locale="en" label="Held" value="3" status={{ tone: "warning", text: "Partial" }} />
      <KpiTile locale="en" label="Open" value="4" href="#/x" data={{ "data-cell": "open" }} />
    </KpiGroup>,
  );
  const groups = [...html.matchAll(/<div role="group" aria-labelledby="([^"]+)"/g)].map((m) => m[1]);
  assert.equal(groups.length, 2);
  for (const id of groups) assert.match(html, new RegExp(`id="${id}"`));
  assert.doesNotMatch(html, /aria-label="[^"]*\d/);
  assert.equal((text(html).match(/\b3\b/g) ?? []).length, 1);
  assert.match(html, /<section class="kpi-group" aria-label="Cost summary"/);
  assert.match(html, /<a id="[^"]+" class="kpi-label kpi-link" href="#\/x">Open<\/a>/);
  assert.match(html, /data-tone="warning"/);
  assert.match(text(html), /Held Partial 3/);
});

test("kpi: a figure is a focusable named region only while its value overflows", () => {
  assert.equal(figureOverflows({ scrollWidth: 400, clientWidth: 300 }), true);
  assert.equal(figureOverflows({ scrollWidth: 301, clientWidth: 300 }), false);
  const html = renderToStaticMarkup(<KpiTile locale="en" label="USD" value="USD 1" />);
  assert.doesNotMatch(html, /tabindex|role="region"/);
  const region = rule(".kpi-figure[role=\"region\"]");
  assert.match(region, /direction: ltr;/);
  assert.match(region, /overflow-x: scroll;/);
  assert.match(region, /scrollbar-width: thin;/);
  assert.match(region, /animation-timeline: scroll\(self inline\);/);
  assert.match(region, /mask-image: linear-gradient\(to right, var\(--text-body\), var\(--text-body\) calc\(100% - var\(--kpi-fade-end\)\), transparent\);/);
  assert.match(boxes, /@keyframes kpi-edge-fade {\n  0%,\n  92% {\n    --kpi-fade-end: var\(--space-32\);\n  }\n  100% {\n    --kpi-fade-end: 0px;/);
  assert.match(rule(".kpi-tile:has(> .kpi-figure:focus-visible)"), /outline: var\(--focus-ring-width\) solid var\(--focus-ring\);/);
  for (const [l, hint] of [["en", "Scroll to see the full amount"], ["ko", "전체 금액을 보려면 스크롤하세요"], ["ar", "مرّر لرؤية المبلغ كاملاً"]] as const) assert.equal(kpiCopy.scrollHint(l), hint);
  assert.doesNotMatch(html, /kpi-scroll-hint/);
});

test("kpi: balanced columns never leave a single orphan cell", () => {
  for (let n = 1; n <= 12; n++) {
    for (let max = 1; max <= 6; max++) {
      const c = balancedColumns(n, max);
      assert.ok(c >= 1 && c <= Math.max(1, max), `${n}/${max}`);
      if (c > 1) assert.notEqual(n % c, 1, `${n} tiles in ${c} columns`);
    }
  }
  assert.equal(balancedColumns(6, 6), 6);
  assert.equal(balancedColumns(6, 5), 3);
  assert.equal(balancedColumns(4, 3), 2);
  assert.equal(balancedColumns(3, 2), 1);
  assert.deepEqual(columnVars(4), { "--kpi-c2": "2", "--kpi-c3": "2", "--kpi-c4": "4", "--kpi-c5": "4", "--kpi-c6": "4" });
});

test("kpi: styles use the kpi-value role, tabular figures and console containers", () => {
  const value = rule(".kpi-value");
  assert.match(value, /font-size: var\(--font-size-kpi-value\)/);
  assert.match(value, /line-height: var\(--line-height-kpi-value\)/);
  assert.match(value, /font-weight: var\(--weight-bold\)/);
  assert.match(value, /font-variant-numeric: tabular-nums/);
  assert.match(value, /white-space: nowrap/);
  assert.match(rule(".kpi-label"), /font-size: var\(--font-size-label\)/);
  const tile = rule(".kpi-tile");
  assert.match(tile, /flex: 1 1 calc\(\(100% - \(var\(--kpi-cols\) - 1\) \* var\(--container-gap\)\) \/ var\(--kpi-cols\)\)/);
  assert.match(tile, /border: var\(--border-width\) solid var\(--border-container\)/);
  assert.match(tile, /border-radius: var\(--radius-md\)/);
  assert.match(tile, /box-shadow: var\(--elev-1\)/);
  assert.doesNotMatch(tile, /min-(inline-size|width)|overflow/);
  const kpi = boxes.slice(boxes.indexOf(".kpi-group {"), boxes.indexOf(":where(p)"));
  const narrowAt = kpi.indexOf("@media (max-width: 767px) {");
  const narrow = kpi.slice(narrowAt, kpi.indexOf("\n}\n", narrowAt));
  const wide = kpi.replace(narrow, "").replace(rule(".kpi-figure[role=\"region\"]"), "");
  assert.doesNotMatch(wide, /overflow/);
  assert.doesNotMatch(kpi, /overflow-wrap|word-break|text-overflow|overflow: hidden|overflow-x: hidden|minmax\(0/);
  assert.match(narrow, /\.kpi-tile {\n    min-inline-size: 0;/);
  assert.match(narrow, /\.kpi-figure {\n    max-inline-size: 100%;\n    overflow-x: auto;/);
  assert.match(rule(".kpi-grid > .kpi-tile:last-child:nth-child(odd):not(:first-child)"), /flex-grow: 0/);
  assert.match(rule(".kpi-tile:has(.kpi-link):hover"), /border-color: var\(--border-input\)/);
  assert.doesNotMatch(kpi.replaceAll("linear-gradient(to right", ""), /(?<![-\w])(left|right)\b/);
  for (const m of kpi.matchAll(/(?<![-\w])border(?!-color)(-[\w-]+)?(?<!-radius): ([^;]+);/g)) assert.match(m[2], /^var\(--border-width\) solid var\(--border-container\)$/);
});

test("kpi: the value wraps only below a 480px group, tiles shrink only below a 768px viewport, and standard groups step by 160px and wide groups by 320px per column", () => {
  assert.match(boxes, /@container \(max-width: 479px\) {\n  \.kpi-value {\n    white-space: normal;/);
  for (const [width, at] of [["standard", [320, 480, 640, 800, 960]], ["wide", [640, 960, 1280, 1600, 1920]]] as const) {
    at.forEach((px, i) => {
      assert.match(boxes, new RegExp(`@container \\(min-width: ${px}px\\) {\\n  \\.kpi-group\\[data-kpi-width="${width}"\\] \\.kpi-grid {\\n    --kpi-cols: var\\(--kpi-c${i + 2}\\);`));
    });
  }
  const html = renderToStaticMarkup(<KpiGroup width="wide"><KpiTile locale="en" label="a" value="1" /><KpiTile locale="en" label="b" value="2" /><KpiTile locale="en" label="c" value="3" /></KpiGroup>);
  assert.match(html, /data-kpi-width="wide"/);
  assert.match(html, /--kpi-count:3/);
  assert.match(html, /--kpi-c2:1;--kpi-c3:3/);
  assert.match(renderToStaticMarkup(<KpiGroup><KpiTile locale="en" label="a" value="1" /></KpiGroup>), /data-kpi-width="standard"/);
});
