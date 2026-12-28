import type { Locale } from "../../../../shared/types";
import { text as t } from "../../../../shared/copy";
import { RefreshButton } from "../../../../shared/controls/Button";
import { Money } from "./Sum";
import { xc } from "./copy";
import type { AWSMonth } from "./aws";

type Props={l:Locale;months:AWSMonth[];params:URLSearchParams;change:(v:Record<string,string>)=>void;refresh:()=>void};

export function PersonalStatement({l,months,params,change,refresh}:Props) {
  const period=params.get("focus-aws-month")??months[0].period;
  const received=months.filter(x=>x.costs);
  const m=received.find(x=>x.period===period)?.costs;
  return <section className="owner-sheet personal-statement">
    <header>
      <label>{t(l,"Billing month","청구 월","شهر الفوترة")}
        {received.length===1 && m?<strong><bdi>{period}</bdi></strong>:
          <select value={m?period:""} onChange={e=>change({"aws-month":e.target.value})}>
            {!m&&<option value="" disabled>{t(l,"Select month","월 선택","اختر الشهر")}</option>}
            {received.map(x=><option key={x.period}>{x.period}</option>)}
          </select>}
      </label>
      <div className="statement-tools"><a href={"#/onboarding?lang="+l}>{t(l,"Add account","계정 추가","إضافة حساب")}</a><RefreshButton onClick={refresh}>{xc.refresh(l)}</RefreshButton></div>
    </header>
    {m?<><div className="statement-summary"><div>
      <h2>{t(l,"AWS cost statement","AWS 비용 명세","كشف تكاليف AWS")}</h2>
      <p>{m===months[0].costs && t(l,"Month to date · ","이번 달 누적 · ","منذ بداية الشهر · ")}
        {t(l,"Based on collected costs, not an issued invoice.","수집한 비용을 기준으로 한 참고용 명세입니다. AWS 발행 청구서와 다를 수 있습니다.","كشف استرشادي مبني على التكاليف المجمعة وليس فاتورة صادرة.")}</p>
      </div><strong className="owner-amount"><Money value={String(m.sum)} currency={m.currency} locale={l}/></strong></div>
      <table>
        <thead><tr><th scope="col">{t(l,"Service","서비스","الخدمة")}</th><th scope="col">{xc.basisLabel(l,"billed_cost")}</th></tr></thead>
        <tbody>{m.services.map(row=><tr key={row.name}><th scope="row"><bdi>{row.name}</bdi></th><td><Money value={String(row.value)} currency={m.currency} locale={l}/></td></tr>)}</tbody>
      </table>
      <div className="private-home-actions"><a href={"#/source-data?view=overview&lang="+l+"&focus-aws-month="+period}>{t(l,"Compare monthly costs","월별 비용 비교","مقارنة التكاليف الشهرية")}</a><a href={"#/imports?lang="+l}>{t(l,"Collection history","수집 내역","سجل الجمع")}</a></div>
    </>:<p role="status">{t(l,"No verified costs for this month.","선택한 달에 검증된 비용이 없습니다.","لا توجد تكاليف موثقة لهذا الشهر.")}</p>}
    {!m&&<a href={"#/imports?lang="+l}>{t(l,"Check collection history","수집 내역 확인","مراجعة سجل الجمع")}</a>}
  </section>;
}
