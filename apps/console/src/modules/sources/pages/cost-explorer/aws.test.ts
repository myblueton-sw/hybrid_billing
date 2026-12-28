import {test} from "node:test";
import assert from "node:assert/strict";
import {comparison,parseMonths} from "./aws";

function received(period:string,Amount:string,Currency="USD") {
  return {period,state:"received",aws_costs:{period,checked:"2026-12-25T12:00:00Z",revision:1,rows:1,services:[
    {Service:"Compute",Currency,Amount,Total:false},{Service:"",Currency,Amount,Total:true}
  ]}};
}
const data={classification:"verified-aws-months",financial_authority:false,months:[
  received("2026-12","-0.000000000000000001"), received("2026-10","1"), {period:"2026-11",state:"waiting"}
]} as const;
const read=()=>parseMonths({...data,months:[...data.months]});
test("AWS monthly credits, missing data and currencies",()=>{
  const [a,b,c]=read();
  assert.equal(comparison(a,b).delta,undefined);
  assert.equal(comparison(a,c).delta,-1000000000000000001n);
  assert.equal(comparison(a,c).rows[0].delta,-1000000000000000001n);
  c.costs!.currency="EUR";
  assert.equal(comparison(a,c).rows[0].delta,undefined);
  assert.equal(comparison(a,c).delta,undefined);
});
test("reject mixed periods, duplicate and inconsistent totals",()=>{
  const first=received("2026-12","1");
  assert.throws(()=>parseMonths({...data,months:[first,first]}));
  assert.throws(()=>parseMonths({...data,months:[{...first,period:"2026-11"}]}));
  first.aws_costs.services[0].Amount="0";
  assert.throws(()=>parseMonths({...data,months:[first]}));
});
