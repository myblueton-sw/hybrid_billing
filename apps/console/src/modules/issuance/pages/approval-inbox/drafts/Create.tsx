import { Conditions } from "./Conditions";
import { useEffect,useId,useState } from "react";
import type { Locale } from "../../../../../shared/types";
import { t } from "../copy";
import { rationaleValid } from "../documents/packet";
import type { DraftBinding } from "./use-drafts";
import { DraftError,fixedMoney } from "./contract";
import { DraftFeedback } from "./display";
import { submissionIntent } from "./intents";
import { Button } from "../../../../../shared/controls/Button";
export function CreateDraft({contract,setup,locale:l,binding,request,digest,onDirty,onOpen,onCreated}:{onCreated?:()=>void;contract?:string;setup?:(terms:boolean)=>void;locale:Locale;binding:DraftBinding;request:string;digest:string;onDirty:(dirty:boolean)=>void;onOpen:(draft:string)=>void}) {
 const {store,state,session}=binding,current=state.context.value,c=current?.final_request===request&&current.final_digest===digest?current:undefined;
 const [language,setLanguage]=useState(""),[rationale,setRationale]=useState(""),[error,setError]=useState<string>();const input=useId();
 useEffect(()=>{onDirty(!!language||!!rationale);return()=>onDirty(false);},[language,rationale,onDirty]);

 async function submit(){
  if(!c||!store||!session||binding.unresolved)return;
  try{const intent=submissionIntent(session,c,language,rationale);await store.execute(intent);if(store.snapshot().entries.find(e=>e.intent.attempt.key===intent.attempt.key)?.phase==="recorded"){setLanguage("");setRationale("");onCreated?.();}}catch(e){setError(e instanceof DraftError?e.code:"service_unavailable");}
 }
 return <section className="b09-drafts b09-draft-actions b09-draft-create"><h3>{t(l,"Create an issuance draft","발행 초안 생성","إنشاء مسودة إصدار")}</h3><p>{t(l,"Uses the selected approved final amount and its applicable configuration. Amounts and source references are carried over automatically.","선택한 승인 완료 최종 금액과 적용 설정을 사용합니다. 금액과 원천 참조는 자동으로 이어집니다.","يستخدم المبلغ النهائي المعتمد المحدد والإعدادات المنطبقة عليه. تُنقل المبالغ ومراجع المصدر تلقائيًا.")}</p>
  <Button blocked={!store||state.context.loading||binding.unresolved} onClick={()=>void store?.context()}>{t(l,"Check draft prerequisites","초안 생성 요건 확인","التحقق من متطلبات المسودة")}</Button>
  <DraftFeedback locale={l} loading={state.context.loading} error={binding.error??state.context.error??error}/>
  {c&&<><p className="b09-draft-readiness" role="status">{c.submit_action==="ready"?t(l,"Ready to create a draft","초안 생성 가능","جاهز لإنشاء مسودة"):t(l,"Draft prerequisites need attention","초안 생성 요건 확인 필요","متطلبات المسودة تحتاج إلى تحقق")}</p><dl className="b09-create-facts">
    <dt>{t(l,"Customer","고객","العميل")}</dt><dd><bdi>{c.customer_name || c.customer_id}</bdi></dd>
    <dt>{t(l,"Billing month","청구월","شهر الفوترة")}</dt><dd><bdi dir="ltr">{c.period}</bdi></dd>
    <dt>{t(l,"Final request ID","최종 금액 요청 ID","معرّف طلب المبلغ النهائي")}</dt><dd><bdi dir="ltr">{c.final_request}</bdi></dd><dt>{t(l,"Approved source amount","승인된 원천 금액","مبلغ المصدر المعتمد")}</dt><dd><bdi dir="ltr">{c.currency} {fixedMoney(c.total,c.scale)}</bdi></dd></dl>
   {c.existing_draft?<><p>{t(l,"A draft already exists for this billing target.","이 청구 대상의 초안이 이미 존재합니다.","توجد مسودة لهدف الفوترة هذا بالفعل.")}</p><Button onClick={()=>onOpen(c.existing_draft!)}>{t(l,"Open existing draft","기존 초안 열기","فتح المسودة الحالية")}</Button></>:c.submit_action==="ready"?<>
    <label htmlFor={input+"-language"}>{t(l,"Document language","문서 언어","لغة المستند")}</label><select id={input+"-language"} value={language} disabled={binding.unresolved} onChange={e=>setLanguage(e.target.value)}><option value="">{t(l,"Choose a language","언어 선택","اختر لغة")}</option>{c.languages.map(code=><option key={code} value={code}>{code==="en"?"English":code==="ko"?"한국어":"العربية"}</option>)}</select>
    <label htmlFor={input}>{t(l,"Reason for this action","작업 사유","سبب الإجراء")}</label><textarea dir="auto" id={input} value={rationale} disabled={binding.unresolved} onChange={e=>setRationale(e.target.value)}/>
    <p>{t(l,"Reason limit: 2,000 UTF-8 bytes.","사유는 UTF-8 기준 2,000바이트 이내로 입력하세요.","حد السبب: 2000 بايت بترميز UTF-8.")}</p><p>{t(l,"Creates a draft for independent review. It does not issue a document.","독립 검토를 위한 초안을 생성합니다. 문서를 발행하지 않습니다.","ينشئ مسودة لمراجعة مستقلة. ولا يُصدر مستندًا.")}</p><Button blocked={binding.unresolved||!c.languages.includes(language)||!rationaleValid(rationale)} onClick={()=>void submit()}>{t(l,"Create draft","초안 생성","إنشاء المسودة")}</Button>
   </>:<>
    {c.submit_action==="evidence_unavailable" ? <>
      <p>{t(l,"The required evidence could not be verified. Check the approved charge, payment account, recipient and invoice template.","발행에 필요한 증빙을 확인할 수 없습니다. 청구 승인 내역과 입금 계좌, 수신자, 청구서 양식을 확인하세요.","تعذر التحقق من مستندات الإصدار. راجع الرسوم المعتمدة وحساب الدفع والمستلم وقالب الفاتورة.")}</p>
      <Conditions {...{l,contract,session}} context={c}/>
      {setup && <Button onClick={()=>setup(false)}>{t(l,"Review issuance settings","발행 설정 확인","مراجعة إعدادات الإصدار")}</Button>}
    </> : ["configuration_missing","configuration_ambiguous","terms_missing"].includes(c.readiness) ? <>
      {c.readiness==="terms_missing" && <Conditions {...{l,contract,session}} context={c}/>}
      <p>{c.readiness==="configuration_ambiguous" ? t(l,"Check overlapping issuance settings for this month.","이 청구월에 중복 적용되는 발행 설정을 확인하세요.","راجع إعدادات الإصدار المتداخلة لهذا الشهر.") : c.readiness==="configuration_missing"
        ? t(l,"No approved issuance settings were found for this billing month.","이 청구월에 적용할 승인된 발행 설정이 없습니다.","لا توجد إعدادات إصدار معتمدة لشهر الفوترة هذا.")
        : t(l,"Check the applicable payment terms and protected issuance settings.","적용할 납부 조건과 보호된 발행 설정을 확인하세요.","تحقق من شروط الدفع وإعدادات الإصدار المحمية.")}</p>
      <p>{setup ? <Button onClick={()=>setup(c.readiness==="terms_missing")}>{t(l,"Review issuance settings","발행 설정 확인","مراجعة إعدادات الإصدار")}</Button> : <a href={`#/contracts?${new URLSearchParams({lang:l,view:c.readiness==="terms_missing"?"payment-terms":"documents",buyer:c.customer_id,on:c.period+"-01"})}`}>
        {t(l,"Select the customer’s contract","고객 계약 선택","اختيار عقد العميل")}
      </a>}</p>
    </> : <p>{t(l,"Check the approved source and issuance settings before creating a draft.","초안 생성 전에 승인된 청구 내역과 발행 설정을 확인하세요.","تحقق من المصدر المعتمد وإعدادات الإصدار قبل إنشاء المسودة.")}</p>}
    {c.submit_permission==="denied" && <p>{t(l,"Your account cannot submit invoice drafts.","현재 계정에는 청구서 초안 제출 권한이 없습니다.","لا يملك حسابك صلاحية إرسال مسودات الفواتير.")}</p>}
    <details><summary>{t(l,"Technical reference","기술 참조","المرجع التقني")}</summary><bdi dir="ltr">{c.submit_action}</bdi></details></>}
   {c.step_up==="reauthentication_required"&&binding.reauthenticate&&<Button onClick={()=>void binding.reauthenticate?.().catch(()=>setError("reauthentication_required"))}>{t(l,"Confirm password","비밀번호 확인","تأكيد كلمة المرور")}</Button>}
  </>}
 </section>;
}
