import type { Comparison, Offer, Summary } from "./scenario";
type T = (en: string, ko: string, ar: string) => string;
export function Quote({
  t,
  offer,
  edit,
  upload,
  currency,
  busy,
}: {
  t: T;
  offer: Offer;
  edit: (next: Offer) => void;
  upload: boolean;
  currency: string;
  busy: boolean;
}) {
  const input = (
    k: "region" | "sku" | "count" | "ri" | "sp",
    label: string,
    pattern: string,
    mode: "text" | "decimal" | "numeric" = "text",
  ) => (
    <label>
      {label}
      <input
        required
        dir="ltr"
        inputMode={mode}
        pattern={pattern}
        value={offer[k]}
        readOnly={busy || (upload && (k === "region" || k === "sku"))}
        onChange={(e) => edit({ ...offer, [k]: e.target.value })}
      />
    </label>
  );
  const id = "[A-Za-z0-9][A-Za-z0-9._\\-]{0,79}";
  const price = "[0-9]{1,12}(\\.[0-9]{1,12})?";
  return (
    <div className="fs-quote">
      <p>
        {t(
          "AWS EC2 · no upfront payment · all-in hourly prices per instance. SP spend per hour equals count × SP rate.",
          "AWS EC2 · 선결제 없음 · 수수료 포함 인스턴스당 시간 요금입니다. SP 시간당 약정액은 대수 × SP 요율입니다.",
          "AWS EC2 · دون دفعة مقدمة · أسعار الساعة لكل مثيل شاملة الرسوم. الالتزام بالساعة يساوي العدد × سعر SP.",
        )}
      </p>
      {input("sku", "SKU", id)}
      {input("region", t("Region", "리전", "المنطقة"), id)}
      <label>
        {t("Term (years)", "약정 기간(년)", "المدة بالسنوات")}
        <select
          value={offer.years}
          disabled={busy}
          onChange={(e) => edit({ ...offer, years: e.target.value })}
        >
          <option>1</option>
          <option>3</option>
        </select>
      </label>
      {input(
        "count",
        t("Instances", "인스턴스 수", "عدد المثيلات"),
        "([1-9][0-9]{0,3}|10000)",
        "numeric",
      )}
      {input("ri", "RI · " + currency, price, "decimal")}
      {input("sp", "SP · " + currency, price, "decimal")}
      {upload ? (
        <p>
          {t(
            "Fictional quotes and shared hourly capacity across five affiliates. Adjust rates for the selected term.",
            "5개 계열사가 시간별 약정 용량을 공유하는 가상 견적입니다. 선택한 약정 기간에 맞게 요율을 조정하세요.",
            "أسعار افتراضية وسعة مشتركة بين خمس شركات. عدّل الأسعار وفق المدة.",
          )}
        </p>
      ) : (
        <label className="fs-confirm">
          <input
            type="checkbox"
            required
            disabled={busy}
            checked={offer.confirmed}
            onChange={(e) => edit({ ...offer, confirmed: e.target.checked })}
          />
          {t(
            "I verified hourly completeness, eligibility, existing coverage and all fees for this term. Missing hours mean zero demand.",
            "해당 기간의 시간별 데이터, 적용 대상, 기존 약정 및 수수료를 확인했습니다. 비어 있는 시간은 사용량이 0입니다.",
            "تحققت من اكتمال الساعات والأهلية والتغطية والرسوم لهذه المدة. الساعات المفقودة بلا استخدام.",
          )}
        </label>
      )}
    </div>
  );
}

export function displayAmount(x: string, min = 2) {
  const [n, f] = x.split(".");
  const tail = (f ?? "").replace(/0+$/, "").padEnd(min, "0");
  return n.replace(/\B(?=(\d{3})+(?!\d))/g, ",") + (tail ? "." + tail : "");
}

