import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const foundations = fileURLToPath(new URL("../../../../packages/design-system/styles/", import.meta.url));
const controls = readFileSync(fileURLToPath(new URL("./controls/controls.css", import.meta.url)), "utf8");
const tableCss = ["./table/table.css", "./table/data-table.css", "./list/list-pattern.css"].map((path) => readFileSync(fileURLToPath(new URL(path, import.meta.url)), "utf8")).join("\n");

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

const tokens = new Map(["tokens.css", "console.css", "semantic.css", "visual.css"].flatMap((name) => [...rootTokens(readFileSync(join(foundations, name), "utf8"))]));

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

test("cost chart series reach 3:1 against the plot and legend surfaces", () => {
  const series = ["--chart-series-1", "--chart-series-2", "--chart-series-3", "--chart-series-4", "--chart-series-5", "--chart-other"];
  const pairs = series.flatMap((fg) => ["--surface-base", "--surface-active"].map((bg): [string, string] => [fg, bg]));
  assert.deepEqual(below(pairs, 3), []);
});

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

function component(selector: string, name: string): string {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const body = new RegExp(`(?:^|\\n)${escaped}\\s*\\{([^}]*)\\}`).exec(controls)?.[1] ?? "";
  const ref = new RegExp(`${name}:\\s*var\\((--[\\w-]+)\\)`).exec(body)?.[1];
  assert.ok(ref, `${selector} ${name} is not a token reference`);
  return ref;
}

test("each status badge tone draws its own status pair at 4.5:1 or more", () => {
  const pairs = tones.map((tone): [string, string] => {
    const selector = `.status-badge[data-tone="${tone}"]`;
    const fg = component(selector, "--badge-fg");
    const bg = component(selector, "--badge-bg");
    assert.deepEqual([fg, bg], [`--status-${tone}-fg`, `--status-${tone}-bg`], tone);
    return [fg, bg];
  });
  assert.deepEqual(below(pairs, 4.5), []);
  assert.equal(colour(component('.status-badge[data-tone="success"]', "--badge-fg")), "#1d7a3e");
});

test("the destructive button text reaches 4.5:1 at rest and on hover", () => {
  const selector = '.button[data-variant="destructive"]';
  assert.deepEqual(below([
    [component(selector, "--button-fg"), "--surface-base"],
    [component(selector, "--button-hover-fg"), component(selector, "--button-hover-bg")],
  ], 4.5), []);
});

test("the 2026-12-08 console shell and canvas pairs reach 4.5:1 for text and 3:1 for control edges", () => {
  assert.deepEqual(below([
    ["--topbar-text", "--topbar-bg"],
    ["--topbar-text-secondary", "--topbar-bg"],
    ["--topbar-text-secondary", "--topbar-search-bg"],
    ["--topbar-text", "--topbar-search-bg"],
    ["--int", "--int-fill"],
    ["--text-body", "--surface-canvas"],
    ["--text-muted", "--surface-canvas"],
    ["--text-link", "--surface-canvas"],
    ["--n-text-tertiary", "--surface-base"],
    ["--flash-text", "--flash-info"],
    ["--flash-text", "--flash-success"],
    ["--flash-text", "--flash-error"],
    ["--text-on-primary", "--fill-primary-active"],
  ], 4.5), []);
  assert.deepEqual(below([
    ["--n-border-control", "--surface-base"],
    ["--n-border-control", "--surface-canvas"],
    ["--focus-ring", "--surface-canvas"],
    ["--topbar-search-border", "--topbar-bg"],
    ["--status-warning-icon", "--surface-base"],
  ], 3), []);
});

test("the top bar, interactive fill and control edge values reviewed on 2026-12-08 keep their ratios", () => {
  assert.equal(colour("--topbar-bg"), "#0f2236");
  assert.equal(colour("--topbar-text"), "#ffffff");
  assert.equal(colour("--topbar-text-secondary"), "#b6c2cf");
  assert.equal(colour("--topbar-focus"), "#ffffff");
  assert.equal(colour("--brand-900"), "#0f2236");
  assert.ok(contrast("#ffffff", "#0f2236") >= 4.5);
  assert.ok(contrast("#b6c2cf", "#0f2236") >= 4.5);
  assert.deepEqual(below([
    ["--topbar-text", "--topbar-bg"],
    ["--topbar-text-secondary", "--topbar-bg"],
    ["--int", "--int-fill"],
  ], 4.5), []);
  assert.deepEqual(below([
    ["--topbar-focus", "--brand-900"],
    ["--n-border-control", "--surface-base"],
    ["--focus-ring", "--surface-base"],
  ], 3), []);
  assert.equal(colour("--surface-base").toLowerCase(), "#ffffff");
});

test("dialog text, the held notice and the focus ring reach their ratios on the overlay surface", () => {
  assert.deepEqual(below([
    ["--text-body", "--surface-overlay"],
    ["--text-muted", "--surface-overlay"],
    ["--text-link", "--surface-overlay"],
    ["--status-warning-fg", "--status-warning-bg"],
  ], 4.5), []);
  assert.deepEqual(below([
    ["--focus-ring", "--surface-overlay"],
    ["--border-input", "--surface-overlay"],
  ], 3), []);
});

test("each toast tone draws text at 4.5:1 and its dismiss focus outline at 3:1 on its own fill", () => {
  const toast = readFileSync(fileURLToPath(new URL("./toast/toast.css", import.meta.url)), "utf8");
  const pairs = ["success", "info", "warning", "error"].map((tone): [string, string] => {
    const body = new RegExp(`\\.toast\\[data-tone="${tone}"\\]\\s*\\{([^}]*)\\}`).exec(toast)?.[1] ?? "";
    const fg = /--toast-fg:\s*var\((--[\w-]+)\)/.exec(body)?.[1];
    const bg = /--toast-bg:\s*var\((--[\w-]+)\)/.exec(body)?.[1];
    assert.ok(fg && bg, tone);
    return [fg, bg];
  });
  assert.deepEqual(below(pairs, 4.5), []);
  assert.deepEqual(below(pairs, 3), []);
  assert.match(toast, /\.toast \.button\.toast-dismiss:focus-visible \{\s*outline-color: var\(--toast-fg\);/);
});

test("disabled text is exempt under WCAG 1.4.3 and stays visibly distinct from enabled text", () => {
  assert.ok(contrast(colour("--n-text-disabled"), colour("--surface-base")) < 4.5);
  assert.ok(contrast(colour("--n-text-disabled"), colour("--surface-base")) >= 2);
});

test("selected and hovered table rows draw no label-coloured text, and every table text colour reaches 4.5:1 on the row surfaces", () => {
  assert.equal(/var\(\s*--text-label\b/.test(tableCss), false);
  const used = [...new Set([...tableCss.matchAll(/(?:^|[;{\s])color:\s*var\((--[\w-]+)\)/g)].map((m) => m[1]))];
  assert.ok(used.includes("--text-muted") && used.includes("--text-body"), used.join(","));
  const rows = ["--surface-active", "--surface-muted", "--int-fill"];
  assert.deepEqual(below(used.flatMap((fg) => rows.map((bg): [string, string] => [fg, bg])), 4.5), []);
});

test("the contrast formula matches the WCAG reference points", () => {
  assert.equal(contrast("#000000", "#ffffff").toFixed(2), "21.00");
  assert.equal(contrast("#ffffff", "#ffffff").toFixed(2), "1.00");
  assert.equal(contrast("#2e7d4f", "#e8f3ec").toFixed(2), "4.44");
});
