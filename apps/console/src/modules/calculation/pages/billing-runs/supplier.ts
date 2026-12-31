import { sumDecimals } from "../claim-history/model";
import type { Explanation } from "./explain-api";

const amount=/^-?(0|[1-9]\d{0,37})(\.\d{1,38})?$/;
const header="period,provider,account,currency,service,amount";
const safe=(text:string)=>!!text.trim()&&!/^[\s]*[=+@-]|[",\u0000-\u001f\u007f]/.test(text);
export function supplierScope(data:Explanation) {
  const {bounds,lines,top,layers,period}=data;
  const [candidate]=top.candidates,[layer]=layers;
  if(data.withheld||bounds.truncated||bounds.accountsTruncated||bounds.candidates!==1||bounds.linesTruncated.length||
    !lines?.totals.complete||lines.next||!lines.items.length||lines.items.length!==lines.totals.count||
    layers.length!==1||!layer||layer.held||top.candidates.length!==1||!candidate||candidate.basis!=="billed"||
    layer.candidate!==candidate.id||layer.currency!==candidate.currency||!amount.test(candidate.cost)||
    !safe(layer.provider)||!safe(layer.account))return null;
  const ids=new Set<string>(),groups=new Map<string,string[]>();
  for(const x of lines.items){
    const service=x.productName||x.service||x.sku;
    if(x.account!==layer.account||x.provider!==layer.provider||x.currency!==candidate.currency||x.candidate!==candidate.id||
      ids.has(x.id)||!amount.test(x.cost)||!safe(service))return null;
    ids.add(x.id);
    const values=groups.get(service)??[];
    values.push(x.cost);groups.set(service,values);
  }
  const rows=Array.from(groups,([service,values])=>({service,cost:sumDecimals(values)}));
  if(sumDecimals(rows.map(x=>x.cost))!==sumDecimals([candidate.cost]))return null;
  const prefix=[period,layer.provider,layer.account,candidate.currency].join(",")+",";
  const template=[header,...rows.map(x=>prefix+x.service+",")].join("\r\n");
  return {rows,prefix,template,currency:candidate.currency,cost:candidate.cost,layer};
}
type Scope=NonNullable<ReturnType<typeof supplierScope>>;
export function matchSupplier(scope:Scope,text:string){
  const rows=text.replace(/^\uFEFF/,"").replace(/\r?\n$/,"").split(/\r?\n/);
  if(rows.shift()!==header||rows.length!==scope.rows.length)return null;
  const values=new Map<string,string>();
  for(const row of rows){
    const fields=row.slice(scope.prefix.length).split(",");
    const [name,value]=fields;
    if(!row.startsWith(scope.prefix)||fields.length!==2||values.has(name)||!amount.test(value))return null;
    values.set(name,value);
  }
  if(scope.rows.some(x=>!values.has(x.service)))return null;
  const results=scope.rows.map(x=>{
    const billed=values.get(x.service)!;
    return {...x,billed,delta:sumDecimals([billed,x.cost.startsWith("-")?x.cost.slice(1):"-"+x.cost])};
  });
  return {results,total:sumDecimals(results.map(x=>x.billed)),delta:sumDecimals(results.map(x=>x.delta))};
}
