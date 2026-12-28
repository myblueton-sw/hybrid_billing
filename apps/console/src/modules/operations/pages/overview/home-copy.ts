import type { Locale } from "../../../../shared/types";
import type { OperatingProfile } from "../../../../service/api";
import { useOperatingMode } from "../../../../service/context";
import { blockerText, refusalText, runStatusLabel, c as runCopy } from "../../../calculation/pages/billing-runs/runs-copy";
import { actionLabel } from "../../../history/pages/activity-history/copy";
import type { ActionKind, PeriodSource } from "./summary-api";
import type { Anchor } from "./home-model";

type Tr = [string, string, string];
export const pick = (l: Locale, v: Tr) => (l === "ko" ? v[1] : l === "ar" ? v[2] : v[0]);
const isolated = (v: string) => (/\d[-:]\d/.test(v) && /^[0-9A-Za-z:.+ %–-]+$/.test(v) ? "\u2066" + v.replace(/-/g, "\u2011") + "\u2069" : v);
export const fill = (s: string, values: Record<string, string | number>) => s.replace(/\{(\w+)\}/g, (_, k: string) => isolated(String(values[k] ?? "")));
const said = (v: Tr) => (l: Locale) => pick(l, v);
const filled = (v: Tr) => (l: Locale, values: Record<string, string | number>) => fill(pick(l, v), values);
const counted = (one: string, v: Tr) => (l: Locale, values: Record<string, string | number>) => fill(l === "en" && values.n === 1 ? one : pick(l, v), values);

const anchorText: Record<Anchor, Tr> = {
  money: ["Money", "금액", "المبالغ"],
  "bill-run": ["Bill run", "청구 실행", "تشغيل الفوترة"],
  actions: ["Actions needed", "처리 필요 항목", "الإجراءات المطلوبة"],
  "due-dates": ["Due dates and overdue", "결제 기한·연체", "مواعيد الاستحقاق والمتأخرات"],
  changes: ["Recent changes", "최근 변경", "التغييرات الأخيرة"],
};
export const anchorLabel = (l: Locale, a: Anchor) => pick(l, anchorText[a]);

const sourceText: Record<PeriodSource, Tr> = {
  query: ["Chosen month", "선택한 월", "الشهر المختار"],
  oldest_open_run: ["Oldest open month", "가장 오래된 미마감 월", "أقدم شهر غير مُقفَل"],
  newest_run: ["Newest bill run; every month is closed", "가장 최근 청구 실행 월(모든 월 마감)", "أحدث تشغيل فوترة؛ كل الأشهر مُقفَلة"],
  server_clock: ["Current month; no bill run exists yet", "이번 달(청구 실행 없음)", "الشهر الحالي؛ لا يوجد تشغيل فوترة بعد"],
};
export const sourceLabel = (l: Locale, s: PeriodSource) => pick(l, sourceText[s]);

