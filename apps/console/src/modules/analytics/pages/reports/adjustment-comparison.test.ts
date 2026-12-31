import test from "node:test";
import assert from "node:assert/strict";
import type { Figures } from "./api";
import { comparison } from "./AdjustmentSummary";
import type { RunRead } from "../../../issuance/pages/invoices/api";
import { marginFor } from "../../../issuance/pages/approval-inbox/MarginRisk";
import type { ApprovalRecord } from "../../../issuance/pages/approval-inbox/contract";

const period="2027-01";
const row=(currency:string)=>({
  customer:"a",candidates:[{currency,id:currency,total:"10.05",basis:"billed",approval:"req",approvalState:"pending"}],
  adjusted:[{currency,amount:"9.95"}],margin:[{currency,basis:"billed",margin:"-1.05"}],
});
const run=(...rows:ReturnType<typeof row>[])=>({kind:"loaded",run:{period,customers:rows.length},rows,partial:false} as unknown as RunRead);
const figures={candidates:2,margin:["USD","EUR"].map(currency=>({currency,costBasis:"billed",charge:"10.05"}))} as unknown as Figures;
test("report compares complete currencies only",()=>{
  const usd=row("USD"),eur=row("EUR");
  assert.deepEqual(comparison(run(usd,eur),figures,"a").map(m=>m.delta),["-0.1","-0.1"]);
  assert.deepEqual(comparison(run(usd,eur),figures,"b"),[]);
  eur.candidates[0].basis="effective";
  assert.deepEqual(comparison(run(usd,eur),figures,"a"),[]);
});
test("approval margin needs one matching pending candidate",()=>{
  const r={id:"req",target:{period,customer:"a"},amounts:[{currency:"USD",candidate:"10.05"}]} as unknown as ApprovalRecord;
  assert.equal(marginFor(r,run(row("USD")))?.margin,"-1.05");
  assert.equal(marginFor(r,run(row("USD"),row("EUR"))),undefined);
});
