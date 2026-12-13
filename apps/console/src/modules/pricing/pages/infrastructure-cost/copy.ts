import { createElement, Fragment, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";

type Tr = [string, string, string];
export const pick = (l: Locale, v: Tr) => (l === "ko" ? v[1] : l === "ar" ? v[2] : v[0]);
const known = (table: Record<string, Tr>, fallback: Tr) => (l: Locale, key: string) => pick(l, table[key] ?? fallback);
export const fill = (s: string, values: Record<string, string | number>) => s.replace(/\{(\w+)\}/g, (_, k: string) => String(values[k] ?? ""));
const w = (en: string, ko: string, ar: string) => (l: Locale) => pick(l, [en, ko, ar]);
const nodes = (s: string, values: Record<string, ReactNode>) => createElement(Fragment, null, ...s.split(/(\{\w+\})/).map((part) => {
  const key = /^\{(\w+)\}$/.exec(part)?.[1];
  return key ? values[key] ?? "" : part;
}));

export const versionStateLabel = known({
  draft: ["Draft", "초안", "مسودة"],
  approval_recorded: ["Approval recorded", "승인 기록됨", "سُجّل الاعتماد"],
  withdrawn: ["Withdrawn", "철회됨", "مسحوب"],
}, ["Unknown state", "알 수 없는 상태", "حالة غير معروفة"]);

export const calculationLabel = known({
  ready: ["Calculated", "계산됨", "مُحتسب"],
  not_ready: ["Not calculated", "계산 안 됨", "غير مُحتسب"],
  withdrawn: ["Withdrawn, not used", "철회됨, 사용 안 함", "مسحوب، غير مستخدم"],
}, ["Unknown", "알 수 없음", "غير معروف"]);

export const kindLabel = known({
  depreciation: ["Depreciation", "감가상각", "الإهلاك"],
  lease: ["Lease", "리스", "الإيجار"],
  power: ["Power", "전력", "الكهرباء"],
  facility: ["Facility", "시설", "المرافق"],
  licence: ["Licence", "라이선스", "الترخيص"],
  operations: ["Operations", "운영", "التشغيل"],
}, ["Other cost type", "기타 원가 유형", "نوع تكلفة آخر"]);

export const assetKindLabel = known({
  server: ["Server", "서버", "خادم"],
  gpu: ["GPU", "GPU", "GPU"],
  storage: ["Storage", "스토리지", "تخزين"],
  network: ["Network", "네트워크", "شبكة"],
  facility: ["Facility room", "시설 공간", "غرفة المرافق"],
  other: ["Other asset", "기타 자산", "أصل آخر"],
}, ["Other asset", "기타 자산", "أصل آخر"]);

export const bearerLabel = known({
  organization: ["Organizations", "조직", "المؤسسات"],
  msp: ["Service provider", "서비스 제공자", "مزوّد الخدمة"],
  unattributed: ["Unattributed", "미귀속", "غير مُسند"],
}, ["Other bearer", "기타 부담 주체", "جهة تحمّل أخرى"]);

export const gradeLabel = known({
  measured: ["Measured", "계측값", "مقيس"],
  estimated: ["Estimated", "추정값", "تقديري"],
  not_known: ["Not known", "알 수 없음", "غير معروف"],
}, ["Other grade", "기타 등급", "درجة أخرى"]);

export const measureLabel = known({
  reserved_capacity: ["Reserved capacity", "예약 용량", "السعة المحجوزة"],
  fixed_agreement: ["Fixed agreement", "고정 약정", "اتفاق ثابت"],
  measured_energy: ["Measured energy", "계측 에너지", "الطاقة المقيسة"],
}, ["Other measure", "기타 기준", "مقياس آخر"]);

export const coverKindLabel = known({
  vcenter_source: ["vCenter source", "vCenter 소스", "مصدر vCenter"],
  host: ["Host", "호스트", "مضيف"],
  hawkeye_source: ["HawkEye source", "HawkEye 소스", "مصدر HawkEye"],
}, ["Other cover", "기타 대상", "نطاق آخر"]);

export const withdrawReasonLabel = known({
  entered_in_error: ["Entered in error", "잘못 입력함", "أُدخل خطأً"],
  operator: ["Withdrawn by an administrator", "관리자가 철회함", "سحبه مسؤول"],
}, ["Other reason", "기타 사유", "سبب آخر"]);

export const standingReasonLabel = known({
  no_approval_recorded: ["No approval recorded", "승인 기록 없음", "لم يُسجَّل اعتماد"],
  superseded: ["Replaced by a later version", "이후 버전으로 대체됨", "استُبدل بإصدار لاحق"],
  withdrawn: ["Withdrawn", "철회됨", "مسحوب"],
}, ["Not current", "현재 버전 아님", "ليس الحالي"]);

export const reasonText = known({
  no_cost_components: ["No cost item is counted in this version yet.", "이 버전에 집계되는 원가 항목이 아직 없습니다.", "لا يوجد بند تكلفة محتسب في هذا الإصدار بعد."],
  amount_not_known: ["{n} cost items have no known amount.", "금액을 알 수 없는 원가 항목이 {n}개 있습니다.", "{n} من بنود التكلفة بلا مبلغ معروف."],
  asset_without_component: ["{n} assets have no depreciation or lease item.", "감가상각이나 리스 항목이 없는 자산이 {n}개 있습니다.", "{n} من الأصول بلا بند إهلاك أو إيجار."],
  basis_not_set: ["No allocation basis is set.", "배분 기준이 설정되지 않았습니다.", "لم يُضبط أساس التوزيع."],
  weight_not_known: ["{n} basis targets have no weight or quantity.", "가중치나 수량이 없는 배분 대상이 {n}개 있습니다.", "{n} من أهداف الأساس بلا وزن أو كمية."],
  total_not_multiple_of_quantum: ["The exact total of the counted items, {total}, is not a multiple of the pool's rounding unit {quantum}.", "집계 항목의 정확한 합계 {total}이(가) 풀의 반올림 단위 {quantum}의 배수가 아닙니다.", "الإجمالي الدقيق للبنود المحتسبة، {total}، ليس من مضاعفات وحدة التقريب {quantum}."],
  overlaps_current_version: ["The period overlaps {n} current versions of this pool ({list}).", "기간이 이 풀의 현재 버전 {n}개({list})와 겹칩니다.", "تتداخل الفترة مع {n} من الإصدارات الحالية لهذا التجمّع ({list})."],
  named_version_superseded: ["The version this one replaces was already replaced by another version.", "이 버전이 대체하려는 버전은 이미 다른 버전으로 대체되었습니다.", "الإصدار الذي يستبدله هذا الإصدار استُبدل بالفعل بإصدار آخر."],
  power_scope_missing: ["Power cost is included, but the pool covers no host or source.", "전력 원가가 포함되어 있지만 풀이 대상으로 하는 호스트나 소스가 없습니다.", "تكلفة الكهرباء مشمولة، لكن التجمّع لا يغطي أي مضيف أو مصدر."],
  asset_not_cited: ["A depreciation or lease item does not cite an approved schedule entry.", "승인된 상각 일정 항목을 인용하지 않은 감가상각·리스 항목이 있습니다.", "يوجد بند إهلاك أو إيجار لا يستند إلى قيد جدول معتمد."],
  approval_not_recorded: ["Everything needed is in place. The approval is not recorded yet.", "필요한 내용이 모두 갖춰졌습니다. 승인은 아직 기록되지 않았습니다.", "كل ما يلزم موجود. لم يُسجَّل الاعتماد بعد."],
  withdrawn: ["This version was withdrawn. It is not used for any cost.", "이 버전은 철회되었습니다. 어떤 원가에도 사용되지 않습니다.", "سُحب هذا الإصدار. لا يُستخدم لأي تكلفة."],
}, ["Another blocker was reported.", "다른 차단 사유가 보고되었습니다.", "أُبلغ عن سبب منع آخر."]);

export const reasonNext = known({
  no_cost_components: ["Add depreciation, lease, power, facility, licence or operations items.", "감가상각, 리스, 전력, 시설, 라이선스 또는 운영 항목을 추가하세요.", "أضف بنود إهلاك أو إيجار أو كهرباء أو مرافق أو ترخيص أو تشغيل."],
  amount_not_known: ["Record each amount, or approve the asset's schedule entry for depreciation and lease.", "각 금액을 기록하거나, 감가상각·리스라면 자산의 상각 일정 항목을 승인하세요.", "سجّل كل مبلغ، أو اعتمد قيد جدول الأصل للإهلاك والإيجار."],
  asset_without_component: ["Add a depreciation or lease item for each asset, or remove the asset from this version.", "자산마다 감가상각이나 리스 항목을 추가하거나 이 버전에서 자산을 빼세요.", "أضف بند إهلاك أو إيجار لكل أصل، أو أزل الأصل من هذا الإصدار."],
  basis_not_set: ["Set a basis: reserved capacity, fixed agreement or measured energy.", "예약 용량, 고정 약정 또는 계측 에너지 중 하나로 기준을 설정하세요.", "اضبط أساسًا: السعة المحجوزة أو اتفاق ثابت أو الطاقة المقيسة."],
  weight_not_known: ["Give every target a weight or quantity.", "모든 대상에 가중치나 수량을 지정하세요.", "حدّد وزنًا أو كمية لكل هدف."],
  total_not_multiple_of_quantum: ["Correct the amounts so the total is a multiple of {quantum}.", "합계가 {quantum}의 배수가 되도록 금액을 고치세요.", "صحّح المبالغ ليكون الإجمالي من مضاعفات {quantum}."],
  overlaps_current_version: ["Name the version this one replaces, or change the period.", "이 버전이 대체할 버전을 지정하거나 기간을 바꾸세요.", "حدّد الإصدار الذي يستبدله هذا الإصدار، أو غيّر الفترة."],
  named_version_superseded: ["Open a new version that replaces the current one.", "현재 버전을 대체하는 새 버전을 여세요.", "افتح إصدارًا جديدًا يستبدل الإصدار الحالي."],
  power_scope_missing: ["Open a new version with a cover, such as a vCenter or HawkEye source, for the power cost.", "전력 원가에 맞는 대상 범위(vCenter 또는 HawkEye 소스 등)를 넣어 새 버전을 여세요.", "افتح إصدارًا جديدًا بنطاق لتكلفة الكهرباء، مثل مصدر vCenter أو HawkEye."],
  asset_not_cited: ["Cite the asset's approved schedule entry in the item.", "항목에 자산의 승인된 상각 일정 항목을 인용하세요.", "أشِر في البند إلى قيد الجدول المعتمد للأصل."],
  approval_not_recorded: ["An administrator who did not open or change this version records the approval under Actions.", "이 버전을 생성하거나 변경하지 않은 관리자가 작업 영역에서 승인을 기록합니다.", "يسجّل الاعتماد ضمن الإجراءات مسؤولٌ لم يفتح هذا الإصدار ولم يغيّره."],
  withdrawn: ["Open a new version if this cost is still needed.", "이 원가가 여전히 필요하면 새 버전을 여세요.", "افتح إصدارًا جديدًا إن كانت هذه التكلفة لا تزال مطلوبة."],
}, ["Check the version's cost items and basis.", "버전의 원가 항목과 기준을 확인하세요.", "تحقّق من بنود التكلفة والأساس في الإصدار."]);

const via: Record<string, string> = {
  no_cost_components: "cost_pool.component_put", amount_not_known: "cost_pool.component_put", asset_without_component: "cost_pool.component_put",
  basis_not_set: "cost_pool.basis_set, cost_pool.measured_basis_set", weight_not_known: "cost_pool.basis_set", total_not_multiple_of_quantum: "cost_pool.component_put",
  overlaps_current_version: "cost_pool.open", named_version_superseded: "cost_pool.open", power_scope_missing: "cost_pool.open", asset_not_cited: "cost_pool.component_put",
  withdrawn: "cost_pool.open",
};

export const reasonVia = (l: Locale, reason: string) => {
  const command = via[reason];
  if (!command) return "";
  return " " + fill(pick(l, ["Do this through the cost pool API ({command}) until this screen supports it.", "이 화면에서 지원하기 전까지는 원가 풀 API({command})로 처리하세요.", "نفّذ ذلك عبر واجهة تجمّعات التكلفة ({command}) إلى أن تدعمه هذه الشاشة."]), { command: "\u2068" + command + "\u2069" });
};

export const gateText = known({
  you_opened: ["You opened this version, so another administrator must record its approval.", "내가 생성한 버전이므로 다른 관리자가 승인을 기록해야 합니다.", "أنت من فتح هذا الإصدار، لذا يجب أن يسجّل اعتماده مسؤول آخر."],
  you_wrote: ["You changed this version, so another administrator must record its approval.", "내가 변경한 버전이므로 다른 관리자가 승인을 기록해야 합니다.", "أنت من غيّر هذا الإصدار، لذا يجب أن يسجّل اعتماده مسؤول آخر."],
  you_registered: ["You registered this revision, so another administrator must approve it.", "이 개정을 등록한 사람이므로 다른 관리자가 승인해야 합니다.", "أنت من سجّل هذه المراجعة، لذا يجب أن يعتمدها مسؤول آخر."],
  not_ready: ["Approval can be recorded once nothing blocks the calculation. See Before calculation, below.", "계산을 막는 사유가 없어지면 승인을 기록할 수 있습니다. 아래 계산 전 확인 사항을 보세요.", "يمكن تسجيل الاعتماد عندما لا يمنع شيء الاحتساب. راجع قسم قبل الاحتساب أدناه."],
  share_in_use: ["Shares of this version are in use by a charge or allocation, so it cannot be withdrawn.", "이 버전의 배분액을 청구나 배분이 사용 중이어서 철회할 수 없습니다.", "حصص هذا الإصدار مستخدمة في رسوم أو توزيع، لذا لا يمكن سحبه."],
  viewer_unknown: ["Your sign-in could not be confirmed. Sign in again to act.", "로그인을 확인할 수 없습니다. 다시 로그인한 뒤 진행하세요.", "تعذّر تأكيد تسجيل دخولك. سجّل الدخول مجددًا للمتابعة."],
}, ["This action is not available.", "이 작업을 할 수 없습니다.", "هذا الإجراء غير متاح."]);

export const refusalText = known({
  self_approval_denied: ["The server refused: the person who opened or changed this item cannot approve it.", "서버가 거부했습니다. 이 항목을 열거나 변경한 사람은 승인할 수 없습니다.", "رفض الخادم: لا يمكن لمن فتح هذا العنصر أو غيّره أن يعتمده."],
  document_retention_short: ["The approval document must be kept at least the final-retention days after the period end.", "승인 문서는 기간 종료일부터 최종 보존 일수 이상 보관해야 합니다.", "يجب الاحتفاظ بمستند الاعتماد مدةً لا تقل عن أيام الاحتفاظ النهائي بعد نهاية الفترة."],
  share_in_use: ["Shares of this version are in use, so it cannot be withdrawn.", "이 버전의 배분액이 사용 중이어서 철회할 수 없습니다.", "حصص هذا الإصدار مستخدمة، لذا لا يمكن سحبه."],
  revision_conflict: ["This pool changed since you opened it. Reload to see the current state, then try again.", "이 풀을 연 뒤 내용이 바뀌었습니다. 다시 불러와 현재 상태를 확인한 뒤 다시 시도하세요.", "تغيّر هذا التجمّع منذ فتحته. أعد التحميل لترى حالته الحالية، ثم حاول مجددًا."],
  rejected: ["The version is not ready for approval.", "이 버전은 승인할 준비가 되지 않았습니다.", "هذا الإصدار غير جاهز للاعتماد."],
  not_found: ["The pool or version no longer exists.", "풀이나 버전이 더 이상 없습니다.", "لم يعد التجمّع أو الإصدار موجودًا."],
  invalid_stage: ["A different approval or reason is already recorded.", "다른 승인이나 사유가 이미 기록되어 있습니다.", "سُجّل بالفعل اعتماد أو سبب مختلف."],
  permission_denied: ["You do not have the installation administrator right.", "설치 관리자 권한이 없습니다.", "ليس لديك صلاحية مسؤول التثبيت."],
}, ["The server refused this action.", "서버가 이 작업을 거부했습니다.", "رفض الخادم هذا الإجراء."]);

export const tabText = known({
  summary: ["Composition summary", "구성 요약", "ملخص المكوّنات"],
  costs: ["Cost items", "원가 항목", "بنود التكلفة"],
  products: ["Included items by product", "상품별 포함 항목", "البنود المشمولة لكل منتج"],
  approvals: ["Approval history", "승인 이력", "سجل الاعتماد"],
}, ["Composition summary", "구성 요약", "ملخص المكوّنات"]);

export const c = {
  rights: w(
    "You can review cost pools, record the approval of a ready version and withdraw a version. Opening and editing pools is not available on this screen yet.",
    "원가 풀을 검토하고, 준비된 버전의 승인을 기록하고, 버전을 철회할 수 있습니다. 풀 열기와 편집은 아직 이 화면에서 할 수 없습니다.",
    "يمكنك مراجعة تجمّعات التكلفة وتسجيل اعتماد إصدار جاهز وسحب إصدار. فتح التجمّعات وتحريرها غير متاح في هذه الشاشة بعد.",
  ),
  rightsSource: w("Every action needs the installation administrator right.", "모든 작업에는 설치 관리자 권한이 필요합니다.", "يحتاج كل إجراء إلى صلاحية مسؤول التثبيت."),
  listTitle: w("Cost pools", "원가 풀", "تجمّعات التكلفة"),
  listNote: w(
    "Each pool holds one period's infrastructure cost in one currency. Idle and unattributed cost are part of the total and are shown on their own; neither is billed to an organization.",
    "각 풀은 한 기간의 인프라 원가를 한 통화로 담습니다. 유휴 원가와 미귀속 원가는 합계에 포함되며 따로 표시됩니다. 둘 다 조직에 청구되지 않습니다.",
    "يضم كل تجمّع تكلفة البنية التحتية لفترة واحدة بعملة واحدة. تكلفة الخمول والتكلفة غير المُسندة جزء من الإجمالي وتُعرضان منفصلتين؛ ولا تُفوتر أيٌّ منهما لمؤسسة.",
  ),
  colPool: w("Pool", "풀", "التجمّع"),
  colVersion: w("Version", "버전", "الإصدار"),
  colPeriod: w("Period", "기간", "الفترة"),
  colState: w("State", "상태", "الحالة"),
  colCalc: w("Calculation", "계산", "الاحتساب"),
  colAmounts: w("Cost of the latest version", "최신 버전 원가", "تكلفة أحدث إصدار"),
  colCurrent: w("Current approved version", "현재 승인 버전", "الإصدار المعتمد الحالي"),
  versionOf: (l: Locale, v: number, n: number) => fill(pick(l, ["v{v} of {n}", "v{v} / 전체 {n}", "الإصدار {v} من {n}"]), { v, n }),
  notCalculated: w("Not calculated", "계산 안 됨", "غير مُحتسب"),
  notCalculatedWhy: w("Open the pool to see what blocks it.", "풀을 열어 차단 사유를 확인하세요.", "افتح التجمّع لترى ما يمنعه."),
  withdrawnNone: w("Withdrawn; no amounts are used.", "철회됨. 금액을 사용하지 않습니다.", "مسحوب؛ لا تُستخدم أي مبالغ."),
  sameAsLatest: w("The latest version", "최신 버전", "الإصدار الأحدث"),
  noApproved: w("No approved version", "승인된 버전 없음", "لا يوجد إصدار معتمد"),
  currentLine: (l: Locale, v: number) => fill(pick(l, ["v{v} is current", "v{v}이(가) 현재 버전", "الإصدار {v} هو الحالي"]), { v }),
  totalShort: w("Total", "합계", "الإجمالي"),
  idleShort: w("Idle", "유휴", "الخمول"),
  amountsNote: w("Idle is borne by the service provider; idle and unattributed are not billed.", "유휴는 서비스 제공자가 부담하며, 유휴와 미귀속은 청구하지 않습니다.", "يتحمّل مزوّد الخدمة الخمول؛ ولا يُفوتر الخمول ولا غير المُسند."),
  unattributedShort: w("Unattributed", "미귀속", "غير مُسند"),
  superseded: w("Replaced by a later version", "이후 버전으로 대체됨", "استُبدل بإصدار لاحق"),
  shownMore: (l: Locale, n: number) => fill(pick(l, ["{n} shown; more may exist", "{n}개 표시, 더 있을 수 있음", "عُرض {n}؛ قد يوجد المزيد"]), { n }),
  shownEnd: (l: Locale, n: number) => fill(pick(l, ["{n} shown; end of list", "{n}개 표시, 목록 끝", "عُرض {n}؛ نهاية القائمة"]), { n }),
  more: w("Show more pools", "풀 더 보기", "عرض المزيد من التجمّعات"),
  moreFailed: w("More pools could not be loaded. Try again.", "풀을 더 불러오지 못했습니다. 다시 시도하세요.", "تعذّر تحميل المزيد من التجمّعات. حاول مجددًا."),
  emptyTitle: w("No cost pools yet", "아직 원가 풀이 없습니다", "لا توجد تجمّعات تكلفة بعد"),
  emptyText: w(
    "No pool has been opened in this workspace. This is not a zero cost. Pools are opened through the cost pool API (cost_pool.open) until this screen can open them.",
    "이 작업 공간에 열린 풀이 없습니다. 원가가 0이라는 뜻이 아닙니다. 이 화면에서 풀을 열 수 있을 때까지는 원가 풀 API(cost_pool.open)로 엽니다.",
    "لم يُفتح أي تجمّع في مساحة العمل هذه. هذا لا يعني تكلفة صفرية. تُفتح التجمّعات عبر واجهة تجمّعات التكلفة (cost_pool.open) إلى أن تتيح هذه الشاشة ذلك.",
  ),
  chooseFor: (l: Locale, tab: string) => fill(pick(l, ["Choose a pool to see its {tab}.", "풀을 선택하면 {tab}을(를) 볼 수 있습니다.", "اختر تجمّعًا لعرض {tab}."]), { tab }),
  loading: w("Loading cost pools…", "원가 풀을 불러오는 중…", "جارٍ تحميل تجمّعات التكلفة…"),
  loadingPool: w("Loading the pool…", "풀을 불러오는 중…", "جارٍ تحميل التجمّع…"),
  failedTitle: w("Cost pools could not be loaded", "원가 풀을 불러오지 못했습니다", "تعذّر تحميل تجمّعات التكلفة"),
  failedText: w("Nothing is shown as zero. Try again; if it keeps failing, give the reference below to your administrator.", "어떤 값도 0으로 표시하지 않았습니다. 다시 시도하고, 계속 실패하면 아래 참조를 관리자에게 전달하세요.", "لم يُعرض أي شيء كصفر. حاول مجددًا؛ وإن استمر الفشل فأعطِ المرجع أدناه لمسؤولك."),
  retry: w("Try again", "다시 시도", "حاول مجددًا"),
  missingTitle: w("This pool or version was not found", "이 풀이나 버전을 찾을 수 없습니다", "لم يُعثر على هذا التجمّع أو الإصدار"),
  missingText: w("It may be in another workspace, or the link is wrong.", "다른 작업 공간에 있거나 링크가 잘못되었을 수 있습니다.", "ربما يكون في مساحة عمل أخرى، أو أن الرابط غير صحيح."),
  unknownLink: w("The pool link is not valid, so the list is shown.", "풀 링크가 올바르지 않아 목록을 표시합니다.", "رابط التجمّع غير صالح، لذا تُعرض القائمة."),
  back: w("All cost pools", "전체 원가 풀", "كل تجمّعات التكلفة"),
  poolLabel: w("Cost pool", "원가 풀", "تجمّع التكلفة"),
  facts: {
    version: w("Version", "버전", "الإصدار"),
    period: w("Period", "기간", "الفترة"),
    currency: w("Currency", "통화", "العملة"),
    owner: w("Owner", "소유자", "المالك"),
    quantum: w("Rounding unit", "반올림 단위", "وحدة التقريب"),
    opener: w("Opened by", "생성자", "فتحه"),
    writers: w("Changed by", "변경한 사람", "غيّره"),
    opened: w("Opened", "생성 시각", "وقت الفتح"),
    changed: w("Last changed", "마지막 변경", "آخر تغيير"),
    supersedes: w("Replaces", "대체 대상", "يستبدل"),
    supersededBy: w("Replaced by", "대체한 버전", "استُبدل بـ"),
    withdrawnBy: w("Withdrawn by", "철회한 사람", "سحبه"),
    withdrawReason: w("Withdrawal reason", "철회 사유", "سبب السحب"),
    standing: w("Standing", "현재 버전 여부", "الوضع"),
  },
  endExclusive: (l: Locale, from: string, to: string) => fill(pick(l, ["{from} to {to} (end not included)", "{from}부터 {to} 전까지", "من {from} إلى {to} (النهاية غير مشمولة)"]), { from, to }),
  current: w("Current version", "현재 버전", "الإصدار الحالي"),
  none: w("None", "없음", "لا يوجد"),
  youMark: w("(you)", "(나)", "(أنت)"),
  statusTitle: w("Before calculation", "계산 전 확인 사항", "قبل الاحتساب"),
  statusCalculated: w("Calculation", "계산", "الاحتساب"),
  statusWithdrawn: w("Status", "상태", "الحالة"),
  statusReady: w("Calculated. The figures below are recorded with the approval and do not change.", "계산되었습니다. 아래 수치는 승인과 함께 기록되었으며 바뀌지 않습니다.", "مُحتسب. الأرقام أدناه مسجّلة مع الاعتماد ولا تتغيّر."),
  nextStep: w("Next step:", "다음 단계:", "الخطوة التالية:"),
  figuresTitle: w("Cost figures", "원가 수치", "أرقام التكلفة"),
  figuresPending: w(
    "Figures are calculated when the approval is recorded. Until then the total, idle and unattributed cost are not calculated; this is not zero. Check the cost items.",
    "수치는 승인이 기록될 때 계산됩니다. 그 전까지 합계, 유휴 원가, 미귀속 원가는 계산되지 않은 상태이며 0이 아닙니다. 원가 항목을 확인하세요.",
    "تُحتسب الأرقام عند تسجيل الاعتماد. حتى ذلك الحين لا يُحتسب الإجمالي ولا تكلفة الخمول ولا التكلفة غير المُسندة؛ وهذا ليس صفرًا. راجع بنود التكلفة.",
  ),
  figuresNoneWithdrawn: w("This version was withdrawn before its approval was recorded, so no figures were calculated. This is not zero.", "이 버전은 승인이 기록되기 전에 철회되어 수치가 계산되지 않았습니다. 0이 아닙니다.", "سُحب هذا الإصدار قبل تسجيل اعتماده، لذا لم تُحتسب أي أرقام. وهذا ليس صفرًا."),
  figuresWithdrawn: w("This version was withdrawn; its figures are kept below for the record and are not used.", "이 버전은 철회되었습니다. 수치는 기록용으로 아래에 남아 있으며 사용되지 않습니다.", "سُحب هذا الإصدار؛ أرقامه محفوظة أدناه للسجل ولا تُستخدم."),
  total: w("Total cost", "원가 합계", "إجمالي التكلفة"),
  idle: w("Idle (borne by the service provider)", "유휴 (서비스 제공자 부담)", "الخمول (يتحمّله مزوّد الخدمة)"),
  idleNote: w("The share of capacity no organization took. Part of the total; never spread to or billed to an organization.", "어느 조직도 사용하지 않은 용량의 배분액입니다. 합계에 포함되며 조직에 나누거나 청구하지 않습니다.", "حصة السعة التي لم تأخذها أي مؤسسة. جزء من الإجمالي؛ لا تُوزّع على مؤسسة ولا تُفوتر لها."),
  unattributed: w("Unattributed", "미귀속", "غير مُسند"),
  unattributedNote: w("Cost with no mapped organization. Part of the total; shown on its own and never billed.", "매핑된 조직이 없는 원가입니다. 합계에 포함되며 따로 표시하고 청구하지 않습니다.", "تكلفة بلا مؤسسة مربوطة. جزء من الإجمالي؛ تُعرض منفصلة ولا تُفوتر."),
  totalNote: w("Everything counted in this version, including idle and unattributed cost.", "유휴·미귀속 원가를 포함해 이 버전에서 집계한 전체입니다.", "كل ما احتُسب في هذا الإصدار، بما في ذلك تكلفة الخمول والتكلفة غير المُسندة."),
  byBearer: w("Who bears the cost", "원가 부담 주체", "مَن يتحمّل التكلفة"),
  byBearerNote: w("The service provider's amount includes the idle cost.", "서비스 제공자 금액에는 유휴 원가가 포함됩니다.", "يشمل مبلغ مزوّد الخدمة تكلفة الخمول."),
  byKind: w("Cost by type", "유형별 원가", "التكلفة حسب النوع"),
  byGrade: w("Power cost by grade", "등급별 전력 원가", "تكلفة الكهرباء حسب الدرجة"),
  poolLevel: w("Of the total, not tied to an asset", "합계 중 자산에 묶이지 않은 원가", "من الإجمالي، غير مرتبطة بأصل"),
  remainder: w("Split remainder", "분할 나머지", "باقي التقسيم"),
  remainderTo: (l: Locale, amount: ReactNode, target: ReactNode) => nodes(pick(l, ["{amount} assigned to {target}", "{amount}, {target}에 배정", "{amount} أُسند إلى {target}"]), { amount, target }),
  notBilled: w("Not billed", "청구 안 함", "لا يُفوتر"),
  offQuantum: (l: Locale, quantum: string) => fill(pick(l, ["Not a multiple of {quantum}", "{quantum}의 배수 아님", "ليس من مضاعفات {quantum}"]), { quantum }),
  colType: w("Type", "유형", "النوع"),
  colBearer: w("Bearer", "부담 주체", "جهة التحمّل"),
  colAmount: w("Amount", "금액", "المبلغ"),
  colGrade: w("Grade", "등급", "الدرجة"),
  sharesTitle: w("Shares", "배분액", "الحصص"),
  sharesNote: w("Each basis target's share of the total. Idle targets are borne by the service provider.", "배분 대상별 합계 배분액입니다. 유휴 대상은 서비스 제공자가 부담합니다.", "حصة كل هدف من الإجمالي. الأهداف الخاملة يتحمّلها مزوّد الخدمة."),
  colTarget: w("Target", "대상", "الهدف"),
  colWeight: w("Weight", "가중치", "الوزن"),
  colIdleFlag: w("Idle", "유휴", "خامل"),
  colDirect: w("Direct cost", "직접 원가", "التكلفة المباشرة"),
  yes: w("Yes", "예", "نعم"),
  no: w("No", "아니요", "لا"),
  noShares: w("No shares, because the figures are not calculated.", "수치가 계산되지 않아 배분액이 없습니다.", "لا حصص، لأن الأرقام غير مُحتسبة."),
  componentsTitle: w("Cost items", "원가 항목", "بنود التكلفة"),
  componentsNone: w("No cost item is recorded in this version.", "이 버전에 기록된 원가 항목이 없습니다.", "لا يوجد بند تكلفة مسجّل في هذا الإصدار."),
  colItem: w("Item", "항목", "البند"),
  colAsset: w("Asset", "자산", "الأصل"),
  colEvidence: w("Evidence", "근거", "الدليل"),
  colDetail: w("Detail", "세부", "التفاصيل"),
  fromSchedule: w("From the approved schedule", "승인된 상각 일정에서", "من الجدول المعتمد"),
  amountNotKnown: w("Not known", "알 수 없음", "غير معروف"),
  includedIn: (l: Locale, id: string) => fill(pick(l, ["Included in {id}; not counted again", "{id}에 포함, 다시 집계하지 않음", "مشمول في {id}؛ لا يُحتسب مرة أخرى"]), { id }),
  entry: (l: Locale, at: string) => fill(pick(l, ["Schedule entry from {at}", "{at}부터의 상각 일정 항목", "قيد الجدول من {at}"]), { at }),
  power: (l: Locale, grade: string) => fill(pick(l, ["Power: {grade}", "전력 {grade}", "الكهرباء: {grade}"]), { grade }),
  pue: (l: Locale, v: string) => fill(pick(l, ["PUE {v}", "PUE {v}", "PUE {v}"]), { v }),
  directTo: (l: Locale, id: string) => fill(pick(l, ["Charged directly to {id}", "{id}에 직접 부과", "تُحمَّل مباشرة على {id}"]), { id }),
  assetsTitle: w("Assets in this version", "이 버전의 자산", "الأصول في هذا الإصدار"),
  assetsNone: w("No asset is added to this version.", "이 버전에 추가된 자산이 없습니다.", "لم يُضف أي أصل إلى هذا الإصدار."),
  colKind: w("Kind", "종류", "النوع"),
  colMethod: w("Method", "방식", "الطريقة"),
  colAcquisition: w("Acquisition cost (schedule cap)", "취득 원가 (상각 상한)", "تكلفة الاقتناء (حد الجدول)"),
  colAssetSum: w("Amount in this version", "이 버전의 금액", "المبلغ في هذا الإصدار"),
  notCalculatedYet: w("Not calculated yet", "아직 계산 안 됨", "لم يُحتسب بعد"),
  registeredTitle: w("Registered assets and their approval", "등록 자산과 승인 상태", "الأصول المسجّلة واعتمادها"),
  registeredNote: w("An asset's schedule revision needs a second administrator's approval before a version can cite it. The author cannot approve it.", "자산의 상각 일정 개정은 버전에서 인용하기 전에 두 번째 관리자의 승인이 필요합니다. 작성자는 승인할 수 없습니다.", "تحتاج مراجعة جدول الأصل إلى اعتماد مسؤول ثانٍ قبل أن يستند إليها إصدار. لا يمكن للمؤلف اعتمادها."),
  registeredNone: w("No asset is registered to this pool.", "이 풀에 등록된 자산이 없습니다.", "لا يوجد أصل مسجّل لهذا التجمّع."),
  colExternal: w("External reference", "외부 참조", "المرجع الخارجي"),
  colApproved: w("Approved revision", "승인된 개정", "المراجعة المعتمدة"),
  cap: w("Schedule cap", "상각 일정 상한", "حد الجدول"),
  colPending: w("Waiting for approval", "승인 대기", "بانتظار الاعتماد"),
  revisionLine: (l: Locale, n: number, cap: string, who: string) => fill(pick(l, ["Revision {n}, cap {cap}, approved by {who}", "개정 {n}, 상한 {cap}, 승인자 {who}", "المراجعة {n}، الحد {cap}، اعتمدها {who}"]), { n, cap, who }),
  pendingLine: (l: Locale, n: number, who: string) => fill(pick(l, ["Revision {n}, registered by {who}", "개정 {n}, 등록자 {who}", "المراجعة {n}، سجّلها {who}"]), { n, who }),
  entries: (l: Locale, n: number) => fill(pick(l, ["{n} schedule entries", "상각 일정 항목 {n}개", "{n} من قيود الجدول"]), { n }),
  usedBy: (l: Locale, n: number) => fill(pick(l, ["Times cited: {n}", "{n}회 인용", "مرات الاستناد: {n}"]), { n }),
  coversTitle: w("Covers", "대상 범위", "النطاق"),
  coversNote: w("The hosts and sources whose power and capacity this pool covers. A host is never covered by two pools in overlapping periods.", "이 풀이 전력과 용량을 담당하는 호스트와 소스입니다. 기간이 겹치는 두 풀이 같은 호스트를 담당하지 않습니다.", "المضيفات والمصادر التي يغطي هذا التجمّع كهرباءها وسعتها. لا يغطي تجمّعان مضيفًا واحدًا في فترات متداخلة."),
  coversNone: w("No cover is set.", "설정된 대상 범위가 없습니다.", "لم يُضبط أي نطاق."),
  colSource: w("Source", "소스", "المصدر"),
  colHost: w("Host", "호스트", "المضيف"),
  colExcluding: w("Excluding", "제외", "باستثناء"),
  basisTitle: w("Allocation basis", "배분 기준", "أساس التوزيع"),
  basisNone: w("No basis is set.", "설정된 기준이 없습니다.", "لم يُضبط أي أساس."),
  measure: w("Measure", "측정 방식", "المقياس"),
  capacity: w("Capacity", "용량", "السعة"),
  withoutWeight: (l: Locale, n: number) => fill(pick(l, ["{n} targets have no weight", "가중치 없는 대상 {n}개", "{n} من الأهداف بلا وزن"]), { n }),
  weightMissing: w("Not known", "알 수 없음", "غير معروف"),
  provenance: w("Measured from", "계측 출처", "مقيس من"),
  provenanceLine: (l: Locale, record: string, n: number) => fill(pick(l, ["{record}, revision {n}", "{record}, 개정 {n}", "{record}، المراجعة {n}"]), { record, n }),
  inclusionsTitle: w("Items included in another item", "다른 항목에 포함된 항목", "بنود مشمولة في بند آخر"),
  inclusionsNote: w(
    "An included item is already part of another item's amount, so it is listed but not counted again. Cost pools do not record products; product inclusion is not shown here.",
    "포함된 항목은 이미 다른 항목의 금액에 들어 있으므로 표시만 하고 다시 집계하지 않습니다. 원가 풀은 상품을 기록하지 않으므로 상품별 포함 여부는 여기 표시되지 않습니다.",
    "البند المشمول جزء من مبلغ بند آخر، لذا يُدرج ولا يُحتسب مرة أخرى. لا تسجّل تجمّعات التكلفة المنتجات؛ ولا يُعرض الشمول حسب المنتج هنا.",
  ),
  inclusionsNone: w("No item in this version is included in another item.", "이 버전에는 다른 항목에 포함된 항목이 없습니다.", "لا يوجد في هذا الإصدار بند مشمول في بند آخر."),
  colInto: w("Included in", "포함 대상", "مشمول في"),
  missingInto: w("not in this version", "이 버전에 없음", "ليس في هذا الإصدار"),
  includedCounts: (l: Locale, known: number, unknown: number) => fill(pick(l, ["Included items with a known amount: {known}; without: {unknown}.", "금액을 아는 포함 항목 {known}개, 모르는 항목 {unknown}개.", "بنود مشمولة بمبلغ معروف: {known}؛ بلا مبلغ: {unknown}."]), { known, unknown }),
  approvalTitle: w("Approval", "승인", "الاعتماد"),
  approvalNone: w("No approval is recorded for this version.", "이 버전에 기록된 승인이 없습니다.", "لم يُسجَّل اعتماد لهذا الإصدار."),
  approver: w("Approved by", "승인자", "اعتمده"),
  reference: w("Approval reference", "승인 참조", "مرجع الاعتماد"),
  artifact: w("Approval document", "승인 문서", "مستند الاعتماد"),
  digest: w("Document fingerprint", "문서 지문", "بصمة المستند"),
  retainUntil: w("Document kept until", "문서 보관 기한", "يُحتفظ بالمستند حتى"),
  finalDays: w("Final retention (days after period end)", "최종 보존 (기간 종료 후 일수)", "الاحتفاظ النهائي (أيام بعد نهاية الفترة)"),
  attestation: w("Attestation", "확인 방식", "طريقة الإقرار"),
  attested: w("Attested by the administrator who recorded it", "기록한 관리자가 확인함", "أقرّه المسؤول الذي سجّله"),
  historyTitle: w("Version history", "버전 이력", "سجل الإصدارات"),
  viewing: w("Shown", "표시 중", "معروض"),
  open: w("Open", "열기", "فتح"),
  usesTitle: w("Where shares are used", "배분액 사용처", "أين تُستخدم الحصص"),
  usesNone: w("No share of this version is used yet.", "이 버전의 배분액은 아직 사용되지 않았습니다.", "لم تُستخدم أي حصة من هذا الإصدار بعد."),
  usesNote: w("Read-only. Charges and allocations take shares; taking and releasing them is not done on this screen.", "읽기 전용입니다. 청구와 배분이 배분액을 사용하며, 사용과 해제는 이 화면에서 하지 않습니다.", "للقراءة فقط. تأخذ الرسوم والتوزيعات الحصص؛ ولا يتم أخذها أو إطلاقها في هذه الشاشة."),
  colConsumer: w("Used by", "사용처", "المستخدِم"),
  colActor: w("By", "처리자", "بواسطة"),
  colTaken: w("Taken", "사용 시각", "وقت الأخذ"),
  actionsTitle: w("Actions", "작업", "الإجراءات"),
  fourEyes: (l: Locale, opener: string, writers: string) => fill(pick(l, [
    "Four-eyes rule, so that no one approves cost figures they entered themselves. The approval is recorded by an administrator other than the opener ({opener}) and anyone who changed the version ({writers}).",
    "직접 입력한 원가 수치를 스스로 승인하지 않도록 4-eyes 원칙을 적용합니다. 승인은 생성자({opener})와 이 버전을 변경한 사람({writers})이 아닌 관리자가 기록합니다.",
    "قاعدة الأعين الأربع، كي لا يعتمد أحد أرقام تكلفة أدخلها بنفسه. يسجّل الاعتماد مسؤولٌ غير من فتح الإصدار ({opener}) وغير من غيّره ({writers}).",
  ]), { opener, writers }),
  youCan: w("You neither opened nor changed this version, so you can record its approval.", "이 버전을 생성하거나 변경하지 않았으므로 승인을 기록할 수 있습니다.", "لم تفتح هذا الإصدار ولم تغيّره، لذا يمكنك تسجيل اعتماده."),
  youCanLater: w("You neither opened nor changed this version, so you can record its approval once nothing blocks the calculation.", "이 버전을 생성하거나 변경하지 않았으므로 계산을 막는 사유가 없어지면 승인을 기록할 수 있습니다.", "لم تفتح هذا الإصدار ولم تغيّره، لذا يمكنك تسجيل اعتماده عندما لا يمنع شيء الاحتساب."),
  reload: w("Reload the pool", "풀 다시 불러오기", "إعادة تحميل التجمّع"),
  approve: w("Record approval", "승인 기록", "تسجيل الاعتماد"),
  withdraw: w("Withdraw version", "버전 철회", "سحب الإصدار"),
  approveAsset: w("Approve revision", "개정 승인", "اعتماد المراجعة"),
  approvedState: w("Approval is recorded. Withdrawing the version stops its use; it cannot be approved again.", "승인이 기록되었습니다. 버전을 철회하면 사용이 중단되며 다시 승인할 수 없습니다.", "سُجّل الاعتماد. سحب الإصدار يوقف استخدامه؛ ولا يمكن اعتماده مجددًا."),
  withdrawnState: w("This version is withdrawn. No action is available.", "이 버전은 철회되었습니다. 할 수 있는 작업이 없습니다.", "هذا الإصدار مسحوب. لا يتوفر أي إجراء."),
  approveNote: w(
    "You record the approval as yourself. The server refuses it if you opened or changed this version, or if anything still blocks the calculation. The figures are calculated and fixed when it is recorded.",
    "본인 이름으로 승인을 기록합니다. 이 버전을 열었거나 변경했거나, 계산을 막는 사유가 남아 있으면 서버가 거부합니다. 기록하는 순간 수치가 계산되고 고정됩니다.",
    "تسجّل الاعتماد باسمك. يرفضه الخادم إن كنت فتحت هذا الإصدار أو غيّرته، أو إن بقي ما يمنع الاحتساب. تُحتسب الأرقام وتُثبَّت عند التسجيل.",
  ),
  withdrawNote: w("Withdrawing stops this version from being used. It is kept for the record and cannot be undone.", "철회하면 이 버전은 더 이상 사용되지 않습니다. 기록으로 남으며 되돌릴 수 없습니다.", "السحب يوقف استخدام هذا الإصدار. يُحتفظ به للسجل ولا يمكن التراجع عنه."),
  approveAssetNote: w("You approve this schedule revision as yourself. The server refuses it if you registered it.", "본인 이름으로 이 상각 일정 개정을 승인합니다. 직접 등록했다면 서버가 거부합니다.", "تعتمد مراجعة الجدول هذه باسمك. يرفضها الخادم إن كنت من سجّلها."),
  refused: w("The server refused this action", "서버가 이 작업을 거부했습니다", "رفض الخادم هذا الإجراء"),
  approvedDone: w("Approval recorded. The figures are now calculated.", "승인을 기록했습니다. 이제 수치가 계산되었습니다.", "سُجّل الاعتماد. الأرقام مُحتسبة الآن."),
  withdrawnDone: w("Version withdrawn.", "버전을 철회했습니다.", "سُحب الإصدار."),
  assetDone: w("Revision approved.", "개정을 승인했습니다.", "اعتُمدت المراجعة."),
  field: {
    reference: w("Approval reference", "승인 참조", "مرجع الاعتماد"),
    referenceHint: w("The identifier of the approval, for example the decision or ticket reference.", "결정이나 티켓 참조 등 승인의 식별자입니다.", "معرّف الاعتماد، مثل مرجع القرار أو التذكرة."),
    artifact: w("Approval document ID", "승인 문서 ID", "معرّف مستند الاعتماد"),
    artifactHint: w("The stored document that records the approval.", "승인을 기록한 보관 문서입니다.", "المستند المحفوظ الذي يسجّل الاعتماد."),
    digest: w("Document fingerprint", "문서 지문", "بصمة المستند"),
    digestHint: w("Lowercase hexadecimal, 8 to 128 characters.", "소문자 16진수 8~128자입니다.", "سداسي عشري بأحرف صغيرة، من 8 إلى 128 حرفًا."),
    digestInvalid: w("Enter 8 to 128 lowercase hexadecimal characters.", "소문자 16진수 8~128자를 입력하세요.", "أدخل من 8 إلى 128 حرفًا سداسيًا عشريًا صغيرًا."),
    finalDays: w("Final retention in days", "최종 보존 일수", "الاحتفاظ النهائي بالأيام"),
    finalDaysHint: w("Whole days after the period end, from 1 to 36600.", "기간 종료 후 일수로 1~36600 사이 정수입니다.", "أيام كاملة بعد نهاية الفترة، من 1 إلى 36600."),
    finalDaysInvalid: w("Enter a whole number from 1 to 36600.", "1~36600 사이 정수를 입력하세요.", "أدخل عددًا صحيحًا من 1 إلى 36600."),
    retainUntil: w("Keep the document until", "문서 보관 기한", "الاحتفاظ بالمستند حتى"),
    retainHint: (l: Locale, end: string) => fill(pick(l, ["At least the final retention days after the period end ({end}).", "기간 종료일({end})부터 최종 보존 일수 이상이어야 합니다.", "على الأقل أيام الاحتفاظ النهائي بعد نهاية الفترة ({end})."]), { end }),
    retainShort: w("This is earlier than the period end plus the final retention days.", "기간 종료일에 최종 보존 일수를 더한 날짜보다 이릅니다.", "هذا أبكر من نهاية الفترة مضافًا إليها أيام الاحتفاظ النهائي."),
    reason: w("Reason for withdrawal", "철회 사유", "سبب السحب"),
  },
};