type ActionWords = { one: string; count: Tr; noun: Tr; none: Tr };
const actionText: Record<ActionKind, ActionWords> = {
  approvals_waiting: {
    one: "1 approval waiting for you",
    count: ["{n} approvals waiting for you", "내 결정을 기다리는 승인 {n}건", "اعتمادات بانتظارك: {n}"],
    noun: ["Approvals waiting for you", "내 결정을 기다리는 승인", "اعتمادات بانتظارك"],
    none: ["No approvals are waiting for you.", "내 결정을 기다리는 승인이 없습니다.", "لا اعتمادات بانتظارك."],
  },
  accounts_with_data_no_charge: {
    one: "1 account with data but no charge",
    count: ["{n} accounts with data but no charge", "데이터는 있지만 청구가 없는 계정 {n}개", "حسابات لها بيانات دون رسوم: {n}"],
    noun: ["Accounts with data but no charge", "데이터는 있지만 청구가 없는 계정", "حسابات لها بيانات دون رسوم"],
    none: ["Every account with data has a charge.", "데이터가 있는 모든 계정에 청구가 있습니다.", "لكل حساب له بيانات رسوم."],
  },
  customers_not_calculated: {
    one: "1 customer not calculated",
    count: ["{n} customers not calculated", "계산되지 않은 고객 {n}곳", "عملاء لم يُحتسبوا: {n}"],
    noun: ["Customers not calculated", "계산되지 않은 고객", "عملاء لم يُحتسبوا"],
    none: ["Every customer is calculated.", "모든 고객이 계산되었습니다.", "كل العملاء محتسبون."],
  },
  reconciliations_to_confirm: {
    one: "1 reconciliation to confirm",
    count: ["{n} reconciliations to confirm", "확인할 대사 {n}건", "مطابقات بانتظار التأكيد: {n}"],
    noun: ["Reconciliations to confirm", "확인할 대사", "مطابقات بانتظار التأكيد"],
    none: ["No reconciliation is waiting to be confirmed.", "확인을 기다리는 대사가 없습니다.", "لا مطابقة بانتظار التأكيد."],
  },
  inquiries_open: {
    one: "1 inquiry open",
    count: ["{n} inquiries open", "열린 문의 {n}건", "استفسارات مفتوحة: {n}"],
    noun: ["Open inquiries", "열린 문의", "الاستفسارات المفتوحة"],
    none: ["No inquiry is open.", "열린 문의가 없습니다.", "لا استفسار مفتوح."],
  },
  invoices_not_issued_after_close: {
    one: "1 invoice not issued after close",
    count: ["{n} invoices not issued after close", "마감 후 발행되지 않은 청구서 {n}건", "فواتير لم تصدر بعد الإقفال: {n}"],
    noun: ["Invoices not issued after close", "마감 후 발행되지 않은 청구서", "فواتير لم تصدر بعد الإقفال"],
    none: ["Every invoice after close is issued.", "마감 후 청구서가 모두 발행되었습니다.", "صدرت كل الفواتير بعد الإقفال."],
  },
  close_deadline: {
    one: "Close deadline in 1 day",
    count: ["Close deadline in {n} days", "마감 기한까지 {n}일", "الأيام المتبقية حتى موعد الإقفال: {n}"],
    noun: ["Close deadline", "마감 기한", "موعد الإقفال"],
    none: ["Close deadline passed", "마감 기한 지남", "انقضى موعد الإقفال"],
  },
  data_not_received: {
    one: "Data not received for 1 account",
    count: ["Data not received for {n} accounts", "데이터를 받지 못한 계정 {n}개", "حسابات لم تصل بياناتها: {n}"],
    noun: ["Accounts without data received", "데이터를 받지 못한 계정", "حسابات لم تصل بياناتها"],
    none: ["Data has been received for every account.", "모든 계정의 데이터를 받았습니다.", "وصلت بيانات كل الحسابات."],
  },
};
const modeActionText: Partial<Record<OperatingProfile, Partial<Record<ActionKind, ActionWords>>>> = {
  single_enterprise: {
    customers_not_calculated: {
      one: "1 department not calculated",
      count: ["{n} departments not calculated", "계산되지 않은 부서 {n}곳", "أقسام لم تُحتسب: {n}"],
      noun: ["Departments not calculated", "계산되지 않은 부서", "أقسام لم تُحتسب"],
      none: ["Every department is calculated.", "모든 부서가 계산되었습니다.", "كل الأقسام محتسبة."],
    },
  },
  group: {
    customers_not_calculated: {
      one: "1 group company not calculated",
      count: ["{n} group companies not calculated", "계산되지 않은 계열사 {n}곳", "شركات مجموعة لم تُحتسب: {n}"],
      noun: ["Group companies not calculated", "계산되지 않은 계열사", "شركات مجموعة لم تُحتسب"],
      none: ["Every group company is calculated.", "모든 계열사가 계산되었습니다.", "كل شركات المجموعة محتسبة."],
    },
  },
};
const wordsOf = (k: ActionKind, mode: OperatingProfile) => modeActionText[mode]?.[k] ?? actionText[k];
export const actionCount = (l: Locale, k: ActionKind, n: number, mode: OperatingProfile = "msp") => fill(l === "en" && n === 1 ? wordsOf(k, mode).one : pick(l, wordsOf(k, mode).count), { n });
export const actionNoun = (l: Locale, k: ActionKind, mode: OperatingProfile = "msp") => pick(l, wordsOf(k, mode).noun);
export const actionNone = (l: Locale, k: ActionKind, mode: OperatingProfile = "msp") => pick(l, wordsOf(k, mode).none);

const scopeNoteText: Record<OperatingProfile, Tr> = {
  msp: [
    "All customers in this workspace. Each currency is shown separately and never added together.",
    "이 작업 공간의 모든 고객입니다. 통화별로 따로 표시하며 서로 더하지 않습니다.",
    "كل العملاء في مساحة العمل هذه. تُعرض كل عملة على حدة ولا تُجمع العملات.",
  ],
  single_enterprise: [
    "All departments in this workspace. Each currency is shown separately and never added together.",
    "이 작업 공간의 모든 부서입니다. 통화별로 따로 표시하며 서로 더하지 않습니다.",
    "كل الأقسام في مساحة العمل هذه. تُعرض كل عملة على حدة ولا تُجمع العملات.",
  ],
  group: [
    "All group companies in this workspace. Each currency is shown separately and never added together.",
    "이 작업 공간의 모든 계열사입니다. 통화별로 따로 표시하며 서로 더하지 않습니다.",
    "كل شركات المجموعة في مساحة العمل هذه. تُعرض كل عملة على حدة ولا تُجمع العملات.",
  ],
};
export const scopeNote = (l: Locale, mode: OperatingProfile = "msp") => pick(l, scopeNoteText[mode]);

