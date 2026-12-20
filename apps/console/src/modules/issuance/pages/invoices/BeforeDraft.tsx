import type { Locale } from "../../../../shared/types";
import { RowBadge } from "../../../calculation/pages/billing-runs/RunParts";
import type { Documents, RunRead } from "./api";
import { chargeHref, monthHref, scopeOf } from "./model";
import { Amount } from "./Parts";

export function BeforeDraft({ l, docs, run, query, names }: {
  l: Locale; docs: Documents; run: RunRead | null; query: URLSearchParams; names: ReadonlyMap<string, string>;
}) {
  if (run?.kind !== "loaded") return null;
  const { period } = run.run;
  const { customer } = scopeOf(query);
  const existing = new Set(docs.rows.filter(d => d.period === period).map(d => d.contract));
  const rows = run.rows.filter(r => (!customer || customer === r.customer) && !existing.has(r.contract)
    && r.status !== "waived" && r.status !== "invoiced" && r.charge.length);
  if (!rows.length) return null;
  const text = (ko: string, en: string, ar: string) => l === "ko" ? ko : l === "ar" ? ar : en;
  return (
    <section className="i01-block i01-before" aria-labelledby="i01-before-title">
      <h2 id="i01-before-title">{text("청구 검토 현황", "Charge review", "مراجعة الرسوم")} · <bdi dir="ltr">{period}</bdi></h2>
      <ul>
        {rows.map(r => <li key={r.contract}>
          <div><strong><bdi>{names.get(r.customer) || r.customer}</bdi></strong><bdi>{r.name || r.contract}</bdi></div>
          <span><RowBadge l={l} status={r.status} /></span>
          <div>{r.charge.map(m => <Amount key={m.currency} amount={m.amount} currency={m.currency} />)}</div>
          <a href={chargeHref(period, r.contract, query)}>{text("서비스별 금액", "Service charges", "رسوم الخدمات")}</a>
        </li>)}
      </ul>
      <a href={monthHref(period, query)}>{run.partial ? text("전체 청구 실행 보기", "View full bill run", "عرض دورة الفوترة كاملة") : text("청구 실행 열기", "Open bill run", "فتح دورة الفوترة")}</a>
    </section>
  );
}
