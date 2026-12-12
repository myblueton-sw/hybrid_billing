import type { Tr } from "../planning/copy";

export type InterimEntry = {
  screen: string;
  tab?: string;
  step: string;
  purpose: Tr;
  meanwhile: string;
  meanwhileView?: string;
  meanwhileText: Tr;
};

export const interimCopy = {
  title: ["이 화면은 아직 사용할 수 없습니다.", "This page isn't available yet.", "هذه الصفحة غير متاحة بعد."] as Tr,
  suffix: ["(준비 중)", "(not yet available)", "(غير متاح بعد)"] as Tr,
  about: [
    "이 화면은 아직 만들어지지 않았습니다. 다른 화면은 데모 데이터를 사용합니다.",
    "This page is not built yet; other pages use demo data.",
    "هذه الصفحة لم تُبنَ بعد؛ تستخدم الصفحات الأخرى البيانات التجريبية.",
  ] as Tr,
};

export const hybridBillingSteps = [
  "S1", "S2.1a", "S2.1b", "S2.2", "S2.3", "S2.4", "S2.5", "S3.1", "S3.2", "S3.3",
  "S4.1", "S4.2", "S4.4", "S4.5", "S4.6", "S4.7", "S5.1", "S5.2", "S5.3",
  "S6.1a", "S6.1b", "S6.2", "S6.3", "S6.4a", "S6.4b",
  "S7.1a", "S7.1b", "S7.2a", "S7.2b", "S7.3a", "S7.3b", "S7.3c", "S7.4",
  "S8.1a", "S8.1b", "S8.2a", "S8.2b", "S9.1a", "S9.1b", "S9.2", "S9.3", "S9.4",
  "S10.1", "S10.2", "S10.3", "S10.4", "S10.5", "S10.6", "S10.7",
] as const;

export const mergedSteps: readonly string[] = ["S1", "S4.1"];

