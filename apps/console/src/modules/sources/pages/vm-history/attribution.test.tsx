import { test } from "node:test";
import assert from "node:assert/strict";
import type { ReactElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { AdminError } from "../../../../service/admin";
import type { Locale } from "../../../../shared/types";
import { attributionOf, usesOf, vmReads } from "./api";
import { attributionBody, usesPageBody } from "./fixtures";
import { ac } from "./attribution-copy";
import { billCommandOf, billDoneText, billFinal, billRefusalKey, rangeProblems, recordIdFor, rowOf } from "./attribution-model";
import { DayTable, NeedsAction, Notes, RangeForm, UsesTable } from "./Attribution";
import { validAsset } from "./interval-model";
import { Shell } from "./parts";

const noop = () => undefined;
const html = (e: ReactElement) => renderToStaticMarkup(e);
const text = (h: string) => h.replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/\s+/g, " ").trim();
const data = attributionOf(attributionBody);
const uses = usesOf(usesPageBody);
const source = "synthetic-vcenter:lab";
const all = { approve: false, record: true };
const days = (l: Locale = "en", rights = all, opened = "", u = uses) =>
  html(<DayTable l={l} zone="UTC" host="host-1" source={source} data={data} uses={u} rights={rights} opened={opened} onOpen={noop} button={() => noop} panel={<p data-stub="">panel</p>} />);
const refused = (code: string) => new AdminError("refused", [], 0, "", code, "req-1");
const row = (n: number, rights = all, u: typeof uses | null = uses) => rowOf(data.days[n], source, u, rights);

test("the attribution and uses reads keep records, digests, shares and the unreconciled items", async () => {
  assert.deepEqual(data.days.map((d) => [d.day, !!d.record, !!d.frozen, d.blockers.length]), [
    ["2026-11-29", false, false, 0], ["2026-11-30", false, false, 2], ["2026-12-01", true, false, 0], ["2026-12-02", true, false, 0], ["2026-12-03", false, true, 1], ["2026-12-04", true, false, 0]]);
  assert.equal(data.days[2].record?.digest.length, 64);
  assert.deepEqual(data.days[2].record?.shares[0], { organization: "cust-a", microjoules: "43199999000000" });
  assert.equal(data.days[5].record?.useExpected, false);
  assert.deepEqual(uses.uses.map((u) => [u.id, u.record, u.state]), [["use-1", "attr-2026-12-02-bbbbbb", "active"], ["use-0", "attr-old", "released"]]);
  assert.deepEqual(uses.unreconciled[1], { source, standing: "energy_stale", record: "attr-2026-11-15-eeeeee", use: "use-9" });
  assert.throws(() => attributionOf({ days: [{ day: "2026-12-01", record: { id: "a", state: "recorded" } }] }), (e: unknown) => e instanceof AdminError && e.failure === "invalid");
  const paths: string[] = [];
  const reads = vmReads({ read: async (p: string) => { paths.push(p); return p.includes("attribution") ? attributionBody : usesPageBody; } } as never);
  await reads.attribution(source, "host/1", "2026-12-01", "2026-12-31");
  await reads.usesPage(25);
  await reads.usesPage(0, 100);
  assert.deepEqual(paths, ["/vmhistory/sources/synthetic-vcenter%3Alab/hosts/host%2F1/attribution?from=2026-12-01&to=2026-12-31", "/vmhistory/uses?limit=25&after=25", "/vmhistory/uses?limit=100"]);
});

test("each day joins its record with the energy use and offers the one step that fits, explained when it cannot be taken", () => {
  assert.deepEqual(row(0).action, { step: "record", why: null });
  assert.deepEqual(row(1).action, { step: "record", why: "whyBlocked" });
  assert.deepEqual([row(2).use, row(2).action], [{ kind: "waiting" }, { step: "take", why: null }]);
  assert.deepEqual([row(3).use, row(3).action], [{ kind: "taken", use: "use-1" }, { step: "release", use: "use-1", why: null }]);
  assert.deepEqual(row(4).action, { step: "record", again: true, why: null });
  assert.deepEqual([row(5).use, row(5).action], [{ kind: "none" }, null]);
  assert.deepEqual(row(2, { approve: true, record: false }).action, { step: "take", why: "whyRight" });
  assert.deepEqual(row(3, all, null).use, { kind: "unknown" });
  const partial = { ...uses, uses: [], total: 900 };
  assert.deepEqual(row(3, all, partial).use, { kind: "unknown" });
  assert.deepEqual(row(3, all, { ...uses, uses: [] }).use, { kind: "takenElsewhere" });
});

