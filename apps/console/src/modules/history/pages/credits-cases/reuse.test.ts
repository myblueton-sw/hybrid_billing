import assert from "node:assert/strict";
import { test } from "node:test";
import { reusable } from "./reuse";

const item = { id:"discount-ri-123", active:true, amount:"-2", kind:"fixed", description:"Capacity rebate",
  alias:"RI", line:"old-line", target:"", author:"old", reason:"contract_term", evidence:["old-receipt"],
  finding:"", written_at:"", removed_by:"", removed_at:"" };

test("reuse keeps manual rate and alias but never the prior line, evidence or actor",()=>{
  assert.deepEqual(reusable({...item,input_rate:"5.25",input_basis:"percent"}),{
    type:"ri", input:"5.25", method:"percent", note:item.description, alias:"RI"
  });
  assert.equal(reusable(item)?.input,"");
  assert.equal(reusable({...item,active:false}),null);
  assert.equal(reusable({...item,id:"discount-credit-2"})?.input,"2");
  assert.equal(reusable({...item,id:"once-2"}),null);
  assert.equal(reusable({...item,id:"fee-2",amount:"25"})?.input,"25");
});
