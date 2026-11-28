import type { Words } from "../state-view/copy";

export const states = {
  queued: ["Queued", "실행 대기", "في قائمة الانتظار"],
  running: ["Running", "실행 중", "قيد التشغيل"],
  waiting: ["Waiting", "대기 중", "قيد الانتظار"],
  succeeded: ["Succeeded", "성공", "نجح"],
  failed: ["Failed", "실패", "فشل"],
  cancelled: ["Cancelled", "취소됨", "أُلغي"],
} as const satisfies Record<string, Words>;

export const words = {
  job: ["Job", "작업", "المهمة"],
  state: ["State", "상태", "الحالة"],
  stage: ["Current stage", "현재 단계", "المرحلة الحالية"],
  resumable: ["Resumable range", "재개 가능 범위", "النطاق القابل للاستئناف"],
  processedOfTotal: ["{done} of {total} processed", "{total}건 중 {done}건 처리", "عولج {done} من {total}"],
  openTotal: ["The total is not known yet, so no percentage or finish time is shown.", "전체 수량이 아직 확정되지 않아 비율과 완료 예상 시각을 표시하지 않습니다.", "الإجمالي غير معروف بعد، لذا لا تُعرض نسبة أو وقت انتهاء."],
  processed: ["Items processed", "처리 건수", "العناصر المعالجة"],
  files: ["Files", "파일 수", "الملفات"],
  watermark: ["Received up to", "수신 기준점", "تم الاستلام حتى"],
  cancelRequested: ["Cancellation requested. It is not yet accepted, and items may still be processed.", "취소를 요청했습니다. 아직 수락되지 않았으며 항목이 계속 처리될 수 있습니다.", "طُلب الإلغاء. لم يُقبل بعد، وقد تستمر معالجة العناصر."],
  cancelAccepted: ["Cancellation accepted. This does not mean every item was cancelled.", "취소가 수락되었습니다. 모든 항목이 취소되었다는 뜻은 아닙니다.", "قُبل الإلغاء. هذا لا يعني إلغاء كل العناصر."],
  cancelledItems: ["Cancelled before running", "실행 전 취소", "أُلغي قبل التشغيل"],
  stopping: ["Still stopping", "중단 처리 중", "قيد الإيقاف"],
  applied: ["Already applied externally; cancellation cannot undo these", "이미 외부에 반영됨, 취소로 되돌릴 수 없음", "طُبّق خارجيًا بالفعل؛ لا يمكن للإلغاء التراجع عنها"],
  openOff: ["The received counts are not valid, so they are not shown.", "수신 건수가 올바르지 않아 표시하지 않습니다.", "أعداد الاستلام غير صالحة، لذا لا تُعرض."],
  cancelCountsOff: ["The cancellation counts do not fit the job counts, so they are not shown.", "취소 건수가 작업 건수와 맞지 않아 표시하지 않습니다.", "أعداد الإلغاء لا تتوافق مع أعداد المهمة، لذا لا تُعرض."],
} as const satisfies Record<string, Words>;
