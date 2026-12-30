import type { Locale } from "../../../../shared/types";
import type { InterimEntry } from "../../../../app/interim-panels";
import { rowStatusLabel } from "../../../calculation/pages/billing-runs/runs-copy";
import type { Tab } from "./hub-model";
import type { OperatingProfile } from "../../../../service/api";
import { useOperatingMode } from "../../../../service/context";

type Tr = [string, string, string];
export const pick = (l: Locale, v: Tr) => (l === "ko" ? v[1] : l === "ar" ? v[2] : v[0]);
const isolated = (v: string) => (/\d[-:]\d/.test(v) && /^[0-9A-Za-z:.+ %–-]+$/.test(v) ? "⁦" + v.replace(/-/g, "‑") + "⁩" : v);
export const fill = (s: string, values: Record<string, string | number>) => s.replace(/\{(\w+)\}/g, (_, k: string) => isolated(String(values[k] ?? "")));
const known = (table: Record<string, Tr>, fallback: Tr) => (l: Locale, key: string) => pick(l, table[key] ?? fallback);

const text = {
  uncalculated: ["Not calculated", "계산 전", "غير محتسب"],
  unknownCharge: ["Uncalculated amounts are unknown, not zero.", "계산 전인 금액은 아직 알 수 없으며 0으로 집계하지 않습니다.", "المبالغ التي لم تُحتسب بعد غير معروفة وليست صفرًا."],
  pageLabel: ["Customers", "고객", "العملاء"],
  addCustomer: ["Add customer", "고객 추가", "إضافة عميل"],
  scopeLabel: ["Customer list scope", "고객 목록 범위", "نطاق قائمة العملاء"],
  month: ["Month", "월", "الشهر"],
  defaultMonth: ["Default ({period})", "기본값({period})", "الافتراضي ({period})"],
  shownBecause: ["Showing {period}: {source}", "{period} 표시: {source}", "يُعرض {period}: {source}"],
  search: ["Search customers", "고객 검색", "البحث في العملاء"],
  searchHint: ["Name or ID", "이름 또는 ID", "الاسم أو المعرّف"],
  searchButton: ["Search", "검색", "بحث"],
  clearSearch: ["Clear search", "검색 지우기", "مسح البحث"],
  show: ["Show", "표시", "عرض"],
  typeDefault: ["Default list", "기본 목록", "القائمة الافتراضية"],
  typeAll: ["All types", "모든 유형", "كل الأنواع"],
  refresh: ["Refresh", "새로 고침", "تحديث"],
  tableLabel: ["Customers", "고객 목록", "قائمة العملاء"],
  colName: ["Name", "이름", "الاسم"],
  colType: ["Type", "유형", "النوع"],
  colAccounts: ["Accounts", "계정", "الحسابات"],
  colCharge: ["Charge, {period}", "{period} 청구 금액", "رسوم {period}"],
  colChange: ["Change from last month", "전월 대비", "التغيّر عن الشهر السابق"],
  colStatus: ["Status in the bill run", "청구 실행 상태", "الحالة في تشغيل الفوترة"],
  colInquiries: ["Open inquiries", "열린 문의", "الاستفسارات المفتوحة"],
  colNext: ["Next action", "다음 작업", "الإجراء التالي"],
  accountsOf: ["{charged} of {total} charged", "{total}개 중 {charged}개 청구", "{charged} من {total} مفروض عليها رسوم"],
  accountsUnknown: ["{n} unknown", "{n}개 확인 불가", "غير معروف: {n}"],
  accountsMore: ["more may exist", "더 있을 수 있음", "قد يوجد المزيد"],
  noAccounts: ["No accounts found", "찾은 계정 없음", "لم يُعثر على حسابات"],
  moneyWithheld: ["Not shown: needs the bill-run read right", "표시 안 함: 청구 실행 조회 권한 필요", "غير معروض: يتطلب صلاحية قراءة تشغيل الفوترة"],
  waivedLine: ["Waived {amount}", "면제 {amount}", "مُعفى {amount}"],
  notAvailableYet: ["Not available yet", "아직 제공되지 않음", "غير متاح بعد"],
  noNext: ["Nothing to do", "할 일 없음", "لا شيء مطلوب"],
  shownOf: ["{n} of {matched} shown", "{matched}곳 중 {n}곳 표시", "معروض {n} من {matched}"],
  shownEnd: ["{n} shown; end of list", "{n}곳 표시, 목록 끝", "معروض: {n}؛ نهاية القائمة"],
  moreRows: ["Show more customers", "고객 더 보기", "عرض مزيد من العملاء"],
  moreFailed: ["More customers could not be loaded. Try again.", "고객을 더 불러오지 못했습니다. 다시 시도하세요.", "تعذّر تحميل مزيد من العملاء. حاول مجددًا."],
  noRows: ["No customers are in this list.", "이 목록에 고객이 없습니다.", "لا يوجد عملاء في هذه القائمة."],
  noMatch: ["No customers match “{q}”.", "“{q}”와 일치하는 고객이 없습니다.", "لا يوجد عملاء يطابقون “{q}”."],
  scanStopped: ["Account counts stopped after {n} records, so they may be incomplete.", "계정 수는 {n}건에서 멈춰 완전하지 않을 수 있습니다.", "توقف عدّ الحسابات بعد {n} سجل، لذا قد يكون غير مكتمل."],
  loading: ["Loading customers…", "고객을 불러오는 중…", "جارٍ تحميل العملاء…"],
  loadingOne: ["Loading the customer…", "고객 정보를 불러오는 중…", "جارٍ تحميل بيانات العميل…"],
  failedTitle: ["Customers could not be loaded", "고객 정보를 불러오지 못했습니다", "تعذّر تحميل العملاء"],
  failedText: ["Amounts are unknown, not zero. Try again.", "금액은 0이 아니라 알 수 없는 상태입니다. 다시 시도하세요.", "المبالغ غير معروفة وليست صفرًا. حاول مجددًا."],
  retry: ["Try again", "다시 시도", "إعادة المحاولة"],
  missingTitle: ["This customer was not found", "이 고객을 찾을 수 없습니다", "لم يُعثر على هذا العميل"],
  missingText: ["It may not exist in this workspace. Go back to the customer list.", "이 작업 공간에 없는 고객일 수 있습니다. 고객 목록으로 돌아가세요.", "قد لا يكون موجودًا في مساحة العمل هذه. ارجع إلى قائمة العملاء."],
  back: ["Back to customers", "고객 목록으로", "العودة إلى العملاء"],
  openFull: ["Open the customer page", "고객 화면 열기", "فتح صفحة العميل"],
  closePane: ["Close", "닫기", "إغلاق"],
  closePaneLabel: ["Close the customer summary", "고객 요약 닫기", "إغلاق ملخص العميل"],
  legalEntity: ["Legal entity", "법인", "الكيان القانوني"],
  parent: ["Parent", "상위 조직", "الجهة الأم"],
  billingProfile: ["Billing profile", "청구 프로필", "ملف الفوترة"],
  issuerBuyerPayer: ["Issuer → buyer → payer", "발행자 → 구매자 → 지급자", "المُصدِر ← المشتري ← الدافع"],
  currency: ["Currency", "통화", "العملة"],
  noProfile: ["No billing profile yet", "청구 프로필 없음", "لا يوجد ملف فوترة بعد"],
  payerNotSet: ["payer not set", "지급자 미지정", "الدافع غير محدد"],
  tabsLabel: ["Customer sections", "고객 정보 구분", "أقسام العميل"],
  money: ["Money for {period}", "{period} 금액", "مبالغ {period}"],
  charge: ["Charge", "청구 금액", "الرسوم"],
  costOf: ["Cost ({basis})", "비용({basis})", "التكلفة ({basis})"],
  margin: ["Margin", "마진", "الهامش"],
  marginPercent: ["Margin %", "마진율", "نسبة الهامش"],
  versus: ["{change} from last month ({previous})", "전월 대비 {change}(전월 {previous})", "{change} عن الشهر السابق ({previous})"],
  marginDifferent: ["Different currencies, no recorded conversion", "통화가 다르고 기록된 환산이 없음", "عملات مختلفة دون تحويل مسجّل"],
  noPercent: ["No percentage", "비율 없음", "لا نسبة"],
  previousNotFinal: ["Last month's figure was not final.", "전월 금액은 확정되지 않은 값이었습니다.", "لم يكن رقم الشهر السابق نهائيًا."],
  runHeading: ["Bill run", "청구 실행", "تشغيل الفوترة"],
  runLine: ["Status in the {period} bill run", "{period} 청구 실행 상태", "الحالة في تشغيل فوترة {period}"],
  customerStatus: ["This customer", "이 고객", "هذا العميل"],
  runOpen: ["Open the {period} bill run", "{period} 청구 실행 열기", "فتح تشغيل فوترة {period}"],
  contractCol: ["Contract", "계약", "العقد"],
  blockersCol: ["Blockers", "차단 사유", "أسباب المنع"],
  noBlockers: ["None", "없음", "لا يوجد"],
  nextHeading: ["Next action", "다음 작업", "الإجراء التالي"],
  nothingNext: ["Nothing to do for this customer in this month.", "이번 달 이 고객에게 할 일이 없습니다.", "لا شيء مطلوب لهذا العميل في هذا الشهر."],
  contractHeading: ["Contract", "계약", "العقد"],
  contractState: ["State", "상태", "الحالة"],
  start: ["Start", "시작일", "البداية"],
  end: ["End", "종료일", "النهاية"],
  noEnd: ["No end date", "종료일 없음", "لا تاريخ انتهاء"],
  cycle: ["Billing cycle", "청구 주기", "دورة الفوترة"],
  terms: ["Terms", "조건", "الشروط"],
  termsLine: ["Revision {revision}; components: {components}, billed by the seller: {billable}", "개정 {revision}, 구성 요소 {components}개, 판매자 청구 {billable}개", "المراجعة {revision}؛ المكوّنات: {components}، يفوترها البائع: {billable}"],
  paymentTerms: ["Payment terms", "납부 조건", "شروط الدفع"],
  openContract: ["Open in Contracts", "계약에서 열기", "فتح في العقود"],
  noContract: ["No contract yet.", "아직 계약이 없습니다.", "لا يوجد عقد بعد."],
  startContract: ["Start a contract in Contracts", "계약에서 계약 시작", "بدء عقد في العقود"],
  pricingHeading: ["Pricing", "요금", "التسعير"],
  appliedRule: ["Applied rule", "적용 규칙", "القاعدة المطبّقة"],
  ruleLine: ["{policy}, version {version}", "{policy}, 버전 {version}", "{policy}، الإصدار {version}"],
  rounding: ["Rounding", "반올림", "التقريب"],
  costBasis: ["Cost basis", "비용 기준", "أساس التكلفة"],
  layerOrder: ["Layer order", "적용 순서", "ترتيب الطبقات"],
  forContract: ["For contract {contract}", "계약 {contract}", "للعقد {contract}"],
  openPricing: ["Open in Rates and pricing", "요율·요금에서 열기", "فتح في الأسعار والتسعير"],
  pricingOmitted: ["Pricing is not shown: it needs the cost-view right.", "요금 정보는 표시하지 않습니다. 비용 조회 권한이 필요합니다.", "لا يُعرض التسعير: يتطلب صلاحية عرض التكلفة."],
  noPricing: ["No charge is calculated yet, so no pricing has been applied.", "아직 계산된 청구가 없어 적용된 요금이 없습니다.", "لم تُحتسب رسوم بعد، لذا لم يُطبَّق تسعير."],
  colProvider: ["Provider", "공급사", "المزوّد"],
  colAccount: ["Account", "계정", "الحساب"],
  colAttribution: ["Assigned", "귀속 기간", "فترة الإسناد"],
  colData: ["Data per month", "월별 데이터", "البيانات حسب الشهر"],
  colCharged: ["Charged", "청구 여부", "مفروض عليه رسوم"],
  attributionLine: ["{from} to {until}, via {via}", "{from}~{until}, {via} 경유", "{from} إلى {until}، عبر {via}"],
  now: ["now", "현재", "الآن"],
  directLink: ["No assignment; found in a charge link or calculation", "귀속 없음, 청구 연결 또는 계산에서 확인됨", "لا إسناد؛ وُجد في رابط رسوم أو احتساب"],
  notInPeriod: ["Not assigned in {period}", "{period}에 귀속되지 않음", "غير مُسند في {period}"],
  dataWithheld: ["Not shown: needs the data read right", "표시 안 함: 데이터 조회 권한 필요", "غير معروض: يتطلب صلاحية قراءة البيانات"],
  noAccountRows: ["No accounts are assigned to this customer.", "이 고객에게 귀속된 계정이 없습니다.", "لا توجد حسابات مُسندة إلى هذا العميل."],
  accountsTruncated: ["Showing the first 100 accounts; more may exist.", "처음 100개 계정만 표시합니다. 더 있을 수 있습니다.", "تُعرض أول 100 حساب؛ قد يوجد المزيد."],
  accountsWithheld: ["Accounts are not shown: they need the bill-run read right.", "계정은 표시하지 않습니다. 청구 실행 조회 권한이 필요합니다.", "لا تُعرض الحسابات: تتطلب صلاحية قراءة تشغيل الفوترة."],
  colMonth: ["Month", "월", "الشهر"],
  colCostMargin: ["Cost and margin", "비용·마진", "التكلفة والهامش"],
  colExplain: ["Charge explanation", "청구 금액 설명", "شرح الرسوم"],
  explain: ["Explain {contract}", "{contract} 설명", "شرح {contract}"],
  closedTag: ["Closed", "마감됨", "مُقفَل"],
  noCharges: ["No bill runs include this customer yet.", "이 고객이 포함된 청구 실행이 아직 없습니다.", "لا يوجد تشغيل فوترة يشمل هذا العميل بعد."],
  chargesTruncated: ["Showing the 12 newest months.", "최근 12개월만 표시합니다.", "تُعرض أحدث 12 شهرًا."],
  chargesWithheld: ["Monthly charges are not shown: they need the bill-run read right.", "월별 청구는 표시하지 않습니다. 청구 실행 조회 권한이 필요합니다.", "لا تُعرض الرسوم الشهرية: تتطلب صلاحية قراءة تشغيل الفوترة."],
  colRequest: ["Request", "요청", "الطلب"],
  colKind: ["Kind", "종류", "النوع"],
  colAmount: ["Amount", "금액", "المبلغ"],
  openApproval: ["Open in Approvals", "승인에서 열기", "فتح في الاعتمادات"],
  noApprovals: ["No approval requests for this customer.", "이 고객의 승인 요청이 없습니다.", "لا توجد طلبات اعتماد لهذا العميل."],
  approvalsWithheld: ["Approvals are not shown: they need the approval view right.", "승인은 표시하지 않습니다. 승인 조회 권한이 필요합니다.", "لا تُعرض الاعتمادات: تتطلب صلاحية عرض الاعتمادات."],
  approvalsScope: ["Charge approvals of this customer's contracts. Other approval kinds are in Approvals.", "이 고객 계약의 청구 승인입니다. 다른 종류의 승인은 승인 화면에 있습니다.", "اعتمادات الرسوم لعقود هذا العميل. أنواع الاعتماد الأخرى في الاعتمادات."],
  reasonLine: ["Reason: {reason}", "사유: {reason}", "السبب: {reason}"],
  withheldNote: ["Not shown: charge and account figures need the bill-run read right.", "표시 안 함: 청구 금액과 계정 수치는 청구 실행 조회 권한이 필요합니다.", "غير معروض: تتطلب أرقام الرسوم والحسابات صلاحية قراءة تشغيل الفوترة."],
  notShown: ["Not shown", "표시 안 함", "غير معروض"],
  inquiriesNote: ["Select a customer to review inquiries by month.", "고객을 선택하면 월별 문의를 확인할 수 있습니다.", "اختر عميلاً لمراجعة الاستفسارات حسب الشهر."],
  sortedNote: ["Customers that need action come first, then by name.", "처리가 필요한 고객을 먼저, 그다음 이름순으로 표시합니다.", "يظهر العملاء الذين يحتاجون إلى إجراء أولًا، ثم حسب الاسم."],
  sortedPartial: ["The order covers the {n} customers loaded so far; show more to include the rest.", "지금까지 불러온 고객 {n}곳 안에서 정렬했습니다. 나머지를 포함하려면 더 보기를 누르세요.", "يشمل الترتيب {n} عميلًا محمّلًا حتى الآن؛ اعرض المزيد لتضمين البقية."],
  colApprovalStatus: ["Approval status", "승인 상태", "حالة الاعتماد"],
  providerNotRecorded: ["Not recorded", "기록되지 않음", "غير مسجّل"],
  runStatusShort: ["Status", "상태", "الحالة"],
  readOnly: ["Read only", "조회 전용", "للقراءة فقط"],
} satisfies Record<string, Tr>;

