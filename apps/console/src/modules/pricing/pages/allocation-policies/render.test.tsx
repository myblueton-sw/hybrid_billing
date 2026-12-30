import assert from "node:assert/strict";
import * as nodeModule from "node:module";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import type { AdminClient } from "../../../../service/admin";
import { detailOf, pageOf } from "./api";
import { licencesHeld, listBody, networkReview, platformLatest, platformPublished, platformReview, supportStaging, supportWithdrawn } from "./fixtures";
import type { Tab } from "./model";

const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));
const { PoolList } = await import("./PoolList");
const { PoolDetail } = await import("./PoolDetail");
const { readRevision, storedRevision } = await import("./Actions");

const api = {} as AdminClient;
const clone = <T,>(v: T): T => JSON.parse(JSON.stringify(v));
const visible = (html: string) => html.replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/&quot;/g, '"').replace(/&amp;/g, "&").replace(/[⁨⁩]/g, "").replace(/\s+/g, " ");
const locales = ["en", "ko", "ar"] as const;
type L = (typeof locales)[number];
const list = (l: L = "en", chooseFor = "") =>
  renderToStaticMarkup(<PoolList l={l} pools={pageOf(clone(listBody)).pools} next="" query={new URLSearchParams("lang=" + l)} viewer="sample-admin" more={false} moreFailed={false} onMore={() => undefined} chooseFor={chooseFor} />);
const detail = (body: unknown, id: string, tab: Tab = "policies", viewer = "sample-admin", l: L = "en", chosen = false) =>
  renderToStaticMarkup(<PoolDetail l={l} api={api} detail={detailOf(clone(body) as Record<string, unknown>, id)} revision="rev-7" chosen={chosen} query={new URLSearchParams("lang=" + l)} tab={tab} viewer={viewer} onChanged={() => undefined} onReload={() => undefined} />);

test("the list shows each pool's latest version, approval and runs, and every published internal allocation as allocated plus unallocated equals total", () => {
  const html = list();
  const text = visible(html);
  assert.match(html, /href="#\/allocations\?lang=en&amp;pool=shared-platform"/);
  assert.match(text, /shared-platform v2 of 2 · 2026-10 Pool total 4,800.00 USD/);
  assert.match(text, /Awaiting approval/);
  assert.match(text, /Approved Approved by sample-admin-2/);
  assert.match(text, /chargeback-2026-10-r2 Internal allocation Sealed In review/);
  assert.match(text, /v1 · chargeback-2026-10 · 2026-10 \(earlier version\) Allocated 3,802.50 USD \+ Unallocated 697.50 USD = Total 4,500.00 USD Balanced/);
  assert.match(html, /<a href="#\/allocations\?lang=en&amp;pool=shared-platform&amp;version=1&amp;run=chargeback-2026-10">v1 · [^<]*chargeback-2026-10[^<]*<\/a> · /);
  assert.match(html, /data-b03-folded="approval"/);
  assert.match(html, /class="[^"]*b03-at-wide[^"]*"/);
  assert.match(html, /href="#\/allocations\?lang=en&amp;pool=shared-platform&amp;version=1&amp;run=chargeback-2026-10"/);
  assert.equal(text.match(/No internal allocation is published/g)?.length, 6);
  assert.match(text, /4 shown; end of list/);
  assert.match(visible(list("en", "Allocation basis")), /Choose a pool to see its Allocation basis\./);
});

test("an empty list says no pool exists and that this is not a zero amount", () => {
  const html = renderToStaticMarkup(<PoolList l="en" pools={[]} next="" query={new URLSearchParams()} viewer="" more={false} moreFailed={false} onMore={() => undefined} chooseFor="" />);
  assert.match(visible(html), /No shared cost pools yet/);
  assert.match(visible(html), /This is not a zero amount\./);
  assert.doesNotMatch(visible(html), /0 shown/);
});

