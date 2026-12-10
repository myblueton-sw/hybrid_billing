import type { Locale } from "../types";

export type Words = readonly [en: string, ko: string, ar: string];

export const pick = (l: Locale, w: Words) => (l === "ko" ? w[1] : l === "ar" ? w[2] : w[0]);

export const titles = {
  loading: ["Loading or computing", "로딩·계산 중", "جارٍ التحميل أو الحساب"],
  "verified-zero": ["Verified zero", "정상 0", "صفر مُتحقَّق منه"],
  none: ["None", "없음", "لا يوجد"],
  "not-received": ["Not received or waiting", "미수신·생성 대기", "لم يُستلم أو قيد الانتظار"],
  unsupported: ["Unsupported", "미지원", "غير مدعوم"],
  denied: ["Insufficient permission", "권한 부족", "صلاحية غير كافية"],
  stale: ["Stale value", "오래된 값", "قيمة قديمة"],
  blocked: ["Blocked", "차단", "محظور"],
  "outcome-unknown": ["Outcome unknown", "결과 미확인", "النتيجة غير معروفة"],
  partial: ["Partial", "부분 완료", "مكتمل جزئيًا"],
  failure: ["Service failure", "서비스 장애", "عطل في الخدمة"],
  "signed-out": ["Signed out", "로그인되지 않음", "لم يتم تسجيل الدخول"],
  "session-ended": ["Your session ended", "세션이 종료됨", "انتهت جلستك"],
} as const satisfies Record<string, Words>;

export const facts = {
  scope: ["Requested scope", "요청 범위", "النطاق المطلوب"],
  stage: ["Progress stage", "진행 상태", "مرحلة التقدّم"],
  checkedAt: ["Last checked", "마지막 확인 시각", "آخر تحقق"],
  value: ["Value", "값", "القيمة"],
  basis: ["Basis", "근거", "الأساس"],
  object: ["Absent object", "없는 대상", "العنصر غير الموجود"],
  awaited: ["Awaited", "대기 대상", "المنتظَر"],
  limit: ["Limit", "제한", "القيد"],
  action: ["Missing action", "부족한 행위", "الإجراء الناقص"],
  target: ["Request target", "요청 대상", "هدف الطلب"],
  asOf: ["Last successful as-of", "마지막 성공 기준시각", "آخر وقت مرجعي ناجح"],
  refresh: ["Refresh failure", "갱신 실패", "فشل التحديث"],
  impact: ["Impact", "영향", "الأثر"],
  code: ["Block code", "차단 코드", "رمز الحظر"],
  owner: ["Owner", "담당자", "المسؤول"],
  condition: ["Resolution condition", "해결 조건", "شرط الحل"],
  requestId: ["Request ID", "요청 ID", "معرّف الطلب"],
  lookedUp: ["Last lookup", "마지막 조회", "آخر استعلام"],
  targets: ["Targets", "대상", "الأهداف"],
  succeeded: ["Succeeded", "성공", "نجح"],
  held: ["Held", "보류", "معلّق"],
  failed: ["Failed", "실패", "فشل"],
  unprocessed: ["Unprocessed", "미처리", "لم يُعالَج"],
  explanation: ["What happened", "오류 설명", "ما حدث"],
  retry: ["Retry", "재시도", "إعادة المحاولة"],
} as const satisfies Record<string, Words>;

