import {useState} from "react";
import {text as t} from "../shared/copy";
import type {Locale} from "../shared/types";
import {Button} from "../shared/controls/Button";

export const names={aws:"AWS",azure:"Azure",gcp:"Google Cloud",oci:"Oracle Cloud (OCI)"};
export type Provider=keyof typeof names;

export function instructions(l:Locale){
 return {
  aws:{
   console:"https://us-east-1.console.aws.amazon.com/cloudformation/home?region=us-east-1#/stacks",
   docs:"https://docs.aws.amazon.com/AWSCloudFormation/latest/UserGuide/cfn-console-create-stack.html",
   service:"CloudFormation",
   steps:[
    t(l,"Sign in to the additional AWS account. Select US East (N. Virginia).","추가할 AWS 계정으로 로그인하고 미국 동부(버지니아 북부)를 선택하세요.","سجّل الدخول إلى حساب AWS الإضافي واختر منطقة شمال فرجينيا."),
    t(l,"Ask the collector administrator for the Hybrid Billing stack template, stack name and ReaderID for this account.","수집 관리자에게 이 계정용 Hybrid Billing 스택 템플릿과 스택 이름, ReaderID를 요청하세요.","اطلب من مسؤول الجمع قالب Hybrid Billing واسم المكدس وReaderID لهذا الحساب."),
    t(l,"In CloudFormation, create the stack. Review S3, the read role and FOCUS 1.2 export before approval. Wait for CREATE_COMPLETE.","CloudFormation에서 스택을 만드세요. S3, 읽기 역할과 FOCUS 1.2 내보내기 설정을 검토하고 승인한 뒤 CREATE_COMPLETE를 확인하세요.","أنشئ المكدس في CloudFormation وراجع S3 ودور القراءة وتصدير FOCUS 1.2 قبل الموافقة. انتظر CREATE_COMPLETE.")
   ],
   access:t(l,"The collector needs a signed-in AWS CLI profile for the IAM user named in the stack. It checks additional profiles only.","수집 서버에 스택에서 지정한 IAM 사용자의 AWS CLI 프로필이 필요합니다. 기본 계정은 검색에서 제외됩니다.","يلزم ملف AWS CLI لمستخدم IAM المحدد في المكدس. لا يشمل البحث الحساب الأساسي.")
  },
  azure:{
   console:"https://portal.azure.com/#view/Microsoft_Azure_CostManagement/Menu/~/exports",
   docs:"https://learn.microsoft.com/en-us/azure/cost-management-billing/costs/tutorial-export-acm-data",
   service:"Cost Management",
   steps:[
    t(l,"Open Cost Management and select a subscription that supports FOCUS.","Cost Management에서 FOCUS를 지원하는 구독을 선택하세요.","افتح إدارة التكلفة واختر اشتراكًا يدعم FOCUS."),
    t(l,"Under Exports, create a daily Cost and usage details (FOCUS) export in CSV format.","내보내기에서 비용 및 사용량 세부 정보(FOCUS)를 선택하고 매일 CSV로 내보내도록 설정하세요.","أنشئ تصديرًا يوميًا لتفاصيل التكلفة والاستخدام (FOCUS) بصيغة CSV."),
    t(l,"Choose a storage account and container in the same subscription. Save and run the export.","같은 구독의 스토리지 계정과 컨테이너를 지정하고 저장한 뒤 내보내기를 실행하세요.","اختر حساب تخزين وحاوية في الاشتراك نفسه، ثم احفظ التصدير وشغّله.")
   ],
   access:t(l,"The collector uses the active Azure CLI subscription. It needs access to read the export settings and blobs.","수집 서버의 Azure CLI에서 해당 구독을 선택하고 내보내기 설정과 Blob을 읽을 권한을 부여하세요.","اختر الاشتراك في Azure CLI على خادم الجمع وامنح صلاحية قراءة إعدادات التصدير والكائنات.")
  },
  gcp:{
   console:"https://console.cloud.google.com/billing",
   docs:"https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery-focus-setup",
   service:"Cloud Billing",
   steps:[
    t(l,"Select the billing account. The export covers all projects billed to it.","결제 계정을 선택하세요. 이 계정으로 결제하는 모든 프로젝트가 포함됩니다.","اختر حساب الفوترة. يشمل التصدير جميع المشاريع المرتبطة به."),
    t(l,"Go to Billing export, open BigQuery export and enable FOCUS export.","결제 내보내기에서 BigQuery 내보내기 탭을 열고 FOCUS 내보내기를 사용 설정하세요.","افتح تصدير الفوترة ثم تصدير BigQuery وفعّل تصدير FOCUS."),
    t(l,"Select the destination project and data location. Save and wait for Google to create the dataset.","대상 프로젝트와 데이터 위치를 선택하고 저장하세요. Google에서 데이터 세트를 생성합니다.","اختر المشروع وموقع البيانات واحفظ الإعدادات. تنشئ Google مجموعة البيانات.")
   ],
   access:t(l,"Select the destination project in gcloud on the collector. Allow BigQuery dataset listing and cost queries.","수집 서버의 gcloud에서 대상 프로젝트를 선택하세요. BigQuery 데이터 세트 조회와 비용 쿼리 권한이 필요합니다.","اختر المشروع في gcloud على خادم الجمع واسمح بعرض مجموعات البيانات وتشغيل استعلامات BigQuery.")
  },
  oci:{
   console:"https://cloud.oracle.com/",
   docs:"https://docs.oracle.com/en-us/iaas/Content/Billing/Concepts/costusagereportsoverview.htm",
   service:"Oracle Cloud",
   steps:[
    t(l,"Sign in to the tenancy and open Billing & Cost Management.","연결할 테넌시에 로그인하고 청구 및 비용 관리를 여세요.","سجّل الدخول إلى المستأجر وافتح الفوترة وإدارة التكاليف."),
    t(l,"Open Cost and Usage Reports, then FOCUS Reports. OCI creates reports every six hours.","비용 및 사용량 보고서에서 FOCUS Reports를 여세요. OCI가 6시간마다 보고서를 생성합니다.","افتح تقارير التكلفة والاستخدام ثم FOCUS Reports. تنشئ OCI التقارير كل ست ساعات."),
    t(l,"Ask the tenancy administrator for permission to read cost reports in Oracle’s storage.","테넌시 관리자에게 Oracle 저장소의 비용 보고서를 읽을 수 있도록 권한을 요청하세요.","اطلب من مسؤول المستأجر منح صلاحية قراءة تقارير التكلفة في تخزين Oracle.")
   ],
   access:t(l,"Configure the OCI CLI DEFAULT profile on the collector for this tenancy. The home region is detected automatically.","수집 서버의 OCI CLI에서 이 테넌시를 DEFAULT 프로필로 설정하세요. 홈 리전은 자동으로 확인합니다.","اضبط ملف DEFAULT في OCI CLI على خادم الجمع لهذا المستأجر. تُحدّد المنطقة الرئيسية تلقائيًا.")
  }
 };
}

