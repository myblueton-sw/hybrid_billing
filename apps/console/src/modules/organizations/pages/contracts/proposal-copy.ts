import type { Locale } from "../../../../shared/types";
import { text as t } from "../../../../shared/copy";

const iso = (s: string) => (s ? "⁨" + s + "⁩" : s);

type Words = Record<string, [string, string, string]>;

const pick = (l: Locale, table: Words, key: string, fallback: string) => {
  const w = table[key];
  return w ? t(l, w[0], w[1], w[2]) : fallback;
};

const kindWords: Words = {
  settle: ["Settlement", "정산 완료", "التسوية"],
  change: ["Terms change", "계약 조건 변경", "تغيير الشروط"],
  renew: ["Term extension", "계약 기간 연장", "تمديد المدة"],
  policy: ["Billing policy version", "청구 정책 버전", "إصدار سياسة الفوترة"],
  terms: ["New terms revision", "새 계약 조건 개정", "مراجعة شروط جديدة"],
  start: ["Contract start", "계약 시작", "بدء العقد"],
};

const decisionWords: Words = {
  "contract.settle_approve": ["Approve settlement", "정산 완료 승인", "اعتماد التسوية"],
  "contract.settle_withdraw": ["Withdraw the settlement proposal", "정산 제안 철회", "سحب اقتراح التسوية"],
  "contract.change_approve": ["Approve the terms change", "계약 조건 변경 승인", "اعتماد تغيير الشروط"],
  "contract.change_withdraw": ["Withdraw the terms change proposal", "계약 조건 변경 제안 철회", "سحب اقتراح تغيير الشروط"],
  "contract.policy_approve": ["Approve the policy version", "청구 정책 버전 승인", "اعتماد إصدار السياسة"],
  "contract.policy_withdraw": ["Withdraw the policy version proposal", "청구 정책 버전 제안 철회", "سحب اقتراح إصدار السياسة"],
  "contract.terms_approve": ["Approve the terms revision", "계약 조건 개정 승인", "اعتماد مراجعة الشروط"],
  "contract.terms_withdraw": ["Withdraw the terms revision proposal", "계약 조건 개정 제안 철회", "سحب اقتراح مراجعة الشروط"],
  "contract.start_approve": ["Approve the start", "계약 시작 승인", "اعتماد البدء"],
  "contract.start_withdraw": ["Withdraw the start proposal", "계약 시작 제안 철회", "سحب اقتراح البدء"],
  "contract.change_propose": ["Propose a terms change", "계약 조건 변경 제안", "اقتراح تغيير الشروط"],
  "contract.policy_propose": ["Propose a billing policy version", "청구 정책 버전 제안", "اقتراح إصدار سياسة فوترة"],
};

const approveImpact: Words = {
  settle: ["Approving settles the contract now, after the evidence, billing binding and grace period are checked again.", "승인하면 증빙·청구 연결·유예 기간을 다시 확인한 뒤 바로 정산 완료됩니다.", "يؤدي الاعتماد إلى تسوية العقد الآن، بعد إعادة التحقق من الأدلة وربط الفوترة وفترة السماح."],
  change: ["Approving adds the change to the lifecycle from its day. The billing binding and the contract's current write are checked again first.", "승인하면 적용일부터 수명주기에 변경이 들어갑니다. 먼저 청구 연결과 계약의 현재 기록을 다시 확인합니다.", "يضيف الاعتماد التغيير إلى دورة الحياة من يومه، بعد إعادة التحقق من ربط الفوترة وآخر كتابة للعقد."],
  policy: ["Approving adds the policy version from its day. Periods already billed keep their policy.", "승인하면 적용일부터 청구 정책 버전이 추가됩니다. 이미 청구한 기간은 기존 정책을 유지합니다.", "يضيف الاعتماد إصدار السياسة من يومه. تحتفظ الفترات المفوترة بسياستها."],
  terms: ["Approving records the terms revision. It applies to billing only through a terms change.", "승인하면 계약 조건 개정이 기록됩니다. 청구에는 계약 조건 변경을 거쳐서만 적용됩니다.", "يسجّل الاعتماد مراجعة الشروط. لا تُطبَّق على الفوترة إلا عبر تغيير الشروط."],
  start: ["Approving starts the contract from its start day.", "승인하면 시작일부터 계약이 시작됩니다.", "يبدأ الاعتماد العقد من يوم البدء."],
};