export type Key = keyof typeof text;
export const t = (l: Locale, key: Key, values?: Record<string, string | number>) => (values ? fill(pick(l, text[key]), values) : pick(l, text[key]));
export const raw = (l: Locale, key: Key) => pick(l, text[key]);

export const typeLabel = known({
  external_customer: ["External customer", "외부 고객", "عميل خارجي"],
  group_entity: ["Group company", "그룹 계열사", "شركة ضمن المجموعة"],
  internal_unit: ["Internal unit", "내부 조직", "وحدة داخلية"],
}, ["Other party", "기타 당사자", "طرف آخر"]);

const statusExtra: Record<string, Tr> = {
  not_in_run: ["Not in the bill run", "청구 실행에 없음", "ليس في تشغيل الفوترة"],
  no_bill_run: ["No bill run", "청구 실행 없음", "لا يوجد تشغيل فوترة"],
};
export const statusLabel = (l: Locale, s: string) => (statusExtra[s] ? pick(l, statusExtra[s]) : rowStatusLabel(l, s));

export const chargeAbsentText = known({
  adjustment_blocked: ["Pending adjustment review", "조정 검토 필요", "بانتظار مراجعة التسويات"],
  no_bill_run: ["No bill run for this month", "이번 달 청구 실행 없음", "لا يوجد تشغيل فوترة لهذا الشهر"],
  not_in_run: ["Not in this month's bill run", "이번 달 청구 실행에 없음", "ليس في تشغيل فوترة هذا الشهر"],
  not_calculated: ["Not calculated yet (unknown, not zero)", "아직 계산되지 않음(0이 아니라 알 수 없음)", "لم يُحتسب بعد (غير معروف وليس صفرًا)"],
  waived: ["Waived", "면제됨", "مُعفى"],
}, ["Not available", "알 수 없음", "غير متاح"]);

