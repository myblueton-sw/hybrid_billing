import { billedScope, type FocusQuery } from "../../../shared/focus-query";
import { useEffect, useState } from "react";
import { useAdminClient } from "../../../service/context";
import type { Locale } from "../../../shared/types";
import { Button } from "../../../shared/controls/Button";
import "./internal-months.css";

type Line = {
  Provider:string; Account:string; Period:string; Currency:string; Amount:string;
  Contract:string; Customer:string; ContractName:string; CustomerName:string; Rows:number; Version:number;
};
type Answer = {
  focusQuery:FocusQuery;
  Sample:boolean; Status:string; Preview:string; Line:Line; History:Line[]; Connections:string[];
  Examples:Record<string,string> | null;
};
const names:Record<string,string> = {aws:"AWS", azure:"Azure", gcp:"Google Cloud", oci:"OCI"};
const label = (l:Locale) => (ko:string,en:string,ar:string) => l==="ko"?ko:l==="ar"?ar:en;

function moneyText(line:Line) {
  const [whole,fraction=""]=line.Amount.split(".");
  return (line.Currency==="USD"?whole+"."+fraction.padEnd(2,"0"):line.Amount)+" "+line.Currency;
}

function Results({l,lines}:{l:Locale;lines:Line[]}) {
  const t=label(l);
  const labels=[t("정산월","Month","الشهر"),t("공급사 · 계정","Provider · Account","المزوّد والحساب"),t("고객 · 계약","Customer · Contract","العميل والعقد"),t("원본 행","Rows","الصفوف"),t("버전","Version","الإصدار"),t("내부 청구액","Internal charge","التكلفة الداخلية")];
  return <div className="im-scroll"><table>
    <thead><tr>{labels.map(h=><th scope="col" key={h}>{h}</th>)}</tr></thead>
    <tbody>{lines.map((r,i)=><tr key={i}>
      <td data-title={labels[0]}><bdi>{r.Period}</bdi></td>
      <td data-title={labels[1]}><span>{names[r.Provider]} <bdi>{r.Account}</bdi></span></td>
      <td data-title={labels[2]}><span><bdi>{r.CustomerName||r.Customer}</bdi><br/><bdi>{r.ContractName||r.Contract}</bdi></span></td>
      <td data-title={labels[3]}>{r.Rows}</td><td data-title={labels[4]}>{r.Version}</td>
      <td data-title={labels[5]}><strong><bdi dir="ltr">{moneyText(r)}</bdi></strong></td>
    </tr>)}</tbody>
  </table></div>;
}

