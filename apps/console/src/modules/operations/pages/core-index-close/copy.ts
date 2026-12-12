import type { Locale } from "../../../../shared/types";

type Tr = [string, string, string];
export const pick = (l: Locale, v: Tr) => (l === "ko" ? v[1] : l === "ar" ? v[2] : v[0]);
const known = (table: Record<string, Tr>, fallback: Tr) => (l: Locale, key: string) => pick(l, table[key] ?? fallback);
export const fill = (s: string, values: Record<string, string | number>) => s.replace(/\{(\w+)\}/g, (_, k: string) => String(values[k] ?? ""));

export const stageLabel = known({
  approve: ["Charge approval", "청구 승인", "اعتماد الرسوم"],
  issue: ["Invoice issue", "청구서 발행", "إصدار الفاتورة"],
  deliver: ["Delivery", "전달", "التسليم"],
  settle: ["Settlement", "정산", "التسوية"],
}, ["Other step", "기타 단계", "خطوة أخرى"]);

export const itemStateLabel = known({
  open: ["Not done", "미완료", "غير مكتملة"],
  done: ["Done", "완료", "مكتمل"],
  held: ["On hold", "보류", "محتجَز"],
  waived: ["Waived", "면제됨", "مُعفى"],
}, ["Unknown", "알 수 없음", "غير معروف"]);

export const eventLabel = known({
  added: ["Added", "추가됨", "أُضيف"],
  completed: ["Completed", "완료 기록", "سُجّل الإكمال"],
  reopened: ["Reopened", "다시 열림", "أُعيد فتحه"],
  held: ["Put on hold", "보류됨", "احتُجز"],
  released: ["Released", "보류 해제", "رُفع الاحتجاز"],
  waiver_requested: ["Waiver requested", "면제 요청", "طُلب الإعفاء"],
  waiver_approved: ["Waiver approved", "면제 승인", "اعتُمد الإعفاء"],
  waiver_withdrawn: ["Waiver withdrawn", "면제 요청 철회", "سُحب طلب الإعفاء"],
  postponement_requested: ["Postponement requested", "기한 연기 요청", "طُلب التأجيل"],
  postponement_approved: ["Postponement approved", "기한 연기 승인", "اعتُمد التأجيل"],
  postponement_withdrawn: ["Postponement withdrawn", "기한 연기 철회", "سُحب طلب التأجيل"],
}, ["Changed", "변경됨", "تغيّر"]);

