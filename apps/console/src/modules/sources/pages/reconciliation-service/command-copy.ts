import type { Locale } from "../../../../shared/types";
import type { RunActionKind, Unavailable } from "./model";

type W = [string, string, string];
const t = (l: Locale, w: W) => (l === "ko" ? w[1] : l === "ar" ? w[2] : w[0]);
const fill = (text: string, values: Record<string, string | number>) => text.replace(/\{(\w+)\}/g, (_, k: string) => String(values[k] ?? ""));

const words = {
  actions: ["Actions", "작업", "الإجراءات"],
  actionsNote: [
    "The server checks each step when you send it; a step offered here can still be refused.",
    "각 작업은 보낼 때 서버가 확인합니다. 여기에 표시된 작업도 거부될 수 있습니다.",
    "يتحقق الخادم من كل خطوة عند إرسالها؛ وقد تُرفض خطوة معروضة هنا.",
  ],
  open: ["Open a run", "실행 시작", "فتح تشغيل"],
  lineAdd: ["Add an explanation line", "설명 항목 추가", "إضافة بند تفسير"],
  lineCheck: ["Check a line against the document", "문서와 항목 대조", "مطابقة بند مع المستند"],
  close: ["Close the run", "실행 종료", "إغلاق التشغيل"],
  reopen: ["Reopen to add lines", "항목 추가를 위해 다시 열기", "إعادة الفتح لإضافة بنود"],
  openNote: [
    "Opening computes the internal side now, within the synchronous row limit. If it cannot be computed, the run still opens and the reason is shown.",
    "실행을 시작하면 동기 행 한도 안에서 내부 측을 바로 계산합니다. 계산할 수 없어도 실행은 시작되며 그 사유가 표시됩니다.",
    "يحسب فتح التشغيل الجانب الداخلي فورًا ضمن حدّ الصفوف المتزامن. إن تعذّر الحساب يُفتح التشغيل مع عرض السبب.",
  ],
  lineAddNote: [
    "A person adding a line does not check it; the server compares it with the document when asked.",
    "항목을 추가한 사람이 대조하는 것이 아닙니다. 요청하면 서버가 문서와 비교합니다.",
    "من يضيف البند لا يطابقه؛ يقارنه الخادم بالمستند عند الطلب.",
  ],
  lineCheckNote: [
    "The server compares this line with the current document record.",
    "서버가 이 항목을 현재 문서 레코드와 비교합니다.",
    "يقارن الخادم هذا البند بسجل المستند الحالي.",
  ],
  closeNote: ["Closing freezes the lines and records a verdict.", "종료하면 항목이 고정되고 판정이 기록됩니다.", "يجمّد الإغلاق البنود ويسجّل حكمًا."],
  reopenNote: [
    "Parts stay frozen, and this close stays in the history.",
    "구성 요소는 고정된 채로 남고, 이번 종료는 이력에 남습니다.",
    "تبقى الأجزاء مجمّدة، ويبقى هذا الإغلاق في السجل.",
  ],
  runId: ["Run ID", "실행 ID", "معرّف التشغيل"],
  runHint: ["Letters, digits, '.', '_', ':' and '-'. For example {id}.", "영문자, 숫자, '.', '_', ':', '-'. 예: {id}", "أحرف وأرقام و'.' و'_' و':' و'-'. مثال: {id}"],
  issuer: ["Issuer", "발행자", "المُصدِر"],
  account: ["Account", "계정", "الحساب"],
  document: ["Document", "문서", "المستند"],
  revision: ["Document revision", "문서 개정", "نسخة المستند"],
  revisionHint: ["A whole number from 1.", "1 이상의 정수", "عدد صحيح من 1 فأكثر."],
  currency: ["Currency", "통화", "العملة"],
  period: ["Period", "기간", "الفترة"],
  periodHint: ["As the document states it, for example 2026-10.", "문서에 적힌 대로, 예: 2026-10", "كما يذكرها المستند، مثل 2026-10."],
  line: ["Line ID", "항목 ID", "معرّف البند"],
  category: ["Category", "분류", "الفئة"],
  amount: ["Amount", "금액", "المبلغ"],
  amountHint: ["A decimal in the run currency, for example 1.50.", "실행 통화 기준 소수, 예: 1.50", "رقم عشري بعملة التشغيل، مثل 1.50."],
  item: ["Document line record ID", "문서 항목 레코드 ID", "معرّف سجل بند المستند"],
  evidence: ["Evidence reference", "근거 참조", "مرجع الدليل"],
  run: ["Run", "실행", "التشغيل"],
  subject: ["Document", "문서", "المستند"],
  noRunRight: ["You cannot do this: it needs the right to run reconciliations.", "이 작업을 할 수 없습니다. 대사 실행 권한이 필요합니다.", "لا يمكنك ذلك: يلزم حق تشغيل المطابقة."],
  noExplainRight: ["You cannot do this: it needs the right to explain differences.", "이 작업을 할 수 없습니다. 차이 설명 권한이 필요합니다.", "لا يمكنك ذلك: يلزم حق تفسير الفروق."],
  voided: ["This run is voided, so it takes no further steps.", "무효 처리된 실행이므로 더 진행할 수 없습니다.", "هذا التشغيل مُبطَل، فلا تُتّخذ عليه خطوات أخرى."],
  superseded: [
    "A newer document revision superseded this run, so it takes no further steps.",
    "새 문서 개정으로 대체된 실행이므로 더 진행할 수 없습니다.",
    "استُبدل هذا التشغيل بنسخة أحدث من المستند، فلا تُتّخذ عليه خطوات أخرى.",
  ],
  notOpen: ["Only an open run takes this step; this run is {state}.", "열린 실행에서만 할 수 있습니다. 이 실행은 {state} 상태입니다.", "لا تُتّخذ هذه الخطوة إلا على تشغيل مفتوح؛ وهذا التشغيل {state}."],
  notOpenOrClosed: [
    "Only an open or closed run takes this step; this run is {state}.",
    "열린 실행이나 종료된 실행에서만 할 수 있습니다. 이 실행은 {state} 상태입니다.",
    "لا تُتّخذ هذه الخطوة إلا على تشغيل مفتوح أو مغلق؛ وهذا التشغيل {state}.",
  ],
  notClosed: ["Only a closed run can be reopened.", "종료된 실행만 다시 열 수 있습니다.", "لا يُعاد فتح إلا تشغيل مغلق."],
  explained: [
    "This run was closed with every difference explained, so it is not reopened.",
    "모든 차이가 설명된 상태로 종료되었으므로 다시 열지 않습니다.",
    "أُغلق هذا التشغيل وكل الفروق مفسَّرة، فلا يُعاد فتحه.",
  ],
  basis: ["Only runs against a provider document can be reopened.", "공급자 문서 기준 실행만 다시 열 수 있습니다.", "لا يُعاد فتح إلا التشغيلات المقارنة بمستند المزوّد."],
  noLines: ["No explanation lines are recorded on this run yet.", "이 실행에는 아직 기록된 설명 항목이 없습니다.", "لا توجد بنود تفسير مسجّلة على هذا التشغيل بعد."],
  noDocument: [
    "No document link is recorded, so the server has nothing to compare a line with.",
    "문서 연결이 기록되지 않아 서버가 항목을 비교할 대상이 없습니다.",
    "لا يوجد رابط مستند مسجّل، فلا يجد الخادم ما يقارن به البند.",
  ],
  refusedTitle: ["The server refused this step", "서버가 이 작업을 거부했습니다", "رفض الخادم هذه الخطوة"],
  stageLead: [
    "The server answered {code}. It does not say which check failed; this step checks the following:",
    "서버 응답은 {code}입니다. 어느 확인에서 거부되었는지는 알려 주지 않습니다. 이 작업은 다음을 확인합니다.",
    "أجاب الخادم بـ {code}، ولا يذكر أيّ فحص فشل؛ تتحقق هذه الخطوة مما يلي:",
  ],
  limit: ["A limit for this step was reached ({code}).", "이 작업의 한도에 도달했습니다({code}).", "بُلغ حدّ هذه الخطوة ({code})."],
  busy: [
    "The server could not read what this step needs now ({code}). Read the run again before you retry.",
    "서버가 지금 이 작업에 필요한 내용을 읽지 못했습니다({code}). 다시 시도하기 전에 실행을 다시 조회하세요.",
    "تعذّر على الخادم قراءة ما تحتاجه هذه الخطوة الآن ({code}). أعد قراءة التشغيل قبل المحاولة مجددًا.",
  ],
  lineExists: [
    "The server answered {code}: the data changed since the last read, or a line with this ID already exists with other values. Confirming again reads the revision again; if the line exists, use another line ID.",
    "서버 응답은 {code}입니다. 마지막 조회 뒤 데이터가 바뀌었거나 같은 ID의 항목이 다른 값으로 이미 있습니다. 다시 확정하면 리비전을 다시 읽습니다. 항목이 이미 있다면 다른 항목 ID를 쓰세요.",
    "أجاب الخادم بـ {code}: تغيّرت البيانات منذ آخر قراءة، أو يوجد بند بهذا المعرّف بقيم أخرى. التأكيد مجددًا يعيد قراءة المراجعة؛ وإن كان البند موجودًا فاستخدم معرّفًا آخر.",
  ],
  openExists: [
    "The server answered {code}: the data changed since the last read, or this run ID is already used with other values, or this document revision already has a run. Confirming again reads the revision again; if the run ID or the document revision is taken, change the values.",
    "서버 응답은 {code}입니다. 마지막 조회 뒤 데이터가 바뀌었거나, 이 실행 ID가 다른 값으로 이미 쓰였거나, 이 문서 개정에 이미 실행이 있습니다. 다시 확정하면 리비전을 다시 읽습니다. 실행 ID나 문서 개정이 이미 쓰였다면 값을 바꾸세요.",
    "أجاب الخادم بـ {code}: تغيّرت البيانات منذ آخر قراءة، أو معرّف التشغيل هذا مستخدم بقيم أخرى، أو لنسخة المستند هذه تشغيل بالفعل. التأكيد مجددًا يعيد قراءة المراجعة؛ وإن كان المعرّف أو النسخة مستخدمًا فغيّر القيم.",
  ],
  checkConflict: [
    "The server answered {code}: the data changed since the last read, or a different check is already recorded for this line. Confirming again reads the revision again.",
    "서버 응답은 {code}입니다. 마지막 조회 뒤 데이터가 바뀌었거나, 이 항목에 다른 대조 결과가 이미 기록되어 있습니다. 다시 확정하면 리비전을 다시 읽습니다.",
    "أجاب الخادم بـ {code}: تغيّرت البيانات منذ آخر قراءة، أو سُجّلت مطابقة مختلفة لهذا البند بالفعل. التأكيد مجددًا يعيد قراءة المراجعة.",
  ],
  invalid: ["The server refused the values ({code}). Check them and send again.", "서버가 입력값을 거부했습니다({code}). 확인한 뒤 다시 보내세요.", "رفض الخادم القيم ({code}). راجعها وأرسلها مجددًا."],
  freshTitle: ["Read again just now", "방금 다시 조회한 내용", "ما قُرئ للتو"],
  freshLoading: ["Reading the run again…", "실행을 다시 조회하는 중…", "تُعاد قراءة التشغيل…"],
  freshFailed: [
    "The run could not be read again, so only the checks above are shown.",
    "실행을 다시 조회하지 못해 위의 확인 목록만 표시합니다.",
    "تعذّرت إعادة قراءة التشغيل، فلا تُعرض إلا الفحوص أعلاه.",
  ],
  freshState: ["State", "상태", "الحالة"],
  freshReasons: ["Billing readiness reasons", "청구 준비 사유", "أسباب جاهزية الفوترة"],
  freshNone: ["No readiness reason is listed now.", "지금 표시되는 준비 사유가 없습니다.", "لا يوجد سبب جاهزية مُدرج الآن."],
  freshLines: ["Line standing", "항목 상태", "وضع البنود"],
  opened: ["Run {run} opened. Internal side computed.", "실행 {run}을 시작했습니다. 내부 측을 계산했습니다.", "فُتح التشغيل {run}. حُسب الجانب الداخلي."],
  openedPending: [
    "Run {run} opened. Internal side not computed yet: {reason} ({code}).",
    "실행 {run}을 시작했습니다. 내부 측은 아직 계산되지 않았습니다: {reason}({code})",
    "فُتح التشغيل {run}. لم يُحسب الجانب الداخلي بعد: {reason} ({code}).",
  ],
  lineAdded: [
    "Line {line} added to run {run}. The server has not checked it yet.",
    "실행 {run}에 항목 {line}을 추가했습니다. 서버는 아직 대조하지 않았습니다.",
    "أُضيف البند {line} إلى التشغيل {run}. لم يطابقه الخادم بعد.",
  ],
  lineChecked: [
    "The server checked line {line} on run {run}: it matches the document record ({amount}).",
    "서버가 실행 {run}의 항목 {line}을 대조했습니다. 문서 레코드와 일치합니다({amount}).",
    "طابق الخادم البند {line} في التشغيل {run}: يطابق سجل المستند ({amount}).",
  ],
  closed: ["Run {run} closed. Verdict as recorded: {verdict}.", "실행 {run}을 종료했습니다. 기록된 판정: {verdict}", "أُغلق التشغيل {run}. الحكم كما سُجِّل: {verdict}."],
  reopened: ["Run {run} reopened to add lines.", "항목을 추가할 수 있도록 실행 {run}을 다시 열었습니다.", "أُعيد فتح التشغيل {run} لإضافة بنود."],
} satisfies Record<string, W>;

