import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const foundations = fileURLToPath(new URL("../../../../packages/design-system/styles/", import.meta.url));

function rootTokens(text: string): Map<string, string> {
  const out = new Map<string, string>();
  const clean = text.replace(/\/\*[\s\S]*?\*\//g, "");
  let depth = 0;
  let start = 0;
  let selector = "";
  for (let i = 0; i < clean.length; i++) {
    const c = clean[i];
    if (c === "{") {
      if (depth === 0) selector = clean.slice(start, i).trim();
      depth++;
      start = i + 1;
    } else if (c === "}" || c === ";") {
      if (depth === 1 && selector === ":root") {
        const m = /^\s*(--[\w-]+)\s*:\s*([\s\S]+?)\s*$/.exec(clean.slice(start, i));
        if (m) out.set(m[1], m[2]);
      }
      if (c === "}") depth--;
      start = i + 1;
    }
  }
  return out;
}

const tokens = new Map(["tokens.css", "console.css", "semantic.css"].flatMap((name) => [...rootTokens(readFileSync(join(foundations, name), "utf8"))]));

function colour(name: string, seen: string[] = []): string {
  assert.ok(!seen.includes(name), `cycle at ${name}`);
  const value = tokens.get(name);
  assert.ok(value, `${name} is undefined`);
  const ref = /^var\((--[\w-]+)\)$/.exec(value);
  if (ref) return colour(ref[1], [...seen, name]);
  assert.match(value, /^#([0-9a-f]{3}|[0-9a-f]{6})$/i, `${name} is not a hex colour`);
  return value;
}

function luminance(hex: string): number {
  const h = hex.length === 4 ? [...hex.slice(1)].map((c) => c + c).join("") : hex.slice(1);
  const [r, g, b] = [0, 2, 4].map((i) => {
    const c = parseInt(h.slice(i, i + 2), 16) / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrast(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

function below(pairs: [string, string][], minimum: number): string[] {
  return pairs
    .map(([fg, bg]) => [fg, bg, contrast(colour(fg), colour(bg))] as const)
    .filter(([, , ratio]) => ratio < minimum)
    .map(([fg, bg, ratio]) => `${fg} on ${bg}: ${ratio.toFixed(2)}`);
}

const tones = ["neutral", "info", "success", "warning", "danger"];
const surfaces = ["--surface-base", "--surface-muted", "--surface-active"];

test("every status foreground reaches 4.5:1 on its own background and on the base surface", () => {
  const pairs = tones.flatMap((tone): [string, string][] => [
    [`--status-${tone}-fg`, `--status-${tone}-bg`],
    [`--status-${tone}-fg`, "--surface-base"],
  ]);
  assert.deepEqual(below(pairs, 4.5), []);
});

test("text tokens reach 4.5:1 on the surfaces they are used on", () => {
  const pairs: [string, string][] = [
    ...["--text-body", "--text-muted", "--text-link", "--text-disabled"].flatMap((fg) => surfaces.map((bg): [string, string] => [fg, bg])),
    ["--text-label", "--surface-base"],
    ["--text-label", "--surface-muted"],
    ["--text-on-primary", "--fill-primary"],
    ["--text-on-primary", "--fill-primary-hover"],
  ];
  assert.deepEqual(below(pairs, 4.5), []);
});

test("the focus ring reaches 3:1 against the page surfaces it is drawn on", () => {
  assert.deepEqual(below([["--focus-ring", "--surface-base"], ["--focus-ring", "--surface-muted"]], 3), []);
});

test("the contrast formula matches the WCAG reference points", () => {
  assert.equal(contrast("#000000", "#ffffff").toFixed(2), "21.00");
  assert.equal(contrast("#ffffff", "#ffffff").toFixed(2), "1.00");
  assert.equal(contrast("#2e7d4f", "#e8f3ec").toFixed(2), "4.44");
});
