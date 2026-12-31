import assert from "node:assert/strict";
import * as nodeModule from "node:module";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { ServiceContext } from "../service/context";
import { planningScreens } from "../planning/registry";
import { serviceSections } from "./service-ia";
const assetStub = /\.(css|svg)(\?.*)?$/;
if (typeof nodeModule.registerHooks === "function") nodeModule.registerHooks({ load: (url, context, next) => (assetStub.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context)) });
else nodeModule.register("data:text/javascript," + encodeURIComponent(`export async function load(url, context, next) { return ${assetStub}.test(url) ? { format: "module", source: "export default ''", shortCircuit: true } : next(url, context); }`));
const { OwnerWorkspace } = await import("./OwnerWorkspace");
const { MonthList } = await import("../modules/sources/pages/cost-explorer/MonthList");

test("personal menus and subviews never render sample records or sample switches",()=>{
  const ids=new Set(serviceSections.flatMap(group=>group.screens.msp));
  const session={user:"sample-admin",workspace:"sample-workspace",login:"sample@example.invalid",role:"administrator",csrf:"fixture"};
  for (const screen of planningScreens.filter(s=>ids.has(s.id))) {
    for(const view of ["",...screen.tabs.map(x=>x.key)]) {
      const hash="#"+screen.path+"?view="+view+"&review=1&source=collected";
      const html=renderToStaticMarkup(<ServiceContext.Provider value={{session,ownerCosts:true,signOut:()=>{}}}>
        <OwnerWorkspace id={screen.id} hash={hash} l="ko" csrf={session.csrf} onState={()=>{}}/>
      </ServiceContext.Provider>);
      assert.doesNotMatch(html,/sample-admin|sample-workspace|example.invalid|데모|합성|미리보기|Demo Fintech|서비스 미연결/);
      if(screen.id==="I01")assert.match(html,/발행된 청구서 조회는 지원하지 않습니다/);
    }
  }
});
test("monthly report retains pending gaps and does not compare nonadjacent months",()=>{
  const month=(period:string)=>({period,state:"received" as const,costs:{period,checked:"2026-12-01T02:03:00Z",currency:"USD",rows:1,revision:1,sum:1000000000000000000n,services:[{name:"service",value:1000000000000000000n}]}});
  const html=renderToStaticMarkup(<MonthList months={[month("2026-12"),{period:"2026-11",state:"waiting"},month("2026-10")]} mode="report" l="ko" refresh={()=>{}}/>);
  assert.match(html,/수집 대기/);
  assert.equal(html.match(/>—</g)?.length,4);
});

test("home presents only verified monthly amounts and links to the selected period",async()=>{
  const {BillingHome}=await import("../modules/sources/pages/cost-explorer/BillingHome");
  const month=(period:string,currency:string)=>({period,state:"received" as const,costs:{period,checked:"2026-12-01T02:03:00Z",currency,rows:1,revision:1,sum:1000000000000000000n,services:[{name:"service",value:1000000000000000000n}]}});
  const html=renderToStaticMarkup(<BillingHome months={[month("2026-12","USD"),{period:"2026-11",state:"waiting"},month("2026-10","EUR")]} l="ko" refresh={()=>{}}/>);
  assert.match(html,/수집 대기/);
  assert.match(html,/focus-aws-month=2026-10/);
  assert.match(html,/EUR/);
  assert.doesNotMatch(html,/증감액|focus-aws-month=2026-11|데모/);
});

test("fixed monthly drafts require valid terms and exact currency units",async()=>{
  const {validContract,eligible}=await import("./owner-book");
  const c={name:"Monthly",customer:"Example",start:"2026-10",end:"2026-12",price:"12.34",currency:"USD"};
  assert.ok(validContract(c));
  assert.ok(eligible(c,"2026-12"));
  assert.ok(!eligible(c,"2027-01"));
  for(const price of ["-1","0","1.001","1e2"])assert.ok(!validContract({...c,price}));
  assert.ok(!validContract({...c,currency:"KRW"}));
  assert.ok(!validContract({...c,end:"2026-09"}));
});

test("personal statement does not substitute another month or an issued document",async()=>{
  const {PersonalStatement}=await import("../modules/sources/pages/cost-explorer/PersonalStatement");
  const months=[{period:"2026-12",state:"received" as const,costs:{period:"2026-12",checked:"2026-12-01T02:03:00Z",currency:"USD",rows:1,revision:1,sum:1000000000000000000n,services:[{name:"verified service",value:1000000000000000000n}]}}];
  const render=(period:string)=>renderToStaticMarkup(<PersonalStatement l="ko" months={months} params={new URLSearchParams({"focus-aws-month":period})} change={()=>{}} refresh={()=>{}}/>);
  assert.doesNotMatch(render("2026-11"),/verified service/);
  assert.match(render("2026-12"),/참고용 명세/);
  assert.match(render("2026-12"),/verified service/);
});
