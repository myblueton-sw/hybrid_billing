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
 ["Customer portal","고객 포털","بوابة العملاء"],
 ["Troubleshooting","문제 해결","استكشاف الأخطاء وإصلاحها"]
];
const instructions:Words[][]=[
 [
 ["Open Connections to review the sources you can access. Check the billing account, period and most recent data before starting a bill run.","연결 메뉴에서 접근할 수 있는 원천을 확인하세요. 청구 작업을 시작하기 전에 청구 계정, 대상 월, 최근 수집 내역을 확인하세요.","افتح الاتصالات لمراجعة المصادر المتاحة. تحقق من حساب الفوترة والفترة وأحدث البيانات قبل بدء دورة الفوترة."],
 ["For a new cloud source, open Onboarding.","클라우드 원천 추가는 온보딩에서 진행하세요.","لإضافة مصدر سحابي افتح الإعداد."]
 ],
 [
 ["Open Connections → Invoice automation → Manage settings. Choose an approved contract and first month, then set the last month, issue day and local time. Short months use the last day.","연결 → 청구서 자동 발행 → 설정 관리에서 승인된 계약과 첫 청구 월을 선택하세요. 마지막 청구 월, 발행일과 현지 시각을 지정합니다. 해당 일이 없는 달에는 말일에 발행합니다.","افتح الاتصالات ثم الإصدار التلقائي للفواتير ثم إدارة الإعدادات. اختر العقد المعتمد والشهر الأول وحدد الشهر الأخير ويوم الإصدار والتوقيت المحلي. يُستخدم آخر يوم في الشهور الأقصر."],
 ["For Odoo 19, match the rounding mode and IDs to the server binding. Choose whether to send drafts automatically. Each operator checks the connection before submitting or approving.","Odoo 19는 서버 설정과 같은 반올림 방식과 매핑 ID를 입력하고 초안 자동 전송 여부를 선택하세요. 요청자와 승인자가 각각 연결을 확인합니다.","طابق طريقة التقريب والمعرّفات مع إعدادات خادم Odoo 19 واختر الإرسال التلقائي للمسودات عند الحاجة. يتحقق كل مشغّل من الاتصال قبل الطلب أو الاعتماد."],
 ["For unattended runs, the responsible operator accepts the policy and another operator confirms it. The service checks permissions and the approved invoice on the due day. Repeat acceptance and confirmation after a restart. Use revoke to stop future runs.","무인 발행 정책은 담당자가 수락하고 다른 운영자가 확인합니다. 발행일에 권한과 청구서 승인을 다시 검사합니다. 서버 재시작 후 수락과 확인을 반복하세요. 이후 발행을 중지하려면 revoke를 사용하세요.","يقبل المشغّل المسؤول السياسة ويؤكدها مشغّل آخر. تتحقق الخدمة من الصلاحيات واعتماد الفاتورة يوم الإصدار. كرّر القبول والتأكيد بعد إعادة التشغيل. استخدم revoke لإيقاف عمليات الإصدار المقبلة."],
 ["After Hybrid Billing issues the invoice, enabled automatic delivery creates a draft in Odoo. A separate finance reviewer must approve posting in Odoo. Do not submit the same invoice manually.","Hybrid Billing에서 발행한 청구서는 자동 전송 시 Odoo에 초안으로 등록됩니다. Odoo에서 별도 재무 담당자가 전기를 승인해야 합니다. 같은 청구서를 수동으로 다시 제출하지 마세요.","بعد إصدار الفاتورة في Hybrid Billing، ينشئ الإرسال التلقائي مسودة في Odoo. يجب أن يعتمد مراجع مالي مستقل الترحيل في Odoo. لا تعد إرسال الفاتورة يدويًا."]
 ],
 [
 ["Publishing a document requires a separate customer grant. Verify the customer, invoice number and billing period before granting access.","고객에게 공개하려면 별도 조회 권한이 필요합니다. 고객과 청구서 번호, 청구 기간을 확인한 뒤 권한을 부여하세요.","يتطلب نشر المستند إذنًا منفصلًا للعميل. تحقق من العميل ورقم الفاتورة وفترة الفوترة قبل منح الإذن."],
 ["In the customer portal, open Documents to review the invoice. CSV download requires a separate download permission.","고객 포털의 문서에서 청구서를 확인하세요. CSV 다운로드에는 별도 다운로드 권한이 필요합니다.","افتح المستندات في بوابة العملاء لمراجعة الفاتورة. يتطلب تنزيل CSV إذن تنزيل منفصلًا."]
 ],
 [
 ["If issuance is blocked, check the policy dates, approvals, tax evidence and period claim. Never delete a claim to retry.","발행이 차단되면 정책 기간, 승인, 세금 증빙과 해당 월의 발행 선점 기록을 확인하세요. 재시도하려고 발행 선점 기록을 삭제하지 마세요.","عند توقف الإصدار تحقق من التواريخ والموافقات والبيانات الضريبية وسجل حجز الفترة. لا تحذف السجل لإعادة المحاولة."],
 ["For an uncertain ERP result, stop submissions and use status with the original key. Compare the number and totals with Odoo before contacting finance.","ERP 처리 결과가 미확정이면 제출을 중지하고 기존 키로 상태를 조회하세요. Odoo의 번호와 합계를 대조한 뒤 재무 담당자에게 검토를 요청하세요.","عند الشك في نتيجة الإرسال أوقف الإرسال واستعلم بالمفتاح الأصلي. قارن الرقم والإجمالي مع Odoo قبل مراجعة القسم المالي."]
 ]
];

export function AdministratorGuide({l,onClose}:{l:Locale;onClose:()=>void}){
 const [index,setIndex]=useState(0);
 const title=useRef<HTMLHeadingElement>(null);
 useEffect(()=>{title.current?.focus()},[]);
 return <Dialog l={l} lang={l} dir={l==="ar"?"rtl":"ltr"} titleId="operator-guide-title" titleRef={title} title={guideTitle(l)} onClose={onClose} size="large" className="operator-guide" footer={<Button variant="secondary" onClick={onClose}>{words(l,["Close","닫기","إغلاق"])}</Button>}>
 <div className="guide-layout">
 <nav aria-label={guideTitle(l)}>{topics.map((topic,i)=><button key={i} type="button" aria-current={index===i?"true":undefined} onClick={()=>setIndex(i)}>{words(l,topic)}</button>)}</nav>
 <select aria-label={words(l,["Topic","항목","الموضوع"])} value={index} onChange={e=>setIndex(Number(e.target.value))}>{topics.map((topic,i)=><option value={i} key={i}>{words(l,topic)}</option>)}</select>
 <article><h2 aria-live="polite">{words(l,topics[index])}</h2>
 <ol>{instructions[index].map((line,i)=><li key={i}>{words(l,line)}</li>)}</ol>
 {index===0 && <details className="odoo-setup">
   <summary>{words(l,["Odoo 19 setup","Odoo 19 연결 설정","إعداد ربط Odoo 19"])}</summary>
   <ErpGuide l={l}/>
 </details>}
 </article></div></Dialog>;
}
