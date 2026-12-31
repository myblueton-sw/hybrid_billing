import {
  best,
  decimal,
  micros,
  type Stream,
  type aggregate,
} from "./product-analysis";
import type { Translate } from "./ProductIntelligence";
import { displayAmount } from "./ScenarioFields";
type Summary = ReturnType<typeof aggregate>;
export function usd(value: bigint) {
  const magnitude = value < 0n ? -value : value;
  const cents = (magnitude + 5000n) / 10000n;
  return (
    (value < 0n ? "−" : "") +
    (magnitude && !cents
      ? displayAmount(decimal(magnitude))
      : displayAmount(decimal(cents * 10000n)))
  );
}
export function exclusion(s: Stream, t: Translate) {
  switch (s.outlook.reason) {
    case "covered":
      return t(
        "Existing or mixed coverage",
        "기존·혼합 약정",
        "تغطية حالية أو مختلطة",
      );
    case "inventory":
      return t(
        "Inventory unverified",
        "물리 코어 정보 미확인",
        "عدد الأنوية غير مؤكد",
      );
    case "basis":
      return t(
        "Insufficient pricing or usage data",
        "단가·사용량 근거 부족",
        "بيانات السعر أو الاستخدام غير كافية",
      );
    default:
      return t("No matching offer", "일치하는 견적 없음", "لا يوجد عرض مطابق");
  }
}
const skip = (t: Translate) => t("No purchase", "약정 안 함", "دون شراء");
export function Choice({ data, t }: { data: Summary; t: Translate }) {
  const names = new Set(data.eligible.map((s) => best(s)?.name ?? skip(t)));
  return (
    <>
      <bdi>
        {names.size > 1
          ? t("Multiple options", "리소스별 선택", "خيارات متعددة")
          : names.size
            ? [...names][0]
            : exclusion(data.rows[0], t)}
      </bdi>
      <small>
        {t("Eligible", "대상", "مؤهل")}{" "}
        <bdi>
          {data.eligible.length}/{data.rows.length}
        </bdi>
      </small>
    </>
  );
}
export function Alternatives({ s, t }: { s: Stream; t: Translate }) {
  const chosen = best(s);
  return (
    <section className="pc-offers">
      <strong>
        <bdi>
          {s.affiliate} · {s.resource}
        </bdi>
      </strong>
      <p>
        <bdi>
          {s.region} / {s.sku} / {s.unit}
        </bdi>{" "}
        · {t("October baseline", "10월 기준 비용", "تكلفة أكتوبر الأساسية")}{" "}
        <bdi>{usd(micros(s.outlook.total))} USD</bdi>
      </p>
      <p>
        {t("Jul–Sep cost", "7~9월 비용", "تكلفة يوليو إلى سبتمبر")}{" "}
        <bdi>{usd(micros(s.total))} USD</bdi> ·{" "}
        {t("Covered days", "약정 적용 일수", "أيام التغطية")}{" "}
        <bdi>{s.covered}/92</bdi>{" "}
        {s.coverageChange &&
          t(
            "· Observed a switch from committed to standard pricing",
            "· 약정 단가에서 일반 단가로 전환된 이력 있음",
            "· رُصد انتقال من سعر الالتزام إلى السعر العادي",
          )}
      </p>
      {!s.outlook.offers.length && (
        <p>
          {t(
            "Excluded · baseline retained",
            "약정 제외 · 기준 비용 유지",
            "مستبعد · تبقى التكلفة الأساسية",
          )}{" "}
          · {exclusion(s, t)} · —
        </p>
      )}
      {s.outlook.offers.length > 0 && !chosen && (
        <p>
          {skip(t)} ·{" "}
          {t("No positive savings", "절감 효과 없음", "لا يوجد توفير")}
        </p>
      )}
      {s.outlook.offers.map((a) => (
        <div key={a.name} className="pc-offer">
          <div>
            <strong>
              <bdi>{a.name}</bdi>
            </strong>{" "}
            {chosen === a && t("· Best", "· 최저 비용", "· الأقل تكلفة")}
            <small>
              {a.unit === "cores" ? (
                t(
                  "8 hosts × 2 CPUs × 16 licensed cores (12 physical per CPU) · $420/core/year",
                  "서버 8대 × CPU 2개 × 16코어 과금 (실제 CPU당 12코어) · 연 $420/코어",
                  "8 خوادم × معالجين × 16 نواة مرخصة (12 فعلية لكل معالج) · 420 دولارًا للنواة سنويًا",
                )
              ) : (
                <>
                  <bdi>{a.discount}%</bdi> ·{" "}
                  <bdi>
                    {a.unit === "instances"
                      ? a.size.split(".")[0]
                      : displayAmount(a.size)}
                  </bdi>{" "}
                  {a.unit === "annual"
                    ? t("USD/year", "USD/년", "دولار سنويًا")
                    : a.unit === "budget"
                      ? t("USD/hour", "USD/시간", "دولار في الساعة")
                      : t("units/hour", "단위/시간", "وحدة في الساعة")}
                </>
              )}
            </small>
          </div>
          <div>
            <small>{t("October cost", "10월 비용", "تكلفة أكتوبر")}</small>
            <bdi>{usd(micros(a.cost))}</bdi>
          </div>
          <div>
            <small>{t("Savings", "절감액", "التوفير")}</small>
            <bdi>{usd(micros(a.saving))}</bdi>
          </div>
        </div>
      ))}
    </section>
  );
}
export function Validation({ data, t }: { data: Summary; t: Translate }) {
  const actual = data.monthly[2],
    delta = data.validation - actual;
  const sign = delta > 0n ? "+" : "";
  return (
    <section className="pc-panel pc-validation">
      <div>
        <strong>
          {t("September backtest", "9월 예측 검증", "اختبار توقع سبتمبر")}
        </strong>
        <span>
          {t("Jul–Aug forecast", "7~8월 기반 예측", "توقع من يوليو وأغسطس")}{" "}
          <bdi>{usd(data.validation)}</bdi>
        </span>
        <span>
          {t("Actual", "실제", "الفعلي")} <bdi>{usd(actual)}</bdi>
        </span>
        <span>
          {t("Forecast − actual", "예측 − 실제", "التوقع ناقص الفعلي")}{" "}
          <bdi dir="ltr">
            {sign}
            {usd(delta)} USD (
            {actual
              ? sign + ((Number(delta) * 100) / Number(actual)).toFixed(2) + "%"
              : "—"}
            )
          </bdi>
        </span>
      </div>
      <p>
        {t(
          "October 2026 · 92 days of weekday trends · 12-month hypothetical offers, USD",
          "2026년 10월 · 92일간의 요일별 추세 · 12개월 가상 약정 견적, USD",
          "أكتوبر 2026 · اتجاهات أيام الأسبوع على مدى 92 يومًا · عروض افتراضية لمدة 12 شهرًا بالدولار",
        )}
      </p>
      <details>
        <summary>
          {t(
            "Forecast and commitment assumptions",
            "예측 방식과 약정 조건",
            "افتراضات التوقع والالتزام",
          )}
        </summary>
        <p>
          {t(
            "For each weekday use the median weekly slope and median intercept, with a zero floor. September is predicted using July and August only.",
            "요일별 주간 증감액의 중앙값과 절편의 중앙값으로 일별 비용을 예측하고 음수는 0으로 처리합니다. 9월 검증에는 7~8월만 사용합니다.",
            "نستخدم وسيط الميل الأسبوعي ووسيط المقطع لكل يوم من الأسبوع بحد أدنى صفر. يعتمد اختبار سبتمبر على يوليو وأغسطس فقط.",
          )}
        </p>
        <p>
          {t(
            "Compare one offer per standard resource. Exclude resources with any commitment history. Annual terms continue beyond October. Rates are illustrative and savings are not additive.",
            "일반 요금만 사용한 리소스별로 한 가지 약정을 선택합니다. 약정 이력이 있으면 제외합니다. 10월 이후에도 계약은 계속됩니다. 할인율은 가정이며 절감액은 중복 합산하지 않습니다.",
            "نختار عرضًا واحدًا لكل مورد دون التزام سابق. تستمر العقود بعد أكتوبر. الأسعار افتراضية ولا تجمع الوفورات.",
          )}
        </p>
        <p>
          {t(
            "RI and resource CUD reserve whole units. SP and spend CUD commit hourly spend. Target 80% of forecast average, assume uniform intraday use, pay for unused commitments and charge excess at list.",
            "RI·리소스 CUD는 시간당 수량을 정수로 내림하고 SP·지출 CUD는 시간당 금액을 약정합니다. 평균 예측 사용량의 80%가 기준입니다. 하루 안에서는 사용량이 일정하며 미사용분도 지불하고 초과분에는 일반 단가를 적용합니다.",
            "تحجز RI وCUD للموارد وحدات كاملة وتلتزم SP وCUD للإنفاق بمبلغ كل ساعة. نفترض استخدامًا منتظمًا خلال اليوم ونستهدف 80% من المتوسط المتوقع. تُدفع الالتزامات غير المستخدمة والزيادة بالسعر العادي.",
          )}
        </p>
        <p>
          {t(
            "OCI models independent annual credit pools at October’s daily pace, including discounted overage and a 31/365 prepaid floor. VMware replaces software-only charges for HN-5-0-0 with 256 licensed cores, prorated 31/365.",
            "OCI는 10월 일평균 기준으로 독립된 연간 크레딧을 가정합니다. 초과분에도 할인 단가를 적용하며 최소 비용은 선납액의 31/365입니다. VMware는 HN-5-0-0의 소프트웨어 비용을 256코어 구독료의 31/365로 대체합니다.",
            "تفترض OCI أرصدة سنوية مستقلة وفق متوسط أكتوبر مع خصم للزيادة وحد أدنى 31/365 من الدفعة. تستبدل VMware تكلفة البرمجيات للمورد HN-5-0-0 باشتراك 256 نواة بنسبة 31/365.",
          )}
        </p>
      </details>
    </section>
  );
}
