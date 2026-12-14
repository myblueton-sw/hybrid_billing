import type { Locale } from "../../../../shared/types";
import type { Kind } from "./api";
import type { SpecProblem } from "./model";

const t = (l: Locale, en: string, ko: string, ar: string) => (l === "ko" ? ko : l === "ar" ? ar : en);
type W = [string, string, string];
const pick = (l: Locale, w: W | undefined, fallback: string) => (w ? t(l, w[0], w[1], w[2]) : fallback);

const kindWords: Record<Kind, W> = {
  template: ["Pricing templates", "가격 템플릿", "قوالب التسعير"],
  policy: ["Pricing policies", "가격 정책", "سياسات التسعير"],
  binding: ["Charge bindings", "청구 연결 규칙", "ربط الرسوم"],
};
const oneWords: Record<Kind, W> = {
  template: ["Pricing template", "가격 템플릿", "قالب التسعير"],
  policy: ["Pricing policy", "가격 정책", "سياسة التسعير"],
  binding: ["Charge binding", "청구 연결 규칙", "ربط الرسوم"],
};
const leadWords: Record<Kind, W> = {
  template: ["Shared default and group rules a policy can start from. A template has no customer or contract.", "정책이 시작점으로 쓰는 공통 기본·그룹 규칙입니다. 템플릿에는 고객이나 계약이 없습니다.", "قواعد افتراضية وقواعد مجموعات مشتركة يمكن أن تبدأ منها السياسة. لا يحمل القالب عميلًا ولا عقدًا."],
  policy: ["The prices for one contract and billing profile over a period: currency, cost basis, rounding and rules.", "한 계약과 청구 프로필의 기간별 가격입니다. 통화, 원가 기준, 반올림과 규칙을 정합니다.", "أسعار عقد واحد وملف فوترة واحد خلال فترة: العملة وأساس التكلفة والتقريب والقواعد."],
  binding: ["Which source rows feed the contract: provider, source version, accounts, and which columns give class, SKU, service and quantity.", "어떤 원천 행이 계약에 들어가는지 정합니다. 공급사, 원천 버전, 계정, 그리고 분류·SKU·서비스·수량을 주는 열입니다.", "أي صفوف المصدر تُغذّي العقد: المزوّد وإصدار المصدر والحسابات، وأي الأعمدة تعطي الفئة وSKU والخدمة والكمية."],
};
const stateWords: Record<string, W> = {
  pending: ["Waiting for approval", "승인 대기", "بانتظار الاعتماد"],
  approved: ["Approved", "승인됨", "معتمد"],
  revoked: ["Revoked", "철회됨", "مُلغى"],
  superseded: ["Replaced by a later version", "이후 버전으로 대체됨", "استُبدل بإصدار لاحق"],
};
const currentWords: Record<string, W> = {
  matched: ["Matches the current contract and billing profile", "현재 계약·청구 프로필과 일치", "يطابق العقد وملف الفوترة الحاليين"],
  changed: ["The contract or billing profile changed since it was proposed", "제안 이후 계약 또는 청구 프로필이 변경됨", "تغيّر العقد أو ملف الفوترة منذ اقتراحه"],
  unavailable: ["Cannot be checked now", "지금은 확인할 수 없음", "لا يمكن التحقق الآن"],
};

