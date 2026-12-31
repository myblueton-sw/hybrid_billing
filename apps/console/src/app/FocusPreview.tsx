import { analysisTitle } from "./owner-book";
import { useEffect,useRef,useState } from "react";
import { text as t } from "../shared/copy";
import type { Locale } from "../shared/types";
import { Button } from "../shared/controls/Button";
import { Money } from "../modules/sources/pages/cost-explorer/Sum";
import { openFocus,queryFileMonth,type FileView } from "./focus-file";

type PreviewProps={l:Locale;view?:FileView;update:(next?:FileView)=>void};

export function FocusPicker({l,update,view}:PreviewProps) {
  const [status,setStatus]=useState("");
  const run=useRef(0);
  useEffect(()=>()=>{run.current++},[]);
  return <div className="file-picker">
    <label>{t(l,"Open FOCUS cost file","FOCUS 비용 파일 열기","فتح ملف تكاليف FOCUS")}
      <input type="file" accept=".csv,.gz" onChange={async e=>{
        const file=e.currentTarget.files?.[0];
        if(!file)return;
        const turn=++run.current;
        e.currentTarget.value="";
        update();
        setStatus("loading");
        try{
          const next=await openFocus(file);
          if(turn!==run.current)return;
          update(next);
          setStatus("");
        }catch{if(turn===run.current)setStatus("error");}
      }}/>
    </label>
    <p>{t(l,"CSV or CSV.gz · up to 32 MiB uncompressed. Read in this tab only. A new file replaces the previous preview.","CSV 또는 CSV.gz · 압축 해제 후 최대 32 MiB. 이 탭에서만 읽으며 새 파일을 열면 이전 미리보기가 사라집니다.","CSV أو CSV.gz حتى 32 MiB بعد فك الضغط. يُقرأ في هذا التبويب فقط ويحل محل المعاينة السابقة.")}</p>
    <details open={status==="error"}><summary>{t(l,"Required columns","필수 열과 형식","الأعمدة المطلوبة")}</summary>
      <p dir="ltr">UTF-8 · ProviderName / ServiceProviderName · BillingAccountId · ServiceName · BillingCurrency · BilledCost · BillingPeriodStart · BillingPeriodEnd</p>
      <p>{t(l,"Use monthly periods from the first day to the first day of the next month at midnight UTC.","청구 기간은 UTC 기준 매월 1일 0시부터 다음 달 1일 0시까지입니다.","الفترة من بداية الشهر حتى بداية الشهر التالي بتوقيت UTC.")}</p>
    </details>
    {status==="loading"&&<p role="status">{t(l,"Reading file…","파일을 읽고 있습니다.","جارٍ قراءة الملف…")}</p>}
    {status==="error"&&<p role="alert">{t(l,"Cannot read file. Check size, columns, months and costs.","파일을 읽지 못했습니다. 용량, 필수 열, 청구 기간과 금액 형식을 확인하세요.","تعذرت قراءة الملف. تحقق من الحجم والأعمدة والفترات والتكاليف.")}</p>}
    {view&&<>
      <p role="status">{t(l,"Provider, account and currency groups","공급사·계정·통화별 그룹","مجموعات المزوّد والحساب والعملة")} · {view.sources.length}</p>
      <div className="private-home-actions">
        <a href={"#/source-data?lang="+l}>{t(l,"Cost explorer","비용 탐색기","مستكشف التكاليف")}</a>
        <a href={"#/reports?lang="+l}>{analysisTitle(l)}</a>
      </div>
    </>}
  </div>;
}

