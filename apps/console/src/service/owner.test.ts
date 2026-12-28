import { test } from "node:test";
import assert from "node:assert/strict";
import { ownerCostPage, restoreOwnerCosts } from "./owner";
import { request, ServiceError } from "../modules/sources/pages/live-imports/api";

test("owner cost pages work without source parameters and exclude unrelated views",()=>{
  for (const hash of ["#/connections","#/source-data?view=overview","#/source-data?cost-source=demo"]) assert.ok(ownerCostPage(hash));
  for (const hash of ["#/home","#/connections/cloud/setup","#/source-data?view=rows"]) assert.ok(!ownerCostPage(hash));
});
test("a refused AWS session offers sign-in, never sample costs",async t=>{
  const session={user:"fixture",workspace:"fixture",login:"fixture",role:"administrator",csrf:"fixture"};
  let status=403;
  t.mock.method(globalThis,"fetch",async()=>new Response("{}",{status}));
  assert.equal(await restoreOwnerCosts(session),null);
  assert.equal(await restoreOwnerCosts({...session,loginKind:"private"}),true);
  assert.equal(await restoreOwnerCosts({...session,loginKind:"demo"}),false);
  for (const path of ["/api/owner/connection","/api/owner/months"]) {
    await assert.rejects(request("",new AbortController().signal,{},path),e=>e instanceof ServiceError && e.code==="permission_denied");
  }
  status=200;
  assert.equal(await restoreOwnerCosts(session),true);
  status=503;
  assert.equal(await restoreOwnerCosts(session),null);
});
