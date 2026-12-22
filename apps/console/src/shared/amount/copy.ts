import type { Locale } from "../types";

export type Words = readonly [en: string, ko: string, ar: string];

export const say = (l: Locale, w: Words) => (l === "ko" ? w[1] : l === "ar" ? w[2] : w[0]);

export const meanings = {
  "net-source": ["Original net", "조정 전 공급가액", "الصافي الأصلي"],
  "net-adjustment": ["Net change", "공급가액 증감", "صافي التغيير"],
  "net-total": ["Adjusted net", "조정 후 공급가액", "الصافي بعد التعديل"],
  "provider-provisional": ["Provider original, provisional", "원본 잠정", "الأصل لدى المزوّد، مؤقت"],
  "provider-final": ["Provider original, final", "원본 확정", "الأصل لدى المزوّد، نهائي"],
  "internal-cost": ["Internal cost", "내부 원가", "التكلفة الداخلية"],
  "sales-planned": ["Sales, planned", "판매 예정", "المبيعات، مخطط لها"],
  "sales-final": ["Sales, final", "판매 확정", "المبيعات، نهائية"],
  allocation: ["Allocation", "조직 배분", "التوزيع"],
} as const satisfies Record<string, Words>;

export const bases = {
  billed: ["BilledCost", "BilledCost (공급자 청구 기준)", "BilledCost"],
  effective: ["EffectiveCost", "EffectiveCost (실효 기준)", "EffectiveCost"],
  list: ["ListCost", "ListCost (정가 기준)", "ListCost"],
  contracted: ["ContractedCost", "ContractedCost (계약 단가 기준)", "ContractedCost"],
} as const satisfies Record<string, Words>;

export const words = {
  meaningLabel: ["Amount meaning", "금액 의미", "معنى المبلغ"],
  noMeaning: ["Meaning not stated", "의미 미기재", "المعنى غير مذكور"],
  noCurrency: ["Currency not stated", "통화 미기재", "العملة غير مذكورة"],
  rounded: ["rounded for display", "표시용 반올림", "مقرَّب للعرض"],
  roundedHidden: ["rounded for display; exact value in permitted detail", "표시용 반올림 · 정확한 값은 권한 있는 상세에서 확인", "مقرَّب للعرض؛ القيمة الدقيقة في التفاصيل المسموح بها"],
  mismatch: ["Display does not match the preserved value", "표시값이 보존값과 맞지 않음", "القيمة المعروضة لا تطابق القيمة المحفوظة"],
  zeroUnverified: ["Zero not verified", "확인되지 않은 0", "صفر غير مُتحقَّق منه"],
  verified: ["verified", "확인됨", "مُتحقَّق"],
  showExact: ["Show exact value", "정확한 값 보기", "عرض القيمة الدقيقة"],
  rateDate: ["rate date", "환율 기준일", "تاريخ السعر"],
  snapshot: ["snapshot", "스냅숏", "اللقطة"],
  conversionMissing: ["Conversion not available", "환산 불가", "التحويل غير متاح"],
  notStated: ["not stated", "미기재", "غير مذكور"],
  from: ["source currency", "원 통화", "العملة المصدر"],
  to: ["target currency", "환산 통화", "العملة الهدف"],
  rate: ["rate", "환율", "السعر"],
  value: ["converted value", "환산 금액", "القيمة المحوَّلة"],
  valueCurrency: ["converted value currency", "환산 금액 통화", "عملة القيمة المحوَّلة"],
} as const satisfies Record<string, Words>;
