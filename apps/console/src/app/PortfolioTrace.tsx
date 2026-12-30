import { sourceName } from "./PortfolioFocusMeter";
import type {ProductBasis} from "./PortfolioOrganizations";
import { type Panel, type TraceAccount, format } from "./portfolio-model";
import "./portfolio-trace.css";

export function allocationRatio(p: ProductBasis) {
  const m = p.Meter;
  return m ? m.Quantity.toLocaleString("en-US") + " / " + m.Total.toLocaleString("en-US") : p.Weight + "%";
}

export function delta(value: number) {
  return (value > 0 ? "+" : "") + format(value);
}
export function CostChange({ data: d, t }: Panel) {
  const x = d.Trace;
  if (!x) return null;
  if (!x.PreviousMonth)
    return (
      <p className="pf-muted">
        {t(
          "First available month. No prior comparison.",
          "첫 수집 월로 전월 비교 자료가 없습니다.",
          "أول شهر متاح. لا توجد بيانات للشهر السابق.",
        )}
      </p>
    );
  const lines = [
    [x.PreviousMonth, format(x.Prior)],
    [
      t("Allocation change", "배분 변동", "تغير التوزيع"),
      delta(x.Allocation),
    ],
    [
      t("Estimated usage effect", "사용량 변동 추정", "أثر الاستهلاك المقدّر"),
      x.Matched ? delta(x.Usage) : "—",
    ],
    [
      t(
        "Price, mix and other changes",
        "단가·구성 등 기타 변동",
        "السعر والمزيج وتغيّرات أخرى",
      ),
      delta(x.Other),
    ],
    [d.Month, format(x.Current)],
  ];
  return (
    <section className="pt-change">
      <div>
        <div className="pf-row">
          <h3>{t("Cost change", "전월 대비 원가 변동", "تغير التكلفة")}</h3>
          <strong dir="ltr">{delta(x.Current - x.Prior)} USD</strong>
        </div>
        <dl>
          {lines.map(([label, value]) => (
            <div key={label}>
              <dt>{label}</dt>
              <dd>
                <bdi dir="ltr">{value}</bdi>
              </dd>
            </div>
          ))}
        </dl>
      </div>
      <div>
        <h3>{t("What changed", "변동 근거", "أسباب التغير")}</h3>
        <p>
          {t("Accounts in", "편입", "دخول")} <b>{x.Arrivals}</b> ·{" "}
          {t("Out", "이탈", "خروج")} <b>{x.Departures}</b> ·{" "}
          {t("Moved within scope", "범위 내 이동", "نقل داخلي")}{" "}
          <b>{x.Moves}</b>
        </p>
        {x.Arrivals + x.Departures > 0 && (
          <p>
            {t(
              "Allocation changes include transfers and changes to usage shares.",
              "배분 변동에는 계정 편입·이탈과 조직별 사용량 비중 변화가 포함됩니다.",
              "تشمل تغيرات التوزيع نقل الحسابات وتغير حصص الاستهلاك.",
            )}
          </p>
        )}
        {x.Moves > 0 && (
          <p>
            {t(
              "Moves inside the selection do not change the total.",
              "선택한 조직 간 이동은 합계에 영향을 주지 않습니다.",
              "النقل داخل النطاق لا يغير المجموع.",
            )}
          </p>
        )}
        <p>
          {t(
            "Internal share change",
            "내부 부담액 증감",
            "تغير الحصة الداخلية",
          )}{" "}
          <bdi dir="ltr">{delta(x.Share - x.PriorShare)} USD</bdi>
        </p>
        {x.RateEffect !== 0 && (
          <p>
            {t(
              "Of which, rate changes at current cost",
              "이 중 부담률 변경 효과(당월 원가 기준)",
              "منها أثر النسبة بالتكلفة الحالية",
            )}{" "}
            <bdi dir="ltr">{delta(x.RateEffect)} USD</bdi>
          </p>
        )}
        <details>
          <summary>
            {t("Estimation method", "사용량 변동 계산 기준", "طريقة التقدير")}
          </summary>
          <p>
            {t(
              "For continuing accounts, quantity change × prior average billed cost per unit, rounded per matching service, SKU, unit and resource. Other changes include unmatched items. A dash means no comparable usage.",
              "두 달 모두 포함된 계정에서 서비스·SKU·단위·리소스가 같은 항목의 사용량 차이에 전월 평균 단위 원가를 곱해 센트 단위로 반올림합니다. 비교 불가 항목은 기타 변동에 포함하며, 비교할 사용량이 없으면 —로 표시합니다.",
              "للحسابات المستمرة نضرب فرق الكمية في متوسط تكلفة الوحدة السابق لكل خدمة ورمز ووحدة ومورد متطابق مع التقريب للسنت. البنود غير المطابقة ضمن التغيّرات الأخرى. تعني — عدم توفر مقارنة.",
            )}
          </p>
          {Object.values(d.Applied ?? {}).some(r=>r.Product?.Meter) && <p>{t("For metered rules, the allocation effect uses the prior source cost at this month’s usage shares. Source cost changes appear under other changes.","사용량 배분은 전월 원천 원가에 당월 사용량 비중을 적용해 배분 변동을 계산합니다. 원천 원가 차이는 기타 변동에 포함합니다.","يُحسب أثر التوزيع بتطبيق حصص الاستهلاك الحالية على تكلفة المصدر السابقة. يندرج فرق تكلفة المصدر ضمن التغيرات الأخرى.")}</p>}
        </details>
      </div>
    </section>
  );
}

