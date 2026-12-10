import { test } from "node:test";
import assert from "node:assert/strict";
import type { ReactElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { AdminError } from "../../../../service/admin";
import type { Locale } from "../../../../shared/types";
import { draftOf, sealedPageOf, vmReads, type Drafted } from "./api";
import { energyDraftBody, quantityDraftBody, sealedEnergyBody, sealedQuantityBody } from "./fixtures";
import { sc } from "./statement-copy";
import { idTaken, periodOf, prepareProblems, readinessOf, sealCommandOf, sealedText, sealFinal, sealFixed, sealRefusalKey, statementIdFor, zoneMidnight } from "./statement-model";
import { DraftPanel, PrepareForm, SealedList } from "./Statements";
import { Shell } from "./parts";

const noop = () => undefined;
const html = (e: ReactElement) => renderToStaticMarkup(e);
const text = (h: string) => h.replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/\s+/g, " ").trim();
const energy = draftOf("energy")(energyDraftBody);
const quantity = draftOf("quantity")(quantityDraftBody);
const refused = (code: string) => new AdminError("refused", [], 0, "", code, "req-1");
const panel = (d: Drafted, ready = readinessOf(d, true), l: Locale = "en") =>
  html(<DraftPanel l={l} zone="UTC" d={d} org="cust-a" readiness={ready} attributionHref="#/meters?view=attribution" opened={false} onSeal={noop} button={noop} panel={null} />);
const clean = { ...energy, excluded: energy.excluded.filter((e) => !e.reasons.includes("use_pending")) };

test("draft and sealed reads keep the server's strings, lines and digests; a draft without a digest is refused", async () => {
  assert.deepEqual(energy.totals, ["73201234567"]);
  assert.deepEqual(energy.lines, [{ id: "", sku: "vm.energy_kwh", quantity: "0.02", unit: "kWh", remainder: "1234567" }]);
  assert.deepEqual(quantity.totals, ["172800", "371085174374400", "927712935936000"]);
  assert.equal(quantity.lines[2].quantity, "239.999999");
  assert.throws(() => draftOf("energy")({ ...energyDraftBody, digest: "" }), (e: unknown) => e instanceof AdminError && e.failure === "invalid");
  const sealed = sealedPageOf("energy")(sealedEnergyBody);
  assert.deepEqual(sealed.statements.map((s) => [s.id, s.withheld, s.digest, s.lines[0].quantity]), [["stmt-2026-11-01-aaaaaa", 0, sealedEnergyBody.statements[0].digest, "1.5"], ["stmt-2026-11-02-bbbbbb", 3, "", "0"]]);
  assert.equal(sealedPageOf("quantity")(sealedQuantityBody).statements[0].superseded, 1);
  const paths: string[] = [];
  const reads = vmReads({ read: async (p: string) => { paths.push(p); return p.includes("draft") ? energyDraftBody : sealedEnergyBody; } } as never);
  await reads.draft("vcenter:prod", "quantity", "cust a", "2026-12-01T00:00:00Z", "2026-12-03T00:00:00Z");
  await reads.sealed("vcenter:prod", "energy", "", 25);
  assert.deepEqual(paths, [
    "/vmhistory/sources/vcenter%3Aprod/quantity-statements/draft?organization=cust%20a&from=2026-12-01T00%3A00%3A00Z&to=2026-12-03T00%3A00%3A00Z",
    "/vmhistory/sources/vcenter%3Aprod/statements?limit=25&after=25",
  ]);
});

test("whole billing-zone days become the period the server expects", () => {
  assert.deepEqual(periodOf("2026-12-01", "2026-12-02", "UTC"), { from: "2026-12-01T00:00:00Z", to: "2026-12-03T00:00:00Z" });
  assert.deepEqual(periodOf("2026-12-01", "2026-12-01", "Asia/Seoul"), { from: "2026-11-30T15:00:00Z", to: "2026-12-01T15:00:00Z" });
  assert.equal(zoneMidnight("2026-03-08", "America/New_York"), "2026-03-08T05:00:00Z");
  assert.equal(zoneMidnight("2026-03-09", "America/New_York"), "2026-03-09T04:00:00Z");
  assert.deepEqual(prepareProblems("", "2026-02-30", "2026-12-01"), { organization: "orgError", first: "dayError" });
  assert.deepEqual(prepareProblems("cust-a", "2026-12-02", "2026-12-01"), { last: "orderError" });
  assert.deepEqual(prepareProblems("cust-a", "2026-12-01", "2026-12-01"), {});
  assert.equal(statementIdFor("quantity", "2026-12-01", () => 0.5), "qst-2026-12-01-888888");
  assert.equal(sealCommandOf("energy"), "vmhistory.statement_seal");
  assert.equal(sealCommandOf("quantity"), "vmhistory.quantity_seal");
});

