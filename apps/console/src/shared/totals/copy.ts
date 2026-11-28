import type { Words } from "../amount/copy";

export const ranges = {
  page: ["This page", "현재 페이지", "هذه الصفحة"],
  selection: ["Selected items", "선택한 항목", "العناصر المحددة"],
  matching: ["All matching items", "조건에 맞는 전체 항목", "كل العناصر المطابقة"],
} as const satisfies Record<string, Words>;

export const words = {
  heading: ["Totals by original currency", "원통화별 합계", "الإجماليات حسب العملة الأصلية"],
  waiting: ["Waiting for aggregation", "집계 대기", "بانتظار التجميع"],
  rows: ["Items counted", "집계 건수", "العناصر المحتسبة"],
  revision: ["Revision", "기준 개정", "المراجعة"],
  audience: ["Disclosure scope", "공개 범위", "نطاق الإفصاح"],
  noLines: ["No amounts in this range", "이 범위에 금액이 없습니다", "لا توجد مبالغ في هذا النطاق"],
  notCombined: ["Shown separately: these totals use different revisions or disclosure scopes and are not combined.", "기준 개정이나 공개 범위가 달라 합치지 않고 따로 표시합니다.", "تُعرض منفصلة: تستخدم هذه الإجماليات مراجعات أو نطاقات إفصاح مختلفة ولا تُجمع."],
  mismatch: ["A line's amount is in a different currency from the line, so this range's totals are not shown.", "금액의 통화가 해당 줄의 통화와 달라 이 범위의 합계를 표시하지 않습니다.", "عملة أحد المبالغ تختلف عن عملة سطره، لذا لا تُعرض إجماليات هذا النطاق."],
  missing: ["A line has no currency, so this range's totals are not shown.", "통화가 없는 줄이 있어 이 범위의 합계를 표시하지 않습니다.", "يوجد سطر بلا عملة، لذا لا تُعرض إجماليات هذا النطاق."],
  repeated: ["This range is listed more than once, so its totals are not shown.", "같은 범위가 두 번 이상 있어 합계를 표시하지 않습니다.", "هذا النطاق مدرج أكثر من مرة، لذا لا تُعرض إجمالياته."],
  duplicate: ["This range lists a currency more than once, so its totals are not shown.", "이 범위에 같은 통화가 두 번 이상 있어 합계를 표시하지 않습니다.", "يتضمن هذا النطاق عملة أكثر من مرة، لذا لا تُعرض إجمالياته."],
} as const satisfies Record<string, Words>;
