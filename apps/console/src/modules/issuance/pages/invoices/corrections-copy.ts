import type { Locale } from "../../../../shared/types";
import type { OperatingProfile } from "../../../../service/api";
import { useOperatingMode } from "../../../../service/context";
import { fill, pick } from "./copy";
import type { CorrectionKind, CorrectionReason, CorrectionState } from "./corrections-api";
import type { ApproveBlock, Blocker, LineProblem, Marker } from "./corrections-model";

type Tr = [string, string, string];

const text = {
  head: ["Corrections", "정정", "التصحيحات"],
  intro: [
    "A closed bill run is never reopened. After close, an issued document changes only by one credit note or by a reissue that names a replacement document. Every correction needs a second person to approve it.",
    "마감된 청구 실행은 다시 열지 않습니다. 마감 후 발행된 문서는 크레딧 노트 1건 또는 대체 문서를 지정한 재발행으로만 바뀝니다. 모든 정정은 다른 사람의 승인이 필요합니다.",
    "لا يُعاد فتح تشغيل الفوترة المُقفل أبدًا. بعد الإقفال، لا يتغيّر المستند الصادر إلا بإشعار دائن واحد أو بإعادة إصدار تحدد مستندًا بديلًا. يحتاج كل تصحيح إلى اعتماد شخص آخر.",
  ],
  rights: [
    "Requesting needs the closing-operator right and document read access; withdrawing needs only the closing-operator right; approving needs the closing-approver right and document read access. The server checks them again.",
    "요청에는 마감 운영 권한과 문서 조회 권한이, 철회에는 마감 운영 권한만, 승인에는 마감 승인 권한과 문서 조회 권한이 필요합니다. 서버가 다시 확인합니다.",
    "يحتاج الطلب إلى صلاحية تشغيل الإقفال وصلاحية قراءة المستندات؛ ويحتاج السحب إلى صلاحية تشغيل الإقفال فقط؛ ويحتاج الاعتماد إلى صلاحية اعتماد الإقفال وصلاحية قراءة المستندات. يتحقق الخادم منها مجددًا.",
  ],
  chainHead: ["Document chain", "문서 체인", "سلسلة المستندات"],
  chainNone: ["This document has no correction yet.", "이 문서에는 아직 정정이 없습니다.", "لا يوجد تصحيح لهذا المستند بعد."],
  chainOriginal: ["Original", "원본", "الأصل"],
  chainReissue: ["Reissue {n}", "재발행 {n}", "إعادة الإصدار {n}"],
  chainThis: ["This document", "이 문서", "هذا المستند"],
  chainReplacedBy: ["Replaced by {id}", "{id}(으)로 대체됨", "استُبدل بـ {id}"],
  chainCurrent: ["Current document", "현재 문서", "المستند الحالي"],
  colDocument: ["Document", "문서", "المستند"],
  colInvoiced: ["Document total", "문서 합계", "إجمالي المستند"],
  colCredited: ["Credited", "크레딧 적용액", "المبلغ الدائن"],
  colNet: ["Net of credits", "크레딧 반영 후 금액", "الصافي بعد الإشعارات الدائنة"],
  colState: ["State", "상태", "الحالة"],
  totalsHead: ["Chain totals by currency", "통화별 체인 합계", "إجماليات السلسلة حسب العملة"],
  totalsNote: [
    "Each document counts once: Invoiced is the original, Reissued adds every replacement, Credited adds every credit note, and Net is the current document after its credits.",
    "각 문서는 한 번만 셉니다. 청구액은 원본, 재발행액은 모든 대체 문서, 크레딧 적용액은 모든 크레딧 노트의 합이고, 순 청구액은 크레딧을 반영한 현재 문서 금액입니다.",
    "يُحتسب كل مستند مرة واحدة: المفوتر هو الأصل، والمُعاد إصداره يجمع كل مستند بديل، والدائن يجمع كل إشعار دائن، والصافي هو المستند الحالي بعد إشعاراته الدائنة.",
  ],
  totInvoiced: ["Invoiced", "청구액", "المفوتر"],
  totReissued: ["Reissued", "재발행액", "المُعاد إصداره"],
  totCredited: ["Credited", "크레딧 적용액", "الدائن"],
  totNet: ["Net invoiced after corrections", "정정 후 순 청구액", "صافي المفوتر بعد التصحيحات"],
  notCombined: ["Currencies are never added together.", "서로 다른 통화는 합산하지 않습니다.", "لا تُجمع العملات المختلفة معًا."],
  listHead: ["Corrections of this document", "이 문서의 정정", "تصحيحات هذا المستند"],
  listNone: ["No correction is requested for this document.", "이 문서에 요청된 정정이 없습니다.", "لا يوجد تصحيح مطلوب لهذا المستند."],
  listMore: ["{n} shown; more may exist", "{n}건 표시, 더 있을 수 있습니다.", "عُرض {n}؛ قد يوجد المزيد."],
  listEnd: ["{n} shown; end of list", "{n}건 표시, 목록 끝", "عُرض {n}؛ نهاية القائمة"],
  correctionTitle: ["{kind} {id}", "{kind} {id}", "{kind} {id}"],
  factReason: ["Reason", "사유", "السبب"],
  factEvidence: ["Evidence reference", "근거 참조", "مرجع الدليل"],
  factChange: ["Change", "변경액", "التغيير"],
  factAfter: ["Amount after this correction", "정정 후 금액", "المبلغ بعد هذا التصحيح"],
  factRequested: ["Requested by", "요청자", "طلبه"],
  factRequestedAt: ["Requested at", "요청 시각", "وقت الطلب"],
  factApproved: ["Approved by", "승인자", "اعتمده"],
  factApprovedAt: ["Approved at", "승인 시각", "وقت الاعتماد"],
  factWithdrawnAt: ["Withdrawn at", "철회 시각", "وقت السحب"],
  factReplacement: ["Replacement document", "대체 문서", "المستند البديل"],
  factReplacementTotal: ["Replacement total", "대체 문서 합계", "إجمالي المستند البديل"],
  factDigest: ["Correction digest", "정정 다이제스트", "بصمة التصحيح"],
  creditNote: ["Credit note {id}", "크레딧 노트 {id}", "الإشعار الدائن {id}"],
  creditDated: ["Dated {date}; belongs to the {period} bill run", "{date} 발행, {period} 청구 실행 소속", "بتاريخ {date}؛ يتبع تشغيل الفوترة لشهر {period}"],
  notApplied: ["Not applied to a receivable yet", "아직 미수금에 적용되지 않음", "لم يُطبَّق على مبلغ مستحق بعد"],
  requestLines: ["Requested lines", "요청한 항목", "البنود المطلوبة"],
  colLine: ["Line", "항목", "البند"],
  colAmount: ["Credit amount", "크레딧 금액", "المبلغ الدائن"],
  colTax: ["Tax line", "세금 항목", "بند ضريبي"],
  yes: ["Yes", "예", "نعم"],
  no: ["No", "아니요", "لا"],
  creditAction: ["Request a credit note", "크레딧 노트 요청", "طلب إشعار دائن"],
  reissueAction: ["Request a reissue", "재발행 요청", "طلب إعادة إصدار"],
  approveAction: ["Approve correction", "정정 승인", "اعتماد التصحيح"],
  withdrawAction: ["Withdraw correction", "정정 철회", "سحب التصحيح"],
  creditHelp: [
    "Enter the amount to credit on each line, up to what is left on that line. Leave a line empty to keep it. Tax lines are credited only by the amount you enter; no tax is derived. A document takes one credit note; any later change is a reissue.",
    "항목마다 크레딧할 금액을 남은 금액 이내로 입력하세요. 그대로 둘 항목은 비워 두세요. 세금 항목은 입력한 금액만 크레딧하며 세금을 자동으로 계산하지 않습니다. 문서당 크레딧 노트는 1건이며 이후 변경은 재발행으로 합니다.",
    "أدخل المبلغ الدائن لكل بند، بحد أقصى ما تبقى في ذلك البند. اترك البند فارغًا للإبقاء عليه. تُقيَّد البنود الضريبية دائنةً بالمبلغ الذي تدخله فقط؛ ولا تُشتق أي ضريبة. يقبل المستند إشعارًا دائنًا واحدًا؛ وأي تغيير لاحق يكون بإعادة إصدار.",
  ],
  colRemaining: ["Left to credit", "남은 금액", "المتبقي للقيد الدائن"],
  colEnter: ["Credit on this line", "이 항목 크레딧", "القيد الدائن لهذا البند"],
  fullLine: ["Whole line", "항목 전액", "البند كاملًا"],
  fullLineLabel: ["Credit the whole of line {n}", "{n}번 항목 전액 크레딧", "قيد البند {n} دائنًا بالكامل"],
  creditTotal: ["Credit note total", "크레딧 노트 합계", "إجمالي الإشعار الدائن"],
  creditAfter: ["Document after the credit", "크레딧 후 문서 금액", "المستند بعد القيد الدائن"],
  creditPeriod: ["The credit note belongs to the {period} bill run, the month of the original.", "크레딧 노트는 원본의 월인 {period} 청구 실행에 속합니다.", "يتبع الإشعار الدائن تشغيل الفوترة لشهر {period}، وهو شهر الأصل."],
  continue: ["Continue", "계속", "متابعة"],
  tooManyLines: ["Too many lines for one credit note. Credit fewer lines, or request a reissue.", "크레딧 노트 1건에 항목이 너무 많습니다. 항목을 줄이거나 재발행을 요청하세요.", "بنود كثيرة جدًا لإشعار دائن واحد. قيّد بنودًا أقل دائنًا، أو اطلب إعادة إصدار."],
  chooseReplacement: ["Choose a replacement document first.", "먼저 대체 문서를 선택하세요.", "اختر مستندًا بديلًا أولًا."],
  changeReplacement: ["Change the replacement", "대체 문서 변경", "تغيير المستند البديل"],
  changeLines: ["Change the lines", "항목 변경", "تغيير البنود"],
  cancel: ["Cancel", "취소", "إلغاء"],
  noLine: ["Enter a credit amount on at least one line.", "한 개 이상의 항목에 크레딧 금액을 입력하세요.", "أدخل مبلغًا دائنًا في بند واحد على الأقل."],
  linesWait: ["Load every line of the document first; the credit form needs all lines.", "먼저 문서의 모든 항목을 불러오세요. 크레딧 양식에는 모든 항목이 필요합니다.", "حمّل كل بنود المستند أولًا؛ يحتاج نموذج القيد الدائن إلى كل البنود."],
  reasonField: ["Reason", "사유", "السبب"],
  evidenceField: ["Evidence reference", "근거 참조", "مرجع الدليل"],
  evidenceHint: ["For a customer dispute, paste the correction reference from Inquiries and corrections. Otherwise enter a ticket ID.", "고객 정정 요청은 ‘문의 및 정정’에서 복사한 정정 근거를 붙여 넣으세요. 그 외에는 티켓 ID를 입력하세요.", "لطلب تصحيح من العميل، الصق مرجع التصحيح من الاستفسارات والتصحيحات. وإلا فأدخل معرّف التذكرة."],
  reissueHelp: [
    "A reissue credits everything left on this document and links a replacement document, which becomes the current document. The replacement may be higher than the original. It must already be approved through issuance, for the same contract, month and currency, and not used elsewhere: so a reissue passes two separate four-eyes approvals.",
    "재발행은 이 문서에 남은 금액을 모두 크레딧하고 대체 문서를 연결하며, 대체 문서가 현재 문서가 됩니다. 대체 문서는 원본보다 금액이 커도 됩니다. 같은 계약·월·통화로 발행 승인까지 끝났고 다른 곳에 쓰이지 않은 문서여야 하므로, 재발행은 서로 다른 두 번의 2인 승인을 거칩니다.",
    "تقيّد إعادة الإصدار كل ما تبقى في هذا المستند دائنًا وتربط مستندًا بديلًا يصبح المستند الحالي. قد يكون البديل أعلى من الأصل. يجب أن يكون معتمدًا بالفعل عبر الإصدار، للعقد والشهر والعملة نفسها، وغير مستخدم في مكان آخر: لذا تمر إعادة الإصدار باعتمادين منفصلين من شخصين.",
  ],
  replacementField: ["Replacement document", "대체 문서", "المستند البديل"],
  replacementOption: ["{id} · {total}", "{id} · {total}", "{id} · {total}"],
  replacementNone: [
    "No replacement document is available. Submit a new document for this contract and month, have it approved in the approval inbox, then return here.",
    "사용할 수 있는 대체 문서가 없습니다. 이 계약과 월의 새 문서를 제출하고 승인함에서 승인받은 뒤 다시 오세요.",
    "لا يتوفر مستند بديل. أرسل مستندًا جديدًا لهذا العقد والشهر، واحصل على اعتماده في صندوق الاعتماد، ثم عد إلى هنا.",
  ],
  replacementPartial: [
    "Replacement documents could not be listed because closing or issuance could not be read. Try again later.",
    "마감 또는 발행 정보를 읽지 못해 대체 문서를 표시할 수 없습니다. 나중에 다시 시도하세요.",
    "تعذّر عرض المستندات البديلة لأن الإقفال أو الإصدار لم يُقرأ. حاول لاحقًا.",
  ],
  recordedBasis: ["recorded by the server", "서버에 기록된 값", "قيمة مسجّلة في الخادم"],
  nothingEntered: ["Nothing entered yet", "아직 입력하지 않음", "لم يُدخل شيء بعد"],
  loadLines: ["Load more lines ({n} of {total} loaded)", "항목 더 불러오기({total}개 중 {n}개 불러옴)", "تحميل مزيد من البنود (حُمّل {n} من {total})"],
  linesFailed: ["The next lines could not be read. Try again.", "다음 항목을 읽지 못했습니다. 다시 시도하세요.", "تعذّرت قراءة البنود التالية. حاول مجددًا."],
  monthLink: ["All corrections of {period}", "{period} 전체 정정", "كل تصحيحات {period}"],
  markersUnknown: ["Correction markers could not be read, so they are unknown.", "정정 표시를 읽지 못해 알 수 없는 상태입니다.", "تعذّرت قراءة مؤشرات التصحيح، لذا هي غير معروفة."],
  approvedBy: ["approved by {who}", "승인자 {who}", "اعتمده {who}"],
  submittedAt: ["submitted {at}", "{at} 제출", "أُرسل {at}"],
  chainOf: ["Document chain of {root}", "{root} 문서 체인", "سلسلة مستندات {root}"],
  reissueCredit: ["Credited on this document", "이 문서에 크레딧되는 금액", "المبلغ الدائن على هذا المستند"],
  reissueNew: ["New current document", "새 현재 문서", "المستند الحالي الجديد"],
  approveNote: [
    "Approving applies the correction in one step: the credit note is recorded and, for a reissue, the replacement becomes the current document. It cannot be undone; a later change is another correction.",
    "승인하면 정정이 한 번에 적용됩니다. 크레딧 노트가 기록되고, 재발행이면 대체 문서가 현재 문서가 됩니다. 되돌릴 수 없으며 이후 변경은 새 정정으로 합니다.",
    "يطبّق الاعتماد التصحيح في خطوة واحدة: يُسجَّل الإشعار الدائن، وفي إعادة الإصدار يصبح البديل المستند الحالي. لا يمكن التراجع عنه؛ وأي تغيير لاحق يكون تصحيحًا آخر.",
  ],
  withdrawNote: ["Withdrawing leaves the document unchanged. You can request a new correction afterwards.", "철회하면 문서는 바뀌지 않습니다. 이후 새 정정을 요청할 수 있습니다.", "يترك السحب المستند دون تغيير. يمكنك طلب تصحيح جديد بعد ذلك."],
  synthetic: ["Synthetic records. Credit notes are not numbered or sent yet.", "합성 기록입니다. 크레딧 노트는 아직 번호가 부여되거나 발송되지 않습니다.", "سجلات اصطناعية. لا تُرقَّم الإشعارات الدائنة ولا تُرسَل بعد."],
  requested: ["Correction {id} requested. It waits for another person's approval.", "정정 {id}을(를) 요청했습니다. 다른 사람의 승인을 기다립니다.", "طُلب التصحيح {id}. ينتظر اعتماد شخص آخر."],
  approved: ["Correction {id} approved and applied.", "정정 {id}을(를) 승인하고 적용했습니다.", "اعتُمد التصحيح {id} وطُبّق."],
  withdrawn: ["Correction {id} withdrawn. The document is unchanged.", "정정 {id}을(를) 철회했습니다. 문서는 바뀌지 않았습니다.", "سُحب التصحيح {id}. لم يتغيّر المستند."],
  refused: ["Not recorded", "기록되지 않음", "لم يُسجَّل"],
  reload: ["Reload", "다시 불러오기", "إعادة التحميل"],
  readFailed: ["Corrections could not be read, so they are unknown, not none. Actions are not offered.", "정정을 읽지 못해 없음이 아니라 알 수 없는 상태입니다. 작업을 제공하지 않습니다.", "تعذّرت قراءة التصحيحات، لذا هي غير معروفة وليست معدومة. لا تُعرض الإجراءات."],
  readDenied: ["You cannot read corrections. Reading needs a closing right.", "정정을 조회할 수 없습니다. 조회에는 마감 권한이 필요합니다.", "لا يمكنك قراءة التصحيحات. تحتاج القراءة إلى صلاحية إقفال."],
  loading: ["Reading corrections…", "정정을 읽는 중…", "جارٍ قراءة التصحيحات…"],
  goHead: ["Open the current document {id}", "현재 문서 {id} 열기", "فتح المستند الحالي {id}"],
  marker: ["Correction: {state}", "정정: {state}", "التصحيح: {state}"],
  monthScope: ["Corrections scope", "정정 범위", "نطاق التصحيحات"],
  month: ["Month", "월", "الشهر"],
  refresh: ["Refresh", "새로 고침", "تحديث"],
  monthNoDocuments: ["No documents yet, so there is nothing to correct. This is not a zero amount.", "아직 문서가 없어 정정할 대상이 없습니다. 금액이 0이라는 뜻이 아닙니다.", "لا توجد مستندات بعد، لذا لا يوجد ما يُصحَّح. هذا ليس مبلغًا صفريًا."],
  monthNoRun: ["There is no bill run for {period}, so nothing is closed or corrected.", "{period} 청구 실행이 없어 마감되거나 정정된 것이 없습니다.", "لا يوجد تشغيل فوترة لشهر {period}، لذا لا يوجد ما أُقفل أو صُحّح."],
  monthTitle: ["Corrections, {period}", "{period} 정정", "التصحيحات، {period}"],
  openRun: ["Open the {period} bill run", "{period} 청구 실행 열기", "فتح تشغيل الفوترة لشهر {period}"],
  monthIntro: [
    "Corrections of this closed month: every credit note and reissue, each chain from the original to the current document, and the totals per currency. To approve or withdraw, open the document.",
    "마감된 이 달의 정정입니다. 모든 크레딧 노트와 재발행, 원본부터 현재 문서까지의 체인, 통화별 합계를 보여 줍니다. 승인하거나 철회하려면 문서를 여세요.",
    "تصحيحات هذا الشهر المُقفل: كل إشعار دائن وإعادة إصدار، وكل سلسلة من الأصل إلى المستند الحالي، والإجماليات حسب العملة. للاعتماد أو السحب، افتح المستند.",
  ],
  monthNone: ["No document of this month has been corrected.", "이 달에 정정된 문서가 없습니다.", "لم يُصحَّح أي مستند لهذا الشهر."],
  monthList: ["Corrections", "정정 목록", "قائمة التصحيحات"],
  monthNoRows: ["No correction is requested in this month.", "이 달에 요청된 정정이 없습니다.", "لا يوجد تصحيح مطلوب في هذا الشهر."],
  openToAct: ["Open document {id} to approve or withdraw", "문서 {id}을(를) 열어 승인 또는 철회", "افتح المستند {id} للاعتماد أو السحب"],
  openDocument: ["Open document {id}", "문서 {id} 열기", "فتح المستند {id}"],
  monthPartial: [
    "Changed charges and unused documents could not be read, so they are unknown, not none. The corrections above are complete.",
    "변경된 청구와 사용되지 않은 문서를 읽지 못해 없음이 아니라 알 수 없는 상태입니다. 위의 정정은 빠짐없이 표시됩니다.",
    "تعذّرت قراءة الرسوم المتغيّرة والمستندات غير المستخدمة، لذا هي غير معروفة وليست معدومة. التصحيحات أعلاه كاملة.",
  ],
  suggestedHead: ["Charges that changed after close", "마감 후 바뀐 청구", "رسوم تغيّرت بعد الإقفال"],
  suggestedNone: ["No charge of this month changed after close.", "마감 후 바뀐 이달 청구가 없습니다.", "لم تتغيّر أي رسوم لهذا الشهر بعد الإقفال."],
  suggestedItem: ["The current charge differs from the closed one for contract", "현재 청구가 마감 시점과 다른 계약:", "تختلف الرسوم الحالية عن الرسوم المُقفلة للعقد"],
  unlinkedHead: ["Approved documents not yet used", "아직 쓰이지 않은 승인 문서", "مستندات معتمدة لم تُستخدم بعد"],
  unlinkedNone: ["Every approved document of this month is issued or under correction.", "이 달의 승인 문서는 모두 발행되었거나 정정 중입니다.", "كل مستند معتمد لهذا الشهر صادر أو قيد التصحيح."],
  unlinkedNote: ["An approved document that is neither the issued document nor part of a correction can be named as a reissue replacement.", "발행 문서도 아니고 정정에도 쓰이지 않은 승인 문서는 재발행의 대체 문서로 지정할 수 있습니다.", "يمكن تحديد المستند المعتمد الذي ليس المستند الصادر ولا جزءًا من تصحيح كمستند بديل لإعادة إصدار."],
} satisfies Record<string, Tr>;

