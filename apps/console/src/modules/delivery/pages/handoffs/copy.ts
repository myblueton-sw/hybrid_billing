import type { Locale } from "../../../../shared/types";
import type { OperatingProfile } from "../../../../service/api";
import { useOperatingMode } from "../../../../service/context";
import type { DocumentState, ExportState, ReadyState } from "./api";
import type { FileRole } from "./model";

type Tr = [string, string, string];
export const pick = (l: Locale, v: Tr) => (l === "ko" ? v[1] : l === "ar" ? v[2] : v[0]);
const isolated = (v: string) => (/\d[-:]\d/.test(v) && /^[0-9A-Za-z:.+ %–-]+$/.test(v) ? "⁦" + v.replace(/-/g, "‑") + "⁩" : v);
export const fill = (s: string, values: Record<string, string | number>) => s.replace(/\{(\w+)\}/g, (_, k: string) => isolated(String(values[k] ?? "")));

const text = {
  pageLabel: ["File handoff", "파일 인계", "تسليم الملفات"],
  rights: [
    "Generating a file needs the closing-operator right and invoice read access. Confirming needs the closing-approver right and must be done by a different person from the one who generated the file. A file can be downloaded only after it is confirmed.",
    "파일을 생성하려면 마감 운영 권한과 청구서 조회 권한이 필요합니다. 확인하려면 마감 승인 권한이 필요하며 파일을 생성한 사람과 다른 사람이 해야 합니다. 파일은 확인된 뒤에만 다운로드할 수 있습니다.",
    "يتطلب إنشاء الملف صلاحية تشغيل الإقفال وصلاحية قراءة الفواتير. يتطلب التأكيد صلاحية اعتماد الإقفال ويجب أن يقوم به شخص غير الذي أنشأ الملف. لا يمكن تنزيل الملف إلا بعد تأكيده.",
  ],
  scopeLabel: ["File handoff scope", "파일 인계 범위", "نطاق تسليم الملفات"],
  month: ["Month", "월", "الشهر"],
  latestMonth: ["Latest bill-run month ({period})", "최근 청구 실행 월({period})", "أحدث شهر لتشغيل الفوترة ({period})"],
  refresh: ["Refresh", "새로 고침", "تحديث"],
  customerFilter: ["Customer", "고객", "العميل"],
  allCustomers: ["All customers", "모든 고객", "كل العملاء"],
  readyTitle: ["Documents for handoff · {period}", "{period} 인계 대상 문서", "مستندات التسليم · {period}"],
  filesTitle: ["Files, {period}", "{period} 파일", "الملفات، {period}"],
  colCustomer: ["Customer", "고객", "العميل"],
  colDocument: ["Document", "문서", "المستند"],
  colTotal: ["Total", "합계", "الإجمالي"],
  colRows: ["Rows", "행", "الصفوف"],
  colState: ["State", "상태", "الحالة"],
  colWho: ["Generated / confirmed", "생성 / 확인", "الإنشاء / التأكيد"],
  colGenerate: ["Generate", "생성", "إنشاء"],
  generateTitle: ["Generate the file for {document}", "{document} 파일 생성", "إنشاء ملف {document}"],
  colDocState: ["Document state", "문서 상태", "حالة المستند"],
  colActions: ["Actions", "작업", "الإجراءات"],
  generate: ["Generate file", "파일 생성", "إنشاء الملف"],
  confirm: ["Confirm file", "파일 확인", "تأكيد الملف"],
  download: ["Download", "다운로드", "تنزيل"],
  generateNote: [
    "The file is built from the issued document's recorded rows. It does not read current charges or exchange rates.",
    "파일은 발행된 문서에 기록된 행으로 만듭니다. 현재 청구 금액이나 환율을 읽지 않습니다.",
    "يُبنى الملف من الصفوف المسجّلة في المستند الصادر. لا يقرأ الرسوم أو أسعار الصرف الحالية.",
  ],
  confirmNote: [
    "Check the totals and the data digest against the document before you confirm. After confirmation the file can be downloaded.",
    "확인하기 전에 합계와 데이터 다이제스트를 문서와 대조하세요. 확인한 뒤에 파일을 다운로드할 수 있습니다.",
    "طابق الإجماليات وبصمة البيانات مع المستند قبل التأكيد. بعد التأكيد يمكن تنزيل الملف.",
  ],
  generated: ["File generated for {document}. Another person confirms it.", "{document} 파일을 생성했습니다. 다른 사람이 확인합니다.", "أُنشئ ملف {document}. يؤكده شخص آخر."],
  existing: ["This file already exists.", "이 파일은 이미 있습니다.", "هذا الملف موجود بالفعل."],
  confirmedDone: ["File {export} confirmed.", "{export} 파일을 확인했습니다.", "تم تأكيد الملف {export}."],
  refused: ["The server refused this", "서버가 거부했습니다", "رفض الخادم ذلك"],
  awaiting_confirmation: ["Awaiting confirmation", "확인 대기", "بانتظار التأكيد"],
  confirmed: ["Confirmed", "확인됨", "مؤكَّد"],
  self: ["You generated this file. Another person confirms it.", "이 파일은 내가 생성했습니다. 다른 사람이 확인합니다.", "أنت أنشأت هذا الملف. يؤكده شخص آخر."],
  selfBoth: [
    "You generated this file. Another person confirms it; then it can be downloaded.",
    "이 파일은 내가 생성했습니다. 다른 사람이 확인하면 다운로드할 수 있습니다.",
    "أنت أنشأت هذا الملف. يؤكده شخص آخر، ثم يمكن تنزيله.",
  ],
  notCurrentGate: [
    "This file's document was replaced in the bill run, so the file cannot be confirmed. Generate a file from the current document under Documents for handoff.",
    "이 파일의 문서가 청구 실행에서 교체되어 파일을 확인할 수 없습니다. 인계 대상 문서에서 현재 문서로 파일을 생성하세요.",
    "استُبدل مستند هذا الملف في تشغيل الفوترة، لذا لا يمكن تأكيد الملف. أنشئ ملفًا من المستند الحالي ضمن «مستندات التسليم».",
  ],
  unavailableGate: [
    "The source document is not loaded on the server, so the file cannot be confirmed. Record the document as issued again in Invoices, then generate a new file.",
    "원본 문서가 서버에 로드되어 있지 않아 파일을 확인할 수 없습니다. 청구서에서 문서를 다시 발행됨으로 기록한 뒤 새 파일을 생성하세요.",
    "المستند المصدر غير محمّل على الخادم، لذا لا يمكن تأكيد الملف. سجّل المستند كصادر مرة أخرى في الفواتير، ثم أنشئ ملفًا جديدًا.",
  ],
  confirmedGate: ["Confirmed by {who}.", "확인자: {who}", "أكّده {who}."],
  downloadGate: ["Available after another person confirms the file.", "다른 사람이 파일을 확인한 뒤 사용할 수 있습니다.", "متاح بعد أن يؤكد شخص آخر الملف."],
  replacedWarning: ["Document replaced", "문서 교체됨", "استُبدل المستند"],
  replacedText: [
    "This confirmed file is still valid evidence for the document it was built from. That document was later replaced in the bill run.",
    "확인된 이 파일은 생성 근거가 된 문서의 증빙으로 여전히 유효합니다. 그 문서는 나중에 청구 실행에서 교체되었습니다.",
    "يبقى هذا الملف المؤكد دليلًا صالحًا للمستند الذي بُني منه. استُبدل ذلك المستند لاحقًا في تشغيل الفوترة.",
  ],
  roleXlsx: ["Workbook (exact)", "통합 문서(정확한 값)", "مصنف (قيم دقيقة)"],
  roleDetail: ["Viewing copy (CSV, may round in spreadsheets)", "보기용 사본(CSV, 스프레드시트에서 반올림될 수 있음)", "نسخة للعرض (CSV، قد تُقرَّب في جداول البيانات)"],
  roleMachine: ["Machine copy (CSV, exact)", "기계 처리용 사본(CSV, 정확한 값)", "نسخة آلية (CSV، قيم دقيقة)"],
  saved: ["{name} saved; SHA-256 checked.", "{name}을(를) 저장했습니다. SHA-256을 확인했습니다.", "حُفظ {name}؛ تم التحقق من SHA-256."],
  mismatch: ["The downloaded file does not match its SHA-256, so nothing was saved.", "다운로드한 파일이 SHA-256과 맞지 않아 저장하지 않았습니다.", "الملف المنزَّل لا يطابق SHA-256، لذا لم يُحفظ شيء."],
  held: [
    "Downloads are paused: the installation is on hold or the file service is unavailable. Nothing was saved.",
    "다운로드를 일시 중지했습니다. 설치가 보류 중이거나 파일 서비스를 사용할 수 없습니다. 저장하지 않았습니다.",
    "التنزيلات متوقفة مؤقتًا: التثبيت معلّق أو خدمة الملفات غير متاحة. لم يُحفظ شيء.",
  ],
  downloadFailed: ["The file could not be downloaded. Nothing was saved.", "파일을 다운로드하지 못했습니다. 저장하지 않았습니다.", "تعذّر تنزيل الملف. لم يُحفظ شيء."],
  notCurrentBadge: ["Document replaced in the bill run", "청구 실행에서 문서 교체됨", "استُبدل المستند في تشغيل الفوترة"],
  unavailableBadge: ["Source document not loaded on the server. The file remains valid evidence.", "원본 문서가 서버에 로드되지 않음. 파일은 유효한 증빙으로 남습니다.", "المستند المصدر غير محمّل على الخادم. يبقى الملف دليلًا صالحًا."],
  issuedBadge: ["Issued", "발행됨", "صادر"],
  showOrphaned: ["Show {n} unconfirmed files whose document was replaced or is not loaded", "문서가 교체되었거나 로드되지 않은 미확인 파일 {n}개 표시", "إظهار {n} من الملفات غير المؤكدة التي استُبدل مستندها أو لم يُحمَّل"],
  missingMonth: ["The selected month is unavailable.", "선택한 월의 내역을 확인할 수 없습니다.", "الشهر المحدد غير متاح."],
  noRun: ["No bill run yet, so there is nothing to hand off.", "청구 실행이 아직 없어 인계할 항목이 없습니다.", "لا يوجد تشغيل فوترة بعد، لذا لا شيء للتسليم."],
  noReady: ["Record documents as issued in {link} first.", "먼저 {link}에서 문서를 발행됨으로 기록하세요.", "سجّل المستندات كصادرة في {link} أولًا."],
  invoicesLink: ["Invoices", "청구서", "الفواتير"],
  readyDenied: ["You can see files but not documents ready to hand off.", "파일은 볼 수 있지만 인계 준비된 문서는 볼 수 없습니다.", "يمكنك رؤية الملفات وليس المستندات الجاهزة للتسليم."],
  readyUnavailable: ["Documents ready to hand off are not available in this workspace.", "이 작업 공간에서는 인계 준비된 문서를 사용할 수 없습니다.", "المستندات الجاهزة للتسليم غير متاحة في مساحة العمل هذه."],
  noFiles: ["No files for this month yet.", "이 달의 파일이 아직 없습니다.", "لا توجد ملفات لهذا الشهر بعد."],
  more: ["More files exist than this page shows. Narrow the list with a customer.", "이 페이지에 표시된 것보다 파일이 더 있습니다. 고객으로 목록을 좁히세요.", "توجد ملفات أكثر مما تعرضه هذه الصفحة. ضيّق القائمة بعميل."],
  selectFile: ["Select a file in {link}.", "{link}에서 파일을 선택하세요.", "اختر ملفًا في {link}."],
  handoffsLink: ["Handoffs", "인계 목록", "قائمة التسليم"],
  outcomesPlain: ["External results are registered in a later step (Handoff and delivery). No result is shown until one is registered.", "외부 반영 결과는 이후 단계(인계·전달)에서 등록합니다. 등록되기 전에는 결과를 표시하지 않습니다.", "تُسجَّل النتائج الخارجية في خطوة لاحقة (التسليم والإرسال). لا تُعرض أي نتيجة قبل تسجيلها."],
  back: ["Back to handoffs", "인계 목록으로", "العودة إلى قائمة التسليم"],
  factsTitle: ["File {id}", "파일 {id}", "الملف {id}"],
  factPeriod: ["Month", "월", "الشهر"],
  factCurrency: ["Currency", "통화", "العملة"],
  factNet: ["Net", "공급가액", "الصافي"],
  factTax: ["Tax", "세액", "الضريبة"],
  factGenerated: ["Generated", "생성", "الإنشاء"],
  factConfirmed: ["Confirmed", "확인", "التأكيد"],
  notConfirmed: ["Not confirmed", "확인 전", "غير مؤكَّد"],
  filesHead: ["Files", "파일", "الملفات"],
  colFile: ["File", "파일", "الملف"],
  colSize: ["Size (bytes)", "크기(바이트)", "الحجم (بايت)"],
  evidence: ["Evidence", "증빙", "الأدلة"],
  evGenerator: ["Generator", "생성기", "المولّد"],
  evSchema: ["Schema", "스키마", "المخطط"],
  evProfile: ["Decimal profile", "십진 프로필", "ملف الأرقام العشرية"],
  evData: ["Data digest", "데이터 다이제스트", "بصمة البيانات"],
  evInputs: ["Inputs digest", "입력 다이제스트", "بصمة المدخلات"],
  evDocument: ["Document digest", "문서 다이제스트", "بصمة المستند"],
  evContract: ["Contract", "계약", "العقد"],
  rowsTitle: ["Rows of {id}", "{id}의 행", "صفوف {id}"],
  colRow: ["Row", "행", "الصف"],
  colProduct: ["Product", "상품", "المنتج"],
  colTaxCode: ["Tax code", "세금 코드", "رمز الضريبة"],
  colQuantity: ["Quantity", "수량", "الكمية"],
  colNet: ["Net", "공급가액", "الصافي"],
  colTax: ["Tax", "세액", "الضريبة"],
  colExternal: ["External reference", "외부 참조", "المرجع الخارجي"],
  noExternal: ["No external result registered", "등록된 외부 결과 없음", "لا توجد نتيجة خارجية مسجّلة"],
  taxTotalsTitle: ["Totals by tax code", "세금 코드별 합계", "الإجماليات حسب رمز الضريبة"],
  overall: ["Total of all rows", "전체 행 합계", "إجمالي كل الصفوف"],
  loading: ["Loading files…", "파일을 불러오는 중…", "جارٍ تحميل الملفات…"],
  failedTitle: ["Files could not be read", "파일을 읽지 못했습니다", "تعذّرت قراءة الملفات"],
  failedText: ["Nothing is shown as zero or empty because of this. Try again.", "이 때문에 0이나 빈 값으로 표시한 항목은 없습니다. 다시 시도하세요.", "لم يُعرض أي شيء كصفر أو فارغ بسبب ذلك. حاول مرة أخرى."],
  retry: ["Try again", "다시 시도", "حاول مرة أخرى"],
  missingTitle: ["File not found", "파일을 찾을 수 없음", "لم يُعثر على الملف"],
  missingText: ["This file does not exist in this workspace, or you cannot see it.", "이 작업 공간에 없는 파일이거나 볼 수 없는 파일입니다.", "هذا الملف غير موجود في مساحة العمل هذه، أو لا يمكنك رؤيته."],
  revisionFailed: ["The current revision could not be read, so this cannot be sent. Refresh and try again.", "현재 리비전을 읽지 못해 보낼 수 없습니다. 새로 고친 뒤 다시 시도하세요.", "تعذّرت قراءة المراجعة الحالية، لذا لا يمكن الإرسال. حدّث ثم حاول مرة أخرى."],
  zeroBasis: ["Exact value recorded in the file", "파일에 기록된 정확한 값", "القيمة الدقيقة المسجّلة في الملف"],
  synthetic: ["Sample data: names and amounts are synthetic.", "샘플 데이터: 이름과 금액은 가상입니다.", "بيانات تجريبية: الأسماء والمبالغ مصطنعة."],
} satisfies Record<string, Tr>;

