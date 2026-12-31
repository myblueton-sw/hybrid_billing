import { test } from "node:test";
import assert from "node:assert/strict";
import * as nodeModule from "node:module";
import { renderToStaticMarkup } from "react-dom/server";
import type { Locale } from "../../../shared/types";

const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));

const { HubView } = await import("./Hub");
const { DetailView } = await import("./Detail");
const { WizardView } = await import("./Wizard");
const { StartView } = await import("./Start");
const { Recipe } = await import("./Recipe");
const { copyValue } = await import("./parts");
const { evaluate } = await import("./rules");
const { rules } = await import("./model");
const { t, screenCopyKeys, screenCopyEntry } = await import("./screen-copy");
type SetupDetail = import("./api").SetupDetail;
type SetupRow = import("./api").SetupRow;

const locales: Locale[] = ["en", "ko", "ar"];
const params = new URLSearchParams({ lang: "en" });
const idle = { busy: false, problem: null };
const noop = () => undefined;
const plain = (html: string) => html.replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/&quot;/g, '"').replace(/&amp;/g, "&").replace(/\s+/g, " ");
const actions = { onAnswer: noop, onAccount: noop, onMine: noop, onExit: noop, onRetire: noop, onReload: noop, onRetry: noop };

function detail(answers: Record<string, string>, extra: Partial<SetupDetail> = {}): SetupDetail {
  const facts = extra.facts ?? {};
  const evaluation = evaluate(rules, "aws", answers, facts);
  const current = evaluation.current?.question ?? null;
  const outcome = evaluation.next && "outcome" in evaluation.next ? evaluation.next.outcome : null;
  return {
    id: "setup-1", cloud: "aws", label: "AWS", state: "open", seq: 3, createdAt: "2026-12-07T01:02:03Z", question: current, outcome, cloudRemoved: false, rulesChanged: false,
    scope: undefined, accountLast4: undefined, revision: "11", createdBy: "u1", answers, values: {}, valuesMasked: false, facts, invalidated: [], staleFacts: [], evaluation, ...extra,
  };
}

const wizard = (d: SetupDetail, requested: string | null = null, l: Locale = "en", whoDone = false) =>
  renderToStaticMarkup(<WizardView l={l} detail={d} params={params} requested={requested} whoDone={whoDone} origin="https://billing.example.test" saving={idle} live="" say={noop} actions={actions} />);
const detailView = (d: SetupDetail, l: Locale = "en") =>
  renderToStaticMarkup(<DetailView l={l} detail={d} params={params} origin="https://billing.example.test" panel saving={idle} say={noop} onClose={noop} onRetire={noop} onReload={noop} />);
const row = (extra: Partial<SetupRow>): SetupRow => ({
  id: "setup-1", cloud: "aws", label: "Prod", state: "open", seq: 1, createdAt: "2026-12-07T00:00:00Z", question: "aws.payer", outcome: null, cloudRemoved: false, rulesChanged: false,
  scope: undefined, accountLast4: undefined, ...extra,
});

const direct = { "aws.payer": "direct", "aws.kind": "standalone" };
const listed = { ...direct, "aws.destination": "new_bucket" };

test("every screen copy key has English, Korean and Arabic text", () => {
  for (const key of screenCopyKeys) {
    const [en, ko, ar] = screenCopyEntry(key);
    assert.ok(en.trim() && ko.trim() && ar.trim(), key);
  }
});

test("the hub renders loading, empty, error, denied and paging states", () => {
  for (const l of locales) {
    const loading = renderToStaticMarkup(<HubView l={l} data={{ status: "loading" }} params={params} selected={null} onMore={noop} onRetry={noop} />);
    assert.ok(loading.includes('aria-busy="true"') && plain(loading).includes(t(l, "hub.loading")) && !loading.includes("<table"), l);
    assert.ok(!plain(loading).includes(t(l, "hub.notice")), l);
    const empty = renderToStaticMarkup(<HubView l={l} data={{ status: "ready", rows: [], next: null, more: "idle" }} params={params} selected={null} onMore={noop} onRetry={noop} />);
    assert.ok(plain(empty).includes(t(l, "hub.empty")) && plain(empty).includes(t(l, "hub.connect")) && !empty.includes("<table"), l);
    assert.ok(empty.includes('href="#/connections/cloud/new?lang=en"'), l);
    const busy = renderToStaticMarkup(<HubView l={l} data={{ status: "error", problem: "busy" }} params={params} selected={null} onMore={noop} onRetry={noop} />);
    assert.ok(busy.includes('role="alert"') && plain(busy).includes(t(l, "err.busy")) && plain(busy).includes(t(l, "err.busyAction")), l);
    const denied = renderToStaticMarkup(<HubView l={l} data={{ status: "error", problem: "denied" }} params={params} selected={null} onMore={noop} onRetry={noop} />);
    assert.ok(denied.includes('id="cloud-denied"') && !denied.includes("<table"), l);
  }
  const more = renderToStaticMarkup(<HubView l="en" data={{ status: "ready", rows: [row({})], next: 50, more: "idle" }} params={params} selected={null} onMore={noop} onRetry={noop} />);
  assert.ok(plain(more).includes("1 shown; more may exist") && plain(more).includes("Show more"));
  const end = renderToStaticMarkup(<HubView l="en" data={{ status: "ready", rows: [row({})], next: null, more: "idle" }} params={params} selected={null} onMore={noop} onRetry={noop} />);
  assert.ok(plain(end).includes("1 shown; end of list") && !plain(end).includes("Show more"));
});