export type CommandKey = keyof typeof words;
export const cc = (l: Locale, key: CommandKey, values?: Record<string, string | number>) => (values ? fill(t(l, words[key]), values) : t(l, words[key]));

export const unavailableKey: Record<Unavailable, CommandKey> = {
  noRunRight: "noRunRight", noExplainRight: "noExplainRight", voided: "voided", superseded: "superseded", notOpen: "notOpen", notClosed: "notClosed",
  notOpenOrClosed: "notOpenOrClosed", explained: "explained", basis: "basis", noLines: "noLines", noDocument: "noDocument",
};

const causes: Record<RunActionKind | "open", W[]> = {
  open: [
    ["The installation is on premises, where document runs are not offered", "설치형 환경이라 문서 기준 실행을 제공하지 않음", "التثبيت محلي، ولا تُتاح فيه تشغيلات المستندات"],
    ["The document revision is not registered or not eligible", "문서 개정이 등록되지 않았거나 대상이 아님", "نسخة المستند غير مسجّلة أو غير مؤهلة"],
    ["Its input was replaced by a newer manifest", "입력이 새 매니페스트로 대체됨", "استُبدل إدخالها ببيان أحدث"],
    ["Its inputs cannot be read now (temporary)", "지금 입력을 읽을 수 없음(일시적)", "تعذّرت قراءة مدخلاتها الآن (مؤقت)"],
    ["The document manifest is over the size limit", "문서 매니페스트가 크기 한도를 넘음", "بيان المستند يتجاوز حدّ الحجم"],
    ["The active profile cannot scope this run", "현재 프로필로 범위를 정할 수 없음", "لا يمكن للملف النشط تحديد نطاق هذا التشغيل"],
    ["A higher revision of this document is already known", "이 문서의 더 높은 개정이 이미 있음", "توجد نسخة أعلى من هذا المستند"],
    ["This run ID belonged to a run removed by retention and is not reused", "보존 기한으로 제거된 실행의 ID라 다시 쓸 수 없음", "معرّف التشغيل هذا يعود لتشغيل أُزيل بموجب الاحتفاظ ولا يُعاد استخدامه"],
  ],
  lineAdd: [
    ["The run is not open", "실행이 열려 있지 않음", "التشغيل غير مفتوح"],
    ["A newer document revision superseded the run", "새 문서 개정으로 실행이 대체됨", "استُبدل التشغيل بنسخة أحدث من المستند"],
    ["The currency differs from the run's currency", "통화가 실행 통화와 다름", "العملة تختلف عن عملة التشغيل"],
    ["The document line record is already used by another line", "문서 항목 레코드를 다른 항목이 이미 사용함", "سجل بند المستند مستخدم في بند آخر"],
  ],
  lineCheck: [
    ["The line is not on this run", "이 실행에 해당 항목이 없음", "البند غير موجود في هذا التشغيل"],
    ["The amount or currency does not match the document record", "금액이나 통화가 문서 레코드와 일치하지 않음", "المبلغ أو العملة لا يطابق سجل المستند"],
    ["The document record is missing or not verified", "문서 레코드가 없거나 검증되지 않음", "سجل المستند مفقود أو غير متحقَّق منه"],
    ["The input was replaced by a newer manifest", "입력이 새 매니페스트로 대체됨", "استُبدل الإدخال ببيان أحدث"],
    ["The inputs cannot be read now (temporary)", "지금 입력을 읽을 수 없음(일시적)", "تعذّرت قراءة المدخلات الآن (مؤقت)"],
    ["The line is not a document line, so the server cannot compare it", "문서 항목이 아니어서 서버가 비교할 수 없음", "البند ليس بند مستند، فلا يستطيع الخادم مقارنته"],
    ["The run is voided or superseded", "실행이 무효 처리되었거나 대체됨", "التشغيل مُبطَل أو مُستبدَل"],
  ],
  close: [
    ["The run is not open", "실행이 열려 있지 않음", "التشغيل غير مفتوح"],
    ["A newer document revision superseded the run", "새 문서 개정으로 실행이 대체됨", "استُبدل التشغيل بنسخة أحدث من المستند"],
    ["The internal side is not computed yet", "내부 측이 아직 계산되지 않음", "لم يُحسب الجانب الداخلي بعد"],
  ],
  reopen: [
    ["The run is not closed", "실행이 종료되지 않음", "التشغيل غير مغلق"],
    ["The run was closed with every difference explained", "모든 차이가 설명된 상태로 종료됨", "أُغلق التشغيل وكل الفروق مفسَّرة"],
    ["A newer document revision superseded the run", "새 문서 개정으로 실행이 대체됨", "استُبدل التشغيل بنسخة أحدث من المستند"],
  ],
};

export const causesOf = (l: Locale, kind: RunActionKind | "open"): string[] => causes[kind].map((w) => t(l, w));
