import {providerNames,providerProfileName} from "./provider-names";
import {focusAccess} from "./focus-access";
import {useState} from "react";
import {text as t} from "../shared/copy";
import type {Locale} from "../shared/types";
import {Button} from "../shared/controls/Button";
import {names,type Provider} from "./ProviderSetup";
import {FocusPicker} from "./FocusPreview";
import {OwnerSources} from "./OwnerSources";
import type {OwnerLedger} from "./owner-book";

export const guides:Record<string,string>={
  "Alibaba Cloud":"https://www.alibabacloud.com/help/en/user-center/user-guide/export-alibaba-cloud-standard-billing-focus",
  "Cloudflare":"https://developers.cloudflare.com/api/billing/usage/methods/query/",
  "CoreWeave":"https://docs.coreweave.com/billing/focus-export-api",
  "Databricks":"https://github.com/databricks-solutions/cloud-infra-costs/tree/main/focus",
  "Grafana Cloud":"https://grafana.com/docs/grafana-cloud/platform/cost-management-and-billing/set-up/focus-api-access/",
  "Huawei Cloud":"https://support.huaweicloud.com/intl/en-us/usermanual-cost/costcenter_000002_03_07.html",
  "IBM Cloud":"https://cloud.ibm.com/docs/apis/enterprise-apis/resource-usage-reports",
  "Magalu Cloud":"https://docs.magalu.cloud/docs/finops/bss/overview",
  "MongoDB":"https://www.mongodb.com/docs/atlas/billing/focus-report/",
  "Nebius":"https://docs.nebius.com/signup-billing/usage/export",
  "OVHCloud":"https://docs.ovhcloud.com/en/guides/manage-and-operate/cost-center/export-billing-data-to-bucket",
  "Pinecone":"https://docs.pinecone.io/admin/billing/download-usage-report",
  "Redis":"https://redis.io/docs/latest/operate/rc/api/examples/generate-cost-report/",
  "Snowflake":"https://docs.snowflake.com/en/sql-reference/billing/focus_cost_usage_v1_3",
  "STACKIT":"https://docs.stackit.cloud/platform/cost-and-billing/focus/",
  "Tencent Cloud":"https://intl.cloud.tencent.com/document/product/555/67495",
  "Vercel":"https://vercel.com/docs/rest-api/billing/list-focus-billing-charges"
};
const directory="https://focus.finops.org/docs/implementation/get-started/get-started-with-focus-datasets/";
const services=[
 ...Object.entries(names).map(([id,name])=>({name,provider:id as Provider,guide:""})),
 ...Object.entries(guides).map(([name,guide])=>({name,provider:undefined,guide}))
];
type Service=typeof services[number];

