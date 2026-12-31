import type { Locale } from "../../../../shared/types";
import { methods, type Rate, type resale } from "./contract-rate";

export function RateFields({ l, scope, rate, change, locked }: {
  l: Locale; scope: NonNullable<ReturnType<typeof resale>>; rate: Rate; change: (r: Rate) => void; locked: boolean;
}) {
  const t = (en: string, ko: string, ar: string) => l === "ko" ? ko : l === "ar" ? ar : en;
  const labels = [t("Pass through cost", "원가 그대로", "التكلفة دون زيادة"), t("Markup on cost", "원가 가산율", "زيادة على التكلفة"), t("Target margin", "목표 마진율", "هامش الربح المستهدف")];
  const c = scope.c;
  return <>
    <h3><bdi>{c.name || c.id}</bdi> · <bdi>{c.currency}</bdi></h3>
    <p className="bs-rate-context"><bdi>{scope.customer}</bdi><bdi>{c.profile_name || c.profile}</bdi></p>
    <details className="audit-fold"><summary>{t("Contract and issuer IDs","계약·발행 주체 ID","معرّفات العقد وجهة الإصدار")}</summary>
      <bdi>{c.id}</bdi> · <bdi>{c.issuer}</bdi>
    </details>
    <p className="service-hint">{t("Synthetic FOCUS calculation · Billed cost of cloud usage · Half-even rounding", "FOCUS 모의 계산 · 클라우드 사용량 청구 원가 기준 · 짝수 반올림", "حساب تجريبي وفق FOCUS · التكلفة المفوترة لاستخدام السحابة · التقريب لأقرب عدد زوجي عند التعادل")}</p>
    <p className="service-hint">{t("Set recurring rates here. For a one-off discount or credit, use Monthly billing.", "반복 적용할 요율을 설정합니다. 이번 달 할인과 크레딧은 월별 청구에서 입력하세요.", "اضبط الأسعار المتكررة هنا. أدخل الخصومات والأرصدة لمرة واحدة في الفوترة الشهرية.")}</p>
    <fieldset className="bs-rate" disabled={locked}>
      <legend>{t("Contract rate", "계약 요율", "تعرفة العقد")}</legend>
      <label className="service-field">{t("From (UTC)", "시작일 (UTC)", "من (UTC)")}<input type="date" value={rate.from} onChange={e => change({...rate, from:e.target.value})}/></label>
      <label className="service-field">{t("Until (exclusive, UTC)", "종료일 (미포함, UTC)", "حتى (غير شامل، UTC)")}<input type="date" value={rate.until} onChange={e => change({...rate, until:e.target.value})}/></label>
      <label className="service-field">{t("Pricing method", "요율 방식", "طريقة التسعير")}<select className="live-select" value={rate.method} onChange={e => change({...rate, method:methods[e.target.selectedIndex], percent:""})}>{methods.map((m,i) => <option key={m} value={m}>{labels[i]}</option>)}</select></label>
      {rate.method !== "pass_through" && <label className="service-field">{labels[methods.indexOf(rate.method)]} (%)<input dir="ltr" inputMode="decimal" value={rate.percent} onChange={e => change({...rate, percent:e.target.value})}/></label>}
      <label className="service-field">{t("Rounding unit", "반올림 단위", "وحدة التقريب")} ({c.currency})<input dir="ltr" inputMode="decimal" value={rate.quantum} onChange={e => change({...rate, quantum:e.target.value})}/></label>
      <label><input type="checkbox" checked={!!rate.usedOnly} onChange={e => change({...rate, usedOnly:e.target.checked, fees:false})}/> {t("Bill used commitments only", "사용한 약정만 청구", "فوترة الالتزامات المستخدمة فقط")}</label>
      {scope.fees && c.cycle === "monthly" && <label className="service-field">
        {t("Monthly service fee", "월 고정 서비스 요금", "رسوم الخدمة الشهرية")} ({c.currency})
        <input dir="ltr" inputMode="decimal" value={rate.monthlyFee ?? ""} onChange={e => change({...rate, monthlyFee:e.target.value})}/>
        <small>{t("Optional. Added once per full month to usage charges. Both dates must be the first of a month.", "선택 사항입니다. 매월 사용료에 한 번 더합니다. 시작일과 종료일은 매월 1일로 설정하세요.", "اختياري. تضاف مرة لكل شهر كامل إلى رسوم الاستخدام. اختر أول الشهر لتاريخي البدء والانتهاء.")}</small>
      </label>}
      {!rate.usedOnly && scope.fees && <label><input type="checkbox" checked={rate.fees} onChange={e => change({...rate, fees:e.target.checked})}/> {t("Apply the same rate to service fees", "서비스 요금에도 동일 요율 적용", "تطبيق التعرفة نفسها على رسوم الخدمة")}</label>}
    </fieldset>
    {rate.usedOnly && <p className="service-hint">{t("FOCUS 1.2 commitment usage only. Map Outcome to commitment_discount_status and Usage to csp_usage. The MSP absorbs unused cost.", "FOCUS 1.2 약정 사용량 전용입니다. 결과 열은 commitment_discount_status, Usage는 csp_usage로 연결하세요. 미사용 원가는 MSP가 부담합니다.", "لاستخدام الالتزامات في FOCUS 1.2 فقط. اربط النتيجة بالحقل commitment_discount_status وUsage بالفئة csp_usage. يتحمل مزود الخدمات تكلفة الجزء غير المستخدم.")}</p>}
  </>;
}
