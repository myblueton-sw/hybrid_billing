import type { Locale } from "../../../../shared/types";
import type { OperatingProfile } from "../../../../service/api";
import { useOperatingMode } from "../../../../service/context";
import { refusalText as runRefusalText } from "../../../calculation/pages/billing-runs/runs-copy";
import type { Review, RunState } from "./model";

type Tr = [string, string, string];
export const pick = (l: Locale, v: Tr) => (l === "ko" ? v[1] : l === "ar" ? v[2] : v[0]);
const isolated = (v: string) => (/\d[-:]\d/.test(v) && /^[0-9A-Za-z:.+ %–-]+$/.test(v) ? "⁦" + v.replace(/-/g, "‑") + "⁩" : v);
export const fill = (s: string, values: Record<string, string | number>) => s.replace(/\{(\w+)\}/g, (_, k: string) => isolated(String(values[k] ?? "")));

const text = {
  openDrafts: ["View issuance drafts", "발행 초안 보기", "عرض مسودات الإصدار"],
  awaitingDraft: ["No submitted drafts", "제출된 초안이 없습니다", "لا توجد مسودات مقدّمة"],
  pageLabel: ["Invoices", "청구서", "الفواتير"],
  rights: [
    "You can read documents here. Recording an approved document as issued for its bill run needs the closing-operator right. Submitting and approving documents need separate issuance rights and are not done here.",
    "여기에서 문서를 조회할 수 있습니다. 승인된 문서를 해당 청구 실행에 발행됨으로 기록하려면 마감 운영 권한이 필요합니다. 문서 제출과 승인은 별도의 발행 권한이 필요하며 이 화면에서 하지 않습니다.",
    "يمكنك قراءة المستندات هنا. يحتاج تسجيل المستند المعتمد كصادر لتشغيل الفوترة الخاص به إلى صلاحية تشغيل الإقفال. يتطلب إرسال المستندات واعتمادها صلاحيات إصدار منفصلة ولا يتم هنا.",
  ],
  recordRight: ["Needs the closing-operator right. The server checks it again when you record.", "마감 운영 권한이 필요합니다. 기록할 때 서버가 다시 확인합니다.", "يتطلب صلاحية تشغيل الإقفال. يتحقق الخادم منها مجددًا عند التسجيل."],
  scopeLabel: ["Document list scope", "문서 목록 범위", "نطاق قائمة المستندات"],
  month: ["Month", "월", "الشهر"],
  latestMonth: ["Latest month with documents ({period})", "문서가 있는 최근 월({period})", "أحدث شهر فيه مستندات ({period})"],
  customer: ["Customer", "고객", "العميل"],
  allCustomers: ["All customers ({n})", "모든 고객({n})", "كل العملاء ({n})"],
  oneCustomer: ["Customer: {name}", "고객: {name}", "العميل: {name}"],
  refresh: ["Refresh", "새로 고침", "تحديث"],
  tableLabel: ["Invoices, {period}", "{period} 청구서", "الفواتير، {period}"],
  colCustomer: ["Customer", "고객", "العميل"],
  colReview: ["Review state", "검토 상태", "حالة المراجعة"],
  colTotal: ["Total", "합계", "الإجمالي"],
  colCharge: ["Source charge", "원천 청구", "الرسوم المصدر"],
  colRun: ["Bill run", "청구 실행", "تشغيل الفوترة"],
  documentId: ["Document {id}", "문서 {id}", "المستند {id}"],
  detailTitle: ["Document {id} · {customer}", "문서 {id} · {customer}", "المستند {id} · {customer}"],
  chargeLink: ["Charge explanation", "청구 설명", "شرح الرسوم"],
  noCharge: ["Source charge not recorded on this document", "이 문서에 원천 청구가 기록되지 않음", "لم تُسجَّل الرسوم المصدر في هذا المستند"],
  shownEnd: ["{n} shown; end of list", "{n}건 표시, 목록 끝", "عُرض {n}؛ نهاية القائمة"],
  totalsHead: ["Approved total by currency", "통화별 승인 합계", "الإجمالي المعتمد حسب العملة"],
  totalsLeft: ["{n} documents that are not approved are not included.", "승인되지 않은 문서 {n}건은 포함하지 않았습니다.", "لا يشمل المستندات غير المعتمدة وعددها {n}."],
  totalsNone: ["No approved documents in this view, so no total is shown.", "이 목록에 승인된 문서가 없어 합계를 표시하지 않습니다.", "لا توجد مستندات معتمدة في هذا العرض، لذا لا يُعرض إجمالي."],
  notCombined: ["Currencies are never added together.", "서로 다른 통화는 합산하지 않습니다.", "لا تُجمع العملات المختلفة معًا."],
  noDocuments: [
    "No documents yet. A document appears here once an issuance draft is submitted from an approved final amount. This is not a zero amount.",
    "아직 문서가 없습니다. 승인된 최종 금액으로 발행 초안을 제출하면 여기에 표시됩니다. 금액이 0이라는 뜻이 아닙니다.",
    "لا توجد مستندات بعد. يظهر المستند هنا بعد إرسال مسودة إصدار من مبلغ نهائي معتمد. هذا ليس مبلغًا صفريًا.",
  ],
  noRows: ["No documents for this customer in this month.", "이 달에 이 고객의 문서가 없습니다.", "لا توجد مستندات لهذا العميل في هذا الشهر."],
  loading: ["Loading documents…", "문서를 불러오는 중…", "جارٍ تحميل المستندات…"],
  loadingOne: ["Loading the document…", "문서를 불러오는 중…", "جارٍ تحميل المستند…"],
  failedTitle: ["Documents could not be loaded", "문서를 불러오지 못했습니다", "تعذّر تحميل المستندات"],
  failedText: ["Amounts are unknown, not zero. Try again.", "금액은 0이 아니라 알 수 없는 상태입니다. 다시 시도하세요.", "المبالغ غير معروفة وليست صفرًا. حاول مجددًا."],
  retry: ["Try again", "다시 시도", "إعادة المحاولة"],
  missingTitle: ["This document was not found", "이 문서를 찾을 수 없습니다", "لم يُعثر على هذا المستند"],
  missingText: ["It may not exist in this workspace. Go back to the document list.", "이 작업 공간에 없는 문서일 수 있습니다. 문서 목록으로 돌아가세요.", "قد لا يكون موجودًا في مساحة العمل هذه. ارجع إلى قائمة المستندات."],
  back: ["Back to invoices", "청구서 목록으로", "العودة إلى الفواتير"],
  synthetic: ["Synthetic records. Numbering is not connected yet, so an approved document counts as issued.", "합성 기록입니다. 번호 부여가 아직 연결되지 않아 승인된 문서를 발행된 것으로 봅니다.", "سجلات اصطناعية. الترقيم غير متصل بعد، لذا يُعد المستند المعتمد صادرًا."],
  factCustomer: ["Customer", "고객", "العميل"],
  factMonth: ["Month", "월", "الشهر"],
  factTotal: ["Total", "합계", "الإجمالي"],
  factReview: ["Review state", "검토 상태", "حالة المراجعة"],
  factSubmitter: ["Submitted by", "제출자", "أرسله"],
  factSubmitted: ["Submitted at", "제출 시각", "وقت الإرسال"],
  factReviewer: ["Reviewed by", "검토자", "راجعه"],
  factReviewed: ["Reviewed at", "검토 시각", "وقت المراجعة"],
  factIssue: ["Issue date", "발행일", "تاريخ الإصدار"],
  factDue: ["Due date", "지급 기한", "تاريخ الاستحقاق"],
  factTerm: ["Payment term", "지급 조건", "شرط الدفع"],
  netDays: ["Net {n} days", "{n}일 이내", "صافي {n} يومًا"],
  notRecorded: ["Not recorded", "기록되지 않음", "غير مسجّل"],
  openShort: ["Not recorded", "기록 전", "غير مسجّل"],
  chargeHead: ["Source charge", "원천 청구", "الرسوم المصدر"],
  chargeText: ["This document was drafted from the {customer} charge for {period}.", "이 문서는 {period} {customer} 청구로 작성되었습니다.", "صيغ هذا المستند من رسوم {customer} لشهر {period}."],
  chargeOpen: ["Open the charge explanation", "청구 설명 열기", "فتح شرح الرسوم"],
  traceNote: [
    "The document traces to the charge as a whole. Its lines are not yet traced to individual charge lines.",
    "문서는 청구 전체와 연결됩니다. 문서의 각 항목은 아직 개별 청구 행과 연결되지 않습니다.",
    "يرتبط المستند بالرسوم ككل. لا ترتبط بنوده بعد ببنود الرسوم الفردية.",
  ],
  reviewHistory: ["Submission and review", "제출 및 검토 내역", "التقديم والمراجعة"],
  linesHead: ["Charges and tax", "청구 내역과 세금", "الرسوم والضرائب"],
  colLine: ["Line", "항목", "البند"],
  colDescription: ["Product, service or item", "상품·서비스 및 청구 항목", "المنتج أو الخدمة أو البند"],
  colAmount: ["Amount", "금액", "المبلغ"],
  itemType: ["Type", "구분", "النوع"],
  taxLine: ["Tax", "세금", "ضريبة"],
  chargeLine: ["Charge", "청구 항목", "بند الفاتورة"],
  yes: ["Yes", "예", "نعم"],
  no: ["No", "아니요", "لا"],
  linesOf: ["{n} of {total} lines shown", "전체 {total}개 항목 중 {n}개 표시", "عُرض {n} من {total} بندًا"],
  linesAll: ["All {total} lines shown", "전체 {total}개 항목 표시", "عُرضت كل البنود وعددها {total}"],
  moreLines: ["Show more lines", "항목 더 보기", "عرض مزيد من البنود"],
  moreFailed: ["More lines could not be loaded. The lines above are unchanged.", "항목을 더 불러오지 못했습니다. 위의 항목은 그대로입니다.", "تعذّر تحميل مزيد من البنود. البنود أعلاه لم تتغيّر."],
  lineTrace: ["Not traced to a charge line yet", "아직 청구 행과 연결되지 않음", "غير مرتبط ببند رسوم بعد"],
  sumsHead: ["Line sums", "항목 합계", "مجاميع البنود"],
  sumNet: ["Subtotal before tax", "세전 소계", "المجموع الفرعي قبل الضريبة"],
  sumTax: ["Tax lines", "세금 항목", "البنود الضريبية"],
  sumTotal: ["Document total", "문서 합계", "إجمالي المستند"],
  sumMismatch: ["The lines do not add up to the document total.", "항목 합계가 문서 합계와 맞지 않습니다.", "لا يساوي مجموع البنود إجمالي المستند."],
  sumsWait: ["Line sums appear when every line is loaded.", "모든 항목을 불러오면 항목 합계가 표시됩니다.", "تظهر مجاميع البنود عند تحميل كل البنود."],
  compare: ["Compare the total of lines that are not tax with the charge in the charge explanation.", "세금이 아닌 항목의 합계를 청구 설명의 청구 금액과 비교하세요.", "قارن مجموع البنود غير الضريبية بالرسوم في شرح الرسوم."],
  chargeAmount: ["Charge", "청구 금액", "الرسوم"],
  history: ["Who recorded it and when is in the {link}.", "누가 언제 기록했는지는 {link}에 있습니다.", "مَن سجّله ومتى موجود في {link}."],
  historyLink: ["bill run history", "청구 실행 이력", "سجل تشغيل الفوترة"],
  replaceLink: ["record this document again", "이 문서를 다시 기록", "سجّل هذا المستند مجددًا"],
  colTrace: ["Charge line", "청구 행", "بند الرسوم"],
  evidence: ["Evidence", "근거", "الأدلة"],
  evDocument: ["Document ID", "문서 ID", "معرّف المستند"],
  evDigest: ["Document digest", "문서 다이제스트", "بصمة المستند"],
  evContract: ["Contract", "계약", "العقد"],
  evCandidate: ["Charge candidate", "청구 후보", "مرشّح الرسوم"],
  evFinal: ["Final amount request", "최종 금액 요청", "طلب المبلغ النهائي"],
  evConfiguration: ["Issuance configuration", "발행 설정", "إعداد الإصدار"],
  runHead: ["Bill run", "청구 실행", "تشغيل الفوترة"],
  handoffs: ["View handoffs for this customer", "이 고객의 인계·전달 내역 보기", "عرض عمليات التسليم لهذا العميل"],
  runMonth: ["Open the {period} bill run", "{period} 청구 실행 열기", "فتح تشغيل الفوترة لشهر {period}"],
  record: ["Record as issued for the bill run", "청구 실행에 발행됨으로 기록", "تسجيل كصادر لتشغيل الفوترة"],
  recordNote: [
    "This records this document as the issue evidence for {customer} in the {period} bill run. The server completes only this customer's issue item; other customers are not changed.",
    "이 문서를 {period} 청구 실행에서 {customer}의 발행 근거로 기록합니다. 서버는 이 고객의 발행 항목만 완료하며 다른 고객은 바뀌지 않습니다.",
    "يسجّل هذا المستند كدليل إصدار لـ {customer} في تشغيل الفوترة لشهر {period}. يُكمل الخادم بند الإصدار لهذا العميل فقط؛ ولا يتغيّر العملاء الآخرون.",
  ],
  replaceNote: [
    "If the evidence recorded for this customer is stale because it no longer matches the charge, this same action replaces it with this document.",
    "이 고객에 기록된 근거가 청구와 더 이상 맞지 않아 오래된 경우, 같은 작업으로 이 문서로 교체합니다.",
    "إذا كان الدليل المسجّل لهذا العميل قديمًا لأنه لم يعد يطابق الرسوم، فإن الإجراء نفسه يستبدله بهذا المستند.",
  ],
  recordedReplace: [
    "If closing reports that the issue evidence is stale, {link}: the same action replaces the stale evidence.",
    "마감에서 발행 근거가 오래되었다고 알리면 {link}하세요. 같은 작업으로 오래된 근거를 교체합니다.",
    "إذا أفاد الإقفال بأن دليل الإصدار قديم، {link}: الإجراء نفسه يستبدل الدليل القديم.",
  ],
  recordedDone: ["Recorded as issued for the {period} bill run.", "{period} 청구 실행에 발행됨으로 기록했습니다.", "سُجّل كصادر لتشغيل الفوترة لشهر {period}."],
  refused: ["Not recorded", "기록되지 않음", "لم يُسجَّل"],
  reload: ["Reload", "다시 불러오기", "إعادة التحميل"],
  runReadFailed: ["The bill run could not be read, so its state is unknown.", "청구 실행을 읽지 못해 상태를 알 수 없습니다.", "تعذّرت قراءة تشغيل الفوترة، لذا حالته غير معروفة."],
  revisionFailed: ["The current revision could not be read, so the action is not offered. Reload the page.", "현재 리비전을 읽지 못해 작업을 제공하지 않습니다. 페이지를 다시 불러오세요.", "تعذّرت قراءة المراجعة الحالية، لذا لا يُعرض الإجراء. أعد تحميل الصفحة."],
} satisfies Record<string, Tr>;