export const partialText = known({
  not_calculated: ["Not final: some charges are not calculated yet", "확정 아님: 아직 계산되지 않은 청구가 있음", "غير نهائي: بعض الرسوم لم تُحتسب بعد"],
  held: ["Not final: includes a charge on hold", "확정 아님: 보류된 청구 포함", "غير نهائي: يتضمن رسومًا محتجَزة"],
}, ["Not final", "확정 아님", "غير نهائي"]);

export const changeAbsentText = known({
  adjustment_blocked: ["Pending adjustment review", "조정 검토 필요", "بانتظار مراجعة التسويات"],
  no_previous_run: ["No previous bill run to compare", "비교할 이전 청구 실행 없음", "لا يوجد تشغيل فوترة سابق للمقارنة"],
  not_in_previous_run: ["Not in last month's bill run", "전월 청구 실행에 없음", "ليس في تشغيل فوترة الشهر السابق"],
  previous_not_calculated: ["Last month is not calculated; no comparison", "전월이 계산되지 않아 비교할 수 없음", "الشهر السابق غير محتسب؛ لا مقارنة"],
  not_in_previous_period: ["New this month in this currency", "이 통화로는 이번 달 신규", "جديد هذا الشهر بهذه العملة"],
  not_in_current_period: ["Not charged this month in this currency", "이 통화로는 이번 달 청구 없음", "لا رسوم هذا الشهر بهذه العملة"],
  waived: ["Waived; no comparison", "면제되어 비교하지 않음", "مُعفى؛ لا مقارنة"],
}, ["No comparison", "비교 불가", "لا مقارنة"]);

