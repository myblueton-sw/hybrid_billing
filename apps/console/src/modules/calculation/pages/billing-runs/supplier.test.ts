import { test } from "node:test";
import assert from "node:assert/strict";
import type { Explanation } from "./explain-api";
import { matchSupplier,supplierScope } from "./supplier";

test("supplier template requires a complete matching account and one value per service",()=>{
  const line={provider:"Azure",account:"A",currency:"USD",candidate:"x"};
  const data={period:"2027-01",bounds:{candidates:1,linesTruncated:[]},layers:[line],
    top:{candidates:[{id:"x",cost:"5",currency:"USD",basis:"billed"}]},
    lines:{totals:{complete:true,count:3},items:["a","b","a"].map((service,i)=>({...line,id:String(i),service:"",productName:service,cost:["1.01","2","1.99"][i]}))}
  } as unknown as Explanation;
  const scope=supplierScope(data)!;
  const csv=scope.template.replace("a,\r","a,3.01\r")+"2";
  assert.equal(matchSupplier(scope,csv)?.delta,"0.01");
  for(const bad of [csv.replace("2027","2026"),csv.replace(",A,",",B,"),csv.replace(",b,",",a,"),csv.split("\r")[0],scope.template])assert.equal(matchSupplier(scope,bad),null);
  data.lines!.next="more";
  assert.equal(supplierScope(data),null);
});