export type Key = keyof typeof text;

const modeText: Record<Exclude<OperatingProfile, "msp">, Partial<Record<Key, Tr>>> = {
  single_enterprise: {
    pageLabel: ["Chargeback statements", "내부 비용 청구 명세서", "كشوف التحميل الداخلي للتكاليف"],
    rights: [
      "You can read documents here. Recording an approved document as issued for its chargeback run needs the closing-operator right. Submitting and approving documents need separate issuance rights and are not done here.",
      "여기에서 문서를 조회할 수 있습니다. 승인된 문서를 해당 내부 비용 청구 실행에 발행됨으로 기록하려면 마감 운영 권한이 필요합니다. 문서 제출과 승인은 별도의 발행 권한이 필요하며 이 화면에서 하지 않습니다.",
      "يمكنك قراءة المستندات هنا. يحتاج تسجيل المستند المعتمد كصادر لتشغيل التحميل الداخلي الخاص به إلى صلاحية تشغيل الإقفال. يتطلب إرسال المستندات واعتمادها صلاحيات إصدار منفصلة ولا يتم هنا.",
    ],
    customer: ["Department", "부서", "القسم"],
    allCustomers: ["All departments ({n})", "모든 부서({n})", "كل الأقسام ({n})"],
    oneCustomer: ["Department: {name}", "부서: {name}", "القسم: {name}"],
    tableLabel: ["Chargeback statements, {period}", "{period} 내부 비용 청구 명세서", "كشوف التحميل الداخلي للتكاليف، {period}"],
    colCustomer: ["Department", "부서", "القسم"],
    colRun: ["Chargeback run", "내부 비용 청구 실행", "تشغيل التحميل الداخلي"],
    noRows: ["No documents for this department in this month.", "이 달에 이 부서의 문서가 없습니다.", "لا توجد مستندات لهذا القسم في هذا الشهر."],
    back: ["Back to chargeback statements", "내부 비용 청구 명세서 목록으로", "العودة إلى كشوف التحميل الداخلي"],
    factCustomer: ["Department", "부서", "القسم"],
    runHead: ["Chargeback run", "내부 비용 청구 실행", "تشغيل التحميل الداخلي"],
    handoffs: ["View internal handoffs", "내부 인계 내역 보기", "عرض عمليات التسليم الداخلية"],
    runMonth: ["Open the {period} chargeback run", "{period} 내부 비용 청구 실행 열기", "فتح تشغيل التحميل الداخلي لشهر {period}"],
    record: ["Record as issued for the chargeback run", "내부 비용 청구 실행에 발행됨으로 기록", "تسجيل كصادر لتشغيل التحميل الداخلي"],
    recordNote: [
      "This records this document as the issue evidence for {customer} in the {period} chargeback run. The server completes only this department's issue item; other departments are not changed.",
      "이 문서를 {period} 내부 비용 청구 실행에서 {customer}의 발행 근거로 기록합니다. 서버는 이 부서의 발행 항목만 완료하며 다른 부서는 바뀌지 않습니다.",
      "يسجّل هذا المستند كدليل إصدار لـ {customer} في تشغيل التحميل الداخلي لشهر {period}. يُكمل الخادم بند الإصدار لهذا القسم فقط؛ ولا تتغيّر الأقسام الأخرى.",
    ],
    replaceNote: [
      "If the evidence recorded for this department is stale because it no longer matches the charge, this same action replaces it with this document.",
      "이 부서에 기록된 근거가 청구와 더 이상 맞지 않아 오래된 경우, 같은 작업으로 이 문서로 교체합니다.",
      "إذا كان الدليل المسجّل لهذا القسم قديمًا لأنه لم يعد يطابق الرسوم، فإن الإجراء نفسه يستبدله بهذا المستند.",
    ],
    recordedDone: ["Recorded as issued for the {period} chargeback run.", "{period} 내부 비용 청구 실행에 발행됨으로 기록했습니다.", "سُجّل كصادر لتشغيل التحميل الداخلي لشهر {period}."],
    historyLink: ["chargeback run history", "내부 비용 청구 실행 이력", "سجل تشغيل التحميل الداخلي"],
    runReadFailed: ["The chargeback run could not be read, so its state is unknown.", "내부 비용 청구 실행을 읽지 못해 상태를 알 수 없습니다.", "تعذّرت قراءة تشغيل التحميل الداخلي، لذا حالته غير معروفة."],
  },
  group: {
    pageLabel: ["Invoices and internal statements", "청구서·내부 명세서", "الفواتير والكشوف الداخلية"],
    customer: ["Group company", "계열사", "الشركة"],
    allCustomers: ["All group companies ({n})", "모든 계열사({n})", "كل شركات المجموعة ({n})"],
    oneCustomer: ["Group company: {name}", "계열사: {name}", "الشركة: {name}"],
    tableLabel: ["Invoices and internal statements, {period}", "{period} 청구서·내부 명세서", "الفواتير والكشوف الداخلية، {period}"],
    colCustomer: ["Group company", "계열사", "الشركة"],
    noRows: ["No documents for this group company in this month.", "이 달에 이 계열사의 문서가 없습니다.", "لا توجد مستندات لهذه الشركة في هذا الشهر."],
    back: ["Back to invoices and internal statements", "청구서·내부 명세서 목록으로", "العودة إلى الفواتير والكشوف الداخلية"],
    factCustomer: ["Group company", "계열사", "الشركة"],
  },
};

