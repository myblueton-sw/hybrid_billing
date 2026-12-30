import { useState } from "react";
import { Button } from "../../../shared/controls/Button";
import type { Locale } from "../../../shared/types";
import "./erp-guide.css";

const scope = {Workspace:"sample",Entity:"seller",Connection:"books",Provider:"odoo19",Currency:"KRW",Company:1,Customer:2,Product:3,Tax:4};
const config = {Scope:scope,Journal:5,Rate:"10",TaxGroup:6,PriceIncluded:true,PerLine:true};
const submission = {Scope:scope,Invoice:{Key:"sample-2026-11",Date:"2026-12-01",Net:"300",Tax:"30",Gross:"330",Lines:[{Net:"100",Tax:"10",Gross:"110"},{Net:"200",Tax:"20",Gross:"220"}]}};

function Example({l,title,value}:{l:Locale;title:string;value:object}){
  const [result,setResult]=useState<"copied"|"manual">();
  const json=JSON.stringify(value,null,2);
  const copy=async()=>{
    try{await navigator.clipboard.writeText(json);setResult("copied");}
    catch{setResult("manual");}
  };
  return <details>
    <summary>{title}</summary>
    <pre dir="ltr" tabIndex={0} aria-label={title}>{json}</pre>
    <Button size="compact" variant="secondary" onClick={copy}>{{en:"Copy JSON",ko:"JSON 복사",ar:"نسخ JSON"}[l]}</Button>
    <span role="status">{result==="copied"?{en:"Copied",ko:"복사했습니다",ar:"تم النسخ"}[l]:result==="manual"?{en:"Select and copy the text above.",ko:"위 내용을 선택해 직접 복사하세요.",ar:"حدد النص أعلاه وانسخه يدويًا."}[l]:""}</span>
  </details>;
}

