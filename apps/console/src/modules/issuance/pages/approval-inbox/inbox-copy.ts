import type { Locale } from "../../../../shared/types";
import type { Kind } from "./contract";
import type { Refusal } from "./inbox-model";

type Tr = readonly [string, string, string];
const pick = (l: Locale, v: Tr) => (l === "ko" ? v[1] : l === "ar" ? v[2] : v[0]);
const fill = (s: string, values: Record<string, string | number>) => s.replace(/\{(\w+)\}/g, (_, k: string) => String(values[k] ?? ""));

const kinds: Record<Kind, Tr> = {
  billing_result: ["Charge", "청구 금액", "الرسوم"],
  policy: ["Pricing rule", "요금 규칙", "قاعدة التسعير"],
  adjustment: ["Adjustment", "조정", "التسوية"],
  final_erp_amount: ["Final ERP amount", "최종 ERP 금액", "مبلغ ERP النهائي"],
  monthly_recognition: ["Recognition", "인식", "الإثبات"],
};

const refusals: Record<Refusal, Tr> = {
  not_pending: ["This request is not waiting for a decision.", "결정 대기 중인 요청이 아닙니다.", "لا ينتظر هذا الطلب قرارًا."],
  author: ["You prepared this charge, so a different person must approve it.", "이 청구 금액은 내가 작성했으므로 다른 사람이 승인해야 합니다.", "أنت من أعدّ هذه الرسوم، لذا يجب أن يعتمدها شخص آخر."],
  requester: ["You requested this approval, so a different person must approve it.", "이 승인은 내가 요청했으므로 다른 사람이 승인해야 합니다.", "أنت من طلب هذا الاعتماد، لذا يجب أن يعتمده شخص آخر."],
  no_amount: ["This request has no amount to approve, so it is left out.", "이 요청에는 승인할 금액이 없어 제외됩니다.", "لا يحمل هذا الطلب مبلغًا للاعتماد، لذا استُبعد."],
  not_supported: ["Approval from this page covers charge requests only.", "이 화면의 승인은 청구 금액 요청만 다룹니다.", "يقتصر الاعتماد من هذه الصفحة على طلبات الرسوم."],
  no_capability: ["Approval is not available to you in this session.", "이 세션에서는 승인할 수 없습니다.", "الاعتماد غير متاح لك في هذه الجلسة."],
};

const shortRefusals: Record<Refusal, Tr> = {
  not_pending: ["Not waiting", "대기 아님", "لا ينتظر"],
  author: ["You prepared it", "내가 작성함", "أنت من أعدّه"],
  requester: ["You requested it", "내가 요청함", "أنت من طلبه"],
  no_amount: ["No amount", "금액 없음", "لا مبلغ"],
  not_supported: ["Not in bulk", "일괄 대상 아님", "ليس ضمن الجماعي"],
  no_capability: ["Not available", "사용할 수 없음", "غير متاح"],
};