const refusalWords: Record<string, W> = {
  mixed: ["Several source currencies in one pricing scope. The cost data linked to this pricing scope for the period is in more than one currency, so prices cannot be set in one source currency. Next: give each source currency its own pricing scope, link that currency's cost data to it, then propose a pricing policy for that scope.", "한 요금 범위에 원천 통화가 여러 개입니다. 이 기간에 요금 범위에 연결된 비용 데이터의 통화가 둘 이상이라 하나의 원천 통화로 가격을 정할 수 없습니다. 다음 작업: 원천 통화마다 별도의 요금 범위를 만들고 그 통화의 비용 데이터를 연결한 뒤, 그 범위에 요금 정책을 제안하세요.", "عدة عملات مصدر في نطاق تسعير واحد. بيانات التكلفة المرتبطة بنطاق التسعير هذا للفترة بأكثر من عملة، فلا يمكن تحديد الأسعار بعملة مصدر واحدة. الخطوة التالية: خصّص لكل عملة مصدر نطاق تسعير خاصًا بها، واربط بيانات تكلفة تلك العملة به، ثم اقترح سياسة تسعير لذلك النطاق."],
  invalid: ["The server refused the specification. Check that it is complete and that every name, ID, date and amount follows the rules in the help, then prepare again.", "서버가 명세를 거부했습니다. 명세가 완전한지, 이름·ID·날짜·금액이 도움말의 규칙을 따르는지 확인한 뒤 다시 준비하세요.", "رفض الخادم المواصفة. تحقّق من اكتمالها ومن أن كل اسم ومعرّف وتاريخ ومبلغ يتبع القواعد في التعليمات، ثم أعِدّها مجددًا."],
  overlap: ["Two rules include the same rows. Narrow one rule's inclusion, then prepare again.", "두 규칙이 같은 행을 포함합니다. 한 규칙의 포함 범위를 좁힌 뒤 다시 준비하세요.", "قاعدتان تشملان الصفوف نفسها. ضيّق شمول إحداهما ثم أعِدّها مجددًا."],
  stale: ["Refused because something changed since it was prepared or read: the contract, billing profile or the record. Read the list again and prepare again.", "준비하거나 조회한 뒤 계약, 청구 프로필 또는 기록이 변경되어 거부되었습니다. 목록을 다시 조회하고 다시 준비하세요.", "رُفض لأن شيئًا تغيّر منذ الإعداد أو القراءة: العقد أو ملف الفوترة أو السجل. اقرأ القائمة مجددًا وأعِدّها مجددًا."],
  denied: ["You cannot do this: the record, contract or run is not in your workspace, or you lack the pricing permission it needs (propose, approve, or use pricing policy). Ask an installation administrator.", "할 수 없습니다. 기록, 계약 또는 실행이 업무 공간에 없거나 필요한 가격 정책 권한(제안, 승인 또는 적용)이 없습니다. 설치 관리자에게 요청하세요.", "لا يمكنك ذلك: السجل أو العقد أو التشغيل ليس في مساحة عملك، أو تنقصك صلاحية التسعير اللازمة (اقتراح أو اعتماد أو تطبيق سياسة التسعير). اطلب ذلك من مسؤول التثبيت."],
  self: ["You proposed this record, so you cannot approve it. Ask a second person who holds Approve pricing policy.", "이 기록을 제안한 사람은 승인할 수 없습니다. 가격 정책 승인 권한이 있는 다른 사람에게 요청하세요.", "أنت من اقترح هذا السجل، لذا لا يمكنك اعتماده. اطلب ذلك من شخص ثانٍ لديه صلاحية اعتماد سياسة التسعير."],
  prerequisite: ["A prerequisite is not met: the pricing store is at its limit, a record it depends on is not recorded, or the contract or organization is suspended. Check the referenced records and the contract.", "선행 조건이 충족되지 않았습니다. 가격 저장소가 한도에 도달했거나, 의존하는 기록이 없거나, 계약 또는 조직이 정지되었습니다. 참조한 기록과 계약을 확인하세요.", "شرط مسبق غير مستوفى: بلغ مخزن التسعير حده، أو أن سجلًا يعتمد عليه غير مسجّل، أو أن العقد أو المؤسسة معلّق. تحقّق من السجلات المشار إليها ومن العقد."],
  busy: ["The pricing service is not accepting changes now. Nothing was saved. Try again later; if it persists, ask the operator to check the server.", "가격 서비스가 지금 변경을 받지 않습니다. 저장된 것은 없습니다. 나중에 다시 시도하고, 계속되면 운영자에게 서버 확인을 요청하세요.", "خدمة التسعير لا تقبل التغييرات الآن. لم يُحفظ شيء. أعد المحاولة لاحقًا؛ وإن استمر فاطلب من المشغّل فحص الخادم."],
  conflict: ["Another change was recorded first. Read the list again, then repeat the step.", "다른 변경이 먼저 기록되었습니다. 목록을 다시 조회한 뒤 이 단계를 반복하세요.", "سُجّل تغيير آخر أولًا. اقرأ القائمة مجددًا ثم كرّر الخطوة."],
  unsupported: ["This server does not offer this pricing step. Ask the installation operator.", "이 서버는 이 가격 단계를 제공하지 않습니다. 설치 운영자에게 문의하세요.", "لا يوفّر هذا الخادم خطوة التسعير هذه. اسأل مشغّل التثبيت."],
};
const linkRefusalWords: Record<string, W> = {
  stale: ["The period start is not the run's billing window start. Use the first day of the run's period.", "기간 시작일이 실행의 청구 기간 시작일과 다릅니다. 실행 기간의 첫날을 쓰세요.", "بداية الفترة ليست بداية نافذة الفوترة للتشغيل. استخدم اليوم الأول من فترة التشغيل."],
  prerequisite: ["The run cannot be linked: it has no billing window, is not the counted usable run, or the binding is not approved for this period. Check the run and the binding's dates.", "실행을 연결할 수 없습니다. 청구 기간이 없거나, 사용할 수 있는 집계 대상 실행이 아니거나, 이 기간에 승인된 연결 규칙이 아닙니다. 실행과 연결 규칙의 기간을 확인하세요.", "لا يمكن ربط التشغيل: ليس له نافذة فوترة، أو ليس التشغيل المحتسب القابل للاستخدام، أو أن الربط غير معتمد لهذه الفترة. تحقّق من التشغيل ومن تواريخ الربط."],
  conflict: ["Another run is already linked for this contract and period, or a live charge candidate exists. See Linked runs above.", "이 계약과 기간에 이미 다른 실행이 연결되었거나 유효한 청구 후보가 있습니다. 위의 연결된 실행을 확인하세요.", "تشغيل آخر مربوط بالفعل لهذا العقد وهذه الفترة، أو يوجد مرشّح رسوم سارٍ. راجع التشغيلات المربوطة أعلاه."],
};

