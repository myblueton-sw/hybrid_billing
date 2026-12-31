import type { Locale } from "../../../../shared/types";
import { RowBadge } from "../../../calculation/pages/billing-runs/RunParts";
import type { Documents, RunRead } from "./api";
import { monthHref, scopeOf } from "./model";
import { Amount } from "./Parts";

export function reviewRows(docs: Documents, run: Extract<RunRead, { kind: "loaded" }>) {
  const existing = new Set(docs.rows.filter(d => d.period === run.run.period).map(d => d.contract));
  return run.rows.filter(r => !existing.has(r.contract)
    && r.status !== "waived" && r.status !== "invoiced" && r.charge.length);
}

export function BeforeDraft({ l, docs, run, query, names }: {
  l: Locale; docs: Documents; run: RunRead | null; query: URLSearchParams; names: ReadonlyMap<string, string>;
}) {
  if (run?.kind !== "loaded") return null;
  const { period } = run.run;
  const { customer } = scopeOf(query);
  const rows = reviewRows(docs, run).filter(r => !customer || customer === r.customer);
  if (!rows.length) return null;
  const text = (ko: string, en: string, ar: string) => l === "ko" ? ko : l === "ar" ? ar : en;
  const month = monthHref(period,query);
  return (
    <section className="i01-block i01-before" aria-labelledby="i01-before-title">
      <h2 id="i01-before-title">{text("청구 검토 현황", "Charge review", "مراجعة الرسوم")} · <bdi dir="ltr">{period}</bdi></h2>
      <ul>
        {rows.map(r => <li key={r.contract}>
          <div><strong><bdi>{names.get(r.customer) || r.customer}</bdi></strong><bdi>{r.name || r.contract}</bdi></div>
          <span><RowBadge l={l} status={r.status} /></span>
          <div>{r.adjustmentBlocked ? text("조정 확인 필요","Check adjustments","تحقق من التسويات") : (r.adjusted ?? r.charge).map(m => <Amount key={m.currency} amount={m.amount} currency={m.currency} />)}</div>
          <a href={month + (month.includes("?")?"&":"?")+"row="+encodeURIComponent(r.contract)}>{text("요금 검토", "Review charges", "مراجعة الرسوم")}</a>
        </li>)}
      </ul>
      <a href={monthHref(period, query)}>{run.partial ? text("전체 청구 실행 보기", "View full bill run", "عرض دورة الفوترة كاملة") : text("청구 실행 열기", "Open bill run", "فتح دورة الفوترة")}</a>
    </section>
  );
}
