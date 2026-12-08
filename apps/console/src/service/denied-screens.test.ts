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

test("a recheck that fails for another reason clears a denial its own read set, and O02 awaits every read that can deny before clearing", () => {
  for (const [id, file] of [...screens.slice(0, 4), screens[6]]) {
    const source = readFileSync(new URL("../" + file, import.meta.url), "utf8");
    assert.match(source, /loadDenied\.current = true;\s+setDenied\(true\);\s+\} else if \(loadDenied\.current\) \{\s+loadDenied\.current = false;\s+setDenied\(false\);/, id);
  }
  const o02 = readFileSync(new URL("../" + screens[6][1], import.meta.url), "utf8");
  const recheck = o02.slice(o02.indexOf("const recheck = "), o02.indexOf("if (denied) {", o02.indexOf("const recheck = ")));
  for (const read of ["loadChoices()", "present.retry()", "history.retry()", "loadGroup(draftId)", "setDenied(false)"]) assert.ok(recheck.includes(read), read);
  assert.match(recheck, /await Promise\.all\(\[load\(\), loadChoices\(\), draftId \? loadGroup\(draftId\)/);
  assert.ok(recheck.indexOf("await Promise.all") < recheck.indexOf("setDenied(false)"));
  assert.match(o02, /if \(n !== groupSeq\.current\) return false;/);
});

test("a whole-page denial hides the tab bar and Related work only where every tab reads through the denied read", () => {
  const whole = [
    "modules/operations/pages/overview/Screen.tsx",
    "modules/administration/pages/installation/Live.tsx",
    "modules/administration/pages/integrations/Live.tsx",
    "modules/administration/pages/recovery/Live.tsx",
    "modules/administration/pages/retention/Live.tsx",
    "modules/sources/pages/imports-service/Screen.tsx",
    "modules/sources/pages/normalized-runs/Screen.tsx",
    "modules/sources/pages/evidence/Preservation.tsx",
    "modules/organizations/pages/organizations/Live.tsx",
    "modules/organizations/pages/changes/Live.tsx",
    "modules/organizations/pages/contracts/Live.tsx",
  ];
  for (const file of whole) assert.match(readFileSync(new URL("../" + file, import.meta.url), "utf8"), /\swholePage[\s>]/, file);
  for (const file of ["modules/issuance/pages/approval-inbox/Screen.tsx", "modules/administration/pages/retention/LivePreservation.tsx"]) {
    assert.equal(/wholePage/.test(readFileSync(new URL("../" + file, import.meta.url), "utf8")), false, file);
  }
  const app = readFileSync(new URL("../app/App.tsx", import.meta.url), "utf8");
  assert.match(app, /screen && !chromeHidden && relatedScreens\(screen\.id\)/);
  assert.match(app, /tabs\.length === 0 \|\|\s+chromeHidden \|\|/);
  assert.match(app, /<PageChrome\.Provider value=\{holdChrome\}>/);
  assert.match(app, /const chromeHidden = chromeHolds > 0;/);
});