type Props={l:Locale;provider:Provider;busy:boolean;reading:boolean;ready:boolean;discover:()=>void;reset:()=>void};
export function ProviderSetup({l,provider,busy,reading,ready,discover,reset}:Props){
 const [existing,setExisting]=useState(false);
 const [account,setAccount]=useState("");
 const info=instructions(l)[provider];
 const valid=/^[0-9]{12}$/.test(account);
 return <div className="provider-setup">
  <fieldset disabled={busy}>
   <legend>{t(l,"Connection method","연결 방법","طريقة الاتصال")}</legend>
   <div className="provider-modes">{[false,true].map(x=><label key={String(x)}>
    <input type="radio" name="cloud-method" checked={existing===x} onChange={()=>{setExisting(x);setAccount("");reset()}}/>
    {x?t(l,"Check existing setup","기존 설정 확인","تحقق من إعداد موجود"):t(l,"Set up a new connection","새 계정 연결","إعداد اتصال جديد")}
   </label>)}</div>
  </fieldset>
  <div className="provider-flow">
   <div>
    {!existing&&<>
     <h2><bdi>{info.service}</bdi> · {t(l,"Set up FOCUS","FOCUS 설정","إعداد FOCUS")}</h2>
     <ol>{info.steps.map((s,i)=><li key={s}>{s}
     {i===0&&provider==="aws"&&<div className="aws-signin">
      <label>{t(l,"AWS account ID for sign-in (optional)","로그인할 AWS 계정 ID (선택)","معرف حساب AWS للدخول (اختياري)")}
       <input dir="ltr" inputMode="numeric" autoComplete="off" placeholder="000000000000" value={account} onChange={e=>setAccount(e.target.value.trim())} aria-invalid={!!account&&!valid} aria-describedby="aws-account-help"/>
      </label>
      {valid&&<a href={"https://"+account+".signin.aws.amazon.com/console/"} target="_blank" rel="noreferrer">{t(l,"Sign in to this AWS account","이 AWS 계정으로 로그인","تسجيل الدخول إلى هذا الحساب")} ↗</a>}
      <p id="aws-account-help">{account&&!valid?t(l,"Enter 12 digits.","숫자 12자리를 입력하세요.","أدخل 12 رقمًا."):t(l,"This ID only opens the sign-in page. It does not link or filter accounts.","계정 ID는 로그인 페이지를 여는 데만 사용합니다. 연결 대상은 아래에서 별도로 확인하세요.","يُستخدم المعرف لفتح صفحة الدخول فقط ولا يربط الحسابات أو يرشحها.")}</p>
     </div>}
     </li>)}</ol>
     <div className="provider-links"><a href={info.console} target="_blank" rel="noreferrer"><bdi>{info.service}</bdi> {t(l,"console","콘솔 열기","وحدة التحكم")} ↗</a>
     <a href={info.docs} target="_blank" rel="noreferrer">{t(l,"Official instructions","공식 설정 안내","دليل الإعداد الرسمي")} ↗</a></div>
    </>}
    <h2>{t(l,"Check collector access","수집 서버 연결 확인","تحقق من وصول خادم الجمع")}</h2>
    <p>{info.access}</p>
    {!ready&&<p role="status">{busy?t(l,"Loading…","불러오는 중…","جارٍ التحميل"):t(l,"Check your session and collector, then reload.","로그인과 수집 서버 상태를 확인하고 새로고침하세요.","تحقق من الجلسة وخادم الجمع ثم أعد التحميل.")}</p>}
    <Button blocked={busy||!ready} busy={reading} busyLabel={t(l,"Checking…","확인 중…","جارٍ التحقق…")} variant="primary" onClick={discover}>{t(l,"Check available sources","연결 가능한 대상 확인","تحقق من المصادر المتاحة")}</Button>
   </div>
   <aside>
    <strong>{t(l,"Automatic collection","자동 수집","الجمع التلقائي")}</strong>
    <p>{provider==="aws"?t(l,"Every 15 minutes","15분마다 확인","كل 15 دقيقة"):t(l,"Checked hourly","1시간마다 확인","كل ساعة")}</p>
    <p>{t(l,"Choose a listed source and start collection. Checking alone does not start it.","확인 결과에서 대상을 선택하고 자동 수집을 시작하세요. 확인만으로는 수집되지 않습니다.","اختر مصدرًا وابدأ الجمع. التحقق وحده لا يبدأ الجمع.")}</p>
    <p>{t(l,"Only the current UTC month is checked. New data appears after the provider updates its report.","UTC 기준 이번 달만 확인합니다. 금액은 공급사가 보고서를 갱신한 후 반영됩니다.","يُفحص الشهر الحالي بتوقيت UTC فقط. تظهر التكاليف بعد تحديث التقرير.")}</p>
    <a href={"#/connections?lang="+l}>{t(l,"View connections","연결 상태 보기","عرض الاتصالات")}</a>
   </aside>
  </div>
 </div>;
}
