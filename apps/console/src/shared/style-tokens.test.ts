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

const fontSize = /^(var\(--(text-(12|13|14|16|18|20|24|32)|text-mono-14|ui-size|ui-small|ui-caption|type-(h1|h2|h3|metric|label|small|footer|body|table)-size|font-size-(page-title|section|subsection|body|label|table-header|meta|badge|kpi-value|mono)|density-font-size)\)|inherit)$/;
const fontWeight = /^(var\(--weight-(regular|strong)\)|inherit)$/;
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
  const foundationText = ["tokens.css", "console.css", "semantic.css"].map((name) => readFileSync(join(foundations, name), "utf8")).join("\n");
  const inline = walk(src, /\.tsx?$/).flatMap((path) => [...readFileSync(path, "utf8").matchAll(/["'`](--[\w-]+)["'`]/g)].map((m) => m[1]));
  const defined = new Set([
    ...[...foundationText.matchAll(/(--[\w-]+)\s*:/g)].map((m) => m[1]),
    ...all.filter((d) => d.prop.startsWith("--")).map((d) => d.prop),
    ...inline,
  ]);
  const missing = all.flatMap((d) => [...d.value.matchAll(/var\(\s*(--[\w-]+)/g)].map((m) => m[1]).filter((name) => !defined.has(name)).map((name) => `${d.file} ${d.selector} ${d.prop}: ${name}`));
  assert.deepEqual(missing, []);
});

const archiveToken = /var\(\s*--hb-[\w-]+/g;
const legacyAlias = /var\(\s*--(navy|teal|line|muted|c-[\w-]+|ui-[\w-]+|type-(h1|h2|h3|metric|label|small|footer|body|table)-size)\s*[,)]/g;
const colourLiteral = /#[0-9a-f]{3,8}\b|\b(rgba?|hsla?)\(/gi;

function debt(list: Declaration[]): Map<string, number> {
  const counts = new Map<string, number>();
  for (const d of list) {
    const n = [archiveToken, legacyAlias, colourLiteral].reduce((sum, re) => sum + (d.value.match(re)?.length ?? 0), 0);
    if (n > 0) counts.set(d.file, (counts.get(d.file) ?? 0) + n);
  }
  return counts;
}

test("console CSS adds no archive tokens, legacy aliases or colour literals beyond the baseline", () => {
  const current = debt(all);
  const over = [...current].filter(([file, n]) => n > (foundationDebt[file] ?? 0)).map(([file, n]) => `${file}: ${n} > ${foundationDebt[file] ?? 0}`);
  assert.deepEqual(over, []);
});

test("the foundation debt baseline only shrinks and names existing files", () => {
  const current = debt(all);
  const stale = Object.entries(foundationDebt).filter(([file, n]) => (current.get(file) ?? 0) < n).map(([file, n]) => `${file}: ${current.get(file) ?? 0} < ${n}`);
  assert.deepEqual(stale, []);
});

test("the debt counter sees archive tokens, legacy aliases and colour literals", () => {
  const parsed = declarations(".x { color: var(--hb-ink); background: var(--c-subtle); border-color: #fff; outline-color: rgb(0 0 0); padding: var(--line-height-body) var(--lines); --navy: var(--fill-primary); }", "fixture.css");
  assert.deepEqual([...debt(parsed)], [["fixture.css", 4]]);
});

test("the guard reads declaration values, not selectors", () => {
  const parsed = declarations('label:has(#b06-search) { color: var(--text-muted); padding: var(--space-8) 1px; }', "fixture.css");
  assert.deepEqual(parsed, [
    { file: "fixture.css", selector: "label:has(#b06-search)", prop: "color", value: "var(--text-muted)" },
    { file: "fixture.css", selector: "label:has(#b06-search)", prop: "padding", value: "var(--space-8) 1px" },
  ]);
  assert.ok(consoleCss.length > 0);
});
