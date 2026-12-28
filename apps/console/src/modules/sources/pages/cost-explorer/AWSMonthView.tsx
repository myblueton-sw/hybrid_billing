import { useState } from "react";
import { text as t } from "../../../../shared/copy";
import type { Locale } from "../../../../shared/types";
import { RefreshButton } from "../../../../shared/controls/Button";
import { KpiGroup, KpiTile } from "../../../../shared/kpi/KpiTile";
import { Money } from "./Sum";
import { count, atPrecision, decimal } from "./focus-values";
import { xc } from "./copy";
import { comparison, type AWSMonth } from "./aws";

type Props = {
  months: AWSMonth[];
  params: URLSearchParams;
  change: (v: Record<string,string>) => void;
  l: Locale;
  refresh: () => void;
};

export default function AWSMonthView({ months, params, change, l, refresh }: Props) {
  const [search, setSearch] = useState("");
  const selected = months.find(x=>x.period===params.get("focus-aws-month")) ?? months[0];
  const candidates = months.filter(x=>x.period!==selected.period);
  const baseline = params.get("focus-aws-base");
  const base = baseline==="off" ? undefined : candidates.find(x=>x.period===baseline) ?? candidates.find(x=>x.period<selected.period);
  const m = selected.costs, prior = base?.costs;
  const compared = comparison(selected,base);
  const rows = compared.rows.filter(row=>row.name.toLowerCase().includes(search.trim().toLowerCase()));
  const label = xc.basisLabel(l,"billed_cost");
  const service = t(l,"AWS service","AWS 서비스","خدمة AWS");
  const delta = t(l,"Change","증감액","الفرق");
  const time = new Date(months[0].costs!.checked).toISOString().slice(0,16).replace("T"," ")+" UTC";
  const status = (x:AWSMonth) => x.state==="failed" ? t(l,"Verification failed","검증 실패","فشل التحقق")
    : x.state==="waiting" ? t(l,"Awaiting data","수집 대기","بانتظار البيانات")
    : x===months[0] ? t(l,"Month to date","월 누적","منذ بداية الشهر") : t(l,"Collected","수집 완료","تم الجمع");
  const option = (x:AWSMonth) => <option key={x.period} value={x.period}>{x.period} · {status(x)}</option>;
  const amount = (value?:bigint,currency?:string) => value===undefined || !currency ? "—" :
    <Money value={String(value)} currency={currency} locale={l}/>;
  const tile = (name:string,value?:bigint,currency?:string) => <KpiTile locale={l} label={name}
    value={value===undefined || !currency ? "—" : <bdi dir="ltr" title={decimal(String(value),l)}>{atPrecision(String(value),currency,l)}</bdi>}
    unit={value===undefined ? undefined : currency}/>;
  return <div className="src-containers cx-explorer owner-explorer" lang={l} dir={l==="ar"?"rtl":"ltr"} data-focus-state="loaded">
    <section className="src-box">
      <header className="cx-head">
        <div><h2>AWS · {label}</h2>
          <p>{t(l,"Last checked","마지막 확인","آخر تحقق")} <bdi>{time}</bdi></p>
        </div>
        <RefreshButton onClick={refresh}>{xc.refresh(l)}</RefreshButton>
      </header>
      <div className="cx-filters">
        <label>{t(l,"Month","조회 월","الشهر")}
          <select value={selected.period} onChange={e=>change({"aws-month":e.target.value,"aws-base":e.target.value===baseline?"":baseline??""})}>{months.map(option)}</select>
        </label>
        <label>{t(l,"Compare with","비교 월","مقارنة مع")}
          <select value={base?.period??"off"} onChange={e=>change({"aws-base":e.target.value})}>
            <option value="off">{t(l,"No comparison","비교 안 함","بدون مقارنة")}</option>
            {candidates.map(option)}
          </select>
        </label>
      </div>
      <KpiGroup className="cx-amounts" label={xc.summary(l)}>
        {tile(selected.period+" · "+status(selected),m?.sum,m?.currency)}
        {base && tile(base.period+" · "+status(base),prior?.sum,prior?.currency)}
        {compared.delta!==undefined && tile(delta,compared.delta,m?.currency)}
      </KpiGroup>
      {(selected.state==="failed" || base?.state==="failed") ? <p role="status">{t(l,"Report verification failed. Check the connection.","보고서를 검증하지 못했습니다. 연결 상태를 확인하세요.","تعذّر التحقق من التقرير. تحقق من الاتصال.")}</p> : (!m || (base && !prior)) ? <p role="status">{t(l,"AWS reports are checked every 15 minutes. Amounts appear after verification.","AWS 보고서를 15분마다 확인합니다. 파일이 도착하면 검증 후 금액이 표시됩니다.","نتحقق من تقارير AWS كل 15 دقيقة. تظهر المبالغ بعد التحقق من الملفات.")}</p>
        : prior && m.currency!==prior.currency ? <p role="status">{t(l,"Currencies differ. Change is unavailable.","통화가 달라 증감액을 계산할 수 없습니다.","لا يمكن حساب الفرق بين عملتين مختلفتين.")}</p>
        : base && (selected===months[0] || base===months[0]) && <p className="cx-muted">{t(l,"The current month includes costs collected so far.","이번 달은 현재까지 수집된 누적 비용입니다.","يشمل الشهر الحالي التكاليف المجمعة حتى الآن.")}</p>}
    </section>
    {m && <section className="src-box cx-providers">
      <header className="cx-head">
        <div><h2>{t(l,"Cost by service","서비스별 비용","التكلفة حسب الخدمة")} ({count(rows.length,l)})</h2>
          <p>{m.period} · {t(l,"Services","서비스 수","عدد الخدمات")} {count(m.services.length,l)} · {t(l,"FOCUS rows","수집 행 수","صفوف FOCUS")} {count(m.rows,l)}</p>
        </div>
        <input type="search" aria-label={service} placeholder={t(l,"Search services","서비스 검색","بحث في الخدمات")} value={search} onChange={e=>setSearch(e.target.value)}/>
      </header>
      {rows.length ? <div className="cx-table-wrap" role="region" aria-label={service} tabIndex={0}>
        <table className="cx-table">
          <thead><tr><th scope="col">{service}</th><th scope="col" className="cx-num">{m.period}</th>
            {prior && <><th scope="col" className="cx-num">{prior.period}</th><th scope="col" className="cx-num">{delta}</th></>}
          </tr></thead>
          <tbody>{rows.map(r=><tr key={r.name}><th scope="row"><bdi>{r.name}</bdi></th>
            <td className="cx-num" data-label={m.period}>{amount(r.value,m.currency)}</td>
            {prior && <><td className="cx-num" data-label={prior.period}>{amount(r.previous,prior.currency)}</td>
              <td className="cx-num" data-label={delta}>{amount(r.delta,m.currency)}</td></>}
          </tr>)}</tbody>
        </table>
      </div> : <p role="status">{t(l,"No matching services","검색한 서비스가 없습니다.","لا توجد خدمات مطابقة")}</p>}
    </section>}
  </div>;
}