test("a published internal allocation shows Allocated + Unallocated = Total as three figures, says it is balanced, and never hides the unallocated remainder", () => {
  const html = detail(platformPublished, "shared-platform", "pools");
  const text = visible(html);
  assert.match(html, /data-b03-figures="explicit"/);
  assert.match(text, /Allocated 3,802.50 USD Shares to staged targets/);
  assert.match(text, /\+ Unallocated 697.50 USD Residual shares: .* Borne by Service provider; never billed to an organization\./);
  assert.match(text, /= Total 4,500.00 USD/);
  assert.match(html, /data-b03-conservation="balanced"/);
  assert.match(text, /Balanced: allocated plus unallocated equals the total\./);
  assert.match(text, /Organizations 3,622.50 USD Service provider · Not billed 697.50 USD Unattributed · Not billed 180.00 USD/);
  assert.match(text, /Unallocated remainder \(Unused capacity\) Service provider · Not billed 15.5 697.50 USD/);
  assert.match(text, /demo-retail Organizations 40 1,800.00 USD/);
  assert.match(text, /Total per target/);
  assert.match(text, /No share of this run is used\./);
  assert.match(text, /Published\. The shares below are fixed and may be used\./);
  assert.match(html, /id="b03-withdraw"/);
  assert.doesNotMatch(html, /id="b03-(review|publish|approve)"/);
});

test("conservation that does not add up is shown plainly as an error, even when the server says balanced", () => {
  const broken = clone(platformPublished);
  (broken.pool.run.conservation as Record<string, unknown>).unallocated = "697.4";
  const html = detail(broken, "shared-platform", "pools");
  const text = visible(html);
  assert.match(html, /data-b03-conservation="unbalanced"/);
  assert.match(html, /role="alert"/);
  assert.match(text, /Not balanced\. Do not use these shares; give the pool and run to your administrator\. Allocated plus unallocated differs from the total by -0\.10 USD ?\./);
  assert.match(html, /data-b03-cause="parts"/);
  assert.doesNotMatch(html, /data-b03-cause="(bearers|flag)"/);
  assert.match(text, /The server reported this run as balanced, but the amounts it sent do not add up\./);
  const flagged = clone(platformPublished);
  (flagged.pool.run.conservation as Record<string, unknown>).balanced = false;
  assert.doesNotMatch(visible(detail(flagged, "shared-platform")), /The server reported this run as balanced/);
  assert.match(detail(flagged, "shared-platform"), /data-b03-conservation="unbalanced"/);
});

test("bearer amounts that do not add up to the total name both amounts and no zero gap", () => {
  const broken = clone(platformPublished);
  ((broken.pool.run.conservation as Record<string, unknown>).by_bearer as Record<string, unknown>).unattributed = "170";
  const html = detail(broken, "shared-platform", "pools");
  assert.match(html, /data-b03-cause="bearers"/);
  assert.match(html, /title="4490.0 USD">4,490.00 USD/);
  assert.doesNotMatch(html, /data-b03-cause="(parts|flag)"/);
  assert.match(visible(html), /Bearer amounts add up to 4,490.00 USD ?; the total is 4,500.00 USD ?\./);
  assert.doesNotMatch(visible(html), /by 0\.00|by -?0 USD/);
  assert.match(visible(html), /The server reported this run as balanced, but the amounts it sent do not add up\./);
});

test("amounts that agree on a run the server marked not balanced say so and never show a gap", () => {
  const flagged = clone(platformPublished);
  (flagged.pool.run.conservation as Record<string, unknown>).balanced = false;
  const html = detail(flagged, "shared-platform", "pools");
  const text = visible(html);
  assert.match(html, /data-b03-cause="flag"/);
  assert.doesNotMatch(html, /data-b03-cause="(parts|bearers)"/);
  assert.match(text, /The amounts add up, but the server marked this run as not balanced\. Do not use these shares\./);
  assert.doesNotMatch(text, /differs from the total by/);
  assert.doesNotMatch(text, /The server reported this run as balanced/);
  const both = clone(flagged);
  (both.pool.run.conservation as Record<string, unknown>).unallocated = "697.4";
  const all = detail(both, "shared-platform", "pools");
  assert.match(all, /data-b03-cause="parts"/);
  assert.match(visible(all), /The server also marked this run as not balanced\./);
});

test("a published run scopes its badges, drops Calculated, and checks the recorded unallocated against conservation", () => {
  const text = visible(detail(platformPublished, "shared-platform", "pools", "sample-admin-2"));
  assert.match(text, /Version: Approved Run: Published Version/);
  assert.doesNotMatch(text, /Published · Calculated/);
  assert.match(visible(detail(platformPublished, "shared-platform", "simulation")), /Unallocated recorded at publication 697.50 USD · Unused capacity/);
  const off = clone(platformPublished);
  off.pool.run.residual = "690";
  assert.match(detail(off, "shared-platform", "simulation"), /data-b03-residual="differs"/);
  assert.match(visible(detail(platformPublished, "shared-platform", "pools", "sample-admin-2")), /Version approved by sample-admin-2 \(you\)\./);
  assert.match(visible(detail(platformPublished, "shared-platform", "pools", "x", "ko")), /버전 승인자: sample-admin-2\./);
});

