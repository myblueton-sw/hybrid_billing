import { reusable } from "./reuse";
import { useEffect, useRef, useState } from "react";
import { useAdminClient } from "../../../../service/context";
import type { Locale } from "../../../../shared/types";
import { readPage, type Detail } from "./adjustments-api";
import { entryLabels, type EntryType } from "./EntryFields";

export type EntryInput = {
  type: EntryType;
  input: string;
  note: string;
  alias: string;
  method: "fixed" | "percent" | "scope";
};
export type HistoryScope = {
  months: string[];
  period: string;
  contract: string;
  customer: string;
  currency: string;
  current?: Detail;
};
export function PreviousEntries({l, history, apply}: {
  l: Locale; history: HistoryScope; apply: (entry: EntryInput) => void;
}) {
  const api = useAdminClient();
  const t = (ko:string,en:string,ar:string) => l==="ko"?ko:l==="ar"?ar:en;
  const {period,months,customer,contract,currency,current} = history;
  const prior = months.filter(m=>m<period).sort().reverse();
  const [month,setMonth] = useState(current?.entries.some(e=>reusable(e)) ? period : prior[0] ?? "");
  const [loaded,setLoaded] = useState<Detail | "loading" | "error" | "empty">("loading");
  const [index,setIndex] = useState("");
  const box = useRef<HTMLDetailsElement>(null);
  const [open,setOpen] = useState(false);
  useEffect(()=>{
    if (!open || !month || month===period) return;
    let live = true;
    async function read(){
      const list=await readPage(api,month,contract,"","");
      if(list.partial || list.next) throw Error();
      const candidates=list.rows.filter(r=>r.customer===customer && r.currency===currency && r.state==="released" && !r.resolution && !r.flags.includes("superseded"));
      if (!candidates.length) return "empty" as const;
      if(candidates.length!==1) throw Error();
      const row=candidates[0];
      const result=await readPage(api,month,contract,"",row.id);
      const d=result.detail;
      if(result.partial || !d || d.customer!==customer || d.contract!==contract || d.currency!==currency ||
        d.period!==month || d.resolution || d.state!=="released" || d.flags.includes("superseded") ||
        d.digest!==row.digest || d.revision!==row.revision) throw Error();
      return d;
    }
    read().then(v=>{if(live)setLoaded(v)},()=>{if(live)setLoaded("error")});
    return ()=>{live=false};
  },[api,open,period,month,contract,customer,currency]);
  const source=month===period?current:loaded;
  const options=typeof source==="object" ? source.entries.map(reusable).filter((v):v is EntryInput=>!!v) : [];
  if (!prior.length && !current?.entries.some(e=>reusable(e))) return null;
  return <details ref={box} className="entry-reuse" onToggle={e=>{
    setOpen(e.currentTarget.open);
    if(!e.currentTarget.open){setLoaded("loading");setIndex("")}
  }}>
    <summary>{t("이전 항목 불러오기","Reuse an item","استخدام بند سابق")}</summary>
    <div>
      <label>{t("청구월","Billing month","شهر الفوترة")}
        <select value={month} onChange={e=>{setMonth(e.target.value);setIndex("");setLoaded("loading")}}>
          {current && <option value={period}>{period} · {t("현재 초안","Current draft","المسودة الحالية")}</option>}
          {prior.map(m=><option key={m}>{m}</option>)}
        </select>
      </label>
      {options.length ? <>
        <label>{t("이전 항목","Previous item","البند السابق")}
          <select value={index} onChange={e=>setIndex(e.target.value)}>
            <option value="">{t("항목 선택","Select an item","اختر بندًا")}</option>
            {options.map((v,i)=><option key={i} value={i}>{i+1}. {v.alias || v.note} · {entryLabels(l)[v.type]} · {v.input ? v.input+(v.method==="fixed"?" "+currency:"%") : "—"}</option>)}
          </select>
        </label>
        {index && month===period && <span role="status">{t("현재 초안의 항목을 복사합니다. 저장하면 새 항목으로 추가됩니다.","Saving this copy adds another item to the current draft.","يؤدي حفظ النسخة إلى إضافة بند آخر إلى المسودة الحالية.")}</span>}
        <button type="button" className="mw-edit" disabled={!index} onClick={()=>{
          if(index && options[Number(index)]) {apply(options[Number(index)]);if(box.current)box.current.open=false}
        }}>{t("입력값 가져오기","Fill in fields","تعبئة الحقول")}</button>
      </> : <span role="status">{source==="loading"?t("조회 중…","Loading…","جارٍ التحميل…"):source==="error"?t("이전 항목을 확인할 수 없습니다.","Unable to verify previous items.","تعذّر التحقق من البنود السابقة."):t("불러올 항목이 없습니다.","No items to reuse.","لا توجد بنود سابقة.")}</span>}
    </div>
  </details>;
}