type Key = keyof typeof text;

const modeText: Record<Exclude<OperatingProfile, "msp">, Partial<Record<Key, Tr>>> = {
  single_enterprise: {
    rights: [
      "Generating a file needs the closing-operator right and internal cost statement read access. Confirming needs the closing-approver right and must be done by a different person from the one who generated the file. A file can be downloaded only after it is confirmed.",
      "파일을 생성하려면 마감 운영 권한과 내부 부담 명세서 조회 권한이 필요합니다. 확인하려면 마감 승인 권한이 필요하며 파일을 생성한 사람과 다른 사람이 해야 합니다. 파일은 확인된 뒤에만 다운로드할 수 있습니다.",
      "يتطلب إنشاء الملف صلاحية تشغيل الإقفال وصلاحية قراءة كشوف التكاليف الداخلية. يتطلب التأكيد صلاحية اعتماد الإقفال ويجب أن يقوم به شخص غير الذي أنشأ الملف. لا يمكن تنزيل الملف إلا بعد تأكيده.",
    ],
    colCustomer: ["Department", "부서", "القسم"],
    customerFilter: ["Department", "부서", "القسم"],
    allCustomers: ["All departments", "모든 부서", "كل الأقسام"],
    colDocument: ["Statement", "명세서", "الكشف"],
    noReady: ["Record internal cost statements as issued in {link} first.", "먼저 {link}에서 내부 부담 명세서를 발행됨으로 기록하세요.", "سجّل كشوف التكاليف الداخلية كصادرة في {link} أولًا."],
    invoicesLink: ["Internal cost statements", "내부 부담 명세서", "كشوف التكاليف الداخلية"],
    noRun: ["No internal cost run yet, so there is nothing to hand off.", "내부 비용 정산이 아직 없어 인계할 항목이 없습니다.", "لا يوجد احتساب داخلي للتكاليف بعد، لذا لا شيء للتسليم."],
    latestMonth: ["Latest internal cost run month ({period})", "최근 내부 비용 정산 월({period})", "أحدث شهر لاحتساب التكاليف الداخلية ({period})"],
    notCurrentBadge: ["Statement replaced in the internal cost run", "내부 비용 정산에서 명세서 교체됨", "استُبدل الكشف في احتساب التكاليف الداخلية"],
    notCurrentGate: [
      "This file's statement was replaced in the internal cost run, so the file cannot be confirmed. Generate a file from the current statement under Documents for handoff.",
      "이 파일의 명세서가 내부 비용 정산에서 교체되어 파일을 확인할 수 없습니다. 인계 대상 문서에서 현재 명세서로 파일을 생성하세요.",
      "استُبدل كشف هذا الملف في احتساب التكاليف الداخلية، لذا لا يمكن تأكيد الملف. أنشئ ملفًا من الكشف الحالي ضمن «مستندات التسليم».",
    ],
    replacedWarning: ["Statement replaced", "명세서 교체됨", "استُبدل الكشف"],
    replacedText: [
      "This confirmed file is still valid evidence for the statement it was built from. That statement was later replaced in the internal cost run.",
      "확인된 이 파일은 생성 근거가 된 명세서의 증빙으로 여전히 유효합니다. 그 명세서는 나중에 내부 비용 정산에서 교체되었습니다.",
      "يبقى هذا الملف المؤكد دليلًا صالحًا للكشف الذي بُني منه. استُبدل ذلك الكشف لاحقًا في احتساب التكاليف الداخلية.",
    ],
    unavailableGate: [
      "The source statement is not loaded on the server, so the file cannot be confirmed. Record the statement as issued again in Internal cost statements, then generate a new file.",
      "원본 명세서가 서버에 로드되어 있지 않아 파일을 확인할 수 없습니다. 내부 부담 명세서에서 명세서를 다시 발행됨으로 기록한 뒤 새 파일을 생성하세요.",
      "الكشف المصدر غير محمّل على الخادم، لذا لا يمكن تأكيد الملف. سجّل الكشف كصادر مرة أخرى في كشوف التكاليف الداخلية، ثم أنشئ ملفًا جديدًا.",
    ],
    unavailableBadge: ["Source statement not loaded on the server. The file remains valid evidence.", "원본 명세서가 서버에 로드되지 않음. 파일은 유효한 증빙으로 남습니다.", "الكشف المصدر غير محمّل على الخادم. يبقى الملف دليلًا صالحًا."],
    showOrphaned: ["Show {n} unconfirmed files whose statement was replaced or is not loaded", "명세서가 교체되었거나 로드되지 않은 미확인 파일 {n}개 표시", "إظهار {n} من الملفات غير المؤكدة التي استُبدل كشفها أو لم يُحمَّل"],
    more: ["More files exist than this page shows. Narrow the list with a department.", "이 페이지에 표시된 것보다 파일이 더 있습니다. 부서로 목록을 좁히세요.", "توجد ملفات أكثر مما تعرضه هذه الصفحة. ضيّق القائمة بقسم."],
    generateNote: [
      "The file is built from the issued statement's recorded rows. It does not read current charges or exchange rates.",
      "파일은 발행된 명세서에 기록된 행으로 만듭니다. 현재 청구 금액이나 환율을 읽지 않습니다.",
      "يُبنى الملف من الصفوف المسجّلة في الكشف الصادر. لا يقرأ الرسوم أو أسعار الصرف الحالية.",
    ],
  },
  group: {
    rights: [
      "Generating a file needs the closing-operator right and read access to invoices and internal statements. Confirming needs the closing-approver right and must be done by a different person from the one who generated the file. A file can be downloaded only after it is confirmed.",
      "파일을 생성하려면 마감 운영 권한과 청구서·내부 명세서 조회 권한이 필요합니다. 확인하려면 마감 승인 권한이 필요하며 파일을 생성한 사람과 다른 사람이 해야 합니다. 파일은 확인된 뒤에만 다운로드할 수 있습니다.",
      "يتطلب إنشاء الملف صلاحية تشغيل الإقفال وصلاحية قراءة الفواتير والكشوف الداخلية. يتطلب التأكيد صلاحية اعتماد الإقفال ويجب أن يقوم به شخص غير الذي أنشأ الملف. لا يمكن تنزيل الملف إلا بعد تأكيده.",
    ],
    colCustomer: ["Group company", "계열사", "شركة المجموعة"],
    customerFilter: ["Group company", "계열사", "شركة المجموعة"],
    allCustomers: ["All group companies", "모든 계열사", "كل شركات المجموعة"],
    invoicesLink: ["Invoices and internal statements", "청구서·내부 명세서", "الفواتير والكشوف الداخلية"],
    unavailableGate: [
      "The source document is not loaded on the server, so the file cannot be confirmed. Record the document as issued again in Invoices and internal statements, then generate a new file.",
      "원본 문서가 서버에 로드되어 있지 않아 파일을 확인할 수 없습니다. 청구서·내부 명세서에서 문서를 다시 발행됨으로 기록한 뒤 새 파일을 생성하세요.",
      "المستند المصدر غير محمّل على الخادم، لذا لا يمكن تأكيد الملف. سجّل المستند كصادر مرة أخرى في الفواتير والكشوف الداخلية، ثم أنشئ ملفًا جديدًا.",
    ],
    more: ["More files exist than this page shows. Narrow the list with a group company.", "이 페이지에 표시된 것보다 파일이 더 있습니다. 계열사로 목록을 좁히세요.", "توجد ملفات أكثر مما تعرضه هذه الصفحة. ضيّق القائمة بشركة من المجموعة."],
  },
};

