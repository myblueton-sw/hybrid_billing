import {test} from "node:test";
import assert from "node:assert/strict";
import {readFocus,queryFileMonth} from "./focus-file";
const header="ProviderName,BillingAccountId,BillingCurrency,ServiceName,BillingPeriodStart,BillingPeriodEnd,BilledCost";
const line='Azure,a1234,USD,"Compute, East",2026-10-01,2026-11-01,10.50';
test("FOCUS file groups signed decimals by provider, full account, currency and month",()=>{
  const {sources}=readFocus([header,line,line.replace("10.50","-0.500000000000000001"),line.replace("a1234","b1234"),line.replace("USD","EUR"),line.replace("Azure","GCP"),line.replace("Azure","OCI"),line.replace("Azure","Other")].join("\r\n"));
  assert.equal(sources.length,6);
  assert.equal(sources[0].months[0].sum,9999999999999999999n);
  assert.equal(sources[0].months[0].services.get("Compute, East"),9999999999999999999n);
  assert.equal(readFocus(header.replace("ProviderName","ServiceProviderName")+"\n"+line.replace("10.50","0")).sources[0].months[0].sum,0n);
});
test("invalid file never produces partial totals",()=>{
  for(const bad of ["", "1e2","0.0000000000000000001","1,20"])assert.throws(()=>readFocus([header,line,line.replace("10.50",bad)].join("\n")));
  for(const bad of [line.replace("11-01","12-01"),line.replace("a1234",""),line.replace('East"','East')])assert.throws(()=>readFocus([header,bad].join("\n")));
  assert.throws(()=>readFocus(header+",BilledCost\n"+line+",1"));
});

test("the file query counts matching occurrences and signed cost before pagination",()=>{
  const m=readFocus([header,line,line.replace("10.50","-1.000000000000000001"),line.replace("Compute","Storage")].join("\n")).sources[0].months[0];
  const selected=queryFileMonth(m,"USD","compute");
  assert.equal(selected.rows,2);
  assert.equal(selected.sum,9499999999999999999n);
  assert.equal(selected.lines.length,1);
  assert.equal(queryFileMonth(m,"USD","absent").rows,0);
  assert.equal(queryFileMonth(m,"USD","").sum,m.sum);
});
