import type { Locale } from "../types";

const t = (l: Locale, en: string, ko: string, ar: string) => (l === "ko" ? ko : l === "ar" ? ar : en);

export const kpiCopy = {
  loading: (l: Locale) => t(l, "Loading", "불러오는 중", "جارٍ التحميل"),
  unavailable: (l: Locale) => t(l, "Not available", "확인 불가", "غير متاح"),
  error: (l: Locale) => t(l, "Could not be read", "확인하지 못함", "تعذّرت القراءة"),
  errorLead: (l: Locale) => t(l, "Error:", "오류:", "خطأ:"),
  increase: (l: Locale) => t(l, "Increase", "증가", "زيادة"),
  decrease: (l: Locale) => t(l, "Decrease", "감소", "انخفاض"),
  scrollHint: (l: Locale) => t(l, "Scroll to see the full amount", "전체 금액을 보려면 스크롤하세요", "مرّر لرؤية المبلغ كاملاً"),
  unchanged: (l: Locale) => t(l, "No change", "변동 없음", "دون تغيير"),
};