const reasonText: Record<string, Tr> = {
  source_not_wired: ["This count is not built yet.", "이 집계는 아직 만들어지지 않았습니다.", "هذا العدد غير مُنشأ بعد."],
  dependency_unavailable: ["Its source could not be read just now.", "지금은 원천을 읽을 수 없습니다.", "تعذّرت قراءة مصدره الآن."],
  authority_unavailable: ["Your rights for it could not be checked just now.", "지금은 권한을 확인할 수 없습니다.", "تعذّر التحقق من صلاحياتك الآن."],
  scan_limit: ["There are too many records to count here; open the screen to see them.", "기록이 너무 많아 여기서 셀 수 없습니다. 화면을 열어 확인하세요.", "السجلات أكثر من أن تُعدّ هنا؛ افتح الشاشة لرؤيتها."],
  no_approve_stage: ["This month's closing has no charge-approval step, so it has no close deadline.", "이 달의 마감에는 청구 승인 단계가 없어 마감 기한이 없습니다.", "لا تتضمن خطوات إقفال هذا الشهر خطوة اعتماد الرسوم، لذا لا موعد للإقفال."],
};
export const reasonLabel = (l: Locale, code: string) => pick(l, reasonText[code] ?? ["It could not be counted.", "집계할 수 없습니다.", "تعذّر عدّه."]);

const notApplicableText: Record<string, Tr> = {
  no_bill_run: ["Does not apply: {period} has no bill run.", "해당 없음: {period} 청구 실행이 없습니다.", "لا ينطبق: لا يوجد تشغيل فوترة لشهر {period}."],
  run_closed: ["Does not apply: {period} is closed.", "해당 없음: {period}은 마감되었습니다.", "لا ينطبق: شهر {period} مُقفَل."],
};
export const notApplicableLabel = (l: Locale, code: string, period: string) =>
  fill(pick(l, notApplicableText[code] ?? ["Does not apply to {period}.", "{period}에는 해당하지 않습니다.", "لا ينطبق على {period}."]), { period });

const rightText: Record<string, Tr> = {
  "approve:charge_approval": ["charge approvers", "청구 승인 권한자", "معتمدو الرسوم"],
  use_pricing_policy: ["pricing operators", "가격 정책 운영자", "مشغلو التسعير"],
  approve_reconciliation_changes: ["reconciliation approvers", "대사 승인 권한자", "معتمدو المطابقة"],
  submit_issuance_draft: ["invoice preparers", "청구서 발행 준비 권한자", "مُعِدّو الفواتير"],
  operate_closing: ["closing operators", "마감 운영 권한자", "مشغلو الإقفال"],
  approve_closing: ["close approvers", "마감 승인 권한자", "معتمدو الإقفال"],
};
export const rightLabel = (l: Locale, right: string, kind: string) => {
  const v = rightText[`${right}:${kind}`] ?? rightText[right];
  return v ? pick(l, v) : "";
};

const changeAbsentText: Record<string, Tr> = {
  adjustment_blocked: ["Previous adjustments pending. Comparison unavailable.", "전월 조정이 끝나지 않아 비교할 수 없습니다.", "المقارنة غير متاحة حتى تسوية تعديلات الشهر السابق."],
  no_previous_bill_run: ["No change shown: {period} has no bill run.", "{period} 청구 실행이 없어 변동을 표시하지 않습니다.", "لا تغيير معروض: لا يوجد تشغيل فوترة لشهر {period}."],
  not_in_current_period: ["Nothing charged in {currency} this month.", "이번 달 {currency} 청구가 없습니다.", "لا رسوم بعملة {currency} هذا الشهر."],
  not_in_previous_period: ["No change shown: nothing was charged in {currency} in {period}.", "{period}에 {currency} 청구가 없어 변동을 표시하지 않습니다.", "لا تغيير معروض: لم تُفرض رسوم بعملة {currency} في {period}."],
  margin_absent: ["No change shown: the margin is not available in one of the two months.", "두 달 중 한 달의 마진을 확인할 수 없어 변동을 표시하지 않습니다.", "لا تغيير معروض: الهامش غير متاح في أحد الشهرين."],
  previous_charge_zero: ["No percentage: the {period} charge was zero.", "{period} 청구 금액이 0이라 비율을 표시하지 않습니다.", "لا نسبة: كانت رسوم {period} صفرًا."],
};
export const changeAbsent = (l: Locale, code: string, values: Record<string, string>) =>
  fill(pick(l, changeAbsentText[code] ?? ["No change shown.", "변동을 표시하지 않습니다.", "لا تغيير معروض."]), values);

