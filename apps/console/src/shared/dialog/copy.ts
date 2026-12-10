import type { Locale } from "../types";

const t = (l: Locale, en: string, ko: string, ar: string) => (l === "ko" ? ko : l === "ar" ? ar : en);

export const dialogCopy = {
  held: (l: Locale) =>
    t(
      l,
      "This dialog stays open while the request is being sent. It can be closed when the result is shown.",
      "요청을 보내는 중에는 이 대화상자를 닫을 수 없습니다. 결과가 표시되면 닫을 수 있습니다.",
      "يبقى مربع الحوار هذا مفتوحًا أثناء إرسال الطلب. يمكن إغلاقه عند ظهور النتيجة.",
    ),
};