export function Evidence({
  p,
  x,
  name,
}: {
  p: Panel;
  x: TraceAccount;
  name: (id: string) => string;
}) {
  const { t, data: d } = p;
  const product=d.Applied?.[x.Account]?.Product;
  const source = name(x.Source);
  const beneficiary = name(x.Beneficiary);
  const prior = d.Trace?.PreviousMonth;
  const qty = (v: number) => v.toLocaleString("en-US");
  return (
    <div className="pt-evidence">
      {product && <div>
        <h4><bdi>{product.Product} · {product.Service}</bdi></h4>
        <p>{t("Service owner","서비스 담당 조직","مالك الخدمة")} · <bdi>{product.Owner}</bdi></p>
        <p>{t("Consumer","비용 부담 조직","الوحدة المستفيدة")} · <bdi>{product.Consumer}</bdi></p>
        <p>{t("Allocation rule ID","배분 규칙 ID","معرّف قاعدة التوزيع")} · <bdi>{d.Applied?.[x.Account]?.ID}</bdi></p>
        {product.Meter && (
          <p>
            {product.Meter.Focus
              ? t("Allocation basis · metered usage / total", "배분 기준 · 원천 사용량 / 합계", "أساس التوزيع · الاستهلاك المقاس / الإجمالي")
              : t("Recorded usage / total", "조직 사용량 / 합계", "الاستهلاك المسجّل / الإجمالي")}
            {" · "}<strong><bdi dir="ltr">{allocationRatio(product)} {product.Meter.Metric}</bdi></strong>
            {" · "}<bdi>{product.Meter.ReadingID}</bdi>
          </p>
        )}
        {product.Meter?.Focus && (
          <details>
            <summary>
              {t("Usage source","사용량 원천","مصدر الاستهلاك")} · FOCUS · <bdi>{product.Meter.Focus.Selector.Account}</bdi>
              {" · "}{product.Meter.Focus.Rows} {t("rows","행","صفًا")}
            </summary>
            <p><bdi dir="ltr">{sourceName(product.Meter.Focus.Selector)}</bdi></p>
            <p>{t("Receipt","수집 근거","إيصال الجمع")} · <bdi>{product.Meter.Focus.Receipt}</bdi></p>
          </details>
        )}
        <p><bdi>{product.Account}</bdi> · <bdi dir="ltr">{format(product.SourceCost)} × ({allocationRatio(product)}) ≈ {format(x.Cost)} USD</bdi></p>
        <small>{t("Allocated FOCUS usage is an estimate. Recovery is rounded once before distribution.","배분된 FOCUS 사용량은 추정치입니다. 전체 내부 부담액을 먼저 반올림한 뒤 나눕니다.","الاستهلاك تقديري حسب الوزن. يقرّب إجمالي الحصة قبل التوزيع.")}</small>
      </div>}
      <div className="pt-calculation">
        <div>
          <h4>
            {t("Account calculation", "계정별 배분 산식", "احتساب الحساب")}
          </h4>
          <p>
            <bdi>{beneficiary}</bdi> ·{" "}
            <bdi dir="ltr">
              {format(x.Cost)} × {x.Percent}% ≈ {format(x.Share)} USD
            </bdi>
          </p>
          <p>
            <bdi>{source}</bdi> ·{" "}
            <bdi dir="ltr">
              {format(x.Cost)} − {format(x.Share)} = {format(x.Cost - x.Share)}{" "}
              USD
            </bdi>
          </p>
          {!product && <small>
            {t(
              "Rounded to cents per account.",
              "계정별로 센트 단위까지 반올림합니다.",
              "يقرّب كل حساب إلى أقرب سنت.",
            )}
          </small>}
        </div>
        <div>
          <h4>{t("Allocation history", "배분 이력", "سجل التوزيع")}</h4>
          {prior && (
            <p>
              <bdi>{prior}</bdi> · <bdi>{name(x.Previous)}</bdi>
              {!!x.PriorPercent && <bdi> · {x.PriorPercent}%</bdi>}
            </p>
          )}
          <p>
            <bdi>{d.Month}</bdi> · <bdi>{beneficiary}</bdi> ·{" "}
            <bdi>{x.Percent}%</bdi>
          </p>
          {x.PriorSourceCost != null && (
            <p>
              {product ? t("Assigned cost change", "귀속 원가 증감", "تغير التكلفة المخصصة") : t("Source cost change", "원천 원가 증감", "تغير تكلفة المصدر")}{" "}
              <bdi dir="ltr">{delta(x.Cost - x.PriorSourceCost)} USD</bdi>
            </p>
          )}
          {!x.Arrived && x.PriorPercent > 0 && x.Percent !== x.PriorPercent && (
            <p>
              {t("Rate effect", "부담률 변경 효과", "أثر النسبة")}{" "}
              <bdi dir="ltr">{delta(x.RateEffect)} USD</bdi>
            </p>
          )}
        </div>
      </div>
      <div className="pf-row">
        <h4>
          {product?.Meter?.Focus ? t("Estimated usage of the shared service", "공통 비용 원천의 배분 사용량(추정)", "الاستهلاك التقديري للخدمة المشتركة") : product ? t("Allocated usage (estimate)", "배분 사용량(추정)", "الاستهلاك الموزع (تقديري)") : t("Source usage", "원천 사용량", "استهلاك المصدر")} ·{" "}
          <bdi>{product?.Meter?.Focus ? product.Account : source}</bdi>
        </h4>
        <small>FOCUS {x.Version} · BilledCost · USD</small>
      </div>
      {product?.Meter?.Focus && (
        <small>{t("This estimate follows the cost split and does not determine it.", "이 수량은 원가 배분 결과로 추정한 값입니다. 배분율은 위의 원천 사용량으로 계산합니다.", "هذا تقدير ناتج عن توزيع التكلفة. تُحسب النسبة من الاستهلاك المقاس أعلاه.")}</small>
      )}
      <div className="pt-facts">
        {x.Facts?.map((f, i) => (
          <div key={i}>
            <div>
              <bdi>{f.ServiceName}</bdi>
              <small>
                <bdi>{f.SkuId}</bdi>
                {f.ResourceId && (
                  <>
                    {" "}
                    · <bdi>{f.ResourceId}</bdi>
                  </>
                )}
              </small>
            </div>
            <div>
              <bdi dir="ltr">
                {f.ConsumedUnit
                  ? qty(f.ConsumedQuantity) + " " + f.ConsumedUnit
                  : "—"}
              </bdi>
              {f.PriorQuantity != null && (
                <small>
                  {t("Prior", "전월", "السابق")}{" "}
                  <bdi dir="ltr">{qty(f.PriorQuantity)}</bdi> ·{" "}
                  <bdi dir="ltr">
                    {f.ConsumedQuantity > f.PriorQuantity ? "+" : ""}
                    {qty(f.ConsumedQuantity - f.PriorQuantity)}
                  </bdi>
                </small>
              )}
            </div>
            <div>
              <bdi dir="ltr">{format(f.BilledCost)}</bdi>
              {f.UsageEffect != null && (
                <small>
                  {t("Usage effect", "사용량 효과", "أثر الاستهلاك")}{" "}
                  <bdi dir="ltr">{delta(f.UsageEffect)}</bdi>
                </small>
              )}
            </div>
          </div>
        ))}
      </div>
      <a
        href={p.href("S04", {
          area: x.Beneficiary,
          account: x.Account,
          inspect: x.Account,
        })}
      >
        {p.names.S04} ›
      </a>
      <details>
        <summary>
          {t(
            "Source reference and tags",
            "수집 근거 및 태그",
            "مرجع المصدر والوسوم",
          )}
        </summary>
        <p>
          <bdi>{x.Reference}</bdi>
        </p>
        {x.Facts?.map((f, i) => (
          <p key={i}>
            <bdi>{f.ServiceName}</bdi> ·{" "}
            <bdi>
              {Object.entries(f.Tags ?? {})
                .map(([k, v]) => k + "=" + v)
                .join(" · ") || "—"}
            </bdi>
          </p>
        ))}
      </details>
    </div>
  );
}