const nextText: Record<string, Tr> = {
  start_contract: ["Start a contract", "계약 시작", "بدء عقد"],
  add_to_bill_run: ["Add to the {period} bill run", "{period} 청구 실행에 추가", "إضافة إلى تشغيل فوترة {period}"],
  release_hold: ["Release the hold", "보류 해제", "رفع الاحتجاز"],
  calculate_charge: ["Calculate the charge", "청구 금액 계산", "احتساب الرسوم"],
  request_approval: ["Request approval", "승인 요청", "طلب الاعتماد"],
  decide_approval: ["Decide the approval", "승인 결정", "البتّ في الاعتماد"],
  record_closing_approval: ["Record the approval in closing", "마감에 승인 기록", "تسجيل الاعتماد في الإقفال"],
};
export const nextLabel = (l: Locale, code: string, period: string) => fill(pick(l, nextText[code] ?? ["Open", "열기", "فتح"]), { period });

export const chargedLabel = known({
  yes: ["Yes", "예", "نعم"],
  no: ["No", "아니요", "لا"],
  unknown: ["Unknown", "확인 불가", "غير معروف"],
}, ["Unknown", "확인 불가", "غير معروف"]);

export const chargedReason = known({
  current_candidate: ["In the current calculation", "현재 계산에 포함됨", "ضمن الاحتساب الحالي"],
  not_attributed_in_period: ["Not assigned to this customer during the month", "이번 달에는 이 고객에게 귀속되지 않음", "غير مُسند إلى هذا العميل خلال الشهر"],
  candidate_account_not_recorded: ["The calculation did not record its accounts", "계산에 계정이 기록되지 않음", "لم يسجّل الاحتساب حساباته"],
  changed_after_calculation: ["Changed after the charge was calculated", "청구 금액을 계산한 뒤 바뀜", "تغيّر بعد احتساب الرسوم"],
  charge_links_unavailable: ["Charge links could not be read", "청구 연결을 읽지 못함", "تعذّرت قراءة روابط الرسوم"],
  linked_not_calculated: ["Set up for charging, but not calculated yet", "청구 연결은 있지만 아직 계산되지 않음", "مُعدّ للرسوم لكن لم يُحتسب بعد"],
  no_charge_link: ["Not set up for charging", "청구 연결 없음", "غير مُعدّ لفرض الرسوم"],
}, ["Reason not reported", "사유 미보고", "لم يُبلَّغ عن السبب"]);

