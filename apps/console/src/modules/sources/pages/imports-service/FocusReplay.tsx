import { useEffect, useState } from "react";
import { demoLoadCall } from "../../../../service/demo-load";
import type { Replay, ReplayRow } from "../../../../service/focus-replay";
import type { Session } from "../../../../service/api";
import { text } from "../../../../shared/copy";
import type { Locale } from "../../../../shared/types";
import { formatQuantity, sumDecimals } from "../../../calculation/pages/claim-history/model";
import "./replay.css";

export function FocusReplay({ l, session }: { l: Locale; session: Session }) {
  const [data, setData] = useState<Replay>();
  useEffect(() => {
    let active = true;
    if (session.workspace === "sample-workspace") void demoLoadCall("GET", session.csrf).then(a => {
      if (active && a.kind === "view") setData(a.view.replay);
    });
    return () => { active = false; };
  }, [session.csrf, session.workspace]);
  return data ? <ReplayTable l={l} data={data} /> : null;
}

export function ReplayTable({ l, data }: { l: Locale; data: Replay }) {
  const t = (en: string, ko: string, ar: string) => text(l, en, ko, ar);
  const [provider, setProvider] = useState("");
  const [month, setMonth] = useState("");
  const [category, setCategory] = useState("");
  const [scope, setScope] = useState("");
  const [search, setSearch] = useState("");
  const cost = (r: ReplayRow) => !r.currency ? "missing" : r.customer ? "assigned" : "held";
  const rows = data.rows.filter(r => (!provider || r.provider === provider) && (!month || r.month === month) &&
    (!category || r.category === category) && (!scope || cost(r) === scope) &&
    r.service.toLowerCase().includes(search.toLowerCase().trim()));
  const usd = rows.filter(r => r.currency === "USD");
  const count = (list: ReplayRow[]) => new Intl.NumberFormat(l).format(list.reduce((n,r) => n + r.rows, 0));
  const money = (v: string) => <bdi dir="ltr">{formatQuantity(v, l)}</bdi>;
  const billed = t("Billed cost", "공급자 청구 비용", "التكلفة المفوترة");
  const effective = t("Effective cost", "실효 비용", "التكلفة الفعلية");
  const services = t("Service", "서비스", "الخدمة");
  const contract = t("Contract", "계약", "العقد");
  const sourceRows = t("Source rows", "원본 행", "صفوف المصدر");
  const missing = t("Missing currency", "통화 누락", "العملة مفقودة");
  const all = t("All", "전체", "الكل");
  const select = (name: string, key: "provider" | "month" | "category", value: string, set: (v: string) => void) =>
    <label>{name}<select value={value} onChange={e => set(e.target.value)}><option value="">{all}</option>
      {[...new Set(data.rows.map(r => r[key]).filter(Boolean))].sort().map(v => <option key={v}>{v}</option>)}</select></label>;
  const labels: Record<string, string> = {
    Usage: t("Usage","사용료","الاستخدام"), Purchase: t("Purchase","구매","الشراء"), Credit: t("Credit","크레딧","الرصيد"),
    Tax: t("Tax","세금","الضريبة"), Adjustment: t("Adjustment","조정","التسوية")
  };
  return <section className="pv-section replay-cost" aria-labelledby="replay-title">
    <h3 id="replay-title">FOCUS 1.0 · {t("Source costs", "원본 비용", "تكاليف المصدر")}</h3>
    <p>{t("Original service costs in USD. Demo contracts use monthly totals for", "원본 비용은 USD 기준입니다. 데모 계약에 적용한 정산월", "تكاليف المصدر بالدولار الأمريكي. شهر تسوية العقود التجريبية")} <bdi>{data.period}</bdi>.
    {" "}{data.rows.some(r=>r.provider==="Oracle"&&r.customer) ? t("Google Cloud is billed as one monthly bundle. Oracle September 2024 USD usage groups networking and storage separately. Supplier taxes are excluded.", "Google Cloud는 월 단위로 묶어 계산합니다. Oracle의 2024년 9월 USD 사용료 중 네트워크와 스토리지는 각각 묶어 계산합니다. 공급자 세금은 제외합니다.", "تجمع خدمات Google Cloud في بند شهري واحد. يُجمع استخدام Oracle لشهر سبتمبر 2024 بالدولار الأمريكي للشبكات والتخزين كل على حدة. تُستبعد ضرائب المورد.")
      : t("Google Cloud is billed as one monthly bundle. Supplier taxes and Oracle are held for review.", "Google Cloud는 월 단위로 묶어 계산합니다. 공급자 세금과 Oracle은 청구에서 보류했습니다.", "تجمع خدمات Google Cloud في بند شهري واحد. أوقفت فوترة ضرائب المورد وOracle للمراجعة.")}</p>
    <div className="replay-filters">
      {select(t("Provider","공급자","المورد"),"provider",provider,setProvider)}
      {select(t("Source month","원본 청구월","شهر المصدر"),"month",month,setMonth)}
      {select(t("Category","서비스 분류","الفئة"),"category",category,setCategory)}
      <label>{t("Billing scope","청구 범위","نطاق الفوترة")}<select value={scope} onChange={e => setScope(e.target.value)}>
        <option value="">{all}</option><option value="assigned">{t("In calculation","계산 포함","ضمن الاحتساب")}</option>
        <option value="held">{t("Held","보류","معلق")}</option><option value="missing">{missing}</option>
      </select></label>
      <label>{services}<input type="search" value={search} onChange={e => setSearch(e.target.value)} /></label>
    </div>
    <dl aria-live="polite">
      <div><dt>{sourceRows}</dt><dd>{count(rows)}</dd></div>
      <div><dt>{billed} · USD</dt><dd>{usd.length ? money(sumDecimals(usd.map(r => r.billed))) : "—"}</dd></div>
      <div><dt>{effective} · USD</dt><dd>{usd.length ? money(sumDecimals(usd.map(r => r.effective))) : "—"}</dd></div>
      <div><dt>{missing}</dt><dd>{count(rows.filter(r => !r.currency))}</dd></div>
    </dl>
    {rows.length === 0 ? <p>{t("No matching services.", "조건에 맞는 서비스가 없습니다.", "لا توجد خدمات مطابقة.")}</p> :
    <div className="replay-scroll" tabIndex={0} role="region" aria-labelledby="replay-title">
      <table className="data-table"><thead><tr>
        <th scope="col">{services}</th><th scope="col">{sourceRows}</th>
        <th scope="col">{billed} · USD</th><th scope="col">{effective} · USD</th>
        <th scope="col">{t("Demo customer","데모 고객","العميل التجريبي")}</th>
      </tr></thead><tbody>{rows.map((r,i) => <tr key={i}>
        <th scope="row"><strong dir="auto">{r.service}</strong><small><bdi>{r.provider} · {r.month}</bdi> · {labels[r.charge] ?? r.charge}</small></th>
        <td>{count([r])}</td><td>{r.currency ? money(r.billed) : "—"}</td><td>{r.currency ? money(r.effective) : "—"}</td>
        <td>{!r.currency ? missing : !r.customer ? t("Held","보류","معلق") : <>
          <a href={`#/customers/${r.customer}?lang=${l}&period=${data.period}`}>{r.customer === "demo-retail" ? "Demo Retail" : r.customer === "demo-fintech" ? "Demo Fintech" : r.customer === "demo-media" ? "Demo Media" : r.customer === "sample-le-north" ? "North" : r.customer}</a>
          <small><a href={`#/contracts?lang=${l}&contract=${r.contract}`}>{contract}</a> · <a href={`#/approvals?lang=${l}&view=history&approval-q=${r.request}`}>{t("Approval","승인","الموافقة")}</a></small>
        </>}</td>
      </tr>)}</tbody></table>
    </div>}
    <p><a href={`#/billing-runs/${data.period}?lang=${l}`}>{t("View bill run","청구 실행 보기","عرض دورة الفوترة")}</a> · <a href="https://github.com/FinOps-Open-Cost-and-Usage-Spec/FOCUS-Sample-Data/tree/adbdd17a132984d6e8583c149c236d2199c3f5bc/FOCUS-1.0">FOCUS Sample Data · CC BY 4.0</a></p>
  </section>;
}
