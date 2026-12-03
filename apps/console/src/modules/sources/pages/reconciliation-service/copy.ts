import type { Locale } from "../../../../shared/types";

type W = [string, string, string];
const t = (l: Locale, w: W) => (l === "ko" ? w[1] : l === "ar" ? w[2] : w[0]);
const fill = (text: string, values: Record<string, string | number>) => text.replace(/\{(\w+)\}/g, (_, k: string) => String(values[k] ?? ""));
const table = (words: Record<string, W>) => (l: Locale, code: string): string | null => (words[code] ? t(l, words[code]) : null);

const words = {
  title: ["Reconciliation service", "대사 서비스", "خدمة المطابقة"],
  synthetic: ["Synthetic sample data", "합성 샘플 데이터", "بيانات نموذجية اصطناعية"],
  lead: [
    "Compares one provider document revision with the counted internal cost of the same issuer, account, period and currency.",
    "공급자 문서 개정 하나를 같은 발행자·계정·기간·통화의 집계 대상 내부 원가와 비교합니다.",
    "يقارن نسخة واحدة من مستند المزوّد بالتكلفة الداخلية المحتسبة لنفس المُصدِر والحساب والفترة والعملة.",
  ],
  separate: [
    "The local source and storage check and the synthetic input review are separate and are not counted here:",
    "로컬 원본·저장 대사와 합성 입력 데이터 확인은 별도이며 여기에 합산되지 않습니다:",
    "فحص المصدر والتخزين المحلي ومراجعة بيانات الإدخال الاصطناعية منفصلان ولا يُحتسبان هنا:",
  ],
  localCheck: ["local source and storage check", "로컬 원본·저장 대사", "فحص المصدر والتخزين المحلي"],
  inputReview: ["synthetic input review", "합성 입력 데이터 확인", "مراجعة بيانات الإدخال الاصطناعية"],
  rightsTitle: ["What you can do here", "여기에서 할 수 있는 일", "ما يمكنك فعله هنا"],
  canRun: ["Open, close and reopen runs", "실행 시작·종료·다시 열기", "فتح التشغيلات وإغلاقها وإعادة فتحها"],
  canExplain: ["Add explanation lines and have the server check them", "설명 항목 추가와 서버 대조 요청", "إضافة بنود تفسير وطلب مطابقتها من الخادم"],
  canApprove: ["Propose and approve voids, revision corrections and profile changes", "무효 처리·개정 정정·프로필 변경 제안과 승인", "اقتراح الإلغاء وتصحيح النسخ وتغيير الملف واعتمادها"],
  youCan: ["You can", "할 수 있음", "يمكنك"],
  youCannot: ["You cannot", "할 수 없음", "لا يمكنك"],
  rightsUnknown: [
    "Your rights could not be read; actions are checked when you send.",
    "권한을 읽지 못했습니다. 작업은 보낼 때 확인됩니다.",
    "تعذّرت قراءة صلاحياتك؛ يُتحقَّق من الإجراءات عند الإرسال.",
  ],
  commandsScope: [
    "Voids, revision corrections and profile changes need two people: one proposes and another approves. Billing links are not created or removed here.",
    "무효 처리, 개정 정정, 프로필 변경은 두 사람이 필요합니다. 한 사람이 제안하고 다른 사람이 승인합니다. 이 화면은 청구 연결을 만들거나 제거하지 않습니다.",
    "يحتاج الإلغاء وتصحيح النسخ وتغيير الملف إلى شخصين: يقترح أحدهما ويعتمد الآخر. لا تُنشأ روابط الفوترة ولا تُزال هنا.",
  ],
  profileLine: ["Reconciliation profile v{n} (provisional)", "대사 프로필 v{n}(임시)", "ملف المطابقة الإصدار {n} (مؤقت)"],
  profileFinal: ["Reconciliation profile v{n}", "대사 프로필 v{n}", "ملف المطابقة الإصدار {n}"],
  profileOutside: [
    "The profile is installation-wide and is not shown in this workspace.",
    "프로필은 설치 전체에 적용되며 이 업무 공간에서는 표시되지 않습니다.",
    "الملف على مستوى التثبيت ولا يُعرض في مساحة العمل هذه.",
  ],
  profileNone: ["No active profile is recorded.", "기록된 활성 프로필이 없습니다.", "لا يوجد ملف نشط مسجّل."],
  contents: ["On this page", "이 페이지의 내용", "في هذه الصفحة"],
  runs: ["Runs", "실행", "التشغيلات"],
  records: ["Run records", "실행 기록", "سجلات التشغيل"],
  profile: ["Profile", "프로필", "الملف"],
  reload: ["Reload", "다시 조회", "إعادة القراءة"],
  colRun: ["Run", "실행", "التشغيل"],
  colDocument: ["Document", "문서", "المستند"],
  colRevision: ["Revision", "개정", "النسخة"],
  colCurrency: ["Currency", "통화", "العملة"],
  colState: ["State", "상태", "الحالة"],
  colVerdict: ["Verdict as recorded", "기록 당시 판정", "الحكم كما سُجِّل"],
  colSuperseded: ["Superseded", "대체됨", "مُستبدَل"],
  colChanged: ["Changed", "변경 시각", "آخر تغيير"],
  yes: ["Yes", "예", "نعم"],
  no: ["No", "아니요", "لا"],
  removed: ["Removed by retention", "보존 기한으로 제거됨", "أُزيل بموجب الاحتفاظ"],
  empty: ["No reconciliation runs in this workspace yet.", "이 업무 공간에는 아직 대사 실행이 없습니다.", "لا توجد تشغيلات مطابقة في مساحة العمل هذه بعد."],
  shown: ["{n} shown of {total}", "{total}건 중 {n}건 표시", "عُرض {n} من {total}"],
  next: ["Next runs", "다음 실행", "التشغيلات التالية"],
  previous: ["Previous runs", "이전 실행", "التشغيلات السابقة"],
  choose: ["Choose a run to see its current standing.", "실행을 선택하면 현재 상태가 표시됩니다.", "اختر تشغيلًا لعرض وضعه الحالي."],
  back: ["Back to runs", "실행 목록으로", "العودة إلى التشغيلات"],
  open: ["Open run {id}", "실행 {id} 열기", "فتح التشغيل {id}"],
  current: ["Current standing", "현재 상태", "الوضع الحالي"],
  rechecked: ["Rechecked on every read", "조회할 때마다 다시 확인", "يُعاد التحقق عند كل قراءة"],
  billing: ["Billing readiness", "청구 준비 상태", "جاهزية الفوترة"],
  cost: ["Internal cost status", "내부 원가 상태", "حالة التكلفة الداخلية"],
  readyToBill: ["Ready to bill", "청구 가능", "جاهز للفوترة"],
  notReady: ["Not ready", "청구 불가", "غير جاهز"],
  determined: ["Determined", "확정", "محددة"],
  undetermined: ["Undetermined", "미확정", "غير محددة"],
  unrecognised: ["Not recognised ({v})", "알 수 없는 값({v})", "قيمة غير معروفة ({v})"],
  combined: ["{billing} · internal cost {cost}", "{billing} · 내부 원가 {cost}", "{billing}؛ التكلفة الداخلية {cost}"],
  costWord: ["determined", "확정", "محددة"],
  costWordNot: ["undetermined", "미확정", "غير محددة"],
  groupPermanent: ["Permanent", "영구", "دائم"],
  groupResolve: ["To resolve", "해결 필요", "يلزم حلّه"],
  groupTemporary: ["Temporary — rechecked on every read", "일시적 — 조회할 때마다 다시 확인", "مؤقت — يُعاد التحقق عند كل قراءة"],
  groupNotes: ["Notes on cost", "원가 참고", "ملاحظات على التكلفة"],
  noReasons: ["No reason is recorded against billing.", "청구를 막는 사유가 없습니다.", "لا يوجد سبب مسجّل يمنع الفوترة."],
  lineStanding: ["Line standing", "항목 대조 상태", "حالة البنود"],
  amounts: ["Amounts", "금액", "المبالغ"],
  documentSide: ["Document side", "문서 측", "جانب المستند"],
  internalSide: ["Internal side", "내부 측", "الجانب الداخلي"],
  residual: ["Residual", "차액", "الفرق المتبقي"],
  explained: ["Explained", "설명된 금액", "المبلغ المفسَّر"],
  internalPending: ["Internal side not computed yet", "내부 측이 아직 계산되지 않음", "لم يُحسب الجانب الداخلي بعد"],
  categories: ["Explanation categories", "설명 분류", "فئات التفسير"],
  colCategory: ["Category", "분류", "الفئة"],
  colLines: ["Lines", "항목 수", "البنود"],
  colAmount: ["Amount", "금액", "المبلغ"],
  noCategories: ["No explanation lines yet.", "아직 설명 항목이 없습니다.", "لا توجد بنود تفسير بعد."],
  openCategories: [
    "While the run is open, only the category sums are shown; the lines are listed after it is closed.",
    "실행이 열려 있는 동안에는 분류별 합계만 표시되며, 항목은 종료 후에 나열됩니다.",
    "ما دام التشغيل مفتوحًا تُعرض مجاميع الفئات فقط؛ وتُدرج البنود بعد إغلاقه.",
  ],
  asRecorded: ["As recorded at the last close", "마지막 종료 시 기록된 내용", "كما سُجِّل عند آخر إغلاق"],
  asRecordedNote: [
    "These values were recorded when the run was closed. They are not the current standing.",
    "실행을 종료할 때 기록된 값이며 현재 상태가 아닙니다.",
    "سُجِّلت هذه القيم عند إغلاق التشغيل، وليست الوضع الحالي.",
  ],
  recordedVerdict: ["Verdict as recorded", "기록 당시 판정", "الحكم كما سُجِّل"],
  recordedReconciled: ["Every line checked, as recorded", "기록 당시 모든 항목 대조됨", "جميع البنود مطابَقة كما سُجِّل"],
  recordedUnchecked: ["Unchecked lines, as recorded", "기록 당시 미대조 항목", "بنود غير مطابَقة كما سُجِّل"],
  neverClosed: ["This run has not been closed; nothing is recorded yet.", "이 실행은 종료된 적이 없어 기록된 내용이 없습니다.", "لم يُغلق هذا التشغيل؛ لا يوجد ما سُجِّل بعد."],
  links: ["Links", "연결", "الروابط"],
  documentLink: ["Document record", "문서 기록", "سجل المستند"],
  countedLink: ["Counted internal inputs", "집계 대상 내부 입력", "المدخلات الداخلية المحتسبة"],
  billingLink: ["Billing link", "청구 연결", "رابط الفوترة"],
  poolBalance: ["Pool balance", "풀 대사", "مطابقة المجمّع"],
  noDocument: ["No document record linked", "연결된 문서 기록 없음", "لا يوجد سجل مستند مرتبط"],
  noCounted: ["No counted inputs linked", "연결된 집계 입력 없음", "لا توجد مدخلات محتسبة مرتبطة"],
  noBilling: ["No billing link recorded", "기록된 청구 연결 없음", "لا يوجد رابط فوترة مسجّل"],
  noPool: ["No pool balance recorded", "기록된 풀 대사 없음", "لا توجد مطابقة مجمّع مسجّلة"],
  billingNote: ["This screen does not create or remove billing links.", "이 화면은 청구 연결을 만들거나 제거하지 않습니다.", "لا تُنشئ هذه الشاشة روابط الفوترة ولا تزيلها."],
  linkedNotReady: [
    "Linked to billing and not ready now: charge approvals for this customer and period are refused while it is not ready; a permanent reason cannot be cleared yet (owner decision pending).",
    "청구에 연결되어 있으나 지금은 준비되지 않았습니다. 준비되지 않은 동안 이 고객·기간의 요금 승인이 거부되며, 영구 사유는 아직 해소할 수 없습니다(소유자 결정 대기).",
    "مرتبط بالفوترة وغير جاهز الآن: تُرفض اعتمادات الرسوم لهذا العميل وهذه الفترة ما دام غير جاهز؛ ولا يمكن إزالة سبب دائم بعد (بانتظار قرار المالك).",
  ],
  noExplanation: ["No explanation lines yet", "아직 설명 항목이 없음", "لا توجد بنود تفسير بعد"],
  noCustomer: ["No customer recorded", "기록된 고객 없음", "لا يوجد عميل مسجّل"],
  recordsRemoved: ["Records were removed by retention.", "기록은 보존 기한에 따라 제거되었습니다.", "أُزيلت السجلات بموجب الاحتفاظ."],
  tombstoneAt: [
    "Removed by retention on {at}. The recorded facts are kept; there is no live readiness.",
    "{at}에 보존 기한으로 제거되었습니다. 기록된 사실은 유지되며 현재 상태는 없습니다.",
    "أُزيل بموجب الاحتفاظ في {at}. الحقائق المسجّلة محفوظة؛ ولا توجد جاهزية حالية.",
  ],
  verdictLine: ["Verdict as recorded:", "기록 당시 판정:", "الحكم كما سُجِّل:"],
  period: ["Period", "기간", "الفترة"],
  manifest: ["Manifest", "매니페스트", "البيان"],
  artifact: ["Artifact", "아티팩트", "العنصر"],
  extracted: ["Extracted copy", "추출본", "نسخة مستخرَجة"],
  documentLines: ["Document lines", "문서 항목", "بنود المستند"],
  countedRuns: ["Counted runs", "집계 대상 실행", "التشغيلات المحتسبة"],
  rows: ["Rows", "행", "الصفوف"],
  digest: ["Digest", "다이제스트", "الملخّص"],
  customer: ["Customer", "고객", "العميل"],
  sealed: ["Sealed, as recorded", "기록 당시 봉인됨", "مختوم كما سُجِّل"],
  linkedAt: ["Linked", "연결 시각", "وقت الربط"],
  pool: ["Pool", "풀", "المجمّع"],
  allocated: ["Allocated", "배분됨", "الموزَّع"],
  total: ["Total", "합계", "الإجمالي"],
  changes: ["Void and correction", "무효 처리와 정정", "الإلغاء والتصحيح"],
  voidRefused: ["A void would be refused now:", "지금은 무효 처리가 거부됩니다:", "سيُرفض الإلغاء الآن:"],
  correctionRefused: ["A correction voiding this run would be refused now:", "지금은 이 실행을 무효로 만드는 정정이 거부됩니다:", "سيُرفض الآن تصحيح يُلغي هذا التشغيل:"],
  noBlock: ["No block is recorded now; the server rechecks when you send.", "지금 기록된 차단 사유는 없습니다. 보낼 때 서버가 다시 확인합니다.", "لا يوجد مانع مسجّل الآن؛ يُعيد الخادم التحقق عند الإرسال."],
  voidClear: ["Void: no block is recorded now; the server rechecks when you send.", "무효 처리: 지금 기록된 차단 사유가 없습니다. 보낼 때 서버가 다시 확인합니다.", "الإلغاء: لا يوجد مانع مسجّل الآن؛ يُعيد الخادم التحقق عند الإرسال."],
  correctionClear: ["Correction: no block is recorded now; the server rechecks when you send.", "정정: 지금 기록된 차단 사유가 없습니다. 보낼 때 서버가 다시 확인합니다.", "التصحيح: لا يوجد مانع مسجّل الآن؛ يُعيد الخادم التحقق عند الإرسال."],
  pendingVoid: ["Pending void", "대기 중인 무효 처리", "إلغاء معلّق"],
  toDocument: ["Read this run's document revisions", "이 실행의 문서 개정 조회", "قراءة نسخ مستند هذا التشغيل"],
  documents: ["Document revisions", "문서 개정", "نسخ المستند"],
  proposer: ["Proposer", "제안자", "المقترِح"],
  proposed: ["Proposed", "제안 시각", "وقت الاقتراح"],
  basis: ["Basis", "기준", "الأساس"],
  issuer: ["Issuer", "발행자", "المُصدِر"],
  account: ["Account", "계정", "الحساب"],
  opened: ["Opened", "시작 시각", "وقت الفتح"],
  openedUnder: ["Opened under profile v{n}", "프로필 v{n}으로 시작됨", "فُتح وفق الملف الإصدار {n}"],
  voidReason: ["Void reason", "무효 사유", "سبب الإلغاء"],
  tombstone: [
    "Removed by retention. The recorded facts are kept; there is no live readiness.",
    "보존 기한으로 제거되었습니다. 기록된 사실은 유지되며 현재 상태는 없습니다.",
    "أُزيل بموجب الاحتفاظ. الحقائق المسجّلة محفوظة؛ ولا توجد جاهزية حالية.",
  ],
  removedAt: ["Removed", "제거 시각", "وقت الإزالة"],
  lines: ["Explanation lines", "설명 항목", "بنود التفسير"],
  parts: ["Internal parts", "내부 구성", "الأجزاء الداخلية"],
  closes: ["Close history", "종료 이력", "سجل الإغلاق"],
  colLine: ["Line", "항목", "البند"],
  colItem: ["Document record", "문서 레코드", "سجل المستند"],
  colEvidence: ["Evidence", "근거", "الدليل"],
  colCheck: ["Check as recorded", "기록 당시 대조", "المطابقة كما سُجِّلت"],
  notChecked: ["Not checked, as recorded", "기록 당시 미대조", "غير مطابَق كما سُجِّل"],
  checkedAmount: ["Server compared {amount} at {at}", "서버가 {at}에 {amount} 대조", "قارن الخادم {amount} في {at}"],
  colPart: ["Part", "구성", "الجزء"],
  colKind: ["Kind", "종류", "النوع"],
  colSource: ["Source", "원천", "المصدر"],
  colClosed: ["Closed", "종료 시각", "وقت الإغلاق"],
  notClosed: ["Parts and lines are listed after the run is closed.", "구성과 항목은 실행이 종료된 후에 나열됩니다.", "تُدرج الأجزاء والبنود بعد إغلاق التشغيل."],
  noRows: ["None recorded.", "기록 없음.", "لا شيء مسجّل."],
  chooseRecords: ["Choose a run to see its records.", "실행을 선택하면 기록이 표시됩니다.", "اختر تشغيلًا لعرض سجلاته."],
  loading: ["Reading reconciliation records…", "대사 기록을 읽는 중…", "جارٍ قراءة سجلات المطابقة…"],
  failed: ["The reconciliation service is not answering. Nothing was changed.", "대사 서비스가 응답하지 않습니다. 변경된 것은 없습니다.", "خدمة المطابقة لا تستجيب. لم يتغيّر شيء."],
  retry: ["Try again", "다시 시도", "إعادة المحاولة"],
  permission: ["You do not hold a reconciliation right in this workspace.", "이 업무 공간에서 대사 권한이 없습니다.", "لا تملك صلاحية مطابقة في مساحة العمل هذه."],
  session: ["Your session ended. Sign in again to read reconciliation runs.", "세션이 끝났습니다. 대사 실행을 보려면 다시 로그인하세요.", "انتهت جلستك. سجّل الدخول مجددًا لقراءة تشغيلات المطابقة."],
  notFound: ["This run is not available.", "이 실행을 볼 수 없습니다.", "هذا التشغيل غير متاح."],
  code: ["Server code", "서버 코드", "رمز الخادم"],
  request: ["Request ID", "요청 ID", "معرّف الطلب"],
  scopeRule: ["Scope rule", "범위 규칙", "قاعدة النطاق"],
  bases: ["Accepted bases", "허용 기준", "الأسس المقبولة"],
  priceEvidence: ["Price evidence", "가격 근거", "دليل السعر"],
  splitDocuments: ["Split documents", "문서 분할", "تقسيم المستندات"],
  activeProfile: ["Active profile", "활성 프로필", "الملف النشط"],
  pendingProfile: ["Pending change", "대기 중인 변경", "تغيير معلّق"],
  noPending: ["No pending profile change.", "대기 중인 프로필 변경이 없습니다.", "لا يوجد تغيير معلّق على الملف."],
  decided: ["Decided", "결정 시각", "وقت القرار"],
  notDecided: ["Not decided yet", "아직 결정되지 않음", "لم يُتّخذ قرار بعد"],
  profileName: ["Profile name", "프로필 이름", "اسم الملف"],
  tabSource: ["Source reconciliation", "원천 대사", "مطابقة المصدر"],
  tabSales: ["Sales reconciliation", "판매 대사", "مطابقة المبيعات"],
  tabAllocation: ["Allocation reconciliation", "배분 대사", "مطابقة التوزيع"],
  tabErp: ["ERP reconciliation", "ERP 대사", "مطابقة ERP"],
  tabParallel: ["Parallel-run reconciliation", "병행 운영 대사", "مطابقة التشغيل المتوازي"],
  sales: [
    "Sales reconciliation is not connected to any service. It waits on the scope and price-evidence decisions (HB-09-D).",
    "판매 대사는 어떤 서비스에도 연결되어 있지 않습니다. 범위와 가격 근거 결정(HB-09-D)을 기다립니다.",
    "مطابقة المبيعات غير متصلة بأي خدمة، وهي بانتظار قرارات النطاق ودليل السعر (HB-09-D).",
  ],
  allocation: [
    "Allocation reconciliation is not connected to any service. It waits on cost and shared pools (W-12, W-14).",
    "배분 대사는 어떤 서비스에도 연결되어 있지 않습니다. 원가 풀과 공유 풀(W-12, W-14)을 기다립니다.",
    "مطابقة التوزيع غير متصلة بأي خدمة، وهي بانتظار مجمّعات التكلفة والمجمّعات المشتركة (W-12، W-14).",
  ],
  erp: ["ERP reconciliation is not connected to any service.", "ERP 대사는 어떤 서비스에도 연결되어 있지 않습니다.", "مطابقة ERP غير متصلة بأي خدمة."],
  parallel: [
    "Parallel-run reconciliation is not connected to any service. It belongs to the cutover decision (EI-07).",
    "병행 운영 대사는 어떤 서비스에도 연결되어 있지 않습니다. 전환 결정(EI-07)에 속합니다.",
    "مطابقة التشغيل المتوازي غير متصلة بأي خدمة، وهي تتبع قرار الانتقال (EI-07).",
  ],
} satisfies Record<string, W>;

