import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const screens = [
  ["P01", "modules/administration/pages/installation/Live.tsx", "p01-denied"],
  ["P02", "modules/administration/pages/integrations/Live.tsx", "p02-denied"],
  ["P03", "modules/administration/pages/recovery/Live.tsx", "p03-denied"],
  ["P04", "modules/administration/pages/retention/Live.tsx", "p04-denied"],
  ["P05", "modules/administration/pages/release-evidence/Live.tsx", "p05-denied"],
  ["O01", "modules/organizations/pages/organizations/Live.tsx", "o01-denied"],
  ["O02", "modules/organizations/pages/changes/Live.tsx", "o02-denied"],
  ["O03", "modules/organizations/pages/contracts/Live.tsx", "o03-denied"],
  ["M01", "modules/identity/pages/users/Live.tsx", "live-denied"],
  ["M02", "modules/identity/pages/authentication/Live.tsx", "policy-denied"],
  ["M03", "modules/identity/pages/access/Live.tsx", "access-denied"],
] as const;

test("live screens answer a refused read with the shared denied state and its recheck, without diagnostics above it", () => {
  for (const [id, file, anchor] of screens) {
    const source = readFileSync(new URL("../" + file, import.meta.url), "utf8");
    const at = source.indexOf(`<Denied l={l} id="${anchor}" target={screenLocal(l, screenTitles.${id})}`);
    assert.ok(at > 0, id);
    assert.match(source.slice(at, source.indexOf("/>", at)), /onRecheck=\{/, id);
    const branch = source.slice(source.lastIndexOf("return", at), at);
    assert.equal(branch.includes("Diagnostics"), false, id);
    assert.equal(source.includes("deniedTitle"), false, id);
  }
});

test("other read failures keep the server code and request inside a technical reference after the heading", () => {
  for (const [id, file] of screens.slice(0, 4)) {
    const source = readFileSync(new URL("../" + file, import.meta.url), "utf8");
    const failure = source.indexOf(`-failure" role="alert">`);
    assert.ok(failure > 0, id);
    const heading = source.indexOf("<h2>", failure);
    const reference = source.indexOf("<ErrorDiagnostics", failure);
    assert.ok(heading > failure && reference > heading, id);
    assert.equal(source.slice(source.indexOf("-scope\">") - 200, source.indexOf("-scope\">")).includes("ErrorDiagnostics"), false, id);
  }
  const shared = readFileSync(new URL("./CommandDiagnostics.tsx", import.meta.url), "utf8");
  assert.match(shared, /<details className="tech-ref command-diagnostics-ref">\s*<summary>\{pick\(l, misc\.technical\)\}<\/summary>\s*<DiagnosticDetails/);
});

test("no live screen returns its denied, signed-out or failure branch before a later hook in the same component", () => {
  for (const [id, file] of screens) {
    const lines = readFileSync(new URL("../" + file, import.meta.url), "utf8").split("\n");
    const starts = lines.flatMap((line, at) => (/^(export )?(default )?function [A-Z]/.test(line) ? [at] : []));
    for (const start of starts) {
      let end = start + 1;
      while (end < lines.length && lines[end] !== "}") end += 1;
      const body = lines.slice(start, end);
      const hooks = body.flatMap((line, at) => (/^  (const [^=]+= )?use[A-Z]\w*\(/.test(line) ? [at] : []));
      const returns = body.flatMap((line, at) => (/^  if \(.*\) (\{|return)/.test(line) && (line.includes("return") || /^\s+return\b/.test(body[at + 1] ?? "")) ? [at] : []));
      const last = hooks.at(-1) ?? -1;
      assert.deepEqual(returns.filter((at) => at < last).map((at) => start + at + 1), [], `${id} ${lines[start].slice(0, 60)}`);
    }
  }
});
