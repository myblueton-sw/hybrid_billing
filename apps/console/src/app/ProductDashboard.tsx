import { displayAmount } from "./ScenarioFields";
import { Choice, Alternatives, Validation, usd } from "./CommitmentView";
import { Icon } from "../shared/controls/Icon";
import { useState } from "react";
import {
  aggregate,
  peakIndex,
  group,
  type Report,
  type Stream,
} from "./product-analysis";
import type { Translate } from "./ProductIntelligence";

type Summary = ReturnType<typeof aggregate>;
const money = (v: bigint | null) => (v === null ? "—" : usd(v));
const colors = [
  "var(--chart-series-1)",
  "var(--chart-series-2)",
  "var(--chart-series-3)",
  "var(--chart-series-4)",
  "var(--chart-series-5)",
  "var(--chart-other)",
];
function trend(points: bigint[], w: number, h: number, max: number) {
  return points
    .map((v, i) =>
      [(w * i) / (points.length - 1), h - (h * Number(v)) / max].join(","),
    )
    .join(" ");
}
function chartLabel(n: number) {
  return new Intl.NumberFormat("en-US", {
    notation: "compact",
    maximumFractionDigits: 1,
  }).format(n / 1e6);
}
function History({ data, t }: { data: Summary; t: Translate }) {
  const max = Math.max(1, ...data.daily.map(Number)) * 1.08;
  const path = trend(data.daily, 600, 150, max);
  const peak = peakIndex(data.daily);
  const day = new Date(Date.UTC(2026, 6, peak + 1)).toISOString().slice(5, 10);
  return (
    <section className="pc-panel pc-history">
      <h4>
        {t("Daily cost", "일별 비용 추이", "التكلفة اليومية")}{" "}
        <small>
          {t("Peak", "최고", "الذروة")}{" "}
          <bdi dir="ltr">
            {day} · {money(data.daily[peak])}
          </bdi>
        </small>
      </h4>
      <div dir="ltr" className="pc-plot">
        <div>
          {[1, 0.75, 0.5, 0.25, 0].map((n) => (
            <span key={n}>{chartLabel(max * n)}</span>
          ))}
        </div>
        <svg
          viewBox="0 0 600 150"
          preserveAspectRatio="none"
          role="img"
          aria-label={t(
            "July to September, USD",
            "7월부터 9월까지 일별 비용, 달러",
            "من يوليو إلى سبتمبر بالدولار",
          )}
        >
          {[0, 37.5, 75, 112.5, 150].map((y) => (
            <path
              key={y}
              d={"M0 " + y + "h600"}
              stroke="var(--border-divider)"
            />
          ))}
          <polygon
            points={"0,150 " + path + " 600,150"}
            fill="var(--chart-series-1)"
            fillOpacity=".12"
          />
          <polyline
            points={path}
            stroke="var(--chart-series-1)"
            fill="none"
            strokeWidth="2.3"
            strokeLinejoin="round"
            vectorEffect="non-scaling-stroke"
          />
        </svg>
        <div>
          {["07-01", "07-16", "08-01", "08-16", "09-01", "09-15", "09-30"].map(
            (x) => (
              <span key={x}>{x}</span>
            ),
          )}
        </div>
      </div>
    </section>
  );
}
function Providers({ data, t }: { data: Summary; t: Translate }) {
  const parts = group(data.rows, (r) => r.provider);
  const shares = parts.map((p) =>
    data.total ? (Number(p.total) / Number(data.total)) * 100 : 0,
  );
  return (
    <section className="pc-panel">
      <h4>{t("Cost by provider", "공급자별 비용", "التكلفة حسب المزوّد")}</h4>
      <div className="pc-mix">
        <div className="pc-ring">
          <svg viewBox="0 0 100 100" aria-hidden="true">
            {parts.map((p, i) => (
              <circle
                key={p.rows[0].provider}
                cx="50"
                cy="50"
                r="42"
                fill="none"
                stroke={colors[i]}
                strokeWidth="13"
                pathLength="100"
                transform="rotate(-90 50 50)"
                strokeDasharray={shares[i] + " 100"}
                strokeDashoffset={
                  -shares.slice(0, i).reduce((a, b) => a + b, 0)
                }
              />
            ))}
          </svg>
          <div>
            <strong>{parts.length}</strong>
            {t("Providers", "공급자", "مزوّدون")}
          </div>
        </div>
        <div>
          {parts.map((p, i) => (
            <div className="pc-share" key={p.rows[0].provider}>
              <i style={{ background: colors[i] }} />
              <bdi>{p.rows[0].provider}</bdi>
              <bdi dir="ltr">{money(p.total)}</bdi>
              <bdi dir="ltr">
                {data.total ? shares[i].toFixed(1) + "%" : "—"}
              </bdi>
            </div>
          ))}
        </div>
      </div>
    </section>
  );
}
function Items({ data, t }: { data: Summary; t: Translate }) {
  return (
    <div className="pc-detail">
      {data.rows.map((s) => (
        <Alternatives key={s.resource} s={s} t={t} />
      ))}
      <p>
        {t(
          "October cost after selection",
          "선택 후 10월 비용",
          "تكلفة أكتوبر بعد الاختيار",
        )}{" "}
        <bdi>{money(data.after)}</bdi>
      </p>
      <strong>
        {t(
          "Jul–Sep scenario · separate from October",
          "7~9월 가상 시나리오 · 10월 절감액과 별도",
          "سيناريو يوليو إلى سبتمبر منفصل عن أكتوبر",
        )}
      </strong>
      <p>
        {t("Usage reduction", "사용량 감축", "خفض الاستخدام")}{" "}
        <bdi>{money(data.volume)}</bdi> ·{" "}
        {t(
          "Remaining usage repricing",
          "잔여 사용량 단가 변경",
          "تغيير سعر الاستخدام المتبقي",
        )}{" "}
        <bdi>{money(data.rate)}</bdi>
      </p>
      <p dir="ltr">
        {data.monthly.map((v, i) => (
          <span key={i}>
            2026-0{i + 7} · {money(v)}{" "}
          </span>
        ))}
      </p>
    </div>
  );
}
function Products({ parts, t }: { parts: Summary[]; t: Translate }) {
  const [order, sort] = useState<"total" | "forecast" | "after" | "commitment">(
    "commitment",
  );
  const [page, move] = useState(0);
  const [open, toggle] = useState("");
  const sorted = [...parts].sort((a, b) => {
    const x = a[order],
      y = b[order];
    return x === null ? Number(y !== null) : y === null ? -1 : Number(y - x);
  });
  const headers = {
    total: t("3-month cost", "3개월 비용", "تكلفة 3 أشهر"),
    forecast: t("October forecast", "10월 예측", "توقع أكتوبر"),
    after: t("After selection", "선택 후 비용", "بعد الاختيار"),
    commitment: t("October savings", "10월 절감액", "توفير أكتوبر"),
  };
  return (
    <section className="pc-panel pc-products">
      <h4>
        {t("Compare commitments", "제품별 약정 비교", "مقارنة الالتزامات")} (
        {parts.length}){" "}
        <small>
          {t(
            "Select a product for details",
            "제품을 선택하면 상세 내역이 열립니다",
            "اختر منتجًا للتفاصيل",
          )}{" "}
          · USD
        </small>
      </h4>
      <select
        className="pc-mobile-sort"
        aria-label={t("Sort descending", "내림차순 정렬", "ترتيب تنازلي")}
        value={order}
        onChange={(e) => {
          sort(e.target.value as keyof typeof headers);
          move(0);
        }}
      >
        {Object.entries(headers).map(([key, label]) => (
          <option key={key} value={key}>
            {label}
          </option>
        ))}
      </select>
      <div className="pc-scroll">
        <table>
          <thead>
            <tr>
              <th>{t("Product", "제품", "المنتج")}</th>
              <th>
                {t("Best option", "최저 비용 선택", "الخيار الأقل تكلفة")}
              </th>
              {(Object.keys(headers) as (keyof typeof headers)[]).map((k) => (
                <th key={k} aria-sort={order === k ? "descending" : "none"}>
                  <button
                    type="button"
                    onClick={() => {
                      sort(k);
                      move(0);
                    }}
                  >
                    {headers[k]} {order === k && <Icon name="chevron-down" />}
                  </button>
                </th>
              ))}
            </tr>
          </thead>
          {sorted.slice(page * 8, page * 8 + 8).map((x) => {
            const s = x.rows[0],
              id = s.provider + ":" + s.service;
            return (
              <tbody key={id}>
                <tr>
                  <td>
                    <button
                      type="button"
                      aria-expanded={id === open}
                      onClick={() => toggle(open === id ? "" : id)}
                    >
                      <Icon name="chevron-down" /> <bdi>{s.service}</bdi>
                    </button>
                    <small>{s.provider}</small>
                  </td>
                  <td
                    data-label={t(
                      "Best option",
                      "최저 비용 선택",
                      "الخيار الأقل تكلفة",
                    )}
                  >
                    <Choice data={x} t={t} />
                  </td>
                  {(Object.keys(headers) as (keyof typeof headers)[]).map(
                    (k) => (
                      <td
                        key={k}
                        data-label={headers[k]}
                        className={"pc-col-" + k}
                      >
                        <bdi dir="ltr">{money(x[k])}</bdi>
                      </td>
                    ),
                  )}
                </tr>
                {open === id && (
                  <tr>
                    <td colSpan={6}>
                      <Items data={x} t={t} />
                    </td>
                  </tr>
                )}
              </tbody>
            );
          })}
        </table>
      </div>
      <footer>
        <button type="button" disabled={!page} onClick={() => move(page - 1)}>
          {t("Previous", "이전", "السابق")}
        </button>
        <bdi>
          {page + 1} / {Math.ceil(parts.length / 8)}
        </bdi>
        <button
          type="button"
          disabled={(page + 1) * 8 >= parts.length}
          onClick={() => move(page + 1)}
        >
          {t("Next", "다음", "التالي")}
        </button>
      </footer>
    </section>
  );
}
function Insight({
  parts,
  report,
  prompt,
  t,
}: {
  parts: Summary[];
  report: Report;
  prompt: string;
  t: Translate;
}) {
  const { focus, check } = report.assistant;
  const metric =
    focus === "forecast"
      ? "forecast"
      : focus === "cost"
        ? "total"
        : "commitment";
  const leader = parts
    .filter((x) => x[metric] !== null)
    .sort((a, b) => Number(b[metric]! - a[metric]!))[0];
  const daily = aggregate(parts.flatMap((x) => x.rows)).daily;
  const peak = peakIndex(daily);
  const peakDate = new Date(Date.UTC(2026, 6, peak + 1))
    .toISOString()
    .slice(5, 10);
  const driver = [...parts].sort((a, b) =>
    Number(b.daily[peak] * 92n - b.total - (a.daily[peak] * 92n - a.total)),
  )[0];
  const recommendations = {
    coverage: t(
      "Check existing coverage before changing rates.",
      "기존 약정 적용분을 먼저 확인하세요.",
      "راجع التغطية الحالية قبل تغيير الأسعار.",
    ),
    utilization: t(
      "Verify usage before removing capacity.",
      "사용량을 줄이기 전에 실제 가동률을 확인하세요.",
      "تحقق من الاستخدام قبل خفض السعة.",
    ),
    change: t(
      "Check the price and usage changes on peak days.",
      "최고 비용일의 단가와 사용량을 비교하세요.",
      "قارن الأسعار والاستخدام في أيام الذروة.",
    ),
    concentration: t(
      "Check the largest product first.",
      "비용이 가장 큰 제품부터 점검하세요.",
      "راجع المنتج الأعلى تكلفة أولاً.",
    ),
    rates: t(
      "Compare rates for the same unit.",
      "같은 단위의 단가를 비교하세요.",
      "قارن أسعار الوحدة نفسها.",
    ),
    baseline: t(
      "Check weekday trends against the September backtest.",
      "요일별 추세와 9월 예측 오차를 확인하세요.",
      "راجع اتجاهات أيام الأسبوع ونتائج اختبار سبتمبر.",
    ),
    history: t(
      "Check the daily history.",
      "일별 이력을 확인하세요.",
      "تحقق من السجل اليومي.",
    ),
  };
  const title =
    metric === "total"
      ? t("Highest cost", "최대 비용", "أعلى تكلفة")
      : metric === "forecast"
        ? t("Highest forecast", "최대 예상 비용", "أعلى تكلفة متوقعة")
        : t(
            "Largest October savings",
            "10월 최대 약정 절감액",
            "أعلى توفير في أكتوبر",
          );
  return (
    <section className="pc-insight">
      <span aria-hidden="true">
        <Icon name="status-info" />
      </span>
      <div>
        <small>
          {focus && check
            ? t(
                "Qwen · suggested check",
                "Qwen · 추천 점검 항목",
                "Qwen · فحص مقترح",
              )
            : t(
                "Qwen unavailable · calculated results",
                "Qwen 연결 불가 · 계산 결과",
                "Qwen غير متاح · نتائج محسوبة",
              )}{" "}
          · <bdi>{prompt}</bdi>
        </small>
        <p>
          {leader && (metric !== "commitment" || leader.commitment! > 0n) ? (
            <>
              <strong>
                <bdi>
                  {leader.rows[0].provider} · {leader.rows[0].service}
                </bdi>
              </strong>{" "}
              · {title} <bdi dir="ltr">{money(leader[metric])} USD</bdi>.{" "}
            </>
          ) : (
            t(
              "No positive savings verified. ",
              "확인된 양수 절감액이 없습니다. ",
              "لا يوجد توفير إيجابي مؤكّد. ",
            )
          )}
          {check && recommendations[check]}
          {check === "change" && driver.daily[peak] * 92n > driver.total && (
            <span>
              {" "}
              <bdi>{peakDate}</bdi> ·{" "}
              {t(
                "Largest excess over its daily average",
                "일평균 대비 증가액 1위",
                "أكبر زيادة عن المتوسط اليومي",
              )}{" "}
              <bdi>
                {driver.rows[0].provider} · {driver.rows[0].service}
              </bdi>
            </span>
          )}
        </p>
      </div>
    </section>
  );
}
export function ProductDashboard({
  report,
  t,
  prompt,
}: {
  report: Report;
  t: Translate;
  prompt: string;
}) {
  const [provider, chooseProvider] = useState("");
  const [affiliate, chooseAffiliate] = useState("");
  const [query, search] = useState("");
  const pick = (
    k: "provider" | "affiliate",
    label: string,
    value: string,
    set: (s: string) => void,
  ) => (
    <select
      aria-label={label}
      value={value}
      onChange={(e) => set(e.target.value)}
    >
      <option value="">{label}</option>
      {[...new Set(report.streams.map((s) => s[k]))].sort().map((v) => (
        <option key={v}>{v}</option>
      ))}
    </select>
  );
  const rows = report.streams.filter(
    (s) =>
      (!provider || s.provider === provider) &&
      (!affiliate || s.affiliate === affiliate) &&
      [s.service, s.region, s.resource, s.sku].some((v) =>
        v.toLowerCase().includes(query.trim().toLowerCase()),
      ),
  );
  const data = aggregate(rows);
  const parts = group(rows, (s) => s.provider + ":" + s.service);
  const change =
    data.monthly[1] === 0n
      ? "—"
      : (data.delta > 0n ? "+" : "") +
        ((100 * Number(data.delta)) / Number(data.monthly[1])).toFixed(1) +
        "%";

  return (
    <>
      <div className="pc-filters">
        {pick(
          "provider",
          t("All providers", "전체 공급자", "كل المزوّدين"),
          provider,
          chooseProvider,
        )}
        {pick(
          "affiliate",
          t("All affiliates", "전체 계열사", "كل الشركات"),
          affiliate,
          chooseAffiliate,
        )}
        <input
          type="search"
          aria-label={t("Search products", "제품 검색", "بحث المنتجات")}
          value={query}
          onChange={(e) => search(e.target.value)}
          placeholder={t(
            "Product, SKU, region or resource",
            "제품, SKU, 리전, 리소스 검색",
            "المنتج أو المنطقة أو المورد",
          )}
        />
        <button
          className="pc-link"
          type="button"
          onClick={() => {
            chooseProvider("");
            chooseAffiliate("");
            search("");
          }}
        >
          {t("Reset", "초기화", "إعادة ضبط")}
        </button>
        <small>
          <bdi>2026-07-01 — 2026-09-30</bdi> ·{" "}
          {displayAmount(String(rows.length * 92), 0)} {t("rows", "행", "صفوف")}
        </small>
      </div>
      {!rows.length ? (
        <p role="status">
          {t(
            "No matching products",
            "조건에 맞는 제품이 없습니다.",
            "لا توجد منتجات مطابقة",
          )}
        </p>
      ) : (
        <>
          <div className="pc-metrics">
            <div>
              <span>{t("3-month cost", "3개월 총비용", "تكلفة 3 أشهر")}</span>
              <strong dir="ltr">{money(data.total)}</strong>
              <small>
                {t("Products", "제품", "المنتجات")} {parts.length} · USD
              </small>
            </div>
            <div>
              <span>{t("September cost", "9월 비용", "تكلفة سبتمبر")}</span>
              <strong dir="ltr">{money(data.monthly[2])}</strong>
              <small>
                {t("vs August", "8월 대비", "مقارنة بأغسطس")}{" "}
                <bdi dir="ltr">{change}</bdi>
              </small>
            </div>
            <div>
              <span>
                {t("October forecast", "10월 예상 비용", "توقع أكتوبر")}
              </span>
              <strong dir="ltr">{money(data.forecast)}</strong>
              <small>
                <bdi dir="ltr">10-01 — 10-31</bdi> · UTC
              </small>
            </div>
            <div>
              <span>
                {t("October savings", "10월 약정 절감액", "توفير أكتوبر")}
              </span>
              <strong dir="ltr">{money(data.commitment)}</strong>
              <small>
                {t("Eligible resources", "약정 대상 리소스", "الموارد المؤهلة")}{" "}
                <bdi>
                  {data.eligible.length}/{data.rows.length}
                </bdi>
              </small>
            </div>
          </div>
          <Validation data={data} t={t} />
          <Insight parts={parts} report={report} prompt={prompt} t={t} />
          <Products
            key={JSON.stringify([provider, affiliate, query])}
            parts={parts}
            t={t}
          />
          <div className="pc-charts">
            <History data={data} t={t} />
            <Providers data={data} t={t} />
          </div>
          <details>
            <summary>
              {t(
                "Jul–Sep usage reduction and repricing",
                "7~9월 사용량 감축 및 단가 변경",
                "خفض الاستخدام وتغيير السعر من يوليو إلى سبتمبر",
              )}
            </summary>
            <p>
              {t(
                "Exclude existing commitments. Reprice only remaining usage at the CSV alternative rate. Do not add to October savings.",
                "기존 약정분을 제외하고 감축 후 남은 사용량에만 CSV 대체 단가를 적용했습니다. 10월 절감액과 합산하지 않습니다.",
                "نستثني الالتزامات الحالية ونسعّر المتبقي بالسعر البديل. لا يُجمع مع توفير أكتوبر.",
              )}
            </p>
            <p>
              {t("Usage reduction", "사용량 감축", "خفض الاستخدام")}{" "}
              <bdi>{money(data.volume)}</bdi> ·{" "}
              {t("Repricing", "단가 변경", "تغيير السعر")}{" "}
              <bdi>{money(data.rate)}</bdi> · {t("Total", "합계", "المجموع")}{" "}
              <bdi>{money(data.savings)}</bdi>
            </p>
          </details>
        </>
      )}
    </>
  );
}