test("a sealed internal allocation names who may not review it; its opener and starter see review blocked, another administrator may review, and publication waits for the review", () => {
  const own = detail(platformReview, "shared-platform", "comparison", "sample-admin-3");
  const text = visible(own);
  assert.match(text, /Four-eyes rule for the internal allocation, so that no one releases shares they prepared: review and publication are done by an administrator who did not open the version \(sample-admin-3 \(you\)\), start the run \(sample-admin-3 \(you\)\) or stage a weight chunk\./);
  assert.doesNotMatch(text, /\(None\)/);
  assert.match(text, /Version approved by sample-admin\./);
  assert.match(text, /Version: Approved Run: Sealed · In review/);
  assert.match(text, /This screen cannot see who staged weight chunks; the server checks that as well and refuses a stager\./);
  assert.match(own, /id="b03-review"[^>]*aria-disabled="true"/);
  assert.match(text, /You opened this version, so another administrator must do this\./);
  assert.doesNotMatch(text, /so you may review and publish it/);
  const other = detail(platformReview, "shared-platform", "comparison", "sample-admin-2");
  assert.match(other, /id="b03-review"/);
  assert.doesNotMatch(other, /id="b03-review"[^>]*aria-disabled="true"/);
  assert.match(other, /id="b03-publish"[^>]*aria-disabled="true"/);
  assert.match(visible(other), /An internal allocation is published only after its review is recorded\. Review it first\./);
  assert.match(visible(other), /so you may review and publish it unless you staged a weight chunk\./);
});