export const dataLabel = known({
  received: ["Received", "수신됨", "مستلمة"],
  not_received: ["Not received", "수신 안 됨", "غير مستلمة"],
  unknown: ["Unknown", "확인 불가", "غير معروف"],
}, ["Unknown", "확인 불가", "غير معروف"]);

export const contractStateLabel = known({
  active: ["Active", "유효", "ساري"],
  suspended: ["Suspended", "중지됨", "معلّق"],
  not_started: ["Not started", "시작 전", "لم يبدأ"],
  ended: ["Ended", "종료됨", "منتهٍ"],
  terminated: ["Ended", "종료됨", "منتهٍ"],
}, ["Other state", "기타 상태", "حالة أخرى"]);

export const cycleLabel = known({
  monthly: ["Monthly", "매월", "شهريًا"],
  quarterly: ["Quarterly", "분기", "ربع سنوي"],
  yearly: ["Yearly", "매년", "سنويًا"],
}, ["Recorded cycle", "기록된 주기", "الدورة المسجّلة"]);

export const approvalStatusLabel = known({
  pending: ["Waiting for a decision", "결정 대기", "بانتظار القرار"],
  approved: ["Approved", "승인됨", "معتمد"],
  rejected: ["Rejected", "반려됨", "مرفوض"],
  withdrawn: ["Withdrawn", "철회됨", "مسحوب"],
  expired: ["Expired", "만료됨", "منتهي الصلاحية"],
}, ["Other status", "기타 상태", "حالة أخرى"]);

export const approvalKindLabel = known({
  billing_result: ["Charge", "청구 금액", "الرسوم"],
}, ["Other request", "기타 요청", "طلب آخر"]);

export const pathLabel = known({
  external_invoice: ["Invoice", "청구서", "فاتورة"],
  internal_chargeback: ["Internal chargeback", "내부 비용 청구", "تحميل داخلي للتكاليف"],
}, ["Recorded path", "기록된 경로", "المسار المسجّل"]);

export const roundingLabel = known({
  half_even: ["Half to even", "짝수 반올림", "التقريب إلى الزوجي"],
  half_up: ["Half up", "반올림", "التقريب لأعلى عند النصف"],
}, ["Recorded rule", "기록된 규칙", "القاعدة المسجّلة"]);

export const unavailableReason = known({
  cases_not_wired: ["Inquiries are not connected in this build yet.", "이 빌드에서는 아직 문의가 연결되지 않았습니다.", "الاستفسارات غير موصولة في هذا الإصدار بعد."],
  issuance_not_wired: ["Invoices are not connected in this build yet.", "이 빌드에서는 아직 청구서가 연결되지 않았습니다.", "الفواتير غير موصولة في هذا الإصدار بعد."],
  issuance_payment_terms_not_wired: ["Payment terms come with invoices, which are not connected yet.", "납부 조건은 청구서와 함께 제공되며 아직 연결되지 않았습니다.", "تأتي شروط الدفع مع الفواتير، وهي غير موصولة بعد."],
  contract_unreadable: ["The contract could not be read.", "계약을 읽지 못했습니다.", "تعذّرت قراءة العقد."],
}, ["Not available in this build yet.", "이 빌드에서는 아직 제공되지 않습니다.", "غير متاح في هذا الإصدار بعد."]);

const tabText: Record<Tab, Tr> = {
  summary: ["Summary", "요약", "الملخص"],
  accounts: ["Accounts", "계정", "الحسابات"],
  charges: ["Charges", "월별 청구", "الرسوم"],
  approvals: ["Approvals", "승인", "الاعتمادات"],
  invoices: ["Invoices", "청구서", "الفواتير"],
  inquiries: ["Inquiries", "문의", "الاستفسارات"],
};
export const tabLabel = (l: Locale, tab: Tab) => pick(l, tabText[tab]);

export const interimTabs: Record<"invoices" | "inquiries", InterimEntry> = {
  invoices: {
    screen: "O04",
    tab: "invoices",
    step: "S7.1b",
    purpose: [
      "이 탭에서는 이 고객의 청구서와 정정 내역을 보여 줄 예정입니다.",
      "This tab will show this customer's invoices and corrections.",
      "سيعرض هذا التبويب فواتير هذا العميل وتصحيحاتها.",
    ],
    meanwhile: "B08",
    meanwhileText: [
      "그동안 {link}에서 월별 청구 금액을 검토하세요.",
      "Meanwhile, review monthly charges in {link}.",
      "في الأثناء، راجع الرسوم الشهرية في {link}.",
    ],
  },
  inquiries: {
    screen: "O04",
    tab: "inquiries",
    step: "S7.3b",
    purpose: [
      "이 탭에서는 이 고객의 문의와 크레딧을 보여 줄 예정입니다.",
      "This tab will show this customer's inquiries and credits.",
      "سيعرض هذا التبويب استفسارات هذا العميل وأرصدته الدائنة.",
    ],
    meanwhile: "B09",
    meanwhileView: "pending",
    meanwhileText: [
      "그동안 {link}에서 이 고객의 승인 요청을 확인하세요.",
      "Meanwhile, check this customer's approval requests in {link}.",
      "في الأثناء، تحقّق من طلبات اعتماد هذا العميل في {link}.",
    ],
  },
};