test("the day table names the zone, shows server MJ values, words with codes, and row-specific action names", () => {
  const h = days();
  const t = text(h);
  assert.match(t, /^6 days from 2026-11-29 to 2026-12-04\. Days Day \(UTC\) Record State Host energy \(MJ\) Idle \(MJ\) Unattributed \(MJ\) Energy use Action/);
  assert.match(t, /2026-11-29 Not recorded Ready to record Not recorded Not recorded Not recorded Not recorded Record attribution/);
  assert.match(t, /Not recorded Host energy incomplete or no approved daily usage record host_incomplete Collection still running for this day collection_running/);
  assert.match(t, /Blocked by the reasons in State\./);
  assert.match(t, /attr-2026-12-01-aaaaaa Shares by organisation Shares as recorded in attr-2026-12-01-aaaaaa\. Shares, idle and unattributed together make up the host energy\. .* Recorded, revision 1 86\.4 21\.6 0\.000001 Waiting for an energy use use_pending Take energy use/);
  assert.match(t, /cust-a 43\.199999 cust-b 21\.6/);
  assert.match(t, /use-1 Release use/);
  assert.match(t, /2026-12-03 Billing zone: Asia\/Seoul attr-2026-12-03-cccccc .* Recorded, revision 1; no longer current Needs action: Changed after recording — record the day again\. superseded_pending/);
  assert.match(t, /Recorded, revision 2 0 Not stated Not stated No energy use expected \(energy charge off\) None$/);
  assert.match(h, /aria-label="Record attribution for host-1, 2026-11-30" aria-describedby="[^"]+" type="button" class="button vm-button" data-variant="secondary" aria-disabled="true"/);
  assert.match(h, /aria-label="Take energy use for host-1, 2026-12-01" aria-expanded="false"/);
  assert.match(h, /aria-label="Record again for host-1, 2026-12-03"/);
  assert.match(h, /<colgroup><col class="vm-w10"\/><col class="vm-w16"\/>/);
  assert.doesNotMatch(t, / - | — $/);
  const open = days("en", all, "day:2026-12-01");
  assert.match(open, /<\/table><\/div><div id="vm-bill-command" class="vm-command"><p data-stub="">/);
  const none = text(html(<DayTable l="en" zone="UTC" host="h" source={source} data={attributionOf({ days: [] })} uses={uses} rights={all} opened="" onOpen={noop} button={() => noop} panel={null} />));
  assert.equal(none, "None: the server returned no days for this range.");
});

test("without Record VM billing every action is explained instead of offered", () => {
  const h = days("en", { approve: true, record: false });
  assert.equal((h.match(/aria-disabled="true"/g) ?? []).length, 5);
  assert.equal((text(h).match(/Needs Record VM billing\./g) ?? []).length, 5);
});

test("energy uses list with release only for active uses, and the needs action list words each item", () => {
  const h = html(<UsesTable l="en" data={uses} rights={all} opened="" onOpen={noop} button={() => noop} panel={null} />);
  const t = text(h);
  assert.match(t, /^Showing 1–2 of 2\. Energy uses Use Host Period Host energy \(MJ\) Record State Taken at Action use-1 host-1 .* 86\.4 attr-2026-12-02-bbbbbb In use active .* Taken by: admin-2 Release use/);
  assert.match(t, /use-0 .* 0\.000000000005 attr-old Released released .* None$/);
  assert.match(h, /aria-label="Release use use-1"/);
  assert.match(h, /<colgroup><col class="vm-w12"\/><col class="vm-w12"\/><col class="vm-w18"\/><col class="vm-w10"\/><col class="vm-w14"\/><col class="vm-w10"\/>/);
  const open = text(html(<UsesTable l="en" data={usesOf({ ...usesPageBody, uses: [{ ...usesPageBody.uses[0], use: { ...usesPageBody.uses[0].use, to: "" }, taken: "" }] })} rights={all} opened="" onOpen={noop} button={() => noop} panel={null} />));
  assert.match(open, /UTC – Still in effect 86\.4 .* Not stated Taken by: admin-2/);
  assert.equal(text(html(<UsesTable l="en" data={usesOf({ uses: [], total: 0 })} rights={all} opened="" onOpen={noop} button={() => noop} panel={null} />)), "None: no energy use is held in this workspace.");
  const needs = text(html(<NeedsAction l="en" source={source} uses={uses} />));
  assert.match(needs, /^Needs action: Record attr-2026-12-01-aaaaaa is waiting for an energy use\. .* Needs action: Energy use use-9 no longer matches record attr-2026-11-15-eeeeee\. Release it, then record the day again\.$/);
  assert.equal(text(html(<NeedsAction l="en" source="vcenter:prod" uses={uses} />)), "None: every recorded day of this source has its energy use.");
  assert.match(text(html(<NeedsAction l="en" source="vcenter:prod" uses={{ ...uses, total: 300 }} />)), /^More than 2 items need action across the workspace; this list is incomplete\.$/);
});