export const h = {
  pageLabel: said(["Home", "홈", "الرئيسية"]),
  summaryLabel: said(["Settlement summary", "정산 요약", "ملخص التسوية"]),
  onThisPage: said(["On this page", "이 페이지", "في هذه الصفحة"]),
  heading: filled(["Settlement for {month}", "{month} 정산", "التسوية لشهر {month}"]),
  asOf: filled(["As of {time}", "기준 시각 {time}", "كما في {time}"]),
  loading: said(["Reading this month's settlement…", "이 달의 정산을 읽는 중입니다…", "جارٍ قراءة تسوية هذا الشهر…"]),
  failedTitle: said(["The settlement summary could not be read", "정산 요약을 읽지 못했습니다", "تعذّرت قراءة ملخص التسوية"]),
  failedText: said([
    "Nothing is shown because the read failed. The amounts are unknown, not zero.",
    "읽기에 실패해 아무것도 표시하지 않습니다. 금액은 0이 아니라 알 수 없는 상태입니다.",
    "لا يُعرض شيء لأن القراءة فشلت. المبالغ غير معروفة، وليست صفرًا.",
  ]),
  retry: said(["Try again", "다시 시도", "إعادة المحاولة"]),
  refresh: said(["Refresh", "새로 고침", "تحديث"]),
  scopeLabel: said(["Scope", "조회 범위", "النطاق"]),
  month: said(["Month", "월", "الشهر"]),
  defaultMonth: filled(["Default: {period}", "기본값: {period}", "الافتراضي: {period}"]),
  shownBecause: filled(["Showing {period}: {source}", "{period} 표시: {source}", "يُعرض {period}: {source}"]),
  costExplorer: said(["Source costs by month, provider and account are in {link}.", "월·공급사·계정별 원천 비용은 {link}에서 봅니다.", "التكاليف المصدرية حسب الشهر والمزوّد والحساب في {link}."]),
  costExplorerLink: said(["Cost explorer", "비용 탐색기", "مستكشف التكاليف"]),
  cost: filled(["Cost ({basis})", "비용({basis})", "التكلفة ({basis})"]),
  charge: said(["Charge", "청구 금액", "الرسوم"]),
  margin: said(["Margin", "마진", "الهامش"]),
  marginPercent: said(["Margin %", "마진율", "نسبة الهامش"]),
  currencyGroup: filled(["{currency} figures", "{currency} 금액", "مبالغ {currency}"]),
  versus: filled(["{change} vs {period}", "{period} 대비 {change}", "{change} مقارنة بـ {period}"]),
  was: filled(["{value} in {period}", "{period}: {value}", "{value} في {period}"]),
  notCharged: said(["Not charged this month", "이번 달 청구 없음", "لا رسوم هذا الشهر"]),
  notAvailable: said(["Not available", "확인 불가", "غير متاح"]),
  marginDifferent: said(["Different currencies, no recorded conversion", "통화가 다르고 기록된 환산이 없음", "عملات مختلفة دون تحويل مسجّل"]),
  noPercent: said(["No percentage on a zero charge", "청구 금액이 0이라 비율 없음", "لا نسبة لرسوم صفرية"]),
  basisNote: said([
    "Charge is the calculated charge of each customer. Cost is the cost that went into those calculations, on the basis named beside it.",
    "청구 금액은 고객별로 계산된 금액입니다. 비용은 그 계산에 들어간 비용이며, 옆에 적힌 기준을 따릅니다.",
    "الرسوم هي المبالغ المحتسبة لكل عميل. التكلفة هي ما دخل في تلك الحسابات، على الأساس المذكور بجانبها.",
  ]),
  noRun: filled([
    "No bill run for {period}. Amounts are not calculated; this is not a zero.",
    "{period} 청구 실행이 없습니다. 금액을 계산하지 않았으며 0이 아닙니다.",
    "لا يوجد تشغيل فوترة لشهر {period}. لم تُحتسب المبالغ؛ وهذا ليس صفرًا.",
  ]),
  blockedCharge: said(["Charges and margin are unavailable until adjustments are resolved.", "조정이 끝나면 청구액과 마진을 확인할 수 있습니다.", "تتوفر الرسوم والهامش بعد تسوية التعديلات."]),
  noCharge: said(["No charge is calculated yet. This is not a zero.", "아직 계산된 청구 금액이 없습니다. 0이 아닙니다.", "لم تُحتسب أي رسوم بعد. وهذا ليس صفرًا."]),
  customers: counted("1 customer in this bill run", ["{n} customers in this bill run", "이 청구 실행의 고객 {n}곳", "العملاء في هذا التشغيل: {n}"]),
  notCalculated: counted("1 customer not calculated", ["{n} customers not calculated", "계산되지 않은 고객 {n}곳", "عملاء لم يُحتسبوا: {n}"]),
  held: counted("1 customer on hold", ["{n} customers on hold", "보류된 고객 {n}곳", "عملاء محتجَزون: {n}"]),
  waived: counted("1 customer waived", ["{n} customers waived", "면제된 고객 {n}곳", "عملاء مُعفَون: {n}"]),
  allCalculated: said(["Every customer in this bill run is calculated.", "이 청구 실행의 모든 고객이 계산되었습니다.", "كل العملاء في هذا التشغيل محتسبون."]),
  notCalculatedNote: said([
    "Customers not calculated add nothing to the charge; their charge is unknown, not zero.",
    "계산되지 않은 고객은 청구 금액에 더해지지 않습니다. 0이 아니라 알 수 없는 금액입니다.",
    "لا يُضاف العملاء غير المحتسبين إلى الرسوم؛ رسومهم غير معروفة وليست صفرًا.",
  ]),
  waivedAmount: said(["Waived, not billed", "면제, 청구하지 않음", "مُعفى، دون فوترة"]),
  ready: filled(["{n} of {total} approved or waived", "{total}곳 중 {n}곳 승인·면제", "{n} من {total} معتمدون أو مُعفَون"]),
  pending: counted("1 approval pending", ["{n} approvals pending", "대기 중인 승인 {n}건", "بانتظار الموافقة: {n}"]),
  readyToClose: said(["Ready to close.", "마감할 준비가 되었습니다.", "جاهز للإقفال."]),
  previous: said(["Previous month", "이전 달", "الشهر السابق"]),
  openRun: filled(["Open the {period} bill run", "{period} 청구 실행 열기", "فتح تشغيل الفوترة لشهر {period}"]),
  noRunOpen: said(["Bill runs are opened in {link}.", "청구 실행은 {link}에서 엽니다.", "تُفتح تشغيلات الفوترة في {link}."]),
  closing: said(["Closing", "마감 관리", "إدارة الإقفال"]),
  whoCanAct: filled(["Who can act: {list}", "처리할 수 있는 사람: {list}", "من يمكنه التصرف: {list}"]),
  nobodyYet: said(["Who can act: not defined yet", "처리할 수 있는 사람: 아직 정해지지 않음", "من يمكنه التصرف: لم يُحدَّد بعد"]),
  notYet: said(["Not available yet", "아직 확인할 수 없음", "غير متاح بعد"]),
  dueOn: filled(["Due {date}", "기한 {date}", "الموعد {date}"]),
  deadlinePassed: filled(["Close deadline passed on {date}", "마감 기한 지남({date})", "انقضى موعد الإقفال في {date}"]),
  deadlineOneDay: said(["Close deadline in 1 day", "마감 기한까지 1일", "الأيام المتبقية حتى موعد الإقفال: 1"]),
  seeAll: said(["See all actions needed", "처리 필요 항목 전체 보기", "عرض جميع الإجراءات المطلوبة"]),
  noActions: said(["No action items are visible with your rights.", "내 권한으로 볼 수 있는 처리 필요 항목이 없습니다.", "لا توجد إجراءات مطلوبة مرئية بصلاحياتك."]),
  dueScope: said(["All receivables of the workspace, not only this month.", "이 달만이 아니라 작업 공간의 전체 채권입니다.", "كل مستحقات مساحة العمل، وليس هذا الشهر فقط."]),
  dueNone: said([
    "No receivable documents are recorded yet. This is not a zero balance.",
    "기록된 채권 문서가 아직 없습니다. 잔액이 0이라는 뜻이 아닙니다.",
    "لا توجد مستندات مستحقات مسجّلة بعد. هذا ليس رصيدًا صفريًا.",
  ]),
  dueEvaluated: filled(["Evaluated at {time}", "평가 시각 {time}", "وقت التقييم {time}"]),
  colCurrency: said(["Currency", "통화", "العملة"]),
  colNotDue: said(["Not yet due", "기한 전", "لم يحن موعده"]),
  colDueToday: said(["Due today", "오늘 기한", "مستحق اليوم"]),
  colOverdue: said(["Overdue", "연체", "متأخر"]),
  colUnknown: said(["Payment unknown", "입금 미확인", "الدفع غير مؤكد"]),
  documents: counted("1 document", ["{n} documents", "문서 {n}건", "المستندات: {n}"]),
  none: said(["None", "없음", "لا يوجد"]),
  bucket: filled(["{range} days: {amount}", "{range}일: {amount}", "{range} يومًا: {amount}"]),
  stale: counted("1 with an old payment confirmation", ["{n} with an old payment confirmation", "입금 확인이 오래된 문서 {n}건", "مستندات بتأكيد دفع قديم: {n}"]),
  unknownNote: said([
    "Payment unknown: past due, but the last payment confirmation is too old to tell. It is not counted as overdue.",
    "입금 미확인: 기한이 지났지만 마지막 입금 확인이 오래되어 판단할 수 없습니다. 연체에 포함하지 않습니다.",
    "الدفع غير مؤكد: تجاوز موعده، لكن آخر تأكيد للدفع قديم جدًا للحكم. لا يُحسب ضمن المتأخرات.",
  ]),
  seeHistory: said(["See all history", "전체 이력 보기", "عرض السجل كاملًا"]),
  changesEmpty: said(["No changes are recorded in the kept history.", "보관된 이력에 기록된 변경이 없습니다.", "لا تغييرات مسجّلة في السجل المحفوظ."]),
  changesDenied: said([
    "You don't have the right to read the change history in this workspace.",
    "이 작업 공간의 변경 이력을 읽을 권한이 없습니다.",
    "ليست لديك صلاحية قراءة سجل التغييرات في مساحة العمل هذه.",
  ]),
  changesFailed: said(["Recent changes could not be read.", "최근 변경을 읽지 못했습니다.", "تعذّرت قراءة التغييرات الأخيرة."]),
  changesLoading: said(["Reading recent changes…", "최근 변경을 읽는 중입니다…", "جارٍ قراءة التغييرات الأخيرة…"]),
  by: filled(["by {name}", "작업자 {name}", "بواسطة {name}"]),
  changeIn: filled(["Change in {group}", "{group} 변경", "تغيير في {group}"]),
  notCounted: said(["Not counted yet", "아직 집계하지 않음", "لم تُحصَ بعد"]),
  unknownPerson: said(["a person no longer listed", "목록에 없는 사용자", "شخص لم يعد مدرجًا"]),
};