export const guidance = {
  loading: ["View the job. Cancellation can be requested only where the step allows it.", "작업을 확인하세요. 취소는 허용되는 단계에서만 요청할 수 있습니다.", "اعرض المهمة. لا يمكن طلب الإلغاء إلا حيث تسمح المرحلة بذلك."],
  "verified-zero": ["Open the basis to see why the value is zero.", "근거를 열어 값이 0인 이유를 확인하세요.", "افتح الأساس لمعرفة سبب كون القيمة صفرًا."],
  none: ["Use a permitted registration path to add one.", "허용된 등록 경로에서 추가하세요.", "استخدم مسار تسجيل مسموحًا لإضافة عنصر."],
  "not-received": ["Check with the owner or the expected external step, then check again.", "담당자 또는 예상 외부 단계를 확인한 뒤 다시 확인하세요.", "تحقق مع المسؤول أو الخطوة الخارجية المتوقعة، ثم أعد التحقق."],
  unsupported: ["Use a verified file path or an alternative owner.", "검증된 파일 경로나 대체 담당자를 이용하세요.", "استخدم مسار ملف مُتحقَّقًا منه أو مسؤولًا بديلًا."],
  denied: ["Hand the limited task to someone permitted, then check again.", "권한 있는 사람에게 제한 작업을 인계한 뒤 다시 확인하세요.", "سلّم المهمة المحدودة إلى شخص مخوَّل، ثم أعد التحقق."],
  stale: ["The value is kept but is not current.", "값은 유지되지만 최신값이 아닙니다.", "القيمة محفوظة لكنها ليست حديثة."],
  blocked: ["Resolve the cause. Approval cannot bypass a block.", "원인을 해결하세요. 승인으로 차단을 우회할 수 없습니다.", "عالج السبب. لا يمكن للموافقة تجاوز الحظر."],
  "outcome-unknown": ["Look up the state again or ask the owner to review it. Do not issue it again.", "상태를 다시 조회하거나 담당자 검토를 요청하세요. 다시 발행하지 마세요.", "استعلم عن الحالة مجددًا أو اطلب مراجعة المسؤول. لا تُصدره مرة أخرى."],
  partial: ["Resolve the failed or held items, then resume only that scope.", "실패·보류 항목을 해소한 뒤 해당 범위만 재개하세요.", "عالج العناصر الفاشلة أو المعلقة، ثم استأنف ذلك النطاق فقط."],
  failure: ["Your input is kept. Return to the last successful point.", "입력은 보존됩니다. 마지막 성공 지점으로 돌아가세요.", "إدخالك محفوظ. عُد إلى آخر نقطة ناجحة."],
  "signed-out": ["You are not signed in, so this data cannot be read. Sign in to load it.", "로그인하지 않아 이 데이터를 조회할 수 없습니다. 로그인한 뒤 조회하세요.", "لم تسجّل الدخول، لذا لا يمكن قراءة هذه البيانات. سجّل الدخول لعرضها."],
  "session-ended": ["This data could not be read because your session is no longer valid. Sign in again to continue.", "세션이 더 이상 유효하지 않아 이 데이터를 조회할 수 없습니다. 다시 로그인해 주세요.", "تعذّرت قراءة هذه البيانات لأن جلستك لم تعد صالحة. سجّل الدخول مرة أخرى للمتابعة."],
} as const satisfies Record<string, Words>;

export const misc = {
  missing: ["Not available", "확인할 수 없음", "غير متاح"],
  needsConfirmation: ["Needs confirmation", "확인 필요", "يحتاج إلى تأكيد"],
  staleTag: ["Stale", "오래됨", "قديم"],
  computing: ["Computing", "계산 중", "جارٍ الحساب"],
  unbalanced: ["These counts do not add up to the targets.", "이 건수의 합이 대상 수와 맞지 않습니다.", "هذه الأعداد لا يساوي مجموعها عدد الأهداف."],
  retrySafe: ["Safe to retry", "재시도 안전", "إعادة المحاولة آمنة"],
  retryUnsafe: ["Not safe to retry", "재시도 불안전", "إعادة المحاولة غير آمنة"],
  verified: ["verified", "확인됨", "مُتحقَّق"],
  signIn: ["Sign in", "로그인", "تسجيل الدخول"],
  signInAgain: ["Sign in again", "다시 로그인", "تسجيل الدخول مرة أخرى"],
  preview: ["Preview, not signed in", "미리보기 · 로그인하지 않음", "معاينة، لم يتم تسجيل الدخول"],
  readAction: ["View", "조회", "عرض"],
  outOfScope: ["This item is outside your assigned scope, so its details are not shown.", "이 항목은 지정된 열람 범위 밖이므로 상세를 표시하지 않습니다.", "هذا العنصر خارج نطاقك المخصص، لذلك لا تُعرض تفاصيله."],
  technical: ["Technical reference", "기술 참조", "المرجع التقني"],
  recheckAccess: ["Check access again", "권한 다시 확인", "التحقق من الصلاحية مجددًا"],
} as const satisfies Record<string, Words>;