const stateText: Record<ExportState, Key> = { awaiting_confirmation: "awaiting_confirmation", confirmed: "confirmed" };
const documentText: Record<DocumentState, Key> = { issued: "issuedBadge", not_current: "notCurrentBadge", unavailable: "unavailableBadge" };
const roleText: Record<FileRole, Key> = { xlsx: "roleXlsx", detail: "roleDetail", machine: "roleMachine" };
const readyText: Record<ReadyState, Key | null> = { available: null, not_permitted: "readyDenied", unavailable: "readyUnavailable" };

const refusalText: Record<string, Tr> = {
  document_not_issued: ["The document is not approved for issue, so no file was generated.", "문서가 발행 승인되지 않아 파일을 생성하지 않았습니다.", "المستند غير معتمد للإصدار، لذا لم يُنشأ ملف."],
  document_mismatch: ["The document does not match its bill run, so no file was generated.", "문서가 청구 실행과 맞지 않아 파일을 생성하지 않았습니다.", "المستند لا يطابق تشغيل الفوترة، لذا لم يُنشأ ملف."],
  issue_not_recorded: ["The document is not recorded as issued in its bill run. Record it in Invoices first.", "문서가 청구 실행에 발행됨으로 기록되지 않았습니다. 먼저 청구서에서 기록하세요.", "المستند غير مسجّل كصادر في تشغيل الفوترة. سجّله في الفواتير أولًا."],
  document_not_current: ["The document was replaced in the bill run, so the file cannot be confirmed.", "청구 실행에서 문서가 교체되어 파일을 확인할 수 없습니다.", "استُبدل المستند في تشغيل الفوترة، لذا لا يمكن تأكيد الملف."],
  document_unavailable: ["The source document is not loaded on the server, so the file cannot be confirmed.", "원본 문서가 서버에 로드되지 않아 파일을 확인할 수 없습니다.", "المستند المصدر غير محمّل على الخادم، لذا لا يمكن تأكيد الملف."],
  export_confirmed: ["Another person already confirmed this file.", "다른 사람이 이미 이 파일을 확인했습니다.", "أكّد شخص آخر هذا الملف بالفعل."],
  limit: ["The file store is full, so nothing was recorded. Ask an administrator.", "파일 저장 공간이 가득 차 아무것도 기록하지 않았습니다. 관리자에게 문의하세요.", "مخزن الملفات ممتلئ، لذا لم يُسجَّل شيء. اسأل المسؤول."],
  evidence_stale: ["The document or file changed after this page read it. Refresh, then try again. Nothing was recorded.", "이 페이지가 읽은 뒤 문서나 파일이 바뀌었습니다. 새로 고친 뒤 다시 시도하세요. 아무것도 기록되지 않았습니다.", "تغيّر المستند أو الملف بعد أن قرأته هذه الصفحة. حدّث ثم حاول مرة أخرى. لم يُسجَّل شيء."],
  self_approval_denied: ["You generated this file. Another person confirms it.", "이 파일은 내가 생성했습니다. 다른 사람이 확인합니다.", "أنت أنشأت هذا الملف. يؤكده شخص آخر."],
  permission_denied: ["You do not have the right for this, or the item is not in this workspace. Nothing was recorded.", "이 작업 권한이 없거나 이 작업 공간의 항목이 아닙니다. 아무것도 기록되지 않았습니다.", "لا تملك صلاحية ذلك، أو العنصر ليس في مساحة العمل هذه. لم يُسجَّل شيء."],
  unsupported_capability: ["The document contains text a file cannot carry safely, so no file was generated.", "문서에 파일에 안전하게 담을 수 없는 텍스트가 있어 파일을 생성하지 않았습니다.", "يحتوي المستند على نص لا يمكن للملف حمله بأمان، لذا لم يُنشأ ملف."],
  dependency_unavailable: ["The file service is unavailable or the installation is on hold. Nothing was recorded.", "파일 서비스를 사용할 수 없거나 설치가 보류 중입니다. 아무것도 기록되지 않았습니다.", "خدمة الملفات غير متاحة أو التثبيت معلّق. لم يُسجَّل شيء."],
  revision_conflict: ["The data changed after this page read it. Refresh, then try again. Nothing was recorded.", "이 페이지가 읽은 뒤 데이터가 바뀌었습니다. 새로 고친 뒤 다시 시도하세요. 아무것도 기록되지 않았습니다.", "تغيّرت البيانات بعد أن قرأتها هذه الصفحة. حدّث ثم حاول مرة أخرى. لم يُسجَّل شيء."],
  other: ["The server refused this. Nothing was recorded.", "서버가 거부했습니다. 아무것도 기록되지 않았습니다.", "رفض الخادم ذلك. لم يُسجَّل شيء."],
};