export type Key = keyof typeof words;
export const rc = (l: Locale, key: Key, values?: Record<string, string | number>) => (values ? fill(t(l, words[key]), values) : t(l, words[key]));

const reasonWords: Record<string, W> = {
  not_closed: ["Not closed yet", "아직 종료되지 않음", "لم يُغلق بعد"],
  unexplained_residual: ["Residual not fully explained", "차액이 모두 설명되지 않음", "الفرق المتبقي غير مفسَّر بالكامل"],
  superseded: ["Superseded by a newer document revision", "새 문서 개정으로 대체됨", "استُبدل بنسخة أحدث من المستند"],
  input_superseded: ["Input replaced by a newer manifest", "새 매니페스트로 입력이 대체됨", "استُبدل الإدخال ببيان أحدث"],
  inputs_unavailable: ["Inputs cannot be read now", "지금 입력을 읽을 수 없음", "تعذّرت قراءة المدخلات الآن"],
  counted_conflict: ["Counted runs conflict", "집계 대상 실행이 충돌함", "تعارض في التشغيلات المحتسبة"],
  lines_unchecked: ["Some lines are not checked by the server", "서버가 대조하지 않은 항목이 있음", "بعض البنود لم يطابقها الخادم"],
  line_evidence_superseded: ["A checked line no longer matches its document record", "대조된 항목이 문서 레코드와 더 이상 일치하지 않음", "بند مطابَق لم يعد يطابق سجل المستند"],
  sum_outside_profile: ["A sum is outside the profile's precision", "합계가 프로필 정밀도를 벗어남", "مجموع خارج دقة الملف"],
  scope_undetermined: ["The active profile cannot scope this run", "현재 프로필로 범위를 정할 수 없음", "لا يمكن للملف النشط تحديد نطاق هذا التشغيل"],
  voided: ["Voided", "무효 처리됨", "مُلغى"],
  quantity_incomplete: ["Quantity not complete", "수량이 완전하지 않음", "الكمية غير مكتملة"],
  cost_pool_unavailable: ["No approved cost pool version", "승인된 원가 풀 버전 없음", "لا توجد نسخة معتمدة من مجمّع التكلفة"],
  internal_zero: ["Internal side is exactly 0", "내부 측 금액이 정확히 0", "الجانب الداخلي يساوي 0 تمامًا"],
  lines_current: ["Every checked line matches its current document record", "대조된 모든 항목이 현재 문서 레코드와 일치", "جميع البنود المطابَقة تطابق سجل المستند الحالي"],
  not_applicable: ["Not applicable until the run is closed", "실행이 종료되기 전에는 해당 없음", "لا ينطبق حتى يُغلق التشغيل"],
  sealed_bundle: ["Cited by a sealed evidence bundle", "봉인된 근거 묶음이 인용함", "مُستشهَد به في حزمة أدلة مختومة"],
  cited_by_sealed_bundle: ["Its document or billing record is cited by a sealed bundle", "문서 또는 청구 기록이 봉인된 묶음에 인용됨", "سجل المستند أو الفوترة مُستشهَد به في حزمة مختومة"],
  billing_linked: ["Linked to billing", "청구에 연결됨", "مرتبط بالفوترة"],
  pool_balanced: ["Balanced against a shared pool", "공유 풀과 대사됨", "مُطابَق مع مجمّع مشترك"],
  run_open: ["Run still open", "실행이 아직 열려 있음", "التشغيل لا يزال مفتوحًا"],
  evicted: ["Removed by retention", "보존 기한으로 제거됨", "أُزيل بموجب الاحتفاظ"],
  run_not_counted: ["No counted internal run covers this scope yet", "이 범위를 다루는 집계 대상 내부 실행이 아직 없음", "لا يوجد بعد تشغيل داخلي محتسب يغطي هذا النطاق"],
  internal_currency_absent: ["The internal side has no amounts in this currency", "내부 측에 이 통화의 금액이 없음", "لا توجد مبالغ بهذه العملة في الجانب الداخلي"],
  sync_rows_exceeded: ["The internal side is over the synchronous row limit", "내부 측이 동기 행 한도를 넘음", "الجانب الداخلي يتجاوز حدّ الصفوف المتزامن"],
};