const reviewText: Record<Review, Tr> = {
  submission_unknown: ["Submission outcome unknown", "제출 결과 미확인", "نتيجة الإرسال غير مؤكدة"],
  submission_refused: ["Submission refused", "제출 거절됨", "رُفض الإرسال"],
  waiting: ["Waiting for review", "검토 대기", "بانتظار المراجعة"],
  in_review: ["In review", "검토 중", "قيد المراجعة"],
  approval_unknown: ["Approval outcome unknown", "승인 결과 미확인", "نتيجة الاعتماد غير مؤكدة"],
  issued: ["Approved", "승인됨", "معتمد"],
  approved_unmatched: ["Approved; issuance record does not match", "승인됨, 발행 기록 불일치", "معتمد؛ سجل الإصدار غير مطابق"],
  refused: ["Refused in review", "검토에서 거절됨", "رُفض في المراجعة"],
};

const runText: Record<RunState, Tr> = {
  loading: ["Reading…", "읽는 중…", "جارٍ القراءة…"],
  no_run: ["No bill run for this month", "이번 달 청구 실행 없음", "لا يوجد تشغيل فوترة لهذا الشهر"],
  unread: ["Unknown: not read", "알 수 없음: 읽지 못함", "غير معروف: لم تتم القراءة"],
  no_contract: ["Unknown: no source contract", "알 수 없음: 원천 계약 없음", "غير معروف: لا يوجد عقد مصدر"],
  not_in_run: ["Not in this month's bill run", "이번 달 청구 실행에 없음", "ليس في تشغيل الفوترة لهذا الشهر"],
  recorded: ["Recorded as issued", "발행됨으로 기록됨", "مسجّل كصادر"],
  open: ["Not recorded as issued yet", "아직 발행됨으로 기록되지 않음", "لم يُسجَّل كصادر بعد"],
  held: ["Issue step on hold", "발행 단계 보류", "خطوة الإصدار معلّقة"],
  waived: ["Waived in the bill run", "청구 실행에서 면제됨", "مُعفى في تشغيل الفوترة"],
  unknown: ["Issue step state unknown", "발행 단계 상태 알 수 없음", "حالة خطوة الإصدار غير معروفة"],
};