export type CKey = keyof typeof text;

const modeText: Record<Exclude<OperatingProfile, "msp">, Partial<Record<CKey, Tr>>> = {
  single_enterprise: {
    intro: [
      "A closed internal cost run is never reopened. After close, an issued statement changes only by one credit note or by a reissue that names a replacement statement. Every correction needs a second person to approve it.",
      "마감된 내부 비용 정산은 다시 열지 않습니다. 마감 후 발행된 명세서는 크레딧 노트 1건 또는 대체 명세서를 지정한 재발행으로만 바뀝니다. 모든 정정은 다른 사람의 승인이 필요합니다.",
      "لا يُعاد فتح احتساب التكاليف الداخلية المُقفل أبدًا. بعد الإقفال، لا يتغيّر الكشف الصادر إلا بإشعار دائن واحد أو بإعادة إصدار تحدد كشفًا بديلًا. يحتاج كل تصحيح إلى اعتماد شخص آخر.",
    ],
    creditDated: ["Dated {date}; belongs to the {period} internal cost run", "{date} 발행, {period} 내부 비용 정산 소속", "بتاريخ {date}؛ يتبع احتساب التكاليف الداخلية لشهر {period}"],
    creditPeriod: ["The credit note belongs to the {period} internal cost run, the month of the original.", "크레딧 노트는 원본의 월인 {period} 내부 비용 정산에 속합니다.", "يتبع الإشعار الدائن احتساب التكاليف الداخلية لشهر {period}، وهو شهر الأصل."],
    notApplied: ["Not applied to an internal cost balance yet", "아직 내부 부담 잔액에 적용되지 않음", "لم يُطبَّق على رصيد توزيع داخلي بعد"],
    totInvoiced: ["Internal statement amount", "명세서상 내부 부담액", "مبلغ كشف التكاليف الداخلية"],
    totNet: ["Net internal share after corrections", "정정 후 순 내부 부담액", "صافي الحصة الداخلية بعد التصحيحات"],
    monthNoRun: ["There is no internal cost run for {period}, so nothing is closed or corrected.", "{period} 내부 비용 정산이 없어 마감되거나 정정된 것이 없습니다.", "لا يوجد احتساب داخلي للتكاليف لشهر {period}، لذا لا يوجد ما أُقفل أو صُحّح."],
    openRun: ["Open the {period} internal cost run", "{period} 내부 비용 정산 열기", "فتح احتساب التكاليف الداخلية لشهر {period}"],
    monthNoDocuments: ["No statements yet, so there is nothing to correct. This is not a zero amount.", "아직 명세서가 없어 정정할 대상이 없습니다. 금액이 0이라는 뜻이 아닙니다.", "لا توجد كشوف بعد، لذا لا يوجد ما يُصحَّح. هذا ليس مبلغًا صفريًا."],
  },
  group: {},
};