const correctionSuperseded: W = ["Blocks a correction only to a revision below r{n}", "r{n}보다 낮은 개정으로 정정할 때만 차단", "يمنع التصحيح فقط إلى نسخة أدنى من r{n}"];
const refusalUnavailable: W = ["Could not check the sealed bundles now (temporary)", "봉인 묶음을 지금 확인할 수 없음(일시적)", "تعذّر التحقق من الحزم المختومة الآن (مؤقت)"];
const unknownReason: W = ["Reason not recognised", "알 수 없는 사유", "سبب غير معروف"];

export function reasonText(l: Locale, code: string): string {
  return table(reasonWords)(l, code) ?? t(l, unknownReason);
}

export function refusalText(l: Locale, kind: "void" | "correction", code: string, revision: number): string {
  if (code === "inputs_unavailable") return t(l, refusalUnavailable);
  if (kind === "correction" && code === "superseded") return fill(t(l, correctionSuperseded), { n: revision });
  return reasonText(l, code);
}

const stateWords: Record<string, W> = {
  open: ["Open", "열림", "مفتوح"],
  closed: ["Closed", "종료됨", "مغلق"],
  voided: ["Voided", "무효 처리됨", "مُلغى"],
};
const verdictWords: Record<string, W> = {
  explained: ["Explained", "설명됨", "مفسَّر"],
  unexplained: ["Unexplained", "설명되지 않음", "غير مفسَّر"],
};
const categoryWords: Record<string, W> = {
  tax: ["Tax", "세금", "الضريبة"],
  support: ["Support", "지원", "الدعم"],
  credit: ["Credit", "크레딧", "الرصيد الدائن"],
  commitment_purchase: ["Commitment purchase", "약정 구매", "شراء الالتزام"],
  marketplace: ["Marketplace", "마켓플레이스", "السوق"],
  rounding: ["Rounding", "반올림", "التقريب"],
};
const basisWords: Record<string, W> = {
  provider_document: ["Provider document", "공급자 문서", "مستند المزوّد"],
  independent_price: ["Independent price", "독립 가격", "سعر مستقل"],
  internal_cost: ["Internal cost", "내부 원가", "التكلفة الداخلية"],
};
const notRecorded: W = ["Not recorded", "기록 없음", "غير مسجّل"];