test("the draft shows server amounts only: totals and lines are never summed on the client", () => {
  const t = text(panel(clean));
  assert.match(t, /^Draft — not sealed Kind Energy \(kWh\) Organisation cust-a Period .* Billing zone UTC Energy \(MJ\) 0\.073201234567 Cited 2 Excluded 1 Draft fingerprint: 5eal00001111… · Sealing applies only to this exact draft\./);
  assert.doesNotMatch(t, /0\.000000000003/);
  assert.match(t, /Energy \(kWh\) vm\.energy_kwh 0\.02 kWh 0\.000001234567 MJ Less than one 0\.000001 kWh step; kept on the statement, never carried\./);
  const q = text(panel(quantity));
  assert.match(q, /vCPU-seconds 172800 Memory byte-seconds 371085174374400 Disk byte-seconds 927712935936000/);
  assert.match(q, /Disk GiB-hours vm\.disk_gib_hour What allocated disk means is not decided yet; no consumer uses this line\. 239\.999999 GiB-hour 3865470\.566399 byte-seconds Less than one 0\.000001 GiB-hour step/);
  assert.match(q, /vCPU hours vm\.vcpu_hour 48 vCPU-hour 0 vCPU-seconds/);
  assert.match(panel(quantity), new RegExp(`data-fingerprint="${quantityDraftBody.digest}"`));
});

test("a temporary exclusion blocks sealing: Seal is aria-disabled with its reason and links to attribution for use_pending", () => {
  const h = panel(energy);
  const t = text(h);
  assert.match(t, /host-2 2026-12-01 Blocked: Blocks sealing Waiting for an energy use use_pending/);
  assert.match(t, /host-2 2026-12-02 Energy charge off — not billed energy_charge_off/);
  assert.match(h, /<details class="vm-evidence" data-exclusions="2" open="">/);
  assert.match(t, /Blocked: Not ready: some cited days wait for an energy use\. .* Open Host energy attribution Seal statement$/);
  assert.match(h, /<a href="#\/meters\?view=attribution">/);
  assert.match(h, /data-seal="" aria-describedby="[^"]+" type="button" class="button vm-button" data-variant="primary" aria-disabled="true"/);
  const ready = panel(clean);
  assert.match(ready, /data-ready="yes"/);
  assert.match(ready, /data-seal="" aria-expanded="false" type="button" class="button vm-button" data-variant="primary">Seal statement/);
  assert.match(text(panel(clean, readinessOf(clean, false))), /Sealing needs Record VM billing\. Seal statement$/);
  assert.deepEqual(readinessOf(energy, false), { ready: false, why: "needsRight", usePending: false });
  assert.match(text(panel(energy)), /some cited days wait for an energy use\. Uses are taken on Host energy attribution; in this release every take is refused, so these days cannot be sealed yet\./);
  assert.match(text(panel({ ...clean, citations: [], excluded: [] })), /Cited None Excluded None/);
  assert.deepEqual(readinessOf(quantity, true), { ready: true, why: null, usePending: false });
  assert.equal(readinessOf({ ...quantity, excluded: [{ ...quantity.excluded[0], reasons: ["quantity_unavailable"] }] }, true).why, "blockedQuantity");
});

test("seal sends exactly the displayed digest with the prepared organisation and period", () => {
  const p = { organization: "cust-a", ...periodOf("2026-12-01", "2026-12-02", "UTC") };
  assert.deepEqual(sealFixed(p, clean), { organization: "cust-a", from: "2026-12-01T00:00:00Z", to: "2026-12-03T00:00:00Z", digest: energyDraftBody.digest });
  assert.match(panel(clean), new RegExp(`data-fingerprint="${energyDraftBody.digest}"`));
});