test("hub rows show states, the D2b scope and masked account when present and degrade when absent", () => {
  const rows = [
    row({ id: "setup-1" }),
    row({ id: "setup-2", question: null, outcome: "aws.billed", scope: "account", accountLast4: "••9012" }),
    row({ id: "setup-3", question: null, outcome: "aws.bill_source", scope: null }),
    row({ id: "setup-4", state: "retired" }),
  ];
  const html = renderToStaticMarkup(<HubView l="en" data={{ status: "ready", rows, next: null, more: "idle" }} params={params} selected="setup-2" onMore={noop} onRetry={noop} />);
  const text = plain(html);
  for (const s of ["Choosing setup options", "AWS steps listed", "Not supported", "Retired", "Access verification unavailable"]) assert.ok(text.includes(s), s);
  assert.ok(text.includes("Open the setup to see its scope") && text.includes("This account only") && text.includes("Not chosen yet"));
  assert.ok(html.includes("••9012") && !/\d{12}/.test(html));
  assert.ok(html.includes('aria-current="true"') && html.includes('id="cloud-row-setup-2"') && html.includes('href="#/connections/cloud/setup-2?lang=en"'));
  for (const s of ["Waiting for access", "Access confirmed", "Receiving data", "Last checked", "Last delivery"]) assert.ok(!text.includes(s), s);
});

test("a masked account ID shows no Copy button and viewers get the read-only line", () => {
  const masked = detail(listed, { values: { aws_account_id: "********9012" }, valuesMasked: true });
  for (const l of locales) {
    const html = detailView(masked, l);
    assert.ok(html.includes("••9012") && !html.includes("9012</bdi> <button") && !html.includes(t(l, "copy.label", { name: t(l, "step.account") })), l);
    assert.ok(plain(html).includes(t(l, "detail.viewOnly")), l);
    assert.ok(!html.includes("/setup?") && !html.includes("cloud-primary-link") && !plain(html).includes(t(l, "detail.copyLink")), l);
    assert.ok(plain(html).includes(t(l, "recipe.title")), l);
  }
  const full = detailView(detail(listed, { values: { aws_account_id: "123456789012" } }));
  assert.ok(full.includes('aria-label="Copy AWS account ID"') && full.includes("123456789012"));
  assert.ok(plain(full).includes("Continue setup") && plain(full).includes("Copy setup link for a colleague") && plain(full).includes("Retire"));
  const recipe = renderToStaticMarkup(<Recipe l="en" outcome="aws.billed" account="********9012" masked say={noop} />);
  assert.ok(recipe.includes("••9012") && !recipe.includes("Copy AWS account ID"));
});

test("no Last checked or Detected in AWS line renders with an empty fact set", () => {
  const cases: [Record<string, string>, string | null][] = [
    [{}, null], [{ "aws.payer": "direct" }, "account"], [{ "aws.payer": "direct" }, "who"], [{ "aws.payer": "direct" }, "kind"], [direct, null], [listed, null], [listed, "scope"],
    [{ "aws.payer": "partner_bills_us" }, null],
  ];
  for (const l of locales)
    for (const [answers, step] of cases) {
      const html = wizard(detail(answers, { values: { aws_account_id: "123456789012" } }), step, l, true);
      assert.ok(!plain(html).includes(t(l, "detail.detected")), `${l} ${step}`);
      assert.ok(!/Last checked|Check now|Detected in AWS/.test(html), `${l} ${step}`);
    }
  const seeded = wizard(detail({ "aws.payer": "direct" }, { facts: { "aws.account_kind": "management" }, values: { aws_account_id: "123456789012" } }), null, "en", true);
  assert.ok(plain(seeded).includes("Detected in AWS:"));
});

