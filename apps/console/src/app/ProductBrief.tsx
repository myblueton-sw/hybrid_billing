import { useState } from "react";
import {
  aggregate,
  best,
  drivers,
  group,
  micros,
  peakIndex,
  rankingFor,
  type Stream,
  type Report,
} from "./product-analysis";
import { exclusion, usd } from "./CommitmentView";
import type { Translate } from "./ProductIntelligence";
import "./product-brief.css";

type Part = ReturnType<typeof aggregate>;
const id = (x: Part) => x.rows[0].provider + " · " + x.rows[0].service;
const abs = (n: bigint) => (n < 0n ? -n : n);
const money = (n: bigint | null, signed = false) => (
  <bdi dir="ltr">
    {n === null ? "—" : (signed && n > 0n ? "+" : "") + usd(n)}
  </bdi>
);
function Drivers({ x, t }: { x: Part; t: Translate }) {
  const d = drivers(x, 1);
  const peak = peakIndex(x.daily);
  const date = new Date(Date.UTC(2026, 6, peak + 1)).toISOString().slice(5, 10);
  return (
    <div>
      <strong>
        {t("Cost drivers", "비용 증감 원인", "أسباب تغير التكلفة")}
      </strong>
      {([0, 1] as const).map((i) => {
        const d = drivers(x, i);
        return (
          <div key={i}>
            <bdi>
              {i === 0
                ? t("Aug vs Jul", "7월 대비 8월", "أغسطس مقابل يوليو")
                : t("Sep vs Aug", "8월 대비 9월", "سبتمبر مقابل أغسطس")}
            </bdi>{" "}
            <b>{money(x.monthly[i + 1] - x.monthly[i], true)}</b>
            {d ? (
              <p>
                {t("Usage", "사용량", "الاستخدام")} {money(d.usage, true)} ·{" "}
                {t("Effective rate", "실효 단가", "السعر الفعلي")}{" "}
                {money(d.rate, true)}
              </p>
            ) : (
              <p>
                {t(
                  "Breakdown unavailable",
                  "상세 근거 없음",
                  "التفاصيل غير متاحة",
                )}
              </p>
            )}
          </div>
        );
      })}
      {d && abs(d.rate) !== abs(d.usage) && (
        <p>
          {abs(d.rate) > abs(d.usage)
            ? t(
                "Effective rate had the larger September impact.",
                "9월에는 실효 단가 변동의 영향이 더 컸습니다.",
                "كان أثر تغير السعر الفعلي أكبر في سبتمبر.",
              )
            : t(
                "Usage had the larger September impact.",
                "9월에는 사용량 변동의 영향이 더 컸습니다.",
                "كان أثر تغير الاستخدام أكبر في سبتمبر.",
              )}
        </p>
      )}
      <p>
        {t("Highest daily cost", "최고 비용일", "أعلى تكلفة يومية")}{" "}
        <bdi dir="ltr">
          {date} · {usd(x.daily[peak])}
        </bdi>
      </p>
      <small>
        {t(
          "Usage includes month length at the prior average rate. The remainder includes rate and pricing mix.",
          "전월 평균 단가로 사용량 변동을 계산합니다. 월별 일수 차이는 사용량에, 요금 유형 변화는 실효 단가에 포함됩니다.",
          "يُحسب تغير الاستخدام بسعر الشهر السابق ويشمل عدد الأيام. يشمل الباقي تغير الأسعار ومزيجها.",
        )}
      </small>
    </div>
  );
}
function Forecast({ x, t }: { x: Part; t: Translate }) {
  const actual = x.monthly[2],
    error = x.validation - actual;
  return (
    <div>
      <strong>
        {t("October forecast", "10월 예측 근거", "أساس توقع أكتوبر")}
      </strong>
      <b className="qb-value">{money(x.forecast)}</b>
      <p>
        {t("vs September", "9월 대비", "مقارنة بسبتمبر")}{" "}
        {money(x.forecast - actual, true)}
      </p>
      <p>
        {t(
          "31 days projected from median weekly changes for each weekday over 92 days.",
          "92일간 요일별로 주당 비용 증감액의 중앙값을 구해 10월 31일간의 비용을 예측했습니다.",
          "توقع 31 يومًا باستخدام وسيط التغير الأسبوعي لكل يوم من أيام الأسبوع خلال 92 يومًا.",
        )}
      </p>
      <small>
        {t(
          "September forecast from Jul–Aug",
          "7~8월 기준 9월 예측",
          "توقع سبتمبر من يوليو وأغسطس",
        )}{" "}
        {money(x.validation)} · {t("Actual", "실제", "الفعلي")} {money(actual)}
        <br />
        {t("Forecast − actual", "예측 − 실제", "التوقع ناقص الفعلي")}{" "}
        {money(error, true)}{" "}
        {actual > 0n && (
          <bdi dir="ltr">
            ({((Number(error) * 100) / Number(actual)).toFixed(2)}%)
          </bdi>
        )}
      </small>
      {actual > 0n && abs(error) * 10n >= actual && (
        <p>
          {t(
            "Error ≥10%. Recheck demand before committing.",
            "오차가 10% 이상입니다. 약정 전에 수요를 재검토하세요.",
            "الخطأ 10٪ أو أكثر. راجع الطلب قبل الالتزام.",
          )}
        </p>
      )}
    </div>
  );
}
function Decision({ s, t }: { s: Stream; t: Translate }) {
  const pick = best(s);
  const other = s.outlook.offers.find((a) => a !== pick);
  return (
    <div>
      <bdi>
        {s.affiliate} · {s.resource}
      </bdi>
      <br />
      {s.outlook.offers.map((a) => (
        <p key={a.name}>
          <bdi>{a.name}</bdi> {money(micros(a.saving), true)}{" "}
          {a === pick && <b>{t("Lowest cost", "최저 비용", "أقل تكلفة")}</b>}
        </p>
      ))}
      {!s.outlook.offers.length ? (
        <small>
          {exclusion(s, t)} ·{" "}
          {t("Keep baseline", "기준 비용 유지", "إبقاء التكلفة الأساسية")}
        </small>
      ) : !pick ? (
        <small>
          {t(
            "Keep baseline. No offer reduces cost.",
            "비용을 줄이는 안이 없어 약정을 보류합니다.",
            "لا يخفض أي عرض التكلفة. أجّل الالتزام.",
          )}
        </small>
      ) : (
        <small>
          {t("Cost after commitment", "약정 후 비용", "التكلفة بعد الالتزام")}{" "}
          {money(micros(pick.cost))}
          {other && (
            <>
              <br />
              <bdi>{pick.name}</bdi> {t("vs", "vs.", "مقابل")}{" "}
              <bdi>{other.name}</bdi> ·{" "}
              {t("Cost advantage", "추가 절감액", "فرق التوفير")}{" "}
              {money(micros(other.cost) - micros(pick.cost))}
            </>
          )}
        </small>
      )}
    </div>
  );
}
function Risks({ x, t }: { x: Part; t: Translate }) {
  const risks = {
    instances: t(
      "RI / capacity · Check region and size. Idle hours still cost money.",
      "용량 약정은 리전과 규격을 확인하세요. 미사용 시간에도 요금이 발생합니다.",
      "تحقق من المنطقة والحجم. تُحتسب الساعات غير المستخدمة.",
    ),
    budget: t(
      "Spend plans · Verify hourly minimum demand. Unused budget still costs money.",
      "지출 약정은 시간당 최소 수요를 확인하세요. 미사용 예산도 청구됩니다.",
      "تحقق من الحد الأدنى للطلب بالساعة. تدفع حتى لو لم تستخدم الميزانية.",
    ),
    annual: t(
      "Credits · Check annual drawdown. Low usage may leave prepaid credit unused.",
      "연간 크레딧 소진 계획을 확인하세요. 수요가 줄면 선결제 잔액이 남습니다.",
      "راجع استهلاك الرصيد السنوي لتجنب بقاء رصيد مدفوع غير مستخدم.",
    ),
    cores: t(
      "VCF · Verify host inventory and licensed core minimums before replacing charges.",
      "VCF 전환 전에 호스트 구성과 CPU당 최소 과금 코어를 확인하세요.",
      "تحقق من الأجهزة والحد الأدنى للأنوية المرخصة قبل التحويل إلى VCF.",
    ),
  };
  const advice = {
    credits: t(
      "Compare the annual minimum with a lower demand scenario.",
      "수요 감소 시나리오에서 연간 최소 지출액을 충족하는지 확인하세요.",
      "تحقق من إمكانية بلوغ الحد الأدنى السنوي عند تراجع الطلب.",
    ),
    inventory: t(
      "Recount sockets and cores after planned host migrations.",
      "서버 이전 후의 CPU 수와 코어 수로 다시 산정하세요.",
      "أعد حساب المعالجات والأنوية بعد نقل الخوادم.",
    ),
    usage: t(
      "Compare daily usage with workload schedules and month length.",
      "일별 사용량을 가동 일정 및 월별 일수와 대조하세요.",
      "قارن الاستخدام اليومي بجدول التشغيل وعدد الأيام.",
    ),
    rate: t(
      "Check effective rates against discounts and tariff changes.",
      "할인 종료일과 요금표 변경 시점을 실효 단가 변동일과 대조하세요.",
      "قارن السعر الفعلي بتواريخ انتهاء الخصومات وتغير التعرفة.",
    ),
    coverage: t(
      "Check expiry dates before adding overlapping commitments.",
      "중복 약정을 피하려면 기존 약정 만료일을 확인하세요.",
      "راجع تواريخ انتهاء الالتزامات لتجنب التداخل.",
    ),
    idle: t(
      "Test the lowest hourly demand before fixing a 12-month minimum.",
      "12개월 약정량을 정하기 전에 시간대별 최저 수요를 검증하세요.",
      "اختبر أدنى طلب بالساعة قبل تحديد التزام لمدة 12 شهرًا.",
    ),
    error: t(
      "Reconcile the September miss with one-time events.",
      "9월 예측 오차가 일회성 이벤트 때문인지 점검하세요.",
      "راجع أثر الأحداث الاستثنائية في خطأ توقع سبتمبر.",
    ),
    baseline: t(
      "Confirm the baseline will continue.",
      "기준 사용 패턴이 유지될지 확인하세요.",
      "تحقق من استمرار نمط الاستخدام.",
    ),
  };
  const checks = [...new Set(x.rows.map((r) => r.diagnostic))];
  return (
    <div>
      <strong>
        {t("Risks and actions", "적용 리스크와 대응", "المخاطر والإجراءات")}
      </strong>
      {checks.map((k) =>
        k ? (
          <p key={k}>
            <b>Qwen · </b>
            {advice[k]}
          </p>
        ) : (
          <small key="none">
            {t(
              "Qwen check unavailable for some resources",
              "일부 리소스의 Qwen 점검 결과 없음",
              "لا يتوفر فحص Qwen لبعض الموارد",
            )}
          </small>
        ),
      )}
      {[
        ...new Set(x.rows.flatMap((r) => r.outlook.offers.map((o) => o.unit))),
      ].map((u) => (
        <p key={u}>{risks[u]}</p>
      ))}
      {x.rows.some((r) => r.covered > 0) && (
        <small>
          {t(
            "Existing coverage excluded to avoid double counting.",
            "기존 약정 리소스는 절감액 중복 계산에서 제외했습니다.",
            "استُبعدت الموارد المغطاة لتجنب تكرار حساب التوفير.",
          )}
        </small>
      )}
      {!x.eligible.length && (
        <p>
          {t(
            "Obtain a matching quote and verify coverage before estimating savings.",
            "절감액 산정 전 해당 SKU의 견적과 약정 적용 범위를 확인하세요.",
            "تحقق من عرض مطابق ونطاق التغطية قبل تقدير التوفير.",
          )}
        </p>
      )}
    </div>
  );
}
export function ProductBrief({
  parts,
  t,
  report,
  prompt,
}: {
  parts: Part[];
  t: Translate;
  report: Report;
  prompt: string;
}) {
  const focus = rankingFor(report, prompt);
  const score = (p: Part) =>
    focus === "forecast"
      ? p.forecast
      : focus === "cost"
        ? abs(p.delta)
        : (p.commitment ?? 0n);
  const ranked = [...parts].sort((a, b) => Number(score(b) - score(a)));
  const [selected, pick] = useState("");
  const x = ranked.find((p) => id(p) === selected) ?? ranked[0];
  const providers = group(
    parts.flatMap((p) => p.rows),
    (s) => s.provider,
  );
  const metric = t("October savings", "10월 절감액", "توفير أكتوبر");
  const metrics: [string, (p: Part) => bigint | null][] = [
    [t("Q3 cost", "3개월 비용", "تكلفة الربع الثالث"), (p) => p.total],
    [t("Sep vs Aug", "9월 증감액", "تغير سبتمبر"), (p) => p.delta],
    [t("October forecast", "10월 예측", "توقع أكتوبر"), (p) => p.forecast],
    [metric, (p) => p.commitment],
  ];
  return (
    <section className="pc-panel qb">
      <h4>
        <span>
          {x.rows.some((r) => r.diagnostic)
            ? "Qwen Assistant"
            : t("Calculated analysis", "계산 기반 분석", "تحليل حسابي")}{" "}
          · <bdi>{prompt}</bdi>
        </span>
        <small>
          {t(
            "12-month scenarios · USD",
            "12개월 가상 약정 · USD",
            "التزامات افتراضية لمدة 12 شهرًا · USD",
          )}
        </small>
      </h4>
      <details open>
        <summary>
          {t("Compare providers", "공급자별 비교", "مقارنة المزوّدين")} (
          {providers.length})
        </summary>
        <div className="qb-matrix" tabIndex={0}>
          <table>
            <thead>
              <tr>
                <th>{t("Provider", "공급자", "المزوّد")}</th>
                {providers.map((p) => (
                  <th key={p.rows[0].provider}>
                    <bdi>{p.rows[0].provider}</bdi>
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {metrics.map(([label, value], i) => (
                <tr key={label}>
                  <th scope="row">{label}</th>
                  {providers.map((p) => (
                    <td key={p.rows[0].provider}>{money(value(p), i === 1)}</td>
                  ))}
                </tr>
              ))}
              <tr>
                <th scope="row">
                  {focus === "forecast"
                    ? t("Highest forecast", "예측 비용 1위", "أعلى توقع")
                    : focus === "cost"
                      ? t("Largest change", "변동 폭 1위", "أكبر تغير")
                      : t("Most savings", "절감액 1위", "أعلى توفير")}
                </th>
                {providers.map((p) => {
                  const name = p.rows[0].provider;
                  const top = ranked.find((a) => a.rows[0].provider === name)!;
                  return (
                    <td key={name}>
                      {score(top) > 0n ? (
                        <button
                          type="button"
                          aria-pressed={id(x) === id(top)}
                          onClick={() => pick(id(top))}
                        >
                          <bdi>{top.rows[0].service}</bdi>
                        </button>
                      ) : (
                        "—"
                      )}
                    </td>
                  );
                })}
              </tr>
            </tbody>
          </table>
        </div>
      </details>
      <label>
        {t("Product analysis", "제품별 상세 분석", "تحليل المنتج")}
        <select value={id(x)} onChange={(e) => pick(e.target.value)}>
          {ranked.map((p) => (
            <option key={id(p)}>{id(p)}</option>
          ))}
        </select>
      </label>
      <div className="qb-grid" aria-live="polite">
        <Drivers x={x} t={t} />
        <Forecast x={x} t={t} />
        <div>
          <strong>
            {t(
              "Estimated savings by commitment",
              "약정별 예상 절감액",
              "التوفير المتوقع حسب الالتزام",
            )}
          </strong>
          <b className="qb-value">{money(x.commitment)}</b>
          {x.rows.map((s) => (
            <Decision key={s.resource} s={s} t={t} />
          ))}
          {x.eligible.length > 0 && (
            <small>
              {t(
                "Select the lowest October cost per resource, including unused commitment. Offers do not stack.",
                "미사용 약정 비용까지 포함해 리소스별 10월 비용이 가장 낮은 안을 선택합니다. 할인은 중복 적용하지 않습니다.",
                "نختار أقل تكلفة لأكتوبر لكل مورد مع تكلفة الالتزام غير المستخدم دون جمع الخصومات.",
              )}
            </small>
          )}
        </div>
        <Risks x={x} t={t} />
      </div>
    </section>
  );
}