const approvedWords: Words = {
  settle: ["Settlement approved.", "정산 완료를 승인했습니다.", "تم اعتماد التسوية."],
  change: ["Terms change approved.", "계약 조건 변경을 승인했습니다.", "تم اعتماد تغيير الشروط."],
  policy: ["Policy version approved.", "청구 정책 버전을 승인했습니다.", "تم اعتماد إصدار السياسة."],
  terms: ["Terms revision approved.", "계약 조건 개정을 승인했습니다.", "تم اعتماد مراجعة الشروط."],
  start: ["Contract start approved.", "계약 시작을 승인했습니다.", "تم اعتماد بدء العقد."],
};

const rightWords: Words = {
  operate_contract_lifecycle: ["Operate the contract lifecycle", "계약 수명주기 운영", "تشغيل دورة حياة العقد"],
  record_contract_evidence: ["Record contract evidence", "계약 증빙 기록", "تسجيل أدلة العقد"],
  approve_contract_changes: ["Approve contract changes", "계약 변경 승인", "اعتماد تغييرات العقد"],
};

const policyShort: Words = {
  bill_suspended: ["Billed", "청구", "تُفوتر"],
  skip_suspended: ["Not billed", "청구 안 함", "لا تُفوتر"],
  credit_on_approval: ["Credited after approval", "승인 후 크레딧", "قيد بعد الاعتماد"],
  no_refund: ["No refund", "환불 없음", "لا استرداد"],
};

const policyWords: Words = {
  monthly: ["Monthly", "월별", "شهري"],
  quarterly: ["Quarterly", "분기별", "ربع سنوي"],
  bill_suspended: ["Suspended days are billed", "일시 중지 기간도 청구", "تُفوتر أيام التعليق"],
  skip_suspended: ["Suspended days are not billed", "일시 중지 기간은 청구하지 않음", "لا تُفوتر أيام التعليق"],
  credit_on_approval: ["Unused remainder is credited after approval", "남은 금액은 승인 후 크레딧", "يُقيَّد الباقي غير المستخدم بعد الاعتماد"],
  no_refund: ["No refund of the unused remainder", "남은 금액 환불 없음", "لا استرداد للباقي غير المستخدم"],
  actual_days: ["Actual days", "실제 일수", "الأيام الفعلية"],
};

const bindingRules: Words = {
  profile: ["The billing profile is not active or not on a supported issuance path.", "청구 프로필이 활성 상태가 아니거나 지원하는 발행 경로가 아닙니다.", "ملف الفوترة غير نشط أو ليس على مسار إصدار مدعوم."],
  revision: ["A terms revision named by the lifecycle is no longer held.", "수명주기가 가리키는 계약 조건 개정이 더 이상 없습니다.", "لم تعد إحدى مراجعات الشروط المذكورة في دورة الحياة محفوظة."],
  invoice_parties: ["The invoice buyer or issuer no longer matches the customer or seller of the terms.", "청구서의 구매 주체나 발행 주체가 계약 조건의 고객이나 판매사와 맞지 않습니다.", "لم يعد المشتري أو المُصدِر في الفاتورة مطابقًا لعميل الشروط أو بائعها."],
  chargeback_parties: ["The internal statement issuer or buyer no longer matches the customer and its internal unit.", "내부 부담 명세서의 발행 주체나 구매 주체가 고객과 그 내부 조직과 맞지 않습니다.", "لم يعد مُصدِر التحميل أو المشتري مطابقًا للعميل ووحدته الداخلية."],
  workspace: ["The workspace is not active.", "업무 공간이 활성 상태가 아닙니다.", "مساحة العمل غير نشطة."],
};

const referenceWords: Words = {
  held: ["Held in the evidence store", "증빙 보관소에 있음", "محفوظ في مخزن الأدلة"],
  not_held: ["No longer held", "더 이상 보관되지 않음", "لم يعد محفوظًا"],
  not_found: ["Not found in the evidence store", "증빙 보관소에 없음", "غير موجود في مخزن الأدلة"],
  unavailable: ["The evidence store cannot be checked now", "지금은 증빙 보관소를 확인할 수 없음", "يتعذّر التحقق من مخزن الأدلة الآن"],
};

const ownerWords: Words = {
  member: ["Owner is still a member", "담당자가 아직 구성원임", "المسؤول ما زال عضوًا"],
  lost: ["Owner is no longer a member", "담당자가 더 이상 구성원이 아님", "لم يعد المسؤول عضوًا"],
  unknown: ["Owner membership cannot be checked now", "지금은 담당자 구성원 여부를 확인할 수 없음", "يتعذّر التحقق من عضوية المسؤول الآن"],
};