test("disabled options carry aria-disabled and describedby reasons, and stay focusable", () => {
  const html = wizard(detail({ "aws.payer": "direct", "aws.kind": "management" }, { values: { aws_account_id: "123456789012" } }));
  const group = /<input type="radio" id="cloud-opt-aws-scope-billing_group"[^>]*>/.exec(html)?.[0] ?? "";
  assert.ok(group.includes('aria-disabled="true"') && !group.includes(" disabled=\"\""), group);
  const ids = /aria-describedby="([^"]+)"/.exec(group)?.[1].split(" ") ?? [];
  assert.ok(ids.length >= 1);
  for (const id of ids) assert.ok(html.includes(`id="${id}"`), id);
  assert.ok(plain(html).includes("Billing groups exist only with AWS Billing Conductor or billing transfer."));
  assert.ok(plain(html).includes("Not verified in AWS documentation"));
  const org = /<input type="radio" id="cloud-opt-aws-scope-organization"[^>]*>/.exec(html)?.[0] ?? "";
  assert.ok(!org.includes("aria-disabled"));
  assert.ok(!/<input type="radio"[^>]*checked/.test(html));
});

test("implicit steps show Only option and the step count leaves them out", () => {
  for (const l of locales) {
    const html = wizard(detail(direct, { values: { aws_account_id: "123456789012" } }), null, l);
    const text = plain(html);
    assert.ok(text.includes(t(l, "detail.onlyOption")), l);
    assert.equal((html.match(/data-status="implicit"/g) ?? []).length, 4, l);
    assert.ok(!text.includes(t(l, "opt.why")), l);
  }
  const en = plain(wizard(detail(direct, { values: { aws_account_id: "123456789012" } })));
  assert.ok(en.includes("Only option: This account only") && en.includes("Only option: Billed: the prices AWS charges"));
  assert.ok(en.includes("Step 5 of 7"));
  const member = { ...direct, "aws.kind": "member" };
  assert.ok(!plain(wizard(detail(member, { values: { aws_account_id: "123456789012" } }))).includes("A member account's data starts"));
  const summary = plain(detailView(detail(member, { values: { aws_account_id: "123456789012" } })));
  assert.ok(summary.includes("A member account's data starts from the date it joined the organization.") && summary.includes("Why only this?"));
});

test("the step list marks the current step and links only answered steps", () => {
  const html = wizard(detail({ "aws.payer": "direct" }, { values: { aws_account_id: "123456789012" } }), null, "en", true);
  assert.ok(/<li data-status="current" aria-current="step"><strong>Account kind<\/strong><\/li>/.test(html));
  assert.ok(html.includes('<li data-status="done"><a href="#/connections/cloud/setup-1/setup?lang=en&amp;step=payer">Who pays AWS</a></li>'));
  assert.ok(/<li data-status="future"><span>Checking access<\/span><span class="cloud-note"> · Not available yet<\/span><\/li>/.test(html));
  assert.ok(html.includes('id="cloud-step-title" tabindex="-1"'));
});

test("the account step has a numeric LTR mono field with help and no stored raw text", () => {
  const html = wizard(detail({ "aws.payer": "direct" }), null, "en", true);
  const input = /<input[^>]*id="cloud-account"[^>]*>/.exec(html)?.[0] ?? "";
  assert.ok(input.includes('inputMode="numeric"') || input.includes('inputmode="numeric"'), input);
  assert.ok(input.includes('dir="ltr"') && input.includes('aria-describedby="cloud-account-help"'), input);
  assert.ok(plain(html).includes("12 digits. Open the account menu at the top right of the AWS console; the number is next to Account"));
});

test("the who step offers direct setup and keeps handoff details private until requested", () => {
  for (const l of locales) {
    const html = wizard(detail({ "aws.payer": "direct" }), null, l);
    assert.ok(plain(html).includes(t(l, "who.me")) && plain(html).includes(t(l, "who.request")), l);
    assert.ok(html.includes('aria-expanded="false"') && html.includes('aria-controls="cloud-handoff"'), l);
    assert.ok(!html.includes("https://billing.example.test") && !plain(html).includes(t(l, "who.note")), l);
    assert.ok(!html.includes('href="#/users"') && !html.includes('href="#/access"'), l);
  }
});

test("the recipe states what is not available and never simulates access", () => {
  for (const l of locales) {
    const html = wizard(detail(listed, { values: { aws_account_id: "123456789012" } }), null, l);
    const text = plain(html);
    assert.ok(text.includes(t(l, "recipe.stackNone")) && text.includes(t(l, "access.none")) && text.includes(t(l, "recipe.cantRead")), l);
    assert.ok(html.includes('href="https://console.aws.amazon.com/costmanagement/home#/bcm-data-exports" target="_blank" rel="noopener noreferrer"'), l);
    assert.ok(text.includes(t(l, "link.newWindow")) && text.includes(t(l, "guide.notSeeing")), l);
    assert.ok(!/Check now|Last checked|Access confirmed|href="[^"]*cloudformation/i.test(html), l);
    if (l !== "en") assert.ok(text.includes(t(l, "guide.english")), l);
  }
  const en = plain(wizard(detail(listed, { values: { aws_account_id: "123456789012" } })));
  for (const v of ["Standard data export", "FOCUS 1.2 with AWS columns", "gzip – text/csv", "Create new data export file", "hybrid-billing-focus"]) assert.ok(en.includes(v), v);
  assert.ok(en.includes("Sign in to AWS account 123456789012 before you start.") && en.includes("Steps listed"));
});