type Mode = Exclude<OperatingProfile, "msp">;
type Tables = "status" | "chargeAbsent" | "changeAbsent" | "next" | "charged" | "tab";
const nounText: Record<Mode, Partial<Record<Key, Tr>>> = {
  single_enterprise: {
    pageLabel: ["Departments", "부서", "الأقسام"],
    addCustomer: ["Add department", "부서 추가", "إضافة قسم"],
    scopeLabel: ["Department list scope", "부서 목록 범위", "نطاق قائمة الأقسام"],
    search: ["Search departments", "부서 검색", "البحث في الأقسام"],
    tableLabel: ["Departments", "부서 목록", "قائمة الأقسام"],
    colStatus: ["Status in the chargeback run", "내부 비용 청구 실행 상태", "الحالة في تشغيل التحميل الداخلي للتكاليف"],
    moneyWithheld: ["Not shown: needs the chargeback-run read right", "표시 안 함: 내부 비용 청구 실행 조회 권한 필요", "غير معروض: يتطلب صلاحية قراءة تشغيل التحميل الداخلي للتكاليف"],
    moreRows: ["Show more departments", "부서 더 보기", "عرض مزيد من الأقسام"],
    moreFailed: ["More departments could not be loaded. Try again.", "부서를 더 불러오지 못했습니다. 다시 시도하세요.", "تعذّر تحميل مزيد من الأقسام. حاول مجددًا."],
    noRows: ["No departments are in this list.", "이 목록에 부서가 없습니다.", "لا توجد أقسام في هذه القائمة."],
    noMatch: ["No departments match “{q}”.", "“{q}”와 일치하는 부서가 없습니다.", "لا توجد أقسام تطابق “{q}”."],
    loading: ["Loading departments…", "부서를 불러오는 중…", "جارٍ تحميل الأقسام…"],
    loadingOne: ["Loading the department…", "부서 정보를 불러오는 중…", "جارٍ تحميل بيانات القسم…"],
    failedTitle: ["Departments could not be loaded", "부서 정보를 불러오지 못했습니다", "تعذّر تحميل الأقسام"],
    missingTitle: ["This department was not found", "이 부서를 찾을 수 없습니다", "لم يُعثر على هذا القسم"],
    missingText: ["It may not exist in this workspace. Go back to the department list.", "이 작업 공간에 없는 부서일 수 있습니다. 부서 목록으로 돌아가세요.", "قد لا يكون موجودًا في مساحة العمل هذه. ارجع إلى قائمة الأقسام."],
    back: ["Back to departments", "부서 목록으로", "العودة إلى الأقسام"],
    openFull: ["Open the department page", "부서 화면 열기", "فتح صفحة القسم"],
    closePaneLabel: ["Close the department summary", "부서 요약 닫기", "إغلاق ملخص القسم"],
    tabsLabel: ["Department sections", "부서 정보 구분", "أجزاء صفحة القسم"],
    runHeading: ["Chargeback run", "내부 비용 청구 실행", "تشغيل التحميل الداخلي للتكاليف"],
    runLine: ["Status in the {period} chargeback run", "{period} 내부 비용 청구 실행 상태", "الحالة في تشغيل التحميل الداخلي للتكاليف لشهر {period}"],
    customerStatus: ["This department", "이 부서", "هذا القسم"],
    runOpen: ["Open the {period} chargeback run", "{period} 내부 비용 청구 실행 열기", "فتح تشغيل التحميل الداخلي للتكاليف لشهر {period}"],
    nothingNext: ["Nothing to do for this department in this month.", "이번 달 이 부서에 할 일이 없습니다.", "لا شيء مطلوب لهذا القسم في هذا الشهر."],
    noAccountRows: ["No accounts are assigned to this department.", "이 부서에 귀속된 계정이 없습니다.", "لا توجد حسابات مُسندة إلى هذا القسم."],
    accountsWithheld: ["Accounts are not shown: they need the chargeback-run read right.", "계정은 표시하지 않습니다. 내부 비용 청구 실행 조회 권한이 필요합니다.", "لا تُعرض الحسابات: تتطلب صلاحية قراءة تشغيل التحميل الداخلي للتكاليف."],
    noCharges: ["No chargeback runs include this department yet.", "이 부서가 포함된 내부 비용 청구 실행이 아직 없습니다.", "لا يوجد تشغيل تحميل داخلي للتكاليف يشمل هذا القسم بعد."],
    chargesWithheld: ["Monthly charges are not shown: they need the chargeback-run read right.", "월별 청구는 표시하지 않습니다. 내부 비용 청구 실행 조회 권한이 필요합니다.", "لا تُعرض الرسوم الشهرية: تتطلب صلاحية قراءة تشغيل التحميل الداخلي للتكاليف."],
    noApprovals: ["No approval requests for this department.", "이 부서의 승인 요청이 없습니다.", "لا توجد طلبات اعتماد لهذا القسم."],
    approvalsScope: ["Charge approvals of this department's contracts. Other approval kinds are in Approvals.", "이 부서 계약의 청구 승인입니다. 다른 종류의 승인은 승인 화면에 있습니다.", "اعتمادات الرسوم لعقود هذا القسم. أنواع الاعتماد الأخرى في الاعتمادات."],
    withheldNote: ["Not shown: charge and account figures need the chargeback-run read right.", "표시 안 함: 청구 금액과 계정 수치는 내부 비용 청구 실행 조회 권한이 필요합니다.", "غير معروض: تتطلب أرقام الرسوم والحسابات صلاحية قراءة تشغيل التحميل الداخلي للتكاليف."],
    inquiriesNote: ["Select a department to review inquiries by month.", "부서를 선택하면 월별 문의를 확인할 수 있습니다.", "اختر قسمًا لمراجعة الاستفسارات حسب الشهر."],
    sortedNote: ["Departments that need action come first, then by name.", "처리가 필요한 부서를 먼저, 그다음 이름순으로 표시합니다.", "تظهر الأقسام التي تحتاج إلى إجراء أولًا، ثم حسب الاسم."],
    sortedPartial: ["The order covers the {n} departments loaded so far; show more to include the rest.", "지금까지 불러온 부서 {n}곳 안에서 정렬했습니다. 나머지를 포함하려면 더 보기를 누르세요.", "يشمل الترتيب {n} من الأقسام المحمّلة حتى الآن؛ اعرض المزيد لتضمين البقية."],
  },
  group: {
    pageLabel: ["Group companies", "계열사", "شركات المجموعة"],
    addCustomer: ["Add group company", "계열사 추가", "إضافة شركة إلى المجموعة"],
    scopeLabel: ["Group company list scope", "계열사 목록 범위", "نطاق قائمة شركات المجموعة"],
    search: ["Search group companies", "계열사 검색", "البحث في شركات المجموعة"],
    tableLabel: ["Group companies", "계열사 목록", "قائمة شركات المجموعة"],
    moreRows: ["Show more group companies", "계열사 더 보기", "عرض مزيد من شركات المجموعة"],
    moreFailed: ["More group companies could not be loaded. Try again.", "계열사를 더 불러오지 못했습니다. 다시 시도하세요.", "تعذّر تحميل مزيد من شركات المجموعة. حاول مجددًا."],
    noRows: ["No group companies are in this list.", "이 목록에 계열사가 없습니다.", "لا توجد شركات مجموعة في هذه القائمة."],
    noMatch: ["No group companies match “{q}”.", "“{q}”와 일치하는 계열사가 없습니다.", "لا توجد شركات مجموعة تطابق “{q}”."],
    loading: ["Loading group companies…", "계열사를 불러오는 중…", "جارٍ تحميل شركات المجموعة…"],
    loadingOne: ["Loading the group company…", "계열사 정보를 불러오는 중…", "جارٍ تحميل بيانات الشركة…"],
    failedTitle: ["Group companies could not be loaded", "계열사 정보를 불러오지 못했습니다", "تعذّر تحميل شركات المجموعة"],
    missingTitle: ["This group company was not found", "이 계열사를 찾을 수 없습니다", "لم يُعثر على هذه الشركة"],
    missingText: ["It may not exist in this workspace. Go back to the group company list.", "이 작업 공간에 없는 계열사일 수 있습니다. 계열사 목록으로 돌아가세요.", "قد لا تكون موجودة في مساحة العمل هذه. ارجع إلى قائمة شركات المجموعة."],
    back: ["Back to group companies", "계열사 목록으로", "العودة إلى شركات المجموعة"],
    openFull: ["Open the group company page", "계열사 화면 열기", "فتح صفحة الشركة"],
    closePaneLabel: ["Close the group company summary", "계열사 요약 닫기", "إغلاق ملخص الشركة"],
    tabsLabel: ["Group company sections", "계열사 정보 구분", "أجزاء صفحة الشركة"],
    customerStatus: ["This group company", "이 계열사", "هذه الشركة"],
    nothingNext: ["Nothing to do for this group company in this month.", "이번 달 이 계열사에 할 일이 없습니다.", "لا شيء مطلوب لهذه الشركة في هذا الشهر."],
    noAccountRows: ["No accounts are assigned to this group company.", "이 계열사에 귀속된 계정이 없습니다.", "لا توجد حسابات مُسندة إلى هذه الشركة."],
    noCharges: ["No bill runs include this group company yet.", "이 계열사가 포함된 청구 실행이 아직 없습니다.", "لا يوجد تشغيل فوترة يشمل هذه الشركة بعد."],
    noApprovals: ["No approval requests for this group company.", "이 계열사의 승인 요청이 없습니다.", "لا توجد طلبات اعتماد لهذه الشركة."],
    approvalsScope: ["Charge approvals of this group company's contracts. Other approval kinds are in Approvals.", "이 계열사 계약의 청구 승인입니다. 다른 종류의 승인은 승인 화면에 있습니다.", "اعتمادات الرسوم لعقود هذه الشركة. أنواع الاعتماد الأخرى في الاعتمادات."],
    inquiriesNote: ["Select a group company to review inquiries by month.", "계열사를 선택하면 월별 문의를 확인할 수 있습니다.", "اختر شركة من المجموعة لمراجعة الاستفسارات حسب الشهر."],
    sortedNote: ["Group companies that need action come first, then by name.", "처리가 필요한 계열사를 먼저, 그다음 이름순으로 표시합니다.", "تظهر شركات المجموعة التي تحتاج إلى إجراء أولًا، ثم حسب الاسم."],
    sortedPartial: ["The order covers the {n} group companies loaded so far; show more to include the rest.", "지금까지 불러온 계열사 {n}곳 안에서 정렬했습니다. 나머지를 포함하려면 더 보기를 누르세요.", "يشمل الترتيب {n} من شركات المجموعة المحمّلة حتى الآن؛ اعرض المزيد لتضمين البقية."],
  },
};
const tableText: Record<Mode, Partial<Record<Tables, Record<string, Tr>>>> = {
  single_enterprise: {
    status: {
      not_in_run: ["Not in the chargeback run", "내부 비용 청구 실행에 없음", "ليس في تشغيل التحميل الداخلي للتكاليف"],
      no_bill_run: ["No chargeback run", "내부 비용 청구 실행 없음", "لا يوجد تشغيل تحميل داخلي للتكاليف"],
    },
    chargeAbsent: {
      no_bill_run: ["No chargeback run for this month", "이번 달 내부 비용 청구 실행 없음", "لا يوجد تشغيل تحميل داخلي للتكاليف لهذا الشهر"],
      not_in_run: ["Not in this month's chargeback run", "이번 달 내부 비용 청구 실행에 없음", "ليس في تشغيل التحميل الداخلي للتكاليف لهذا الشهر"],
    },
    changeAbsent: {
      no_previous_run: ["No previous chargeback run to compare", "비교할 이전 내부 비용 청구 실행 없음", "لا يوجد تشغيل تحميل داخلي سابق للمقارنة"],
      not_in_previous_run: ["Not in last month's chargeback run", "전월 내부 비용 청구 실행에 없음", "ليس في تشغيل التحميل الداخلي للشهر السابق"],
    },
    next: {
      add_to_bill_run: ["Add to the {period} chargeback run", "{period} 내부 비용 청구 실행에 추가", "إضافة إلى تشغيل التحميل الداخلي للتكاليف لشهر {period}"],
    },
    charged: {
      not_attributed_in_period: ["Not assigned to this department during the month", "이번 달에는 이 부서에 귀속되지 않음", "غير مُسند إلى هذا القسم خلال الشهر"],
    },
    tab: {
      invoices: ["Chargeback statements", "내부 비용 청구 명세서", "كشوف التحميل الداخلي للتكاليف"],
    },
  },
  group: {
    charged: {
      not_attributed_in_period: ["Not assigned to this group company during the month", "이번 달에는 이 계열사에 귀속되지 않음", "غير مُسند إلى هذه الشركة خلال الشهر"],
    },
  },
};
const interimText: Record<Mode, Record<"invoices" | "inquiries", { purpose: Tr; meanwhileText?: Tr }>> = {
  single_enterprise: {
    invoices: { purpose: ["This tab will show this department's chargeback statements and corrections.", "이 탭에서는 이 부서의 내부 비용 청구 명세서와 정정 내역을 보여 줄 예정입니다.", "سيعرض هذا التبويب كشوف التحميل الداخلي لهذا القسم وتصحيحاتها."] },
    inquiries: {
      purpose: ["This tab will show this department's inquiries and credits.", "이 탭에서는 이 부서의 문의와 크레딧을 보여 줄 예정입니다.", "سيعرض هذا التبويب استفسارات هذا القسم وأرصدته الدائنة."],
      meanwhileText: ["Meanwhile, check this department's approval requests in {link}.", "그동안 {link}에서 이 부서의 승인 요청을 확인하세요.", "في الأثناء، تحقّق من طلبات اعتماد هذا القسم في {link}."],
    },
  },
  group: {
    invoices: { purpose: ["This tab will show this group company's invoices, internal statements and corrections.", "이 탭에서는 이 계열사의 청구서·내부 명세서와 정정 내역을 보여 줄 예정입니다.", "سيعرض هذا التبويب فواتير هذه الشركة وكشوفها الداخلية وتصحيحاتها."] },
    inquiries: {
      purpose: ["This tab will show this group company's inquiries and credits.", "이 탭에서는 이 계열사의 문의와 크레딧을 보여 줄 예정입니다.", "سيعرض هذا التبويب استفسارات هذه الشركة وأرصدتها الدائنة."],
      meanwhileText: ["Meanwhile, check this group company's approval requests in {link}.", "그동안 {link}에서 이 계열사의 승인 요청을 확인하세요.", "في الأثناء، تحقّق من طلبات اعتماد هذه الشركة في {link}."],
    },
  },
};
const ko = ([en, k, ar]: Tr): Tr => [k, en, ar];