const blockerText: Record<Blocker, Tr> = {
  loading: ["Reading the bill run and corrections…", "청구 실행과 정정을 읽는 중…", "جارٍ قراءة تشغيل الفوترة والتصحيحات…"],
  unread: ["Corrections could not be read, so no action is offered. Reload the page.", "정정을 읽지 못해 작업을 제공하지 않습니다. 페이지를 다시 불러오세요.", "تعذّرت قراءة التصحيحات، لذا لا يُعرض أي إجراء. أعد تحميل الصفحة."],
  not_issued: ["Only an approved document can be corrected.", "승인된 문서만 정정할 수 있습니다.", "لا يمكن تصحيح إلا المستند المعتمد."],
  run_open: [
    "Corrections exist only after close. This month's bill run is still open: change the charge or the document there, then close the month in the bill run.",
    "정정은 마감 후에만 있습니다. 이번 달 청구 실행이 아직 열려 있으니 청구나 문서를 그곳에서 바꾼 뒤 청구 실행에서 월을 마감하세요.",
    "التصحيحات متاحة بعد الإقفال فقط. لا يزال تشغيل الفوترة لهذا الشهر مفتوحًا: غيّر الرسوم أو المستند هناك، ثم أقفل الشهر في تشغيل الفوترة.",
  ],
  run_unknown: ["The bill run state is unknown, so corrections are not offered.", "청구 실행 상태를 알 수 없어 정정을 제공하지 않습니다.", "حالة تشغيل الفوترة غير معروفة، لذا لا تُعرض التصحيحات."],
  not_recorded: ["Record this document as issued for the bill run first; only the issued document of a closed month is corrected.", "먼저 이 문서를 청구 실행에 발행됨으로 기록하세요. 마감된 월의 발행 문서만 정정합니다.", "سجّل هذا المستند كصادر لتشغيل الفوترة أولًا؛ لا يُصحَّح إلا المستند الصادر لشهر مُقفل."],
  replaced: ["This document was replaced by a reissue. Correct the current document instead.", "이 문서는 재발행으로 대체되었습니다. 현재 문서를 정정하세요.", "استُبدل هذا المستند بإعادة إصدار. صحّح المستند الحالي بدلًا منه."],
  pending: ["A correction of this document waits for approval. Approve or withdraw it first.", "이 문서의 정정이 승인을 기다리고 있습니다. 먼저 승인하거나 철회하세요.", "ينتظر تصحيح لهذا المستند الاعتماد. اعتمده أو اسحبه أولًا."],
  credit_used: ["This document already has its one credit note. Request a reissue for any further change.", "이 문서에는 이미 크레딧 노트 1건이 있습니다. 추가 변경은 재발행을 요청하세요.", "لهذا المستند إشعاره الدائن الوحيد بالفعل. اطلب إعادة إصدار لأي تغيير إضافي."],
  not_evidence: [
    "This approved document is not the one recorded as issued for the closed month, so it is not corrected. Correct the recorded document, or name this one as a reissue replacement.",
    "이 승인 문서는 마감된 월에 발행으로 기록된 문서가 아니어서 정정 대상이 아닙니다. 기록된 문서를 정정하거나 이 문서를 재발행의 대체 문서로 지정하세요.",
    "هذا المستند المعتمد ليس المسجّل كصادر للشهر المُقفل، لذا لا يُصحَّح. صحّح المستند المسجّل، أو حدّد هذا المستند بديلًا في إعادة إصدار.",
  ],
  month_unread: ["The month's corrections could not be read, so no request is offered. Reload the page.", "이 달의 정정을 읽지 못해 요청을 제공하지 않습니다. 페이지를 다시 불러오세요.", "تعذّرت قراءة تصحيحات الشهر، لذا لا يُعرض أي طلب. أعد تحميل الصفحة."],
  replacement_unknown: [
    "Replacement documents could not be listed because closing or issuance could not be read, so a reissue is not offered. Try again later.",
    "마감 또는 발행 정보를 읽지 못해 대체 문서를 알 수 없으므로 재발행을 제공하지 않습니다. 나중에 다시 시도하세요.",
    "تعذّر عرض المستندات البديلة لأن الإقفال أو الإصدار لم يُقرأ، لذا لا تُعرض إعادة الإصدار. حاول لاحقًا.",
  ],
  no_replacement: [
    "A reissue needs a replacement: an approved, unused document of the same contract, month and currency. Submit one and have it approved in the approval inbox, then return here.",
    "재발행에는 같은 계약·월·통화로 승인되고 쓰이지 않은 대체 문서가 필요합니다. 문서를 제출해 승인함에서 승인받은 뒤 다시 오세요.",
    "تحتاج إعادة الإصدار إلى بديل: مستند معتمد وغير مستخدم للعقد والشهر والعملة نفسها. أرسل مستندًا واحصل على اعتماده في صندوق الاعتماد، ثم عد إلى هنا.",
  ],
  nothing_left: ["Nothing is left to credit on this document. Request a reissue to bill it again.", "이 문서에는 크레딧할 금액이 남아 있지 않습니다. 다시 청구하려면 재발행을 요청하세요.", "لم يتبقَّ شيء للقيد الدائن في هذا المستند. اطلب إعادة إصدار لفوترته مجددًا."],
};