const proposeBlockers: Words = {
  no_right: ["you do not hold the right to operate this contract's lifecycle.", "이 계약의 수명주기를 운영할 권한이 없습니다.", "لا تملك صلاحية تشغيل دورة حياة هذا العقد."],
  voided: ["the contract is voided.", "계약이 무효화되었습니다.", "العقد مُبطَل."],
  settled: ["the contract is settled. Reopen it first.", "계약이 정산 완료 상태입니다. 먼저 다시 열어야 합니다.", "العقد مسوّى. أعد فتحه أولًا."],
  proposal_pending: ["a proposal of this kind is already waiting for approval.", "같은 종류의 제안이 이미 승인을 기다리고 있습니다.", "هناك اقتراح من هذا النوع ينتظر الاعتماد بالفعل."],
  unknown: ["the contract state could not be read.", "계약 상태를 읽지 못했습니다.", "تعذّرت قراءة حالة العقد."],
};

const problemWords: Words = {
  format: ["Enter a valid date.", "올바른 날짜를 입력하세요.", "أدخل تاريخًا صالحًا."],
  past: ["Choose a later day; the change cannot start in the past.", "더 뒤의 날짜를 고르세요. 지난 날짜부터 적용할 수 없습니다.", "اختر يومًا لاحقًا؛ لا يمكن أن يبدأ التغيير في الماضي."],
  horizon: ["Choose a day within 3,660 days from today.", "오늘부터 3,660일 안의 날짜를 고르세요.", "اختر يومًا خلال 3660 يومًا من اليوم."],
  month: ["A monthly policy starts on the first day of a month.", "월별 정책은 매월 1일에 시작합니다.", "تبدأ السياسة الشهرية في اليوم الأول من الشهر."],
  quarter: ["A quarterly policy starts on 1 January, 1 April, 1 July or 1 October.", "분기별 정책은 1월·4월·7월·10월 1일에 시작합니다.", "تبدأ السياسة الربع سنوية في 1 يناير أو 1 أبريل أو 1 يوليو أو 1 أكتوبر."],
  order: ["The lapse day must be after the day the change applies.", "경과일은 변경 적용일보다 뒤여야 합니다.", "يجب أن يكون يوم الانقضاء بعد يوم سريان التغيير."],
  nothing: ["Choose a terms revision, a new lapse day, or both.", "계약 조건 개정이나 새 경과일, 또는 둘 다 고르세요.", "اختر مراجعة شروط أو يوم انقضاء جديدًا أو كليهما."],
  unknown: ["Choose a recorded terms revision.", "기록된 계약 조건 개정을 고르세요.", "اختر مراجعة شروط مسجّلة."],
  choose: ["Choose one.", "하나를 고르세요.", "اختر واحدًا."],
  range: ["Enter whole days from 0 to 366.", "0에서 366 사이의 일수를 입력하세요.", "أدخل أيامًا كاملة من 0 إلى 366."],
};

