import { test } from "node:test";
import assert from "node:assert/strict";
import * as nodeModule from "node:module";
import { renderToStaticMarkup } from "react-dom/server";
import React from "react";
import type { Locale } from "../../../../shared/types";
import type { OrgParty, OrgProfile } from "../../../../service/admin";
import type { Pager } from "../organizations/use-pages";
import { o } from "../organizations/live-copy";
import { k } from "./copy";

const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));
const { CustomerSetup } = await import("./Live");
const { FormFrame } = await import("./form-frame");

const locales: Locale[] = ["en", "ko", "ar"];
const noop = () => undefined;
const party = (id: string, kind: OrgParty["kind"] = "legal_entity", parent = ""): OrgParty => ({ id, name: id === "us" ? "Our Company" : id, kind, parent, state: "active" });
const profile: OrgProfile = { id: "acme-usd", name: "Acme USD", issuer: "us", buyer: "acme", payer: "acme", recipient: "", path: "external_invoice", currency: "USD", state: "active" };
const pager = <T,>(rows: T[], over: Partial<Pager<T>> = {}): Pager<T> =>
  ({ rows, next: "", stopped: false, checked: 0, status: "ready", error: null, key: "k", current: true, more: noop, retry: noop, ...over });
const shared = (l: Locale) => ({ l, busy: null, send: async () => null, onReload: noop, onSignOut: noop, onSaid: noop });
const plain = (html: string) => html.replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/&quot;/g, '"').replace(/&amp;/g, "&").replace(/\s+/g, " ");

function render(l: Locale, over: Record<string, unknown> = {}) {
  const parties = [party("us"), party("acme")];
  const props = {
    l, choices: { status: "ready" as const, revision: "r3", parties }, parties: pager(parties), profiles: pager([profile]),
    suggestions: { status: "ready" as const, rows: [{ scope: "111122223333", provider: "aws", period: "2026-11" }] },
    shared: shared(l), today: "2026-12-06", said: null, lang: "", onRetryChoices: noop, ...over,
  };
  return renderToStaticMarkup(<CustomerSetup {...props} />);
}

test("the three steps appear in order after the lead and the rights sentence", () => {
  for (const l of locales) {
    const html = render(l);
    const text = plain(html);
    const at = [k.lead(l), k.rights(l), k.partiesTitle(l), k.profilesTitle(l), k.attributeTitle(l)].map((s) => text.indexOf(s));
    assert.ok(at.every((n) => n >= 0), `${l} ${at}`);
    assert.deepEqual([...at].sort((a, b) => a - b), at, l);
    for (const id of ["cust-party", "cust-profile", "cust-attr"]) assert.ok(html.includes(`id="${id}"`), `${l} ${id}`);
    assert.ok(text.includes(k.submitParty(l)) && text.includes(k.submitProfile(l)) && text.includes(k.submitAttribute(l)), l);
    for (const step of k.steps(l)) assert.ok(text.includes(step), l);
  }
});

test("lists show names, LTR IDs and row-list labels", () => {
  for (const l of locales) {
    const html = render(l);
    assert.ok(html.includes('<bdi dir="ltr">acme-usd</bdi>'), l);
    assert.ok(html.includes('<bdi dir="ltr">USD</bdi>'), l);
    assert.ok(html.includes(`data-label="${o.issuer(l)}"`), l);
    assert.ok(plain(html).includes("Our Company"), l);
    assert.ok(plain(html).includes(o.external(l)), l);
    assert.ok(plain(html).includes(o.shownAll(l, 2)), l);
  }
});

test("each form field has its own label, hint and unique ID", () => {
  const html = render("en");
  const ids = [...html.matchAll(/ id="([^"]+)"/g)].map((m) => m[1]);
  assert.equal(new Set(ids).size, ids.length, ids.filter((x, i) => ids.indexOf(x) !== i).join(","));
  for (const id of ["cust-party-name", "cust-party-id", "cust-party-reason", "cust-profile-reason", "cust-profile-currency", "cust-attr-member", "cust-attr-target", "cust-attr-from", "cust-attr-reason", "cust-attr-suggest"]) {
    assert.ok(html.includes(`for="${id}"`), id);
  }
  assert.ok(html.includes('id="cust-attr-member" dir="ltr"'));
  assert.ok(html.includes('min="2026-12-06"'));
  assert.ok(!/ disabled=""/.test(html));
});

test("empty and not-yet-possible states replace the forms with a sentence", () => {
  for (const l of locales) {
    const none = plain(render(l, { choices: { status: "ready", revision: "r1", parties: [] }, parties: pager([]), profiles: pager([]) }));
    assert.ok(none.includes(k.noParties(l)) && none.includes(k.noProfiles(l)), l);
    assert.ok(none.includes(k.profileNeeds(l)) && none.includes(k.attributeNeeds(l)), l);
    assert.ok(!none.includes(k.submitProfile(l)) && !none.includes(k.submitAttribute(l)) && none.includes(k.submitParty(l)), l);
    const loading = render(l, { choices: { status: "loading", revision: "", parties: [] }, parties: pager([], { status: "loading" }) });
    assert.ok(plain(loading).includes(k.loadingChoices(l)) && plain(loading).includes(k.loadingParties(l)), l);
    assert.ok(!plain(loading).includes(k.noParties(l)), l);
    const failed = plain(render(l, { choices: { status: "error", revision: "", parties: [] }, profiles: pager([], { status: "error" }) }));
    assert.ok(failed.includes(k.choicesFailed(l)) && failed.includes(k.readFailed(l)), l);
    assert.ok(!failed.includes(k.noProfiles(l)), l);
  }
});

