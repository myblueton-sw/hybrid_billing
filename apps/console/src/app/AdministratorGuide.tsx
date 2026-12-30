import {useEffect,useRef,useState} from "react";
import type { Locale } from "../shared/types";
import { Button } from "../shared/controls/Button";
import { Dialog } from "../shared/dialog/Dialog";
import { ErpGuide } from "../modules/onboarding/setup/ErpGuide";
import "./administrator-guide.css";

type Words=[string,string,string];
const words=(l:Locale,[en,ko,ar]:Words)=>l==="ko"?ko:l==="ar"?ar:en;
export const guideTitle=(l:Locale)=>words(l,["Administrator guide","관리자 이용 가이드","دليل المسؤول"]);
const topics:Words[]=[
 ["Connections","연결","الاتصالات"],
 ["Monthly invoicing","월별 청구서 발행","الفوترة الشهرية"],
 ["ERP Connect · Odoo 19","ERP 연결 · Odoo 19","ربط نظام ERP · Odoo 19"],
 ["Customer portal","고객 포털","بوابة العملاء"],
 ["Troubleshooting","문제 해결","استكشاف الأخطاء وإصلاحها"]
];
const instructions:Words[][]=[
 [
 ["Open Connections to review the sources you can access. Check the billing account, period and most recent data before starting a bill run.","연결 메뉴에서 접근할 수 있는 원천을 확인하세요. 청구 작업을 시작하기 전에 청구 계정, 대상 월, 최근 수집 내역을 확인하세요.","افتح الاتصالات لمراجعة المصادر المتاحة. تحقق من حساب الفوترة والفترة وأحدث البيانات قبل بدء دورة الفوترة."],
 ["For a new cloud source, open Onboarding. To send invoices to your ERP, choose ERP Connect in this guide.","클라우드 원천 추가는 온보딩에서 진행하세요. ERP에 청구서를 보내려면 이 가이드의 ERP 연결을 선택하세요.","لإضافة مصدر سحابي افتح الإعداد. لإرسال الفواتير إلى نظام ERP اختر ربط نظام ERP في هذا الدليل."]
 ],
 [
 ["The administrator sets the contract, currency, time zone and issue day. Short months use the last available day.","관리자가 계약, 통화, 시간대, 발행일을 설정합니다. 지정일이 없는 달은 말일에 발행합니다.","يحدد المسؤول العقد والعملة والمنطقة الزمنية ويوم الإصدار. إذا لم يتوفر اليوم المحدد يُستخدم آخر يوم في الشهر."],
 ["For unattended runs, the responsible operator accepts the policy and another operator confirms it. The service checks permissions and the approved invoice on the due day. Repeat acceptance and confirmation after a restart. Use revoke to stop future runs.","무인 발행 정책은 담당자가 수락하고 다른 운영자가 확인합니다. 발행일에 권한과 청구서 승인을 다시 검사합니다. 서버 재시작 후 수락과 확인을 반복하세요. 이후 발행을 중지하려면 revoke를 사용하세요.","يقبل المشغّل المسؤول السياسة ويؤكدها مشغّل آخر. تتحقق الخدمة من الصلاحيات واعتماد الفاتورة يوم الإصدار. كرّر القبول والتأكيد بعد إعادة التشغيل. استخدم revoke لإيقاف عمليات الإصدار المقبلة."],
 ["After Hybrid Billing issues the invoice, automatic delivery creates a draft in Odoo. A separate finance reviewer must approve posting in Odoo. Do not submit the same invoice manually.","Hybrid Billing에서 발행한 청구서는 자동 전송 시 Odoo에 초안으로 등록됩니다. Odoo에서 별도 재무 담당자가 전기를 승인해야 합니다. 같은 청구서를 수동으로 다시 제출하지 마세요.","بعد إصدار الفاتورة في Hybrid Billing، ينشئ الإرسال التلقائي مسودة في Odoo. يجب أن يعتمد مراجع مالي مستقل الترحيل في Odoo. لا تعد إرسال الفاتورة يدويًا."]
 ],
 [],
 [
 ["Publishing a document requires a separate customer grant. Verify the customer, invoice number and billing period before granting access.","고객에게 공개하려면 별도 조회 권한이 필요합니다. 고객과 청구서 번호, 청구 기간을 확인한 뒤 권한을 부여하세요.","يتطلب نشر المستند إذنًا منفصلًا للعميل. تحقق من العميل ورقم الفاتورة وفترة الفوترة قبل منح الإذن."],
 ["In the customer portal, open Documents to review the invoice. CSV download requires a separate download permission.","고객 포털의 문서에서 청구서를 확인하세요. CSV 다운로드에는 별도 다운로드 권한이 필요합니다.","افتح المستندات في بوابة العملاء لمراجعة الفاتورة. يتطلب تنزيل CSV إذن تنزيل منفصلًا."]
 ],
 [
 ["If issuance is blocked, check the policy dates, approvals, tax evidence and period claim. Never delete a claim to retry.","발행이 차단되면 정책 기간, 승인, 세금 증빙과 해당 월의 발행 선점 기록을 확인하세요. 재시도하려고 발행 선점 기록을 삭제하지 마세요.","عند توقف الإصدار تحقق من التواريخ والموافقات والبيانات الضريبية وسجل حجز الفترة. لا تحذف السجل لإعادة المحاولة."],
 ["For an uncertain ERP result, stop submissions and use status with the original key. Compare the number and totals with Odoo before contacting finance.","ERP 처리 결과가 미확정이면 제출을 중지하고 기존 키로 상태를 조회하세요. Odoo의 번호와 합계를 대조한 뒤 재무 담당자에게 검토를 요청하세요.","عند الشك في نتيجة الإرسال أوقف الإرسال واستعلم بالمفتاح الأصلي. قارن الرقم والإجمالي مع Odoo قبل مراجعة القسم المالي."]
 ]
];

