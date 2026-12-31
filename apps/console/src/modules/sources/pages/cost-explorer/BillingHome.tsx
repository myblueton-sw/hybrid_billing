import { useEffect, useState } from "react";
import { useService } from "../../../../service/context";
import { text as t } from "../../../../shared/copy";
import type { Locale } from "../../../../shared/types";
import { RefreshButton } from "../../../../shared/controls/Button";
import { StatusBadge } from "../../../../shared/controls/StatusBadge";
import { validConnection, type Connection } from "../../../onboarding/setup/AWSConnection";
import { request } from "../live-imports/api";
import { atPrecision, decimal } from "./focus-values";
import { Money } from "./Sum";
import type { AWSMonth } from "./aws";
import { xc } from "./copy";

export function BillingHome({months,l,refresh}:{months:AWSMonth[];l:Locale;refresh:()=>void}) {
  const m=months[0].costs!;
  const csrf=useService()?.session.csrf;
  const [linked,setLinked]=useState<{snapshot:typeof m; suffix:string}>();
  useEffect(()=>{
    if (!csrf) return;
    const controller=new AbortController();
    request<Connection>("",controller.signal,{headers:{"X-CSRF-Token":csrf}},"/api/owner/connection")
      .then(d=>{
        if (!controller.signal.aborted && validConnection(d) && d.period===m.period && d.checked===m.checked &&
          d.revision===m.revision && d.rows===m.rows) setLinked({snapshot:m,suffix:d.accountSuffix});
      }).catch(()=>{if(!controller.signal.aborted) setLinked(undefined);});
    return ()=>controller.abort();
  },[csrf,m]);
  const explore="#/source-data?view=overview&lang="+l+"&focus-aws-month=";
  const value=String(m.sum);
  const checked=new Date(m.checked).toISOString().slice(0,16).replace("T"," ")+" UTC";
  return <div className="billing-home" lang={l} dir={l==="ar"?"rtl":"ltr"}>
    <section className="bh-summary">
      <header>
        <h2>{t(l,"AWS billed cost","AWS 청구 비용","التكلفة المفوترة من AWS")}</h2>
        <div className="bh-tools">
          <span>{t(l,"Last checked","마지막 확인","آخر تحقق")} <bdi>{checked}</bdi></span>
          <RefreshButton onClick={refresh}>{xc.refresh(l)}</RefreshButton>
        </div>
      </header>
      <div className="bh-total">
        <div>
          <strong><bdi>{m.period}</bdi> · {t(l,"Month to date","월 누적","منذ بداية الشهر")}</strong>
          <bdi dir="ltr" title={decimal(value,l)}>{atPrecision(value,m.currency,l)} <small>{m.currency}</small></bdi>
        </div>
        <div>
          <div className="private-home-actions"><a href={"#/connections?lang="+l}>{t(l,"Connected AWS account","연결된 AWS 계정","حساب AWS المتصل")} {linked?.snapshot===m && <bdi dir="ltr">•••• {linked.suffix}</bdi>}</a>
          <a href={"#/onboarding?lang="+l}>{t(l,"Add account","계정 추가","إضافة حساب")}</a></div>
          <p>{t(l,"AWS reports are checked every 15 minutes. Verified costs appear by month.","15분마다 AWS 보고서를 확인하고 검증이 끝난 달부터 금액을 표시합니다.","نتحقق من تقارير AWS كل 15 دقيقة ونعرض تكاليف كل شهر بعد التحقق.")}</p>
        </div>
      </div>
    </section>
    <section>
      <header><h2>{t(l,"Monthly costs","월별 비용","التكاليف الشهرية")}</h2>
        <a href={"#/imports?lang="+l}>{t(l,"Collection history","수집 내역","سجل الجمع")}</a>
      </header>
      <p>{t(l,"Select a collected month to compare service costs.","수집된 달을 선택해 서비스별 비용을 비교하세요.","اختر شهرًا جُمعت بياناته لمقارنة تكاليف الخدمات.")}</p>
      <table>
        <thead><tr><th scope="col">{t(l,"Month","청구 월","الشهر")}</th><th scope="col">{t(l,"Status","상태","الحالة")}</th><th scope="col">{xc.basisLabel(l,"billed_cost")}</th></tr></thead>
        <tbody>{months.map((x,i)=><tr key={x.period}>
          <th scope="row">{x.costs?<a href={explore+x.period}><bdi>{x.period}</bdi></a>:<bdi>{x.period}</bdi>}</th>
          <td><StatusBadge tone={x.costs?"success":x.state==="failed"?"danger":"neutral"}>{x.costs?
            i===0?t(l,"Month to date","월 누적","منذ بداية الشهر"):t(l,"Collected","수집 완료","تم الجمع")
            :x.state==="failed"?t(l,"Failed","검증 실패","فشل التحقق"):t(l,"Pending","수집 대기","قيد الانتظار")}</StatusBadge></td>
          <td>{x.costs?<Money value={String(x.costs.sum)} currency={x.costs.currency} locale={l}/>:"—"}</td>
        </tr>)}</tbody>
      </table>
    </section>
    <section>
      <header><h2>{t(l,"Top services by cost","비용 상위 서비스","الخدمات الأعلى تكلفة")}</h2>
        <a href={explore+m.period}>{t(l,"Explore costs","비용 탐색기","استكشاف التكاليف")}</a>
      </header>
      <p><bdi>{m.period}</bdi> · {t(l,"Up to five services by billed cost","청구 비용이 높은 순으로 최대 5개 표시","حتى خمس خدمات حسب التكلفة المفوترة")}</p>
      <table>
        <thead><tr><th scope="col">{t(l,"AWS service","AWS 서비스","خدمة AWS")}</th><th scope="col">{xc.basisLabel(l,"billed_cost")}</th></tr></thead>
        <tbody>{m.services.slice(0,5).map(row=><tr key={row.name}><th scope="row"><bdi>{row.name}</bdi></th>
          <td><Money value={String(row.value)} currency={m.currency} locale={l}/></td></tr>)}</tbody>
      </table>
    </section>
  </div>;
}