const blockerEnterprise: Partial<Record<Blocker, Tr>> = {
  loading: ["Reading the internal cost run and corrections…", "내부 비용 정산과 정정을 읽는 중…", "جارٍ قراءة احتساب التكاليف الداخلية والتصحيحات…"],
  run_open: [
    "Corrections exist only after close. This month's internal cost run is still open: change the charge or the statement there, then close the month in the internal cost run.",
    "정정은 마감 후에만 있습니다. 이번 달 내부 비용 정산이 아직 열려 있으니 청구나 명세서를 그곳에서 바꾼 뒤 월을 마감하세요.",
    "التصحيحات متاحة بعد الإقفال فقط. لا يزال احتساب التكاليف الداخلية لهذا الشهر مفتوحًا: غيّر الرسوم أو الكشف هناك، ثم أقفل الشهر.",
  ],
  run_unknown: ["The internal cost run state is unknown, so corrections are not offered.", "내부 비용 정산 상태를 알 수 없어 정정을 제공하지 않습니다.", "حالة احتساب التكاليف الداخلية غير معروفة، لذا لا تُعرض التصحيحات."],
  no_replacement: [
    "A reissue needs a replacement: an approved, unused statement of the same contract, month and currency. Submit one and have it approved in the approval inbox, then return here.",
    "재발행에는 같은 계약·월·통화로 승인되고 쓰이지 않은 대체 명세서가 필요합니다. 명세서를 제출해 승인함에서 승인받은 뒤 다시 오세요.",
    "تحتاج إعادة الإصدار إلى بديل: كشف معتمد وغير مستخدم للعقد والشهر والعملة نفسها. أرسل كشفًا واحصل على اعتماده في صندوق الاعتماد، ثم عد إلى هنا.",
  ],
  not_recorded: ["Record this statement as issued for the internal cost run first; only the issued statement of a closed month is corrected.", "먼저 이 명세서를 내부 비용 정산에 발행됨으로 기록하세요. 마감된 월의 발행 명세서만 정정합니다.", "سجّل هذا الكشف كصادر لاحتساب التكاليف الداخلية أولًا؛ لا يُصحَّح إلا الكشف الصادر لشهر مُقفل."],
};