type Mode = Exclude<OperatingProfile, "msp">;
type Words = {
  h: Partial<typeof h>;
  anchor?: Partial<Record<Anchor, Tr>>;
  source?: Partial<Record<PeriodSource, Tr>>;
  notApplicable?: Record<string, Tr>;
  changeAbsent?: Record<string, Tr>;
  refusal: Record<string, Tr>;
  blocker: Record<string, Tr>;
  runStatus?: Record<string, Tr>;
  noRunTitle?: Tr;
  flowLabel?: Tr;
  history: Record<string, Tr>;
};
const modeWords: Record<Mode, Words> = {
  single_enterprise: {
    h: {
      basisNote: said([
        "Charge is the calculated charge of each department. Cost is the cost that went into those calculations, on the basis named beside it.",
        "청구 금액은 부서별로 계산된 금액입니다. 비용은 그 계산에 들어간 비용이며, 옆에 적힌 기준을 따릅니다.",
        "الرسوم هي المبالغ المحتسبة لكل قسم. التكلفة هي ما دخل في تلك الحسابات، على الأساس المذكور بجانبها.",
      ]),
      noRun: filled([
        "No chargeback run for {period}. Amounts are not calculated; this is not a zero.",
        "{period} 내부 비용 청구 실행이 없습니다. 금액을 계산하지 않았으며 0이 아닙니다.",
        "لا يوجد تشغيل تحميل داخلي للتكاليف لشهر {period}. لم تُحتسب المبالغ؛ وهذا ليس صفرًا.",
      ]),
      customers: counted("1 department in this chargeback run", ["{n} departments in this chargeback run", "이 내부 비용 청구 실행의 부서 {n}곳", "الأقسام في هذا التشغيل: {n}"]),
      notCalculated: counted("1 department not calculated", ["{n} departments not calculated", "계산되지 않은 부서 {n}곳", "أقسام لم تُحتسب: {n}"]),
      held: counted("1 department on hold", ["{n} departments on hold", "보류된 부서 {n}곳", "أقسام محتجَزة: {n}"]),
      waived: counted("1 department waived", ["{n} departments waived", "면제된 부서 {n}곳", "أقسام مُعفاة: {n}"]),
      allCalculated: said(["Every department in this chargeback run is calculated.", "이 내부 비용 청구 실행의 모든 부서가 계산되었습니다.", "كل الأقسام في هذا التشغيل محتسبة."]),
      notCalculatedNote: said([
        "Departments not calculated add nothing to the charge; their charge is unknown, not zero.",
        "계산되지 않은 부서는 청구 금액에 더해지지 않습니다. 0이 아니라 알 수 없는 금액입니다.",
        "لا تُضاف الأقسام غير المحتسبة إلى الرسوم؛ رسومها غير معروفة وليست صفرًا.",
      ]),
      openRun: filled(["Open the {period} chargeback run", "{period} 내부 비용 청구 실행 열기", "فتح تشغيل التحميل الداخلي للتكاليف لشهر {period}"]),
      noRunOpen: said(["Chargeback runs are opened in {link}.", "내부 비용 청구 실행은 {link}에서 엽니다.", "تُفتح تشغيلات التحميل الداخلي للتكاليف في {link}."]),
    },
    anchor: { "bill-run": ["Chargeback run", "내부 비용 청구 실행", "تشغيل التحميل الداخلي للتكاليف"] },
    source: {
      newest_run: ["Newest chargeback run; every month is closed", "가장 최근 내부 비용 청구 실행 월(모든 월 마감)", "أحدث تشغيل تحميل داخلي للتكاليف؛ كل الأشهر مُقفَلة"],
      server_clock: ["Current month; no chargeback run exists yet", "이번 달(내부 비용 청구 실행 없음)", "الشهر الحالي؛ لا يوجد تشغيل تحميل داخلي للتكاليف بعد"],
    },
    notApplicable: {
      no_bill_run: ["Does not apply: {period} has no chargeback run.", "해당 없음: {period} 내부 비용 청구 실행이 없습니다.", "لا ينطبق: لا يوجد تشغيل تحميل داخلي للتكاليف لشهر {period}."],
    },
    changeAbsent: {
      no_previous_bill_run: ["No change shown: {period} has no chargeback run.", "{period} 내부 비용 청구 실행이 없어 변동을 표시하지 않습니다.", "لا تغيير معروض: لا يوجد تشغيل تحميل داخلي للتكاليف لشهر {period}."],
    },
    refusal: {
      no_customers: ["The month cannot close: no departments are in this chargeback run. Add departments in Closing first.", "부서가 없어 마감할 수 없습니다. 먼저 마감 관리에서 부서를 추가하세요.", "لا يمكن الإقفال: لا توجد أقسام في هذا التشغيل. أضف الأقسام أولًا في إدارة الإقفال."],
      customer_held: ["The month cannot close: a department is on hold. Release or waive that department in Closing first.", "보류된 부서가 있어 마감할 수 없습니다. 먼저 마감 관리에서 그 부서를 보류 해제하거나 면제하세요.", "لا يمكن الإقفال: يوجد قسم محتجَز. أفرِج عنه أو أعفِه أولًا في إدارة الإقفال."],
      not_ready: ["The month cannot close yet: every department needs an approved charge recorded in closing, or a waiver.", "아직 마감할 수 없습니다. 모든 부서의 청구 승인이 마감에 기록되었거나 면제되어야 합니다.", "لا يمكن الإقفال بعد: يجب أن يكون لكل قسم اعتماد رسوم مسجّل في الإقفال أو إعفاء."],
    },
    blocker: {
      no_customers_in_scope: ["No departments are in this chargeback run.", "이 내부 비용 청구 실행에 포함된 부서가 없습니다.", "لا توجد أقسام في هذا التشغيل."],
    },
    runStatus: { no_bill_run: ["No chargeback run", "내부 비용 청구 실행 없음", "لا يوجد تشغيل تحميل داخلي للتكاليف"] },
    noRunTitle: ["No chargeback run for {period}", "{period} 내부 비용 청구 실행이 없습니다", "لا يوجد تشغيل تحميل داخلي للتكاليف لشهر {period}"],
    flowLabel: ["Chargeback run steps", "내부 비용 청구 실행 단계", "خطوات تشغيل التحميل الداخلي للتكاليف"],
    history: { "closing.targets_add": ["Added departments to closing", "마감에 부서 추가", "أضاف أقسامًا إلى الإقفال"] },
  },
  group: {
    h: {
      basisNote: said([
        "Charge is the calculated charge of each group company. Cost is the cost that went into those calculations, on the basis named beside it.",
        "청구 금액은 계열사별로 계산된 금액입니다. 비용은 그 계산에 들어간 비용이며, 옆에 적힌 기준을 따릅니다.",
        "الرسوم هي المبالغ المحتسبة لكل شركة في المجموعة. التكلفة هي ما دخل في تلك الحسابات، على الأساس المذكور بجانبها.",
      ]),
      customers: counted("1 group company in this bill run", ["{n} group companies in this bill run", "이 청구 실행의 계열사 {n}곳", "شركات المجموعة في هذا التشغيل: {n}"]),
      notCalculated: counted("1 group company not calculated", ["{n} group companies not calculated", "계산되지 않은 계열사 {n}곳", "شركات مجموعة لم تُحتسب: {n}"]),
      held: counted("1 group company on hold", ["{n} group companies on hold", "보류된 계열사 {n}곳", "شركات مجموعة محتجَزة: {n}"]),
      waived: counted("1 group company waived", ["{n} group companies waived", "면제된 계열사 {n}곳", "شركات مجموعة مُعفاة: {n}"]),
      allCalculated: said(["Every group company in this bill run is calculated.", "이 청구 실행의 모든 계열사가 계산되었습니다.", "كل شركات المجموعة في هذا التشغيل محتسبة."]),
      notCalculatedNote: said([
        "Group companies not calculated add nothing to the charge; their charge is unknown, not zero.",
        "계산되지 않은 계열사는 청구 금액에 더해지지 않습니다. 0이 아니라 알 수 없는 금액입니다.",
        "لا تُضاف شركات المجموعة غير المحتسبة إلى الرسوم؛ رسومها غير معروفة وليست صفرًا.",
      ]),
    },
    refusal: {
      no_customers: ["The month cannot close: no group companies are in this bill run. Add group companies in Closing first.", "계열사가 없어 마감할 수 없습니다. 먼저 마감 관리에서 계열사를 추가하세요.", "لا يمكن الإقفال: لا توجد شركات مجموعة في هذا التشغيل. أضف شركات المجموعة أولًا في إدارة الإقفال."],
      customer_held: ["The month cannot close: a group company is on hold. Release or waive that group company in Closing first.", "보류된 계열사가 있어 마감할 수 없습니다. 먼저 마감 관리에서 그 계열사를 보류 해제하거나 면제하세요.", "لا يمكن الإقفال: توجد شركة محتجَزة. أفرِج عنها أو أعفِها أولًا في إدارة الإقفال."],
      not_ready: ["The month cannot close yet: every group company needs an approved charge recorded in closing, or a waiver.", "아직 마감할 수 없습니다. 모든 계열사의 청구 승인이 마감에 기록되었거나 면제되어야 합니다.", "لا يمكن الإقفال بعد: يجب أن يكون لكل شركة في المجموعة اعتماد رسوم مسجّل في الإقفال أو إعفاء."],
    },
    blocker: {
      no_customers_in_scope: ["No group companies are in this bill run.", "이 청구 실행에 포함된 계열사가 없습니다.", "لا توجد شركات مجموعة في تشغيل الفوترة هذا."],
    },
    history: { "closing.targets_add": ["Added group companies to closing", "마감에 계열사 추가", "أضاف شركات مجموعة إلى الإقفال"] },
  },
};

