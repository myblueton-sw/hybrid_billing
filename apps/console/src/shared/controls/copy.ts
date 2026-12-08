import type { Locale } from "../types";

const t = (l: Locale, en: string, ko: string, ar: string) => (l === "ko" ? ko : l === "ar" ? ar : en);

export const controlCopy = {
  required: (l: Locale) => t(l, "(required)", "(필수)", "(مطلوب)"),
  errorLead: (l: Locale) => t(l, "Error:", "오류:", "خطأ:"),
};
