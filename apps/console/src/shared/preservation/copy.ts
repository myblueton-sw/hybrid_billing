import type { Locale } from "../types";

const t = (l: Locale, en: string, ko: string, ar: string) => (l === "ko" ? ko : l === "ar" ? ar : en);
type W = Record<string, [string, string, string]>;
const pick = (l: Locale, words: W, code: string, fallback: string) => {
  const w = words[code];
  return w ? t(l, w[0], w[1], w[2]) : fallback;
};

const verdicts: W = {
  reproducible: ["Reproducible", "재현 가능", "قابلة لإعادة الإنتاج"],
  held: ["Held", "보존됨", "محفوظة"],
  broken: ["Not fully held", "일부 미보존", "غير محفوظة بالكامل"],
  purged: ["Purged", "폐기됨", "أُتلفت"],
};
const reruns: W = {
  operational: ["In the running service", "운영 서비스에서 가능", "في الخدمة العاملة"],
  isolated_only: ["Isolated verification only", "격리 검증 환경에서만", "في بيئة تحقق معزولة فقط"],
};
const roles: W = {
  source_original: ["Source original", "원천 원본", "المصدر الأصلي"],
  input_manifest: ["Input manifest", "입력 매니페스트", "بيان الإدخال"],
  mapping: ["Mapping revision", "매핑 개정", "مراجعة الربط"],
  attribution: ["Attribution", "귀속", "الإسناد"],
  policy: ["Pricing policy", "가격 정책", "سياسة التسعير"],
  fx: ["Exchange rate", "환율", "سعر الصرف"],
  engine: ["Engine version", "엔진 버전", "إصدار المحرك"],
  module: ["Module version", "모듈 버전", "إصدار الوحدة"],
  result: ["Result", "산출 결과", "النتيجة"],
  document: ["Document", "문서", "المستند"],
  source_extraction: ["Source extraction", "원천 추출본", "مستخرَج المصدر"],
  extraction_verification: ["Extraction verification", "추출 검증", "التحقق من الاستخراج"],
};
const verifications: W = {
  product_copy: ["Product store copy", "제품 저장소 사본", "نسخة في مخزن المنتج"],
  declared: ["Declared, not enforced", "선언됨, 강제되지 않음", "مُعلَن، غير مُلزِم"],
  unverified: ["Not verified", "검증되지 않음", "لم يُتحقَّق منها"],
  unknown: ["Verification not recognised", "확인할 수 없는 검증 상태", "حالة تحقق غير معروفة"],
};
const losses: W = {
  expired: ["Store retention ended", "저장소 보관 기간 종료", "انتهت مدة الاحتفاظ في المخزن"],
  deleted: ["Deleted from the store", "저장소에서 삭제됨", "حُذفت من المخزن"],
  access_revoked: ["Store access revoked", "저장소 접근 회수됨", "أُلغي الوصول إلى المخزن"],
  corrupted: ["Content check failed", "내용 검사 실패", "فشل التحقق من المحتوى"],
  verification_withdrawn: ["Verification withdrawn", "검증 철회됨", "سُحب التحقق"],
  other: ["Reason not recognised", "확인할 수 없는 사유", "سبب غير معروف"],
};
const causes: W = {
  lost: ["No copy is held", "보존된 사본 없음", "لا توجد نسخة محفوظة"],
  verification_ended: ["Verification ended", "검증 기간 종료", "انتهى التحقق"],
};
const gapReasons: W = {
  capture_failed: ["Capture failed", "수집 실패", "فشل الالتقاط"],
  emergency_revocation: ["Emergency revocation", "긴급 회수", "إلغاء طارئ"],
  received_after_end: ["Received after the period ended", "기간 종료 후 수신", "وردت بعد انتهاء الفترة"],
  copy_failed: ["Copy for a hold failed", "보류용 사본 생성 실패", "فشل النسخ لأجل التعليق"],
};
const holdStates: W = { active: ["In force", "유지 중", "سارٍ"], released: ["Released", "해제됨", "مرفوع"] };
const gapStates: W = { open: ["Open", "미해소", "مفتوحة"], closed: ["Closed", "해소됨", "مغلقة"] };
const proposalStates: W = {
  pending: ["Waiting for approval", "승인 대기", "بانتظار الاعتماد"],
  approved: ["Approved and applied", "승인되어 적용됨", "اعتُمد وطُبّق"],
  withdrawn: ["Withdrawn", "철회됨", "مسحوب"],
  closed: ["Closed: the proposer lost the right", "종료됨: 제안자 권한 상실", "مُغلق: فقد المقترِح الصلاحية"],
  stale: ["Out of date: propose again", "기준 변경: 다시 제안 필요", "قديم: اقترح من جديد"],
};
const proposalKinds: W = {
  release: ["Release a hold", "보류 해제", "رفع تعليق"],
  purge: ["Purge a bundle", "묶음 폐기", "إتلاف حزمة"],
  delete: ["Delete an artifact", "자료 삭제", "حذف عنصر"],
  shorten: ["Shorten a retention", "보존 기한 단축", "تقصير مدة الاحتفاظ"],
  close_gap: ["Close a gap", "공백 해소", "إغلاق فجوة"],
};
const releaseWords: W = {
  matter_closed: ["The matter is closed", "사안 종결", "أُغلقت المسألة"],
  placed_in_error: ["Placed in error", "잘못 등록됨", "وُضع عن طريق الخطأ"],
  operator: ["Operator decision", "운영자 결정", "قرار المشغّل"],
};
const purgeWords: W = { retention_ended: ["The retention has ended", "보존 기한 종료", "انتهت مدة الاحتفاظ"], operator: ["Operator decision", "운영자 결정", "قرار المشغّل"] };
const deleteWords: W = {
  retention_ended: ["The retention has ended", "보존 기한 종료", "انتهت مدة الاحتفاظ"],
  wrong_registration: ["Registered by mistake", "잘못 등록됨", "سُجّل عن طريق الخطأ"],
  operator: ["Operator decision", "운영자 결정", "قرار المشغّل"],
};
const blocks: W = {
  evidence_hold: ["An evidence hold covers it", "증빙 보존 보류가 적용됨", "يشملها تعليق حذف الأدلة"],
  retention_hold: ["A retention hold covers an item", "데이터 보관 보류가 항목에 적용됨", "يشمل تعليق الاحتفاظ أحد العناصر"],
  retention_hold_unknown: ["Retention hold state unknown; treated as held", "데이터 보관 보류 상태를 알 수 없어 보류로 처리", "حالة تعليق الاحتفاظ غير معروفة، فتُعامل كمعلّقة"],
  retention_period: ["The retention period has not ended", "보존 기한이 끝나지 않음", "لم تنتهِ مدة الاحتفاظ"],
};
const outcomes: W = {
  reproduced: ["Reproduced: every digest matches", "재현됨: 모든 다이제스트 일치", "أُعيد إنتاجها: تطابقت جميع البصمات"],
  differs: ["Differs from the preserved result", "보존된 결과와 다름", "تختلف عن النتيجة المحفوظة"],
  not_reproducible: ["Cannot be reproduced", "재현할 수 없음", "تعذّرت إعادة الإنتاج"],
};
const outcomeReasons: W = {
  engine_unavailable: ["The engine version is not the running build", "엔진 버전이 실행 중인 빌드가 아님", "إصدار المحرك ليس الإصدار العامل"],
  restricted_operational: ["A restricted version: only an isolated verification workspace may rerun it", "사용 제한된 버전: 격리 검증 작업 공간에서만 재실행 가능", "إصدار مقيَّد: لا تعيد تشغيله إلا مساحة تحقق معزولة"],
  not_held: ["An item is no longer held", "보존되지 않은 항목이 있음", "عنصر لم يعد محفوظًا"],
  not_linked: ["The bundle was sealed without verified links", "검증된 연결 없이 봉인된 묶음", "خُتمت الحزمة دون روابط متحقَّق منها"],
};
const refusals: W = {
  self: ["You proposed this change, so another administrator must approve it.", "이 변경은 내가 제안했으므로 다른 관리자가 승인해야 합니다.", "أنت من اقترح هذا التغيير، لذا يجب أن يعتمده مسؤول آخر."],
  stale: ["The impact preview is out of date. Propose the change again.", "영향 미리보기가 오래되었습니다. 다시 제안하세요.", "معاينة الأثر قديمة. اقترح التغيير من جديد."],
  refused: ["Refused: a protection or prerequisite still applies (a hold, the retention period, a named item or a full list).", "거부됨: 보류, 보존 기한, 참조 중인 항목 또는 한도 초과 같은 보호 조건이 남아 있습니다.", "رُفض: ما زال شرط حماية أو متطلب قائمًا (تعليق أو مدة احتفاظ أو عنصر مُشار إليه أو قائمة ممتلئة)."],
  stage: ["Refused: the object is not in a state that allows this, or a proposal is already waiting.", "거부됨: 대상의 상태가 이 작업을 허용하지 않거나 대기 중인 제안이 이미 있습니다.", "رُفض: حالة العنصر لا تسمح بذلك، أو يوجد اقتراح قيد الانتظار."],
  invalid: ["Refused: check the values you entered.", "거부됨: 입력한 값을 확인하세요.", "رُفض: تحقّق من القيم المدخلة."],
  denied: ["You do not have the right for this action, or the object is not in this workspace.", "이 작업 권한이 없거나 대상이 이 작업 공간에 없습니다.", "لا تملك صلاحية هذا الإجراء، أو العنصر ليس في مساحة العمل هذه."],
  conflict: ["The data changed after you opened this form. Check the facts and confirm again.", "양식을 연 뒤 데이터가 바뀌었습니다. 내용을 확인하고 다시 확정하세요.", "تغيّرت البيانات بعد فتح النموذج. راجع الحقائق وأكّد مجددًا."],
  busy: ["The service is busy or unavailable. Try again later.", "서비스가 바쁘거나 사용할 수 없습니다. 나중에 다시 시도하세요.", "الخدمة مشغولة أو غير متاحة. أعد المحاولة لاحقًا."],
  unauthenticated: ["Your session ended. Sign in again.", "세션이 끝났습니다. 다시 로그인하세요.", "انتهت جلستك. سجّل الدخول مجددًا."],
  limited: ["Too many requests. Wait a moment and try again.", "요청이 너무 많습니다. 잠시 후 다시 시도하세요.", "طلبات كثيرة جدًا. انتظر قليلًا وأعد المحاولة."],
  other: ["The result is not confirmed. Sending again reuses the same request, so it cannot apply twice.", "결과를 확인하지 못했습니다. 다시 보내면 같은 요청을 재사용하므로 두 번 적용되지 않습니다.", "لم تتأكد النتيجة. إعادة الإرسال تستخدم الطلب نفسه، فلا يُطبَّق مرتين."],
};

