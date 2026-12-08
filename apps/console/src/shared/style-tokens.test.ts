import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync, readdirSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import { fileURLToPath } from "node:url";
import { foundationDebt } from "./style-token-baseline.ts";

type Declaration = { file: string; selector: string; prop: string; value: string };

const src = fileURLToPath(new URL("..", import.meta.url));
const foundations = fileURLToPath(new URL("../../../../packages/design-system/styles/", import.meta.url));

function walk(dir: string, pattern: RegExp): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    if (statSync(path).isDirectory()) return walk(path, pattern);
    return pattern.test(name) ? [path] : [];
  });
}

function declarations(text: string, file: string): Declaration[] {
  const out: Declaration[] = [];
  const clean = text.replace(/\/\*[\s\S]*?\*\//g, "");
  const blocks: { selector: string; keyframes: boolean }[] = [];
  let start = 0;
  let depth = 0;
  let quote = "";
  for (let i = 0; i < clean.length; i++) {
    const c = clean[i];
    if (quote) {
      if (c === "\\") i++;
      else if (c === quote) quote = "";
      continue;
    }
    if (c === '"' || c === "'") quote = c;
    else if (c === "(") depth++;
    else if (c === ")") depth--;
    else if (c === "{") {
      const prelude = clean.slice(start, i).trim();
      const parent = blocks[blocks.length - 1];
      blocks.push({ selector: prelude, keyframes: prelude.startsWith("@keyframes") || Boolean(parent?.keyframes) });
      start = i + 1;
    } else if ((c === ";" && depth === 0) || c === "}") {
      const block = blocks[blocks.length - 1];
      const raw = clean.slice(start, i);
      const colon = raw.indexOf(":");
      if (block && !block.keyframes && !block.selector.startsWith("@") && colon > 0) {
        out.push({ file, selector: block.selector.replace(/\s+/g, " "), prop: raw.slice(0, colon).trim(), value: raw.slice(colon + 1).trim() });
      }
      if (c === "}") blocks.pop();
      start = i + 1;
    }
  }
  return out;
}

function components(value: string): string[] {
  const out: string[] = [];
  let depth = 0;
  let current = "";
  for (const c of value) {
    if (c === "(") depth++;
    if (c === ")") depth--;
    if (/\s/.test(c) && depth === 0) {
      if (current) out.push(current);
      current = "";
    } else current += c;
  }
  if (current) out.push(current);
  return out;
}

const consoleCss = walk(src, /\.css$/).sort();
const all = consoleCss.flatMap((path) => declarations(readFileSync(path, "utf8"), relative(src, path)));
const values = all.filter((d) => !d.prop.startsWith("--"));

const fontSize = /^(var\(--(text-(12|13|14|15|16|18|20|24|28|32)|text-mono-14|ui-size|ui-small|ui-caption|type-(h1|h2|h3|metric|label|small|footer|body|table)-size|font-size-(page-title|section|subsection|body|label|table-header|meta|badge|kpi-value|mono)|density-font-size)\)|inherit)$/;
const fontWeight = /^(var\(--weight-(regular|strong|bold)\)|inherit)$/;
const spacingProp = /^(padding|margin|gap|row-gap|column-gap)(-(top|bottom|left|right|block|inline|block-start|block-end|inline-start|inline-end))?$/;
const spacingPart = /^(0|auto|inherit|initial|unset|!important|1px|-.+|var\(--[\w-]+\)|(calc|clamp|min|max)\(.+\)|\d*\.?\d+(%|ch|vw|vh|dvh|svh))$/;
const spacingWhitelist = new Map([
  ["modules/identity/pages/access/access.css|.live-panel[data-closable] > .live-step > h2:first-child|padding-inline-end", "112px"],
  ["modules/pricing/pages/infrastructure-cost/screen.css|.infra-table .infra-declare-row td|padding-inline-start", "60px"],
]);

test("console CSS values carry no colour literals", () => {
  const found = values.filter((d) => /#[0-9a-f]{3,8}\b|\b(rgba?|hsla?)\(/i.test(d.value));
  assert.deepEqual(found.map((d) => `${d.file} ${d.selector} ${d.prop}: ${d.value}`), []);
});

test("font sizes and weights use the type tokens", () => {
  const sizes = values.filter((d) => d.prop === "font-size" && !fontSize.test(d.value));
  const weights = values.filter((d) => d.prop === "font-weight" && !fontWeight.test(d.value));
  assert.deepEqual([...sizes, ...weights].map((d) => `${d.file} ${d.selector} ${d.prop}: ${d.value}`), []);
});

test("spacing uses the spacing tokens, zero, auto, negative offsets, hairlines or relative units", () => {
  const off = values.filter((d) => {
    if (!spacingProp.test(d.prop)) return false;
    if (spacingWhitelist.get(`${d.file}|${d.selector}|${d.prop}`) === d.value) return false;
    return components(d.value).some((part) => !spacingPart.test(part));
  });
  assert.deepEqual(off.map((d) => `${d.file} ${d.selector} ${d.prop}: ${d.value}`), []);
});

test("every referenced custom property is defined", () => {
  const foundationText = ["tokens.css", "console.css", "semantic.css", "visual.css"].map((name) => readFileSync(join(foundations, name), "utf8")).join("\n");
  const inline = walk(src, /\.tsx?$/).flatMap((path) => [...readFileSync(path, "utf8").matchAll(/["'`](--[\w-]+)["'`]/g)].map((m) => m[1]));
  const defined = new Set([
    ...[...foundationText.matchAll(/(--[\w-]+)\s*:/g)].map((m) => m[1]),
    ...all.filter((d) => d.prop.startsWith("--")).map((d) => d.prop),
    ...inline,
  ]);
  const missing = all.flatMap((d) => [...d.value.matchAll(/var\(\s*(--[\w-]+)/g)].map((m) => m[1]).filter((name) => !defined.has(name)).map((name) => `${d.file} ${d.selector} ${d.prop}: ${name}`));
  assert.deepEqual(missing, []);
});

type Category = (typeof categories)[number];

const categories = ["archive", "legacy", "duplicate", "colour", "shadow", "radius", "zIndex"] as const;
const archiveToken = /var\(\s*--hb-[\w-]+/g;
const legacyAlias = /var\(\s*--(navy|teal|line|muted|c-[\w-]+|ui-[\w-]+|type-(h1|h2|h3|metric|label|small|footer|body|table)-size)\s*[,)]/g;
const duplicateRole = /var\(\s*--(surface-(page|table-head|flow|disabled|hover|primary|brand)|border-(control|row|nav|section|header)|indicator-active)\s*[,)]/g;
const colourLiteral = /#[0-9a-f]{3,8}\b|\b(rgba?|hsla?)\(/gi;
const inlineColour = /\b(color|background\w*|fill|stroke|border\w*Color|outline\w*|boxShadow)\s*[:=]\s*\{?\s*["'`](#[0-9a-f]{3,8}\b|(rgba?|hsla?)\()/gi;

function count(counts: Map<string, Map<Category, number>>, file: string, category: Category, n: number) {
  if (n === 0) return;
  const row = counts.get(file) ?? new Map<Category, number>();
  row.set(category, (row.get(category) ?? 0) + n);
  counts.set(file, row);
}

function debt(list: Declaration[], scripts: { file: string; text: string }[] = []): Map<string, Map<Category, number>> {
  const counts = new Map<string, Map<Category, number>>();
  for (const d of list) {
    count(counts, d.file, "archive", d.value.match(archiveToken)?.length ?? 0);
    count(counts, d.file, "legacy", d.value.match(legacyAlias)?.length ?? 0);
    count(counts, d.file, "duplicate", d.value.match(duplicateRole)?.length ?? 0);
    count(counts, d.file, "colour", d.value.match(colourLiteral)?.length ?? 0);
    if (d.prop === "box-shadow" && !/^(none|inherit|initial|unset|var\(--elev-[123]\))$/.test(d.value)) count(counts, d.file, "shadow", 1);
    if (/^border(-[\w-]+)?-radius$/.test(d.prop) && !/^(0|0px|var\(--radius(-(xs|sm|md|lg|full))?\)|var\(--hb-radius\)|inherit)$/.test(d.value)) count(counts, d.file, "radius", 1);
    if (d.prop === "z-index" && /^-?\d+$/.test(d.value) && d.value !== "0") count(counts, d.file, "zIndex", 1);
  }
  for (const s of scripts) count(counts, s.file, "colour", s.text.match(inlineColour)?.length ?? 0);
  return counts;
}

const scripts = walk(src, /\.tsx?$/).filter((path) => !/\.test\.tsx?$/.test(path)).map((path) => ({ file: relative(src, path), text: readFileSync(path, "utf8") }));

function flat(counts: Map<string, Map<Category, number>>): Map<string, number> {
  return new Map([...counts].flatMap(([file, row]) => [...row].map(([category, n]) => [`${file} ${category}`, n] as [string, number])));
}

const allowed = new Map(Object.entries(foundationDebt).flatMap(([file, row]) => Object.entries(row).map(([category, n]) => [`${file} ${category}`, n] as [string, number])));

test("console CSS and inline styles add no foundation debt beyond the baseline, per category", () => {
  const over = [...flat(debt(all, scripts))].filter(([key, n]) => n > (allowed.get(key) ?? 0)).map(([key, n]) => `${key}: ${n} > ${allowed.get(key) ?? 0}`);
  assert.deepEqual(over, []);
});

test("the foundation debt baseline only shrinks and names known categories", () => {
  const current = flat(debt(all, scripts));
  const stale = [...allowed].filter(([key, n]) => (current.get(key) ?? 0) < n || !categories.includes(key.split(" ")[1] as Category)).map(([key, n]) => `${key}: ${current.get(key) ?? 0} < ${n}`);
  assert.deepEqual(stale, []);
});

test("the debt counter separates its categories", () => {
  const parsed = declarations(".x { color: var(--hb-ink); background: var(--c-subtle); border-color: #fff; outline-color: rgb(0 0 0); padding: var(--line-height-body) var(--lines); --navy: var(--fill-primary); border-block-end: 1px solid var(--border-row); box-shadow: 0 1px var(--border-divider); border-radius: 4px; z-index: 5; } .y { box-shadow: none; border-radius: 0; z-index: var(--z-raised); } .z { box-shadow: var(--elev-2); border-radius: var(--radius-md); }", "fixture.css");
  const inline = [{ file: "fixture.tsx", text: '<b style={{ color: "#fff", backgroundColor: "var(--surface-base)" }} /><a href="#add" />' }];
  assert.deepEqual(Object.fromEntries([...flat(debt(parsed, inline))]), {
    "fixture.css archive": 1,
    "fixture.css legacy": 1,
    "fixture.css colour": 2,
    "fixture.css duplicate": 1,
    "fixture.css shadow": 1,
    "fixture.css radius": 1,
    "fixture.css zIndex": 1,
    "fixture.tsx colour": 1,
  });
});

test("the guard reads declaration values, not selectors", () => {
  const parsed = declarations('label:has(#b06-search) { color: var(--text-muted); padding: var(--space-8) 1px; }', "fixture.css");
  assert.deepEqual(parsed, [
    { file: "fixture.css", selector: "label:has(#b06-search)", prop: "color", value: "var(--text-muted)" },
    { file: "fixture.css", selector: "label:has(#b06-search)", prop: "padding", value: "var(--space-8) 1px" },
  ]);
  assert.ok(consoleCss.length > 0);
});

test("overflowing table scrollers fade the hidden edge and data tables scroll instead of compressing", () => {
  const css = readFileSync(join(src, "shared/table/table.css"), "utf8");
  const rule = (selector: string) => {
    const at = css.indexOf(selector + " {");
    assert.ok(at >= 0, selector);
    return css.slice(at, css.indexOf("}", at));
  };
  const scroller = rule("#content :is(div, figure):has(> table)");
  assert.match(scroller, /animation: table-edge-fade linear both;/);
  assert.match(scroller, /animation-timeline: scroll\(self inline\);/);
  assert.match(scroller, /mask-image: linear-gradient\(to right, transparent, var\(--text-body\) var\(--table-fade-start\), var\(--text-body\) calc\(100% - var\(--table-fade-end\)\), transparent\);/);
  assert.match(scroller, /--table-fade-start: 0px;/);
  assert.match(scroller, /--table-fade-end: 0px;/);
  assert.match(rule('[dir="rtl"] #content :is(div, figure):has(> table)'), /linear-gradient\(to left,/);
  const frames = css.slice(css.indexOf("@keyframes table-edge-fade"), css.indexOf("#content :is(div, figure):has(> table) {"));
  assert.match(frames, /0% \{\s*--table-fade-start: 0px;\s*--table-fade-end: var\(--space-32\);/);
  assert.match(frames, /100% \{\s*--table-fade-start: var\(--space-32\);\s*--table-fade-end: 0px;/);
  assert.match(css, /@property --table-fade-start \{[^}]*initial-value: 0px;/);
  assert.match(css, /@property --table-fade-end \{[^}]*initial-value: 0px;/);
  assert.match(rule("  #content .data-table"), /table-layout: auto;/);
  assert.match(rule("  #content .data-table tbody td > button"), /white-space: nowrap;/);
});
