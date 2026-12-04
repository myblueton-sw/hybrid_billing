import { test } from "node:test";
import assert from "node:assert/strict";
import type { ReactElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { capacityOf, profileOf, vmReads } from "./api";
import { CapacityPanel, ProfilePanel } from "./Capacity";
import { basisPoints, bytesText, mib } from "./capacity-model";
import { itemsOf, shownTab, tabs, tabsFor } from "./model";
import { RightsLine, TabBar } from "./parts";

const html = (e: ReactElement) => renderToStaticMarkup(e);
const text = (h: string) => h.replace(/<[^>]+>/g, " ").replace(/\s+/g, " ").trim();

const settings = {
  name: "vmhistory-profile-v1",
  labels: [
    { asset: "host", name: "power.energy.summation", quantity: "energy", kind: "interval", unit: "J", role: "primary", interval: 300, collected: true },
    { asset: "vm", name: "mem.consumed.average", quantity: "memory_used", kind: "level", unit: "KiB", source_unit: "KB", role: "primary", interval: 300 },
  ],
  streams: ["inventory", "events", "samples"],
  retention: [{ interval: 20, seconds: 3600 }, { interval: 300, seconds: 86400 }],
  boundary_rule: "none", bases: ["event", "bracketed", "operator"], still_seconds: 3600, redundant_tolerance_bp: 200, energy_charge: "off", cpu_basis: "allocated", memory_basis: "allocated",
  granule: 300, capacity_unit: "logical_cpu", quantum: "0.000001", rounding: "floor", seal_after_hours: 48, provisional: true,
};

export const profileBody = {
  active: { version: 1, profile: settings, state: "active", installed: true, proposer: "", approver: "", proposed: "", decided: "" },
  active_digest: "a".repeat(64),
  pending: { version: 2, profile: { ...settings, energy_charge: "on" }, state: "proposed", proposer: "ops-1", approver: "", proposed: "2026-12-03T10:00:00Z", decided: "" },
  pending_digest: "b".repeat(64),
  zones: [{ number: 1, change: { zone: "Asia/Seoul", from: "2026-12-10T00:00:00Z" }, state: "active", proposer: "ops-1", approver: "ops-2", closing: "", proposed: "2026-12-01T09:00:00Z", decided: "2026-12-01T10:00:00Z", digest: "c".repeat(64) }],
  server_revision: "41",
};

export const capacityBody = {
  capacity: {
    journal_bound_bytes: 512 * 1048576, workspace_budget_bytes: 64 * 1048576, workspace_cap: 4, workspaces: 1, journal_bytes: 1572864 + 5243, journal_measured: true, held_readings: 120,
    held_reading_bytes: 48000, held_proposals: 2, source_year_journal_bytes: 3000000000, statement_source_year_bytes: 300000000, claim_memory_source_year_bytes: 32850000,
    quantity_statement_vm_days: 15500, energy_statement_host_days: 1550, exhaustion_days: 7,
    intake_share: { percent: 25, bound_bytes: 256 * 1048576, share_bytes: 64 * 1048576, year_need_bytes: 9000000 },
    connector_share: { percent: 10, bound_bytes: 128 * 1048576, share_bytes: 13421772, year_need_bytes: 4000000 },
    energy_use: { journal_bound_bytes: 16 * 1048576, journal_measured: true, uses_per_workspace: 20000, active_uses: 3, source_year_journal_bytes: 11862500 },
    alert: "vm history capacity_exhausted: raise vm_workspace_journal_mib in the installation settings and restart",
  },
  server_revision: "41",
};

test("profile and capacity reads parse the server shapes and ask the installation paths", async () => {
  const p = profileOf(profileBody);
  assert.equal(p.active.version, 1);
  assert.equal(p.active.installed, true);
  assert.equal(p.active.settings.toleranceBP, 200);
  assert.equal(p.active.settings.labels[1].sourceUnit, "KB");
  assert.equal(p.pending?.version, 2);
  assert.deepEqual(p.zones[0], { number: 1, zone: "Asia/Seoul", from: "2026-12-10T00:00:00Z", state: "active", proposer: "ops-1", approver: "ops-2", proposed: "2026-12-01T09:00:00Z", decided: "2026-12-01T10:00:00Z" });
  assert.equal(profileOf({ ...profileBody, pending: undefined, zones: [] }).pending, null);
  const c = capacityOf(capacityBody);
  assert.equal(c.journalBytes, 1578107);
  assert.equal(c.energyUse.journalBytes, 0);
  assert.equal(c.energyUse.releasedUses, 0);
  assert.equal(c.connector.shareBytes, 13421772);
  assert.throws(() => capacityOf({ capacity: { journal_bytes: -1 } }));
  const asked: string[] = [];
  const reads = vmReads({ read: async (path: string) => { asked.push(path); return path.endsWith("profile") ? profileBody : capacityBody; } } as never);
  await reads.profile();
  await reads.capacity();
  assert.deepEqual(asked, ["/vmhistory/profile", "/vmhistory/capacity"]);
});

test("MiB comes from exact bytes without floating point, and basis points shift two places", () => {
  assert.equal(mib(512 * 1048576), "512");
  assert.equal(mib(1572864), "1.50");
  assert.equal(mib(1577107), "1.50");
  assert.equal(mib(13421772), "12.80");
  assert.equal(mib(3000000000), "2,861.02");
  assert.equal(mib(1000), "< 0.01");
  assert.equal(mib(9007199254740991), "8,589,934,592.00");
  assert.equal(bytesText(3000000000), "3,000,000,000");
  assert.equal(basisPoints(200), "2.00");
  assert.equal(basisPoints(5), "0.05");
  assert.equal(basisPoints(10000), "100.00");
  assert.equal(basisPoints(0), "0.00");
});

test("Profile and capacity is a tab only in the installation workspace; elsewhere the tab is not drawn and the rights line says why", () => {
  const installation = { approve: true, record: true }, elsewhere = { approve: false, record: true };
  assert.deepEqual(tabsFor(installation), tabs);
  assert.deepEqual(tabsFor(elsewhere), ["collection", "assets", "intervals", "attribution", "statements"]);
  assert.equal(shownTab("capacity", installation), "capacity");
  assert.equal(shownTab("capacity", elsewhere), "collection");
  assert.equal(shownTab("statements", elsewhere), "statements");
  assert.doesNotMatch(html(<TabBar l="en" shown={tabsFor(elsewhere)} current="collection" />), /data-tab="capacity"/);
  assert.doesNotMatch(text(html(<RightsLine l="en" rights={installation} />)), /Profile and capacity/);
  assert.match(text(html(<RightsLine l="en" rights={elsewhere} />)), /Profile and capacity is shown only to administrators of the installation workspace who can approve VM history changes\.$/);
});

test("screen item ids name the shared parts and the open tab", () => {
  assert.deepEqual(itemsOf("collection"), ["B02:vm:source", "B02:vm:rights", "B02:vm:summary", "B02:vm:views", "B02:vm:collection"]);
  assert.deepEqual(itemsOf("capacity").slice(4), ["B02:vm:capacity", "B02:vm:profile", "B02:vm:journal-capacity"]);
});

test("the profile shows settings as words with codes, the pending change and the zone history", () => {
  const h = html(<ProfilePanel l="en" profile={profileOf(profileBody)} />);
  const t = text(h);
  assert.match(h, /data-item="B02:vm:profile"/);
  assert.match(t, /Version 1 vmhistory-profile-v1 State In effect active Origin Installed with the service/);
  assert.doesNotMatch(t, /Proposed .*Not yet/);
  assert.match(t, /A profile change is waiting for approval: version 2, proposed by ops-1\./);
  assert.match(t, /Streams collected Inventory inventory Events events Samples samples/);
  assert.match(t, /20-second readings: 3,600 seconds 300-second readings: 86,400 seconds/);
  assert.match(t, /Period edge inside a reading Not split — the result is incomplete none/);
  assert.match(t, /Redundant meter tolerance 2\.00% \(200 basis points\)/);
  assert.match(t, /Energy charge Off — no energy is billed off/);
  assert.match(t, /Quantity step and rounding 0\.000001 · Round down floor/);
  assert.match(t, /Daily usage records proposed after 48 hours after the day ends/);
  assert.match(t, /Status of these settings Provisional defaults — not yet confirmed by the owner/);
  assert.match(t, /Counter labels \(2\)/);
  assert.match(t, /KiB Source reports KB/);
  assert.match(t, /300 Collected VM .* 300 Not collected/);
  assert.match(h, /<col class="vm-w10"\/>/);
  assert.match(t, /Billing zone changes Billing zone From State Proposed by Approved by Asia\/Seoul .* In effect active ops-1 , .* ops-2 , /);
  assert.doesNotMatch(t, / — (?![A-Za-z])/);
  const none = text(html(<ProfilePanel l="en" profile={profileOf({ ...profileBody, pending: undefined, zones: [], active: { ...profileBody.active, installed: false, proposer: "ops-1", approver: "", decided: "" } })} />));
  assert.match(none, /Origin Approved change Proposed ops-1 , Not stated Approved Not yet/);
  assert.match(none, /No billing zone change is recorded for this workspace\. The installation\S+ billing zone applies\./);
  assert.doesNotMatch(none, /waiting for approval/);
});

test("capacity tables put units in the headers, MiB over exact bytes, and say Not measured, Not set or Not applicable instead of zero", () => {
  const h = html(<CapacityPanel l="en" capacity={capacityOf(capacityBody)} />);
  const t = text(h);
  assert.match(h, /data-item="B02:vm:journal-capacity"/);
  assert.match(t, /Journal storage Item Used \(MiB\) Limit \(MiB\) Share \(%\)/);
  assert.match(t, /VM history journal 1\.51 1,578,107 bytes 512 536,870,912 bytes Not applicable/);
  assert.match(t, /Journal budget per workspace Not reported 64 67,108,864 bytes/);
  assert.match(t, /Energy use journal 0 0 bytes 16 16,777,216 bytes/);
  assert.match(t, /VM history share of the intake journal Not applicable 256 268,435,456 bytes 25 64 MiB of the journal/);
  assert.match(t, /VM history share of the connector journal Not applicable 128 134,217,728 bytes 10 12\.80 MiB of the journal/);
  assert.match(t, /Counts and limits Item Used Limit Workspaces with VM history 1 4/);
  assert.match(t, /Readings held in memory 120 0\.05 MiB of memory \(48,000 bytes\)/);
  assert.match(t, /Energy uses in effect 3 20,000 Per workspace Released energy uses None Not applicable/);
  assert.match(t, /VM-days in one capacity statement Not applicable 15,500/);
  assert.match(t, /Days until the workspace budget is full 7 days at the reference load/);
  assert.match(t, /Intake journal, all configured sources 8\.58 MiB 9,000,000 bytes/);
  assert.match(t, /If a journal budget is full .* The server\S+ instruction: vm history capacity_exhausted: raise vm_workspace_journal_mib in the installation settings and restart/);
  assert.match(h, /<td data-label="Used \(MiB\)" class="cell-num">/);
  const bare = text(html(<CapacityPanel l="en" capacity={capacityOf({ capacity: {} })} />));
  assert.match(bare, /VM history journal Not measured Not set Not applicable/);
  assert.match(bare, /Workspaces with VM history None Not set/);
  assert.match(bare, /Days until the workspace budget is full Not estimated/);
  assert.doesNotMatch(bare, /If a journal budget is full/);
  assert.doesNotMatch(bare, /\b0 MiB|NaN|0 bytes/);
  assert.match(h, /<p class="vm-server-text"><bdi dir="ltr" lang="en">vm history capacity_exhausted/);
});

test("Korean and Arabic capacity copy is drafted for every label", () => {
  for (const l of ["ko", "ar"] as const) {
    const t = text(html(<><ProfilePanel l={l} profile={profileOf(profileBody)} /><CapacityPanel l={l} capacity={capacityOf(capacityBody)} /></>));
    assert.doesNotMatch(t, /Journal storage|Counting profile|Not applicable|Settings in effect|Limit/);
    assert.match(t, /1,578,107/);
  }
});
