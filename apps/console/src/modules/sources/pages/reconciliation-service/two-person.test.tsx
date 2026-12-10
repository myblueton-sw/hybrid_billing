import { test } from "node:test";
import assert from "node:assert/strict";
import { renderToStaticMarkup } from "react-dom/server";
import { AdminError, adminClient, attempt } from "../../../../service/admin";
import { documentOf, profileOf, reconcileReads, runDetailOf, type DocumentRevisions, type LiveRun } from "./api";
import { ApprovalList, approvalDone, describeApproval, FlowLead } from "./approval-parts";
import {
  approvalId, approvalKinds, approvalRefusalOf, baseChoices, boundRevision, ProposalChanged, profileDecisionFields, correctionOffers, correctionRange, finalRefusal, profileOffers, voidOffers, type ApprovalKind, type ApprovalOffer,
} from "./approval-model";
import { ac } from "./approval-copy";
import { runRevision, runTarget } from "./command-parts";
import { DocumentView } from "./Documents";
import { itemsFor } from "./model";
import { LiveDetail } from "./RunDetail";
import { liveBody } from "./fixtures";

const live = (extra: Record<string, unknown> = {}) => runDetailOf({ ...liveBody, ...extra }) as LiveRun;
const text = (html: string) => html.replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/&quot;/g, '"').replace(/&amp;/g, "&").replace(/\s+/g, " ");
const all = { run: true, explain: true, approve: true };
const none = { run: true, explain: true, approve: false };
const pendingVoid = (proposer: string) => ({ pending_void: { reason: "operator", state: "proposed", proposer, proposed: "2026-12-01T00:00:00Z" } });
const shape = (offers: ApprovalOffer[]) => offers.map((o) => (o.state === "offer" ? `${o.kind}:offer` : o.state === "blocked" ? `${o.kind}:blocked:${o.code}` : `${o.kind}:${o.why}`));
const outcome = (fields: Record<string, string>) => ({ status: "accepted", state: fields.state ?? "", job_id: "", fields });

const documentBody = (extra: Record<string, unknown> = {}) => ({
  issuer: "sample-provider-01", account: "sample-acct-01", document: "SYN-RECON-REVISED", current_revision: 2,
  current_runs: [{ run: "sample-recon-open", currency: "USD", state: "open", verdict_as_recorded: "" }],
  superseded: { total: 1, runs: ["sample-recon-superseded"] }, pending_correction: null, corrections: [],
  correction_blockers: { total: 2, runs: [{ run: "sample-recon-superseded", revision: 1, evicted: false, reasons: ["superseded"] }, { run: "sample-recon-open", revision: 2, evicted: false, reasons: ["run_open"] }] },
  server_revision: "r90", ...extra,
});
const doc = (extra: Record<string, unknown> = {}) => documentOf(documentBody(extra));
const pendingCorrection = (proposer: string) => ({ from: 2, to: 1, state: "proposed", proposer, approver: "", closer: "", closing: "", voided: [], proposed: "2026-12-01T00:00:00Z", decided: "" });
const closedOpen = { correction_blockers: { total: 1, runs: [{ run: "sample-recon-superseded", revision: 1, evicted: false, reasons: ["superseded"] }] } };

test("the nine two-person command ids are the ones the server declares", () => {
  assert.deepEqual(approvalKinds.map(approvalId), [
    "reconciliation.reconciliation_void_propose", "reconciliation.reconciliation_void_approve", "reconciliation.reconciliation_void_withdraw",
    "reconciliation.document_revision_correct_propose", "reconciliation.document_revision_correct_approve", "reconciliation.document_revision_correct_withdraw",
    "reconciliation.reconcile_profile_propose", "reconciliation.reconcile_profile_approve", "reconciliation.reconcile_profile_withdraw",
  ]);
});

test("a void is proposed only on a run with no recorded block; the first block replaces the button", () => {
  assert.deepEqual(shape(voidOffers(live(), all, "sample-admin")), ["voidPropose:offer"]);
  assert.deepEqual(shape(voidOffers(live({ refusals: { void: ["billing_linked", "pool_balanced"], correction: [] } }), all, "sample-admin")), ["voidPropose:blocked:billing_linked"]);
  assert.deepEqual(shape(voidOffers(live({ state: "voided", refusals: { void: ["voided"], correction: [] } }), all, "a")), ["voidPropose:blocked:voided"]);
  assert.deepEqual(shape(voidOffers(live(), none, "a")), ["voidPropose:noApproveRight"]);
  assert.deepEqual(shape(voidOffers(live(), null, "a")), ["voidPropose:offer"]);
});

