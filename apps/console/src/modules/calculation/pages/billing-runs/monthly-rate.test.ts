import test from "node:test";
import assert from "node:assert/strict";
import { rateMonths, rateValue, revisedRate, type RateSource } from "./monthly-rate";

const source={
  period:"2027-01",record:{from:"2027-01-01",to:"2027-04-01"},
  spec:{From:"2027-01-01T00:00:00Z",To:"2027-04-01T00:00:00Z",Policy:{ID:"base",Rules:[
    {ID:"primary",Key:"",Level:"default",Type:"markup",Rate:"0.12",Margin:""},
    {ID:"special",Key:"X",Level:"sku",Type:"target_margin",Rate:"",Margin:"0.123456789012345678",Discounts:[{Percent:"0.1"}]},
    {ID:"fixed",Key:"",Level:"contract",Type:"monthly_fee",Rate:"",Margin:"",Amount:"25"}
  ]}}
} as unknown as RateSource;

test("monthly revisions preserve other rates, fees and discounts exactly",()=>{
  const values=source.spec.Policy.Rules.map(rateValue);
  assert.deepEqual(values,["12","12.3456789012345678",""]);
  values[0]="11";
  const revision=JSON.parse(revisedRate(source,"new","2027-02-01",values,"2026-12-01"));
  assert.equal(revision.Policy.ID,"new");
  assert.equal(revision.Policy.Rules[0].Rate,"0.11");
  assert.deepEqual(revision.Policy.Rules.slice(1),source.spec.Policy.Rules.slice(1));
  assert.equal(source.spec.Policy.Rules[0].Rate,"0.12");
  assert.equal(revision.To,source.spec.To);
});

test("only changed rates on future interior month boundaries are allowed",()=>{
  const now="2027-02-01";
  assert.deepEqual(rateMonths(source,now),["2027-03-01"]);
  for(const day of ["2027-01-01","2027-02-01","2027-03-05","2027-04-01"])
    assert.equal(revisedRate(source,"new",day,["11","12",""],now),"");
  for(const values of [["11","100",""],["11","12","3"],source.spec.Policy.Rules.map(rateValue)])
    assert.equal(revisedRate(source,"new","2027-03-01",values,now),"");
});