export const marks = {
  none: ["None", "없음", "لا يوجد"],
  "not-aggregated": ["Not aggregated", "미집계", "غير مُجمَّع"],
  unmeasurable: ["Unmeasurable", "측정불가", "غير قابل للقياس"],
  unsupported: ["Unsupported", "미지원", "غير مدعوم"],
  "outcome-unknown": ["Outcome unknown", "결과 미확인", "النتيجة غير معروفة"],
} as const satisfies Record<string, Words>;

export const sentences = {
  loading: ["Loading. Values appear when loading finishes.", "불러오는 중입니다. 불러오기가 끝나면 값이 표시됩니다.", "جارٍ التحميل. تظهر القيم عند انتهاء التحميل."],
  loadingScope: ["Loading {x}. Values appear when loading finishes.", "{x}{을를} 불러오는 중입니다. 불러오기가 끝나면 값이 표시됩니다.", "جارٍ تحميل {x}. تظهر القيم عند انتهاء التحميل."],
  none: ["Nothing is recorded yet. This is not a zero value.", "아직 기록된 항목이 없습니다. 0 값이 아닙니다.", "لم يُسجَّل شيء بعد. هذه ليست قيمة صفرية."],
  noneObject: ["No {x} recorded yet. This is not a zero value.", "아직 기록된 {x}{이가} 없습니다. 0 값이 아닙니다.", "لا يوجد {x} مسجَّل بعد. هذه ليست قيمة صفرية."],
  "verified-zero": ["The value is zero, and this zero has been checked.", "값은 0이며, 이 0은 확인된 값입니다.", "القيمة صفر، وقد تم التحقق من هذا الصفر."],
  "not-received": ["Not received yet. The value is unknown, not zero or empty.", "아직 수신되지 않았습니다. 값은 0이나 빈 값이 아니라 알 수 없는 상태입니다.", "لم يُستلم بعد. القيمة غير معروفة، وليست صفرًا أو فارغة."],
  failure: ["This could not be read. The value is unknown, not zero or empty.", "조회하지 못했습니다. 값은 0이나 빈 값이 아니라 알 수 없는 상태입니다.", "تعذّرت القراءة. القيمة غير معروفة، وليست صفرًا أو فارغة."],
} as const satisfies Record<string, Words>;

const particles = { 이가: ["이", "가", "이(가)"], 을를: ["을", "를", "을(를)"] } as const;

export function particle(word: string, pair: keyof typeof particles): string {
  const code = word.trim().slice(-1).charCodeAt(0);
  if (!(code >= 0xac00 && code <= 0xd7a3)) return particles[pair][2];
  return (code - 0xac00) % 28 !== 0 ? particles[pair][0] : particles[pair][1];
}

export const fill = (l: Locale, w: Words, x: string) =>
  pick(l, w).replace(/\{x\}(\{(이가|을를)\})?/, (_, __, pair: keyof typeof particles | undefined) => (pair ? x + particle(x, pair) : x));

const accessScreen: Words =["Users and access", "사용자·접근", "المستخدمون والوصول"];

export function deniedGuidance(l: Locale, target: string): string {
  const where = pick(l, accessScreen);
  return pick(l, [
    `You don't have permission to view ${target}. Workspace administrators can grant access in ${where}.`,
    `이 계정에는 ‘${target}’ 조회 권한이 없습니다. 워크스페이스 관리자가 ‘${where}’에서 권한을 부여할 수 있습니다.`,
    `ليست لديك صلاحية عرض «${target}». يمكن لمسؤولي مساحة العمل منح الوصول من «${where}».`,
  ]);
}
