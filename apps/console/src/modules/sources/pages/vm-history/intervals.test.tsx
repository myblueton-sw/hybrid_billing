import { test } from "node:test";
import assert from "node:assert/strict";
import type { ReactElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { AdminError } from "../../../../service/admin";
import type { Locale } from "../../../../shared/types";
import { proposalsOf, recordsOf, vmReads } from "./api";
import { proposalsBody, recordsBody } from "./fixtures";
import { ic } from "./interval-copy";
import { commandOf, doneText, finalRefusal, offerFor, proposalIdFor, refusalKey, sourceTarget, validDay } from "./interval-model";
import { Awaiting, Fingerprint, Pager, ProposeForm, RecordsForm, RecordsTable } from "./Intervals";
import { Shell } from "./parts";

const noop = () => undefined;
const html = (e: ReactElement) => renderToStaticMarkup(e);
const text = (h: string) => h.replace(/<[^>]+>/g, " ").replace(/\s+/g, " ").trim();
const proposals = proposalsOf(proposalsBody);
const records = recordsOf(recordsBody);
const all = { approve: true, record: false };
const awaiting = (l: Locale, rights = all, opened = "", me = "admin-1") =>
  html(<Awaiting l={l} zone="UTC" data={proposals} me={me} rights={rights} opened={opened} onToggle={noop} button={() => noop} panel={(p) => <p data-stub={p.proposal}>panel</p>} />);
const refused = (code: string) => new AdminError("refused", [], 0, "", code, "req-1");

test("the proposals and records reads keep digests, results and standings, and a zero time reads as not stated", () => {
  assert.equal(proposals.total, 27);
  assert.equal(proposals.serverRevision, "r12");
  assert.deepEqual(proposals.proposals[0].results, { configuration: "complete", energy: "settled" });
  assert.deepEqual(proposals.proposals[1].results, { configuration: "", energy: "" });
  assert.equal(proposals.proposals[0].digest.length, 64);
  assert.deepEqual(records.records.map((r) => [r.state, r.standing, r.revision]), [["superseded", "", 1], ["approved", "superseded_pending", 2], ["approved", "raw_evicted", 1], ["approved", "", 1]]);
  assert.equal(records.records[2].approved, "");
  assert.throws(() => proposalsOf({ proposals: [{ proposal: "p", digest: "" }] }), (e: unknown) => e instanceof AdminError && e.failure === "invalid");
});

test("the reads ask for aggregate proposals and an asset's records with an integer offset", async () => {
  const paths: string[] = [];
  const reads = vmReads({ read: async (p: string) => { paths.push(p); return p.includes("proposals") ? proposalsBody : recordsBody; } } as never);
  await reads.proposals("synthetic-vcenter:lab", 0);
  await reads.proposals("synthetic-vcenter:lab", 25);
  await reads.records("synthetic-vcenter:lab", "vm/1", 50);
  assert.deepEqual(paths, [
    "/vmhistory/sources/synthetic-vcenter%3Alab/proposals?family=aggregate&limit=25",
    "/vmhistory/sources/synthetic-vcenter%3Alab/proposals?family=aggregate&limit=25&after=25",
    "/vmhistory/sources/synthetic-vcenter%3Alab/assets/vm%2F1/aggregates?limit=25&after=50",
  ]);
});

test("one's own proposal offers Withdraw and says another administrator must approve; others offer Review and approve", () => {
  assert.deepEqual(offerFor({ proposer: "admin-1" }, "admin-1", all), { step: "withdraw", own: true, why: null });
  assert.deepEqual(offerFor({ proposer: "admin-2" }, "admin-1", all), { step: "approve", own: false, why: null });
  assert.deepEqual(offerFor({ proposer: "admin-2" }, "admin-1", { approve: false, record: true }), { step: null, own: false, why: "approveNeeds" });
  assert.deepEqual(offerFor({ proposer: "admin-1" }, "", all).step, "approve");
  const h = awaiting("en");
  const t = text(h);
  assert.match(t, /^Showing 1–2 of 27\./);
  assert.match(t, /Proposal Asset Day \(UTC\) .* agg-2026-12-02-a1b2c3 vm-1 2026-12-02 admin-2 .* Configuration: Complete — billable complete Energy: Settled — billable settled Review and approve/);
  assert.match(t, /host-1 .* Configuration: Not stated Energy: Not stated You proposed this; another administrator must approve it\. Withdraw$/);
  assert.match(h, /data-step="approve" aria-label="Review and approve agg-2026-12-02-a1b2c3" aria-expanded="false"/);
  assert.match(h, /data-step="withdraw" aria-label="Withdraw agg-2026-12-02-d4e5f6"/);
  assert.match(h, /<colgroup><col class="vm-w16"\/>/);
  assert.doesNotMatch(t, /9f2c4a1be07d/);
});

test("without the approve right the actions are explained, not offered; an opened row shows its panel below the table", () => {
  const none = awaiting("en", { approve: false, record: true });
  assert.doesNotMatch(none, /data-step=/);
  assert.match(text(none), /Approving needs Approve VM history changes\./);
  assert.match(text(none), /You proposed this; another administrator must approve it\. Withdrawing needs Approve VM history changes\./);
  const open = awaiting("en", all, "agg-2026-12-02-a1b2c3");
  assert.match(open, /aria-expanded="true" aria-controls="vm-decision"/);
  assert.match(open, /<\/table><\/div><div id="vm-decision" class="vm-command" data-decision="agg-2026-12-02-a1b2c3"><p data-stub="agg-2026-12-02-a1b2c3">/);
  const empty = text(html(<Awaiting l="en" zone="UTC" data={proposalsOf({ proposals: [], total: 0 })} me="" rights={all} opened="" onToggle={noop} button={() => noop} panel={() => null} />));
  assert.equal(empty, "None waiting for approval.");
});

test("the fingerprint shows the short form, says what it binds, and discloses the full value", () => {
  const long = text(html(<Fingerprint l="en" digest={proposals.proposals[0].digest} />));
  assert.match(long, /^Proposal fingerprint: 9f2c4a1be07d… · A decision applies only to this exact proposal\. Show full fingerprint 9f2c4a1be07d55aa/);
  assert.doesNotMatch(html(<Fingerprint l="en" digest="short" />), /<details>/);
});

test("the pager turns by offset and hides at a single page", () => {
  const first = html(<Pager l="en" after={0} count={25} total={27} busy={false} onTurn={noop} />);
  assert.equal(text(first), "Next page");
  assert.equal(text(html(<Pager l="en" after={25} count={2} total={27} busy={true} onTurn={noop} />)), "First page");
  assert.match(html(<Pager l="en" after={25} count={2} total={27} busy={true} onTurn={noop} />), /aria-disabled="true"/);
  assert.equal(html(<Pager l="en" after={0} count={2} total={2} busy={false} onTurn={noop} />), "");
});

test("approved records read standings and states as words, a replaced revision says so, and None shows when empty", () => {
  const h = html(<RecordsTable l="en" zone="UTC" data={records} />);
  const t = text(h);
  assert.match(t, /^Showing 1–4 of 4\./);
  assert.match(t, /2026-11-30 1 Replaced by a later revision superseded Replaced by a later revision Complete — billable complete Incomplete — not billable incomplete admin-2/);
  assert.match(t, /2026-11-30 2 Approved approved Needs action: Changed after approval — a new revision is needed\. superseded_pending/);
  assert.match(t, /Raw readings removed — record no longer usable\. raw_evicted Not applicable not_applicable Not stated admin-2 Not stated/);
  assert.match(t, /2026-12-02 1 Approved approved Current Complete — billable/);
  assert.match(h, /data-standing="raw_evicted"/);
  assert.match(h, /<th scope="col" class="cell-num">Revision<\/th>/);
  assert.doesNotMatch(t, /Billing zone:/);
  const moved = text(html(<RecordsTable l="en" zone="Asia/Seoul" data={records} />));
  assert.match(moved, /^Showing 1–4 of 4\. Approved records Day \(Asia\/Seoul\) .* 2026-11-30 Billing zone: UTC 1 Replaced/);
  assert.doesNotMatch(t, / — \s*$| - /);
  assert.equal(text(html(<RecordsTable l="en" zone="UTC" data={recordsOf({ aggregates: [], total: 0 })} />)), "No approved daily usage records for this asset.");
});

test("the propose form names the zone and the waiting time; days and ids are checked before anything is sent", () => {
  const h = html(<ProposeForm l="en" zone="Asia/Seoul" asset="vm-1" day="" onReview={noop} />);
  assert.equal(text(h).replace(/&#x27;/g, "'"), "Asset The VM or host ID, as shown under Assets. Day YYYY-MM-DD, a whole day in the billing zone Asia/Seoul. A day can be proposed only after it has ended there, "
    + "the installation's waiting time has passed and its collection is finished. An earlier proposal is refused and nothing changes. Review proposal");
  assert.equal([...h.matchAll(/ value="([^"]*)"/g)].map((m) => m[1]).join("|"), "vm-1|");
  assert.match(h, /aria-describedby="[^"]+-hint"/);
  assert.match(text(h), /Review proposal$/);
  assert.match(text(html(<RecordsForm l="en" asset="" onShow={noop} />)), /Show records$/);
  assert.ok(validDay("2026-12-03"));
  for (const bad of ["2026-02-30", "2026-12-3", "2026-12-03T00:00:00Z", ""]) assert.equal(validDay(bad), false, bad);
  assert.equal(proposalIdFor("2026-12-03", () => 0.99), "agg-2026-12-03-ffffff");
  assert.match(proposalIdFor("2026-12-03"), /^agg-2026-12-03-[0-9a-f]{6}$/);
  assert.equal(commandOf("approve"), "vmhistory.aggregate_approve");
  assert.equal(sourceTarget("vcenter:prod"), "vm-source:vcenter:prod");
});

test("refusals use the plan's words per command, and a stale or no-longer-waiting decision cannot be resent", () => {
  assert.equal(ic("en", refusalKey("approve", refused("approval_stale"))!), "Not approved: the proposal changed after you loaded it. Review it again.");
  assert.equal(refusalKey("propose", refused("invalid_stage")), "stagePropose");
  assert.equal(refusalKey("withdraw", refused("invalid_stage")), "stageWithdraw");
  assert.match(ic("en", refusalKey("propose", refused("dependency_unavailable"))!), /^Not sent: the day cannot be decided yet, or a required service is unavailable\. The day may not have ended in the billing zone, the installation's waiting time/);
  assert.match(ic("en", refusalKey("propose", refused("prerequisite_failed"))!), /^Not sent: a limit was reached \(too many waiting proposals for this source, or the journal budget is full\)\. Decide or withdraw waiting proposals\./);
  assert.equal(ic("en", refusalKey("approve", refused("permission_denied"))!), "Not sent: you do not hold Approve VM history changes.");
  assert.equal(refusalKey("approve", refused("something_new")), null);
  assert.equal(refusalKey("approve", new Error("x")), null);
  assert.ok(finalRefusal("approve", refused("approval_stale")));
  assert.ok(finalRefusal("approve", refused("self_approval_denied")));
  assert.equal(finalRefusal("propose", refused("dependency_unavailable")), false);
});

test("outcomes name what happened, including a proposal closed because its proposer lost the right", () => {
  const subject = { proposal: "agg-2026-12-02-a1b2c3", asset: "vm-1", day: "2026-12-02" };
  const out = (state: string) => ({ status: "ok", state, job_id: "", fields: { state, proposal: subject.proposal } });
  assert.equal(doneText("en", "propose", out("proposed"), subject), "Proposed: daily usage record agg-2026-12-02-a1b2c3. Another administrator must approve it.");
  assert.equal(doneText("en", "approve", out("approved"), subject), "Approved: vm-1, 2026-12-02.");
  assert.match(doneText("en", "approve", out("closed"), subject), /^Not approved: the proposer no longer holds Approve VM history changes/);
  assert.equal(doneText("en", "withdraw", out("withdrawn"), subject), "Withdrawn: agg-2026-12-02-a1b2c3.");
  assert.equal(doneText("en", "propose", out("approved"), subject), "Sent. The server reports the state approved.");
});

test("every locale renders the daily usage record pieces, Arabic right to left", () => {
  for (const l of ["ko", "ar"] as Locale[]) {
    const h = html(<Shell l={l}>{awaiting(l) as never}</Shell>);
    assert.match(h, l === "ar" ? /dir="rtl"/ : /dir="ltr"/);
    assert.match(h, /data-copy="draft"/);
    assert.doesNotMatch(text(awaiting(l)), /Review and approve|Withdraw/);
    assert.doesNotMatch(text(html(<RecordsTable l={l} zone="UTC" data={records} />)), /Replaced by|Needs action/);
  }
});