const runEnterprise: Partial<Record<RunState, Tr>> = {
  no_run: ["No chargeback run for this month", "이번 달 내부 비용 청구 실행 없음", "لا يوجد تشغيل تحميل داخلي لهذا الشهر"],
  not_in_run: ["Not in this month's chargeback run", "이번 달 내부 비용 청구 실행에 없음", "ليس في تشغيل التحميل الداخلي لهذا الشهر"],
  waived: ["Waived in the chargeback run", "내부 비용 청구 실행에서 면제됨", "مُعفى في تشغيل التحميل الداخلي"],
};

const gateText: Record<string, Tr> = {
  not_approved: ["Only an approved document can be recorded as issued.", "승인된 문서만 발행됨으로 기록할 수 있습니다.", "لا يمكن تسجيل إلا المستند المعتمد كصادر."],
  approved_unmatched: ["The issuance record does not match this approved document, so it cannot be recorded as issued.", "발행 기록이 이 승인 문서와 맞지 않아 발행됨으로 기록할 수 없습니다.", "سجل الإصدار لا يطابق هذا المستند المعتمد، لذا لا يمكن تسجيله كصادر."],
  loading: ["Reading the bill run…", "청구 실행을 읽는 중…", "جارٍ قراءة تشغيل الفوترة…"],
  no_run: ["There is no bill run for this month. Open it in Closing first.", "이번 달 청구 실행이 없습니다. 먼저 마감 관리에서 여세요.", "لا يوجد تشغيل فوترة لهذا الشهر. افتحه أولًا في إدارة الإقفال."],
  unread: ["The bill run could not be read, so the action is not offered.", "청구 실행을 읽지 못해 작업을 제공하지 않습니다.", "تعذّرت قراءة تشغيل الفوترة، لذا لا يُعرض الإجراء."],
  no_contract: ["This document has no source contract, so it cannot be matched to a bill run row.", "이 문서에 원천 계약이 없어 청구 실행 행과 맞출 수 없습니다.", "لا يوجد عقد مصدر لهذا المستند، لذا لا يمكن مطابقته بصف في تشغيل الفوترة."],
  not_in_run: ["This customer is not in this month's bill run.", "이 고객은 이번 달 청구 실행에 없습니다.", "هذا العميل ليس في تشغيل الفوترة لهذا الشهر."],
  held: ["The issue step is on hold in Closing. Release the hold there first.", "마감 관리에서 발행 단계가 보류되어 있습니다. 먼저 보류를 해제하세요.", "خطوة الإصدار معلّقة في إدارة الإقفال. ارفع التعليق هناك أولًا."],
  waived: ["This customer is waived in the bill run, so no document can be recorded.", "이 고객은 청구 실행에서 면제되어 문서를 기록할 수 없습니다.", "هذا العميل مُعفى في تشغيل الفوترة، لذا لا يمكن تسجيل أي مستند."],
  unknown: ["The issue step state is unknown, so the action is not offered.", "발행 단계 상태를 알 수 없어 작업을 제공하지 않습니다.", "حالة خطوة الإصدار غير معروفة، لذا لا يُعرض الإجراء."],
  approve_first: ["Record the charge approval in the bill run first; the issue step follows the approval step.", "먼저 청구 실행에서 청구 승인을 기록하세요. 발행 단계는 승인 단계 다음입니다.", "سجّل اعتماد الرسوم في تشغيل الفوترة أولًا؛ تأتي خطوة الإصدار بعد خطوة الاعتماد."],
};