const approveText: Record<Exclude<ApproveBlock, "">, Tr> = {
  requester: ["You requested this correction, so another person must approve it.", "이 정정을 요청한 사람이므로 다른 사람이 승인해야 합니다.", "أنت طلبت هذا التصحيح، لذا يجب أن يعتمده شخص آخر."],
  original_approver: ["You approved the original document, so another person must approve this correction.", "원본 문서를 승인한 사람이므로 다른 사람이 이 정정을 승인해야 합니다.", "أنت اعتمدت المستند الأصلي، لذا يجب أن يعتمد شخص آخر هذا التصحيح."],
  replacement_person: ["You submitted or approved the replacement document, so another person must approve this reissue.", "대체 문서를 제출하거나 승인한 사람이므로 다른 사람이 이 재발행을 승인해야 합니다.", "أنت أرسلت المستند البديل أو اعتمدته، لذا يجب أن يعتمد شخص آخر إعادة الإصدار هذه."],
};

const withdrawOther: Tr = ["Only the requester, {who}, can withdraw this correction.", "요청자 {who}만 이 정정을 철회할 수 있습니다.", "لا يمكن سحب هذا التصحيح إلا لمقدّم الطلب {who}."];

const kindText: Record<CorrectionKind, Tr> = {
  credit: ["Credit note", "크레딧 노트", "إشعار دائن"],
  reissue: ["Reissue", "재발행", "إعادة إصدار"],
};