export function ErpGuide({l}:{l:Locale}){
  const t=(ko:string,en:string,ar:string)=>({ko,en,ar})[l];
  const cmd=(name:string)=><code dir="ltr">{name}</code>;
  return <div className="erp-guide">
    <div className="erp-guide-body">
      <section>
        <h3>{t("관리자 설정","Administrator setup","إعدادات المسؤول")}</h3>
        <p>{t("이 화면은 안내용입니다. 먼저 테스트 환경에서 설정하세요. 여기에 인증 정보를 입력하지 마세요.","This guide does not connect an account. Start in a test environment. Never enter credentials here.","هذه الصفحة للإرشاد فقط. ابدأ ببيئة اختبار ولا تدخل بيانات الاعتماد هنا.")}</p>
        <ol>
          <li>{t("Odoo 19에서 회계 앱과 사용자 지정 모듈을 설치하고 JSON-2 API 사용 가능 여부를 확인하세요.","Install Accounting and the custom module in Odoo 19. Check JSON-2 API availability.","ثبّت تطبيق المحاسبة والوحدة المخصصة في Odoo 19 وتحقق من توفر واجهة JSON-2.")} {cmd("hb_connect")}</li>
          <li>{t("제출 계정에는 해당 법인과 제출 역할만 허용하세요. 별도 재무 담당자에게 전기 권한을 주고 API 키는 발급하지 마세요. 각 역할은 순서대로 다음과 같습니다.","Limit the dedicated submission account to its company and submission role. Give a separate reviewer posting rights and no API key. Assign these roles respectively.","احصر الحساب المخصص للإرسال في الشركة ودور الإرسال فقط. امنح المراجع المستقل صلاحية الترحيل دون مفتاح للواجهة. عيّن الدورين بالترتيب.")} {cmd("Hybrid Billing submission")}{cmd("Hybrid Billing posting approval")}</li>
          <li>{t("Odoo 시스템 매개변수에서 제출 계정 ID에 맞춰 법인·통화·고객·상품·매출세와 수동 전달용 매출 분개장을 지정하세요. 세율(Rate)과 세금 그룹(TaxGroup)의 표시가 일치해야 합니다. 자동 발송과 전자문서 교환은 끄세요.","In Odoo system parameters, bind the submission account ID to the company, currency, customer, product, sales tax and sales journal for manual delivery. Match Rate to the TaxGroup label. Disable automatic sending and EDI.","في معلمات نظام Odoo، اربط معرّف حساب الإرسال بالشركة والعملة والعميل والمنتج وضريبة المبيعات ودفتر يومية المبيعات المخصص للتسليم اليدوي. طابق النسبة Rate مع تسمية مجموعة الضرائب TaxGroup. عطّل الإرسال التلقائي والتبادل الإلكتروني للبيانات.")} {cmd("hb_connect.user.<ID>")}</li>
          <li>{t("관리자 환경에 HTTPS 주소와 데이터베이스 이름을 설정하세요. API 키는 비밀 저장소에서 실행 시에만 불러오세요. 명령줄·요청 본문·저장소에는 넣지 마세요.","Configure the HTTPS origin and database name. Supply the API key at runtime from a secret store. Keep it out of command arguments, request bodies and repositories.","اضبط عنوان HTTPS واسم قاعدة البيانات. استرجع مفتاح الواجهة من مخزن الأسرار عند التشغيل فقط. لا تضعه في الأوامر أو نص الطلب أو المستودع.")} {cmd("HB_ODOO_ORIGIN")}{cmd("HB_ODOO_DATABASE")}{cmd("HB_ODOO_TOKEN")}</li>
        </ol>
      </section>
      <section>
        <h3>{t("연결 확인부터 전기까지","From verification to posting","من التحقق إلى الترحيل")}</h3>
        <p>{t("자동 전송을 켜면 발행 후 Odoo에 초안이 생성됩니다. 전기는 별도 재무 담당자가 승인합니다. 자동 전송 시 수동 제출은 건너뛰세요. 명령은 관리자 터미널에서 실행하고 JSON은 표준 입력으로 전달하세요.","Automatic delivery creates an Odoo draft after issue. A separate finance reviewer approves posting. Skip manual submission when automatic delivery is enabled. Run commands in the administrator terminal with JSON on standard input.","ينشئ الإرسال التلقائي مسودة في Odoo بعد الإصدار. يعتمد مراجع مالي مستقل الترحيل. تخطّ الإرسال اليدوي عند تفعيل الإرسال التلقائي. نفّذ الأوامر في طرفية المسؤول ومرّر بيانات JSON المناسبة عبر الإدخال القياسي.")}</p>
        <ol>
          <li>{cmd("hb-erp-connect check")}{t("매핑을 확인합니다. 성공해도 청구서가 생성되지는 않습니다.","Verify the mapping. This creates no invoice.","تحقق من الربط. لا يؤدي ذلك إلى إنشاء فاتورة.")}</li>
          <li>{cmd("hb-erp-connect submit")}{t("수동 전송 전용입니다. 청구서 발행 후 최초 제출 키로 Odoo에 초안 한 건을 생성합니다.","Manual delivery only. After issue, use the original submission key to create one Odoo draft.","للإرسال اليدوي فقط. بعد إصدار الفاتورة، استخدم مفتاح الإرسال الأصلي لإنشاء مسودة واحدة في Odoo.")}</li>
          <li><strong>{t("Odoo 버튼","Odoo button","زر Odoo")} · <bdi dir="ltr">Approve and post</bdi></strong><br/>{t("다른 재무 담당자가 Odoo 고객 청구서에서 고객·날짜·세액·합계를 검토하고 승인해 장부에 전기합니다. 일반 전기 기능은 차단됩니다.","A separate reviewer checks the customer, date, tax and total on the Odoo invoice, then approves and posts it. Standard posting is blocked.","يتحقق المراجع المستقل من العميل والتاريخ والضريبة والإجمالي في فاتورة Odoo ثم يعتمدها ويرحّلها. الترحيل العادي محظور.")}</li>
          <li>{cmd("hb-erp-connect status")}{t("같은 제출 JSON으로 초안 또는 전기 완료 상태와 전표 번호를 확인하세요. 종료 코드 2는 결과 미확정입니다. 제출을 멈추고 기존 키로 조회하세요. 새 키로 다시 보내지 마세요.","Reuse the submission JSON to check draft or posted status and the posted number. Exit 2 means the result is uncertain. Stop submissions and check the original key. Never replace it to retry.","استخدم بيانات الإرسال نفسها للتحقق من حالة المسودة أو الترحيل ورقم القيد. رمز الخروج 2 يعني أن النتيجة غير مؤكدة. أوقف الإرسال واستعلم بالمفتاح الأصلي ولا تستبدله لإعادة المحاولة.")}</li>
        </ol>
      </section>
      <section className="erp-examples">
        <h3>{t("테스트용 JSON 예시","Example JSON for testing","أمثلة JSON للاختبار")}</h3>
        <p>{t("필드 순서를 유지하고 예시 값을 바꾸세요. 상품 하나와 정률 매출세 하나를 지정하세요. 세금 포함 가격이면 PriceIncluded를 true로 설정하세요. 항목별 반올림이 필요하면 Odoo에서 항목별 반올림을 선택하고 양쪽에서 PerLine을 true로, 발행 정책에서 Aggregate를 false로 설정하세요.","Keep field order and replace sample values. Map one product and one percentage sales tax. Set PriceIncluded to true for tax-inclusive prices. For line rounding, select per-line rounding in Odoo, set PerLine to true on both sides and set Aggregate to false in the issuance policy.","حافظ على ترتيب الحقول واستبدل القيم التجريبية. حدّد منتجًا واحدًا وضريبة مبيعات نسبية واحدة. إذا كان السعر شاملًا للضريبة فاضبط PriceIncluded على true. للتقريب لكل بند اختر هذا الإعداد في Odoo واضبط PerLine على true في النظامين وAggregate على false في سياسة الإصدار.")}</p>
        <Example l={l} title={t("Odoo 시스템 매개변수","Odoo system parameter","معلمة نظام Odoo")} value={config}/>
        <Example l={l} title={t("연결 확인 · check","Mapping check · check","التحقق من الربط · check")} value={scope}/>
        <Example l={l} title={t("초안 제출 및 조회 · submit / status","Draft and status · submit / status","إرسال المسودة والاستعلام · submit / status")} value={submission}/>
      </section>
    </div>
  </div>;
}
