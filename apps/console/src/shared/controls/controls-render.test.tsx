import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync, readdirSync, statSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import type { ReactElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { Button, describedBy, type ButtonVariant } from "./Button";
import { Field } from "./Field";
import { StatusBadge, badgeTones } from "./StatusBadge";
import { controlCopy } from "./copy";
import { iconUrls } from "./icons";

const langs = ["en", "ko", "ar"] as const;
const here = (path: string) => fileURLToPath(new URL(path, import.meta.url));

function pressed(element: ReactElement) {
  const props = (element as ReactElement<{ onClick: (e: { preventDefault: () => void }) => void }>).props;
  let prevented = 0;
  props.onClick({ preventDefault: () => { prevented++; } });
  return prevented;
}

test("button: a blocked button stays focusable, is announced as unavailable and ignores presses", () => {
  let calls = 0;
  const onClick = () => { calls++; };
  const blocked = renderToStaticMarkup(<Button blocked reasonId="why" onClick={onClick}>Approve</Button>);
  assert.match(blocked, /aria-disabled="true"/);
  assert.match(blocked, /aria-describedby="why"/);
  assert.doesNotMatch(blocked, /\sdisabled(="")?[\s>]/);
  assert.doesNotMatch(blocked, /tabindex="-1"/);
  assert.equal(pressed(Button({ blocked: true, onClick, children: "Approve" })), 1);
  assert.equal(pressed(Button({ busy: true, onClick, children: "Approve" })), 1);
  assert.equal(pressed(Button({ blocked: true, type: "submit", onClick, children: "Send" })), 1, "a blocked submit does not submit its form");
  assert.equal(calls, 0);
  assert.equal(pressed(Button({ onClick, children: "Approve" })), 0);
  assert.equal(calls, 1);
});

test("button: the reason is described only while blocked and joins existing descriptions", () => {
  const open = renderToStaticMarkup(<Button reasonId="why">Approve</Button>);
  assert.doesNotMatch(open, /aria-describedby|aria-disabled/);
  const both = renderToStaticMarkup(<Button blocked reasonId="why" aria-describedby="note">Approve</Button>);
  assert.match(both, /aria-describedby="note why"/);
  const noReason = renderToStaticMarkup(<Button blocked>Approve</Button>);
  assert.doesNotMatch(noReason, /aria-describedby/);
  assert.equal(describedBy(undefined, false, ""), undefined);
});

test("button: busy is announced, variants and sizes are stated and the type defaults to button", () => {
  const busy = renderToStaticMarkup(<Button busy variant="primary">Save</Button>);
  assert.match(busy, /aria-busy="true"/);
  assert.doesNotMatch(busy, /aria-disabled/);
  for (const variant of ["primary", "secondary", "ghost", "destructive"] satisfies ButtonVariant[]) {
    const html = renderToStaticMarkup(<Button variant={variant}>Go</Button>);
    assert.match(html, new RegExp(`^<button type="button" class="button" data-variant="${variant}">Go</button>$`));
  }
  assert.match(renderToStaticMarkup(<Button size="compact" className="row-action">Open</Button>), /class="button row-action" data-variant="secondary" data-size="compact"/);
  assert.match(renderToStaticMarkup(<Button type="submit">Send</Button>), /type="submit"/);
});

test("button: a busy label is shown in the button and announced in a polite live region", () => {
  const idle = renderToStaticMarkup(<Button busyLabel="Saving">Save</Button>);
  assert.equal(idle, '<button type="button" class="button" data-variant="secondary">Save</button><span class="visually-hidden" role="status" aria-live="polite"></span>', "the live region exists before the busy state starts");
  const busy = renderToStaticMarkup(<Button busy busyLabel="Saving" icon="close">Save</Button>);
  assert.equal(busy, '<button type="button" class="button" data-variant="secondary" aria-busy="true"><span class="button-busy-mark" aria-hidden="true"></span>Saving</button><span class="visually-hidden" role="status" aria-live="polite">Saving</span>');
  assert.doesNotMatch(renderToStaticMarkup(<Button busy>Save</Button>), /role="status"/, "no live region without a busy label");
});

test("button: icons come only from the supplied icon set and are hidden from assistive technology", () => {
  const supplied = readdirSync(here("../../../../../packages/design-system/assets/icons/")).filter((n) => n.endsWith(".svg")).map((n) => n.replace(/\.svg$/, "")).sort();
  const navigation = readFileSync(here("../workspace.css"), "utf8");
  const sectionIcons = [...navigation.matchAll(/--section-icon: url\("[^"]*\/icons\/(nav-[a-z-]+)\.svg"\)/g)].map((m) => m[1]);
  assert.deepEqual([...Object.keys(iconUrls), ...sectionIcons].sort(), supplied);
  for (const [name, url] of Object.entries(iconUrls)) assert.ok(url.endsWith(`/packages/design-system/assets/icons/${name}.svg`), url);
  const start = renderToStaticMarkup(<Button icon="close" aria-label="Close panel" />);
  assert.match(start, /<span class="icon-mask button-icon" data-icon="close" style="--icon-url:url\(&quot;[^"]+close\.svg&quot;\)" aria-hidden="true"><\/span>/);
  const end = renderToStaticMarkup(<Button icon="chevron-down" iconAt="end">More</Button>);
  assert.ok(end.indexOf("More") < end.indexOf("chevron-down"));
});

test("field: label, hint and error are wired to input, select and textarea", () => {
  const controls = [
    (c: object) => <input {...c} />,
    (c: object) => <select {...c}><option>a</option></select>,
    (c: object) => <textarea {...c} />,
  ];
  for (const control of controls) {
    const html = renderToStaticMarkup(<Field l="en" id="f" label="Account" hint="As shown by the provider" error="Enter an account ID">{control}</Field>);
    assert.match(html, /<label for="f" class="field-label">Account<\/label>/);
    assert.match(html, /<p id="f-hint" class="field-hint">As shown by the provider<\/p>/);
    assert.match(html, /<p id="f-error" class="field-error"><span class="field-error-mark" aria-hidden="true"><\/span><span class="field-error-text"><strong class="field-error-lead">Error:<\/strong> Enter an account ID<\/span><\/p>/);
    assert.match(html, /id="f" aria-describedby="f-error f-hint" aria-invalid="true"/);
    assert.ok(html.indexOf("f-hint\" class") < html.indexOf("f-error\" class") && html.indexOf("f-error\" class") < html.indexOf(' id="f"'), "label, hint, error, then the control");
  }
  const plain = renderToStaticMarkup(<Field l="en" id="g" label="Name">{(c) => <input {...c} />}</Field>);
  assert.doesNotMatch(plain, /aria-describedby|aria-invalid|field-error|field-hint|data-invalid/);
});

test("field: the required marker and error lead are worded per locale, not shown by colour", () => {
  for (const l of langs) {
    const html = renderToStaticMarkup(<Field l={l} id="r" label="X" required error="E">{(c) => <input {...c} />}</Field>);
    assert.ok(html.includes(`<span class="field-required"> ${controlCopy.required(l)}</span>`));
    assert.ok(html.includes(`>${controlCopy.errorLead(l)}</strong>`));
    assert.match(html, /aria-required="true"/);
    assert.doesNotMatch(html, /\srequired(="")?[\s>/]/, "native required would show browser validation instead of the field error");
  }
});

test("status badge: every tone carries its word with a square dot", () => {
  assert.deepEqual([...badgeTones], ["success", "warning", "danger", "info", "neutral"]);
  for (const tone of badgeTones) {
    assert.equal(
      renderToStaticMarkup(<StatusBadge tone={tone}>Word</StatusBadge>),
      `<span class="status-badge" data-tone="${tone}"><span class="status-badge-dot" aria-hidden="true"></span><span class="status-badge-text">Word</span></span>`,
    );
  }
  assert.match(renderToStaticMarkup(<StatusBadge>Draft</StatusBadge>), /data-tone="neutral"/);
});

test("controls and the shared pager use no native disabled attribute", () => {
  const sources = ["./Button.tsx", "./Field.tsx", "./StatusBadge.tsx", "../list/ListParts.tsx"].map((p) => readFileSync(here(p), "utf8"));
  for (const text of sources) assert.doesNotMatch(text, /\sdisabled[=\s{]/);
});

function rules(css: string) {
  return [...css.replace(/\/\*[\s\S]*?\*\//g, "").matchAll(/([^{}]+)\{([^{}]*)\}/g)].map((m) => ({ selector: m[1].trim(), body: m[2] }));
}

test("no fill control draws its focus ring with a zero or negative offset", () => {
  const css = readFileSync(here("./controls.css"), "utf8");
  const focus = rules(css).filter((r) => /:focus-visible/.test(r.selector) && /\.button/.test(r.selector));
  assert.ok(focus.length > 0);
  for (const r of focus) assert.match(r.body, /outline-offset:\s*(?:var\(--focus-offset\)|[1-9]\d*px)\s*;/);
  const offset = /--focus-offset:\s*([^;]+);/.exec(readFileSync(here("../../../../../packages/design-system/styles/console.css"), "utf8"));
  assert.ok(offset && parseFloat(offset[1]) > 0, `focus offset ${offset?.[1]}`);
  const walk = (dir: string): string[] => readdirSync(dir).flatMap((n) => (statSync(join(dir, n)).isDirectory() ? walk(join(dir, n)) : n.endsWith(".css") ? [join(dir, n)] : []));
  const fills = walk(here("../..")).flatMap((path) => rules(readFileSync(path, "utf8"))).filter((r) => /primary/.test(r.selector) && /outline-offset/.test(r.body));
  for (const r of fills) assert.doesNotMatch(r.body, /outline-offset:\s*(0|-)/, r.selector);
});

test("a passed aria-busy is announced without blocking the click", () => {
  const passed = renderToStaticMarkup(<Button aria-busy blocked>Load</Button>);
  assert.match(passed, /aria-busy="true"/);
  assert.match(passed, /aria-disabled="true"/);
  let clicked = 0;
  const element = Button({ "aria-busy": true, onClick: () => { clicked += 1; }, children: "Reload" }) as ReactElement<{ onClick: (e: { preventDefault(): void }) => void }>;
  element.props.onClick({ preventDefault() {} });
  assert.equal(clicked, 1);
  assert.doesNotMatch(renderToStaticMarkup(<Button aria-busy={false}>Load</Button>), /aria-busy/);
});