export const b = {
  title: (l: Locale) => t(l, "Billing setup", "청구 설정", "إعداد الفوترة"),
  lead: (l: Locale) =>
    t(l, "Set up pricing for a contract in order: a template if you use one, the pricing policy, then the charge binding and its link to a counted run. Each record is proposed by one person and approved by another.",
      "계약의 가격 설정은 순서대로 진행합니다. 필요하면 템플릿, 가격 정책, 그다음 청구 연결 규칙과 집계 대상 실행 연결입니다. 모든 기록은 한 사람이 제안하고 다른 사람이 승인합니다.",
      "أعِدّ تسعير العقد بالترتيب: قالب إن استخدمته، ثم سياسة التسعير، ثم ربط الرسوم وربطه بتشغيل محتسب. يقترح كل سجل شخص ويعتمده شخص آخر."),
  rights: (l: Locale) =>
    t(l, "Reading needs View cost for pricing evidence. Proposing, approving and linking need their own pricing permissions.",
      "조회에는 가격 정책 근거의 비용 보기 권한이 필요합니다. 제안, 승인, 연결에는 각각의 가격 정책 권한이 필요합니다.",
      "تتطلب القراءة صلاحية عرض التكلفة لأدلة التسعير. ويتطلب الاقتراح والاعتماد والربط صلاحيات التسعير الخاصة بكل منها."),
  kinds: (l: Locale, k: Kind) => pick(l, kindWords[k], k),
  one: (l: Locale, k: Kind) => pick(l, oneWords[k], k),
  kindLead: (l: Locale, k: Kind) => pick(l, leadWords[k], ""),
  state: (l: Locale, s: string) => pick(l, stateWords[s], s),
  current: (l: Locale, s: string) => pick(l, currentWords[s], s),
  sections: (l: Locale) => t(l, "Record kinds", "기록 종류", "أنواع السجلات"),
  loading: (l: Locale) => t(l, "Loading…", "불러오는 중…", "جارٍ التحميل…"),
  empty: (l: Locale, k: Kind) => t(l, `No ${pick("en", kindWords[k], k).toLowerCase()} yet. Propose one below.`, `아직 ${pick("ko", kindWords[k], k)}이(가) 없습니다. 아래에서 제안하세요.`, `لا توجد ${pick("ar", kindWords[k], k)} بعد. اقترح واحدًا أدناه.`),
  readFailed: (l: Locale) => t(l, "The records could not be read. Try again.", "기록을 조회하지 못했습니다. 다시 시도하세요.", "تعذّرت قراءة السجلات. حاول مجددًا."),
  readDenied: (l: Locale) =>
    t(l, "You cannot read pricing records. It needs View cost for pricing evidence in this workspace. Ask an installation administrator.",
      "가격 기록을 조회할 수 없습니다. 이 업무 공간에서 가격 정책 근거의 비용 보기 권한이 필요합니다. 설치 관리자에게 요청하세요.",
      "لا يمكنك قراءة سجلات التسعير. يلزم إذن عرض التكلفة لأدلة التسعير في مساحة العمل هذه. اطلب ذلك من مسؤول التثبيت."),
  tryAgain: (l: Locale) => t(l, "Try again", "다시 시도", "حاول مجددًا"),
  colId: (l: Locale) => t(l, "ID", "ID", "المعرّف"),
  colVersion: (l: Locale) => t(l, "Version", "버전", "الإصدار"),
  colState: (l: Locale) => t(l, "State", "상태", "الحالة"),
  colFrom: (l: Locale) => t(l, "From (UTC)", "시작일(UTC)", "من (UTC)"),
  colTo: (l: Locale) => t(l, "Until (UTC, exclusive)", "종료일(UTC, 미포함)", "حتى (UTC، غير مشمول)"),
  colProposer: (l: Locale) => t(l, "Proposed by", "제안자", "المقترِح"),
  open: (l: Locale) => t(l, "Open", "열기", "فتح"),
  close: (l: Locale) => t(l, "Close", "닫기", "إغلاق"),
  digest: (l: Locale) => t(l, "Record digest", "기록 다이제스트", "بصمة السجل"),
  family: (l: Locale) => t(l, "Family", "계열", "العائلة"),
  scope: (l: Locale) => t(l, "Customer · seller · contract · billing profile", "고객 · 판매 법인 · 계약 · 청구 프로필", "العميل · البائع · العقد · ملف الفوترة"),
  approval: (l: Locale) => t(l, "Approved by", "승인자", "اعتمده"),
  revocation: (l: Locale) => t(l, "Revoked by", "철회자", "ألغاه"),
  supersedes: (l: Locale) => t(l, "Replaces", "대체 대상", "يحلّ محل"),
  supersededBy: (l: Locale) => t(l, "Replaced by", "대체한 기록", "استُبدل بـ"),
  template: (l: Locale) => t(l, "Template", "템플릿", "القالب"),
  target: (l: Locale) => t(l, "Contract and billing profile check", "계약·청구 프로필 확인", "التحقق من العقد وملف الفوترة"),
  currencyPath: (l: Locale) => t(l, "Currency and path", "통화와 경로", "العملة والمسار"),
  rules: (l: Locale) => t(l, "Rules", "규칙", "القواعد"),
  ruleCols: (l: Locale) => [t(l, "Rule", "규칙", "القاعدة"), t(l, "Level", "수준", "المستوى"), t(l, "Type", "유형", "النوع"), t(l, "Source", "출처", "المصدر")],
  mapping: (l: Locale) => t(l, "Source rows and columns", "원천 행과 열", "صفوف المصدر وأعمدته"),
  provider: (l: Locale) => t(l, "Provider · source version · mapping revision", "공급사 · 원천 버전 · 매핑 리비전", "المزوّد · إصدار المصدر · نسخة التعيين"),
  accounts: (l: Locale) => t(l, "Accounts", "계정", "الحسابات"),
  fieldCols: (l: Locale) => [t(l, "Binding field", "연결 항목", "حقل الربط"), t(l, "Source column", "원천 열", "عمود المصدر")],
  classes: (l: Locale) => t(l, "Class map", "분류 매핑", "تعيين الفئات"),
  usage: (l: Locale) => t(l, "Usage column", "사용량 키 열", "عمود الاستخدام"),
  links: (l: Locale) => t(l, "Linked runs", "연결된 실행", "التشغيلات المربوطة"),
  linkCols: (l: Locale) => [t(l, "Run", "실행", "التشغيل"), t(l, "Account", "계정", "الحساب"), t(l, "From (UTC)", "시작(UTC)", "من (UTC)"), t(l, "Until (UTC, exclusive)", "종료(UTC, 미포함)", "حتى (UTC، غير مشمول)"), t(l, "Binding version", "연결 규칙 버전", "إصدار الربط"), t(l, "Linked by", "연결자", "ربطه")],
  noLinks: (l: Locale) => t(l, "No run is linked yet.", "아직 연결된 실행이 없습니다.", "لا يوجد تشغيل مربوط بعد."),
  versions: (l: Locale) => t(l, "Versions", "버전", "الإصدارات"),
  none: (l: Locale) => t(l, "None", "없음", "لا يوجد"),
  approve: (l: Locale) => t(l, "Approve", "승인", "اعتماد"),
  approveSelf: (l: Locale) => t(l, "You proposed this record. A second person approves it.", "이 기록은 본인이 제안했습니다. 다른 사람이 승인해야 합니다.", "أنت من اقترح هذا السجل. يعتمده شخص ثانٍ."),
  approved: (l: Locale) => t(l, "Approved. The record is now in force for its dates.", "승인했습니다. 이 기록은 해당 기간에 적용됩니다.", "اعتُمد. أصبح السجل ساريًا في تواريخه."),
  newVersion: (l: Locale) => t(l, "Propose a new version", "새 버전 제안", "اقتراح إصدار جديد"),
  propose: (l: Locale, k: Kind) => t(l, `Propose a ${pick("en", oneWords[k], k).toLowerCase()}`, `${pick("ko", oneWords[k], k)} 제안`, `اقتراح ${pick("ar", oneWords[k], k)}`),
  recordId: (l: Locale) => t(l, "Record ID", "기록 ID", "معرّف السجل"),
  recordIdHint: (l: Locale) => t(l, "Permanent. Letters, digits and . _ : - only. A refused prepare does not use it up.", "고정 값입니다. 영문자, 숫자와 . _ : - 만 쓸 수 있습니다. 준비가 거부되어도 소모되지 않습니다.", "معرّف دائم. أحرف لاتينية وأرقام و . _ : - فقط. لا يُستهلك إذا رُفض الإعداد."),
  spec: (l: Locale) => t(l, "Specification (JSON)", "명세(JSON)", "المواصفة (JSON)"),
  specHint: (l: Locale, k: Kind) => k === "binding"
    ? t(l, "Members: customer, entity, contract, billing_profile, from, to (YYYY-MM-DD), provider, mapping_revision, accounts, classes. The source version and columns come from the pickers above.",
      "항목: customer, entity, contract, billing_profile, from, to(YYYY-MM-DD), provider, mapping_revision, accounts, classes. 원천 버전과 열은 위의 선택값으로 정해집니다.",
      "العناصر: customer وentity وcontract وbilling_profile وfrom وto (YYYY-MM-DD) وprovider وmapping_revision وaccounts وclasses. يأتي إصدار المصدر والأعمدة من المنتقيات أعلاه.")
    : t(l, "Up to 4,096 bytes. Amounts are decimal strings such as \"0.20\" and are never rounded. Starting from an existing record's specification keeps every member the server expects.",
      "최대 4,096바이트입니다. 금액은 \"0.20\" 같은 십진 문자열이며 반올림하지 않습니다. 기존 기록의 명세에서 시작하면 서버가 요구하는 항목이 모두 유지됩니다.",
      "حتى 4,096 بايت. المبالغ سلاسل عشرية مثل \"0.20\" ولا تُقرَّب أبدًا. البدء من مواصفة سجل موجود يحتفظ بكل العناصر التي يتوقعها الخادم."),
  specMissing: (l: Locale) => t(l, "Enter the specification.", "명세를 입력하세요.", "أدخل المواصفة."),
  specLong: (l: Locale) => t(l, "The specification is longer than 4,096 bytes. Remove unused rules.", "명세가 4,096바이트를 넘습니다. 쓰지 않는 규칙을 지우세요.", "المواصفة أطول من 4,096 بايت. احذف القواعد غير المستخدمة."),
  specJson: (l: Locale) => t(l, "This is not a JSON object. Check brackets, quotes and commas.", "JSON 객체가 아닙니다. 괄호, 따옴표, 쉼표를 확인하세요.", "هذا ليس كائن JSON. تحقّق من الأقواس وعلامات الاقتباس والفواصل."),
  specJsonAt: (l: Locale, line: number, column: number) => t(l, `Not valid JSON near line ${line}, column ${column}. Check brackets, quotes and commas there.`, `${line}행 ${column}열 근처가 올바른 JSON이 아닙니다. 그 부근의 괄호, 따옴표, 쉼표를 확인하세요.`, `ليس JSON صالحًا قرب السطر ${line}، العمود ${column}. تحقّق من الأقواس وعلامات الاقتباس والفواصل هناك.`),
  specFrom: (l: Locale) => t(l, "The policy needs \"From\" (capital F) as a UTC date and time, for example \"2026-10-01T00:00:00Z\".", "정책에는 \"From\"(대문자 F)이 UTC 날짜·시각으로 있어야 합니다. 예: \"2026-10-01T00:00:00Z\".", "تحتاج السياسة إلى \"From\" (بحرف F كبير) بتاريخ ووقت UTC، مثل \"2026-10-01T00:00:00Z\"."),
  insertExample: (l: Locale) => t(l, "Insert example", "예시 넣기", "إدراج مثال"),
  exampleData: (l: Locale) => t(l, "Example data", "예시 데이터", "بيانات المثال"),
  exampleSynthetic: (l: Locale) => t(l, "Synthetic source rows (change the dates)", "합성 원천 행(날짜를 바꾸세요)", "صفوف مصدر اصطناعية (غيّر التواريخ)"),
  exampleFocus: (l: Locale) => t(l, "FOCUS 1.2 demo file (demo-1.2-2027-01.csv)", "FOCUS 1.2 시연 파일(demo-1.2-2027-01.csv)", "ملف تجريبي FOCUS 1.2 (demo-1.2-2027-01.csv)"),
  exampleFocusHint: (l: Locale) => t(l, "Its rows cover January 2027.", "이 파일의 행은 2027년 1월을 다룹니다.", "تغطي صفوفه يناير 2027."),
  exampleSyntheticHint: (l: Locale) => t(l, "The seeded synthetic rows cover October 2026, which can no longer be priced; set the dates to the rows you upload.", "시드된 합성 행은 2026년 10월분이라 더 이상 가격을 정할 수 없습니다. 업로드하는 행에 맞게 날짜를 바꾸세요.", "تغطي الصفوف الاصطناعية المزروعة أكتوبر 2026 ولم يعد ممكنًا تسعيرها؛ اضبط التواريخ على الصفوف التي ترفعها."),
  exampleFollows: (l: Locale) => t(l, "The example follows the source version above.", "예시는 위에서 고른 원천 버전을 따릅니다.", "يتبع المثال إصدار المصدر أعلاه."),
  afterToday: (l: Locale) => t(l, "A policy or binding must start after today (UTC); the server refuses an earlier start.", "정책과 연결 규칙은 오늘(UTC) 이후에 시작해야 합니다. 그보다 이른 시작은 서버가 거부합니다.", "يجب أن تبدأ السياسة أو الربط بعد اليوم (UTC)؛ يرفض الخادم أي بداية أبكر."),
  exampleNote: (l: Locale) => t(l, "The example uses the sample IDs from the server's own tests. Replace the customer, seller, contract, billing profile, dates and rules with yours before preparing.", "예시는 서버 테스트의 샘플 ID를 씁니다. 준비하기 전에 고객, 판매 법인, 계약, 청구 프로필, 날짜와 규칙을 실제 값으로 바꾸세요.", "يستخدم المثال معرّفات العيّنة من اختبارات الخادم نفسها. استبدل العميل والبائع والعقد وملف الفوترة والتواريخ والقواعد بقيمك قبل الإعداد."),
  required: (l: Locale) => t(l, "Required members", "필수 항목", "العناصر المطلوبة"),
  startFrom: (l: Locale) => t(l, "Start from an approved record", "승인된 기록에서 시작", "البدء من سجل معتمد"),
  useRecord: (l: Locale) => t(l, "Use its specification", "이 명세 사용", "استخدام مواصفته"),
  startHint: (l: Locale) => t(l, "Replaces the text in the specification field.", "명세 칸의 내용을 바꿉니다.", "يستبدل النص في حقل المواصفة."),
  specTitle: (l: Locale) => t(l, "Specification as recorded", "기록된 명세", "المواصفة كما سُجّلت"),
  specLoading: (l: Locale) => t(l, "Reading the specification…", "명세를 읽는 중…", "جارٍ قراءة المواصفة…"),
  specUnread: (l: Locale) => t(l, "The specification could not be read, so approval is not offered.", "명세를 읽지 못해 승인을 제공하지 않습니다.", "تعذّرت قراءة المواصفة، لذا لا يُعرض الاعتماد."),
  approveKind: (l: Locale, k: Kind) => t(l, `Approve this ${pick("en", oneWords[k], k).toLowerCase()}`, `이 ${pick("ko", oneWords[k], k)} 승인`, `اعتماد ${pick("ar", oneWords[k], k)} هذا`),
  approveNeeds: (l: Locale) => t(l, "Approving any pricing record needs Approve pricing policy. Read the specification above before approving.", "모든 가격 기록의 승인에는 가격 정책 승인 권한이 필요합니다. 승인하기 전에 위의 명세를 읽으세요.", "يتطلب اعتماد أي سجل تسعير صلاحية اعتماد سياسة التسعير. اقرأ المواصفة أعلاه قبل الاعتماد."),
  openRuns: (l: Locale) => t(l, "Open Normalized runs", "정규화 실행 열기", "فتح عمليات التوحيد"),
  idInvalid: (l: Locale) => t(l, "Use letters, digits and . _ : - only, up to 128.", "영문자, 숫자와 . _ : - 만 최대 128자까지 쓸 수 있습니다.", "استخدم أحرفًا لاتينية وأرقامًا و . _ : - فقط، حتى 128."),
  replaces: (l: Locale) => t(l, "Replaces version", "대체할 버전", "يحلّ محل الإصدار"),
  usesTemplate: (l: Locale) => t(l, "Built from template", "사용할 템플릿", "مبني على القالب"),
  noTemplate: (l: Locale) => t(l, "No template", "템플릿 없음", "بلا قالب"),
  templateHint: (l: Locale) => t(l, "Only approved templates are offered.", "승인된 템플릿만 표시합니다.", "تُعرض القوالب المعتمدة فقط."),
  prepare: (l: Locale) => t(l, "Prepare", "준비", "إعداد"),
  preparing: (l: Locale) => t(l, "Preparing…", "준비 중…", "جارٍ الإعداد…"),
  prepared: (l: Locale) => t(l, "Prepared. The server checked the specification; nothing is recorded yet. Check the facts, then propose with a reason.", "준비했습니다. 서버가 명세를 확인했으며 아직 기록되지 않았습니다. 내용을 확인한 뒤 사유와 함께 제안하세요.", "أُعدّ. فحص الخادم المواصفة ولم يُسجَّل شيء بعد. راجع الحقائق ثم اقترح مع ذكر السبب."),
  preparation: (l: Locale) => t(l, "Preparation digest", "준비 다이제스트", "بصمة الإعداد"),
  targetFacts: (l: Locale) => t(l, "Contract revision · billing revision · fingerprint", "계약 리비전 · 청구 리비전 · 지문", "نسخة العقد · نسخة الفوترة · البصمة"),
  edit: (l: Locale) => t(l, "Edit the specification", "명세 수정", "تعديل المواصفة"),
  proposed: (l: Locale) => t(l, "Proposed. A second person with Approve pricing policy must now approve it in this list.", "제안했습니다. 이제 가격 정책 승인 권한이 있는 다른 사람이 이 목록에서 승인해야 합니다.", "اقتُرح. يجب الآن أن يعتمده شخص ثانٍ لديه صلاحية اعتماد سياسة التسعير في هذه القائمة."),
  proposeNote: (l: Locale) => t(l, "Proposing records the specification as pending. It is not in force until a second person approves it.", "제안하면 명세가 승인 대기로 기록됩니다. 다른 사람이 승인하기 전에는 적용되지 않습니다.", "يسجّل الاقتراح المواصفة معلّقة. لا تسري حتى يعتمدها شخص ثانٍ."),
  unexpected: (l: Locale) => t(l, "The server answered, but not about this record. Read the list again before trying again.", "서버가 응답했지만 이 기록에 대한 응답이 아닙니다. 다시 시도하기 전에 목록을 다시 조회하세요.", "ردّ الخادم لكن ليس عن هذا السجل. اقرأ القائمة مجددًا قبل المحاولة مجددًا."),
  refusedTitle: (l: Locale) => t(l, "Refused", "거부됨", "مرفوض"),
  refusal: (l: Locale, key: string) => pick(l, refusalWords[key], ""),
  linkRefusal: (l: Locale, key: string) => pick(l, linkRefusalWords[key], pick(l, refusalWords[key], "")),
  link: (l: Locale) => t(l, "Link a counted run", "집계 대상 실행 연결", "ربط تشغيل محتسب"),
  linkLead: (l: Locale) => t(l, "Linking tells capture which counted run feeds this contract for the period. It needs Use pricing policy.", "연결하면 이 기간에 어느 집계 대상 실행이 계약에 들어가는지 정해집니다. 가격 정책 적용 권한이 필요합니다.", "يحدد الربط أي تشغيل محتسب يُغذّي هذا العقد في الفترة. يتطلب صلاحية تطبيق سياسة التسعير."),
  linkNeedsApproval: (l: Locale) => t(l, "Only an approved binding can be linked.", "승인된 연결 규칙만 연결할 수 있습니다.", "لا يمكن ربط إلا ربطٍ معتمد."),
  run: (l: Locale) => t(l, "Counted run", "집계 대상 실행", "التشغيل المحتسب"),
  runHint: (l: Locale) => t(l, "Counted runs of this binding's provider and source version, newest first, from the latest 100 runs.", "이 연결 규칙의 공급사·원천 버전과 같은 집계 대상 실행만 최근 실행 100개 중에서 최신순으로 표시합니다.", "التشغيلات المحتسبة لمزوّد هذا الربط وإصدار مصدره، الأحدث أولًا، من آخر 100 تشغيل."),
  period: (l: Locale) => t(l, "Billing period start (UTC)", "청구 기간 시작일(UTC)", "بداية فترة الفوترة (UTC)"),
  periodHint: (l: Locale) => t(l, "The run's billing window start as YYYY-MM-DD. Filled with the first day of the run's period; change it if the run's window starts on another day.", "실행 청구 기간의 시작일(YYYY-MM-DD)입니다. 실행 기간의 첫날로 채워지며, 실행의 기간이 다른 날 시작하면 바꾸세요.", "بداية نافذة فوترة التشغيل بصيغة YYYY-MM-DD. تُملأ باليوم الأول من فترة التشغيل؛ غيّرها إن بدأت نافذة التشغيل في يوم آخر."),
  dayInvalid: (l: Locale) => t(l, "Enter a date as YYYY-MM-DD.", "YYYY-MM-DD 형식의 날짜를 입력하세요.", "أدخل تاريخًا بصيغة YYYY-MM-DD."),
  linked: (l: Locale) => t(l, "Linked. The run can now be captured with the policy for this contract.", "연결했습니다. 이제 이 계약의 정책으로 실행을 계산할 수 있습니다.", "رُبط. يمكن الآن احتساب التشغيل بسياسة هذا العقد."),
  noRuns: (l: Locale) => t(l, "No counted run of this binding's provider and source version is available. Prepare one in Normalized runs first.", "이 연결 규칙의 공급사·원천 버전과 같은 집계 대상 실행이 없습니다. 먼저 정규화 실행에서 준비하세요.", "لا يوجد تشغيل محتسب لمزوّد هذا الربط وإصدار مصدره. أعِدّ واحدًا في عمليات التوحيد أولًا."),
};