test("account suggestions say when they are missing or could not be read", () => {
  for (const l of locales) {
    assert.ok(plain(render(l, { suggestions: { status: "failed", rows: [] } })).includes(k.suggestionsFailed(l)), l);
    assert.ok(plain(render(l, { suggestions: { status: "ready", rows: [] } })).includes(k.suggestionsNone(l)), l);
    assert.ok(render(l).includes("111122223333 · aws · 2026-11"), l);
  }
});

test("a success shows inside its own section above the form, with the plan link for an attribution", () => {
  for (const l of locales) {
    const html = render(l, { said: { form: "attribute", text: k.proposed(l, "plan-9"), plan: "plan-9" }, lang: l });
    const step3 = html.indexOf('id="cust-step-3"');
    const said = html.indexOf(k.proposed(l, "plan-9").slice(0, 12));
    const link = html.indexOf(`href="#/organization-changes?view=approval&amp;plan=plan-9&amp;lang=${l}"`);
    const form = html.indexOf('id="cust-attr"');
    assert.ok(step3 > 0 && step3 < said && said < link && link < form, `${l} ${[step3, said, link, form]}`);
    assert.equal((html.match(/role="status" aria-live="polite"/g) ?? []).length, 3, l);
    assert.ok(html.includes(`href="#/organization-changes?view=approval&amp;lang=${l}"`), l);
    assert.ok(html.indexOf(k.openApprovals(l)) < html.indexOf('id="cust-attr"'), l);
    const party = render(l, { said: { form: "party", text: k.addedParty(l, "Gamma"), plan: "" } });
    const at = party.indexOf(k.addedParty(l, "Gamma"));
    assert.ok(party.indexOf('id="cust-step-1"') < at && at < party.indexOf('id="cust-party"') && at < party.indexOf('id="cust-step-2"'), l);
    assert.ok(party.indexOf(k.lead(l)) < party.indexOf('id="cust-step-1"'), l);
  }
});

test("the choices state is shown once above section 1", () => {
  for (const l of locales) {
    const loading = render(l, { choices: { status: "loading", revision: "", parties: [] } });
    assert.equal(loading.split(k.loadingChoices(l)).length - 1, 1, l);
    assert.ok(loading.indexOf(k.loadingChoices(l)) < loading.indexOf('id="cust-step-1"'), l);
    assert.ok(!loading.includes('id="cust-party"'), l);
    const failed = render(l, { choices: { status: "error", revision: "", parties: [] } });
    assert.equal(failed.split(k.choicesFailed(l)).length - 1, 1, l);
    assert.ok(failed.indexOf(k.choicesFailed(l)) < failed.indexOf('id="cust-step-1"'), l);
  }
});

test("the profile form asks for the parties and currency before the name, and the attribution form offers suggestions before the ID", () => {
  const html = render("en");
  const at = (id: string) => html.indexOf(`id="${id}"`);
  assert.ok(at("cust-profile-path-0") < at("cust-profile-currency") && at("cust-profile-currency") < at("cust-profile-name") && at("cust-profile-name") < at("cust-profile-id"));
  assert.ok(at("cust-attr-suggest") < at("cust-attr-member"));
  assert.ok(html.includes("Our Company (\u2068us\u2069)"));
});

test("a refused form shows linked field errors and an alert with its next action", () => {
  for (const l of locales) {
    const state = { form: { reason: "" }, errors: { name: k.eName(l), reason: k.eInvalid(l) }, notice: { text: k.busy(l), alert: true }, summaryKey: 1, edit: noop };
    const html = renderToStaticMarkup(
      <FormFrame l={l} id="cust-party" title={k.addParty(l)} order={["name", "reason"]} fieldId={(f) => `cust-party-${f}`} state={state} busy={false}
        idle={k.submitParty(l)} working={k.adding(l)} onSubmit={noop} onSignOut={noop}><input id="cust-party-name" /></FormFrame>,
    );
    assert.ok(html.includes('href="#cust-party-name"') && html.includes('href="#cust-party-reason"'), l);
    assert.ok(plain(html).includes(k.busy(l)), l);
    assert.ok(html.includes('role="alert"'), l);
    assert.ok(html.includes('id="cust-party-reason-error"'), l);
    const signin = renderToStaticMarkup(
      <FormFrame l={l} id="cust-party" title="t" order={[]} fieldId={(f) => f} state={{ ...state, errors: {}, notice: { text: k.signIn(l), alert: true, signin: true } }} busy
        idle="i" working={k.adding(l)} onSubmit={noop} onSignOut={noop}>{null}</FormFrame>,
    );
    assert.ok(plain(signin).includes(k.signIn(l)) && plain(signin).includes(k.adding(l)) && signin.includes('aria-busy="true"'), l);
  }
});

test("customer setup initially exposes only the first form and retains the other panels", () => {
  for (const l of locales) {
    const html = render(l);
    for (const step of [1, 2, 3]) {
      const id = `cust-step-${step}-panel`;
      assert.match(html, new RegExp(`aria-controls="${id}" aria-pressed="${step === 1}"`));
      const panel = html.match(new RegExp(`<section id="${id}"[^>]*>`))?.[0];
      assert.ok(panel);
      assert.equal(panel.includes("hidden"), step !== 1);
    }
    assert.ok(html.indexOf('id="cust-party"') < html.indexOf('class="cust-list"'));
    const busy = render(l, { shared: { ...shared(l), busy: "party" } });
    assert.equal(busy.match(/aria-describedby="cust-pending"/g)?.length, 3);
    assert.ok(busy.includes('id="cust-pending"'));
  }
});
