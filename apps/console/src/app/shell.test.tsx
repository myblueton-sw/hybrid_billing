import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { menuKey, openKey, navMode, navHidden, persistentNavQuery, narrowHeaderQuery, utilityPlace, accountActionKeys } from "./shell-keys.ts";

const session = { user: "admin@example.invalid", workspace: "sample-workspace", role: "admin", login: "admin@example.invalid", csrf: "x" };

test("the account menu moves focus with the arrow keys, wraps, and closes on Escape with focus returned", () => {
  assert.deepEqual(menuKey("ArrowDown", 0, 3), { focus: 1 });
  assert.deepEqual(menuKey("ArrowDown", 2, 3), { focus: 0 });
  assert.deepEqual(menuKey("ArrowUp", 0, 3), { focus: 2 });
  assert.deepEqual(menuKey("Home", 2, 3), { focus: 0 });
  assert.deepEqual(menuKey("End", 0, 3), { focus: 2 });
  assert.deepEqual(menuKey("Escape", 1, 3), { close: "restore" });
  assert.deepEqual(menuKey("Tab", 1, 3), { close: "leave" });
  assert.equal(menuKey("a", 1, 3), null);
  assert.equal(openKey("Enter", 3), 0);
  assert.equal(openKey(" ", 3), 0);
  assert.equal(openKey("ArrowDown", 3), 0);
  assert.equal(openKey("ArrowUp", 3), 2);
  assert.equal(openKey("x", 3), null);
  assert.equal(openKey("Enter", 0), null);
});

test("the sidebar is persistent from 1024px, a toggled disclosure below, and absent without a sidebar", () => {
  assert.equal(persistentNavQuery, "(min-width: 1024px)");
  assert.equal(narrowHeaderQuery, "(max-width: 767px)");
  assert.equal(navMode(true, true), "persistent");
  assert.equal(navMode(false, true), "toggle");
  assert.equal(navMode(true, false), "none");
  assert.equal(navHidden("persistent", false), false);
  assert.equal(navHidden("toggle", false), true);
  assert.equal(navHidden("toggle", true), false);
  assert.equal(navHidden("none", true), true);
});

test("header utilities stay in one row: the panel takes them below 1024px, and the portal's account menu takes My work and Help", () => {
  assert.deepEqual(utilityPlace("persistent", true, false), { tools: "header", language: "header" });
  assert.deepEqual(utilityPlace("toggle", false, false), { tools: "nav", language: "header" });
  assert.deepEqual(utilityPlace("toggle", false, true), { tools: "nav", language: "nav" });
  assert.deepEqual(utilityPlace("none", true, false), { tools: "header", language: "header" });
  assert.deepEqual(utilityPlace("none", false, false), { tools: "account", language: "header" });
  assert.deepEqual(utilityPlace("none", false, true), { tools: "account", language: "header" });
  assert.deepEqual(accountActionKeys({ developer: false, guide: true, toolsInAccount: true, tasks: true, assistant: false }), ["tasks", "jobs", "guide", "support", "security"]);
  assert.deepEqual(accountActionKeys({ developer: false, toolsInAccount: false, tasks: true, assistant: true }), ["security"]);
});

test("developer and review tools appear in the account menu only in review mode", () => {
  assert.equal(accountActionKeys({ developer: false, toolsInAccount: false, tasks: false, assistant: false }).some((k) => k === "developer" || k === "signin-preview"), false);
  assert.deepEqual(accountActionKeys({ developer: true, toolsInAccount: false, tasks: false, assistant: false }), ["security", "developer", "signin-preview"]);
});

