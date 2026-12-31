import { test } from "node:test";
import assert from "node:assert/strict";
import * as nodeModule from "node:module";
import { readFileSync } from "node:fs";
import { renderToStaticMarkup } from "react-dom/server";
import type { Locale } from "../../../shared/types";

const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));

const { HubView } = await import("./Hub");
const { DetailView } = await import("./Detail");
const { WizardView } = await import("./Wizard");
const { ConnectionStatus } = await import("./Connection");
const connectionModule = await import("./Connection");
const { connectionOf } = await import("./connections");
const { evaluate } = await import("./rules");
const { rules } = await import("./model");
const { t } = await import("./screen-copy");
type SetupDetail = import("./api").SetupDetail;
type SetupRow = import("./api").SetupRow;
type Connection = import("./connections").Connection;
type CheckAction = import("./Connection").CheckAction;
type ConnRead = import("./Hub").ConnRead;

const captured = JSON.parse(readFileSync(new URL("./connections.fixture.json", import.meta.url), "utf8")) as { connections: Record<string, unknown>[] };
const locales: Locale[] = ["en", "ko", "ar"];
const params = new URLSearchParams({ lang: "en" });
const idle = { busy: false, problem: null };
const noop = () => undefined;
const plain = (html: string) => html.replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/&quot;/g, '"').replace(/&amp;/g, "&").replace(/\s+/g, " ");
const actions = { onAnswer: noop, onAccount: noop, onMine: noop, onExit: noop, onRetire: noop, onReload: noop, onRetry: noop };
const ready: CheckAction = { busy: false, problem: null, onCheck: noop, onReload: noop };
const action = (a: Partial<CheckAction> = {}) => () => ({ ...ready, ...a });

const receiving: Connection = connectionOf(captured.connections[0]);
const waiting: Connection = { ...receiving, status: "waiting_for_first_export", lastCheck: null, lastCheckedAt: null, latest: null };
const attention: Connection = {
  ...receiving,
  status: "needs_attention",
  lastCheck: { at: "2026-11-17T09:00:00Z", state: "complete", outcome: "held", reason: "multiple_files" },
  held: [{ period: "2026-11", held: 2, active: 1, outcome: "held", reason: "multiple_files", at: "2026-11-17T09:00:00Z" }],
};
const read = (...list: Connection[]): ConnRead => ({ status: "ready", data: { revision: "r15", bySetup: new Map(list.map((c) => [c.setup, c])) } });

const listed = { "aws.payer": "direct", "aws.kind": "standalone", "aws.destination": "new_bucket" };
function detail(extra: Partial<SetupDetail> = {}): SetupDetail {
  const evaluation = evaluate(rules, "aws", listed, {});
  const outcome = evaluation.next && "outcome" in evaluation.next ? evaluation.next.outcome : null;
  return {
    id: "setup-1", cloud: "aws", label: "AWS", state: "open", seq: 3, createdAt: "2026-12-07T01:02:03Z", question: null, outcome, cloudRemoved: false, rulesChanged: false,
    scope: "account", accountLast4: "••3333", revision: "11", createdBy: "u1", answers: listed, values: { aws_account_id: "111122223333" }, valuesMasked: false, facts: {},
    invalidated: [], staleFacts: [], evaluation, ...extra,
  };
}
const row = (id: string): SetupRow => ({
  id, cloud: "aws", label: id, state: "open", seq: 1, createdAt: "2026-12-07T00:00:00Z", question: null, outcome: "aws.billed", cloudRemoved: false, rulesChanged: false,
  scope: "account", accountLast4: undefined,
});
const hub = (conns: ConnRead, l: Locale = "en") =>
  renderToStaticMarkup(<HubView l={l} data={{ status: "ready", rows: [row("setup-1"), row("setup-2")], next: null, more: "idle" }} conns={conns} params={params} selected={null} onMore={noop} onRetry={noop} />);