test("the proposer is never offered the approval and only the proposer is offered the withdrawal", () => {
  assert.deepEqual(shape(voidOffers(live(pendingVoid("sample-admin")), all, "sample-admin")), ["voidApprove:proposedByYou", "voidWithdraw:offer"]);
  const other = voidOffers(live(pendingVoid("sample-admin")), all, "sample-admin-2");
  assert.deepEqual(shape(other), ["voidApprove:offer", "voidWithdraw:notProposer"]);
  assert.equal(other[1].state === "text" && other[1].who, "sample-admin");
  assert.deepEqual(shape(voidOffers(live(pendingVoid("x")), none, "y")), ["voidApprove:noApproveRight", "voidWithdraw:noApproveRight"]);
  assert.deepEqual(shape(voidOffers(live({ ...pendingVoid("x"), state: "voided" }), all, "y")), ["voidApprove:runVoided", "voidWithdraw:notProposer"]);
  assert.deepEqual(shape(voidOffers(live(pendingVoid("x")), all, "")), ["voidApprove:offer", "voidWithdraw:offer"]);
});

test("the correction range follows the blockers: a blocker at or above the current revision blocks every target, a lower one sets the floor", () => {
  assert.deepEqual(correctionRange(doc()), { from: 2, to: [], blocking: { code: "run_open", revision: 2, run: "sample-recon-open" }, incomplete: false });
  assert.deepEqual(shape(correctionOffers(doc(), all, "a")), ["correctionPropose:blocked:run_open"]);
  assert.deepEqual(correctionRange(doc(closedOpen)).to, [1]);
  assert.deepEqual(shape(correctionOffers(doc(closedOpen), all, "a")), ["correctionPropose:offer"]);
  const five = doc({ current_revision: 5, correction_blockers: { total: 3, runs: [{ run: "a", revision: 3, evicted: true, reasons: ["evicted"] }, { run: "b", revision: 2, evicted: false, reasons: ["superseded"] }] } });
  assert.deepEqual(correctionRange(five), { from: 5, to: [4, 3], blocking: null, incomplete: true });
  assert.deepEqual(correctionRange(doc({ current_revision: 4, correction_blockers: { total: 0, runs: [] } })).to, [3, 2, 1]);
  assert.deepEqual(shape(correctionOffers(doc({ current_revision: 1, correction_blockers: { total: 0, runs: [] } }), all, "a")), ["correctionPropose:firstRevision"]);
  assert.deepEqual(shape(correctionOffers(doc(), none, "a")), ["correctionPropose:noApproveRight"]);
  assert.deepEqual(shape(correctionOffers(doc({ pending_correction: pendingCorrection("p") }), all, "p")), ["correctionApprove:proposedByYou", "correctionWithdraw:offer"]);
  assert.deepEqual(shape(correctionOffers(doc({ pending_correction: pendingCorrection("p") }), all, "q")), ["correctionApprove:offer", "correctionWithdraw:notProposer"]);
});

test("a profile change is offered from the active version, excluding the active bases", () => {
  const active = { version: 1, name: "reconcile-profile-v1", scope_rule: "s", bases: ["provider_document", "independent_price", "internal_cost"], provisional: true, state: "active" };
  const profile = profileOf({ active, pending: null, server_revision: "r1" });
  assert.deepEqual(shape(profileOffers(profile, all, "a")), ["profilePropose:offer"]);
  assert.deepEqual(shape(profileOffers(profileOf({ active: null, pending: null }), all, "a")), ["profilePropose:noActiveProfile"]);
  assert.deepEqual(shape(profileOffers(profile, none, "a")), ["profilePropose:noApproveRight"]);
  const pending = profileOf({ active, pending: { ...active, version: 2, bases: ["provider_document"], state: "proposed", proposer: "p" } });
  assert.deepEqual(shape(profileOffers(pending, all, "p")), ["profileApprove:proposedByYou", "profileWithdraw:offer"]);
  assert.deepEqual(shape(profileOffers(pending, all, "q")), ["profileApprove:offer", "profileWithdraw:notProposer"]);
  const choices = baseChoices(active.bases).map((c) => c.join(","));
  assert.equal(choices.length, 6);
  assert.ok(!choices.includes("provider_document,independent_price,internal_cost"));
  assert.ok(choices.includes("provider_document"));
  assert.equal(baseChoices(["provider_document"]).length, 6);
  assert.ok(baseChoices(["provider_document"]).some((c) => c.length === 3));
});

