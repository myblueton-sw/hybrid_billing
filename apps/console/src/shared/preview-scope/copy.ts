import type { Words } from "../state-view/copy";

export const words = {
  heading: ["Preview scope", "미리보기 범위", "نطاق المعاينة"],
  sample: ["Showing {shown} of {total} items for review", "검토용으로 전체 {total}건 중 {shown}건 표시", "عرض {shown} من {total} عنصر للمراجعة"],
  sampleOpen: ["Showing {shown} items for review; the total is not known yet", "검토용으로 {shown}건 표시, 전체 수량은 아직 확인되지 않음", "عرض {shown} عنصر للمراجعة؛ الإجمالي غير معروف بعد"],
  sampleNote: ["Reviewing these items does not check the rest. The full check runs on the server.", "표시된 항목을 검토해도 나머지 항목은 확인되지 않습니다. 전체 확인은 서버에서 수행합니다.", "مراجعة هذه العناصر لا تتحقق من البقية. يجري التحقق الكامل على الخادم."],
  check: ["Full check on the server", "서버 전체 확인", "التحقق الكامل على الخادم"],
  notRun: ["Not run yet", "아직 실행 안 함", "لم يُشغَّل بعد"],
  running: ["Running: {checked} checked so far", "실행 중: 지금까지 {checked}건 확인", "قيد التشغيل: تم التحقق من {checked} حتى الآن"],
  passed: ["Passed for all {total} items", "전체 {total}건 통과", "نجح لكل العناصر البالغة {total}"],
  failed: ["{failed} of {checked} checked items failed", "확인한 {checked}건 중 {failed}건 실패", "فشل {failed} من {checked} عنصر تم التحقق منه"],
  incomplete: ["Stopped after {checked} of {total} items; the rest are not checked", "전체 {total}건 중 {checked}건에서 중단, 나머지는 확인 안 됨", "توقف بعد {checked} من {total}؛ البقية لم يُتحقق منها"],
  countsOff: ["The check counts do not fit the item counts, so no result is shown.", "확인 건수가 항목 수와 맞지 않아 결과를 표시하지 않습니다.", "أعداد التحقق لا تتوافق مع أعداد العناصر، لذا لا تُعرض نتيجة."],
} as const satisfies Record<string, Words>;