test("hub rows take their state and last delivery from the connection read", () => {
  for (const l of locales) {
    const html = hub(read(receiving), l);
    const text = plain(html);
    assert.ok(text.includes(t(l, "conn.state.receiving")) && text.includes(t(l, "journey.details")) && !text.includes(t(l, "conn.next.receiving")), l);
    assert.ok(text.includes(t(l, "col.delivery")) && text.includes(t(l, "conn.notConnected")), l);
    assert.ok(text.includes(t(l, "state.listed")), l);
    assert.ok(text.includes(t(l, "hub.noticeReading")) && !text.includes(t(l, "hub.notice")), l);
    assert.ok(html.includes('<bdi dir="ltr">2026-11-16 09:00 UTC</bdi>'), l);
  }
  for (const l of locales) {
    const text = plain(hub(read({ ...receiving, lastCheckedAt: "2026-12-08T11:30:00Z" }), l));
    assert.ok(!text.includes(t(l, "conn.lastChecked")) && !text.includes(t(l, "hub.revision")), l);
    const panel = plain(renderToStaticMarkup(<ConnectionStatus l={l} connection={receiving} canCheck check={ready} />));
    for (const key of ["conn.lastChecked", "conn.period", "conn.version", "conn.rows"] as const)
      assert.ok(panel.includes(t(l,key)), l);
    assert.ok(panel.includes(receiving.latest!.period), l);
    assert.ok(!plain(hub(read(waiting), l)).includes("2026-11-16 09:00 UTC"));
    assert.ok(!plain(hub(read(waiting), l)).includes(t(l, "conn.notChecked")));
  }
  const waitingText = plain(hub(read(waiting)));
  assert.ok(waitingText.includes("Waiting for access") && waitingText.includes("None yet") && waitingText.includes("Finish the AWS steps"));
  const attentionText = plain(hub(read(attention)));
  assert.ok(attentionText.includes("Needs attention") && attentionText.includes(t("en", "conn.reason.multiple_files")) && attentionText.includes(t("en", "conn.heldShort")));
  assert.ok(attentionText.includes(t("en", "conn.next.open")) && !attentionText.includes(t("en", "conn.next.attention")));
  const refused: Connection = { ...attention, latest: { ...receiving.latest!, rows: 1 }, held: [{ ...attention.held[0], active: null, period: "2026-10", outcome: "refused" }] };
  for (const l of locales) {
    const text = plain(hub(read(refused), l));
    assert.ok(text.includes(t(l, "conn.refusedShort")) && !text.includes(t(l, "conn.heldShort")), l);
    assert.ok(!text.includes(t(l, "hub.oneRow", { rows: 1 })), l);
  }
  const noReader = plain(hub(read({ ...waiting, readerConfigured: false })));
  assert.ok(noReader.includes(t("en", "hub.noticeNoReader")));
});

test("the hub keeps setups visible and says so when the connection read fails, and adds no column before any connection", () => {
  const failed = hub({ status: "error", problem: "busy" });
  assert.ok(plain(failed).includes(t("en", "conn.readError")) && plain(failed).includes("Can't be loaded") && plain(failed).includes("AWS steps listed"));
  assert.ok(!plain(failed).includes(t("en", "hub.notice")) && !failed.includes("cloud-notice"));
  const loading = hub({ status: "loading" });
  assert.ok(!plain(loading).includes("Last delivery") && !loading.includes("cloud-notice") && !plain(loading).includes(t("en", "conn.readError")));
  const none = hub(read());
  assert.ok(!plain(none).includes("Last delivery") && plain(none).includes(t("en", "hub.notice")));
});