export function hubCopy(mode: OperatingProfile) {
  if (mode === "msp") return { t, raw, statusLabel, chargeAbsentText, changeAbsentText, nextLabel, chargedReason, tabLabel, interimTabs };
  const nouns = nounText[mode];
  const table = (name: Tables, code: string) => tableText[mode][name]?.[code];
  const word = (l: Locale, key: Key) => pick(l, nouns[key] ?? text[key]);
  const interim = (which: "invoices" | "inquiries"): InterimEntry => ({
    ...interimTabs[which],
    purpose: ko(interimText[mode][which].purpose),
    meanwhileText: interimText[mode][which].meanwhileText ? ko(interimText[mode][which].meanwhileText!) : interimTabs[which].meanwhileText,
  });
  return {
    t: (l: Locale, key: Key, values?: Record<string, string | number>) => (values ? fill(word(l, key), values) : word(l, key)),
    raw: word,
    statusLabel: (l: Locale, s: string) => { const v = table("status", s); return v ? pick(l, v) : statusLabel(l, s); },
    chargeAbsentText: (l: Locale, code: string) => { const v = table("chargeAbsent", code); return v ? pick(l, v) : chargeAbsentText(l, code); },
    changeAbsentText: (l: Locale, code: string) => { const v = table("changeAbsent", code); return v ? pick(l, v) : changeAbsentText(l, code); },
    nextLabel: (l: Locale, code: string, period: string) => { const v = table("next", code); return v ? fill(pick(l, v), { period }) : nextLabel(l, code, period); },
    chargedReason: (l: Locale, code: string) => { const v = table("charged", code); return v ? pick(l, v) : chargedReason(l, code); },
    tabLabel: (l: Locale, tab: Tab) => { const v = table("tab", tab); return v ? pick(l, v) : tabLabel(l, tab); },
    interimTabs: { invoices: interim("invoices"), inquiries: interim("inquiries") },
  };
}
export const useHubCopy = () => hubCopy(useOperatingMode().profile);
