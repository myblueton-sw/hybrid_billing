import { useEffect, useState } from "react";
import { useAdminClient } from "../../../../service/context";
import type { Locale } from "../../../../shared/types";
import { loadRunRows, type RunRead } from "../invoices/api";
import { chargeDifference } from "../../../calculation/pages/billing-runs/explain-model";
import { moneyText } from "../../../calculation/pages/billing-runs/runs-model";
import type { ApprovalRecord } from "./contract";

const eligible=(r:ApprovalRecord)=>r.kind==="billing_result" && r.status==="pending" && !!r.target.period && r.origin!=="sample";

export function useRiskReads(records:readonly ApprovalRecord[]) {
  const api=useAdminClient();
  const [data,setData]=useState<{api:typeof api;records:typeof records;months:Map<string,RunRead>}>();
  useEffect(()=>{
    let current=true;
    const periods=[...new Set(records.filter(eligible).map(r=>r.target.period!))].slice(0,3);
    if (!periods.length) return;
    Promise.all(periods.map(async period=>[period,await loadRunRows(api,period)] as const)).then(entries=>{
      if (current) setData({api,records,months:new Map(entries)});
    });
    return ()=>{current=false;};
  },[records,api]);
  return data?.api===api && data.records===records ? data.months : undefined;
}

export function marginFor(r:ApprovalRecord,read?:RunRead) {
  if (read?.kind!=="loaded" || read.partial || read.run.period!==r.target.period || read.rows.length!==read.run.customers) return;
  const matches=read.rows.filter(row=>row.candidates.some(c=>c.approval===r.id));
  const row=matches[0];
  if (matches.length!==1 || row.candidates.length!==1 || row.adjustmentBlocked || row.margin.length!==1 ||
      (r.target.customer && row.customer!==r.target.customer)) return;
  const [candidate]=row.candidates,[margin]=row.margin;
  if (candidate.approvalState!=="pending" || margin.absent || !margin.margin || margin.currency!==candidate.currency || margin.basis!==candidate.basis ||
      !r.amounts.some(a=>a.currency===candidate.currency && a.candidate && /^0(?:\.0+)?$/.test(chargeDifference(a.candidate,candidate.total)??""))) return;
  return margin;
}

export function MarginRisk({l,r,months}:{l:Locale;r:ApprovalRecord;months?:Map<string,RunRead>}) {
  if (!eligible(r)) return null;
  const m=marginFor(r,months?.get(r.target.period!));
  if (!m) return <span className="b09-meta">{!months ? "…" : l==="ko"?"마진 미확인":l==="ar"?"الهامش غير متحقق منه":"Margin unverified"}</span>;
  if (!m.margin.startsWith("-") || !/[1-9]/.test(m.margin)) return null;
  return <strong style={{color:"var(--text-danger, #a52b23)",whiteSpace:"normal"}}>{l==="ko"?"역마진":l==="ar"?"هامش سالب":"Negative margin"} <bdi dir="ltr">{moneyText(m.margin,m.currency,false)}</bdi></strong>;
}
