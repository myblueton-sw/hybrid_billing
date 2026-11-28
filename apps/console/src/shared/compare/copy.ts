import type { Words } from "../state-view/copy";

export const words = {
  heading: ["Comparison", "비교", "المقارنة"],
  revision: ["Revision", "개정", "المراجعة"],
  readAt: ["Read at (UTC)", "조회 시각 (UTC)", "وقت القراءة (UTC)"],
  item: ["Item", "항목", "البند"],
  change: ["Change", "변경", "التغيير"],
  absent: ["Not on this side", "이쪽에 없음", "غير موجود في هذا الجانب"],
  noChange: ["Not stated", "표시 안 됨", "غير مذكور"],
  missingRevision: ["Both sides need a fixed revision, so no comparison is shown.", "양쪽 모두 고정된 개정이 있어야 하므로 비교를 표시하지 않습니다.", "يحتاج الجانبان إلى مراجعة ثابتة، لذا لا تُعرض مقارنة."],
  sameRevision: ["Both sides are the same revision, so there is nothing to compare.", "양쪽이 같은 개정이라 비교할 내용이 없습니다.", "الجانبان بنفس المراجعة، لذا لا يوجد ما يُقارن."],
  otherScope: ["The two sides cover different scopes, so they are not compared.", "양쪽의 범위가 달라 비교하지 않습니다.", "يغطي الجانبان نطاقين مختلفين، لذا لا تتم المقارنة."],
  noRows: ["No items to compare.", "비교할 항목이 없습니다.", "لا توجد بنود للمقارنة."],
} as const satisfies Record<string, Words>;