test("not-supported, conflict and cannot-show steps render their exits", () => {
  const unsupported = plain(wizard(detail({ "aws.payer": "partner_bills_us" })));
  assert.ok(unsupported.includes("This setup can't be connected") && unsupported.includes("Change answer") && unsupported.includes("Retire this setup"));
  const conflict = plain(wizard(detail({ "aws.payer": "direct", "aws.kind": "member" }, { facts: { "aws.account_kind": "standalone" }, values: { aws_account_id: "123456789012" } })));
  assert.ok(conflict.includes("You chose:") && conflict.includes("AWS reports:") && conflict.includes("Use the AWS value") && conflict.includes("Go back and choose again"));
  const broken = plain(wizard(detail({}, { evaluation: null, cloudRemoved: true })));
  assert.ok(broken.includes("This setup can't be shown.") && broken.includes("Back to connections"));
  const retired = plain(wizard(detail(listed, { state: "retired" })));
  assert.ok(retired.includes("This setup is retired"));
});

test("the start step refuses a 12-digit run in the name inline", () => {
  const ok = renderToStaticMarkup(<StartView l="en" params={params} saving={idle} live="" onStart={noop} />);
  assert.ok(ok.includes('class="cloud-fold cloud-name-editor">') && plain(ok).includes(t("en", "stack.info")));
  assert.ok(ok.includes('value="AWS"') && !ok.includes("cloud-label-error") && plain(ok).includes("Cloud AWS"));
  for (const l of locales) {
    const bad = renderToStaticMarkup(<StartView l={l} params={params} saving={idle} live="" onStart={noop} initial="Prod 123456789012" />);
    assert.ok(bad.includes('aria-invalid="true"') && bad.includes('id="cloud-label-error"') && plain(bad).includes(t(l, "start.nameDigits")), l);
  }
});

test("a copy is announced only after the clipboard write resolves", async () => {
  const said: boolean[] = [];
  let resolve!: () => void;
  const pending = copyValue(() => new Promise<void>((r) => (resolve = r)), "hybrid-billing-focus", (ok) => said.push(ok));
  await Promise.resolve();
  assert.equal(said.length, 0);
  resolve();
  assert.equal(await pending, true);
  assert.deepEqual(said, [true]);
  assert.equal(await copyValue(() => Promise.reject(new Error("denied")), "x", (ok) => said.push(ok)), false);
  assert.deepEqual(said, [true, false]);
});

test("screens.json lists every S01 item ID the cloud screens report", async () => {
  const { hubItems, detailItems, wizardItems } = await import("./CloudConnections");
  const screens = (await import("../screens.json")).default as { id: string; items?: string[] }[];
  const s01 = screens.find((s) => s.id === "S01");
  assert.deepEqual(s01?.items, [...hubItems, ...detailItems, ...wizardItems]);
  assert.equal(new Set(s01?.items).size, s01?.items?.length);
});

test("Enter submits: Start, question and account steps are forms with submit buttons and no aria-disabled", () => {
  const start = renderToStaticMarkup(<StartView l="en" params={params} saving={{ busy: true, problem: null }} live="" onStart={noop} />);
  assert.ok(/<form class="cloud-wiz-main"/.test(start) && /<button type="submit" class="button" data-variant="primary" aria-busy="true">Start<\/button>/.test(start));
  for (const [answers, step] of [[{}, null], [{ "aws.payer": "direct" }, "account"]] as const) {
    const html = wizard(detail(answers as Record<string, string>), step, "en", true);
    assert.ok(html.includes("<form>") && /<button type="submit" class="button" data-variant="primary">Continue<\/button>/.test(html), String(step));
    assert.ok(!/<button[^>]*aria-disabled/.test(html), String(step));
  }
  const question = wizard(detail({}));
  assert.ok(question.includes('role="radiogroup"'));
  const counter = question.indexOf('class="cloud-step-of"');
  const title = question.indexOf('id="cloud-step-title"');
  const all = question.indexOf('class="cloud-steps-more"');
  assert.ok(question.indexOf('class="cloud-wiz-main"') < counter && counter < title && title < all);
});

test("the empty hub drops the purpose line that repeats the empty state", () => {
  const empty = plain(renderToStaticMarkup(<HubView l="en" data={{ status: "ready", rows: [], next: null, more: "idle" }} params={params} selected={null} onMore={noop} onRetry={noop} />));
  assert.ok(!empty.includes(t("en", "hub.purpose")) && empty.includes(t("en", "hub.emptyPurpose")));
});
