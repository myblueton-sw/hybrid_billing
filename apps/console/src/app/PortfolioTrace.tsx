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