test("a blocked step is a focusable aria-disabled button described by its reason; a missing right is a sentence without a button", () => {
  const offers = voidOffers(live({ refusals: { void: ["billing_linked"], correction: [] } }), all, "a");
  const html = renderToStaticMarkup(<ApprovalList l="en" offers={offers} opened={null} onToggle={() => undefined} panel={() => null} />);
  assert.match(html, /<button aria-describedby="rs-why-voidPropose" type="button" class="button rs-button" data-variant="secondary" aria-disabled="true">Propose a void<\/button>/);
  assert.match(html, /<p id="rs-why-voidPropose" class="rs-blocked">A void would be refused now: Linked to billing <bdi dir="ltr" class="rs-code">billing_linked<\/bdi><\/p>/);
  assert.doesNotMatch(html, / disabled[ =>]/);
  const right = renderToStaticMarkup(<ApprovalList l="en" offers={voidOffers(live(), none, "a")} opened={null} onToggle={() => undefined} panel={() => null} />);
  assert.doesNotMatch(right, /<button/);
  assert.match(text(right), /Propose a void : You cannot do this: it needs the right to propose and approve reconciliation changes\./);
  const mine = text(renderToStaticMarkup(<ApprovalList l="en" offers={voidOffers(live(pendingVoid("me")), all, "me")} opened={null} onToggle={() => undefined} panel={() => null} />));
  assert.match(mine, /Approve the void : You proposed this, so another person with the right must approve it\./);
  const correction = renderToStaticMarkup(<ApprovalList l="en" offers={correctionOffers(doc(), all, "a")} opened={null} onToggle={() => undefined} panel={() => null} />);
  assert.match(text(correction), /A correction would be refused now: run sample-recon-open at r2 — Run still open run_open/);
  assert.match(correction, /run <bdi dir="ltr" class="rs-code">sample-recon-open<\/bdi> at <bdi dir="ltr" class="rs-code">r2<\/bdi> — Run still open <bdi dir="ltr" class="rs-code">run_open<\/bdi>/);
  const open = renderToStaticMarkup(<ApprovalList l="en" offers={voidOffers(live(pendingVoid("x")), all, "y")} opened="voidApprove" onToggle={() => undefined} panel={() => <p>panel</p>} />);
  assert.match(open, /aria-expanded="true" aria-controls="rs-panel-voidApprove" type="button" class="button rs-button" data-variant="secondary"/);
  assert.match(open, /<div id="rs-panel-voidApprove"><p>panel<\/p><\/div>/);
  for (const l of ["ko", "ar"] as const) assert.match(renderToStaticMarkup(<ApprovalList l={l} offers={offers} opened={null} onToggle={() => undefined} panel={() => null} />), /billing_linked/);
});

