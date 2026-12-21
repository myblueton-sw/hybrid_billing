import { test } from "node:test";
import assert from "node:assert/strict";
import { contractSpec, fraction, resale, type Rate } from "./contract-rate";
import type { ContractDetail } from "../../../../service/contracts";

const detail = {
  contract: { id:"contract", issuer:"seller", profile:"profile", currency:"KWD", voided:false },
  terms:[{path:"resale", customer:"customer", components:[{kind:"provider_charge", seller_billable:true}]}]
} as ContractDetail;
const rate: Rate = {from:"2027-01-01", until:"2027-02-01", method:"markup", percent:"10.025", quantum:"0.001", fees:false};
const build = (change:Partial<Rate>) => contractSpec(resale(detail, "contract"), "workspace", "id", {...rate,...change});

test("contract policy uses authoritative parties, units and decimal strings", () => {
  const spec = JSON.parse(build({}));
  assert.deepEqual(spec.Scope,{Workspace:"workspace",Customer:"customer",Contract:"contract",Entity:"seller",BillingProfile:"profile"});
  assert.equal(spec.Policy.Currency,"KWD");
  assert.equal(spec.Policy.Quantum,"0.001");
  assert.equal(spec.Policy.Rules[0].Rate,"0.10025");
  assert.equal(spec.To,"2027-02-01T00:00:00Z");
  assert.equal(fraction("0.0000000000000001"),"0.000000000000000001");
  assert.equal(JSON.parse(build({method:"target_margin"})).Policy.Rules[0].Margin,"0.10025");
  assert.equal(JSON.parse(build({method:"pass_through"})).Policy.Rules[0].Rate,"");
});

test("refuse ambiguous contract revisions, unsupported fees and invalid pricing", () => {
  assert.equal(resale(detail,"other"),null);
  assert.equal(resale({...detail,terms:[...detail.terms,...detail.terms]},"contract"),null);
  assert.equal(build({fees:true}),"");
  assert.equal(build({until:rate.from}),"");
  assert.equal(build({percent:"1e3"}),"");
  assert.equal(build({method:"target_margin",percent:"100"}),"");
});

test("only an explicit commitment selection limits sale to Used usage", () => {
  assert.deepEqual(JSON.parse(build({usedOnly:true, percent:"10"})).Policy.Sellable,["Used"]);
  assert.equal(JSON.parse(build({})).Policy.Sellable,undefined);
  assert.equal(build({usedOnly:true,fees:true}),"");
});

import { detailOf } from "./api";
import { commitmentBinding, commitmentPolicy } from "./contract-rate";

test("only counted in-period FOCUS runs prefill a commitment binding", () => {
  assert.ok(commitmentPolicy(build({usedOnly:true})));
  assert.ok(!commitmentPolicy(build({})));
  const policy = detailOf({record:{kind:"policy",id:"p",state:"approved",target:{current:"matched"},
    scope:{customer:"c",entity:"e",contract:"ct",billing_profile:"bp"},from:"2027-01-01",to:"2027-02-01"}});
  const run = {run:"r",counted:true,evicted:false,provider:"azure",source_version:"focus-1.2-export",period:"2027-01",scope:"acct",revision:3};
  const mapping = JSON.parse(commitmentBinding(policy,run));
  assert.deepEqual([mapping.customer,mapping.contract,mapping.accounts,mapping.mapping_revision,mapping.to,mapping.outcome],
    ["c","ct",["acct"],"3","2027-02-01","commitment_discount_status"]);
  for (const change of [{scope:""},{counted:false},{evicted:true},{period:"2027-02"},{source_version:"focus-1.5-usage"}])
    assert.equal(commitmentBinding(policy,{...run,...change}),"");
});

test("optional monthly fee requires monthly seller service coverage and exact currency units", () => {
  assert.equal(build({monthlyFee:"50"}), "");
  const scope = resale(detail, "contract")!;
  const make = (monthlyFee:string, until=rate.until) => contractSpec({...scope, c:{...scope.c,cycle:"monthly"},fees:true}, "workspace", "id", {...rate,monthlyFee,until});
  assert.deepEqual(JSON.parse(make("12.345")).Policy.Rules.map((r:{Type:string}) => r.Type), ["markup","monthly_fee"]);
  assert.equal(make("1","2027-02-02"), "");
  for (const x of ["0","0.0001","-1","1e3"]) assert.equal(make(x),"");
});