test("the notes say plainly that energy charge off expects no use and that takes are refused until pool coverage is connected", () => {
  const t = text(html(<Notes l="en" />));
  assert.match(t, /^Note: If the installation's energy charge is off, recorded days take no energy use and bill no energy; their Energy use column reads 'No energy use expected'\./);
  assert.match(t, /In this release the pool coverage check is not connected, so every take is refused .* You need do nothing now; take the uses once the check is connected\.$/);
});

test("the range form starts empty, names the zone, and checks host, dates and the 31-day bound", () => {
  const h = html(<RangeForm l="en" zone="UTC" host="host-1" first="" last="" onShow={noop} />);
  assert.equal([...h.matchAll(/ value="([^"]*)"/g)].map((m) => m[1]).join("|"), "host-1||");
  assert.match(text(h), /First day YYYY-MM-DD, a day in the billing zone UTC\. Last day .* Show days$/);
  assert.deepEqual(rangeProblems("host-1", "2026-12-01", "2026-12-31", validAsset), {});
  assert.deepEqual(rangeProblems("host-1", "2026-12-01", "2027-01-01", validAsset), { last: "rangeError" });
  assert.deepEqual(rangeProblems("host-1", "2026-12-02", "2026-12-01", validAsset), { last: "rangeError" });
  assert.deepEqual(rangeProblems("", "2026-02-30", "x", validAsset), { host: "hostError", first: "dayError", last: "dayError" });
  assert.equal(recordIdFor("2026-12-01", () => 0), "attr-2026-12-01-000000");
  assert.equal(billCommandOf("take"), "vmhistory.energy_take");
});

test("refusals are specific to attribution and energy uses; stale and stage refusals cannot be resent", () => {
  assert.equal(ac("en", billRefusalKey("take", refused("evidence_stale"))!), "Not taken: the attribution record changed since you loaded it. Reload the day and try again.");
  assert.match(ac("en", billRefusalKey("take", refused("dependency_unavailable"))!), /^Not taken: an overlap check or the energy use journal is unavailable\. In this release the pool coverage check is not connected, so every take is refused until it is\. Nothing changed and nothing is billed for this day\./);
  assert.match(ac("en", billRefusalKey("record", refused("dependency_unavailable"))!), /^Not recorded: the day's collection may still be running/);
  assert.match(ac("en", billRefusalKey("release", refused("invalid_stage"))!), /^Not released: a sealed statement cites this use/);
  assert.match(ac("en", billRefusalKey("record", refused("prerequisite_failed"))!), /energy use limit or a journal budget/);
  for (const step of ["record", "take", "release"] as const) {
    for (const code of ["invalid_stage", "dependency_unavailable", "prerequisite_failed"]) assert.doesNotMatch(ac("en", billRefusalKey(step, refused(code))!), /seal a|Seal|statement period|too many days/);
  }
  assert.ok(billFinal("take", refused("evidence_stale")));
  assert.equal(billFinal("take", refused("dependency_unavailable")), false);
  assert.equal(billRefusalKey("record", refused("new_code")), null);
});

test("outcomes include a recorded day whose energy use is pending as a success", () => {
  const out = (fields: Record<string, string>) => ({ status: "ok", state: fields.state, job_id: "", fields });
  const s = { record: "attr-1", use: "" };
  assert.equal(billDoneText("en", "record", out({ state: "use_pending", record: "attr-1", use_refused: "dependency_unavailable" }), s),
    "Recorded: attr-1; the energy use was not taken (dependency_unavailable). Take it from this row when the check is available.");
  assert.equal(billDoneText("en", "record", out({ state: "recorded", record: "attr-1", use_expected: "true", use: "use-3" }), s), "Recorded: attr-1; energy use taken.");
  assert.equal(billDoneText("en", "record", out({ state: "recorded", record: "attr-1", use_expected: "false" }), s), "Recorded: attr-1; no energy use expected (energy charge off).");
  assert.equal(billDoneText("en", "take", out({ state: "taken", use: "use-3" }), s), "Taken: use-3.");
  assert.equal(billDoneText("en", "release", out({ state: "released", use: "use-3" }), { record: "", use: "use-3" }), "Released: use-3.");
});

test("every locale renders the attribution pieces, Arabic right to left", () => {
  for (const l of ["ko", "ar"] as Locale[]) {
    const h = html(<Shell l={l}>{days(l) as never}</Shell>);
    assert.match(h, l === "ar" ? /dir="rtl"/ : /dir="ltr"/);
    assert.match(h, /data-copy="draft"/);
    assert.doesNotMatch(text(days(l)), /Record attribution|Take energy use|Waiting for an energy use/);
  }
});