export const interimEntries: readonly InterimEntry[] = [
  {
    screen: "O04",
    step: "S5.2",
    purpose: [
      "이 화면에서는 고객별 계정, 계약, 요금, 월별 청구, 승인, 청구서와 문의를 한곳에서 보여 줄 예정입니다.",
      "This page will show each customer's accounts, contract, pricing, monthly charges, approvals, invoices and inquiries in one place.",
      "ستعرض هذه الصفحة في مكان واحد حسابات كل عميل وعقده وتسعيره ورسومه الشهرية وموافقاته وفواتيره واستفساراته.",
    ],
    meanwhile: "O03",
    meanwhileText: [
      "그동안 {link}에서 고객 계약을 설정하세요.",
      "Meanwhile, set up customer contracts in {link}.",
      "في الأثناء، اضبط عقود العملاء في {link}.",
    ],
  },
  {
    screen: "B10",
    step: "S7.4",
    purpose: [
      "이 화면에서는 적용된 청구 범위를 청구 항목과 제출 내역까지 추적해 보여 줄 예정입니다.",
      "This page will trace applied billing coverage through charge lines and submissions.",
      "ستتتبّع هذه الصفحة تغطية الفوترة المطبّقة عبر بنود الرسوم والتقديمات.",
    ],
    meanwhile: "B08",
    meanwhileView: "charges",
    meanwhileText: [
      "그동안 {link}에서 청구 항목을 검토하세요.",
      "Meanwhile, review charge lines in {link}.",
      "في الأثناء، راجع بنود الرسوم في {link}.",
    ],
  },
  {
    screen: "B11",
    step: "S7.3c",
    purpose: [
      "이 화면에서는 고객 잔액, 크레딧, 예약 금액과 청구 문의를 보여 줄 예정입니다.",
      "This page will show customer balances, credits, reservations and billing inquiries.",
      "ستعرض هذه الصفحة أرصدة العملاء والأرصدة الدائنة والمبالغ المحجوزة واستفسارات الفوترة.",
    ],
    meanwhile: "O03",
    meanwhileView: "payment-terms",
    meanwhileText: [
      "그동안 {link}에서 고객별 납부 조건을 확인하세요.",
      "Meanwhile, check each customer's payment terms in {link}.",
      "في الأثناء، تحقّق من شروط الدفع لكل عميل في {link}.",
    ],
  },
  {
    screen: "I01",
    step: "S7.1b",
    purpose: [
      "이 화면에서는 고객·월별 청구서 초안, 발행된 청구서와 정정 내역을 보여 줄 예정입니다.",
      "This page will show invoice drafts, issued invoices and corrections per customer and month.",
      "ستعرض هذه الصفحة مسودات الفواتير والفواتير الصادرة والتصحيحات لكل عميل وشهر.",
    ],
    meanwhile: "B08",
    meanwhileView: "charges",
    meanwhileText: [
      "그동안 {link}에서 청구 금액을 검토하세요.",
      "Meanwhile, review charges in {link}.",
      "في الأثناء، راجع الرسوم في {link}.",
    ],
  },
  {
    screen: "I02",
    step: "S8.2a",
    purpose: [
      "이 화면에서는 승인된 청구서를 ERP와 수신자에게 인계·전달한 결과를 보여 줄 예정입니다.",
      "This page will show how approved invoices are handed off to ERP and delivered to recipients.",
      "ستعرض هذه الصفحة كيفية تسليم الفواتير المعتمدة إلى نظام ERP وإرسالها إلى المستلمين.",
    ],
    meanwhile: "B09",
    meanwhileView: "pending",
    meanwhileText: [
      "그동안 {link}에서 대기 중인 승인 요청을 결정하세요.",
      "Meanwhile, decide pending approval requests in {link}.",
      "في الأثناء، اتخذ القرار في طلبات الموافقة المعلّقة في {link}.",
    ],
  },
  {
    screen: "I03",
    step: "S8.1a",
    purpose: [
      "이 화면에서는 인계 파일의 생성과 반영 결과를 보여 줄 예정입니다.",
      "This page will show generated handoff files and whether each was applied.",
      "ستعرض هذه الصفحة ملفات التسليم المُنشأة وما إذا طُبّق كل منها.",
    ],
    meanwhile: "O03",
    meanwhileView: "documents",
    meanwhileText: [
      "그동안 {link}에서 문서 발행 설정을 확인하세요.",
      "Meanwhile, check document settings in {link}.",
      "في الأثناء، تحقّق من إعدادات المستندات في {link}.",
    ],
  },
  {
    screen: "I04",
    step: "S8.1b",
    purpose: [
      "이 화면에서는 수신자별 전달 패키지와 전달 이력을 보여 줄 예정입니다.",
      "This page will show delivery packages per recipient and their delivery history.",
      "ستعرض هذه الصفحة حزم الإرسال لكل مستلم وسجل إرسالها.",
    ],
    meanwhile: "O03",
    meanwhileView: "documents",
    meanwhileText: [
      "그동안 {link}에서 문서 수신자를 확인하세요.",
      "Meanwhile, check document recipients in {link}.",
      "في الأثناء، تحقّق من مستلمي المستندات في {link}.",
    ],
  },
  {
    screen: "R01",
    step: "S9.3",
    purpose: [
      "이 화면에서는 기간별 비용, 청구와 마진 리포트를 보여 줄 예정입니다.",
      "This page will show cost, charge and margin reports by period.",
      "ستعرض هذه الصفحة تقارير التكلفة والرسوم والهامش حسب الفترة.",
    ],
    meanwhile: "S04",
    meanwhileText: [
      "그동안 {link}에서 수집된 비용을 살펴보세요.",
      "Meanwhile, explore collected costs in {link}.",
      "في الأثناء، استكشف التكاليف المجمّعة في {link}.",
    ],
  },
  {
    screen: "R02",
    step: "S9.4",
    purpose: [
      "이 화면에서는 청구 관련 변경 이력과 감사 기록을 보여 줄 예정입니다.",
      "This page will show the change history and audit records behind billing.",
      "ستعرض هذه الصفحة سجل التغييرات وسجلات التدقيق الخاصة بالفوترة.",
    ],
    meanwhile: "B09",
    meanwhileView: "history",
    meanwhileText: [
      "그동안 {link}에서 결정 이력을 확인하세요.",
      "Meanwhile, see decision history in {link}.",
      "في الأثناء، اطّلع على سجل القرارات في {link}.",
    ],
  },
  {
    screen: "U04",
    step: "S10.2",
    purpose: [
      "이 화면에서는 처리가 필요한 모든 항목을 담당자와 함께 보여 줄 예정입니다.",
      "This page will list every action needed, with who can act on it.",
      "ستعرض هذه الصفحة كل الإجراءات المطلوبة ومن يمكنه تنفيذ كل منها.",
    ],
    meanwhile: "B09",
    meanwhileView: "pending",
    meanwhileText: [
      "그동안 {link}에서 결정을 기다리는 요청을 확인하세요.",
      "Meanwhile, see requests waiting for a decision in {link}.",
      "في الأثناء، اطّلع على الطلبات التي تنتظر قرارًا في {link}.",
    ],
  },
  {
    screen: "U03",
    step: "S10.2",
    purpose: [
      "이 화면에서는 나에게 배정된 작업과 알림을 보여 줄 예정입니다.",
      "This page will show the work and notifications assigned to you.",
      "ستعرض هذه الصفحة الأعمال والإشعارات المسندة إليك.",
    ],
    meanwhile: "B09",
    meanwhileView: "pending",
    meanwhileText: [
      "그동안 {link}에서 결정을 기다리는 요청을 확인하세요.",
      "Meanwhile, see requests waiting for a decision in {link}.",
      "في الأثناء، اطّلع على الطلبات التي تنتظر قرارًا في {link}.",
    ],
  },
  {
    screen: "A01",
    step: "S10.6",
    purpose: [
      "이 화면에서는 청구 데이터에 대한 질문에 답하는 어시스턴트를 제공할 예정입니다.",
      "This page will answer questions about your billing data.",
      "ستجيب هذه الصفحة عن الأسئلة المتعلقة ببيانات الفوترة.",
    ],
    meanwhile: "S04",
    meanwhileText: [
      "그동안 {link}에서 수집된 비용을 살펴보세요.",
      "Meanwhile, explore collected costs in {link}.",
      "في الأثناء، استكشف التكاليف المجمّعة في {link}.",
    ],
  },
  {
    screen: "P06",
    step: "S10.5",
    purpose: [
      "이 화면에서는 데모 데이터의 시나리오와 생성 결과를 보여 줄 예정입니다.",
      "This page will show the demo data scenarios and what each load created.",
      "ستعرض هذه الصفحة سيناريوهات البيانات التجريبية وما أنشأه كل تحميل.",
    ],
    meanwhile: "S03",
    meanwhileText: [
      "그동안 {link}에서 불러온 데모 입력을 확인하세요.",
      "Meanwhile, see the loaded demo inputs in {link}.",
      "في الأثناء، اطّلع على المدخلات التجريبية المحمّلة في {link}.",
    ],
  },
  {
    screen: "B09",
    tab: "delegation",
    step: "S10.4",
    purpose: [
      "이 화면에서는 승인 위임 기록을 보여 줄 예정입니다.",
      "This page will show approval delegation records.",
      "ستعرض هذه الصفحة سجلات تفويض الموافقات.",
    ],
    meanwhile: "B09",
    meanwhileView: "history",
    meanwhileText: [
      "그동안 {link}에서 결정 이력을 확인하세요.",
      "Meanwhile, see decision history in {link}.",
      "في الأثناء، اطّلع على سجل القرارات في {link}.",
    ],
  },
  {
    screen: "B09",
    tab: "recognition",
    step: "S8.2b",
    purpose: [
      "이 화면에서는 수익 인식 승인 요청을 보여 줄 예정입니다.",
      "This page will show revenue recognition approval requests.",
      "ستعرض هذه الصفحة طلبات اعتماد إثبات الإيرادات.",
    ],
    meanwhile: "B09",
    meanwhileView: "pending",
    meanwhileText: [
      "그동안 {link}에서 대기 중인 요청을 결정하세요.",
      "Meanwhile, decide pending requests in {link}.",
      "في الأثناء، اتخذ القرار في الطلبات المعلّقة في {link}.",
    ],
  },
];

export function interimFor(screen: string, tab: string): InterimEntry | undefined {
  return (
    interimEntries.find((e) => e.screen === screen && !e.tab) ??
    interimEntries.find((e) => e.screen === screen && e.tab === tab)
  );
}

export function interimScreen(screen: string): boolean {
  return interimEntries.some((e) => e.screen === screen && !e.tab);
}

export function interimTab(screen: string, tab: string): boolean {
  return !interimScreen(screen) && interimEntries.some((e) => e.screen === screen && e.tab === tab);
}
