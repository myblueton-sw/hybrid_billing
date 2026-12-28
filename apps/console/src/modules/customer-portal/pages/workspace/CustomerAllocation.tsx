export type CustomerAllocationData = {
  Contract: string;
  Service: string;
  Provider: string;
  Product: string;
  Scope: string;
  Method: string;
  Usage: string;
  Allocated: string;
  Unit: string;
};

type Localize = (ko: string, en: string, ar: string) => string;

export function CustomerAllocation({ value, t }: { value: CustomerAllocationData; t: Localize }) {
  const scopes: Record<string, string> = {
    line: t("계약 내 서비스", "Service in contract", "خدمة ضمن العقد"),
    contract: t("계약", "Contract", "العقد"),
    customer: t("고객", "Customer", "العميل"),
    service: t("업무 서비스", "Business service", "خدمة الأعمال"),
    month: t("월 기본값", "Monthly default", "الإعداد الشهري الافتراضي"),
  };
  const method = value.Method === "equal"
    ? t("고객당 평균 사용량 가중치", "Average usage weight", "وزن متوسط الاستخدام لكل عميل")
    : t("사용량 비례", "By usage", "حسب الاستهلاك");
  return (
    <section className="recipient-allocation">
      <h3>{t("청구액 배분 근거", "Allocation details", "تفاصيل التوزيع")}</h3>
      <dl>
        <div><dt>{t("공급사 · 상품", "Provider · product", "المزوّد والمنتج")}</dt>
          <dd><bdi>{value.Provider} · {value.Product}</bdi></dd></div>
        <div><dt>{t("적용 범위 · 배분 방식", "Scope · method", "النطاق وطريقة التوزيع")}</dt>
          <dd>{scopes[value.Scope]} · {method}</dd></div>
        <div><dt>{t("직접 사용량", "Direct usage", "الاستخدام المباشر")}</dt>
          <dd><bdi dir="ltr">{value.Usage} {value.Unit}</bdi></dd></div>
        <div><dt>{t("공통 사용량 중 배분된 양", "Allocated shared usage", "الحصة من الاستخدام المشترك")}</dt>
          <dd><bdi dir="ltr">{value.Allocated} {value.Unit}</bdi></dd></div>
      </dl>
    </section>
  );
}