const stateText: Record<CorrectionState, Tr> = {
  requested: ["Waiting for approval", "승인 대기", "بانتظار الاعتماد"],
  applied: ["Applied", "적용됨", "مُطبَّق"],
  withdrawn: ["Withdrawn", "철회됨", "مسحوب"],
};

const reasonText: Record<CorrectionReason, Tr> = {
  late_source: ["Late source data", "늦게 도착한 원천 데이터", "بيانات مصدر متأخرة"],
  retroactive_change: ["Retroactive change", "소급 변경", "تغيير بأثر رجعي"],
  quantity_error: ["Quantity error", "수량 오류", "خطأ في الكمية"],
  price_error: ["Price error", "단가 오류", "خطأ في السعر"],
  other: ["Other", "기타", "أخرى"],
};

const markerText: Record<Exclude<Marker, "">, Tr> = {
  pending: ["waiting for approval", "승인 대기", "بانتظار الاعتماد"],
  credited: ["credited", "크레딧 적용됨", "قُيّد دائنًا"],
  replaced: ["replaced by a reissue", "재발행으로 대체됨", "استُبدل بإعادة إصدار"],
  replacement: ["reissued document", "재발행 문서", "مستند مُعاد إصداره"],
};

const lineProblemText: Record<Exclude<LineProblem, "">, Tr> = {
  format: ["Enter a positive amount, for example 12.50.", "양수 금액을 입력하세요. 예: 12.50", "أدخل مبلغًا موجبًا، مثل 12.50."],
  scale: ["Use at most {scale} decimal places, as on the document.", "문서와 같이 소수점 이하 {scale}자리까지 입력하세요.", "استخدم {scale} منازل عشرية على الأكثر، كما في المستند."],
  zero: ["Enter an amount above zero, or leave the line empty.", "0보다 큰 금액을 입력하거나 항목을 비워 두세요.", "أدخل مبلغًا أكبر من الصفر، أو اترك البند فارغًا."],
  exceeds: ["At most {remaining} is left on this line.", "이 항목에 남은 금액은 최대 {remaining}입니다.", "المتبقي في هذا البند {remaining} على الأكثر."],
};

