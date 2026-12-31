import { FilePicker, FileIcon } from "../../../../shared/controls/FilePicker";
import { useId,useRef,useState } from "react";
import type { Locale } from "../../../../shared/types";
import type { Explanation } from "./explain-api";
import { Amount } from "./RunParts";
import { matchSupplier,supplierScope } from "./supplier";
import { chargeDifference } from "./explain-model";

export function SupplierCompare({data,l}:{data:Explanation;l:Locale}){
  const scope=supplierScope(data);
  const t=(ko:string,en:string,ar:string)=>l==="ko"?ko:l==="ar"?ar:en;
  const [exact,setExact]=useState(false);
  const [filename,setFilename]=useState("");
  const [manual,setManual]=useState("");
  const [result,setResult]=useState<ReturnType<typeof matchSupplier>|"error"|"loading">(null);
  const hint=useId();
  const seq=useRef(0);
  if(!scope)return <p role="status">{t("단일 계정의 같은 통화로 된 원천 청구 비용 전체가 필요합니다. 청구 내역에서 남은 항목을 불러오세요.","Load all billed costs for one account and currency in Charges.","حمّل جميع التكاليف المفوترة لحساب واحد وعملة واحدة من الرسوم.")}</p>;
  const fmt=(value:string)=><Amount currency={scope.currency} amount={value} exact={exact}/>;
  const matched=typeof result==="object"?result:null;
  const diff=matched?.delta??(manual?chargeDifference(manual,scope.cost):null);
  return <section className="supplier-match">
    <p><bdi>{scope.layer.providerName||scope.layer.provider}</bdi> · <bdi>{scope.layer.account}</bdi> · {data.period} · {scope.currency}</p>
    <div className="ledger-actions">
      <label>{t("공급사 인보이스 합계","Supplier invoice total","إجمالي فاتورة المورد")}
        <input dir="ltr" inputMode="decimal" value={manual} maxLength={78} onChange={e=>{seq.current++;setResult(null);setFilename("");setManual(e.target.value)}}/>
      </label>
      <label>{t("CSV로 대조","Compare CSV","مقارنة ملف CSV")}
        <FilePicker locale={l} filename={filename} aria-invalid={result==="error"||undefined} aria-describedby={result==="error"?hint+"-error":hint} accept=".csv,text/csv" onChange={async e=>{
          const file=e.target.files?.[0]; if(!file)return;
          e.target.value="";
          const current=++seq.current;
          setFilename(file.name);setManual("");setResult("loading");
          try{
            if(file.size>1000000)throw Error();
            const text=new TextDecoder("utf-8",{fatal:true}).decode(await file.arrayBuffer());
            if(current===seq.current)setResult(matchSupplier(scope,text)??"error");
          }catch{if(current===seq.current)setResult("error")}
        }}/>
      </label>
      <a download={data.period+"-supplier.csv"} href={"data:text/csv;charset=utf-8,"+encodeURIComponent(scope.template)}><FileIcon download/>{t("CSV 양식 받기","Download CSV template","تنزيل قالب CSV")}</a>
    </div>
    {result==="error"&&<p id={hint+"-error"} role="alert">{t("파일 크기, 열 순서, 계정, 서비스 누락·중복 및 금액을 확인하세요.","Check file size, columns, scope, duplicate or missing services and amounts.","تحقق من الحجم والأعمدة والحساب والخدمات المفقودة أو المكررة والمبالغ.")}</p>}
    <p id={hint}>{t("합계를 입력하거나 CSV의 amount 열에 같은 세금 기준의 금액을 넣으세요. 브라우저에서만 대조하며 고객 청구액은 바뀌지 않습니다. UTF-8 · 최대 1 MB","Fill amount on the same tax basis. UTF-8, up to 1 MB. Local comparison only, no change to charges.","أدخل المبالغ على نفس الأساس الضريبي في عمود amount. ملف UTF-8 حتى 1 MB. المقارنة محلية ولا تغيّر الرسوم.")}</p>
    {result==="loading"&&<p role="status">{t("비교 중…","Comparing…","جارٍ المقارنة…")}</p>}
    <label className="supplier-precision"><input type="checkbox" checked={exact} onChange={e=>setExact(e.target.checked)}/> {t("원본 자릿수 보기","Show full precision","عرض الدقة الكاملة")}</label>
    <div className="ledger-actions" aria-live="polite">
      <span>{t("원천 비용","Billed cost","التكلفة المفوترة")} {fmt(scope.cost)}</span>
      {matched&&<span>{t("공급사 합계","Supplier total","إجمالي المورد")} {fmt(matched.total)}</span>}
      <strong>{t("차액","Difference","الفرق")} {diff!==null?<Amount currency={scope.currency} amount={diff} exact/>:manual?t("금액 확인","Check amount","تحقق من المبلغ"):"—"}</strong>
      {matched&&<span>{t("불일치 서비스","Unmatched totals","خدمات مختلفة")} {matched.results.filter(x=>x.delta!=="0").length}</span>}
    </div>
    {matched&&<div className="ledger-scroll"><table><thead><tr>
      <th>{t("서비스","Service","الخدمة")}</th><th>{t("원천 비용","Billed cost","التكلفة المفوترة")}</th><th>{t("공급사 청구액","Supplier charge","رسوم المورد")}</th><th>{t("차액","Difference","الفرق")}</th>
    </tr></thead><tbody>{matched.results.map(x=><tr key={x.service}><th scope="row"><bdi>{x.service}</bdi></th><td>{fmt(x.cost)}</td><td>{fmt(x.billed)}</td><td><Amount currency={scope.currency} amount={x.delta} exact/></td></tr>)}</tbody></table></div>}
  </section>
}
