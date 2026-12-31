import { useEffect, useState } from "react";
import { useAdminClient, useService } from "../../../../service/context";
import { attempt } from "../../../../service/admin";
import { CommandPanel } from "../../../../shared/preservation/CommandPanel";
import type { Locale } from "../../../../shared/types";
import { preparedOf, proposeValues, suggestedId, type Prepared } from "../../../pricing/pages/billing-setup/model";
import { describe } from "../../../pricing/pages/billing-setup/Propose";
import { rateMonths, rateValue, readRate, revisedRate, type RateSource } from "./monthly-rate";
import type { Row } from "./runs-api";

type Props={l:Locale;row:Row;period:string;dirty:(v:boolean)=>void;done:()=>void};
const today=()=>new Date().toISOString().slice(0,10);

export function MonthlyRate({l,row,period,dirty,done}:Props) {
  const api=useAdminClient();
  const service=useService();
  const workspace=service?.session?.workspace;
  const signedOut=service?.endSession??service?.signOut;
  const t=(ko:string,en:string,ar:string)=>l==="ko"?ko:l==="ar"?ar:en;
  const [source,setSource]=useState<RateSource|null>();
  const [date,setDate]=useState("");
  const [values,setValues]=useState<string[]>([]);
  const [prepared,setPrepared]=useState<Prepared|null>(null);
  const [busy,setBusy]=useState(false);
  const [failed,setFailed]=useState(false);
  const [sent,setSent]=useState("");
  useEffect(()=>{
    let active=true;
    if(workspace)readRate(api,workspace,row,period).then(result=>{
      if(!active)return;
      setSource(result);
      if(result){
        setValues(result.spec.Policy.Rules.map(rateValue));
        setDate(rateMonths(result,today())[0]??"");
      }
    },()=>{if(active)setSource(null)});
    return ()=>{active=false};
  },[api,workspace,row,period]);
  if(sent)return <p role="status">{t("요율 변경 승인 대기","Rate change pending approval","تعديل التعرفة بانتظار الموافقة")} · <bdi>{sent}</bdi></p>;
  if(source===undefined&&workspace)return <p role="status">{t("계약 요율 조회 중…","Loading rates…","جارٍ تحميل التعرفة…")}</p>;
  if(!source||!signedOut)return <p role="alert">{t("수정할 계약 요율을 확인할 수 없습니다. 승인된 요율과 조회 권한을 확인하세요.","Check the approved contract rate and your access.","تحقق من التعرفة المعتمدة وصلاحيات الوصول.")}</p>;
  const dates=rateMonths(source,today());
  if(!dates.length)return <p>{t("계약 요율 기간 안에 변경 가능한 다음 청구월이 없습니다.","No future billing month remains in this rate period.","لا يوجد شهر فوترة لاحق ضمن فترة التعرفة.")}</p>;
  const valid=!!revisedRate(source,"preview",date,values,today());
  const prepare=async()=>{
    const id=suggestedId("policy",new Date());
    const spec=revisedRate(source,id,date,values,today());
    if(!spec||busy)return;
    setBusy(true);setFailed(false);
    try{
      const out=await api.command("pricing_policy.prepare",id,"","",{spec},{request:attempt().request,key:""});
      const result=preparedOf("policy",id,spec,out.fields);
      if(!result||result.target.contract_revision!==String(source.record.target?.contractRevision)||result.target.billing_revision!==String(source.record.target?.billingRevision))throw Error();
      setPrepared(result);
    }catch{setFailed(true)}finally{setBusy(false)}
  };
  return <section className="monthly-rate">
    <p>{t("독립 승인 후 적용월부터 사용합니다. 기존 청구액은 그대로 유지됩니다.","Applies after independent approval from the selected month. Existing charges stay unchanged.","تسري بعد موافقة مستقلة من الشهر المحدد دون تغيير الرسوم السابقة.")}</p>
    <label>{t("적용 시작월 (UTC)","Effective month (UTC)","شهر السريان (UTC)")}
      <select disabled={busy||!!prepared} value={date} onChange={e=>{dirty(true);setDate(e.target.value)}}>{dates.map(d=><option key={d} value={d}>{d.slice(0,7)}</option>)}</select>
    </label>
    {source.spec.Policy.Rules.map((rule,i)=>rateValue(rule)&&<label key={rule.ID}>
      <span><bdi>{rule.Key||t("기본 요율","Default rate","التعرفة الأساسية")}</bdi> · {rule.Type==="markup"?t("원가 가산율","Markup","زيادة التكلفة"):t("목표 마진율","Target margin","هامش الربح المستهدف")}</span>
      <bdi>{rateValue(rule)}%</bdi>
      <input disabled={busy||!!prepared} dir="ltr" inputMode="decimal" value={values[i]} onChange={e=>{dirty(true);setValues(values.map((v,j)=>j===i?e.target.value:v));setFailed(false)}}/> %
    </label>)}
    {failed&&<p role="alert">{t("계약과 적용월을 다시 확인하세요.","Check the contract and effective month.","تحقق من العقد وشهر السريان.")}</p>}
    {prepared?<CommandPanel l={l} api={api} command="pricing_policy.propose" target={prepared.id}
      expected={async()=>String((await api.read("/normalization/runs?limit=1")).revision??"")} proposal
      action={t("요율 승인 요청","Request rate approval","طلب اعتماد التعرفة")}
      refusalTitle={t("요청 실패","Request failed","فشل الطلب")} describe={describe(l)}
      facts={[[t("계약","Contract","العقد"),row.contract]]}
      fixed={proposeValues(prepared,{supersedes:source.record,template:null})}
      onSignedOut={signedOut} onClose={()=>setPrepared(null)} onDone={()=>{dirty(false);setSent(prepared.id)}}/>:
      <div className="ledger-actions">
        <button className="bill-action" type="button" disabled={busy||!valid} onClick={prepare}>{t("변경 검토","Review changes","مراجعة التغييرات")}</button>
        <button type="button" disabled={busy} onClick={done}>{t("취소","Cancel","إلغاء")}</button>
      </div>}
  </section>;
}