export function FocusPreview({l,view,update,id}:PreviewProps&{view:FileView;id:string}) {
  const q=view.search??"";
  const setQ=(search:string)=>update({...view,search});
  const group=view.sources[view.selection];
  const m=group.months.find(x=>x.period===view.period)!;
  const monthly=id==="S03"||id==="R01";
  const money=(value:bigint)=><Money locale={l} currency={group.currency} value={String(value)}/>;
  const analysis=id==="R01";
  const search=id==="S04"||analysis;
  const {lines,rows,sum}=queryFileMonth(m,group.currency,search?q:"");
  const periods=monthly?group.months.map(x=>({period:x.period,...queryFileMonth(x,group.currency,analysis?q:"")})):[];
  const periodLabel=t(l,"Billing month","청구 월","شهر الفوترة");
  const service=t(l,"Service","서비스","الخدمة");
  const rowLabel=view.collected?t(l,"Service groups","서비스 그룹","مجموعات الخدمات"):t(l,"Rows","행 수","الصفوف");
  const [limit,setLimit]=useState(50);
  return <section className="owner-sheet personal-statement">
    <header>
      <h2>{view.collected||t(l,"FOCUS file preview","FOCUS 파일 미리보기","معاينة ملف FOCUS")}</h2>
      <Button onClick={()=>update()}>{view.collected?t(l,"Return to primary account","기본 계정 보기","الحساب الأساسي"):t(l,"Close file preview","파일 미리보기 닫기","إغلاق المعاينة")}</Button>
    </header>
    <p>{view.collected?t(l,"Collected at","수집 시각","وقت الجمع")+" "+view.checked:t(l,"File totals only. Completeness is unknown. Not saved or included in invoicing.","현재 파일에 있는 행만 합산했습니다. 전체 기간의 누락 여부는 확인되지 않았습니다. 저장이나 청구에 반영되지 않습니다.","الإجمالي لصفوف الملف فقط. الاكتمال غير مؤكد. لا تُحفظ البيانات ولا تُستخدم للفوترة.")}</p>
    <div className="file-scope">
      <label>{group.serviceProvider?t(l,"Service provider · account · currency","서비스 공급사 · 계정 · 통화","مقدم الخدمة والحساب والعملة"):t(l,"Provider · account · currency","공급사 · 계정 · 통화","المزوّد والحساب والعملة")}
        <select value={view.selection} onChange={e=>{
          const selection=Number(e.target.value);
          setLimit(50);
          const months=view.sources[selection].months;
          update({...view,selection,search:"",period:months.find(x=>x.period===view.period)?.period??months[0].period});
        }}>{view.sources.map((s,i)=><option key={i} value={i}>{i+1}. {s.provider} · ••••{s.suffix} · {s.currency}</option>)}</select>
      </label>
      {!monthly&&<label>{periodLabel}<select value={m.period} onChange={e=>{setLimit(50);update({...view,period:e.target.value});}}>
        {group.months.map(x=><option key={x.period}>{x.period}</option>)}
      </select></label>}
      {search&&<label>{t(l,"Search services","서비스 검색","بحث الخدمات")}<input type="search" value={q} onChange={e=>{setQ(e.target.value);setLimit(50);}}/></label>}
    </div>
    {!monthly&&<div className="statement-summary">
      <div><h2><bdi>{group.provider}</bdi> · <bdi>{m.period}</bdi></h2><p>{rowLabel} {rows} · {service} {lines.length}</p></div>
      <strong className="owner-amount">{money(sum)}</strong>
    </div>}
    <table>
      <thead><tr><th scope="col">{monthly?periodLabel:service}</th>{monthly&&<th scope="col">{rowLabel}</th>}<th scope="col">{t(l,"Billed cost","청구 비용","التكلفة المفوترة")}</th></tr></thead>
      <tbody>{monthly?periods.filter(x=>x.rows>0).map(x=><tr key={x.period}><th scope="row"><a href={(analysis?"#/source-data?lang=":"#/invoices?lang=")+l} onClick={()=>update({...view,period:x.period})}>{x.period}</a></th><td>{x.rows}</td><td>{money(x.sum)}</td></tr>):
        lines.slice(0,limit).map(([name,value])=><tr key={name}><th scope="row"><bdi>{name}</bdi></th><td>{money(value)}</td></tr>)}</tbody>
    </table>
    {(monthly?!periods.some(x=>x.rows>0):!lines.length)&&<p role="status">{t(l,"No matching services","검색 결과가 없습니다.","لا توجد خدمات مطابقة")}</p>}
    {!monthly&&lines.length>limit&&<Button onClick={()=>setLimit(limit+50)}>{t(l,"Show more","더 보기","عرض المزيد")}</Button>}
    <div className="private-home-actions">
      <a href={"#/onboarding?lang="+l}>{view.collected?t(l,"Change account","계정 변경","تغيير الحساب"):t(l,"Open another file","다른 파일 열기","فتح ملف آخر")}</a>
      {id!=="R01"&&<a href={"#/reports?lang="+l}>{analysisTitle(l)}</a>}
    </div>
  </section>;
}