export const c = {
  fill,
  pageLabel: (l: Locale) => pick(l, ["Closing", "마감 관리", "إدارة الإقفال"]),
  billRuns: (l: Locale) => pick(l, ["Bill runs", "청구 실행", "تشغيلات الفوترة"]),
  unavailable: (l: Locale) => pick(l, [
    "This page is read-only: opening a month's bill run, adding customers, and holding, releasing or waiving a customer's step are not yet available in the console, and a month's close is proposed and approved in {link}.",
    "이 화면은 조회 전용입니다. 청구 실행 월 열기, 고객 추가, 고객 단계의 보류·보류 해제·면제는 아직 콘솔에서 할 수 없으며, 월 마감 제안과 승인은 {link}에서 합니다.",
    "هذه الصفحة للقراءة فقط: فتح شهر تشغيل الفوترة وإضافة العملاء واحتجاز خطوة عميل أو رفع احتجازها أو إعفاؤها غير متاحة في وحدة التحكم بعد، ويُقترح إقفال الشهر ويُعتمد في {link}.",
  ]),
  policyHead: (l: Locale) => pick(l, ["Closing calendar approval", "마감 일정 승인", "اعتماد تقويم الإقفال"]),
  policyOn: (l: Locale) => pick(l, ["A second person approves each closing calendar.", "마감 일정은 다른 한 사람이 승인합니다.", "يعتمد شخص ثانٍ كل تقويم إقفال."]),
  policyOff: (l: Locale) => pick(l, [
    "The person who proposes a closing calendar may approve it alone.",
    "마감 일정을 제안한 사람이 혼자 승인할 수 있습니다.",
    "يجوز لمن يقترح تقويم الإقفال أن يعتمده وحده.",
  ]),
  policyChanged: (l: Locale) => pick(l, ["Last changed by {who} at {when}.", "마지막 변경: {who}, {when}.", "آخر تغيير بواسطة {who} في {when}."]),
  policyDefault: (l: Locale) => pick(l, ["Default setting; it has not been changed.", "기본 설정이며 변경된 적이 없습니다.", "إعداد افتراضي؛ لم يُغيَّر."]),
  listTitle: (l: Locale) => pick(l, ["Bill-run months", "청구 실행 월", "أشهر تشغيل الفوترة"]),
  colMonth: (l: Locale) => pick(l, ["Month", "월", "الشهر"]),
  colClose: (l: Locale) => pick(l, ["Month close", "월 마감", "إقفال الشهر"]),
  colCustomers: (l: Locale) => pick(l, ["Customers", "고객", "العملاء"]),
  colCalendar: (l: Locale) => pick(l, ["Calendar", "일정", "التقويم"]),
  colOpened: (l: Locale) => pick(l, ["Opened", "열림", "فُتح"]),
  colBillRun: (l: Locale) => pick(l, ["Bill run", "청구 실행", "تشغيل الفوترة"]),
  calendarRevision: (l: Locale) => pick(l, ["{calendar}, revision {revision}", "{calendar}, 개정 {revision}", "{calendar}، المراجعة {revision}"]),
  openedBy: (l: Locale) => pick(l, ["{when} by {who}", "{when}, {who}", "{when} بواسطة {who}"]),
  closeNot: (l: Locale) => pick(l, ["Not proposed", "제안 없음", "لم يُقترح"]),
  closeProposed: (l: Locale) => pick(l, ["Close proposed by {who}", "{who}의 마감 제안", "اقترح {who} الإقفال"]),
  closeClosed: (l: Locale) => pick(l, ["Closed", "마감됨", "مُقفَل"]),
  closeClosedBy: (l: Locale) => pick(l, [
    "Proposed by {proposer} at {proposed}; approved by {approver} at {approved}. {customers} customers in the close.",
    "{proposer}가 {proposed}에 제안, {approver}가 {approved}에 승인. 마감 고객 {customers}명.",
    "اقترحه {proposer} في {proposed}؛ واعتمده {approver} في {approved}. {customers} عملاء في الإقفال.",
  ]),
  closePendingText: (l: Locale) => pick(l, [
    "Proposed by {proposer} at {proposed} for {customers} customers; a different person approves it in {link}.",
    "{proposer}가 {proposed}에 고객 {customers}명으로 제안했습니다. 승인은 다른 사람이 {link}에서 합니다.",
    "اقترحه {proposer} في {proposed} لـ {customers} عملاء؛ يعتمده شخص آخر في {link}.",
  ]),
  closeNoneText: (l: Locale) => pick(l, ["No close is proposed. Propose it in {link} once every customer is ready.", "마감 제안이 없습니다. 모든 고객이 준비되면 {link}에서 제안하세요.", "لا يوجد اقتراح إقفال. اقترحه في {link} عندما يجهز كل العملاء."]),
  openMonth: (l: Locale) => pick(l, ["Open {period} in Bill runs", "청구 실행에서 {period} 열기", "فتح {period} في تشغيلات الفوترة"]),
  emptyTitle: (l: Locale) => pick(l, ["No bill-run months yet", "청구 실행 월이 아직 없습니다", "لا توجد أشهر تشغيل فوترة بعد"]),
  emptyText: (l: Locale) => pick(l, ["No month has been opened for closing in this workspace.", "이 작업 공간에서 마감을 위해 연 월이 없습니다.", "لم يُفتح أي شهر للإقفال في مساحة العمل هذه."]),
  shownMore: (l: Locale, n: number) => fill(pick(l, ["{n} shown; more may exist", "{n}개 표시, 더 있을 수 있음", "عُرض {n}؛ قد يوجد المزيد"]), { n }),
  shownEnd: (l: Locale, n: number) => fill(pick(l, ["{n} shown; end of list", "{n}개 표시, 목록 끝", "عُرض {n}؛ نهاية القائمة"]), { n }),
  moreMonths: (l: Locale) => pick(l, ["Show more months", "월 더 보기", "عرض المزيد من الأشهر"]),
  moreCustomers: (l: Locale) => pick(l, ["Show more customers", "고객 더 보기", "عرض المزيد من العملاء"]),
  moreFailed: (l: Locale) => pick(l, ["More rows could not be read. The rows above are unchanged.", "추가 행을 읽지 못했습니다. 위의 행은 그대로입니다.", "تعذّرت قراءة صفوف إضافية. الصفوف أعلاه لم تتغيّر."]),
  loading: (l: Locale) => pick(l, ["Reading closing months…", "마감 월을 읽는 중입니다…", "جارٍ قراءة أشهر الإقفال…"]),
  loadingCycle: (l: Locale) => pick(l, ["Reading closing steps…", "마감 단계를 읽는 중입니다…", "جارٍ قراءة خطوات الإقفال…"]),
  failedTitle: (l: Locale) => pick(l, ["Closing could not be read", "마감 정보를 읽지 못했습니다", "تعذّرت قراءة الإقفال"]),
  failedText: (l: Locale) => pick(l, ["Nothing is shown because the read failed; this does not mean there is nothing to close.", "읽기에 실패해 아무것도 표시하지 않습니다. 마감할 것이 없다는 뜻이 아닙니다.", "لا يُعرض شيء لأن القراءة فشلت؛ وهذا لا يعني أنه لا يوجد ما يُقفَل."]),
  retry: (l: Locale) => pick(l, ["Try again", "다시 시도", "إعادة المحاولة"]),
  missingTitle: (l: Locale) => pick(l, ["This bill-run month was not found", "이 청구 실행 월을 찾을 수 없습니다", "لم يُعثر على شهر تشغيل الفوترة هذا"]),
  missingText: (l: Locale) => pick(l, ["It does not exist in this workspace, or the link is wrong.", "이 작업 공간에 없거나 링크가 잘못되었습니다.", "غير موجود في مساحة العمل هذه، أو أن الرابط خاطئ."]),
  allMonths: (l: Locale) => pick(l, ["All months", "전체 월", "كل الأشهر"]),
  detailTitle: (l: Locale) => pick(l, ["Closing steps for {period}", "{period} 마감 단계", "خطوات إقفال {period}"]),
  detailLine: (l: Locale) => pick(l, [
    "Calendar {calendar}. Opened {opened}. {customers} customers.",
    "일정 {calendar}. 열림 {opened}. 고객 {customers}명.",
    "التقويم {calendar}. فُتح {opened}. {customers} عملاء.",
  ]),
  stagesTitle: (l: Locale) => pick(l, ["Steps", "단계", "الخطوات"]),
  colStep: (l: Locale) => pick(l, ["Step", "단계", "الخطوة"]),
  colDue: (l: Locale) => pick(l, ["Due", "기한", "الاستحقاق"]),
  colFinished: (l: Locale) => pick(l, ["Done or waived", "완료 또는 면제", "مكتملة أو مُعفاة"]),
  colHeld: (l: Locale) => pick(l, ["On hold", "보류", "محتجَز"]),
  colOpen: (l: Locale) => pick(l, ["Not done", "미완료", "غير مكتملة"]),
  colPastDue: (l: Locale) => pick(l, ["Past due", "기한 지남", "متأخرة"]),
  ofTargets: (l: Locale) => pick(l, ["{n} of {total}", "{total}명 중 {n}명", "{n} من {total}"]),
  rule: (l: Locale, days: number, business: boolean) => fill(pick(l, business
    ? ["{days} business days after month end", "월말 후 영업일 {days}일", "{days} أيام عمل بعد نهاية الشهر"]
    : ["{days} days after month end", "월말 후 {days}일", "{days} يومًا بعد نهاية الشهر"]), { days }),
  movedFrom: (l: Locale) => pick(l, ["moved from {when}", "{when}에서 변경", "نُقل من {when}"]),
  none: (l: Locale) => pick(l, ["None", "없음", "لا يوجد"]),
  itemsTitle: (l: Locale) => pick(l, ["Customers and steps", "고객별 단계", "العملاء والخطوات"]),
  colCustomer: (l: Locale) => pick(l, ["Customer", "고객", "العميل"]),
  lastBy: (l: Locale) => pick(l, ["{event} by {who}, {when}", "{event}: {who}, {when}", "{event} بواسطة {who}، {when}"]),
  pastSince: (l: Locale) => pick(l, ["Past due since {when}", "{when}부터 기한 지남", "متأخرة منذ {when}"]),
  pastLink: (l: Locale) => pick(l, ["{n} past due", "기한 지남 {n}", "{n} متأخرة"]),
  pastShowing: (l: Locale) => pick(l, ["Showing only customers past due on {stage}.", "{stage} 기한이 지난 고객만 표시합니다.", "يُعرض فقط العملاء المتأخرون في {stage}."]),
  pastNone: (l: Locale) => pick(l, ["No customer shown here is past due on {stage}.", "여기 표시된 고객 중 {stage} 기한이 지난 고객은 없습니다.", "لا يوجد عميل معروض هنا متأخر في {stage}."]),
  showAll: (l: Locale) => pick(l, ["Show all customers", "모든 고객 보기", "عرض كل العملاء"]),
  waiverPending: (l: Locale) => pick(l, ["Waiver waiting for approval", "면제 승인 대기", "إعفاء بانتظار الاعتماد"]),
  notListed: (l: Locale) => pick(l, ["Not listed", "목록에 없음", "غير مدرج"]),
  unknownCycle: (l: Locale) => pick(l, ["The month in the link is not valid; all months are shown.", "링크의 월이 올바르지 않아 전체 월을 표시합니다.", "الشهر في الرابط غير صالح؛ تُعرض كل الأشهر."]),
  namesNote: (l: Locale) => pick(l, ["Customer and contract names come from the bill run and the organization directory; a name that cannot be read is shown by its ID.", "고객·계약 이름은 청구 실행과 조직 정보에서 가져오며, 읽지 못한 이름은 ID로 표시합니다.", "تأتي أسماء العملاء والعقود من تشغيل الفوترة ودليل المؤسسات؛ ويُعرض الاسم الذي تتعذّر قراءته بمعرّفه."]),
};