const refusalText: Record<string, Tr> = {
  document_mismatch: [
    "This document does not match this customer's charge in this bill run: its contract, customer, month or charge differs, or the charge approval is not recorded yet. Nothing was recorded.",
    "이 문서는 이 청구 실행의 고객 청구와 맞지 않습니다. 계약·고객·월·청구가 다르거나 청구 승인이 아직 기록되지 않았습니다. 아무것도 기록되지 않았습니다.",
    "هذا المستند لا يطابق رسوم هذا العميل في تشغيل الفوترة: العقد أو العميل أو الشهر أو الرسوم مختلفة، أو لم يُسجَّل اعتماد الرسوم بعد. لم يُسجَّل شيء.",
  ],
  document_not_issued: [
    "This document is not approved, or its issuance record does not match the approved draft. Only an approved document can be recorded as issued. Nothing was recorded.",
    "이 문서는 승인되지 않았거나 발행 기록이 승인된 초안과 맞지 않습니다. 승인된 문서만 발행됨으로 기록할 수 있습니다. 아무것도 기록되지 않았습니다.",
    "هذا المستند غير معتمد، أو أن سجل إصداره لا يطابق المسودة المعتمدة. لا يمكن تسجيل إلا المستند المعتمد كصادر. لم يُسجَّل شيء.",
  ],
  evidence_stale: [
    "The document changed after this page read it. Reload the document and try again. Nothing was recorded.",
    "이 페이지가 읽은 뒤 문서가 바뀌었습니다. 문서를 다시 불러와 다시 시도하세요. 아무것도 기록되지 않았습니다.",
    "تغيّر المستند بعد أن قرأته هذه الصفحة. أعد تحميل المستند وحاول مجددًا. لم يُسجَّل شيء.",
  ],
  invalid_stage: [
    "Another document is already recorded as issued for this customer and still matches the charge, or a later step (delivery or settlement) is already done. Nothing was recorded.",
    "이 고객에는 이미 다른 문서가 발행됨으로 기록되어 있고 그 문서가 여전히 청구와 맞거나, 이후 단계(전달 또는 정산)가 이미 완료되었습니다. 아무것도 기록되지 않았습니다.",
    "مستند آخر مسجّل بالفعل كصادر لهذا العميل ولا يزال يطابق الرسوم، أو أن خطوة لاحقة (التسليم أو التسوية) مكتملة بالفعل. لم يُسجَّل شيء.",
  ],
  issue_evidence_stale: [
    "The document recorded for this customer no longer matches its charge. Recording a current approved document replaces it.",
    "이 고객에 기록된 문서가 더 이상 청구와 맞지 않습니다. 현재 승인된 문서를 기록하면 교체됩니다.",
    "المستند المسجّل لهذا العميل لم يعد يطابق رسومه. يؤدي تسجيل مستند معتمد حالي إلى استبداله.",
  ],
  limit: [
    "This bill run has reached its history limit, so the evidence cannot be recorded or replaced. Nothing was recorded.",
    "이 청구 실행의 이력 한도에 도달해 근거를 기록하거나 교체할 수 없습니다. 아무것도 기록되지 않았습니다.",
    "بلغ تشغيل الفوترة هذا حد السجل، لذا لا يمكن تسجيل الدليل أو استبداله. لم يُسجَّل شيء.",
  ],
  revision_conflict: [
    "The data changed after this page read it. Reload, then try again. Nothing was recorded.",
    "이 페이지가 읽은 뒤 데이터가 바뀌었습니다. 다시 불러온 뒤 다시 시도하세요. 아무것도 기록되지 않았습니다.",
    "تغيّرت البيانات بعد أن قرأتها هذه الصفحة. أعد التحميل ثم حاول مجددًا. لم يُسجَّل شيء.",
  ],
  permission_denied: [
    "You need the closing operation right and document read access to record this. Nothing was recorded.",
    "이 작업을 기록하려면 마감 운영 권한과 문서 조회 권한이 필요합니다. 아무것도 기록되지 않았습니다.",
    "تحتاج إلى صلاحية تشغيل الإقفال وصلاحية قراءة المستندات لتسجيل ذلك. لم يُسجَّل شيء.",
  ],
};

export function invoiceCopy(mode: OperatingProfile) {
  const over = mode === "msp" ? {} : modeText[mode];
  const word = (l: Locale, key: Key) => pick(l, over[key] ?? text[key]);
  return {
    t: (l: Locale, key: Key, values?: Record<string, string | number>) => (values ? fill(word(l, key), values) : word(l, key)),
    raw: word,
    reviewLabel: (l: Locale, r: Review) => pick(l, reviewText[r]),
    runLabel: (l: Locale, s: RunState) => pick(l, (mode === "single_enterprise" ? runEnterprise[s] : undefined) ?? runText[s]),
    gateLabel: (l: Locale, reason: string) => pick(l, gateText[reason] ?? gateText.unknown),
    refusalLabel: (l: Locale, code: string) => (refusalText[code] ? pick(l, refusalText[code]) : runRefusalText(l, code)),
  };
}

export const refusalKeys = Object.keys(refusalText);
export const gateKeys = Object.keys(gateText);
export type InvoiceCopy = ReturnType<typeof invoiceCopy>;
export const useInvoiceCopy = () => invoiceCopy(useOperatingMode().profile);