const refusalText: Record<string, Tr> = {
  run_not_closed: ["The bill run of this month is not closed. Corrections exist only after close.", "이번 달 청구 실행이 마감되지 않았습니다. 정정은 마감 후에만 있습니다.", "تشغيل الفوترة لهذا الشهر غير مُقفل. التصحيحات متاحة بعد الإقفال فقط."],
  document_not_evidence: ["This document is not the issued document recorded for the closed month. Correct the recorded document instead.", "이 문서는 마감된 월에 기록된 발행 문서가 아닙니다. 기록된 문서를 정정하세요.", "هذا المستند ليس المستند الصادر المسجّل للشهر المُقفل. صحّح المستند المسجّل بدلًا منه."],
  document_not_issued: ["The document is not approved, or its issuance record does not match.", "문서가 승인되지 않았거나 발행 기록이 맞지 않습니다.", "المستند غير معتمد، أو أن سجل إصداره غير مطابق."],
  original_replaced: ["This document was replaced by a reissue. Correct the current document.", "이 문서는 재발행으로 대체되었습니다. 현재 문서를 정정하세요.", "استُبدل هذا المستند بإعادة إصدار. صحّح المستند الحالي."],
  correction_pending: ["Another correction of this document waits for approval.", "이 문서의 다른 정정이 승인을 기다리고 있습니다.", "ينتظر تصحيح آخر لهذا المستند الاعتماد."],
  credit_used: ["This document already has its one credit note. Request a reissue instead.", "이 문서에는 이미 크레딧 노트 1건이 있습니다. 재발행을 요청하세요.", "لهذا المستند إشعاره الدائن الوحيد بالفعل. اطلب إعادة إصدار بدلًا من ذلك."],
  line_unknown: ["A line number is not on this document. Reload and enter the lines again.", "문서에 없는 항목 번호가 있습니다. 다시 불러와 항목을 다시 입력하세요.", "رقم بند غير موجود في هذا المستند. أعد التحميل وأدخل البنود مجددًا."],
  line_exceeds_remaining: ["A line amount is more than is left on that line.", "항목 금액이 그 항목에 남은 금액보다 큽니다.", "مبلغ بند أكبر مما تبقى في ذلك البند."],
  scale_mismatch: ["An amount has more decimal places than the document.", "금액의 소수 자릿수가 문서보다 많습니다.", "مبلغ فيه منازل عشرية أكثر من المستند."],
  replacement_not_issued: ["The replacement document is not approved through issuance.", "대체 문서가 발행 승인을 받지 않았습니다.", "المستند البديل غير معتمد عبر الإصدار."],
  replacement_not_current: ["The replacement was not built from the current charge of this contract and month.", "대체 문서가 이 계약과 월의 현재 청구로 작성되지 않았습니다.", "لم يُبنَ البديل من الرسوم الحالية لهذا العقد والشهر."],
  replacement_in_use: ["The replacement document is already used by another correction or as issue evidence.", "대체 문서가 이미 다른 정정이나 발행 근거로 쓰이고 있습니다.", "المستند البديل مستخدم بالفعل في تصحيح آخر أو كدليل إصدار."],
  replacement_mismatch: ["The replacement differs in contract, customer, entity, currency, precision, month or exchange-rate snapshot.", "대체 문서의 계약·고객·법인·통화·정밀도·월·환율 스냅숏이 다릅니다.", "يختلف البديل في العقد أو العميل أو الكيان أو العملة أو الدقة أو الشهر أو لقطة سعر الصرف."],
  correction_applied: ["This correction is already applied.", "이 정정은 이미 적용되었습니다.", "هذا التصحيح مُطبَّق بالفعل."],
  not_requested: ["This correction is not waiting for approval any more.", "이 정정은 더 이상 승인 대기 상태가 아닙니다.", "لم يعد هذا التصحيح بانتظار الاعتماد."],
  not_requester: ["Only the requester can withdraw this correction.", "요청자만 이 정정을 철회할 수 있습니다.", "لا يمكن سحب هذا التصحيح إلا لمقدّم الطلب."],
  limit: ["A correction limit is reached for this workspace or chain.", "이 작업 공간 또는 체인의 정정 한도에 도달했습니다.", "بُلغ حد التصحيحات لمساحة العمل هذه أو السلسلة."],
  self_approval_denied: ["You cannot approve this correction: the requester, the original's approver and the replacement's submitter or approver cannot approve.", "이 정정을 승인할 수 없습니다. 요청자, 원본 승인자, 대체 문서 제출자·승인자는 승인할 수 없습니다.", "لا يمكنك اعتماد هذا التصحيح: لا يعتمده مقدّم الطلب ولا معتمد الأصل ولا مُرسِل البديل أو معتمده."],
  evidence_stale: ["A document changed after this page read it. Reload and check again.", "이 페이지가 읽은 뒤 문서가 바뀌었습니다. 다시 불러와 확인하세요.", "تغيّر مستند بعد أن قرأته هذه الصفحة. أعد التحميل وتحقق مجددًا."],
  invalid_stage: ["This correction ID was already used for a different request, or the correction changed state. Reload.", "이 정정 ID가 이미 다른 요청에 쓰였거나 정정 상태가 바뀌었습니다. 다시 불러오세요.", "استُخدم معرّف التصحيح هذا لطلب مختلف، أو تغيّرت حالة التصحيح. أعد التحميل."],
  permission_denied: ["You need the closing right for this action and document read access.", "이 작업의 마감 권한과 문서 조회 권한이 필요합니다.", "تحتاج إلى صلاحية الإقفال لهذا الإجراء وصلاحية قراءة المستندات."],
  dependency_unavailable: ["Corrections are unavailable right now, for example during a trust hold. Try again later.", "지금은 정정을 사용할 수 없습니다(예: 신뢰 보류 중). 나중에 다시 시도하세요.", "التصحيحات غير متاحة الآن، مثلًا أثناء تعليق الثقة. حاول لاحقًا."],
  prerequisite_failed: ["A condition for this action is not met any more. Reload and check the document and its corrections.", "이 작업의 조건이 더 이상 충족되지 않습니다. 다시 불러와 문서와 정정을 확인하세요.", "لم يعد أحد شروط هذا الإجراء مستوفى. أعد التحميل وتحقق من المستند وتصحيحاته."],
  invalid_request: ["The request was not in the form the server accepts. Reload and enter it again.", "요청이 서버가 받는 형식이 아닙니다. 다시 불러와 다시 입력하세요.", "لم يكن الطلب بالصيغة التي يقبلها الخادم. أعد التحميل وأدخله مجددًا."],
  unsupported_capability: ["Corrections are not available in this installation yet; they need the sample seed or a configured issuance module.", "이 설치 환경에서는 아직 정정을 쓸 수 없습니다. 샘플 시드나 구성된 발행 모듈이 필요합니다.", "التصحيحات غير متاحة في هذا التثبيت بعد؛ تحتاج إلى بيانات العينة أو وحدة إصدار مُهيّأة."],
  authority_unavailable: ["The right to act could not be checked right now. Try again later.", "지금은 작업 권한을 확인할 수 없습니다. 나중에 다시 시도하세요.", "تعذّر التحقق من صلاحية الإجراء الآن. حاول لاحقًا."],
  internal_error: ["The server failed while handling the request. Try again later; if it repeats, give the reference to support.", "서버가 요청을 처리하다 실패했습니다. 나중에 다시 시도하고, 반복되면 참조 번호를 지원팀에 전달하세요.", "فشل الخادم أثناء معالجة الطلب. حاول لاحقًا؛ وإن تكرر ذلك، أعطِ المرجع للدعم."],
  revision_conflict: ["The data changed after this page read it. Reload, then try again.", "이 페이지가 읽은 뒤 데이터가 바뀌었습니다. 다시 불러온 뒤 다시 시도하세요.", "تغيّرت البيانات بعد أن قرأتها هذه الصفحة. أعد التحميل ثم حاول مجددًا."],
};

