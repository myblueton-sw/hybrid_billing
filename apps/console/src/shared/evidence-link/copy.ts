import type { Words } from "../state-view/copy";

export const kinds = {
  original: ["Original", "원본", "الأصل"],
  candidate: ["Verification candidate", "검증 후보", "مرشح التحقق"],
  "safe-copy": ["Safe viewing copy", "안전 열람본", "نسخة عرض آمنة"],
  confirmed: ["Confirmed document", "확정 문서", "مستند مؤكد"],
} as const satisfies Record<string, Words>;

export const words = {
  kind: ["Evidence type", "근거 유형", "نوع الدليل"],
  reference: ["Reference", "참조", "المرجع"],
  view: ["Open the safe viewing copy", "안전 열람본 열기", "فتح نسخة العرض الآمنة"],
  viewDenied: ["You cannot view this evidence with your current permission.", "현재 권한으로는 이 근거를 열람할 수 없습니다.", "لا يمكنك عرض هذا الدليل بصلاحيتك الحالية."],
  download: ["Download original", "원본 다운로드", "تنزيل الأصل"],
  downloadNote: ["Export permission is checked again just before the download, and the download is audited.", "다운로드 직전에 반출 권한을 다시 확인하며, 다운로드는 감사 기록에 남습니다.", "يُعاد التحقق من صلاحية التصدير قبل التنزيل مباشرة، ويُسجَّل التنزيل للتدقيق."],
  exportBlocked: ["You do not have permission to export the original, or retention does not allow access. Check the permitted viewing copy.", "원본 반출 권한이 없거나 보존 상태상 접근할 수 없습니다. 허용된 열람본을 확인하세요.", "ليست لديك صلاحية تصدير الأصل، أو لا تسمح حالة الاحتفاظ بالوصول. راجع نسخة العرض المسموح بها."],
} as const satisfies Record<string, Words>;