type Member = [string, W];
const scope: W = ["Workspace is this workspace. Customer, Entity, Contract and BillingProfile name the contract.", "Workspace는 현재 업무 공간입니다. Customer, Entity, Contract, BillingProfile로 계약을 지정합니다.", "Workspace هي مساحة العمل هذه. وتحدد Customer وEntity وContract وBillingProfile العقد."];
const memberWords: Record<Kind, Member[]> = {
  template: [
    ["Mode", ["\"synthetic\"", "\"synthetic\"", "\"synthetic\""]],
    ["Scope", ["Workspace only; the other members stay empty.", "Workspace만 넣고 나머지 항목은 비워 둡니다.", "Workspace فقط؛ وتبقى العناصر الأخرى فارغة."]],
    ["From, To", ["Capitalised. UTC midnight such as \"2026-10-01T00:00:00Z\"; To is exclusive.", "대문자로 시작합니다. \"2026-10-01T00:00:00Z\" 같은 UTC 자정이며 To는 미포함입니다.", "بحرف كبير. منتصف ليل UTC مثل \"2026-10-01T00:00:00Z\"؛ وTo غير مشمول."]],
    ["Policy", ["ID, Version, Currency, CostBasis, Quantum, Mode, Path, Eligible, Rules.", "ID, Version, Currency, CostBasis, Quantum, Mode, Path, Eligible, Rules.", "ID وVersion وCurrency وCostBasis وQuantum وMode وPath وEligible وRules."]],
    ["Profile, Limits", ["Decimal precision and the rule, tier, discount and line limits.", "십진 정밀도와 규칙·구간·할인·라인 한도입니다.", "الدقة العشرية وحدود القواعد والشرائح والخصومات والأسطر."]],
  ],
  policy: [],
  binding: [
    ["customer, entity, contract, billing_profile", ["Lower case. The contract the rows feed.", "소문자입니다. 행이 들어갈 계약입니다.", "بأحرف صغيرة. العقد الذي تُغذّيه الصفوف."]],
    ["from, to", ["Dates as YYYY-MM-DD; to is exclusive.", "YYYY-MM-DD 날짜이며 to는 미포함입니다.", "تواريخ بصيغة YYYY-MM-DD؛ وto غير مشمول."]],
    ["provider, mapping_revision", ["The source the rows come from; the source version is chosen above.", "행이 오는 원천입니다. 원천 버전은 위에서 고릅니다.", "المصدر الذي تأتي منه الصفوف؛ ويُختار إصدار المصدر أعلاه."]],
    ["accounts", ["The provider accounts to include.", "포함할 공급사 계정입니다.", "حسابات المزوّد المشمولة."]],
    ["classes", ["Maps each value of the chosen class column to csp_usage, service_fee, licence or other.", "선택한 분류 열의 각 값을 csp_usage, service_fee, licence, other 중 하나로 매핑합니다.", "تعيّن كل قيمة في عمود الفئة المختار إلى csp_usage أو service_fee أو licence أو other."]],
  ],
};
memberWords.policy = memberWords.template.map(([n, w]) => (n === "Scope" ? [n, scope] : n === "From, To" ? [n, [w[0].replace("Capitalised.", "Capitalised: \"From\", not \"from\"."), w[1].replace("대문자로 시작합니다.", "\"from\"이 아닌 대문자 \"From\"입니다."), w[2].replace("بحرف كبير.", "بحرف كبير: \"From\" وليس \"from\".")]] : [n, w]) as Member);