test("refusals: stage lists only the traced causes, stale and self close the panel, conflicts name their causes", () => {
  const stage = new AdminError("stage", [], 0, "", "invalid_stage");
  const stale = new AdminError("approval_stale", [], 0, "", "approval_stale");
  const self = new AdminError("self", [], 0, "", "self_approval_denied");
  const conflict = new AdminError("conflict", [], 0, "", "revision_conflict");
  assert.deepEqual([stage, stale, self, conflict].map(approvalRefusalOf), ["stage", "stale", "self", "conflict"]);
  assert.equal(approvalRefusalOf(new AdminError("invalid", ["to"])), "");
  assert.deepEqual([stage, stale, self, conflict].map((e) => finalRefusal(e)), [false, true, true, false]);
  const render = (kind: ApprovalKind, e: unknown, values = {}) => text(renderToStaticMarkup(<>{describeApproval("en", kind, <p>fresh</p>, values)(e)}</>));
  const propose = render("voidPropose", stage);
  for (const cause of ["already voided", "sealed evidence bundle", "linked to billing", "shared pool", "removed by retention"]) assert.ok(propose.includes(cause), cause);
  assert.match(propose, /fresh/);
  assert.match(render("voidApprove", stage), /You no longer hold the right to approve/);
  assert.match(render("correctionPropose", stage), /A run above the chosen revision is still open/);
  assert.match(render("correctionPropose", stage), /A run removed by retention lies above the chosen revision/);
  assert.match(render("profilePropose", stage), /same as the active profile's/);
  assert.match(render("voidApprove", stale), /approval_stale: the proposal changed since you read it\..*Nothing was approved\..*fresh/);
  assert.match(render("correctionApprove", self), /self_approval_denied: you proposed this/);
  assert.match(render("correctionPropose", conflict, { from: 2 }), /revision_conflict: .*r2 is no longer the current revision, or another correction is already pending/);
  assert.match(render("voidPropose", conflict), /a void is already pending from another person or with another reason/);
  assert.equal(describeApproval("en", "voidApprove", null)(conflict), "");
  for (const l of ["ko", "ar"] as const) assert.match(text(renderToStaticMarkup(<>{describeApproval(l, "voidApprove", null)(stale)}</>)), /approval_stale/);
});

test("a lost-right approval reads as closed, never as an approval, in every flow and language", () => {
  const lost = outcome({ state: "closed", reason: "requester_lost_right", run: "r1" });
  assert.equal(approvalDone("en", "voidApprove", lost, { run: "r1" }), "The proposer no longer holds the right, so the server closed the proposal. Nothing was voided.");
  assert.equal(approvalDone("en", "correctionApprove", lost, {}), "The proposer no longer holds the right, so the server closed the proposal. Nothing was corrected.");
  assert.equal(approvalDone("en", "profileApprove", lost, {}), "The proposer no longer holds the right, so the server closed the proposal. Nothing was changed.");
  for (const l of ["ko", "ar"] as const) assert.doesNotMatch(approvalDone(l, "voidApprove", lost, {}), /\{/);
  assert.equal(approvalDone("en", "voidApprove", outcome({ state: "voided", run: "r1" }), {}), "Run r1 voided.");
  assert.equal(approvalDone("en", "voidPropose", outcome({ state: "proposed", run: "r1" }), {}), "Void of run r1 proposed. Another person with the right must approve it.");
  assert.equal(approvalDone("en", "voidWithdraw", outcome({ state: "withdrawn", run: "r1" }), {}), "Void proposal for run r1 withdrawn.");
  assert.equal(approvalDone("en", "correctionApprove", outcome({ state: "approved", document: "D", to: "1", voided: "a,b" }), {}), "Correction of D to r1 approved. Runs voided: a, b.");
  assert.equal(approvalDone("en", "correctionApprove", outcome({ state: "approved", document: "D", to: "1", voided: "" }), {}), "Correction of D to r1 approved. No run was voided.");
  assert.equal(approvalDone("en", "correctionPropose", outcome({ state: "proposed", document: "D", from: "2", to: "1" }), {}), "Correction of D from r2 to r1 proposed. Another person with the right must approve it.");
  assert.equal(approvalDone("en", "profileApprove", outcome({ state: "active", version: "2" }), {}), "Profile v2 is now active.");
  assert.equal(approvalDone("en", "profileApprove", outcome({ state: "closed", version: "2" }), {}), "The server answered with the state closed.");
});

test("an approval is sent with the server_revision just read, the fixed reason and the run target; a lost right is reported as closed", async () => {
  const calls: { url: string; init: RequestInit }[] = [];
  const fetcher = (async (url: string, init: RequestInit) => {
    calls.push({ url, init });
    if (init.method === "GET") return new Response(JSON.stringify({ ...liveBody, ...pendingVoid("sample-admin"), server_revision: "r70" }), { status: 200 });
    return new Response(JSON.stringify({ status: "accepted", business_state: "closed", result_revision: "r71", fields: { run: "sample-recon-ready", state: "closed", reason: "requester_lost_right" } }), { status: 200 });
  }) as typeof fetch;
  const api = adminClient("csrf-1", fetcher);
  const expected = await runRevision(reconcileReads(api), "sample-recon-ready")();
  const out = await api.command(approvalId("voidApprove"), runTarget("sample-recon-ready"), expected, "approve", { reason: "operator" }, attempt());
  assert.equal(calls[1].url, "/api/v1/commands/reconciliation.reconciliation_void_approve");
  const sent = JSON.parse(String(calls[1].init.body));
  assert.equal(sent.expected_revision, "r70");
  assert.equal(sent.target_id, "reconciliation-run:sample-recon-ready");
  assert.deepEqual(sent.body, { reason: "operator" });
  assert.match(approvalDone("en", "voidApprove", out, { run: "sample-recon-ready" }), /closed the proposal\. Nothing was voided\./);
});

test("a profile approval is bound to the proposal on screen: a re-read with the same version but other bases sends nothing", async () => {
  const active = { version: 1, name: "reconcile-profile-v1", scope_rule: "s", bases: ["provider_document", "independent_price", "internal_cost"], provisional: true, state: "active" };
  const shownBody = { active, pending: { ...active, version: 2, bases: ["provider_document"], state: "proposed", proposer: "p", proposed: "2026-12-01T00:00:00Z" }, server_revision: "r5" };
  const shown = profileOf(shownBody).pending;
  const run = async (body: unknown) => {
    const calls: string[] = [];
    const bodies: unknown[] = [];
    let changed = 0;
    const fetcher = (async (url: string, init: RequestInit) => {
      calls.push(`${init.method} ${url}`);
      if (init.method !== "GET") bodies.push(JSON.parse(String(init.body)).body);
      if (init.method === "GET") return new Response(JSON.stringify(body), { status: 200 });
      return new Response(JSON.stringify({ status: "accepted", business_state: "active", result_revision: "r6", fields: { version: "2", state: "active" } }), { status: 200 });
    }) as typeof fetch;
    const api = adminClient("csrf-1", fetcher);
    const reads = reconcileReads(api);
    const expected = boundRevision(() => reads.profile(), (r) => r.pending, (r) => r.serverRevision, shown, () => { changed += 1; });
    try {
      await api.command(approvalId("profileApprove"), "reconciliation", await expected(), "approve", profileDecisionFields(shown), attempt());
      return { calls, changed, sent: true, bodies };
    } catch (err) {
      assert.ok(err instanceof ProposalChanged);
      return { calls, changed, sent: false, bodies };
    }
  };
  const other = await run({ ...shownBody, pending: { ...shownBody.pending, bases: ["provider_document", "internal_cost"] }, server_revision: "r6" });
  assert.equal(other.calls.length, 1);
  assert.match(other.calls[0], /^GET .*\/profile$/);
  assert.deepEqual([other.changed, other.sent], [1, false]);
  const reproposed = await run({ ...shownBody, pending: { ...shownBody.pending, proposed: "2026-12-02T00:00:00Z" } });
  assert.equal(reproposed.sent, false);
  const gone = await run({ ...shownBody, pending: null });
  assert.equal(gone.sent, false);
  const same = await run(shownBody);
  assert.equal(same.sent, true);
  assert.equal(same.calls.length, 2);
  assert.deepEqual(same.bodies, [{ version: "2", bases: "provider_document" }]);
  assert.deepEqual(other.bodies, []);
  assert.deepEqual(profileDecisionFields(profileOf({ ...shownBody, pending: { ...shownBody.pending, bases: ["provider_document", "internal_cost"] } }).pending), { version: "2", bases: "provider_document,internal_cost" });
  const stale = new AdminError("approval_stale", [], 0, "", "approval_stale"), conflict = new AdminError("conflict", [], 0, "", "revision_conflict");
  assert.equal(finalRefusal(conflict, "profileWithdraw"), true);
  assert.equal(finalRefusal(conflict, "voidWithdraw"), false);
  const fresh = <p>fresh-read</p>;
  assert.match(text(renderToStaticMarkup(<>{describeApproval("en", "profileApprove", fresh)(stale)}</>)), /bases differ from those shown\. Nothing was approved\..*fresh-read/);
  assert.match(text(renderToStaticMarkup(<>{describeApproval("en", "profileWithdraw", fresh)(conflict)}</>)), /bases differ from those shown\. Nothing was withdrawn\..*fresh-read/);
});

test("the document read is parsed strictly and asked for with the three encoded keys", async () => {
  const d: DocumentRevisions = doc({ pending_correction: pendingCorrection("p"), corrections: [{ ...pendingCorrection("p"), state: "closed", closer: "q", closing: "requester_lost_right", decided: "2026-12-02T00:00:00Z" }] });
  assert.equal(d.currentRevision, 2);
  assert.equal(d.pending?.proposer, "p");
  assert.equal(d.corrections[0].closing, "requester_lost_right");
  assert.equal(d.blockers.runs[1].reasons[0], "run_open");
  assert.throws(() => documentOf({ ...documentBody(), current_runs: "x" }), AdminError);
  assert.throws(() => documentOf({ ...documentBody(), issuer: "" }), AdminError);
  assert.throws(() => documentOf({ ...documentBody(), correction_blockers: { total: 1 } }), AdminError);
  let asked = "";
  const reads = reconcileReads({ read: async (path: string) => { asked = path; return documentBody(); } });
  await reads.document({ issuer: "a b", account: "c/d", document: "e" });
  assert.equal(asked, "/reconciliation/documents?issuer=a%20b&account=c%2Fd&document=e");
});

test("the document view labels a superseded blocker by its own revision and keeps the closing in the history", () => {
  const d = doc({ corrections: [{ ...pendingCorrection("p"), state: "closed", closer: "q", closing: "requester_lost_right" }],
    correction_blockers: { total: 2, runs: [{ run: "sample-recon-superseded", revision: 1, evicted: false, reasons: ["superseded"] }, { run: "gone", revision: 3, evicted: true, reasons: ["evicted"] }] } });
  const html = text(renderToStaticMarkup(<DocumentView l="en" doc={d} onSelectRun={() => undefined} actions={<p>actions</p>} />));
  assert.match(html, /Blocks a correction only to a revision below r1/);
  assert.match(html, /Removed by retention; blocks a correction to a revision below r3/);
  assert.match(html, /Closed: the proposer lost the right requester_lost_right/);
  assert.match(html, /closed when q tried to approve/);
  assert.match(html, /No correction is pending\. actions/);
  assert.match(html, /Current revision r2/);
  for (const item of ["document-current", "superseded", "correction-pending", "corrections", "correction-blockers"]) assert.ok(renderToStaticMarkup(<DocumentView l="en" doc={d} onSelectRun={() => undefined} />).includes(item), item);
});

test("the void actions sit in the void and correction section, with a way to the document revisions", () => {
  const html = text(renderToStaticMarkup(<LiveDetail l="en" d={live()} heading={<h3>run</h3>} voidActions={<p>void-actions</p>} onDocument={() => undefined} />));
  const changes = html.indexOf("Void and correction"), actions = html.indexOf("void-actions"), link = html.indexOf("Read this run's document revisions"), links = html.indexOf("Links");
  assert.ok(changes >= 0 && actions > changes && link > actions && links > link, html);
});

test("the reported items include the two-person items and the document items only when a document is chosen", () => {
  const detail = itemsFor("source", "r", false);
  for (const item of ["void-propose", "void-approve", "void-withdraw", "profile-propose", "profile-approve", "profile-withdraw", "document-read"]) assert.ok(detail.includes("S06:recon:action:" + item), item);
  assert.ok(!detail.includes("S06:recon:action:correction-propose"));
  assert.ok(itemsFor("source", "", false, true).includes("S06:recon:action:correction-propose"));
  assert.ok(!itemsFor("source", "r", true).includes("S06:recon:action:void-propose"));
  assert.ok(!itemsFor("source", "r", false, false, false).some((x) => x.includes("profile-")));
  const ids = itemsFor("source", "r", false, true);
  assert.equal(new Set(ids).size, ids.length);
});

test("on a voided run only the reason under the blocked button remains", () => {
  const voided = live({ state: "voided", void_reason: "operator", refusals: { void: ["run_voided"], correction: ["run_voided"] } });
  const html = text(renderToStaticMarkup(<LiveDetail l="en" d={voided} heading={<h3>run</h3>} voidActions={<p>void-actions</p>} />));
  assert.doesNotMatch(html, /A void would be refused now:|Correction: no block|A correction voiding this run/);
  const offers = voidOffers(voided, all, "a");
  const list = text(renderToStaticMarkup(<ApprovalList l="en" offers={offers} opened={null} onToggle={() => undefined} panel={() => null} />));
  assert.match(list, /A void would be refused now: .+ run_voided/);
});

test("the flow lead appears only when a row in the flow offers a button", () => {
  const lead = (offers: ApprovalOffer[]) => renderToStaticMarkup(<FlowLead l="en" offers={offers} />);
  const first = correctionOffers(doc({ current_revision: 1, correction_blockers: { total: 0, runs: [] } }), all, "a");
  assert.deepEqual(shape(first), ["correctionPropose:firstRevision"]);
  assert.equal(lead(first), "");
  assert.equal(lead(voidOffers(live(), none, "a")), "");
  assert.equal(lead(voidOffers(live({ refusals: { void: ["billing_linked"], correction: [] } }), all, "a")), "");
  assert.equal(lead(voidOffers(live(pendingVoid("me")), all, "x")), '<p class="rs-note">Needs another person with the right to approve.</p>');
  assert.match(lead(voidOffers(live(), all, "a")), /Needs another person/);
});

test("every two-person string exists in three languages", () => {
  for (const kind of approvalKinds) for (const l of ["en", "ko", "ar"] as const) assert.ok(ac(l, kind).length > 0);
  assert.notEqual(ac("ko", "voidPropose"), ac("en", "voidPropose"));
  assert.notEqual(ac("ar", "voidPropose"), ac("en", "voidPropose"));
});