test("the comparison lists each target's difference against the same-period published internal allocation, including targets that appear on only one side", () => {
  const text = visible(detail(platformReview, "shared-platform", "comparison"));
  assert.match(text, /Not reviewed yet\./);
  assert.match(text, /Compared with the published internal allocation v1 · chargeback-2026-10 for the same period\. Publishing replaces it\./);
  assert.match(text, /demo-media -697.50 USD Not in this run 697.50 USD -697.50 USD/);
  assert.match(text, /demo-north 480.00 USD 480.00 USD Not in the published internal allocation 480.00 USD/);
  assert.match(text, /Unallocated remainder 262.50 USD 960.00 USD 697.50 USD 262.50 USD/);
  const fresh = visible(detail(networkReview, "shared-network", "comparison"));
  assert.match(fresh, /No internal allocation is published for this period, so each target's amount is new\./);
  assert.match(fresh, /demo-retail 480,000 KRW 480,000 KRW — 480,000 KRW/);
});

test("a run without readable shares says Not calculated, this is not zero, with each reason, its next step and the API command", () => {
  const html = detail(supportStaging, "shared-support", "simulation", "sample-admin");
  const text = visible(html);
  assert.match(html, /data-b03-figures="not-calculated"/);
  assert.match(text, /Allocated Not calculated .* Unallocated Not calculated .* Total 300,000 KRW/);
  assert.match(text, /Not calculated, this is not zero\. Shares are readable once an internal allocation is sealed or any run is published\./);
  assert.match(text, /1 of 2 weight chunks are staged\. Next step: Stage the remaining chunks\. Do this through the shared pool API \(shared_pool\.stage\) until this screen supports it\./);
  assert.match(text, /simulation-a \(Shown\) Staging Not calculated Simulation Not calculated/);
  assert.match(text, /simulation-old Withdrawn — Simulation Not calculated/);
  assert.match(text, /Four-eyes rule for the version: its approval is recorded by an administrator other than the opener \(sample-admin-3\)\./);
  assert.match(text, /You did not open this version, so you may record its approval\./);
  assert.match(html, /id="b03-approve"/);
  assert.doesNotMatch(html, /id="b03-approve"[^>]*aria-disabled="true"/);
  assert.match(detail(supportStaging, "shared-support", "policies", "sample-admin-3"), /id="b03-approve"[^>]*aria-disabled="true"/);
});

test("a held run with a pending settlement names the proposer, blocks them and lets another administrator approve", () => {
  const own = detail(licencesHeld, "shared-licences", "simulation", "sample-admin");
  const text = visible(own);
  assert.match(text, /The weights add up to zero, so the amount cannot be divided\. The run is held\. Next step: Propose a settlement/);
  assert.doesNotMatch(text, /shared_pool\.settle_propose/);
  assert.match(text, /A settlement is proposed and waits for another administrator's approval\./);
  assert.match(text, /Settlement proposed by sample-admin \(you\)\. It needs approval by another administrator; you cannot approve it\./);
  assert.match(text, /memo-2026-10-licences Waiting for approval Service provider sample-admin \(you\) No —/);
  assert.match(own, /id="b03-settle_approve"[^>]*aria-disabled="true"/);
  assert.match(text, /You proposed this settlement, so another administrator must approve it\./);
  const other = detail(licencesHeld, "shared-licences", "simulation", "sample-admin-2");
  assert.match(other, /id="b03-settle_approve"/);
  assert.doesNotMatch(other, /id="b03-settle_approve"[^>]*aria-disabled="true"/);
  assert.match(visible(other), /Settlement proposed by sample-admin\. It needs approval by an administrator other than the proposer\./);
  assert.match(visible(detail(licencesHeld, "shared-licences", "simulation", "sample-admin", "ko")), /정산 제안자: sample-admin \(나\)\. 다른 관리자의 승인이 필요하며, 내가 승인할 수 없습니다\./);
  assert.match(other, /id="b03-settlement-table"[^>]*>[\s\S]*?<th scope="col">Reference<\/th><th scope="col">Approved by<\/th><th scope="col">Bearer<\/th><th scope="col">Proposed by<\/th>/);
});

test("a withdrawn run says so, keeps its reason and offers no run action", () => {
  const html = detail(supportWithdrawn, "shared-support", "simulation");
  const text = visible(html);
  assert.match(text, /This run was withdrawn as entered in error\. It is not used\./);
  assert.match(text, /Withdrawal reason Entered in error/);
  assert.match(text, /This run is withdrawn\. No action is available for it\./);
  assert.match(text, /Not calculated, this is not zero\. This run was withdrawn before its shares were readable\./);
  assert.doesNotMatch(html, /id="b03-(withdraw|publish|review)"/);
});

test("a version with no run named shows the chosen run and says why; the policy tab shows basis and version history with links", () => {
  const latest = detail(platformLatest, "shared-platform", "policies");
  assert.match(visible(latest), /This version has no run yet|Not calculated, this is not zero/);
  const chosen = visible(detail(platformReview, "shared-platform", "policies", "sample-admin", "en", true));
  assert.match(chosen, /No run was named, so the Sealed run chargeback-2026-10-r2 is shown\. Choose another under Allocation preview\./);
  assert.match(chosen, /Basis Share of capacity Capacity 100 Remainder borne by Service provider/);
  const html = detail(platformReview, "shared-platform", "policies");
  assert.match(html, /href="#\/allocations\?lang=en&amp;pool=shared-platform&amp;version=1"/);
  assert.match(visible(html), /v2 \(Shown\)/);
});

test("every locale renders the list and each detail tab without missing text", () => {
  for (const l of locales) {
    const htmls = [list(l), ...(["policies", "pools", "simulation", "comparison"] as const).map((tab) => detail(platformReview, "shared-platform", tab, "sample-admin", l)), detail(licencesHeld, "shared-licences", "simulation", "sample-admin", l), detail(platformPublished, "shared-platform", "pools", "x", l)];
    for (const html of htmls) {
      assert.doesNotMatch(html, /undefined|\{\w+\}/, l);
      assert.doesNotMatch(html, /\(None\)|이\(가\)|을\(를\)|과\(와\)/, l);
      assert.match(html, /USD|EUR|KRW/);
    }
  }
  assert.match(visible(detail(platformPublished, "shared-platform", "pools", "x", "ko")), /미배분액 697.50 USD/);
  assert.match(visible(detail(platformPublished, "shared-platform", "pools", "x", "ar")), /غير الموزّع 697.50 USD/);
});

test("commands send the revision captured with the detail read, not a fresh one", async () => {
  let reads = 0;
  const counting = { retention: async () => { reads++; return { revision: "rev-" + (7 + reads) }; } } as unknown as AdminClient;
  assert.equal(await readRevision(counting)(), "rev-8");
  const expected = storedRevision("rev-8");
  assert.equal(await expected(), "rev-8");
  assert.equal(await expected(), "rev-8");
  assert.equal(reads, 1);
});