test("seal refusals use sealing words; a taken statement ID is a field error and a stale draft offers preparing again", () => {
  assert.equal(sc("en", sealRefusalKey(refused("evidence_stale"))!), "Not sealed: the draft changed after you prepared it. Prepare the draft again, check it, then seal.");
  assert.match(sc("en", sealRefusalKey(refused("invalid_stage"))!), /^Not sealed: a cited day is already sealed for this organisation/);
  assert.match(sc("en", sealRefusalKey(refused("prerequisite_failed"))!), /^Not sealed: a limit was reached — too many days, hosts or VMs for one statement, or the journal budget is full\. Prepare a draft for a shorter period\./);
  assert.deepEqual(idTaken("en", refused("revision_conflict")), ["statement", "This statement ID is already used in this workspace. Choose another."]);
  assert.equal(idTaken("en", refused("invalid_stage")), null);
  assert.match(sc("en", "stage"), /instead of allocated capacity\. Prepare the draft again to see what changed\.$/);
  assert.match(sc("en", "draftStage", { zone: "Asia/Seoul" }), /^Not prepared: .* midnight in the current billing zone, Asia\/Seoul; .* Choose days on which Asia\/Seoul was already the billing zone\.$/);
  for (const l of ["ko", "ar"] as Locale[]) assert.equal((sc(l, "draftStage", { zone: "Z9" }).match(/Z9/g) ?? []).length, 2);
  assert.ok(sealFinal(refused("evidence_stale")));
  assert.equal(sealFinal(refused("dependency_unavailable")), false);
  const out = { status: "ok", state: "sealed", job_id: "", fields: { state: "sealed", statement: "stmt-1", organization: "cust-a" } };
  assert.equal(sealedText("en", out, "stmt-1", "cust-a", "2026-12-01 – 2026-12-02"), "Sealed: stmt-1 for cust-a, 2026-12-01 – 2026-12-02.");
});

test("sealed lists show server lines, the withheld and superseded notes, and None when empty", () => {
  const t = text(html(<SealedList l="en" data={sealedPageOf("energy")(sealedEnergyBody)} />));
  assert.match(t, /^Showing 1–2 of 2\./);
  assert.match(t, /stmt-2026-11-01-aaaaaa Draft fingerprint: 5eal00001111… cust-a .* 1\.5 kWh Energy \(kWh\) vm\.energy_kwh/);
  assert.match(t, /stmt-2026-11-02-bbbbbb cust-a .* 0 kWh Energy \(kWh\) vm\.energy_kwh 3 exclusions are not shown because they concern hosts outside this organisation's records\. The fingerprint is not shown because it covers them\./);
  assert.match(text(html(<SealedList l="en" data={sealedPageOf("quantity")(sealedQuantityBody)} />)), /Note: 1 cited daily usage records were replaced after sealing\. The statement keeps its amounts/);
  assert.equal(text(html(<SealedList l="en" data={sealedPageOf("energy")({ statements: [], total: 0 })} />)), "None sealed for this choice.");
});

test("the prepare form starts empty with energy chosen, names the zone, and falls back to an ID field without the organisation list", () => {
  const h = html(<PrepareForm l="en" zone="UTC" orgs={[{ id: "cust-a", name: "Customer A" }]} onPrepare={noop} />);
  assert.match(h, /checked="" value="energy"/);
  assert.match(text(h), /^Kind Energy \(kWh\) Capacity \(vCPU, memory and disk hours\) Organisation The organisation the statement is for\. Choose an organisation Customer A \(cust-a\) First day YYYY-MM-DD\. Whole days in the billing zone UTC\./);
  assert.equal([...h.matchAll(/<input id="[^"]+"[^>]* dir="ltr"[^>]* value="([^"]*)"/g)].map((m) => m[1]).join("|"), "|");
  assert.match(text(html(<PrepareForm l="en" zone="UTC" orgs={null} onPrepare={noop} />)), /The organisation ID\. The organisation list could not be read, so type the ID\./);
});

test("every locale renders the statement pieces, Arabic right to left", () => {
  for (const l of ["ko", "ar"] as Locale[]) {
    const h = html(<Shell l={l}>{panel(energy, readinessOf(energy, true), l) as never}</Shell>);
    assert.match(h, l === "ar" ? /dir="rtl"/ : /dir="ltr"/);
    assert.match(h, /data-copy="draft"/);
    assert.doesNotMatch(text(panel(energy, readinessOf(energy, true), l)), /Draft — not sealed|Seal statement|Blocks sealing/);
  }
});