test("the detail panel shows delivery, held revisions and Check now only to those who can use it", () => {
  for (const l of locales) {
    const html = renderToStaticMarkup(
      <DetailView l={l} detail={detail()} params={params} origin="https://billing.example.test" panel saving={idle} say={noop} onClose={noop} onRetire={noop} onReload={noop} connection={attention} check={action()} />,
    );
    const text = plain(html);
    assert.ok(text.includes(t(l, "conn.title")) && text.includes(t(l, "conn.lastChecked")) && text.includes(t(l, "conn.held")), l);
    assert.ok(text.includes(t(l, "conn.heldActive", { active: 1 })) && html.includes('<bdi dir="ltr">2026-11</bdi>'), l);
    assert.ok(html.includes(">" + t(l, "conn.checkNow") + "</button>"), l);
    assert.equal(text.split(t(l, "conn.state.attention")).length, 2, l);
  }
  const masked = renderToStaticMarkup(
    <DetailView l="en" detail={detail({ valuesMasked: true, values: { aws_account_id: "********3333" } })} params={params} origin="https://billing.example.test" panel saving={idle} say={noop}
      onClose={noop} onRetire={noop} onReload={noop} connection={receiving} check={action()} />,
  );
  assert.ok(plain(masked).includes(t("en", "conn.noRight")) && !masked.includes(">Check now</button>"));
  const none = renderToStaticMarkup(<DetailView l="en" detail={detail()} params={params} origin="https://billing.example.test" panel saving={idle} say={noop} onClose={noop} onRetire={noop} onReload={noop} />);
  assert.ok(!plain(none).includes("Data delivery") && !none.includes("Check now"));
});

test("Check now explains why it can't run, stays busy while sending and keeps a failed request visible", () => {
  const off = renderToStaticMarkup(<ConnectionStatus l="en" connection={{ ...waiting, readerConfigured: false, nextCheckAt: null }} canCheck check={ready} />);
  assert.ok(plain(off).includes(t("en", "conn.noReader")) && !off.includes("<button") && plain(off).includes(t("en", "conn.nextNoReader")));
  const stopped = renderToStaticMarkup(<ConnectionStatus l="en" connection={{ ...attention, stopped: true, nextCheckAt: null }} canCheck check={ready} />);
  assert.ok(plain(stopped).includes(t("en", "conn.attention.stopped")) && plain(stopped).includes(t("en", "conn.nextStopped")) && stopped.includes(">Check now</button>"));
  const busy = renderToStaticMarkup(<ConnectionStatus l="en" connection={waiting} canCheck check={{ ...ready, busy: true }} />);
  assert.ok(busy.includes('aria-busy="true"') && busy.includes('aria-disabled="true"') && busy.includes(t("en", "conn.checking")) && !busy.includes(" disabled=\"\""));
  const refused = renderToStaticMarkup(<ConnectionStatus l="en" connection={waiting} canCheck check={{ ...ready, problem: "noReader" }} />);
  assert.ok(refused.includes('role="alert"') && plain(refused).includes(t("en", "conn.noReader")));
  const failed = renderToStaticMarkup(<ConnectionStatus l="en" connection={waiting} canCheck check={{ ...ready, problem: "busy" }} />);
  assert.ok(failed.includes('role="alert"') && plain(failed).includes(t("en", "err.busyAction")));
  const reauth = renderToStaticMarkup(<ConnectionStatus l="en" connection={waiting} canCheck check={{ ...ready, problem: "reauth" }} />);
  assert.ok(plain(reauth).includes(t("en", "err.reauth")));
});

test("W11 shows the connection's access state with Last checked and Check now once it is registered", () => {
  for (const l of locales) {
    const html = renderToStaticMarkup(
      <WizardView l={l} detail={detail()} params={params} requested={null} whoDone origin="https://billing.example.test" saving={idle} live="" say={noop} actions={actions} connection={waiting} check={action()} />,
    );
    const text = plain(html);
    assert.ok(text.includes(t(l, "step.access")) && text.includes(t(l, "access.waiting")) && text.includes(t(l, "conn.lastChecked")) && text.includes(t(l, "conn.notChecked")), l);
    assert.ok(html.includes(">" + t(l, "conn.checkNow") + "</button>") && !text.includes(t(l, "access.none")), l);
    assert.ok(!text.includes(t(l, "wiz.future")), l);
  }
  const unregistered = renderToStaticMarkup(
    <WizardView l="en" detail={detail()} params={params} requested={null} whoDone origin="https://billing.example.test" saving={idle} live="" say={noop} actions={actions} />,
  );
  assert.ok(plain(unregistered).includes(t("en", "access.none")) && !unregistered.includes("Check now") && plain(unregistered).includes(t("en", "wiz.future")));
});