export function FocusDirectory({l,...ledger}:{l:Locale}&OwnerLedger){
 const [selected,setSelected]=useState<Service>();
 const [query,setQuery]=useState("");
 const profiles=focusAccess(l);
 const profile=(name:string)=>profiles[name as keyof typeof profiles];
 const connector=selected?.provider??Object.keys(providerNames).find(k=>providerProfileName(k)===selected?.name);
 const selectedAccess=selected&&profile(selected.name);
 const matches=services.filter(s=>{
   const p=profile(s.name);
   return [s.name,s.provider,p.scope,p.method,p.version,p.release].join(" ").toLowerCase().includes(query.trim().toLowerCase());
 });
 const auto=t(l,"Automatic collection","자동 수집","جمع تلقائي");
 const preview=t(l,"File preview","파일 미리보기","معاينة ملف");
 const other=t(l,"Open another FOCUS file","다른 서비스의 FOCUS 파일 열기","فتح ملف FOCUS لخدمة أخرى");
 const choose=(s?:Service)=>{
  setSelected(s);
  if(s?.provider&&!ledger.ready&&!ledger.busy)void ledger.reload();
  requestAnimationFrame(()=>document.getElementById("focus-directory-title")?.focus());
 };
 if(selected)return <>
  <header className="directory-title">
    <h2 tabIndex={-1} id="focus-directory-title"><bdi>{selected.name}</bdi> · {selected.provider?auto:preview}</h2>
    {connector&&<a href={"#/onboarding?lang="+l+"&schedule=1&connector="+connector}>{auto}</a>}
   <Button onClick={()=>choose()}>{t(l,"Change service","서비스 변경","تغيير الخدمة")}</Button>
  </header>
  {selectedAccess&&<dl className="focus-requirements">
   <div><dt>{t(l,"Provider export","공급사 제공 방식","تصدير المزوّد")}</dt>
    <dd><bdi>{selectedAccess.method}</bdi> · <bdi>FOCUS {selectedAccess.version}</bdi>{selectedAccess.release&&" · "+selectedAccess.release}</dd>
   </div>
   <div><dt>{t(l,"Scope and access","조회 범위와 권한","النطاق والصلاحيات")}</dt>
    <dd>{selectedAccess.scope} · <bdi>{selectedAccess.access}</bdi></dd></div>
   {selectedAccess.next&&<div><dt>{t(l,"Prepare your file","파일 준비","إعداد الملف")}</dt><dd>{selectedAccess.next}</dd></div>}
  </dl>}
  {selected.provider?<OwnerSources key={selected.provider} l={l} setup provider={selected.provider} {...ledger}/>:<>
   <p>{t(l,"Prepare the CSV with your provider. This page only previews files and never requests API keys.","공급사에서 CSV를 준비하세요. 여기서는 파일만 미리 보며 API 키를 입력할 필요가 없습니다.","جهّز CSV لدى المزوّد. هذه الصفحة لمعاينة الملفات فقط ولا تطلب مفاتيح API.")}</p>
   <a href={selected.guide} target="_blank" rel="noreferrer"><bdi>{selected.name}</bdi> · {t(l,"Export reference","내보내기 참고 자료","مرجع التصدير")} ↗</a>
   <FocusPicker l={l} view={ledger.book.file?.collected?undefined:ledger.book.file} update={ledger.update}/>
  </>}
 </>;
 return <>
  <div className="directory-tools">
   <label id="focus-directory-title" tabIndex={-1}>{t(l,"Search services","서비스 검색","البحث عن خدمة")}
    <input type="search" value={query} placeholder="AWS, API, SQL, 1.3…" onChange={e=>setQuery(e.target.value)}/>
   </label>
   <Button onClick={()=>choose({name:t(l,"Other service","다른 서비스","خدمة أخرى"),provider:undefined,guide:directory})}>{other}</Button>
  </div>
  <div className="directory-info"><span role="status">{t(l,"Services","서비스","الخدمات")} {matches.length} / {services.length}</span>
    <a href={directory} target="_blank" rel="noreferrer">{t(l,"FOCUS directory","FOCUS 공식 목록","دليل FOCUS")} ↗</a></div>
  <p>{t(l,"Versions refer to provider exports. Actual access depends on the account and file format.","버전은 공급사 제공 기준입니다. 계정 권한과 파일 형식에 따라 이용 범위가 달라집니다.","الإصدارات تخص تصدير المزوّد. يعتمد التوفر على صلاحيات الحساب وتنسيق الملف.")}</p>
  {!matches.length&&<p>{t(l,"No matching service. You can still open a compatible FOCUS file.","검색 결과가 없습니다. 위에서 다른 서비스의 FOCUS 파일을 열 수 있습니다.","لا توجد نتائج. يمكنك فتح ملف FOCUS متوافق أعلاه.")}</p>}
  <div className="focus-directory">{matches.map(s=>
   <button type="button" key={s.name} onClick={()=>choose(s)}>
    <span className="directory-service"><bdi>{s.name}</bdi>
     <span><bdi>{profile(s.name).method}</bdi> · <bdi>FOCUS {profile(s.name).version}</bdi> · {profile(s.name).scope}</span>
    </span><span>{s.provider?auto:preview}</span>
   </button>)}</div>
  <p>{t(l,"File preview requires compatible monthly CSV or CSV.gz. Some services require conversion or preview access.","파일 미리보기에는 월별 CSV 또는 CSV.gz가 필요합니다. 서비스에 따라 형식 변환이나 사전 이용 신청이 필요할 수 있습니다.","تتطلب المعاينة ملف CSV أو CSV.gz شهريًا متوافقًا. قد يلزم تحويل البيانات أو طلب الوصول.")}</p>
 </>;
}