export function homeCopy(mode: OperatingProfile) {
  const w = mode === "msp" ? undefined : modeWords[mode];
  const own = (v: Tr | undefined, l: Locale) => (v ? pick(l, v) : undefined);
  return {
    h: w ? { ...h, ...w.h } : h,
    anchorLabel: (l: Locale, a: Anchor) => own(w?.anchor?.[a], l) ?? anchorLabel(l, a),
    sourceLabel: (l: Locale, s: PeriodSource) => own(w?.source?.[s], l) ?? sourceLabel(l, s),
    notApplicableLabel: (l: Locale, code: string, period: string) => (w?.notApplicable?.[code] ? fill(pick(l, w.notApplicable[code]), { period }) : notApplicableLabel(l, code, period)),
    changeAbsent: (l: Locale, code: string, values: Record<string, string>) => (w?.changeAbsent?.[code] ? fill(pick(l, w.changeAbsent[code]), values) : changeAbsent(l, code, values)),
    actionCount: (l: Locale, k: ActionKind, n: number) => actionCount(l, k, n, mode),
    actionNoun: (l: Locale, k: ActionKind) => actionNoun(l, k, mode),
    actionNone: (l: Locale, k: ActionKind) => actionNone(l, k, mode),
    scopeNote: (l: Locale) => scopeNote(l, mode),
    refusalText: (l: Locale, code: string) => own(w?.refusal[code], l) ?? refusalText(l, code),
    blockerText: (l: Locale, code: string) => own(w?.blocker[code], l) ?? blockerText(l, code),
    runStatusLabel: (l: Locale, s: string) => own(w?.runStatus?.[s], l) ?? runStatusLabel(l, s),
    noRunTitle: (l: Locale) => own(w?.noRunTitle, l) ?? runCopy.noRunTitle(l),
    flowLabel: (l: Locale) => own(w?.flowLabel, l) ?? runCopy.flowLabel(l),
    actionLabel: (l: Locale, command: string) => own(w?.history[command], l) ?? actionLabel(l, command),
  };
}
export type HomeCopy = ReturnType<typeof homeCopy>;
export const useHomeCopy = () => homeCopy(useOperatingMode().profile);
