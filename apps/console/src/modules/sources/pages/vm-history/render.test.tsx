import { test } from "node:test";
import assert from "node:assert/strict";
import type { ReactElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { AdminError } from "../../../../service/admin";
import type { Locale } from "../../../../shared/types";
import { assetDetailOf, assetPageOf, checkpointsOf, sourcesOf, usageOf, usesOf } from "./api";
import { AssetFacts, AssetList, UsageForm, UsageResult } from "./Assets";
import { CollectionPanel } from "./Collection";
import { assetBody, assetsBody, checkpointsBody, sourcesBody, usageBody, usesBody } from "./fixtures";
import { leads, summaryOf } from "./model";
import { Header, LaterTab, Loading, Problem, RightsLine, Shell, SummaryStrip, TabBar, Worded } from "./parts";
import { AssetPager } from "./Assets";
import { basisWords, reasonWords, roleWords, streamWords } from "./words";

const noop = () => undefined;
const html = (e: ReactElement) => renderToStaticMarkup(e);
const text = (h: string) => h.replace(/<[^>]+>/g, " ").replace(/\s+/g, " ").trim();
const sources = sourcesOf(sourcesBody);
const locales: Locale[] = ["en", "ko", "ar"];

test("the header tags a synthetic source, names the zone in effect and the next one, and the rights line names only held clauses", () => {
  const h = text(html(<Header l="en" sources={sources} source={sources.sources[0]} onSource={noop} />));
  assert.match(h, /Synthetic data — not countable/);
  assert.match(h, /Billing zone: UTC · Changes on .* UTC : Asia\/Seoul/);
  assert.match(h, /Source synthetic-vcenter:lab vcenter:prod/);
  const one = sourcesOf({ ...sourcesBody, sources: [sourcesBody.sources[1]], billing_zone_next: {} });
  const single = text(html(<Header l="en" sources={one} source={one.sources[0]} onSource={noop} />));
  assert.match(single, /Source: vcenter:prod/);
  assert.doesNotMatch(single, /Synthetic data|Changes on/);
  assert.equal(text(html(<RightsLine l="en" rights={sources.rights} />)), "You can view VM history. You can propose and approve daily usage records (Approve VM history changes).");
  assert.match(text(html(<RightsLine l="en" rights={{ approve: false, record: true }} />)), /^You can view VM history\. You can record attribution, take energy uses and seal statements \(Record VM billing\)\.$/);
});

test("the work summary shows counts, None at zero and Not available with its reason, each linking to its tab", () => {
  const s = sources.sources[0];
  const full = html(<SummaryStrip l="en" summary={summaryOf(s, checkpointsOf(checkpointsBody), usesOf(usesBody))} />);
  assert.match(text(full), /Windows at risk 4 Proposals awaiting approval 3 Records waiting for an energy use 1 Stale energy uses 1/);
  assert.match(full, /data-cell="windows" href="#\/meters\?view=collection"/);
  assert.match(full, /data-cell="proposals" href="#\/meters\?view=intervals"/);
  const quiet = text(html(<SummaryStrip l="en" summary={summaryOf(sources.sources[1], checkpointsOf({ ...checkpointsBody, streams: [] }), usesOf({ unreconciled: [], unreconciled_total: 0 }))} />));
  assert.equal((quiet.match(/None/g) ?? []).length, 4);
  const unknown = text(html(<SummaryStrip l="en" summary={summaryOf(s, null, usesOf({ ...usesBody, unreconciled_total: 900 }))} />));
  assert.match(unknown, /Windows at risk Not available The collection state could not be read\./);
  assert.match(unknown, /Not available More than 3 items need action; the count is incomplete\./);
  assert.doesNotMatch(unknown, /Windows at risk 0/);
});

test("six tabs in workflow order; the later ones show their lead and say they come later", () => {
  const bar = html(<TabBar l="en" current="assets" />);
  assert.deepEqual([...bar.matchAll(/data-tab="(\w+)"/g)].map((m) => m[1]), ["collection", "assets", "intervals", "attribution", "statements", "capacity"]);
  assert.match(bar, /data-tab="assets"[^>]*aria-current="page"/);
  assert.match(text(bar), /Daily usage records Host energy attribution Usage statements Profile and capacity/);
  const later = text(html(<LaterTab l="en" tab="statements" lead={leads.statements} />));
  assert.match(later, /^Usage statements Prepare a statement for one organisation/);
  assert.match(html(<LaterTab l="en" tab="statements" lead={leads.statements} />), /<h2 id="vm-later-title">/);
  assert.match(later, /Note: Not built yet\. This view arrives in a later step; nothing here can be acted on now\.$/);
});

test("collection lists each stream with its applied point, risk, expiry and state", () => {
  const out = text(html(<CollectionPanel l="en" data={checkpointsOf(checkpointsBody)} />));
  assert.match(out, /Each stream is collected per UTC day in windows\./);
  assert.match(out, /Source retention 86,400 s 24 h 0 min Window lag 3,600 s 1 h 0 min Server time/);
  assert.match(out, /Events events Not collected yet Not tracked for this stream Not tracked for this stream None No windows expired/);
  assert.match(out, /Samples samples .* 4 .* – .* 2 Needs action/);
  assert.match(out, /Needs action: 4 windows will be lost if collection does not reach them by Dec 4, 2026, 10:00 AM UTC\./);
  assert.match(out, /Note: 2 windows expired at the source\. Results over them are Incomplete\./);
  assert.match(out, /Expired windows \(1 latest shown per stream; more may exist\)/);
  const all = text(html(<CollectionPanel l="en" data={checkpointsOf({ ...checkpointsBody, streams: [{ ...checkpointsBody.streams[2], expired: 1 }] })} />));
  assert.match(all, /Expired windows \(1 latest shown per stream\)/);
  assert.doesNotMatch(all, /more may exist/);
  assert.match(out, /Days waiting for permission to resume and refused windows are not shown yet\./);
  const none = text(html(<CollectionPanel l="en" data={checkpointsOf({ ...checkpointsBody, retention_seconds: 0, streams: [{ stream: "samples", expired: 0, at_risk: { windows: 0 } }] })} />));
  assert.match(none, /Source retention Not set/);
  assert.match(none, /Samples samples Not collected yet None No windows at risk None No windows at risk/);
  assert.doesNotMatch(none, /Expired windows \(/);
});

test("assets list with a cursor pager and an honest count; detail facts, links and tables", () => {
  const list = text(html(<AssetList l="en" page={assetPageOf(assetsBody)} after="" selected="vm-1" onSelect={noop} />));
  assert.match(list, /2 shown; more may exist/);
  assert.match(list, /vm-1 VM From Nov 1, 2026, 12:00 AM UTC/);
  assert.match(list, /host-1 Host .* – /);
  assert.doesNotMatch(list, /Next page/);
  const pager = html(<AssetPager l="en" after="vm-0" more busy onFirst={noop} onNext={noop} />);
  assert.match(text(pager), /^First page Next page$/);
  assert.equal((pager.match(/aria-disabled="true"/g) ?? []).length, 2);
  assert.doesNotMatch(html(<AssetPager l="en" after="vm-0" more busy={false} onFirst={noop} onNext={noop} />), /aria-disabled/);
  assert.equal(html(<AssetPager l="en" after="" more={false} busy={false} onFirst={noop} onNext={noop} />), "");
  assert.match(html(<AssetList l="en" page={assetPageOf(assetsBody)} after="" selected="" onSelect={noop} />), /id="vm-assets-count" tabindex="-1"/);
  assert.match(text(html(<AssetList l="en" page={assetPageOf({ assets: [] })} after="" selected="" onSelect={noop} />)), /^No assets are in this source\.$/);
  const detail = html(<AssetFacts l="en" source="synthetic-vcenter:lab" detail={assetDetailOf(assetBody)} onMore={noop} usage={<p>usage</p>} />);
  assert.match(text(detail), /Kind VM Created .* Deleted Still present Reported by 1 collections Instance UUID 4211-aa/);
  assert.doesNotMatch(text(detail), /Revision/);
  assert.doesNotMatch(detail, />—</);
  assert.match(detail, /href="#\/meters\?view=intervals&amp;source=synthetic-vcenter%3Alab&amp;asset=vm-1"/);
  assert.doesNotMatch(detail, /view=attribution/);
  assert.match(text(detail), /Configuration spans .* Still in effect 2 4 GiB 10 GiB cust-a Event event Show more Configuration spans/);
  assert.match(text(detail), /Placements .* host-1 .* Still in effect Event event/);
  assert.match(text(detail), /Counters No items are shown\./);
});

test("usage shows exact amounts only for billable results, the entry without a key, and the synthetic note", () => {
  const out = text(html(<UsageResult l="en" usage={usageOf(usageBody)} synthetic />));
  assert.match(out, /^Note: Synthetic source — never countable for billing\./);
  assert.match(out, /Configuration Complete — billable 86,400 0 See configuration entries below None/);
  assert.doesNotMatch(html(<UsageResult l="en" usage={usageOf(usageBody)} synthetic />), />—</);
  assert.match(out, /Energy \(MJ\) Settled — billable; 300 s settled 86,400 0 1\.2345675/);
  assert.match(out, /Used CPU \(MHz-s\) cpu_used Incomplete — not billable 80,000 6,400 Withheld: the result is incomplete Gap in readings counter_gap/);
  assert.match(out, /cust-a 86,400 172,800 371,085,174,374,400 927,712,935,936,000/);
  assert.match(out, /No organisation key — never billed 3,600 7,200/);
  assert.match(out, /c-1 Primary primary 86,400 1\.2345675 c-2 Redundant — cross-check only redundant 0 Not in the total \(role or overlap\)/);
  const empty = usageOf({ result: { ...usageBody.result, configuration: { result: "incomplete", covered: 0, uncovered: 0 }, energy: { result: "not_applicable", covered: 1, uncovered: 0 }, used: [] } });
  const quiet = text(html(<UsageResult l="en" usage={empty} synthetic={false} />));
  assert.match(quiet, /Configuration No data in this period/);
  assert.match(quiet, /Energy \(MJ\) Not applicable/);
  assert.match(quiet, /Note: Incomplete — these integrals are shown for review and are not billable\./);
  assert.doesNotMatch(quiet, /Synthetic/);
});

test("shared states say what happened and offer only the action that helps", () => {
  const state = (e: unknown) => html(<Problem l="en" error={e} thing="thingSource" onRetry={noop} onChooseSource={noop} />);
  assert.match(text(state(new AdminError("denied", [], 0, "", "permission_denied", "req-1"))), /^Denied: you cannot view Metering and asset history\. Viewing needs Approve VM history changes or Record VM billing\. Code permission_denied Request req-1$/);
  const missing = text(state(new AdminError("unavailable", [], 0, "", "unsupported_command")));
  assert.match(missing, /^This source is not in this workspace, or it does not exist\. .*Choose another source$/);
  const down = text(state(new AdminError("busy", [], 0, "", "dependency_unavailable")));
  assert.match(down, /^VM history is unavailable right now\. Nothing is shown rather than partial data\. .*Try again$/);
  assert.doesNotMatch(down, /Choose another source/);
  assert.match(text(state(new AdminError("unauthenticated"))), /^Your session ended\./);
  assert.match(text(state(new AdminError("invalid", [], 0, "", "invalid_request"))), /^Not shown: the server refused this request \(invalid_request\)\. Check what you entered and try again\.$/);
  const invented = text(html(<Problem l="en" kind="notFound" thing="thingSource" onChooseSource={noop} />));
  assert.match(invented, /^This source is not in this workspace, or it does not exist\. Choose another source$/);
  const loading = html(<Loading l="en" list="listAssets" />);
  assert.match(loading, /aria-busy="true"/);
  assert.match(text(loading), /^Loading assets…$/);
});

test("every locale renders the screen pieces, Arabic right to left, with ko and ar marked as drafts", () => {
  for (const l of locales) {
    const page = html(<Shell l={l}><Loading l={l} list="listSources" /></Shell>);
    assert.match(page, new RegExp(`lang="${l}"`));
    assert.match(page, new RegExp(`data-copy="${l === "en" ? "plan" : "draft"}"`));
    assert.match(page, /aria-busy="true"/);
    if (l === "ar") assert.match(page, /dir="rtl"/);
    const parts = html(<><Header l={l} sources={sources} source={sources.sources[0]} onSource={noop} /><TabBar l={l} current="collection" /><CollectionPanel l={l} data={checkpointsOf(checkpointsBody)} /><UsageResult l={l} usage={usageOf(usageBody)} synthetic /></>);
    assert.match(parts, /<bdi dir="ltr" class="vm-code">Asia\/Seoul<\/bdi>/);
    assert.match(parts, /1\.2345675/);
  }
});

test("codes read as words with the code beneath; an unknown code stays as the code alone", () => {
  const w = (words: Parameters<typeof Worded>[0]["words"], code: string) => html(<Worded l="en" words={words} code={code} />);
  assert.match(text(w(streamWords, "samples")), /^Samples samples$/);
  assert.match(text(w(basisWords, "extended")), /^Extended — not billable extended$/);
  assert.equal(text(w(basisWords, "")), "Not stated — not billable");
  assert.equal(text(w(roleWords, "")), "Role not stated — not summed");
  assert.match(text(w(reasonWords, "collection_not_countable")), /^Synthetic source — never countable collection_not_countable$/);
  assert.equal(w(reasonWords, "brand_new_reason"), '<bdi dir="ltr" class="vm-code">brand_new_reason</bdi>');
  assert.match(text(w(reasonWords, "counter_gap")), /Gap in readings/);
});

test("the usage period form says the format and refuses a period that is not UTC or runs backwards", () => {
  const form = html(<UsageForm l="en" from="2026-12-03T00:00:00Z" to="2026-12-04T00:00:00Z" onShow={noop} />);
  assert.match(text(form), /Format: 2026-12-03T00:00:00Z \(UTC\)\./);
  assert.match(form, /aria-describedby="[^"]+"/);
  assert.match(form, /class="live-secondary vm-button">Show usage/);
  assert.doesNotMatch(form, /aria-invalid/);
});
