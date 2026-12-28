import { request, ServiceError } from "../live-imports/api";
import { validOverview, type OverviewData } from "../../collected-focus/api";

type Line = { Service: string; Amount: string; Currency: string; Total: boolean };
type Summary = { period: string; checked: string; revision: number; rows: number; services: Line[] };
type Response = { classification: "verified-aws-months"; financial_authority: false; months: { period:string; state:string; aws_costs?:Summary }[] };
export type AWSMonth = {period:string; state:"received"|"waiting"|"failed"; costs?:ReturnType<typeof parse>};

function parse(s: Summary) {
  const invalid = new ServiceError("response_invalid", "");
  if (!s || !/^\d{4}-(0[1-9]|1[0-2])$/.test(s.period) ||
      !Number.isFinite(Date.parse(s.checked)) || !Number.isSafeInteger(s.rows) || s.rows < 1 ||
      !Number.isSafeInteger(s.revision) || s.revision < 1 || !Array.isArray(s.services)) throw invalid;
  const total = s.services.find(row => row.Total);
  if (!total || !/^[A-Z]{3}$/.test(total.Currency)) throw invalid;
  const seen = new Set<string>();
  const lines = s.services.map(row => {
    if (typeof row.Service !== "string" || seen.has(row.Service) || row.Currency !== total.Currency ||
        row.Total !== (row.Service === "") || typeof row.Amount !== "string" ||
        !/^-?\d{1,26}(?:\.\d{1,18})?$/.test(row.Amount)) throw invalid;
    seen.add(row.Service);
    const [whole, fraction = ""] = row.Amount.split(".");
    return { name: row.Service, value: BigInt(whole + fraction.padEnd(18, "0")) };
  });
  const services = lines.filter(line => line.name);
  const sum = lines.find(line => !line.name)?.value;
  if (sum === undefined || !services.length || services.reduce((v, line) => v + line.value, 0n) !== sum) throw invalid;
  services.sort((a,b) => a.value === b.value ? a.name.localeCompare(b.name) : a.value > b.value ? -1 : 1);
  return { period: s.period, checked: s.checked, revision: s.revision, rows: s.rows, currency: total.Currency, sum, services };
}

export function parseMonths(d: Response): AWSMonth[] {
  const invalid = new ServiceError("response_invalid", "");
  if (d.classification !== "verified-aws-months" || d.financial_authority !== false || !Array.isArray(d.months) || !d.months.length || d.months.length>14) throw invalid;
  const seen=new Set<string>();
  const first=d.months[0];
  if (first.state!=="received") throw invalid;
  return d.months.map<AWSMonth>(({period,state,aws_costs})=>{
    if (!/^\d{4}-(0[1-9]|1[0-2])$/.test(period) || seen.has(period) || period>first.period) throw invalid;
    seen.add(period);
    if (state==="received" && aws_costs?.period===period && aws_costs.checked===first.aws_costs?.checked) return {period,state,costs:parse(aws_costs)};
    if ((state==="waiting" || state==="failed") && aws_costs===undefined) return {period,state};
    throw invalid;
  }).sort((a,b)=>b.period.localeCompare(a.period));
}

export function comparison(month:AWSMonth, base?:AWSMonth) {
  const current=month.costs, prior=base?.costs;
  if (!current) return {rows:[],delta:undefined};
  const same=prior && prior.currency===current.currency;
  const values=new Map(current.services.map(r=>[r.name,r.value]));
  const before=new Map(prior?.services.map(r=>[r.name,r.value]));
  const rows=Array.from(new Set([...values.keys(),...before.keys()]),name=>{
    const value=values.get(name), previous=before.get(name);
    return {name,value,previous,delta:same && value!==undefined && previous!==undefined ? value-previous : undefined};
  });
  return {rows,delta:same ? current.sum-prior.sum : undefined};
}

export async function loadExplorer(query: URLSearchParams, signal: AbortSignal, ownerCSRF?: string) {
  const data = ownerCSRF === undefined
    ? await request<OverviewData>("?" + query.toString(), signal, {}, "/api/focus-overview")
    : await request<Response>("", signal, {headers:{"X-CSRF-Token":ownerCSRF}}, "/api/owner/months");
  if (ownerCSRF && !("schema" in data) && data.classification === "verified-aws-months" && !query.size) return { aws: parseMonths(data) };
  if (ownerCSRF === undefined && "schema" in data && validOverview(data, query)) return { data };
  throw new ServiceError("response_invalid", "");
}