const modeRefusal: Record<Exclude<OperatingProfile, "msp">, Record<string, Tr>> = {
  single_enterprise: {
    document_not_issued: ["The statement is not approved for issue, so no file was generated.", "명세서가 발행 승인되지 않아 파일을 생성하지 않았습니다.", "الكشف غير معتمد للإصدار، لذا لم يُنشأ ملف."],
    document_mismatch: ["The statement does not match its internal cost run, so no file was generated.", "명세서가 내부 비용 정산과 맞지 않아 파일을 생성하지 않았습니다.", "الكشف لا يطابق احتساب التكاليف الداخلية، لذا لم يُنشأ ملف."],
    issue_not_recorded: ["The statement is not recorded as issued in its internal cost run. Record it in Internal cost statements first.", "명세서가 내부 비용 정산에 발행됨으로 기록되지 않았습니다. 먼저 내부 부담 명세서에서 기록하세요.", "الكشف غير مسجّل كصادر في احتساب التكاليف الداخلية. سجّله في كشوف التكاليف الداخلية أولًا."],
    document_not_current: ["The statement was replaced in the internal cost run, so the file cannot be confirmed.", "내부 비용 정산에서 명세서가 교체되어 파일을 확인할 수 없습니다.", "استُبدل الكشف في احتساب التكاليف الداخلية، لذا لا يمكن تأكيد الملف."],
    document_unavailable: ["The source statement is not loaded on the server, so the file cannot be confirmed.", "원본 명세서가 서버에 로드되지 않아 파일을 확인할 수 없습니다.", "الكشف المصدر غير محمّل على الخادم، لذا لا يمكن تأكيد الملف."],
    evidence_stale: ["The statement or file changed after this page read it. Refresh, then try again. Nothing was recorded.", "이 페이지가 읽은 뒤 명세서나 파일이 바뀌었습니다. 새로 고친 뒤 다시 시도하세요. 아무것도 기록되지 않았습니다.", "تغيّر الكشف أو الملف بعد أن قرأته هذه الصفحة. حدّث ثم حاول مرة أخرى. لم يُسجَّل شيء."],
    unsupported_capability: ["The statement contains text a file cannot carry safely, so no file was generated.", "명세서에 파일에 안전하게 담을 수 없는 텍스트가 있어 파일을 생성하지 않았습니다.", "يحتوي الكشف على نص لا يمكن للملف حمله بأمان، لذا لم يُنشأ ملف."],
  },
  group: {
    issue_not_recorded: ["The document is not recorded as issued in its bill run. Record it in Invoices and internal statements first.", "문서가 청구 실행에 발행됨으로 기록되지 않았습니다. 먼저 청구서·내부 명세서에서 기록하세요.", "المستند غير مسجّل كصادر في تشغيل الفوترة. سجّله في الفواتير والكشوف الداخلية أولًا."],
  },
};

export function handoffCopy(mode: OperatingProfile) {
  const over = mode === "msp" ? {} : modeText[mode];
  const refusals: Record<string, Tr> = mode === "msp" ? {} : modeRefusal[mode];
  const word = (l: Locale, key: Key) => pick(l, over[key] ?? text[key]);
  const t = (l: Locale, key: Key, values?: Record<string, string | number>) => (values ? fill(word(l, key), values) : word(l, key));
  return {
    t,
    raw: word,
    stateLabel: (l: Locale, s: ExportState) => word(l, stateText[s]),
    documentLabel: (l: Locale, s: DocumentState) => word(l, documentText[s]),
    roleLabel: (l: Locale, r: FileRole) => word(l, roleText[r]),
    readyNote: (l: Locale, s: ReadyState) => (readyText[s] ? word(l, readyText[s]!) : ""),
    refusalLabel: (l: Locale, code: string) => pick(l, refusals[code] ?? refusalText[code] ?? refusalText.other),
  };
}

export const refusalKeys = Object.keys(refusalText);
export const textKeys = Object.keys(text) as Key[];
export type HandoffCopy = ReturnType<typeof handoffCopy>;
export const useHandoffCopy = () => handoffCopy(useOperatingMode().profile);