export function GroupSummary({ t, s }: { t: T; s: Summary }) {
  const amounts = s.monthly.map(Number);
  const peak = Math.max(...amounts);
  const drawable =
    peak > 0 && amounts.every((n) => Number.isFinite(n) && n >= 0);
  return (
    <div className="fs-breakdown">
      <div className="fs-total">
        <strong>
          {t("Three months", "3개월 합계", "ثلاثة أشهر")}
          <bdi dir="ltr">{displayAmount(s.total)} USD</bdi>
        </strong>
        {drawable && (
          <div className="fs-bars" aria-hidden="true">
            {s.months.map((month, i) => (
              <div key={month}>
                <bdi dir="ltr">{month}</bdi>
                <bdi dir="ltr">{displayAmount(s.monthly[i])}</bdi>
                <span>
                  <i style={{ width: 100 * (amounts[i] / peak) + "%" }} />
                </span>
              </div>
            ))}
          </div>
        )}
      </div>
      <div
        className="fs-matrix"
        tabIndex={0}
        role="region"
        aria-label="Hanul Group"
      >
        <table>
          <caption>
            Hanul Group · USD · {displayAmount(String(s.rows), 0)}{" "}
            {t("source rows", "원천 데이터 행", "صفوف المصدر")}
          </caption>
          <thead>
            <tr>
              <th>{t("Affiliate", "계열사", "الشركة")}</th>
              {s.months.map((m) => (
                <th key={m}>
                  <bdi>{m}</bdi>
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {[
              ...s.affiliates,
              { name: t("Total", "합계", "الإجمالي"), amounts: s.monthly },
            ].map((x) => (
              <tr key={x.name}>
                <th scope="row">{x.name}</th>
                {x.amounts.map((v, i) => (
                  <td key={i} data-label={s.months[i]}>
                    <bdi dir="ltr">{displayAmount(v)}</bdi>
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}

export function ComparisonView({
  t,
  x,
  currency,
}: {
  t: T;
  x: Comparison;
  currency: string;
}) {
  if ("reason" in x)
    return (
      <p>
        {t(
          "Cannot estimate. Check the SKU, region, full clock hours and uniform on-demand rate.",
          "산출 불가 · SKU, 리전, 정시 기준 시간별 데이터와 동일한 온디맨드 요율 여부를 확인하세요.",
          "تعذّر التقدير. تحقق من رمز المنتج والمنطقة واكتمال الساعات وثبات سعر الطلب.",
        )}
      </p>
    );
  const money = (v: string) => (
    <bdi dir="ltr">
      {displayAmount(v)} {currency}
    </bdi>
  );
  return (
    <div className="fs-comparison">
      <p>
        {t(
          "Eligible on-demand cost",
          "대상 온디맨드 비용",
          "التكلفة المؤهلة عند الطلب",
        )}{" "}
        {money(x.baseline)} ·{" "}
        {t("Covered cost", "약정으로 대체되는 비용", "التكلفة المغطاة")}{" "}
        {money(x.avoided)}
      </p>
      <p>
        {x.hours} {t("hours", "시간", "ساعة")} ·{" "}
        {t(
          "Unused instance-hours",
          "미사용 인스턴스 시간",
          "ساعات المثيلات غير المستخدمة",
        )}{" "}
        <bdi>{displayAmount(x.unused, 0)}</bdi>
      </p>
      <div>
        {(["ri", "sp"] as const).map((key) => {
          const item = x[key];
          return (
            <section
              key={key}
              data-loss={item.savings.startsWith("-") || undefined}
            >
              <h4>
                {key === "ri" ? "RI" : "Savings Plans"} ·{" "}
                {item.savings.startsWith("-")
                  ? t("Estimated loss", "예상 손실", "خسارة متوقعة")
                  : t("Estimated savings", "예상 절감액", "التوفير المتوقع")}
              </h4>
              <strong>{money(item.savings)}</strong>
              <p>
                {t("Hourly commitment", "시간당 약정액", "الالتزام بالساعة")}{" "}
                {money(item.hourly)}
              </p>
              <p>
                {t(
                  "Eligible cost after",
                  "적용 후 대상 비용",
                  "التكلفة المؤهلة بعد الالتزام",
                )}{" "}
                {money(item.cost)}
              </p>
            </section>
          );
        })}
      </div>
      <p>
        {t(
          "Alternative estimates for this period using your rates. Do not add them.",
          "입력한 요율로 조회 기간에 한해 계산한 대안입니다. 두 절감액은 합산하지 마세요.",
          "تقديران بديلان للفترة حسب الأسعار المدخلة. لا تجمعهما.",
        )}
      </p>
    </div>
  );
}