const w = {
  tabsLabel: ["Approval views", "승인 보기", "عروض الموافقات"],
  tabPending: ["Pending", "대기", "قيد الانتظار"],
  tabDecided: ["Decided", "결정됨", "تم البتّ"],
  tabHistory: ["History", "이력", "السجل"],
  legacyShown: ["Showing: {view}", "표시 중: {view}", "المعروض: {view}"],
  legacyBack: ["Show all {tab}", "{tab} 전체 보기", "عرض كل {tab}"],
  colCustomer: ["Customer", "고객", "العميل"],
  colPeriod: ["Period", "기간", "الفترة"],
  colKind: ["Kind", "유형", "النوع"],
  colAmount: ["Amount", "금액", "المبلغ"],
  colChange: ["Change", "변동", "التغيّر"],
  colPeople: ["Prepared by / Requested by", "작성자 / 요청자", "أعدّه / طلبه"],
  colWaiting: ["Waiting since", "대기 시작", "بانتظار منذ"],
  colBlockers: ["Blockers", "차단 사유", "أسباب المنع"],
  idMarked: ["ID {id} (no name recorded)", "ID {id} (이름 기록 없음)", "المعرّف {id} (لا اسم مسجّل)"],
  noPrevious: ["No previous approved month", "이전 승인 월 없음", "لا يوجد شهر سابق معتمد"],
  vsPrevious: ["vs previous approved month {amount}", "이전 승인 월 {amount} 대비", "مقارنة بالشهر السابق المعتمد {amount}"],
  otherCurrency: ["Previous approved month was {amount}, another currency; no change shown", "이전 승인 월은 다른 통화 {amount}여서 변동을 표시하지 않음", "كان الشهر السابق المعتمد {amount} بعملة أخرى؛ لا يُعرض تغيّر"],
  notApplicable: ["Not applicable", "해당 없음", "لا ينطبق"],
  sample: ["Sample", "샘플", "تجريبي"],
  sampleNote: ["Sample request from the server's sample data", "서버 샘플 데이터의 요청", "طلب من البيانات التجريبية للخادم"],
  liveOnly: ["Show live requests only", "실제 요청만 보기", "عرض الطلبات الفعلية فقط"],
  liveOnlyHelp: ["Sample requests are kept unless you hide them.", "샘플 요청은 숨기지 않으면 함께 표시합니다.", "تبقى الطلبات التجريبية ظاهرة ما لم تُخفها."],
  noneRecorded: ["None recorded", "기록된 사유 없음", "لا شيء مسجّل"],
  nobody: ["Not recorded", "기록 없음", "غير مسجّل"],
  fourEyes: ["Prepared by {author}, requested by {requester}.", "{author}님이 작성하고 {requester}님이 요청했습니다.", "أعدّه {author} وطلبه {requester}."],
  canApprove: ["You can approve.", "승인할 수 있습니다.", "يمكنك الاعتماد."],
  finalCheck: ["The server checks your right, limit, evidence and any hold again when you approve.", "승인할 때 서버가 권한·한도·근거·보류 여부를 다시 확인합니다.", "يتحقق الخادم من صلاحيتك وحدّك والأدلة وأي احتجاز مجددًا عند الاعتماد."],
  explainHead: ["Charge explanation", "청구 금액 설명", "شرح الرسوم"],
  explainLink: ["Open the charge explanation", "청구 금액 설명 열기", "افتح شرح الرسوم"],
  noPeriod: ["The request does not name its month, so the charge explanation cannot be found.", "요청에 월 정보가 없어 청구 금액 설명을 찾을 수 없습니다.", "لا يذكر الطلب شهره، لذا تعذّر العثور على شرح الرسوم."],
  notInRun: ["No customer of the {period} bill run carries this request, so its charge explanation cannot be shown.", "{period} 청구 실행에 이 요청을 가진 고객이 없어 청구 금액 설명을 표시할 수 없습니다.", "لا يحمل أي عميل في تشغيل فوترة {period} هذا الطلب، لذا لا يمكن عرض شرح رسومه."],
  findFailed: ["The bill run for {period} could not be read, so the charge explanation is not shown.", "{period} 청구 실행을 읽지 못해 청구 금액 설명을 표시하지 않습니다.", "تعذّرت قراءة تشغيل فوترة {period}، لذا لا يُعرض شرح الرسوم."],
  finding: ["Finding this charge in the bill run…", "청구 실행에서 이 청구 금액을 찾는 중입니다…", "جارٍ البحث عن هذه الرسوم في تشغيل الفوترة…"],
  selectRow: ["Select {name} {period}", "{name} {period} 선택", "تحديد {name} {period}"],
  selectAll: ["Select every charge on this page you can approve ({n})", "이 페이지에서 승인할 수 있는 청구 금액 모두 선택({n})", "تحديد كل الرسوم التي يمكنك اعتمادها في هذه الصفحة ({n})"],
  approveSelected: ["Approve selected ({n})", "선택 항목 승인({n})", "اعتماد المحدد ({n})"],
  clearSelection: ["Clear selection", "선택 해제", "مسح التحديد"],
  leftOut: ["{n} on this page are left out because you prepared or requested them.", "이 페이지의 {n}건은 내가 작성했거나 요청해서 제외됩니다.", "استُبعد {n} في هذه الصفحة لأنك أعددتها أو طلبتها."],
  confirmHead: ["Approve {n} charges", "청구 금액 {n}건 승인", "اعتماد {n} من الرسوم"],
  confirmNote: ["Each row is sent as its own approval, at most one request per second. Each is checked on its own: your identity, your approval right and limit, current evidence and any hold.", "각 행을 별도의 승인으로 보내며 초당 최대 한 건입니다. 행마다 본인 확인, 승인 권한과 한도, 현재 근거, 보류 여부를 따로 확인합니다.", "يُرسل كل صف كاعتماد مستقل، بطلب واحد في الثانية على الأكثر. ويُتحقق من كل صف وحده: هويتك وصلاحية الاعتماد وحدّها والأدلة الحالية وأي احتجاز."],
  identityNote: ["You confirm your identity once before the first approval. A row that still needs it later is not approved and stays listed.", "첫 승인 전에 한 번 본인 확인을 합니다. 그 뒤에도 본인 확인이 필요한 행은 승인되지 않고 목록에 남습니다.", "تؤكد هويتك مرة واحدة قبل أول اعتماد. أي صف يحتاجها لاحقًا لا يُعتمد ويبقى ظاهرًا."],
  totalsHead: ["Total per currency", "통화별 합계", "الإجمالي لكل عملة"],
  totalIn: ["{count} in {currency}", "{currency} {count}건", "{count} بعملة {currency}"],
  noCrossSum: ["Amounts in different currencies are never added together.", "통화가 다른 금액은 합산하지 않습니다.", "لا تُجمع المبالغ بعملات مختلفة أبدًا."],
  excludedHead: ["Left out", "제외됨", "مستبعد"],
  confirm: ["Approve {n} charges", "청구 금액 {n}건 승인", "اعتماد {n} من الرسوم"],
  cancel: ["Cancel", "취소", "إلغاء"],
  nothingReady: ["None of the selected rows can be approved by you.", "선택한 행 중 내가 승인할 수 있는 행이 없습니다.", "لا يمكنك اعتماد أي من الصفوف المحددة."],
  progressHead: ["Bulk approval", "일괄 승인", "الاعتماد الجماعي"],
  identity: ["Confirming your identity…", "본인 확인 중…", "جارٍ تأكيد هويتك…"],
  progress: ["Approving {done} of {n}…", "{n}건 중 {done}건 처리 중…", "جارٍ اعتماد {done} من {n}…"],
  finished: ["Finished: {approved} approved, {failed} not approved, {unknown} outcome unknown, {notSent} not sent.", "완료: 승인 {approved}건, 승인 안 됨 {failed}건, 결과 미확인 {unknown}건, 보내지 않음 {notSent}건.", "انتهى: اعتُمد {approved}، ولم يُعتمد {failed}، ونتيجة غير معروفة {unknown}، ولم يُرسل {notSent}."],
  rowWaiting: ["Waiting", "대기", "بانتظار"],
  rowChecking: ["Checking conditions…", "조건 확인 중…", "جارٍ التحقق من الشروط…"],
  rowSending: ["Sending approval…", "승인 보내는 중…", "جارٍ إرسال الاعتماد…"],
  rowApproved: ["Approved", "승인됨", "اعتُمد"],
  rowFailed: ["Not approved", "승인 안 됨", "لم يُعتمد"],
  rowUnknown: ["Outcome unknown", "처리 결과 미확인", "نتيجة غير معروفة"],
  rowNotSent: ["Not sent", "보내지 않음", "لم يُرسل"],
  unknownHelp: ["The approval may have been recorded. Check History before approving this row again.", "승인이 기록되었을 수 있습니다. 이 행을 다시 승인하기 전에 이력을 확인하세요.", "ربما سُجّل الاعتماد. راجع السجل قبل اعتماد هذا الصف مجددًا."],
  declined: ["Your identity was not confirmed, so no approval was sent.", "본인 확인이 되지 않아 승인을 보내지 않았습니다.", "لم تُؤكَّد هويتك، لذا لم يُرسل أي اعتماد."],
  stopped: ["Stopped before this row; nothing was sent for it.", "이 행 전에 중단되어 보내지 않았습니다.", "توقّف قبل هذا الصف؛ لم يُرسل له شيء."],
  reauthLater: ["Your identity confirmation was no longer valid for this row, so it was not approved. Confirm your identity and approve it again.", "이 행에서는 본인 확인이 더 이상 유효하지 않아 승인되지 않았습니다. 본인 확인 후 다시 승인하세요.", "لم يعد تأكيد هويتك صالحًا لهذا الصف، لذا لم يُعتمد. أكّد هويتك واعتمده مجددًا."],
  rateLimited: ["The server limited the request rate. This row was not approved; try it again.", "서버가 요청 속도를 제한했습니다. 이 행은 승인되지 않았으니 다시 시도하세요.", "حدّ الخادم من معدل الطلبات. لم يُعتمد هذا الصف؛ حاول مجددًا."],
  clearResults: ["Clear results", "결과 지우기", "مسح النتائج"],
  reload: ["Reload the list", "목록 다시 조회", "إعادة تحميل القائمة"],
  resultsHead: ["Results per row", "행별 결과", "النتائج لكل صف"],
  noBlockers: ["No blockers", "차단 사유 없음", "لا أسباب منع"],
  noPrior: ["No prior approval", "이전 승인 없음", "لا اعتماد سابق"],
  backToList: ["Back to requests", "요청 목록으로 돌아가기", "العودة إلى الطلبات"],
  notBulkReason: ["Bulk approval covers pending charge requests only.", "일괄 승인은 대기 중인 청구 금액 요청만 다룹니다.", "يقتصر الاعتماد الجماعي على طلبات الرسوم المعلّقة."],
} satisfies Record<string, Tr>;

export type InboxKey = keyof typeof w;
export const ix = (l: Locale, key: InboxKey, values: Record<string, string | number> = {}) => fill(pick(l, w[key]), values);
export const kindShort = (l: Locale, k: Kind) => pick(l, kinds[k]);
export const refusalText = (l: Locale, r: Refusal) => pick(l, refusals[r]);
export const refusalShort = (l: Locale, r: Refusal) => pick(l, shortRefusals[r]);
