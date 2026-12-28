import { attempt, type AdminClient } from "../../../../service/admin";
import { pricingReads, type Detail } from "../../../pricing/pages/billing-setup/api";
import { fraction } from "../../../pricing/pages/billing-setup/contract-rate";
import type { Row } from "./runs-api";

type Rule = { ID:string; Key:string; Level:string; Type:string; Rate:string; Margin:string };
export type RateSource = { record:Detail; spec:{ From:string; To:string; Policy:{ ID:string; Rules:Rule[] } }; period:string };

export function rateMonths({record,period}:Pick<RateSource,"record"|"period">, today:string) {
  const dates:string[]=[];
  const d=new Date(record.from+"T00:00:00Z");
  d.setUTCDate(1);
  while (Number.isFinite(d.getTime())) {
    d.setUTCMonth(d.getUTCMonth()+1);
    const day=d.toISOString().slice(0,10);
    if(day>=record.to || dates.length>=120) break;
    if(day>today && day>=period+"-01") dates.push(day);
  }
  return dates;
}

export function rateValue(rule:Rule) {
  const value=rule.Type==="markup"?rule.Rate:rule.Type==="target_margin"?rule.Margin:"";
  if(!/^[0-9]+(\.[0-9]+)?$/.test(value))return "";
  const [a,b=""]=value.split(".");
  const decimal=b.slice(2).replace(/0+$/,"");
  return (a+b.padEnd(2,"0").slice(0,2)).replace(/^0+(?=\d)/,"")+(decimal?"."+decimal:"");
}

export function revisedRate(source:RateSource, id:string, date:string, values:string[], today:string) {
  if(!rateMonths(source,today).includes(date)||values.length!==source.spec.Policy.Rules.length)return "";
  const copy=structuredClone(source.spec);
  copy.From=date+"T00:00:00Z";
  copy.Policy.ID=id;
  let changed=false;
  for(const [i,r] of copy.Policy.Rules.entries()){
    const prior=rateValue(r);
    if(prior===values[i])continue;
    const next=fraction(values[i]);
    if(!prior||!next||next==="0"||r.Type==="target_margin"&&!next.startsWith("0."))return "";
    if(next===fraction(prior))continue;
    if(r.Type==="markup")r.Rate=next;
    else r.Margin=next;
    changed=true;
  }
  return changed?JSON.stringify(copy):"";
}

export async function readRate(api:AdminClient,workspace:string,row:Row,period:string):Promise<RateSource|null>{
  const detail=await api.contract(row.contract);
  if(detail==="missing")return null;
  const c=detail.contract;
  if(row.profile!==c.profile||row.charge.length!==1||row.charge[0].currency!==c.currency||c.id!==row.contract||c.cycle!=="monthly"||c.voided!==false||!detail.terms.some(x=>x.customer===row.customer))return null;
  const reads=pricingReads(api);
  const page=await reads.list("policy")("");
  if(page.next||page.stopped)return null;
  const day=period+"-01";
  let record:Detail|undefined;
  for(const item of page.rows){
    if(item.state!=="approved"||item.from>day||item.to<=day)continue;
    const d=await reads.detail("policy",item.id)();
    if(d.scope?.contract!==row.contract||d.scope.customer!==row.customer)continue;
    if(record||d.id!==item.id||d.kind!=="policy"||d.digest!==item.digest||d.state!=="approved"||
      d.from!==item.from||d.to!==item.to||d.scope.entity!==c.issuer||d.scope.billingProfile!==c.profile||
      d.target?.current!=="matched"||d.target.currency!==c.currency||d.template||d.supersededBy)return null;
    record=d;
  }
  if(!record)return null;
  const {fields}=await api.command("pricing_policy.inspect",record.id,"","",{},{request:attempt().request,key:""});
  if(fields.policy!==record.id||!record.digest||fields.digest!==record.digest||fields.recorded_state!=="approved"||fields.current_target!=="matched")return null;
  const spec=JSON.parse(fields.spec,(_,v)=>{
    if(typeof v==="number"&&!Number.isSafeInteger(v))throw Error();
    return v;
  });
  const s=spec.Scope;
  if(s.Workspace!==workspace||s.Contract!==row.contract||s.Customer!==row.customer||s.Entity!==c.issuer||
    s.BillingProfile!==c.profile||spec.Policy.Currency!==c.currency||spec.From!==record.from+"T00:00:00Z"||
    spec.To!==record.to+"T00:00:00Z"||!spec.Policy.Rules.some(rateValue))return null;
  return {record,spec,period};
}