export function GuideShortcut({l}:{l:Locale}){
 const [open,setOpen]=useState(false);
 return <><Button variant="secondary" className="erp-guide-link" onClick={()=>setOpen(true)}>{words(l,["Odoo connection guide","Odoo 연결 가이드","دليل ربط Odoo"])}</Button>
 {open&&<AdministratorGuide l={l} initial={2} onClose={()=>setOpen(false)}/>}</>;
}

export function AdministratorGuide({l,onClose,initial=0}:{l:Locale;onClose:()=>void;initial?:number}){
 const [index,setIndex]=useState(initial);
 const title=useRef<HTMLHeadingElement>(null);
 useEffect(()=>{title.current?.focus()},[]);
 return <Dialog l={l} lang={l} dir={l==="ar"?"rtl":"ltr"} titleId="operator-guide-title" titleRef={title} title={guideTitle(l)} onClose={onClose} size="large" className="operator-guide" footer={<Button variant="secondary" onClick={onClose}>{words(l,["Close","닫기","إغلاق"])}</Button>}>
 <div className="guide-layout">
 <nav aria-label={guideTitle(l)}>{topics.map((topic,i)=><button key={i} type="button" aria-current={index===i?"true":undefined} onClick={()=>setIndex(i)}>{words(l,topic)}</button>)}</nav>
 <select aria-label={words(l,["Topic","항목","الموضوع"])} value={index} onChange={e=>setIndex(Number(e.target.value))}>{topics.map((topic,i)=><option value={i} key={i}>{words(l,topic)}</option>)}</select>
 <article><h2 aria-live="polite">{words(l,topics[index])}</h2>
 {index===2?<ErpGuide l={l}/>:<ol>{instructions[index].map((line,i)=><li key={i}>{words(l,line)}</li>)}</ol>}
 </article></div></Dialog>;
}
