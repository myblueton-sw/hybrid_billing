import type { Words } from "../state-view/copy";

export const words = {
  heading: ["Approval request", "승인 요청", "طلب الموافقة"],
  target: ["Target", "대상", "الهدف"],
  action: ["Action", "작업", "الإجراء"],
  revision: ["Revision read", "조회한 개정", "المراجعة المقروءة"],
  period: ["Period", "기간", "الفترة"],
  amounts: ["Amounts by currency", "통화별 금액", "المبالغ حسب العملة"],
  inputDigest: ["Input digest", "입력 다이제스트", "تجزئة المدخلات"],
  resultDigest: ["Result digest", "결과 다이제스트", "تجزئة النتيجة"],
  author: ["Prepared by", "작성자", "أعدّه"],
  differences: ["Differences", "차이", "الاختلافات"],
  warnings: ["Warnings", "경고", "التحذيرات"],
  evidence: ["Evidence", "근거", "الأدلة"],
  none: ["None", "없음", "لا يوجد"],
  missing: ["Not available", "확인할 수 없음", "غير متاح"],
  amountsWithheld: ["The amounts have a repeated, mismatched or missing currency, so they are not shown and this request cannot be approved here.", "금액의 통화가 중복되거나 맞지 않거나 비어 있어 표시하지 않으며, 여기서 승인할 수 없습니다.", "تتضمن المبالغ عملة مكررة أو غير مطابقة أو مفقودة، لذا لا تُعرض ولا يمكن الموافقة على هذا الطلب هنا."],
  amountsNotReceived: ["No amounts were received for this request.", "이 요청의 금액을 받지 못했습니다.", "لم تُستلم مبالغ لهذا الطلب."],
  amountsNone: ["The service states this request has no amounts.", "서비스가 이 요청에 금액이 없다고 확인했습니다.", "تؤكد الخدمة أن هذا الطلب بلا مبالغ."],
  recheck: ["When you submit, the service checks the revision, your authority, the limits and separation of duties again.", "제출하면 서비스가 개정·권한·한도·직무 분리를 다시 확인합니다.", "عند الإرسال، تتحقق الخدمة مجددًا من المراجعة وصلاحيتك والحدود وفصل المهام."],
  approve: ["Approve", "승인", "موافقة"],
  reject: ["Reject", "반려", "رفض"],
  handoff: ["Hand off", "인계", "تسليم"],
  unavailable: ["{action} is not available: {reason}", "{action} 불가: {reason}", "الإجراء غير متاح ({action}): {reason}"],
} as const satisfies Record<string, Words>;

export const reasons = {
  "self-approval": ["you prepared this request, and separation of duties requires another approver", "직접 작성한 요청이라 직무 분리에 따라 다른 승인자가 필요합니다", "أنت من أعد هذا الطلب، ويتطلب فصل المهام موافقًا آخر"],
  authority: ["your role does not grant this decision", "현재 역할에 이 결정 권한이 없습니다", "دورك لا يمنح هذا القرار"],
  limit: ["the amount is above your approval limit", "금액이 승인 한도를 넘습니다", "المبلغ يتجاوز حد موافقتك"],
  stale: ["the request changed after it was read; reload it", "조회한 뒤 요청이 바뀌었습니다. 다시 불러오세요", "تغيّر الطلب بعد قراءته؛ أعد تحميله"],
  decided: ["a decision is already recorded", "이미 결정이 기록되었습니다", "تم تسجيل قرار بالفعل"],
  blocked: ["a block must be resolved first; approval cannot bypass it", "차단을 먼저 해결해야 합니다. 승인으로 우회할 수 없습니다", "يجب حل الحظر أولًا؛ لا يمكن للموافقة تجاوزه"],
  unknown: ["the service did not give a reason", "서비스가 사유를 알려 주지 않았습니다", "لم تذكر الخدمة سببًا"],
} as const satisfies Record<string, Words>;

export const localReasons = {
  "amounts-unshown": ["the amounts cannot be shown here", "금액을 여기에 표시할 수 없습니다", "لا يمكن عرض المبالغ هنا"],
  "amounts-unstated": ["no amounts were received, and the service has not stated that there are none", "금액을 받지 못했고 서비스가 금액이 없다고 확인하지도 않았습니다", "لم تُستلم مبالغ ولم تؤكد الخدمة عدم وجودها"],
  "result-unstated": ["the result digest is missing, so it is not clear what would be approved", "결과 다이제스트가 없어 무엇을 승인하는지 알 수 없습니다", "تجزئة النتيجة مفقودة، لذا لا يتضح ما الذي ستتم الموافقة عليه"],
  "revision-unstated": ["the revision that was read is missing", "조회한 개정이 없습니다", "المراجعة المقروءة مفقودة"],
} as const satisfies Record<string, Words>;