test("the account menu button follows the menu button pattern and holds workspace, user, environment and sign-out", async () => {
  const { AccountMenuView } = await import("./AccountMenu.tsx");
  for (const [l, signOut, workspace] of [["en", "Sign out", "Workspace"], ["ko", "로그아웃", "업무 공간"], ["ar", "تسجيل الخروج", "مساحة العمل"]] as const) {
    const html = renderToStaticMarkup(createElement(AccountMenuView, {
      l, session, environment: "Demo · synthetic data", open: false, focus: 0,
      actions: [{ key: "security", label: "My security", onSelect: () => undefined }, { key: "sign-out", label: signOut, onSelect: () => undefined, className: "service-signout" }],
      onOpen: () => undefined, onClose: () => undefined, onFocus: () => undefined,
    }));
    const button = html.match(/<button[^>]*class="button header-control account-menu-button"[^>]*>/)?.[0] ?? "";
    assert.match(button, /aria-haspopup="menu"/);
    assert.match(button, /data-variant="ghost"/);
    assert.match(button, /aria-expanded="false"/);
    const controls = button.match(/aria-controls="([^"]+)"/)?.[1];
    assert.ok(controls && html.includes(`<ul id="${controls}" role="menu"`), html);
    assert.match(html, /<div class="account-menu-popover" hidden="">/);
    assert.equal((html.match(/role="menuitem" tabindex="-1"/g) ?? []).length, 2);
    assert.match(html, new RegExp(`role="menuitem" tabindex="-1" class="service-signout">${signOut}</button>`));
    assert.ok(html.includes(`<dt>${workspace}</dt><dd><bdi dir="ltr">sample-workspace</bdi></dd>`), html);
    assert.ok(html.includes('Signed in as</dt><dd><bdi dir="ltr">admin@example.invalid</bdi></dd>') || l !== "en", html);
    assert.ok(html.includes("<dd><bdi>Demo · synthetic data</bdi></dd>"), html);
    assert.equal(/[▾▴▸◂]/.test(html), false);
  }
});

test("without a session the account menu names no user, keeps the environment and offers no sign-out", async () => {
  const { AccountMenuView } = await import("./AccountMenu.tsx");
  const html = renderToStaticMarkup(createElement(AccountMenuView, {
    l: "en", environment: "Data not connected", preview: "Preview", open: true, focus: 0,
    actions: [{ key: "security", label: "My security", onSelect: () => undefined }],
    onOpen: () => undefined, onClose: () => undefined, onFocus: () => undefined,
  }));
  assert.match(html, /aria-expanded="true"/);
  assert.match(html, /aria-label="My account"/);
  assert.equal(html.includes("service-signout"), false);
  assert.equal(html.includes('hidden=""'), false);
  assert.ok(html.includes('<p class="account-menu-preview">Preview</p>'), html);
});

test("the nav toggle is a disclosure button that controls the sidebar", async () => {
  const { NavToggle, navPanelId } = await import("./ServiceHeader.tsx");
  for (const open of [false, true]) {
    const html = renderToStaticMarkup(createElement(NavToggle, { l: "ar", open, onToggle: () => undefined }));
    assert.match(html, new RegExp(`aria-expanded="${open}" aria-controls="${navPanelId}"`));
    assert.match(html, /التنقل/);
    assert.equal(html.includes("aria-haspopup"), false);
  }
});

test("the header keeps brand and environment at inline-start, the LTR logo, and the account menu last", async () => {
  const { default: ServiceHeader } = await import("./ServiceHeader.tsx");
  const html = renderToStaticMarkup(createElement(ServiceHeader, {
    logo: "logo.svg", homeHref: "#/home", onHome: () => undefined,
    environment: createElement("span", { className: "env" }, "Env"),
    utilities: createElement("span", { className: "utility" }, "U"),
    account: createElement("span", { className: "account" }, "A"),
  }));
  const at = (s: string) => html.indexOf(s);
  assert.ok(at('class="shell-header-start"') < at('class="brand" dir="ltr"'));
  assert.ok(at('class="brand"') < at('class="env"') && at('class="env"') < at('class="shell-header-end"'));
  assert.ok(at('class="utility"') < at('class="account"'));
  assert.match(html, /<img class="brand-logo"[^>]*alt="Hybrid Billing"/);
});