export const members = (l: Locale, k: Kind): [string, string][] => memberWords[k].map(([n, w]) => [n, t(l, w[0], w[1], w[2])]);

export function problemText(l: Locale, p: SpecProblem): string | undefined {
  switch (p.kind) {
    case "missing": return b.specMissing(l);
    case "long": return b.specLong(l);
    case "json": return p.line ? b.specJsonAt(l, p.line, p.column) : b.specJson(l);
    case "from": return b.specFrom(l);
    default: return undefined;
  }
}

const roleWords: Record<string, W> = {
  class: ["Class column", "분류 열", "عمود الفئة"],
  quantity: ["Quantity column", "수량 열", "عمود الكمية"],
  sku: ["SKU column", "SKU 열", "عمود SKU"],
  service: ["Service column", "서비스 열", "عمود الخدمة"],
  group: ["Group column", "그룹 열", "عمود المجموعة"],
  usage: ["Usage column", "사용량 키 열", "عمود الاستخدام"],
  outcome: ["Outcome column", "결과 열", "عمود النتيجة"],
};

export const k = {
  title: (l: Locale) => t(l, "Source columns", "원천 열", "أعمدة المصدر"),
  lead: (l: Locale) => t(l, "Choose the source version before the columns.", "열보다 먼저 원천 버전을 고르세요.", "اختر إصدار المصدر قبل الأعمدة."),
  version: (l: Locale) => t(l, "Source version", "원천 버전", "إصدار المصدر"),
  versionHint: (l: Locale) => t(l, "Changing it clears the column choices.", "바꾸면 열 선택이 모두 지워집니다.", "تغييره يمسح اختيارات الأعمدة."),
  role: (l: Locale, r: string) => pick(l, roleWords[r], r),
  none: (l: Locale) => t(l, "None", "없음", "لا يوجد"),
  choose: (l: Locale) => t(l, "Choose…", "선택…", "اختر…"),
  quantityHint: (l: Locale) => t(l, "On FOCUS, choose pricing_quantity. consumed_quantity is refused for runs with credit rows, because each row's quantity sign must match its cost sign.", "FOCUS에서는 pricing_quantity를 고르세요. 각 행의 수량 부호가 비용 부호와 같아야 하므로, 크레딧 행이 있는 실행에서는 consumed_quantity가 거부됩니다.", "في FOCUS اختر pricing_quantity. يُرفض consumed_quantity للتشغيلات التي فيها صفوف رصيد دائن، لأن إشارة كمية كل صف يجب أن تطابق إشارة تكلفته."),
  consumedFact: (l: Locale) => t(l, "consumed_quantity: capture refuses runs with credit rows. Propose a new version with pricing_quantity.", "consumed_quantity: 크레딧 행이 있는 실행은 계산에서 거부됩니다. pricing_quantity로 새 버전을 제안하세요.", "consumed_quantity: يرفض الاحتساب التشغيلات التي فيها صفوف رصيد دائن. اقترح إصدارًا جديدًا باستخدام pricing_quantity."),
  classHint: (l: Locale) => t(l, "The column whose values the class map uses.", "분류 매핑이 값을 읽는 열입니다.", "العمود الذي تستخدم خريطةُ الفئات قيمَه."),
  costs: (l: Locale) => t(l, "Cost columns (chosen by the policy's cost basis)", "비용 열(정책 원가 기준으로 선택)", "أعمدة التكلفة (يختارها أساس تكلفة السياسة)"),
  currency: (l: Locale) => t(l, "Currency column", "통화 열", "عمود العملة"),
  loading: (l: Locale) => t(l, "Reading the source columns…", "원천 열을 읽는 중…", "جارٍ قراءة أعمدة المصدر…"),
  failed: (l: Locale) => t(l, "The source columns could not be read, so a charge binding cannot be prepared. Try again; if it keeps failing, check Status and settings.", "원천 열을 읽지 못해 청구 연결 규칙을 준비할 수 없습니다. 다시 시도하고, 계속 실패하면 상태·설정을 확인하세요.", "تعذّرت قراءة أعمدة المصدر، لذا لا يمكن إعداد ربط الرسوم. أعد المحاولة؛ وإن استمر الفشل فافحص الحالة والإعدادات."),
  blockedLoading: (l: Locale) => t(l, "Wait until the source columns are read.", "원천 열을 다 읽을 때까지 기다리세요.", "انتظر حتى تُقرأ أعمدة المصدر."),
  blockedFailed: (l: Locale) => t(l, "Prepare is unavailable until the source columns can be read; see above.", "원천 열을 읽을 수 있을 때까지 준비할 수 없습니다. 위를 확인하세요.", "الإعداد غير متاح حتى يمكن قراءة أعمدة المصدر؛ انظر أعلاه."),
  basis: (l: Locale, c: string) => (c === "billed" ? t(l, "Billed cost", "청구 비용", "التكلفة المفوترة") : c === "effective" ? t(l, "Effective cost", "실효 비용", "التكلفة الفعلية") : c),
  missingVersion: (l: Locale) => t(l, "Choose the source version.", "원천 버전을 고르세요.", "اختر إصدار المصدر."),
  missingClass: (l: Locale) => t(l, "Choose the class column.", "분류 열을 고르세요.", "اختر عمود الفئة."),
  notOffered: (l: Locale) => t(l, "This column is not offered for this role any more. Choose another.", "이 열은 더 이상 이 역할에 제공되지 않습니다. 다른 열을 고르세요.", "لم يعد هذا العمود معروضًا لهذا الدور. اختر عمودًا آخر."),
  mergeNote: (l: Locale) => t(l, "source_version, fields, usage and outcome come from the pickers above and are written into the text.", "source_version, fields, usage, outcome은 위의 선택값으로 정해지며 텍스트에 반영됩니다.", "تأتي source_version وfields وusage وoutcome من المنتقيات أعلاه وتُكتب في النص."),
};
