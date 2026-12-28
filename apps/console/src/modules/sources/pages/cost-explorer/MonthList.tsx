import type { Locale } from "../../../../shared/types";
import { text as t } from "../../../../shared/copy";
import { RefreshButton } from "../../../../shared/controls/Button";
import { count } from "./focus-values";
import { Money } from "./Sum";
import { comparison, type AWSMonth } from "./aws";
import { xc } from "./copy";

type Props = { months:AWSMonth[]; mode:"collection"|"report"; l:Locale; refresh:()=>void };

export function MonthList({months,mode,l,refresh}: Props) {
  const report=mode==="report";
  const title=report ? t(l,"Monthly AWS costs","AWS 월별 비용","تكاليف AWS الشهرية") : t(l,"AWS FOCUS collection","AWS FOCUS 수집 내역","سجل جمع AWS FOCUS");
  const columns=[
    t(l,"Billing month","청구 월","شهر الفوترة"),
    t(l,"Status","상태","الحالة"),
    report ? xc.basisLabel(l,"billed_cost") : t(l,"Rows collected","수집 행 수","الصفوف المجمّعة"),
    report ? t(l,"Change from prior month","전월 대비 증감액","الفرق عن الشهر السابق") : t(l,"Revision","반영 버전","الإصدار")
  ];
  return <section className="src-box cx-explorer private-months">
    <header className="cx-head">
      <div><h2>{title}</h2>
        <p>{t(l,"Last checked","마지막 확인","آخر تحقق")} <bdi>{new Date(months[0].costs!.checked).toISOString().slice(0,16).replace("T"," ")} UTC</bdi></p>
      </div>
      <RefreshButton onClick={refresh}>{xc.refresh(l)}</RefreshButton>
    </header>
    <div className="cx-table-wrap" role="region" aria-label={title} tabIndex={0}>
      <table className="cx-table">
        <thead><tr>{columns.map((v,i)=><th key={v} scope="col" className={i>1?"cx-num":undefined}>{v}</th>)}</tr></thead>
        <tbody>{months.map((month,i)=>{
          const m=month.costs;
          const date=new Date(month.period+"-01T00:00:00Z");
          date.setUTCMonth(date.getUTCMonth()-1);
          const prev=months.find(x=>x.period===date.toISOString().slice(0,7));
          const delta=report && prev ? comparison(month,prev).delta : undefined;
          const status=month.state==="failed"?t(l,"Verification failed","검증 실패","فشل التحقق")
            : !m?t(l,"Awaiting data","수집 대기","بانتظار البيانات")
            : i===0?t(l,"Month to date","월 누적","منذ بداية الشهر"):t(l,"Collected","수집 완료","تم الجمع");
          return <tr key={month.period}>
            <th scope="row"><a href={"#/source-data?view=overview&lang="+l+"&focus-aws-month="+month.period}><bdi>{month.period}</bdi></a></th>
            <td data-label={columns[1]}>{status}</td>
            <td data-label={columns[2]} className="cx-num">{!m?"—":report?<Money value={String(m.sum)} currency={m.currency} locale={l}/>:count(m.rows,l)}</td>
            <td data-label={columns[3]} className="cx-num">{!m?"—":!report?count(m.revision,l):delta===undefined?"—":<Money value={String(delta)} currency={m.currency} locale={l}/>}</td>
          </tr>;
        })}</tbody>
      </table>
    </div>
    <p className="cx-muted">{report?t(l,"The current month is partial. Changes require verified amounts in the same currency.","이번 달은 누적 금액입니다. 같은 통화로 검증된 두 달만 비교합니다.","الشهر الحالي جزئي. تتطلب المقارنة مبالغ موثقة بالعملة نفسها."):t(l,"Reports are checked every 15 minutes. Select a month to see costs.","15분마다 보고서를 확인합니다. 청구 월을 선택하면 비용을 볼 수 있습니다.","يتم التحقق كل 15 دقيقة. اختر شهرًا لعرض التكاليف.")}</p>
  </section>;
}