test("the service navigation marks exactly one current item with aria-current=page", async () => {
  const { default: ServiceNavigation } = await import("./ServiceNavigation.tsx");
  const { planningScreens } = await import("../planning/registry.ts");
  const active = planningScreens.find((s) => s.id === "I01") ?? planningScreens[0];
  const html = renderToStaticMarkup(createElement(ServiceNavigation, {
    locale: "en", entries: planningScreens, active: active.id, query: new URLSearchParams(), onNavigate: () => undefined, developer: false,
  }));
  assert.equal((html.match(/aria-current="page"/g) ?? []).length, 1, html);
  assert.equal(/[▾▴▸◂]/.test(html), false);
});

const shellCss = ["service-shell.css", "header.css", "../shared/page-header/page-header.css"].map((f) => [f, readFileSync(new URL(f, import.meta.url), "utf8")] as const);

test("shell CSS uses logical properties only, so it mirrors in Arabic", () => {
  const physical = /(^|[\s;{])((margin|padding|border)-(left|right|top|bottom)(-[a-z]+)?|left|right|top|bottom|width|height|min-width|max-width|min-height|max-height|float|clear)\s*:/m;
  const physicalValue = /(text-align|float|clear|justify-self|justify-content)\s*:\s*(left|right)\b/;
  for (const [file, css] of shellCss) {
    for (const line of css.split("\n")) {
      assert.equal(physical.test(line), false, `${file}: ${line}`);
      assert.equal(physicalValue.test(line), false, `${file}: ${line}`);
    }
  }
});

test("shell CSS takes z-index from the scale and uses SVG icons instead of Unicode carets or CSS triangles", () => {
  for (const [file, css] of shellCss) {
    for (const m of css.matchAll(/z-index\s*:\s*([^;]+);/g)) assert.match(m[1].trim(), /^var\(--z-[a-z-]+\)$/, file);
    assert.equal(/\\25[BC][0-9A-F]|[▾▴▸◂]/i.test(css), false, file);
    assert.equal(/border-(top|right|bottom|left)\s*:\s*1px solid currentColor/.test(css), false, file);
  }
  const shell = shellCss[0][1];
  const visual = readFileSync(new URL("../../../../packages/design-system/styles/visual.css", import.meta.url), "utf8");
  assert.match(shell, /\.shell-header \{[^}]*block-size: var\(--topbar-h\);[^}]*background: var\(--topbar-bg\);/);
  assert.match(visual, /--topbar-h: 48px;/);
  assert.match(shell, /\.planning-layout \{[^}]*grid-template-columns: var\(--sidenav-w\) minmax\(0, 1fr\);/);
  assert.match(visual, /--sidenav-w: 256px;/);
  assert.match(shell, /\.service-navigation summary,\s*\.service-navigation \.service-direct > a \{[^}]*min-block-size: var\(--nav-item-h\);/);
  assert.match(shell, /\.service-navigation details > a \{[^}]*min-block-size: var\(--nav-child-h\);/);
  assert.match(visual, /@media \(pointer: coarse\) \{\s*:root \{\s*--nav-item-h: 44px;\s*--nav-child-h: 44px;/);
  assert.match(shell, /\.service-navigation :is\(summary, a\):focus-visible \{[^}]*outline-offset: -2px;/);
  assert.match(shell, /\.service-navigation a\[aria-current\],\s*\.service-navigation a\[aria-current\]:hover \{\s*background: var\(--int-fill\);\s*color: var\(--int\);\s*font-weight: var\(--weight-strong\);/);
  assert.equal(/\[aria-current\][^{]*\{[^}]*border-inline-start/.test(shell), false);
  assert.equal(/\[aria-current\][^{]*\{[^}]*box-shadow/.test(shell), false);
});

test("dark header interactions stay separate from light drawers and flyouts", () => {
  const css = shellCss[0][1];
  assert.doesNotMatch(css, /^\.shell-utilities \.header-control:hover/m);
  assert.match(css, /\.planning-sidebar \.shell-utilities \.header-control[^{}]+\{\s*background: var\(--surface-active\)/);
  assert.match(css, /\.shell-header \.button\.header-control \{[^}]*--button-hover-bg: var\(--topbar-hover\);[^}]*--button-hover-fg: var\(--topbar-text\);/);
  assert.match(css, /\.shell-header :is\(\.header-options,[^{}]+:focus-visible \{[^}]*solid var\(--focus-ring\)/);
});