export const kp = {
  kind: (l: Locale, kind: string, eventKind = "") => pick(l, kindWords, kind === "change" && eventKind === "renew" ? "renew" : kind, t(l, `Unknown proposal (${kind})`, `알 수 없는 제안(${kind})`, `اقتراح غير معروف (${kind})`)),
  command: (l: Locale, command: string) => pick(l, decisionWords, command, command),
  approveImpact: (l: Locale, kind: string) => pick(l, approveImpact, kind, t(l, "Approving applies the proposal after it is checked again.", "승인하면 다시 확인한 뒤 제안을 적용합니다.", "يطبّق الاعتماد الاقتراح بعد إعادة التحقق منه.")),
  withdrawImpact: (l: Locale) => t(l, "Withdrawing closes the proposal. Nothing it proposed is applied.", "철회하면 제안이 닫히고 제안한 내용은 적용되지 않습니다.", "يؤدي السحب إلى إغلاق الاقتراح دون تطبيق أي شيء منه."),
  title: (l: Locale) => t(l, "Proposals waiting for approval", "승인 대기 중인 제안", "اقتراحات بانتظار الاعتماد"),
  none: (l: Locale) => t(l, "No proposal is waiting for approval.", "승인을 기다리는 제안이 없습니다.", "لا يوجد اقتراح بانتظار الاعتماد."),
  forYou: (l: Locale, n: number) => t(l, `${n} waiting for your decision.`, `내 결정을 기다리는 제안 ${n}건.`, `${n} بانتظار قرارك.`),
  lead: (l: Locale) => t(l, "Nothing proposed here takes effect until another administrator with approval rights approves it.", "여기 있는 제안은 승인 권한이 있는 다른 관리자가 승인하기 전까지 적용되지 않습니다.", "لا يسري أي اقتراح هنا حتى يعتمده مسؤول آخر يملك صلاحية الاعتماد."),
  unreadable: (l: Locale, n: number) => t(l, `${n} proposal(s) could not be read and are not shown. Reload before deciding.`, `읽을 수 없는 제안 ${n}건은 표시하지 않습니다. 결정하기 전에 새로 고침하세요.`, `تعذّرت قراءة ${n} اقتراح ولا يُعرض. أعد التحميل قبل القرار.`),
  by: (l: Locale, who: string) => t(l, `Proposed by ${who}.`, `제안자: ${who}.`, `اقترحه ${who}.`),
  mine: (l: Locale) => t(l, "You proposed this. Another administrator with approval rights must approve it; you can withdraw it.", "내가 제안했습니다. 승인 권한이 있는 다른 관리자가 승인해야 하며, 나는 철회할 수 있습니다.", "أنت من اقترح هذا. يجب أن يعتمده مسؤول آخر يملك صلاحية الاعتماد؛ ويمكنك سحبه."),
  yours: (l: Locale) => t(l, "You can approve this. The proposer cannot approve their own proposal.", "내가 승인할 수 있습니다. 제안자는 자신의 제안을 승인할 수 없습니다.", "يمكنك اعتماد هذا. لا يمكن للمقترِح اعتماد اقتراحه."),
  others: (l: Locale) => t(l, "Waiting for another administrator with approval rights. You cannot decide this one.", "승인 권한이 있는 다른 관리자를 기다립니다. 이 제안은 내가 결정할 수 없습니다.", "بانتظار مسؤول آخر يملك صلاحية الاعتماد. لا يمكنك البت في هذا الاقتراح."),
  fingerprint: (l: Locale) => t(l, "Proposal fingerprint", "제안 지문", "بصمة الاقتراح"),
  fingerprintHint: (l: Locale) => t(l, "A decision applies only to this exact proposal.", "결정은 정확히 이 제안에만 적용됩니다.", "ينطبق القرار على هذا الاقتراح بعينه فقط."),
  from: (l: Locale) => t(l, "Takes effect", "적용일", "يسري من"),
  fromDay: (l: Locale, d: string) => t(l, `From the start of ${iso(d)}, UTC`, `${iso(d)} 시작(UTC)부터`, `من بداية ${iso(d)}، UTC`),
  revision: (l: Locale) => t(l, "Terms revision", "계약 조건 개정", "مراجعة الشروط"),
  keepRevision: (l: Locale) => t(l, "Unchanged", "변경 없음", "بلا تغيير"),
  termEnd: (l: Locale) => t(l, "Term lapses from", "계약 기간 경과일", "تنقضي المدة اعتبارًا من"),
  termLapsedOn: (l: Locale) => t(l, "Term lapsed on", "계약 기간이 경과한 날", "انقضت المدة في"),
  firstUnbilled: (l: Locale) => t(l, "First day not billed", "청구하지 않는 첫날", "أول يوم غير مفوتر"),
  lapsedNote: (l: Locale, d: string) => t(l, `The term lapsed on ${iso(d)}; days from then are not billed. End the contract, or extend the term with a terms change that sets a later lapse day.`, `계약 기간이 ${iso(d)}에 경과했고 그날부터는 청구하지 않습니다. 계약을 종료하거나, 더 뒤의 경과일을 정하는 계약 조건 변경으로 기간을 연장하세요.`, `انقضت المدة في ${iso(d)}؛ ولا تُفوتر الأيام منذ ذلك. أنهِ العقد أو مدّد المدة بتغيير شروط يحدد يوم انقضاء لاحقًا.`),
  rightsLine: (l: Locale, rights: { right: string; held: boolean }[]) => t(l, "Your rights on this contract: ", "이 계약에 대한 내 권한: ", "صلاحياتك على هذا العقد: ") + rights.map((r) => pick(l, rightWords, r.right, r.right) + " — " + (r.held ? t(l, "held", "있음", "ممنوحة") : t(l, "not held", "없음", "غير ممنوحة"))).join(" · "),
  viewOnly: (l: Locale) => t(l, "You can view this contract but not change it.", "이 계약을 볼 수는 있지만 변경할 수는 없습니다.", "يمكنك عرض هذا العقد دون تغييره."),
  summaryLabel: (l: Locale) => t(l, "Contract summary", "계약 요약", "ملخص العقد"),
  showFingerprint: (l: Locale) => t(l, "Show full fingerprint", "전체 지문 보기", "عرض البصمة كاملة"),
  approved: (l: Locale, kind: string) => pick(l, approvedWords, kind, t(l, "Proposal approved.", "제안을 승인했습니다.", "تم اعتماد الاقتراح.")),
  withdrawn: (l: Locale) => t(l, "Proposal withdrawn.", "제안을 철회했습니다.", "تم سحب الاقتراح."),
  inForceToday: (l: Locale, revision: string, end: string) => t(l, `In force today: terms revision ${revision}; term lapses from ${end || "never (open-ended)"}.`, `오늘 적용 중: 계약 조건 개정 ${revision}, 계약 기간 경과일 ${end || "없음(종료일 없음)"}.`, `السارية اليوم: مراجعة الشروط ${revision}؛ تنقضي المدة ${end ? "اعتبارًا من " + end : "أبدًا (مفتوحة المدة)"}.`),
  openEnded: (l: Locale) => t(l, "Open-ended", "종료일 없음", "مفتوحة المدة"),
  sequence: (l: Locale, n: string) => t(l, `Based on the contract as recorded at entry #${n} in the write log. If the contract changes before approval, this proposal can no longer be approved.`, `기록 이력 #${n} 시점의 계약을 기준으로 합니다. 승인 전에 계약이 바뀌면 이 제안은 승인할 수 없습니다.`, `يستند إلى العقد كما سُجّل في الإدخال #${n} من سجل الكتابة. إذا تغيّر العقد قبل الاعتماد فلا يمكن اعتماد هذا الاقتراح.`),
  outOfDate: (l: Locale, mine: boolean) => (mine
    ? t(l, "Out of date: the contract changed after this was proposed. Withdraw it and propose again.", "최신 아님: 제안 뒤에 계약이 바뀌었습니다. 철회한 뒤 다시 제안하세요.", "قديم: تغيّر العقد بعد هذا الاقتراح. اسحبه واقترحه مجددًا.")
    : t(l, "Out of date: the contract changed after this was proposed. The proposer must withdraw it and propose again.", "최신 아님: 제안 뒤에 계약이 바뀌었습니다. 제안자가 철회한 뒤 다시 제안해야 합니다.", "قديم: تغيّر العقد بعد هذا الاقتراح. يجب على المقترِح سحبه واقتراحه مجددًا.")),
  asOf: (l: Locale, d: string) => t(l, `Settles as of ${iso(d)}`, `${iso(d)} 기준 정산`, `تسوية اعتبارًا من ${iso(d)}`),
  startEligibility: (l: Locale) => t(l, "Billable components from the contract start", "계약 시작부터 청구 대상인 구성요소", "المكوّنات القابلة للفوترة من بدء العقد"),
  colEligibility: (l: Locale) => t(l, "Billing eligibility", "청구 대상 여부", "أهلية الفوترة"),
  eligibility: (l: Locale, d: string) => (d ? t(l, `Eligibility compared with the revision in force on ${iso(d)}`, `${iso(d)}에 적용 중인 개정과 비교한 청구 대상 여부`, `الأهلية مقارنةً بالمراجعة السارية في ${iso(d)}`)
    : t(l, "Eligibility compared with the previous revision", "이전 개정과 비교한 청구 대상 여부", "الأهلية مقارنةً بالمراجعة السابقة")),
  gained: (l: Locale) => t(l, "Becomes billable", "청구 대상이 됨", "تصبح قابلة للفوترة"),
  lost: (l: Locale) => t(l, "Stops being billable", "청구 대상에서 빠짐", "لم تعد قابلة للفوترة"),
  unchanged: (l: Locale, n: number) => (n > 0 ? t(l, `${n} component(s) unchanged.`, `구성요소 ${n}개는 변하지 않습니다.`, `${n} مكوّن بلا تغيير.`) : ""),
  noEligibilityChange: (l: Locale) => t(l, "No component changes eligibility.", "청구 대상 여부가 바뀌는 구성요소가 없습니다.", "لا يتغيّر أهلية أي مكوّن."),
  previous: (l: Locale, n: string) => t(l, `Replaces revision ${n}`, `개정 ${n}을 대체`, `تحل محل المراجعة ${n}`),
  policyShort: (l: Locale, key: string) => pick(l, policyShort, key, pick(l, policyWords, key, key ? t(l, `Unknown (${key})`, `알 수 없음(${key})`, `غير معروف (${key})`) : t(l, "Not recorded", "기록 없음", "غير مسجّل"))),
  policy: (l: Locale, key: string) => pick(l, policyWords, key, key ? t(l, `Unknown (${key})`, `알 수 없음(${key})`, `غير معروف (${key})`) : t(l, "Not recorded", "기록 없음", "غير مسجّل")),
  graceDays: (l: Locale, n: number | null) => (n === null ? t(l, "Unknown", "알 수 없음", "غير معروف") : t(l, `${n} days after the end`, `종료 후 ${n}일`, `${n} يومًا بعد الانتهاء`)),
  binding: (l: Locale) => t(l, "Billing setup check", "청구 설정 일치 여부", "فحص إعداد الفوترة"),
  bound: (l: Locale) => t(l, "Matches the billing profile and terms", "일치", "مطابق لملف الفوترة والشروط"),
  broken: (l: Locale) => t(l, "Does not match", "불일치", "غير مطابق"),
  bindingRule: (l: Locale, rule: string) => pick(l, bindingRules, rule, t(l, "The server did not say which rule failed.", "서버가 어떤 규칙이 맞지 않는지 알리지 않았습니다.", "لم يذكر الخادم القاعدة التي فشلت.")),
  brokenEffect: (l: Locale) => t(l, "Actions that would add billing are blocked until it is fixed in the organization settings. Stopping actions still work.", "조직 설정에서 바로잡기 전까지 청구를 늘리는 작업은 막힙니다. 중지하는 작업은 그대로 할 수 있습니다.", "تُحظر الإجراءات التي تضيف فوترة حتى يُصلَح في إعدادات المؤسسة. تبقى إجراءات الإيقاف متاحة."),
  bindingUnknown: (l: Locale) => t(l, "Not reported", "알 수 없음", "غير مُبلَّغ"),
  reference: (l: Locale, s: string) => pick(l, referenceWords, s, t(l, "Not checked", "확인하지 않음", "لم يُتحقق")),
  coverage: (l: Locale) => t(l, "This screen does not yet check whether each piece of evidence covers its whole period.", "이 화면은 아직 각 증빙이 해당 기간 전체를 포함하는지 확인하지 않습니다.", "لا تتحقق هذه الشاشة بعد مما إذا كان كل دليل يغطي فترته كاملة."),
  owner: (l: Locale, s: string) => pick(l, ownerWords, s, t(l, "Owner not checked", "담당자 확인하지 않음", "لم يُتحقق من المسؤول")),
  followUnverified: (l: Locale) => t(l, "The follow-up reference is not verified", "후속 조치 참조는 검증하지 않음", "مرجع المتابعة غير مُتحقق منه"),
  policyTitle: (l: Locale) => t(l, "Billing policy versions", "청구 정책 버전", "إصدارات سياسة الفوترة"),
  colCycle: (l: Locale) => t(l, "Billing cycle", "청구 주기", "دورة الفوترة"),
  colSuspended: (l: Locale) => t(l, "Suspended days", "일시 중지 기간", "أيام التعليق"),
  colRemainder: (l: Locale) => t(l, "Unused remainder", "남은 금액", "الباقي غير المستخدم"),
  colGrace: (l: Locale) => t(l, "Final grace period", "최종 유예 기간", "فترة السماح النهائية"),
  colFrom: (l: Locale) => t(l, "From", "시작", "من"),
  colUntil: (l: Locale) => t(l, "Until, not included", "끝(해당일 제외)", "حتى، غير مشمول"),
  fromStart: (l: Locale) => t(l, "From the contract start", "계약 시작부터", "من بدء العقد"),
  noUntil: (l: Locale) => t(l, "No later version", "이후 버전 없음", "لا إصدار لاحق"),
  inForce: (l: Locale) => t(l, "In force today", "오늘 적용 중", "سارية اليوم"),
  policyLoading: (l: Locale) => t(l, "Loading policy versions…", "청구 정책 버전을 불러오는 중…", "جارٍ تحميل إصدارات السياسة…"),
  policyFailed: (l: Locale) => t(l, "Policy versions could not be loaded.", "청구 정책 버전을 불러오지 못했습니다.", "تعذّر تحميل إصدارات السياسة."),
  policyNone: (l: Locale) => t(l, "No policy version is recorded.", "기록된 청구 정책 버전이 없습니다.", "لا يوجد إصدار سياسة مسجّل."),
  policyShown: (l: Locale, n: number, end: boolean) => (end ? t(l, `${n} shown; end of list.`, `${n}개 표시, 목록 끝.`, `يُعرض ${n}؛ نهاية القائمة.`) : t(l, `${n} shown; more may exist.`, `${n}개 표시, 더 있을 수 있음.`, `يُعرض ${n}؛ قد يوجد المزيد.`)),
  policyMore: (l: Locale) => t(l, "Show more versions", "버전 더 보기", "عرض مزيد من الإصدارات"),
  policyRestarted: (l: Locale) => t(l, "Data changed while paging. The versions were loaded again from the start.", "목록을 넘기는 동안 데이터가 바뀌어 처음부터 다시 불러왔습니다.", "تغيّرت البيانات أثناء التصفح. أُعيد تحميل الإصدارات من البداية."),
  cycleToday: (l: Locale) => t(l, "Billing cycle in force today", "오늘 적용 중인 청구 주기", "دورة الفوترة السارية اليوم"),
  voided: (l: Locale) => t(l, "Voided: this contract never started and nothing is billed for it. Only settlement and reopening remain.", "무효화됨: 이 계약은 시작되지 않았고 청구할 것이 없습니다. 정산과 다시 열기만 남습니다.", "مُبطَل: لم يبدأ هذا العقد ولا يُفوتر عنه شيء. تبقى التسوية وإعادة الفتح فقط."),
  voidImpact: (l: Locale) => t(l, "Voiding removes every event of this contract that has not started. It is recorded in the write log and cannot be undone; the contract then only needs settling.", "무효화하면 시작 전인 이 계약의 모든 이벤트가 없어집니다. 기록 이력에 남고 되돌릴 수 없으며, 이후에는 정산만 하면 됩니다.", "يزيل الإبطال كل أحداث هذا العقد الذي لم يبدأ. يُسجَّل في سجل الكتابة ولا يمكن التراجع عنه؛ ثم يحتاج العقد إلى التسوية فقط."),
  useVoid: (l: Locale) => t(l, "A future start is removed by voiding the contract.", "시작 전 계약은 계약 무효화로 없앱니다.", "يُزال البدء المستقبلي بإبطال العقد."),
  useVoidAction: (l: Locale) => t(l, "Void contract instead", "대신 계약 무효화", "إبطال العقد بدلًا من ذلك"),
  endOrExtend: (l: Locale) => t(l, "The term has lapsed. End the contract, or extend the term with a terms change that sets a later lapse day.", "계약 기간이 경과했습니다. 계약을 종료하거나, 더 뒤의 경과일을 정하는 계약 조건 변경으로 연장하세요.", "انقضت المدة. أنهِ العقد أو مدّد المدة بتغيير شروط يحدد يوم انقضاء لاحقًا."),
  graceFrom: (l: Locale, d: string) => t(l, `Settlement can be proposed from ${iso(d)}, the end plus the final grace period.`, `정산은 ${iso(d)}부터 제안할 수 있습니다(종료일+최종 유예 기간).`, `يمكن اقتراح التسوية اعتبارًا من ${iso(d)}، أي الانتهاء مضافًا إليه فترة السماح النهائية.`),
  proposeTitle: (l: Locale) => t(l, "Propose a change", "변경 제안", "اقتراح تغيير"),
  proposeLead: (l: Locale) => t(l, "Another administrator with approval rights must approve each proposal. Nothing changes until then.", "제안마다 승인 권한이 있는 다른 관리자가 승인해야 합니다. 그 전에는 아무것도 바뀌지 않습니다.", "يجب أن يعتمد مسؤول آخر يملك صلاحية الاعتماد كل اقتراح. لا يتغيّر شيء قبل ذلك."),
  proposeBlocked: (l: Locale, command: string, why: string) => {
    const name = pick(l, decisionWords, command, command);
    const w = proposeBlockers[why] ?? proposeBlockers.unknown;
    return t(l, `${name} is not available: ${w[0]}`, `${name} 불가: ${w[1]}`, `${name} غير متاح: ${w[2]}`);
  },
  problem: (l: Locale, code: string) => pick(l, problemWords, code, t(l, "Check this value.", "이 값을 확인하세요.", "تحقّق من هذه القيمة.")),
  changeFromHint: (l: Locale, d: string) => t(l, `Today (${iso(d)}) or later. Takes effect from the start of the day, UTC.`, `오늘(${iso(d)}) 이후. 해당일 시작(UTC)부터 적용됩니다.`, `اليوم (${iso(d)}) أو بعده. يسري من بداية اليوم، UTC.`),
  revisionHint: (l: Locale) => t(l, "Eligibility is compared with the revision in force on this day.", "이 날짜에 적용 중인 개정과 청구 대상 여부를 비교합니다.", "تُقارن الأهلية بالمراجعة السارية في هذا اليوم."),
  termEndHint: (l: Locale) => t(l, "Optional. The first day that is not billed. A later day extends the term; it also lifts a lapsed term.", "선택. 청구하지 않는 첫날입니다. 더 뒤의 날을 정하면 기간이 연장되고, 경과한 기간도 다시 이어집니다.", "اختياري. أول يوم غير مفوتر. يوم لاحق يمدد المدة ويرفع انقضاءها أيضًا."),
  policyFromHint: (l: Locale) => t(l, "After today, on a billing period start, and after the last captured period.", "오늘 이후, 청구 기간 시작일, 마지막으로 수집한 기간 이후여야 합니다.", "بعد اليوم، في بداية فترة فوترة، وبعد آخر فترة مُلتقطة."),
  graceHint: (l: Locale) => t(l, "Whole days from 0 to 366 after the end before settlement can be proposed.", "종료 후 정산을 제안할 수 있을 때까지의 일수(0~366).", "أيام كاملة من 0 إلى 366 بعد الانتهاء قبل إمكان اقتراح التسوية."),
  dayBasis: (l: Locale) => t(l, "Days are counted as actual days.", "일수는 실제 일수로 셉니다.", "تُحسب الأيام بالأيام الفعلية."),
  proposeImpact: (l: Locale) => t(l, "This only proposes the change. Another administrator with approval rights must approve it, and it is checked again then.", "변경을 제안만 합니다. 승인 권한이 있는 다른 관리자가 승인해야 하며 그때 다시 확인합니다.", "هذا اقتراح للتغيير فقط. يجب أن يعتمده مسؤول آخر يملك صلاحية الاعتماد، ويُعاد التحقق منه عندها."),
  proposed: (l: Locale, what: string) => t(l, `${what} proposed. It waits for another administrator's approval.`, `${what} 제안함. 다른 관리자의 승인을 기다립니다.`, `تم اقتراح ${what}. بانتظار اعتماد مسؤول آخر.`),
  closed: (l: Locale) => t(l, "The proposer no longer holds the right, so the proposal was closed without applying it.", "제안자에게 더 이상 권한이 없어 적용하지 않고 제안을 닫았습니다.", "لم يعد المقترِح يملك الصلاحية، لذا أُغلق الاقتراح دون تطبيقه."),
  stale: (l: Locale, decision: string, mine = false) => (decision === "approve" && !mine
    ? t(l, "The contract changed after this was proposed, so it can no longer be approved. The proposer must withdraw it and propose again.", "제안 뒤에 계약이 바뀌어 더 이상 승인할 수 없습니다. 제안자가 철회한 뒤 다시 제안해야 합니다.", "تغيّر العقد بعد هذا الاقتراح، لذا لم يعد اعتماده ممكنًا. يجب على المقترِح سحبه واقتراحه مجددًا.")
    : t(l, "The contract changed after the proposal. Withdraw it and propose again.", "제안 뒤에 계약이 바뀌었습니다. 철회한 뒤 다시 제안하세요.", "تغيّر العقد بعد الاقتراح. اسحبه واقترح مجددًا.")),
  self: (l: Locale) => t(l, "You proposed this, so you cannot approve it.", "내가 제안한 것이라 승인할 수 없습니다.", "أنت من اقترح هذا، لذا لا يمكنك اعتماده."),
};

export const proposalTables = { kindWords, decisionWords, approvedWords, rightWords, policyShort, policyWords, bindingRules, referenceWords, ownerWords, proposeBlockers, problemWords };