const refusalMode: Record<Exclude<OperatingProfile, "msp">, Partial<Record<string, Tr>>> = {
  single_enterprise: {
    run_not_closed: ["The internal cost run of this month is not closed. Corrections exist only after close.", "이번 달 내부 비용 정산이 마감되지 않았습니다. 정정은 마감 후에만 있습니다.", "احتساب التكاليف الداخلية لهذا الشهر غير مُقفل. التصحيحات متاحة بعد الإقفال فقط."],
    replacement_mismatch: ["The replacement differs in contract, department, entity, currency, precision, month or exchange-rate snapshot.", "대체 명세서의 계약·부서·법인·통화·정밀도·월·환율 스냅숏이 다릅니다.", "يختلف البديل في العقد أو القسم أو الكيان أو العملة أو الدقة أو الشهر أو لقطة سعر الصرف."],
  },
  group: {
    replacement_mismatch: ["The replacement differs in contract, group company, entity, currency, precision, month or exchange-rate snapshot.", "대체 문서의 계약·계열사·법인·통화·정밀도·월·환율 스냅숏이 다릅니다.", "يختلف البديل في العقد أو شركة المجموعة أو الكيان أو العملة أو الدقة أو الشهر أو لقطة سعر الصرف."],
  },
};

const nothingRecorded: Tr = ["Nothing was recorded.", "아무것도 기록되지 않았습니다.", "لم يُسجَّل شيء."];
const otherRefusal: Tr = ["The server refused the request ({code}).", "서버가 요청을 거절했습니다({code}).", "رفض الخادم الطلب ({code})."];

export function correctionCopy(mode: OperatingProfile) {
  const over = mode === "msp" ? {} : modeText[mode];
  const word = (l: Locale, key: CKey) => pick(l, over[key] ?? text[key]);
  return {
    c: (l: Locale, key: CKey, values?: Record<string, string | number>) => (values ? fill(word(l, key), values) : word(l, key)),
    blocker: (l: Locale, b: Blocker) => pick(l, (mode === "single_enterprise" ? blockerEnterprise[b] : undefined) ?? blockerText[b]),
    approveBlocked: (l: Locale, b: Exclude<ApproveBlock, "">) => pick(l, approveText[b]),
    withdrawOther: (l: Locale, who: string) => fill(pick(l, withdrawOther), { who }),
    kind: (l: Locale, k: CorrectionKind) => pick(l, kindText[k]),
    state: (l: Locale, s: CorrectionState) => pick(l, stateText[s]),
    reason: (l: Locale, r: string) => (r in reasonText ? pick(l, reasonText[r as CorrectionReason]) : r),
    marker: (l: Locale, m: Exclude<Marker, "">) => fill(word(l, "marker"), { state: pick(l, markerText[m]) }),
    lineProblem: (l: Locale, p: Exclude<LineProblem, "">, values: Record<string, string | number>) => fill(pick(l, lineProblemText[p]), values),
    refusal: (l: Locale, code: string) => {
      const words = (mode === "msp" ? undefined : refusalMode[mode][code]) ?? refusalText[code];
      return `${words ? pick(l, words) : fill(pick(l, otherRefusal), { code })} ${pick(l, nothingRecorded)}`;
    },
  };
}

export const correctionRefusalKeys = Object.keys(refusalText);
export type CorrectionCopy = ReturnType<typeof correctionCopy>;
export const useCorrectionCopy = () => correctionCopy(useOperatingMode().profile);