export const stateText = (l: Locale, v: string) => table(stateWords)(l, v) ?? fill(t(l, words.unrecognised), { v });
export const verdictText = (l: Locale, v: string) => (v ? table(verdictWords)(l, v) ?? fill(t(l, words.unrecognised), { v }) : t(l, notRecorded));
export const categoryText = (l: Locale, v: string) => table(categoryWords)(l, v) ?? v;
export const basisText = (l: Locale, v: string) => table(basisWords)(l, v) ?? v;
export const voidReasonText = (l: Locale, v: string) =>
  ({ superseded: reasonText(l, "superseded"), wrong_figures: t(l, ["Wrong figures", "잘못된 수치", "أرقام خاطئة"]), operator: t(l, ["Voided by an operator", "운영자가 무효 처리", "ألغاه مشغّل"]), wrong_revision: t(l, ["Wrong document revision", "잘못된 문서 개정", "نسخة مستند خاطئة"]) } as Record<string, string>)[v] ?? v;

const tabKeys: Record<string, Key> = { source: "tabSource", sales: "tabSales", allocation: "tabAllocation", erp: "tabErp", parallel: "tabParallel" };
export const tabLabel = (l: Locale, key: string): string | null => (tabKeys[key] ? rc(l, tabKeys[key]) : null);