test("next steps and causes name an action the viewer can take", () => {
  const { connNextKey, reasonText } = connectionModule;
  const stopped = { ...attention, stopped: true };
  const unknown = { ...attention, lastCheck: null };
  assert.equal(connNextKey(attention, true), "conn.next.attention");
  assert.equal(connNextKey(stopped, true), "conn.next.stopped");
  assert.equal(connNextKey(unknown, true), "conn.next.unknownCause");
  assert.equal(connNextKey(attention, false), "conn.next.askAdmin");
  assert.equal(connNextKey(attention, null), "conn.next.open");
  assert.equal(connNextKey(receiving, false), "conn.next.receiving");
  const other = reasonText("en", "row_count_mismatch");
  assert.ok(other.startsWith(t("en", "conn.reason.other")) && other.endsWith("Code: row_count_mismatch"));
  for (const l of locales) assert.ok(!/reader|mapping|stored settings|Reason code/i.test(reasonText(l, "mapping_not_adopted") + reasonText(l, "installation_key") + reasonText(l, "not_configured")), l);
  const masked = renderToStaticMarkup(<ConnectionStatus l="en" connection={attention} canCheck={false} check={ready} />);
  assert.ok(plain(masked).includes(t("en", "conn.next.askAdmin")));
});

test("a reader without a scheduled check says Check now starts checks, and the page says when it stopped refreshing", () => {
  const unscheduled = renderToStaticMarkup(<ConnectionStatus l="en" connection={{ ...waiting, nextCheckAt: null }} canCheck check={ready} />);
  assert.ok(plain(unscheduled).includes(t("en", "conn.nextUnscheduled")) && !plain(unscheduled).includes(t("en", "conn.nextNoReader")));
  const stopped = renderToStaticMarkup(
    <WizardView l="en" detail={detail()} params={params} requested={null} whoDone origin="https://billing.example.test" saving={idle} live="" say={noop} actions={actions} connection={waiting} check={action()} pollNote="conn.pollStopped" />,
  );
  assert.ok(plain(stopped).includes(t("en", "conn.pollStopped")));
  const arrived = renderToStaticMarkup(
    <WizardView l="en" detail={detail()} params={params} requested={null} whoDone origin="https://billing.example.test" saving={idle} live="" say={noop} actions={actions} connection={receiving} check={action()} />,
  );
  assert.ok(arrived.includes(">" + t("en", "conn.title") + "</h3>") && !arrived.includes(">" + t("en", "step.access") + "</h3>"));
});

test("only unresolved open choices with a successful connection read link to resume", () => {
  const draft = { ...row("setup-9"), question:"aws.kind", outcome:null };
  for (const l of locales) {
    const render = (item:SetupRow, conns:ConnRead) => renderToStaticMarkup(
      <HubView l={l} data={{status:"ready", rows:[item], next:null, more:"idle"}} conns={conns}
        addHref="#/onboarding?setup=choose" params={new URLSearchParams({lang:l,practice:"1"})}
        selected={null} onMore={noop} onRetry={noop}/>);
    const html = render(draft,read());
    assert.ok(html.includes('href="#/connections/cloud/setup-9/setup?practice=1&amp;lang='+l+'"'),l);
    assert.ok(html.includes(t(l,"next.choosing")) && html.includes('href="#/onboarding?setup=choose"'),l);
    for (const change of [{cloudRemoved:true},{state:"retired"},{rulesChanged:true},{question:null}])
      assert.ok(!render({...draft,...change},read()).includes("setup-9/setup"),l);
    for (const result of [{status:"error",problem:"busy"} as const, {status:"loading"} as const, read({...receiving,setup:draft.id})])
      assert.ok(!render(draft,result).includes("setup-9/setup"),l);
  }
});
