import { useEffect } from "react";
import {PrivatePanel} from "./showback/Panel";
import {OwnerSources} from "./OwnerSources";
import { FocusPreview } from "./FocusPreview";
import { AccountSetup,LedgerStatus } from "./AccountSetup";
import { BusinessBook } from "./BusinessBook";
import { businessPage,type useOwnerBook } from "./owner-book";
import { purposeOf } from "../planning/purposes";
import { useOperatingMode } from "../service/context";
import { text as t } from "../shared/copy";
import type { Locale } from "../shared/types";
import { AWSConnection } from "../modules/onboarding/setup/AWSConnection";
import "../modules/onboarding/setup/cloud.css";
import CostExplorer from "../modules/sources/pages/cost-explorer/Screen";
import { ownerCostPage } from "../service/owner";
import "./owner-workspace.css";

type Props = {
  ledger?:ReturnType<typeof useOwnerBook>;
  id: string;
  hash: string;
  l: Locale;
  csrf: string;
  onState: (state:string, items:string[])=>void;
};

export function OwnerWorkspace({ledger,id,hash,l,csrf,onState}: Props) {
  const {profile}=useOperatingMode();
  const [path,query]=hash.split("?");
  const params=new URLSearchParams(query);
  const root=["#/customers","#/contracts","#/invoices"].includes(path) && [...params.keys()].every(k=>["lang","billing","focus-aws-month","service"].includes(k));
  const settlement=id==="B08"&&path==="#/billing-runs"&&!params.has("schedule");
  const needsBook=settlement||id==="B03"||id==="S01"||(root&&businessPage(id,params));
  const reload=ledger?.reload;
  useEffect(()=>{
    if(needsBook&&reload&&!ledger?.ready&&!ledger?.busy&&!ledger?.error)void reload();
  },[needsBook,reload,ledger?.ready,ledger?.busy,ledger?.error]);
  if((id==="B03"||settlement)&&ledger)return ledger.ready?<PrivatePanel key={JSON.stringify([csrf,hash])} l={l} ledger={ledger} settlement={settlement} params={params} initial={params.get("source")??""}/>:<section className="owner-sheet"><LedgerStatus l={l} {...ledger}/></section>;
  if(root && ledger && businessPage(id,params))return !ledger.ready?<section className="owner-sheet"><LedgerStatus l={l} {...ledger}/></section>:<BusinessBook id={id} l={l} {...ledger}/>;
  if(ledger?.book.file && (["U01","S03","R01"].includes(id) || id==="S04" && ownerCostPage(hash) || root && id==="I01")) {
    return <FocusPreview id={id} l={l} view={ledger.book.file} update={ledger.update}/>;
  }
  if(root && id==="I01" && path==="#/invoices")return <CostExplorer locale={l} mode="statement" onState={onState}/>;
  if (id==="U01") return <CostExplorer locale={l} mode="home" onState={onState}/>;
  if(id==="S02" && ledger)return <AccountSetup l={l} {...ledger}/>;
  const guide:Record<string,string>={
    S04:t(l,"Choose a month and a comparison month, then search for a service below.","조회 월과 비교 월을 선택하세요. 아래에서 서비스 이름을 검색하면 해당 비용만 볼 수 있습니다.","اختر شهر العرض وشهر المقارنة ثم ابحث عن خدمة أدناه."),
    S01:t(l,"Check your active connection. Add another account to collect FOCUS costs automatically.","자동 수집 중인 계정과 마지막 확인 시각입니다. 계정 추가에서 다른 클라우드의 자동 수집을 설정하세요.","تحقق من الحساب ووقت آخر تحقق. راجع سجل الجمع للأشهر المفقودة."),
    S03:t(l,"Check the monthly status and row counts. Select a collected month to see service costs.","월별 수집 상태와 행 수를 확인하세요. 수집된 달을 선택하면 서비스별 비용이 열립니다.","راجع حالة الجمع وعدد الصفوف لكل شهر. اختر شهرًا جُمعت بياناته لعرض تكاليف الخدمات."),
    R01:t(l,"Review billed costs and monthly changes. Select a month for the service breakdown.","월별 비용과 전월 대비 증감액을 확인하세요. 청구 월을 선택하면 서비스별 내역이 열립니다.","راجع التكاليف والتغيّر الشهري. اختر شهرًا لعرض التفاصيل حسب الخدمة.")
  };
  const available=guide[id] && (id!=="S04" && id!=="S01" || ownerCostPage(hash));
  const connection=id==="S01";
  const imports=<a href={"#/imports?lang="+l}>{t(l,"Collection history","수집 내역 보기","عرض سجل الجمع")}</a>;
  const account=<a href={"#/connections?lang="+l}>{t(l,"Check connection","연결 상태 확인","تحقق من الاتصال")}</a>;
  const costs=<a href={"#/source-data?view=overview&lang="+l}>{t(l,"View AWS costs","AWS 비용 보기","عرض تكاليف AWS")}</a>;
  if (available) return <div className="owner-view">
    <div className="owner-guide"><p>{guide[id]}</p>{connection?<a href={"#/onboarding?lang="+l}>{t(l,"Add account","계정 추가","إضافة حساب")}</a>:id==="S04" ? imports : account}</div>
    {connection&&ledger&&(!ledger.ready||ledger.sources.length>0)&&<section className="owner-sheet">{!ledger.ready?<LedgerStatus l={l} {...ledger}/>:<OwnerSources l={l} {...ledger}/>}</section>}
    {connection?<AWSConnection l={l} csrf={csrf} onState={onState}/>:
      <CostExplorer locale={l} mode={id==="S03"?"collection":id==="R01"?"report":undefined} onState={onState}/>}
  </div>;
  const invoice=["I01","I02","I03","I04","B10","B11"].includes(id);
  const purpose=id==="B11"?t(l,"Review invoice inquiries and corrections.","청구서 문의와 정정 요청을 검토합니다.","راجع استفسارات الفواتير وطلبات التصحيح.")
    :id==="U02"?t(l,"Check deadlines and monthly closing progress.","월별 마감 기한과 진행 상황을 확인합니다.","راجع مواعيد الإقفال الشهري وتقدمه.")
    :id==="P06" || guide[id]?undefined:purposeOf(l,id,profile);
  const limitation=invoice
    ? t(l,"Issued invoices are unavailable. Create a draft in Client billing.","발행된 청구서 조회는 지원하지 않습니다. 고객 청구 화면에서 초안을 작성할 수 있습니다.","الفواتير الصادرة غير متاحة. أنشئ مسودة في فوترة العملاء.")
    : t(l,"Check collections in Personal costs or create drafts in Client billing.","개인 비용에서 수집 내역을 확인하거나 고객 청구에서 청구서 초안을 작성하세요.","راجع سجل الجمع في تكاليفي أو أنشئ مسودات في فوترة العملاء.");
  return <section className="src-box private-unavailable">
    <h2>{t(l,"Unavailable in this workspace","현재 작업 공간에서 지원하지 않는 기능입니다","هذه الميزة غير متاحة في مساحة العمل الحالية")}</h2>
    <p>{limitation}</p>
    {purpose && <details><summary>{t(l,"About this feature","기능 안내","عن الميزة")}</summary><p>{purpose}</p></details>}
    <div className="private-home-actions">{id.startsWith("P") || id.startsWith("M")?account:costs}{imports}</div>
  </section>;
}