export const pc = {
  title: (l: Locale) => t(l, "Evidence preservation", "증빙 보존", "حفظ الأدلة"),
  lead: (l: Locale) =>
    t(l, "Bundles sealed when a charge was approved: what is held, until when, and whether the result can be reproduced. Reads show only this workspace.",
      "요금 승인 시 봉인된 증빙 묶음입니다. 무엇이 언제까지 보존되는지, 결과를 재현할 수 있는지 보여 줍니다. 이 작업 공간의 자료만 표시합니다.",
      "حزم ختمت عند اعتماد رسوم: ما المحفوظ وإلى متى وهل يمكن إعادة إنتاج النتيجة. تعرض القراءات مساحة العمل هذه فقط."),
  memoryNote: (l: Locale) =>
    t(l, "This pre-launch build keeps evidence in memory: it is lost when the server restarts. Remote stores are synthetic.",
      "출시 전 빌드는 증빙을 메모리에 보관하므로 서버를 다시 시작하면 사라집니다. 원격 저장소는 합성 데이터입니다.",
      "يحفظ هذا الإصدار السابق للإطلاق الأدلة في الذاكرة، فتضيع عند إعادة تشغيل الخادم. المخازن البعيدة اصطناعية."),
  bundles: (l: Locale) => t(l, "Evidence bundles", "증빙 묶음", "حزم الأدلة"),
  bundle: (l: Locale) => t(l, "Evidence bundle", "증빙 묶음", "حزمة الأدلة"),
  noBundles: (l: Locale) =>
    t(l, "No evidence bundle has been sealed in this workspace. A bundle is sealed when a charge is approved.", "이 작업 공간에 봉인된 증빙 묶음이 없습니다. 요금이 승인되면 묶음이 봉인됩니다.", "لم تُختم أي حزمة أدلة في مساحة العمل هذه. تُختم الحزمة عند اعتماد رسوم."),
  loading: (l: Locale) => t(l, "Loading…", "불러오는 중…", "جارٍ التحميل…"),
  readFailed: (l: Locale) => t(l, "This list could not be read.", "이 목록을 읽지 못했습니다.", "تعذّرت قراءة هذه القائمة."),
  deniedRead: (l: Locale) =>
    t(l, "You do not have the right to view preserved evidence in this workspace.", "이 작업 공간의 보존 증빙을 볼 권한이 없습니다.", "لا تملك صلاحية عرض الأدلة المحفوظة في مساحة العمل هذه."),
  retry: (l: Locale) => t(l, "Try again", "다시 시도", "أعد المحاولة"),
  reload: (l: Locale) => t(l, "Reload", "새로 고침", "إعادة التحميل"),
  open: (l: Locale) => t(l, "Open", "열기", "فتح"),
  openBundle: (l: Locale, id: string) => t(l, `Open bundle ${id}`, `묶음 ${id} 열기`, `فتح الحزمة ${id}`),
  close: (l: Locale) => t(l, "Close", "닫기", "إغلاق"),
  selected: (l: Locale) => t(l, "Selected", "선택됨", "محدد"),
  colBundle: (l: Locale) => t(l, "Bundle", "묶음", "الحزمة"),
  colCustomer: (l: Locale) => t(l, "Customer", "고객", "العميل"),
  colPeriod: (l: Locale) => t(l, "Period", "기간", "الفترة"),
  colVerdict: (l: Locale) => t(l, "Verdict", "판정", "الحكم"),
  colRetained: (l: Locale) => t(l, "Retained until", "보존 기한", "محفوظة حتى"),
  colHolds: (l: Locale) => t(l, "Evidence holds", "증빙 보존 보류", "تعليقات حذف الأدلة"),
  colRole: (l: Locale) => t(l, "Role", "역할", "الدور"),
  colArtifact: (l: Locale) => t(l, "Artifact", "자료", "العنصر"),
  colVersion: (l: Locale) => t(l, "Version", "버전", "الإصدار"),
  colDigest: (l: Locale) => t(l, "SHA-256 digest", "SHA-256 다이제스트", "بصمة SHA-256"),
  colSize: (l: Locale) => t(l, "Size (bytes)", "크기(바이트)", "الحجم (بايت)"),
  colCopies: (l: Locale) => t(l, "Copies and verification", "사본과 검증", "النسخ والتحقق"),
  colAction: (l: Locale) => t(l, "Action", "작업", "الإجراء"),
  colState: (l: Locale) => t(l, "State", "상태", "الحالة"),
  colReason: (l: Locale) => t(l, "Reason", "사유", "السبب"),
  colScope: (l: Locale) => t(l, "Covers", "적용 범위", "النطاق"),
  colPlacer: (l: Locale) => t(l, "Placed by", "등록자", "وضعه"),
  colOwner: (l: Locale) => t(l, "Follow-up owner", "후속 담당자", "مسؤول المتابعة"),
  colPath: (l: Locale) => t(l, "Follow-up path", "후속 경로", "مسار المتابعة"),
  colGap: (l: Locale) => t(l, "Gap", "공백", "الفجوة"),
  colProposal: (l: Locale) => t(l, "Proposal", "제안", "الاقتراح"),
  colKind: (l: Locale) => t(l, "Change", "변경", "التغيير"),
  colSubject: (l: Locale) => t(l, "Subject", "대상", "الموضوع"),
  colProposer: (l: Locale) => t(l, "Proposed by", "제안자", "المقترِح"),
  colProposed: (l: Locale) => t(l, "Proposed at", "제안 시각", "وقت الاقتراح"),
  colStore: (l: Locale) => t(l, "Store", "저장소", "المخزن"),
  colInstances: (l: Locale) => t(l, "Copies of this workspace", "이 작업 공간의 사본", "نسخ مساحة العمل هذه"),
  colLost: (l: Locale) => t(l, "Lost copies", "유실된 사본", "النسخ المفقودة"),
  colKeys: (l: Locale) => t(l, "Key responsibility", "키 책임", "مسؤولية المفتاح"),
  colBlocked: (l: Locale) => t(l, "Why it cannot be purged", "폐기할 수 없는 이유", "سبب تعذّر الإتلاف"),
  factState: (l: Locale) => t(l, "Bundle state", "묶음 상태", "حالة الحزمة"),
  factVerdict: (l: Locale) => t(l, "Preservation verdict", "보존 판정", "حكم الحفظ"),
  factRerun: (l: Locale) => t(l, "Rerun mode", "재실행 방식", "وضع إعادة التشغيل"),
  factConfirmed: (l: Locale) => t(l, "Sealed at", "봉인 시각", "وقت الختم"),
  factRetained: (l: Locale) => t(l, "Retained until", "보존 기한", "محفوظة حتى"),
  factCurrent: (l: Locale) => t(l, "Current bundle for its charge", "해당 요금의 현재 묶음", "الحزمة الحالية لرسومها"),
  factTarget: (l: Locale) => t(l, "Financial target", "금융 대상", "الهدف المالي"),
  factDigest: (l: Locale) => t(l, "Bundle digest", "묶음 다이제스트", "بصمة الحزمة"),
  factLinks: (l: Locale) => t(l, "Links verified at sealing", "봉인 시 연결 검증", "الروابط المتحقَّق منها عند الختم"),
  factHolds: (l: Locale) => t(l, "Evidence holds", "증빙 보존 보류", "تعليقات حذف الأدلة"),
  factRetentionHold: (l: Locale) => t(l, "Retention hold", "데이터 보관 보류", "تعليق الاحتفاظ"),
  factGapRule: (l: Locale) => t(l, "Open gaps at sealing", "봉인 시 미해소 공백 처리", "الفجوات المفتوحة عند الختم"),
  factSupersedes: (l: Locale) => t(l, "Replaces bundle", "대체한 묶음", "تحل محل الحزمة"),
  factSupersededBy: (l: Locale) => t(l, "Replaced by", "대체한 새 묶음", "استُبدلت بـ"),
  factCorrection: (l: Locale) => t(l, "Correction reason", "정정 사유", "سبب التصحيح"),
  factShortened: (l: Locale) => t(l, "Retention shortened", "보존 기한 단축", "قُصّرت مدة الاحتفاظ"),
  factPurge: (l: Locale) => t(l, "Purge reason", "폐기 사유", "سبب الإتلاف"),
  factProtected: (l: Locale) => t(l, "Protected from purge", "폐기 보호", "محمية من الإتلاف"),
  yes: (l: Locale) => t(l, "Yes", "예", "نعم"),
  no: (l: Locale) => t(l, "No", "아니요", "لا"),
  none: (l: Locale) => t(l, "None", "없음", "لا يوجد"),
  unknown: (l: Locale) => t(l, "Unknown", "알 수 없음", "غير معروف"),
  gapRule: (l: Locale, v: string) => (v === "refuse" ? t(l, "Refuse to seal", "봉인 거부", "رفض الختم") : v === "bind" ? t(l, "Seal and bind the gaps", "봉인하고 공백을 묶음에 연결", "الختم وربط الفجوات") : v),
  externalHold: (l: Locale, v: string) => (v === "held" ? t(l, "Covers an item", "항목에 적용됨", "يشمل عنصرًا") : v === "unknown" ? t(l, "Unknown; treated as held", "알 수 없음, 보류로 처리", "غير معروف، يُعامل كمعلّق") : t(l, "None", "없음", "لا يوجد")),
  items: (l: Locale) => t(l, "Items", "항목", "العناصر"),
  noItems: (l: Locale) => t(l, "This bundle lists no items; a purged bundle keeps none.", "이 묶음에는 항목이 없습니다. 폐기된 묶음은 항목을 남기지 않습니다.", "لا تتضمن هذه الحزمة عناصر؛ الحزمة المتلفة لا تحتفظ بأي عنصر."),
  atRisk: (l: Locale) => t(l, "At-risk items", "위험 항목", "العناصر المعرّضة للخطر"),
  atRiskLead: (l: Locale) =>
    t(l, "Held now, but no copy is held until the retention ends, or no product copy exists while a hold applies.", "현재는 보존되지만 보존 기한까지 유지되는 사본이 없거나, 보류 중인데 제품 저장소 사본이 없습니다.", "محفوظة الآن، لكن لا توجد نسخة محفوظة حتى نهاية مدة الاحتفاظ، أو لا توجد نسخة في مخزن المنتج أثناء التعليق."),
  broken: (l: Locale) => t(l, "Items not held", "보존되지 않은 항목", "عناصر غير محفوظة"),
  shownOf: (l: Locale, shown: number, total: number) => t(l, `Shown: ${shown} of ${total}`, `표시: ${total}건 중 ${shown}건`, `المعروض: ${shown} من ${total}`),
  noneListed: (l: Locale) => t(l, "None.", "없음.", "لا يوجد."),
  boundGaps: (l: Locale) => t(l, "Gaps bound at sealing", "봉인 시 연결된 공백", "الفجوات المرتبطة عند الختم"),
  openGaps: (l: Locale) => t(l, "Open gaps for this customer and period", "이 고객·기간의 미해소 공백", "الفجوات المفتوحة لهذا العميل والفترة"),
  gaps: (l: Locale) => t(l, "Evidence gaps", "증빙 공백", "فجوات الأدلة"),
  noGaps: (l: Locale) => t(l, "No evidence gap is recorded in this workspace.", "이 작업 공간에 기록된 증빙 공백이 없습니다.", "لا توجد فجوة أدلة مسجّلة في مساحة العمل هذه."),
  stores: (l: Locale) => t(l, "Evidence stores", "증빙 저장소", "مخازن الأدلة"),
  storesLead: (l: Locale) =>
    t(l, "The product store and only the remote stores that hold a copy for this workspace. A local directory store is declared, not enforced: nothing prevents its files from being changed or removed.",
      "제품 저장소와 이 작업 공간의 사본을 가진 원격 저장소만 표시합니다. 로컬 디렉터리 저장소는 선언만 되고 강제되지 않습니다. 파일 변경이나 삭제를 막지 않습니다.",
      "مخزن المنتج والمخازن البعيدة التي تحفظ نسخة لمساحة العمل هذه فقط. مخزن الدليل المحلي مُعلَن غير مُلزِم: لا شيء يمنع تغيير ملفاته أو إزالتها."),
  storeKind: (l: Locale, kind: string, backend: string) =>
    kind === "product" ? t(l, `Product store (${backend || "memory"})`, `제품 저장소(${backend || "memory"})`, `مخزن المنتج (${backend || "memory"})`)
      : kind === "local_fs" ? t(l, "Local directory (local_fs)", "로컬 디렉터리(local_fs)", "دليل محلي (local_fs)")
        : kind === "synthetic" ? t(l, "Synthetic store", "합성 저장소", "مخزن اصطناعي") : kind,
  keys: (l: Locale, v: string) => (v === "installation" ? t(l, "The installation, in memory", "설치 인스턴스(메모리 보관)", "التثبيت، في الذاكرة") : v ? v : "—"),
  verifiedUntil: (l: Locale) => t(l, "Lock declared until", "선언된 잠금 종료", "القفل مُعلَن حتى"),
  lostCopy: (l: Locale) => t(l, "Lost", "유실", "مفقودة"),
  restricted: (l: Locale) => t(l, "Restricted version", "사용 제한된 버전", "إصدار مقيَّد"),
  deleted: (l: Locale) => t(l, "Deleted", "삭제됨", "محذوف"),
  download: (l: Locale) => t(l, "Download", "내려받기", "تنزيل"),
  downloadItem: (l: Locale, artifact: string) => t(l, `Download ${artifact}`, `${artifact} 내려받기`, `تنزيل ${artifact}`),
  notHeld: (l: Locale) => t(l, "Not held: no download", "보존되지 않음: 내려받기 불가", "غير محفوظ: لا يمكن التنزيل"),
  downloading: (l: Locale) => t(l, "Downloading…", "내려받는 중…", "جارٍ التنزيل…"),
  downloaded: (l: Locale, digest: string) => t(l, `Downloaded. Server digest: ${digest}`, `내려받았습니다. 서버 다이제스트: ${digest}`, `اكتمل التنزيل. بصمة الخادم: ${digest}`),
  downloadFailed: (l: Locale) =>
    t(l, "The download was refused: the item is no longer held, or your download right was withdrawn.", "내려받기가 거부되었습니다. 항목이 더 이상 보존되지 않거나 내려받기 권한이 회수되었습니다.", "رُفض التنزيل: لم يعد العنصر محفوظًا، أو سُحبت صلاحية التنزيل."),
  actions: (l: Locale) => t(l, "Actions", "작업", "الإجراءات"),
  actionsLead: (l: Locale) =>
    t(l, "Release, purge, deletion and shortening only create a proposal; another administrator must approve it on the Retention and deletion screen.", "해제·폐기·삭제·단축은 제안만 만듭니다. 다른 관리자가 ‘데이터 보관·삭제’ 화면에서 승인해야 합니다.", "الرفع والإتلاف والحذف والتقصير تُنشئ اقتراحًا فقط؛ يجب أن يعتمده مسؤول آخر في شاشة «الاحتفاظ والحذف»."),
  placeHold: (l: Locale) => t(l, "Place evidence hold", "증빙 보존 보류 등록", "وضع تعليق حذف الأدلة"),
  placeScopeHold: (l: Locale) => t(l, "Place a hold on a customer and period", "고객·기간에 보류 등록", "وضع تعليق على عميل وفترة"),
  extend: (l: Locale) => t(l, "Extend retention", "보존 기한 연장", "تمديد مدة الاحتفاظ"),
  purge: (l: Locale) => t(l, "Propose purge", "폐기 제안", "اقتراح الإتلاف"),
  shorten: (l: Locale) => t(l, "Propose shortening", "기한 단축 제안", "اقتراح التقصير"),
  reproduce: (l: Locale) => t(l, "Reproduce", "재현 실행", "إعادة الإنتاج"),
  proposeRelease: (l: Locale) => t(l, "Propose release", "해제 제안", "اقتراح الرفع"),
  approve: (l: Locale) => t(l, "Approve", "승인", "اعتماد"),
  withdraw: (l: Locale) => t(l, "Withdraw", "철회", "سحب"),
  recordGap: (l: Locale) => t(l, "Record a gap", "공백 기록", "تسجيل فجوة"),
  closeGap: (l: Locale) => t(l, "Close the gap", "공백 해소", "إغلاق الفجوة"),
  restrict: (l: Locale) => t(l, "Restrict a version", "버전 사용 제한", "تقييد إصدار"),
  deleteArtifact: (l: Locale) => t(l, "Propose artifact deletion", "자료 삭제 제안", "اقتراح حذف عنصر"),
  purgeBlocked: (l: Locale) => t(l, "Purge is not offered: the bundle is protected (see the reasons on the Retention and deletion screen).", "폐기를 제안할 수 없습니다. 묶음이 보호 중입니다(‘데이터 보관·삭제’ 화면에서 사유 확인).", "لا يُعرض الإتلاف: الحزمة محمية (راجع الأسباب في شاشة «الاحتفاظ والحذف»)."),
  shortenOnly: (l: Locale) => t(l, "Shortening is offered only for a bundle replaced as confirmed in error, with no hold.", "기한 단축은 잘못 확정되어 대체되었고 보류가 없는 묶음에만 제공됩니다.", "يُعرض التقصير فقط لحزمة استُبدلت لأنها أُكّدت خطأً ولا يشملها تعليق."),
  field: {
    rationale: (l: Locale) => t(l, "Rationale (required)", "근거(필수)", "المبرّر (مطلوب)"),
    proposerRationale: (l: Locale) => t(l, "Proposer's rationale", "제안자의 근거", "مبرّر المقترِح"),
    approvalRationale: (l: Locale) => t(l, "Your approval rationale", "내 승인 근거", "مبرّر اعتمادك"),
    rationaleHint: (l: Locale, n: number) => t(l, `Recorded with the action. ${n} of 256 bytes.`, `작업과 함께 기록됩니다. 256바이트 중 ${n}바이트.`, `يُسجَّل مع الإجراء. ${n} من 256 بايت.`),
    rationaleMissing: (l: Locale) => t(l, "Enter a rationale.", "근거를 입력하세요.", "أدخل مبرّرًا."),
    rationaleLong: (l: Locale) => t(l, "The rationale is longer than 256 bytes.", "근거가 256바이트를 넘습니다.", "المبرّر أطول من 256 بايت."),
    holdReason: (l: Locale) => t(l, "Hold reference", "보류 참조", "مرجع التعليق"),
    idHint: (l: Locale) => t(l, "Letters, digits and . _ : - only, up to 128 characters.", "영문자, 숫자와 . _ : - 만, 128자 이내.", "أحرف لاتينية وأرقام و . _ : - فقط، حتى 128 حرفًا."),
    customer: (l: Locale) => t(l, "Customer ID", "고객 ID", "معرّف العميل"),
    period: (l: Locale) => t(l, "Period", "기간", "الفترة"),
    periodHint: (l: Locale) => t(l, "As the bundle names it, for example 2026-10.", "묶음에 기록된 형식, 예: 2026-10.", "كما تسمّيها الحزمة، مثل 2026-10."),
    until: (l: Locale) => t(l, "Retain until (your local time)", "보존 기한(현지 시각)", "الاحتفاظ حتى (توقيتك المحلي)"),
    untilHint: (l: Locale) => t(l, "Later than now; it can only lengthen the retention.", "현재보다 뒤여야 하며 기한을 늘리기만 합니다.", "بعد الآن؛ يطيل مدة الاحتفاظ فقط."),
    releaseReason: (l: Locale) => t(l, "Release reason", "해제 사유", "سبب الرفع"),
    purgeReason: (l: Locale) => t(l, "Purge reason", "폐기 사유", "سبب الإتلاف"),
    deleteReason: (l: Locale) => t(l, "Deletion reason", "삭제 사유", "سبب الحذف"),
    artifact: (l: Locale) => t(l, "Artifact ID", "자료 ID", "معرّف العنصر"),
    closeArtifact: (l: Locale) => t(l, "Artifact that fills the gap", "공백을 채우는 자료 ID", "العنصر الذي يسد الفجوة"),
    closeHint: (l: Locale) => t(l, "It must have the gap's role and be an item of a sealed bundle for the same customer and period.", "공백과 같은 역할이며, 같은 고객·기간의 봉인된 묶음 항목이어야 합니다.", "يجب أن يحمل دور الفجوة وأن يكون عنصرًا في حزمة مختومة للعميل والفترة نفسيهما."),
    role: (l: Locale) => t(l, "Role", "역할", "الدور"),
    gapReason: (l: Locale) => t(l, "Gap reason", "공백 사유", "سبب الفجوة"),
    owner: (l: Locale) => t(l, "Follow-up owner (user ID of an active member)", "후속 담당자(활성 멤버의 사용자 ID)", "مسؤول المتابعة (معرّف مستخدم لعضو نشط)"),
    path: (l: Locale) => t(l, "Follow-up path reference", "후속 경로 참조", "مرجع مسار المتابعة"),
    kind: (l: Locale) => t(l, "Version kind", "버전 종류", "نوع الإصدار"),
    version: (l: Locale) => t(l, "Version", "버전", "الإصدار"),
    plugin: (l: Locale) => t(l, "Plugin ID (module versions only)", "플러그인 ID(모듈 버전만)", "معرّف المكوّن الإضافي (إصدارات الوحدات فقط)"),
    restrictReason: (l: Locale) => t(l, "Restriction reference", "제한 참조", "مرجع التقييد"),
    within: (l: Locale) => t(l, "Isolated verification workspace ID (optional)", "격리 검증 작업 공간 ID(선택)", "معرّف مساحة التحقق المعزولة (اختياري)"),
    withinHint: (l: Locale) => t(l, "Empty runs it in the operational context. A workspace also needs Module administration.", "비우면 운영 맥락에서 실행합니다. 작업 공간을 지정하려면 모듈 관리 권한도 필요합니다.", "اتركه فارغًا للتشغيل في السياق التشغيلي. تحديد مساحة يتطلب أيضًا صلاحية إدارة الوحدات."),
    choose: (l: Locale) => t(l, "Choose…", "선택…", "اختر…"),
    missing: (l: Locale) => t(l, "Enter a value.", "값을 입력하세요.", "أدخل قيمة."),
    invalid: (l: Locale) => t(l, "Use letters, digits and . _ : - only, up to 128 characters.", "영문자, 숫자와 . _ : - 만 128자 이내로 입력하세요.", "استخدم أحرفًا لاتينية وأرقامًا و . _ : - فقط، حتى 128 حرفًا."),
    past: (l: Locale) => t(l, "Choose a time later than now.", "현재보다 뒤의 시각을 고르세요.", "اختر وقتًا بعد الآن."),
  },
  review: (l: Locale) => t(l, "Review", "검토", "مراجعة"),
  cancel: (l: Locale) => t(l, "Cancel", "취소", "إلغاء"),
  back: (l: Locale) => t(l, "Back to edit", "수정으로 돌아가기", "العودة إلى التعديل"),
  sending: (l: Locale) => t(l, "Sending…", "보내는 중…", "جارٍ الإرسال…"),
  confirmTitle: (l: Locale, action: string) => t(l, `Check before you send: ${action}`, `보내기 전에 확인: ${action}`, `تحقّق قبل الإرسال: ${action}`),
  check: (l: Locale) => t(l, "Check these fields", "다음 항목을 확인하세요", "تحقّق من هذه الحقول"),
  twoPersonNote: (l: Locale) =>
    t(l, "This creates a proposal only. Nothing changes until another administrator approves it.", "제안만 만듭니다. 다른 관리자가 승인하기 전에는 아무것도 바뀌지 않습니다.", "يُنشئ هذا اقتراحًا فقط. لا يتغيّر شيء حتى يعتمده مسؤول آخر."),
  approveNote: (l: Locale) =>
    t(l, "Approving applies the change now. It cannot be undone from this screen.", "승인하면 변경이 바로 적용되며 이 화면에서 되돌릴 수 없습니다.", "الاعتماد يطبّق التغيير الآن، ولا يمكن التراجع عنه من هذه الشاشة."),
  irreversible: (l: Locale) =>
    t(l, "Once approved, purged evidence and deleted bytes cannot be restored.", "승인 후 폐기된 증빙과 삭제된 바이트는 복원할 수 없습니다.", "بعد الاعتماد، لا يمكن استعادة الأدلة المتلفة أو البايتات المحذوفة."),
  holdNote: (l: Locale) =>
    t(l, "A hold blocks purge, shortening and deletion of every covered bundle. Remote-only items get a product copy; a copy that fails is recorded as a gap.", "보류는 적용된 모든 묶음의 폐기·단축·삭제를 막습니다. 원격에만 있는 항목은 제품 저장소 사본을 만들며, 사본 생성에 실패하면 공백으로 기록합니다.", "يمنع التعليق إتلاف كل حزمة مشمولة وتقصيرها وحذفها. تُنسخ العناصر البعيدة فقط إلى مخزن المنتج؛ والنسخ الفاشل يُسجَّل فجوة."),
  gapNote: (l: Locale) =>
    t(l, "A gap is a missing item that is known and owned. Under the refuse rule, an open gap blocks charge approval for its customer and period.", "공백은 알려졌고 담당자가 있는 누락 항목입니다. 거부 규칙에서는 미해소 공백이 해당 고객·기간의 요금 승인을 막습니다.", "الفجوة عنصر مفقود معروف وله مسؤول. وفق قاعدة الرفض، تمنع الفجوة المفتوحة اعتماد الرسوم لعميلها وفترتها."),
  reproduceNote: (l: Locale) =>
    t(l, "Reruns intake and normalisation in fresh registries without network access, and compares digests. It changes nothing.", "새 레지스트리에서 네트워크 없이 수집과 정규화를 다시 실행해 다이제스트를 비교합니다. 아무것도 바꾸지 않습니다.", "يعيد تشغيل الاستلام والتطبيع في سجلات جديدة دون شبكة ويقارن البصمات. لا يغيّر شيئًا."),
  restrictNote: (l: Locale) =>
    t(l, "A restricted engine or module version can only be rerun in an isolated verification workspace. Needs Module administration in the installation's workspace.", "사용 제한된 엔진·모듈 버전은 격리 검증 작업 공간에서만 재실행할 수 있습니다. 설치 기본 작업 공간의 모듈 관리 권한이 필요합니다.", "لا يُعاد تشغيل إصدار محرك أو وحدة مقيَّد إلا في مساحة تحقق معزولة. يتطلب إدارة الوحدات في مساحة عمل التثبيت."),
  done: (l: Locale, action: string) => t(l, `Done: ${action}.`, `완료: ${action}.`, `تم: ${action}.`),
  proposed: (l: Locale, id: string) => t(l, `Proposal ${id} is waiting for another administrator's approval on the Retention and deletion screen.`, `제안 ${id}이(가) ‘데이터 보관·삭제’ 화면에서 다른 관리자의 승인을 기다립니다.`, `الاقتراح ${id} بانتظار اعتماد مسؤول آخر في شاشة «الاحتفاظ والحذف».`),
  holdPlaced: (l: Locale, id: string, exposed: string, copies: string) =>
    t(l, `Hold ${id} placed. Bundles with items at risk: ${exposed}. Product copies made: ${copies}.`, `보류 ${id}을(를) 등록했습니다. 위험 항목이 있는 묶음: ${exposed}. 만든 제품 저장소 사본: ${copies}.`, `وُضع التعليق ${id}. حزم فيها عناصر معرّضة للخطر: ${exposed}. نسخ مخزن المنتج المُنشأة: ${copies}.`),
  reproduceResult: (l: Locale) => t(l, "Reproduction result", "재현 결과", "نتيجة إعادة الإنتاج"),
  reproduceContext: (l: Locale, c: string) => (c === "verification" ? t(l, "Isolated verification workspace", "격리 검증 작업 공간", "مساحة تحقق معزولة") : t(l, "Operational context", "운영 맥락", "السياق التشغيلي")),
  step: (l: Locale) => t(l, "Step", "단계", "الخطوة"),
  expected: (l: Locale) => t(l, "Expected digest", "기대 다이제스트", "البصمة المتوقعة"),
  got: (l: Locale) => t(l, "Reproduced digest", "재현 다이제스트", "البصمة المعاد إنتاجها"),
  revisionFailed: (l: Locale) => t(l, "The current revision could not be read, so nothing was sent. Try again.", "현재 리비전을 읽지 못해 보내지 않았습니다. 다시 시도하세요.", "تعذّرت قراءة المراجعة الحالية، فلم يُرسل شيء. أعد المحاولة."),
  holds: (l: Locale) => t(l, "Evidence holds", "증빙 보존 보류", "تعليقات حذف الأدلة"),
  holdsLead: (l: Locale) =>
    t(l, "Holds on evidence bundles, by customer and period or by named bundle. They are separate from the retention holds above; neither releases the other.", "고객·기간 또는 지정 묶음 단위의 증빙 묶음 보류입니다. 위의 데이터 보관 보류와 별개이며 서로를 해제하지 않습니다.", "تعليقات على حزم الأدلة حسب العميل والفترة أو حسب حزمة مسمّاة. منفصلة عن تعليقات الاحتفاظ أعلاه، ولا يرفع أحدهما الآخر."),
  noHolds: (l: Locale) => t(l, "No evidence hold is recorded in this workspace.", "이 작업 공간에 기록된 증빙 보존 보류가 없습니다.", "لا يوجد تعليق حذف أدلة مسجّل في مساحة العمل هذه."),
  releasePending: (l: Locale, id: string) => t(l, `Release proposal ${id} is waiting`, `해제 제안 ${id} 대기 중`, `اقتراح الرفع ${id} قيد الانتظار`),
  proposals: (l: Locale) => t(l, "Evidence proposals", "증빙 변경 제안", "اقتراحات الأدلة"),
  proposalsLead: (l: Locale) =>
    t(l, "Two-person changes. The proposer can withdraw; only another administrator can approve.", "2인 변경입니다. 제안자는 철회할 수 있고, 승인은 다른 관리자만 할 수 있습니다.", "تغييرات بشخصين. يمكن للمقترِح السحب، ولا يعتمد إلا مسؤول آخر."),
  noProposals: (l: Locale) => t(l, "No evidence proposal is recorded in this workspace.", "이 작업 공간에 기록된 증빙 변경 제안이 없습니다.", "لا يوجد اقتراح أدلة مسجّل في مساحة العمل هذه."),
  you: (l: Locale) => t(l, "you", "나", "أنت"),
  ownProposal: (l: Locale) => t(l, "Your proposal: another administrator must approve it.", "내 제안: 다른 관리자가 승인해야 합니다.", "اقتراحك: يجب أن يعتمده مسؤول آخر."),
  blocked: (l: Locale) => t(l, "Evidence bundles that cannot be purged", "폐기할 수 없는 증빙 묶음", "حزم أدلة يتعذّر إتلافها"),
  blockedLead: (l: Locale) =>
    t(l, "Sealed bundles on this page that are protected, with each reason. A bundle is purged only after a two-person approval once nothing protects it.", "이 페이지에서 보호 중인 봉인 묶음과 사유입니다. 보호 조건이 모두 없어진 뒤 2인 승인을 거쳐야 폐기됩니다.", "الحزم المختومة المحمية في هذه الصفحة مع كل سبب. لا تُتلف الحزمة إلا باعتماد شخصين بعد زوال كل حماية."),
  noBlocked: (l: Locale) => t(l, "No bundle on this page is protected from purge.", "이 페이지에 폐기 보호 중인 묶음이 없습니다.", "لا توجد حزمة محمية من الإتلاف في هذه الصفحة."),
  exposed: (l: Locale) => t(l, "Bundles with items not held or at risk", "미보존·위험 항목이 있는 묶음", "حزم فيها عناصر غير محفوظة أو معرّضة للخطر"),
  exposedLead: (l: Locale) =>
    t(l, "Open a bundle in Source evidence to see which items and why.", "어떤 항목이 왜 해당하는지는 ‘원천 증빙’에서 묶음을 열어 확인하세요.", "افتح الحزمة في «أدلة المصدر» لمعرفة العناصر والسبب."),
  noExposed: (l: Locale) => t(l, "No bundle has an item that is not held or at risk.", "미보존·위험 항목이 있는 묶음이 없습니다.", "لا توجد حزمة فيها عنصر غير محفوظ أو معرّض للخطر."),
  exposedCount: (l: Locale, total: number, complete: boolean) =>
    complete ? t(l, `Bundles: ${total}`, `묶음: ${total}건`, `الحزم: ${total}`) : t(l, `Bundles: ${total}; the first 100 are listed`, `묶음: ${total}건, 처음 100건만 표시`, `الحزم: ${total}؛ تُعرض أول 100 فقط`),
  openInS05: (l: Locale, id: string) => t(l, `Open ${id} in Source evidence`, `‘원천 증빙’에서 ${id} 열기`, `فتح ${id} في «أدلة المصدر»`),
  deletion: (l: Locale) => t(l, "Delete an evidence artifact", "증빙 자료 삭제", "حذف عنصر أدلة"),
  deletionLead: (l: Locale) =>
    t(l, "Only an artifact that no bundle names can be deleted, after a two-person approval. Bytes are removed only after the registry deletion succeeds.", "어떤 묶음도 참조하지 않는 자료만 2인 승인 후 삭제할 수 있습니다. 레지스트리 삭제가 성공한 뒤에만 바이트를 지웁니다.", "لا يُحذف إلا عنصر لا تسمّيه أي حزمة، بعد اعتماد شخصين. لا تُزال البايتات إلا بعد نجاح الحذف من السجل."),
  rows: (l: Locale) => t(l, "Matching count", "일치 항목 수", "عدد النتائج المطابقة"),
  verdict: (l: Locale, v: string) => pick(l, verdicts, v, v),
  rerun: (l: Locale, v: string) => pick(l, reruns, v, v || "—"),
  role: (l: Locale, v: string) => pick(l, roles, v, v),
  verification: (l: Locale, v: string) => pick(l, verifications, v, v),
  loss: (l: Locale, v: string) => pick(l, losses, v, ""),
  cause: (l: Locale, v: string) => pick(l, causes, v, v),
  gapReason: (l: Locale, v: string) => pick(l, gapReasons, v, v),
  holdState: (l: Locale, v: string) => pick(l, holdStates, v, v),
  gapState: (l: Locale, v: string) => pick(l, gapStates, v, v),
  proposalState: (l: Locale, v: string) => pick(l, proposalStates, v, v),
  proposalKind: (l: Locale, v: string) => pick(l, proposalKinds, v, v),
  releaseReason: (l: Locale, v: string) => pick(l, releaseWords, v, v),
  purgeReason: (l: Locale, v: string) => pick(l, purgeWords, v, v),
  deleteReason: (l: Locale, v: string) => pick(l, deleteWords, v, v),
  block: (l: Locale, v: string) => pick(l, blocks, v, v),
  outcome: (l: Locale, v: string) => pick(l, outcomes, v, v),
  outcomeReason: (l: Locale, v: string) => pick(l, outcomeReasons, v, v),
  refusal: (l: Locale, v: string) => pick(l, refusals, v, ""),
  bundleState: (l: Locale, v: string) => (v === "confirmed" ? t(l, "Sealed", "봉인됨", "مختومة") : v === "purged" ? t(l, "Purged", "폐기됨", "أُتلفت") : v),
};

export function rationaleLabelOf(l: Locale, label?: string): string {
  return label ?? pc.field.rationale(l);
}
