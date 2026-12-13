import assert from "node:assert/strict";
import * as nodeModule from "node:module";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import type { AdminClient } from "../../../../service/admin";
import { detailOf, pageOf } from "./api";
import { busanBlocked, daejeonWithdrawn, listBody, seoulApproved, seoulDraft } from "./fixtures";
import type { Tab } from "./model";

const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));
const { PoolList } = await import("./PoolList");
const { PoolDetail } = await import("./PoolDetail");
const { Money } = await import("./Parts");
const { readRevision, storedRevision } = await import("./Actions");

const api = {} as AdminClient;
const clone = <T,>(v: T): T => JSON.parse(JSON.stringify(v));
const visible = (html: string) => html.replace(/<[^>]+>/g, " ").replace(/&#x27;/g, "'").replace(/&quot;/g, '"').replace(/[\u2068\u2069]/g, "").replace(/\s+/g, " ");
const locales = ["en", "ko", "ar"] as const;
const list = (l: (typeof locales)[number] = "en", chooseFor = "") =>
  renderToStaticMarkup(<PoolList l={l} pools={pageOf(clone(listBody)).pools} next="" query={new URLSearchParams("lang=" + l)} more={false} moreFailed={false} onMore={() => undefined} chooseFor={chooseFor} />);
const detail = (body: unknown, id: string, tab: Tab = "summary", viewer = "sample-admin-3", l: (typeof locales)[number] = "en") =>
  renderToStaticMarkup(<PoolDetail l={l} api={api} detail={detailOf(clone(body) as Record<string, unknown>, id)} revision="rev-7" query={new URLSearchParams("lang=" + l)} tab={tab} viewer={viewer} onChanged={() => undefined} onReload={() => undefined} />);

test("the list shows each pool's latest version, state and calculation; a draft over an approved version shows the current approved amounts", () => {
  const html = list();
  const text = visible(html);
  assert.match(html, /href="#\/cost-pools\?lang=en&amp;pool=dc-seoul"/);
  assert.match(text, /dc-seoul v2 of 2 · 2026-10/);
  assert.match(text, /Draft/);
  assert.doesNotMatch(text, /Withdrawn, not used/);
  assert.match(text, /Withdrawn; no amounts are used\./);
  assert.match(text, /Not calculated Open the pool to see what blocks it\./);
  assert.match(text, /v1 is current · 2026-10 Total 155,001 KRW Idle 31,001 KRW Unattributed 15,500 KRW/);
  assert.match(text, /No approved version/);
  assert.match(text, /Idle is borne by the service provider; idle and unattributed are not billed\./);
  assert.match(text, /3 shown; end of list/);
  assert.doesNotMatch(text, / 0 KRW/);
  assert.match(visible(list("en", "Costs")), /Choose a pool to see its Costs\./);
});

test("an empty list says no pool exists and that this is not a zero cost", () => {
  const html = renderToStaticMarkup(<PoolList l="en" pools={[]} next="" query={new URLSearchParams()} more={false} moreFailed={false} onMore={() => undefined} chooseFor="" />);
  assert.match(visible(html), /No cost pools yet/);
  assert.match(visible(html), /This is not a zero cost\./);
  assert.doesNotMatch(visible(html), /0 shown/);
});

test("money shows at currency precision with the exact value in the title", () => {
  const usd = renderToStaticMarkup(<Money amount="1234.5678" currency="USD" />);
  assert.match(usd, /title="1234\.5678 USD"/);
  assert.match(visible(usd), /1,234\.57 USD/);
  const krw = renderToStaticMarkup(<Money amount="9000.5" currency="KRW" />);
  assert.match(krw, /title="9000\.5 KRW"/);
  assert.match(visible(krw), /9,000 KRW/);
});

test("a calculated version makes idle and unattributed cost explicit beside the total and shows who bears the cost", () => {
  const html = detail(seoulApproved, "dc-seoul");
  const text = visible(html);
  assert.match(html, /data-b01-figure="idle"/);
  assert.match(html, /data-b01-figure="unattributed"/);
  assert.match(text, /Total cost 155,001 KRW/);
  assert.match(text, /Idle \(borne by the service provider\) 31,001 KRW The share of capacity no organization took/);
  assert.match(text, /Unattributed 15,500 KRW Cost with no mapped organization\. Part of the total; shown on its own and never billed\./);
  assert.match(text, /Organizations 108,500 KRW Service provider 31,001 KRW Unattributed 15,500 KRW/);
  assert.match(text, /The service provider's amount includes the idle cost\./);
  assert.match(text, /Depreciation 100,000 KRW Power 20,001 KRW Facility 35,000 KRW/);
  assert.match(text, /Split remainder 1 KRW assigned to msp-spare Of the total, not tied to an asset 55,001 KRW/);
  assert.doesNotMatch(text, /Rounding \d|Residual|given to/);
  assert.match(text, /msp-spare Service provider · Not billed 2 Yes 31,001 KRW/);
  assert.match(text, /unmapped-vms Unattributed · Not billed 1 No 15,500 KRW/);
  assert.match(text, /demo-fintech Organizations 2 No/);
  assert.match(text, /Calculated\. The figures below are recorded with the approval and do not change\./);
  assert.match(text, /Approval is recorded\./);
  assert.match(html, /id="b01-withdraw"/);
  assert.doesNotMatch(html, /id="b01-approve"/);
});

test("a ready draft states that only the approval is missing; its opener sees approval blocked with the four-eyes reason and another administrator can approve", () => {
  const own = detail(seoulDraft, "dc-seoul", "summary", "sample-admin");
  const text = visible(own);
  assert.match(text, /Four-eyes rule, so that no one approves cost figures they entered themselves\. The approval is recorded by an administrator other than the opener \(sample-admin\) and anyone who changed the version \(sample-admin\)\./);
  assert.equal(text.match(/You opened this version/g)?.length, 1);
  assert.match(own, /id="b01-approve"[^>]*aria-disabled="true"/);
  assert.match(text, /You opened this version, so another administrator must record its approval\./);
  assert.doesNotMatch(text, /so you can record its approval/);
  assert.match(text, /Everything needed is in place\. The approval is not recorded yet\. Next step: An administrator who did not open or change this version records the approval under Actions\./);
  assert.match(text, /Not calculated\. Figures are calculated when the approval is recorded\./);
  assert.match(text, /Replaces v1/);
  const other = detail(seoulDraft, "dc-seoul", "summary", "sample-admin-3");
  assert.match(other, /id="b01-approve"/);
  assert.doesNotMatch(other, /id="b01-approve"[^>]*aria-disabled="true"/);
  assert.doesNotMatch(visible(other), /You opened this version/);
  assert.match(visible(other), /You neither opened nor changed this version, so you can record its approval\./);
});

test("a blocked draft lists every reason in plain words, each with its next step, and approval says why it is blocked", () => {
  const html = detail(busanBlocked, "dc-busan", "summary", "sample-admin-2");
  const text = visible(html);
  assert.match(text, /No allocation basis is set\. Next step: Set a basis: reserved capacity, fixed agreement or measured energy\. Do this through the cost pool API \(cost_pool\.basis_set, cost_pool\.measured_basis_set\) until this screen supports it\./);
  assert.match(text, /The exact total of the counted items, 9,000\.5 KRW, is not a multiple of the pool's rounding unit 1\. Next step: Correct the amounts so the total is a multiple of 1\. Do this through the cost pool API \(cost_pool\.component_put\)/);
  assert.match(text, /Power cost is included, but the pool covers no host or source\. Next step: Open a new version with a cover/);
  assert.match(html, /id="b01-approve"[^>]*aria-disabled="true"/);
  assert.match(text, /Approval can be recorded once nothing blocks the calculation\./);
  assert.match(text, /so you can record its approval once nothing blocks the calculation\./);
  const costs = detail(busanBlocked, "dc-busan", "costs", "sample-admin-2");
  assert.match(visible(costs), /pw-1 Power 9,000\.5 KRW Not a multiple of 1/);
  assert.match(costs, /data-b01-off-quantum="true"/);
  assert.doesNotMatch(visible(detail(seoulApproved, "dc-seoul", "costs")), /Not a multiple/);
});

test("a withdrawn version says so plainly, keeps its reason and offers no action", () => {
  const html = detail(daejeonWithdrawn, "dc-daejeon");
  const text = visible(html);
  assert.match(text, /This version was withdrawn\. It is not used for any cost\./);
  assert.match(text, /Withdrawal reason Entered in error/);
  assert.match(text, /This version is withdrawn\. No action is available\./);
  assert.doesNotMatch(text, /Four-eyes rule|Withdrawn, not used/);
  assert.equal(html.match(/status-badge-text/g)?.length, 1);
  assert.match(text, /withdrawn before its approval was recorded, so no figures were calculated\. This is not zero\./);
  assert.doesNotMatch(html, /id="b01-(approve|withdraw)"/);
});

test("cost items show amounts, included items and power grade; registered assets show their approval state and the author cannot approve", () => {
  const html = detail(seoulApproved, "dc-seoul", "costs");
  const text = visible(html);
  assert.match(text, /ops-in-fac Operations 5,000 KRW .* Included in fac-1; not counted again/);
  assert.match(text, /Power: Estimated · PUE 1\.4 · meter-1/);
  assert.match(text, /srv-dc-seoul Server Depreciation 1,200,000 KRW 100,000 KRW/);
  assert.match(text, /Revision 1, cap 1,200,000 KRW, approved by sample-admin-2/);
  assert.match(text, /vCenter source vc-seoul/);
  assert.match(text, /Reserved capacity · b1/);
  const author = detail(busanBlocked, "dc-busan", "costs", "sample-admin");
  assert.match(visible(author), /Revision 1, registered by sample-admin \(you\)/);
  assert.match(author, /id="b01-asset-srv-dc-busan"[^>]*aria-disabled="true"/);
  assert.match(visible(author), /You registered this revision, so another administrator must approve it\./);
  const other = detail(busanBlocked, "dc-busan", "costs", "sample-admin-2");
  assert.match(other, /id="b01-asset-srv-dc-busan"/);
  assert.doesNotMatch(other, /id="b01-asset-srv-dc-busan"[^>]*aria-disabled="true"/);
  assert.match(visible(detail(busanBlocked, "dc-busan", "costs")), /No basis is set\./);
});

test("the products tab lists items included in another item and says product inclusion is not recorded by cost pools", () => {
  const text = visible(detail(seoulApproved, "dc-seoul", "products"));
  assert.match(text, /ops-in-fac Operations 5,000 KRW fac-1/);
  assert.match(text, /Cost pools do not record products/);
  assert.match(text, /Included items with a known amount: 1; without: 0\./);
});

test("the approvals tab shows the approval record and the version history with links to other versions", () => {
  const html = detail(seoulApproved, "dc-seoul", "approvals");
  const text = visible(html);
  assert.match(text, /Approved by sample-admin-2/);
  assert.match(text, /Document fingerprint abcdef0123456789/);
  assert.match(text, /Attested by the administrator who recorded it/);
  assert.match(html, /href="#\/cost-pools\?lang=en&amp;pool=dc-seoul&amp;version=2"/);
  assert.match(text, /v1 \(Shown\)/);
  assert.match(text, /No share of this version is used yet\./);
});

test("every locale renders the list and the detail tabs with localized labels and no missing text", () => {
  for (const l of locales) {
    const htmls = [list(l), ...(["summary", "costs", "products", "approvals"] as const).map((tab) => detail(seoulApproved, "dc-seoul", tab, "sample-admin-3", l)), detail(busanBlocked, "dc-busan", "summary", "sample-admin", l)];
    for (const html of htmls) {
      assert.doesNotMatch(html, /undefined|\{\w+\}/, l);
      assert.match(html, /155,001 KRW|9,000|dc-busan|dc-seoul/);
    }
  }
  assert.match(visible(detail(seoulApproved, "dc-seoul", "summary", "x", "ko")), /유휴 \(서비스 제공자 부담\) 31,001 KRW/);
  assert.match(visible(detail(seoulApproved, "dc-seoul", "summary", "x", "ar")), /الخمول \(يتحمّله مزوّد الخدمة\) 31,001 KRW/);
  assert.match(visible(detail(busanBlocked, "dc-busan", "summary", "sample-admin", "ko")), /배분 기준이 설정되지 않았습니다\./);
});

test("commands send the revision captured with the detail read, not a fresh one, and the revision comes from the retention read", async () => {
  let reads = 0;
  const counting = { retention: async () => { reads++; return { revision: "rev-" + (7 + reads) }; }, read: async () => { throw new Error("no other read"); } } as unknown as AdminClient;
  assert.equal(await readRevision(counting)(), "rev-8");
  assert.equal(reads, 1);
  const expected = storedRevision("rev-8");
  assert.equal(await expected(), "rev-8");
  assert.equal(await expected(), "rev-8");
  assert.equal(reads, 1);
});
