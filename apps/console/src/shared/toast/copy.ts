import type { Locale } from "../types";
import type { ToastTone } from "./toast-model";

const t = (l: Locale, en: string, ko: string, ar: string) => (l === "ko" ? ko : l === "ar" ? ar : en);

const words: Record<ToastTone, readonly [string, string, string]> = {
  success: ["Success:", "완료:", "تم بنجاح:"],
  info: ["Note:", "참고:", "ملاحظة:"],
  warning: ["Warning:", "주의:", "تحذير:"],
  error: ["Error:", "오류:", "خطأ:"],
};

export const toastCopy = {
  word: (l: Locale, tone: ToastTone) => t(l, ...words[tone]),
  dismiss: (l: Locale) => t(l, "Dismiss notification", "알림 닫기", "إغلاق الإشعار"),
  region: (l: Locale) => t(l, "Notifications", "알림", "الإشعارات"),
};
