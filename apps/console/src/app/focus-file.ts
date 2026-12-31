import { billedScope, coefficient, type FocusQuery } from "../shared/focus-query";
export type FileMonth={period:string;sum:bigint;rows:number;services:Map<string,bigint>;counts:Map<string,number>};
export type FileSource={provider:string;serviceProvider:boolean;suffix:string;currency:string;months:FileMonth[]};
export type FileView={search?:string;collected?:string;checked?:string;sources:FileSource[];selection:number;period:string};

function invalid():never {throw new Error("invalid_focus_file");}

function* records(input:string) {
  let fields:string[]=[],value="",quoted=false,closed=false;
  for(let i=0;i<=input.length;i++){
    const c=input[i]??"\n";
    if(quoted){
      if(c!=='"')value+=c;
      else if(input[i+1]==='"'){value+='"';i++;}
      else {quoted=false;closed=true;}
    }else if(c==="," || c==="\n" || c==="\r"){
      if(fields.length>1024)invalid();
      fields.push(value);
      value="";
      closed=false;
      if(c!==","){
        if(fields.length>1 || fields[0])yield fields;
        fields=[];
        if(c==="\r"&&input[i+1]==="\n")i++;
      }
    }else if(closed)invalid();
    else if(c==='"'){if(value)invalid();quoted=true;}
    else value+=c;
    if(value.length>65536)invalid();
  }
  if(quoted)invalid();
}

function monthBoundary(raw:string) {
  const match=/^([1-9]\d{3}-(?:0[1-9]|1[0-2]))-01(?:[T ]00:00:00(?:\.0+)?(?:Z|\+00:00)?)?$/.exec(raw);
  return match?.[1]??invalid();
}

export function readFocus(input:string):FileView {
  const rows=records(input.replace(/^\uFEFF/,""));
  const header=rows.next().value;
  if(!header || new Set(header).size!==header.length)invalid();
  const serviceProvider=!header.includes("ProviderName");
  const indexes=[serviceProvider?"ServiceProviderName":"ProviderName","BillingAccountId","BillingCurrency","ServiceName","BillingPeriodStart","BillingPeriodEnd","BilledCost"].map(k=>header.indexOf(k));
  if(indexes.includes(-1))invalid();
  const groups=new Map<string,FileSource>();
  const buckets=new Map<string,FileMonth>();
  let services=0;
  for(const row of rows){
    if(row.length!==header.length)invalid();
    const [provider,account,currency,service,start,end,amount]=indexes.map(i=>row[i]);
    if([provider,account,service].some(x=>!x || x!==x.trim() || x.length>512 || /[\u0000-\u001f\u202a-\u202e\u2066-\u2069]/.test(x)))invalid();
    if(!/^[A-Z]{3}$/.test(currency)||! /^-?\d{1,26}(?:\.\d{1,18})?$/.test(amount))invalid();
    const period=monthBoundary(start);
    const next=new Date(period+"-01T00:00:00Z");
    next.setUTCMonth(next.getUTCMonth()+1);
    if(monthBoundary(end)!==next.toISOString().slice(0,7))invalid();
    const value=coefficient(amount);
    const key=JSON.stringify([provider,account,currency]);
    let group=groups.get(key);
    if(!group){
      if(groups.size>=1000)invalid();
      group={provider,serviceProvider,currency,suffix:account.length>4?account.slice(-4):"",months:[]};
      groups.set(key,group);
    }
    let bucket=buckets.get(key+period);
    if(!bucket){
      if(buckets.size>=10000)invalid();
      bucket={period,sum:0n,rows:0,services:new Map(),counts:new Map()};
      buckets.set(key+period,bucket);
      group.months.push(bucket);
    }
    if(!bucket.services.has(service) && ++services>50000)invalid();
    bucket.services.set(service,(bucket.services.get(service)??0n)+value);
    bucket.counts.set(service,(bucket.counts.get(service)??0)+1);
    bucket.sum+=value;
    bucket.rows++;
  }
  if(!groups.size)invalid();
  const sources=[...groups.values()];
  for(const source of sources)source.months.sort((a,b)=>b.period.localeCompare(a.period));
  return {sources,selection:0,period:sources[0].months[0].period};
}

export async function openFocus(file:File){
  const max=32*1024*1024;
  if(file.size>max)invalid();
  const stream=file.name.toLowerCase().endsWith(".gz")?file.stream().pipeThrough(new DecompressionStream("gzip")):file.stream();
  const decoder=new TextDecoder("utf-8",{fatal:true});
  const reader=stream.getReader();
  let input="",length=0;
  try{
    while(true){
      const {value,done}=await reader.read();
      if(done)break;
      length+=value.length;
      if(length>max)invalid();
      input+=decoder.decode(value,{stream:true});
    }
    return readFocus(input+decoder.decode());
  }finally{await reader.cancel();}
}

function fileTotal(value: bigint, count: number) {
  const digits = String(value < 0n ? -value : value).padStart(19,"0");
  const sum = (value < 0n ? "-" : "") + digits.slice(0,-18) + "." + digits.slice(-18);
  return { sum, known: count, matched: count, coverage: "complete" as const };
}

export function queryFileMonth(month: FileMonth, currency: string, search: string) {
  const needle = search.trim().toLowerCase();
  const lines = [...month.services].filter(([name]) => name.toLowerCase().includes(needle))
    .sort((a,b) => a[1] === b[1] ? a[0].localeCompare(b[0]) : a[1] > b[1] ? -1 : 1);
  const groups = lines.map(([name, value]) => ({
    key: [name] as [string], ...fileTotal(value, month.counts.get(name)!)
  }));
  const rows = groups.reduce((n,g) => n+g.matched, 0);
  const sum = lines.reduce((n,g) => n+g[1], 0n);
  if (!needle && (sum !== month.sum || rows !== month.rows)) invalid();
  const total = fileTotal(sum, rows);
  const result: FocusQuery = {
    measure: "BilledCost", matched: rows,
    partitions: rows ? [{
      ...total, unit: currency, kind: "supplier", additive: true, groups,
      buckets: [{...total, start: month.period}]
    }] : []
  };
  const p = billedScope(result, "supplier", rows, currency, month.period);
  return { lines, rows: result.matched, sum: p ? coefficient(p.sum!) : 0n };
}
