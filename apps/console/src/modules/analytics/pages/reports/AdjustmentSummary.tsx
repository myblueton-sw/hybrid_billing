import { PeriodPicker } from "../../../../shared/controls/PeriodPicker";
import { useEffect, useState } from "react";
import type { Locale } from "../../../../shared/types";
import { loadRunRows, type Reader, type RunRead } from "../../../issuance/pages/invoices/api";
import { Amount } from "../../../calculation/pages/billing-runs/RunParts";
import { chargeDifference } from "../../../calculation/pages/billing-runs/explain-model";
import { sumDecimals } from "../../../calculation/pages/claim-history/model";
import type { Figures, Report } from "./api";

export function comparison(read: RunRead, figures: Figures, customer: string) {
  if (read.kind !== "loaded" || read.partial || read.rows.length !== read.run.customers) return [];
  const rows = read.rows.filter(r => (!customer || customer === r.customer) && r.status !== "waived" && r.candidates.length);
  const candidates = rows.flatMap(r => r.candidates);
  if (!candidates.length || candidates.length !== figures.candidates || new Set(candidates.map(c=>c.id)).size !== candidates.length ||
      rows.some(r=>r.adjustmentBlocked || !r.adjusted?.length)) return [];
  const currencies = new Set(candidates.map(c=>c.currency));
  if (currencies.size !== figures.margin.length || rows.some(r=>r.adjusted?.some(m=>!currencies.has(m.currency)))) return [];
  const lines = Array.from(currencies).flatMap(currency=>{
    const entries = figures.margin.filter(m=>m.currency===currency);
    const parts = rows.filter(r=>r.candidates.some(c=>c.currency===currency));
    if (entries.length!==1 || entries[0].absent || !entries[0].charge ||
        parts.some(r=>r.adjusted?.filter(m=>m.currency===currency).length!==1)) return [];
    const before = entries[0].charge;
    const inputs = candidates.filter(c=>c.currency===currency);
    if (inputs.some(c=>c.basis!==entries[0].costBasis) || !/^0(?:\.0+)?$/.test(chargeDifference(sumDecimals(inputs.map(c=>c.total)),before)??"")) return [];
    const after = sumDecimals(parts.flatMap(r=>r.adjusted!.filter(m=>m.currency===currency).map(m=>m.amount)));
    const delta = chargeDifference(after,before);
    return delta===null ? [] : [{currency,before,delta,after}];
  });
  return lines.length===currencies.size ? lines : [];
}

export function AdjustmentSummary({reader,report,customer,l}:{reader:Reader;report:Report;customer:string;l:Locale}) {
  const months = report.months.filter(m=>m.state==="final" || m.state==="provisional").map(m=>m.period).sort().reverse();
  const [chosen,setChosen] = useState("");
  const period = chosen || months[0];
  const [result,setResult] = useState<{reader:Reader;report:Report;customer:string;period:string;read:RunRead}>();
  useEffect(()=>{
    if (!period) return;
    let live=true;
    loadRunRows(reader,period).then(read=>{if(live)setResult({reader,report,customer,period,read});});
    return ()=>{live=false;};
  },[period,reader,report,customer]);
  if (!period) return null;
  const t=(ko:string,en:string,ar:string)=>l==="ko"?ko:l==="ar"?ar:en;
  const figures=report.rows.find(r=>r.key===period)?.figures;
  const current=result?.period===period && result.reader===reader && result.report===report && result.customer===customer;
  const lines=current && figures ? result.read.kind==="loaded" && result.read.run.period===period ? comparison(result.read,figures,customer) : [] : [];
  return <section className="r01-adjustments">
    <div className="r01-adjustment-heading"><h3>{t("승인 조정 반영 전후 · 세전","Before and after approved adjustments · Before tax","قبل التسويات المعتمدة وبعدها · قبل الضريبة")}</h3> {months.length===1?<bdi>{period}</bdi>:<PeriodPicker l={l} label={t("청구월","Billing month","شهر الفوترة")} value={period} periods={months} onChange={setChosen}/>}</div>
    {lines.length ? lines.map(({currency,before,delta,after})=><dl key={currency}>
      {[t("조정 전","Before adjustments","قبل التسويات"),t("승인된 조정","Approved adjustments","التسويات المعتمدة"),t("조정 후","After adjustments","بعد التسويات")].map((label,i)=><div key={label}><dt>{label}</dt><dd><Amount amount={[before,delta,after][i]} currency={currency} exact={false}/></dd></div>)}
    </dl>) : <p role="status">{!current?t("금액 확인 중…","Checking amounts…","جارٍ التحقق من المبالغ…"):t("비교할 금액을 확인할 수 없습니다. 월별 청구에서 내역을 확인하세요.","Comparison unavailable. Check monthly billing.","تعذرت المقارنة. راجع الفوترة الشهرية.")}</p>}
  </section>;
}