export function InternalMonths({l,history=false,focused=false}:{l:Locale;history?:boolean;focused?:boolean}) {
  const api=useAdminClient(), t=label(l);
  const [data,setData]=useState<Answer>();
  const [mode,setMode]=useState("file");
  const [period,setPeriod]=useState(new Date().toISOString().slice(0,7));
  const [file,setFile]=useState<File>();
  const [busy,setBusy]=useState(false);
  const [status,setStatus]=useState("");
  const [pending,setPending]=useState<{File?:string;Connection?:string;Period?:string}>();
  useEffect(()=>{
    let active=true;
    setData(undefined);setPending(undefined);setFile(undefined);setStatus("");
    api.internalMonths().then(r=>{if(active&&Array.isArray(r.History)){setData(r as Answer);setMode(r.Sample?"demo-azure":"file")}else if(active)setStatus("error")},()=>{if(active)setStatus("error")});
    return ()=>{active=false};
  },[api]);
  const messages:Record<string,string>={
    preview:t("계약 자동 매칭 완료 · 저장 전","Matched · Preview","تمت المطابقة · معاينة"),
    saved:t("내부 청구 내역에 저장했습니다.","Saved to internal charges.","حُفظت التكلفة الداخلية."),
    existing:t("이미 저장한 내역입니다.","Already saved.","محفوظ مسبقًا."),
    unmatched:t("한 달 전체에 유효한 계정 연결과 계약, 통화를 확인하세요.","Check the account link, contract and currency for the whole month.","تحقق من ربط الحساب والعقد والعملة طوال الشهر."),
    ambiguous:t("계약이 여러 개라 배분하지 않았습니다.","Multiple contracts match. No allocation made.","تطابق أكثر من عقد. لم توزّع التكلفة."),
    scope:t("데모에서는 제공된 예시 파일만 사용할 수 있습니다.","Use only the provided examples in demo mode.","استخدم الأمثلة المتاحة فقط في الوضع التجريبي."),
    mixed:t("한 공급사·청구 계정·하위 계정·월·통화의 파일을 선택하세요.","Select a file for one provider, billing account, subaccount, month and currency.","اختر ملفًا لمزوّد وحساب وحساب فرعي وشهر وعملة واحدة."),
    stale:t("자료가 변경됐습니다. 다시 확인하세요.","Data changed. Preview again.","تغيّرت البيانات. أعد المعاينة."),
    waiting:t("검증된 수집 파일이 없습니다. 연결 상태를 확인하세요.","No verified delivery. Check the connection.","لا يوجد ملف متحقق منه. تحقق من الاتصال."),
    invalid:t("CSV 형식, 금액, 월 시작·종료 시각을 확인하세요.","Check CSV format, costs and month boundaries.","تحقق من صيغة الملف والتكاليف وحدود الشهر."),
    columns:t("필수 열을 확인하세요.","Check the required columns.","تحقق من الأعمدة المطلوبة."),
    error:t("정산 내역을 처리하지 못했습니다. 접근 권한과 연결을 확인하세요.","Check access and connectivity.","تحقق من صلاحيات الوصول والاتصال."),
    large:t("900KB 이하 CSV를 선택하세요.","Select a CSV up to 900 KB.","اختر ملف CSV حتى 900 كيلوبايت.")
  };
  const reset=()=>{setPending(undefined);setStatus("")};
  async function run(save=false) {
    if(!data||busy)return;
    setBusy(true);
    if(!save)reset();
    try{
      if(!save&&mode==="file"&&file&&file.size>900000){setStatus("large");return}
      const input=save?pending:mode==="file"?{File:await file?.text()}:mode.startsWith("demo-")?{File:data.Examples?.[mode.slice(5)]}:{Connection:mode,Period:period};
      if(!input||(!input.File&&!input.Connection)){setStatus("invalid");return}
      const next=await api.internalMonths({...input,Preview:save?data.Preview:""}) as Answer;
      if(!Array.isArray(next.History))throw Error();
      if(["preview","saved","existing"].includes(next.Status)){
        const line=next.Line;
        const part=billedScope(next.focusQuery,"supplier",line.Rows,line.Currency,line.Period);
        if(!part||part.sum!==line.Amount||part.groups.length!==1||part.groups[0].key[0]!==line.Provider)throw Error();
        next.Line={...line,Amount:part.sum,Rows:part.matched};
      }
      setData(next);setStatus(next.Status);setPending(next.Status==="preview"?input:undefined);
    }catch{setStatus("error");setPending(undefined)}
    finally{setBusy(false)}
  }
  if(!data) return !history&&status==="error"?<p role="status">FOCUS · {messages.error}</p>:focused?<p role="status">{t("정산 내역을 불러오는 중…","Loading settlements…","جارٍ تحميل التسويات…")}</p>:null;
  if(history&&!data.History.length)return null;
  const title=t("내부 청구 내역","Internal charges","التكاليف الداخلية");
  const saved=<><p>{t("최근 100건 · 월별 최신 버전만 표시합니다. 고객에게 발행되지 않습니다.","Latest 100 monthly records, current versions only. No invoice is issued.","أحدث 100 سجل شهري بالإصدار الحالي فقط. لا تصدر فواتير.")}</p><Results l={l} lines={data.History}/></>;
  if(history)return <details className="im-panel"><summary>{title} ({data.History.length})</summary>{saved}</details>;
  const Wrapper = focused ? "section" : "details";
  const Heading = focused ? "h2" : "summary";
  return <Wrapper className="im-panel cloud-rest">
    <Heading>FOCUS · {t("월 정산","Monthly settlement","التسوية الشهرية")}</Heading>
    <p>{data.Sample?t("데모 예시를 선택해 계약 자동 매칭과 저장을 확인하세요. 실제 파일은 사용하지 마세요.","Use demo examples only to check contract matching and saving.","استخدم الأمثلة التجريبية فقط لمطابقة العقود والحفظ."):t("AWS 수집분을 선택하거나 Azure, Google Cloud, OCI의 월 누적 CSV를 가져오세요.","Choose an AWS delivery or import a monthly Azure, Google Cloud or OCI CSV.","اختر بيانات AWS أو ملف CSV شهريًا من Azure أو Google Cloud أو OCI.")}</p>
    <form onSubmit={e=>{e.preventDefault();void run()}}>
      <label>{t("수집 원본","Source","المصدر")}<select disabled={busy} value={mode} onChange={e=>{reset();setFile(undefined);setMode(e.target.value)}}>
        <option value="file">Azure · Google Cloud · OCI (CSV)</option>
        {Object.keys(data.Examples??{}).map(k=><option key={k} value={"demo-"+k}>{names[k]} · {t("예시","Example","مثال")}</option>)}
        {data.Connections.map(id=><option key={id} value={id}>AWS · {id}</option>)}
      </select></label>
      {mode==="file"?<label>FOCUS CSV · UTF-8<input type="file" accept=".csv,text/csv" disabled={busy} required onChange={e=>{reset();setFile(e.target.files?.[0])}}/></label>
      :mode.startsWith("demo-")?<a download={mode+".csv"} href={"data:text/csv;charset=utf-8,"+encodeURIComponent(data.Examples?.[mode.slice(5)]??"")}>{t("예시 CSV 다운로드","Download example","تنزيل المثال")}</a>
      :<label>{t("정산월","Month","الشهر")}<input type="month" value={period} required disabled={busy} onChange={e=>{reset();setPeriod(e.target.value)}}/></label>}
      <Button type="submit" busy={busy} variant={pending?"secondary":"primary"}>{t("계약 확인","Preview match","معاينة المطابقة")}</Button>
    </form>
    {mode==="file"&&<details><summary>{t("CSV 필수 열","Required CSV columns","أعمدة CSV المطلوبة")} · 900 KB</summary><p dir="ltr">ProviderName, BillingAccountId, SubAccountId, BillingPeriodStart, BillingPeriodEnd, BillingCurrency, BilledCost</p></details>}
    <p role="status">{messages[status]}</p>
    {pending&&<><Results l={l} lines={[data.Line]}/><Button busy={busy} variant="primary" onClick={()=>void run(true)}>{data.Line.Version>1?t("새 버전 저장","Save new version","حفظ إصدار جديد"):t("정산 저장","Save settlement","حفظ التسوية")}</Button></>}
    {data.History.length>0&&<><h3>{title}</h3>{saved}</>}
  </Wrapper>
}
