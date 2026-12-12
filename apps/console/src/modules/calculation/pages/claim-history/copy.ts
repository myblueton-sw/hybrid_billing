import type { Locale } from "../../../../shared/types";

export const t = (l: Locale, en: string, ko: string, ar: string) => (l === "ko" ? ko : l === "ar" ? ar : en);

type Tr3 = [string, string, string];
const pick = (l: Locale, v: Tr3) => t(l, v[0], v[1], v[2]);
const known = (table: Record<string, Tr3>) => (l: Locale, key: string) => (table[key] ? pick(l, table[key]) : "");

const tabs: Record<string, Tr3> = {
  ledger: ["Coverage by contract", "계약별 반영 범위", "التغطية حسب العقد"],
  partial: ["Prepaid and committed balances", "선불·약정 잔액", "الأرصدة المدفوعة مسبقًا والملتزم بها"],
  reversals: ["Reversals", "반영 취소", "عمليات العكس"],
  references: ["External orders and holds", "외부 주문·보류", "الطلبات الخارجية والإيقافات"],
};
export const tabLabel = (l: Locale, k: string) => pick(l, tabs[k] ?? tabs.ledger);

export const billingLabel = known({
  platform: ["Billed in Hybrid Billing", "이 서비스에서 청구", "تُفوتَر في هذه الخدمة"],
  external_order: ["Billed by external order", "외부 주문으로 청구", "تُفوتَر بطلب خارجي"],
  route_unknown: ["Billing route unknown", "청구 경로 미확인", "مسار الفوترة غير معروف"],
  not_billable: ["Not billed", "청구 대상 아님", "غير مفوتَر"],
  pending_approval: ["Waiting for approval", "승인 대기", "بانتظار الموافقة"],
  withdrawn: ["Withdrawn", "철회됨", "مسحوب"],
});

export const kindLabel = known({
  csp_usage: ["Cloud usage", "클라우드 사용량", "استخدام السحابة"],
  msp_service: ["Managed service", "관리 서비스", "خدمة مُدارة"],
  other: ["Other", "기타", "أخرى"],
});

export const revisionState = known({
  approved: ["Approved", "승인됨", "معتمد"],
  pending: ["Waiting for approval", "승인 대기", "بانتظار الموافقة"],
  withdrawn: ["Withdrawn", "철회됨", "مسحوب"],
});

export const applicationState = known({
  reserved: ["Reserved", "예약됨", "محجوز"],
  confirmed: ["Applied", "반영됨", "مُطبَّق"],
  released: ["Released", "해제됨", "مُحرَّر"],
  replaced: ["Replaced", "대체됨", "مُستبدَل"],
  expired: ["Expired", "만료됨", "منتهي الصلاحية"],
  reversed: ["Reversed", "반영 취소됨", "معكوس"],
});

export const reversalState = known({
  pending: ["Waiting for approval", "승인 대기", "بانتظار الموافقة"],
  effective: ["In effect", "적용 중", "سارٍ"],
  cancelled: ["Cancelled", "취소됨", "ملغى"],
});

export const holdKind = known({
  route_unknown: ["Billing route unknown", "청구 경로 미확인", "مسار الفوترة غير معروف"],
  claim_conflict: ["Overlapping coverage", "반영 범위 중복", "تغطية متداخلة"],
});

export const holdState = known({
  held: ["On hold", "보류 중", "معلّق"],
  resolved: ["Resolved", "해소됨", "تمت المعالجة"],
});

export const contractState = known({
  active: ["Active", "활성", "نشط"],
  suspended: ["Suspended", "일시 중지", "موقوف"],
  ended: ["Ended", "종료", "منتهٍ"],
  not_started: ["Not started", "시작 전", "لم يبدأ"],
});

export const modeLabel = known({
  interval: ["Period", "기간", "فترة"],
  source: ["Prepaid source", "선불 원천", "مصدر مدفوع مسبقًا"],
});

export const c = {
  rights: (l: Locale) =>
    t(
      l,
      "You can view this trace. Coverage is applied and reversed by bill runs and approvals, not on this page.",
      "이 추적은 조회만 할 수 있습니다. 반영과 취소는 이 화면이 아니라 청구 실행과 승인에서 이루어집니다.",
      "يمكنك عرض هذا التتبّع فقط. تُطبَّق التغطية وتُعكس من تشغيلات الفوترة والموافقات، لا من هذه الصفحة.",
    ),
  customer: (l: Locale) => t(l, "Customer", "고객", "العميل"),
  allCustomers: (l: Locale) => t(l, "All customers", "전체 고객", "جميع العملاء"),
  loading: (l: Locale) => t(l, "Reading contracts and their billing coverage…", "계약과 청구 반영 범위를 불러오는 중입니다…", "جارٍ قراءة العقود وتغطية فوترتها…"),
  failedTitle: (l: Locale) => t(l, "The billing coverage trace could not be read", "청구 반영 추적을 읽지 못했습니다", "تعذّرت قراءة تتبّع تغطية الفوترة"),
  failedText: (l: Locale) =>
    t(
      l,
      "Nothing is shown, because a partial trace could hide coverage that is already applied. Try again.",
      "일부만 보여 주면 이미 반영된 범위를 놓칠 수 있어 아무것도 표시하지 않았습니다. 다시 시도하세요.",
      "لم يُعرض شيء، لأن التتبّع الجزئي قد يُخفي تغطية مطبّقة بالفعل. حاول مرة أخرى.",
    ),
  retry: (l: Locale) => t(l, "Try again", "다시 시도", "حاول مرة أخرى"),
  refresh: (l: Locale) => t(l, "Refresh", "새로 고침", "تحديث"),
  asOf: (l: Locale) => t(l, "Contracts as of", "계약 기준일", "العقود بتاريخ"),
  noContractsTitle: (l: Locale) => t(l, "No contracts yet", "아직 계약이 없습니다", "لا توجد عقود بعد"),
  noContractsText: (l: Locale) =>
    t(
      l,
      "Billing coverage belongs to a contract. Once a customer contract exists, its components and their coverage appear here.",
      "청구 반영 범위는 계약에 속합니다. 고객 계약이 생기면 구성 요소와 반영 범위가 여기에 표시됩니다.",
      "تنتمي تغطية الفوترة إلى عقد. عند وجود عقد عميل، تظهر هنا مكوّناته وتغطيتها.",
    ),
  openContracts: (l: Locale) => t(l, "Open Contracts", "계약 열기", "فتح العقود"),
  scopeTitle: (l: Locale) => t(l, "Billing scope", "청구 범위", "نطاق الفوترة"),
  scopeLead: (l: Locale) =>
    t(
      l,
      "Each row is one component of a contract's approved billing scope. Applied coverage counts the charges that already used it.",
      "각 행은 계약의 승인된 청구 범위에 속한 구성 요소 하나입니다. 반영 범위는 이미 그 요소를 사용한 청구를 셉니다.",
      "كل صف مكوّن واحد من نطاق الفوترة المعتمد للعقد. تَعُدّ التغطية المطبّقة الرسوم التي استخدمته بالفعل.",
    ),
  contract: (l: Locale) => t(l, "Contract", "계약", "العقد"),
  component: (l: Locale) => t(l, "Component", "구성 요소", "المكوّن"),
  billing: (l: Locale) => t(l, "Billing", "청구", "الفوترة"),
  scopePeriod: (l: Locale) => t(l, "Scope in effect", "적용 기간", "النطاق الساري"),
  applied: (l: Locale) => t(l, "Applied coverage", "반영 범위", "التغطية المطبّقة"),
  appliedAmount: (l: Locale) => t(l, "Applied amount", "반영 금액", "المبلغ المطبّق"),
  noScope: (l: Locale) => t(l, "No billing scope recorded", "청구 범위 미기록", "لم يُسجَّل نطاق فوترة"),
  noScopeWhy: (l: Locale) =>
    t(
      l,
      "Charges for this contract cannot apply coverage until its billing scope is recorded and approved.",
      "청구 범위가 기록·승인되기 전에는 이 계약의 청구가 반영 범위를 사용할 수 없습니다.",
      "لا يمكن لرسوم هذا العقد تطبيق التغطية حتى يُسجَّل نطاق فوترته ويُعتمد.",
    ),
  scopeFailed: (l: Locale) => t(l, "Billing scope could not be read", "청구 범위를 읽지 못함", "تعذّرت قراءة نطاق الفوترة"),
  noneApplied: (l: Locale) => t(l, "None applied yet", "아직 반영 없음", "لم تُطبَّق تغطية بعد"),
  notApplicable: (l: Locale) => t(l, "Not applicable", "해당 없음", "لا ينطبق"),
  notRecorded: (l: Locale) => t(l, "Not recorded", "미기록", "غير مسجّل"),
  notRead: (l: Locale) => t(l, "Not read", "읽지 못함", "لم تُقرأ"),
  appliedCount: (l: Locale, n: number) => t(l, n === 1 ? "1 charge" : `${n} charges`, `청구 ${n}건`, n === 1 ? "رسم واحد" : `${n} رسوم`),
  moreExist: (l: Locale) => t(l, "more may exist", "더 있을 수 있음", "قد يوجد المزيد"),
  until: (l: Locale) => t(l, "to", "~", "إلى"),
  openEnded: (l: Locale) => t(l, "open-ended", "종료일 없음", "دون تاريخ انتهاء"),
  instance: (l: Locale) => t(l, "Instance", "인스턴스", "المثيل"),
  revision: (l: Locale, n: number) => t(l, `Revision ${n}`, `개정 ${n}`, `المراجعة ${n}`),
  scopeShown: (l: Locale, contracts: number, rows: number, more: boolean) =>
    more
      ? t(l, `${contracts} contracts, ${rows} components shown; more may exist`, `계약 ${contracts}개, 구성 요소 ${rows}개 표시, 더 있을 수 있음`, `عُرض ${contracts} عقود و${rows} مكوّنات؛ قد يوجد المزيد`)
      : t(l, `${contracts} contracts, ${rows} components shown; end of list`, `계약 ${contracts}개, 구성 요소 ${rows}개 표시, 목록 끝`, `عُرض ${contracts} عقود و${rows} مكوّنات؛ نهاية القائمة`),
  shown: (l: Locale, n: number, more: boolean) =>
    more
      ? t(l, `${n} shown; more may exist`, `${n}건 표시, 더 있을 수 있음`, `عُرض ${n}؛ قد يوجد المزيد`)
      : t(l, `${n} shown; end of list`, `${n}건 표시, 목록 끝`, `عُرض ${n}؛ نهاية القائمة`),
  appliedTitle: (l: Locale) => t(l, "Charges that applied coverage", "반영 범위를 사용한 청구", "الرسوم التي طبّقت التغطية"),
  emptyApplied: (l: Locale) => t(l, "No charge has applied coverage yet", "아직 반영 범위를 사용한 청구가 없습니다", "لم يطبّق أي رسم التغطية بعد"),
  emptyAppliedText: (l: Locale) =>
    t(
      l,
      "When an approved charge bills a component above, the period and amount it covered appear here, so a later charge for the same period is caught as a duplicate.",
      "승인된 청구가 위 구성 요소를 청구하면 그 청구가 사용한 기간과 금액이 여기에 표시되어, 같은 기간을 다시 청구하면 중복으로 잡힙니다.",
      "عندما يُفوتِر رسمٌ معتمد مكوّنًا أعلاه، تظهر هنا الفترة والمبلغ اللذان غطّاهما، فيُكتشف أي رسم لاحق للفترة نفسها كتكرار.",
    ),
  emptyAppliedWhy: (l: Locale) =>
    t(
      l,
      "This data has billing scopes but no applied coverage: charges in the bill runs have not applied any yet.",
      "현재 데이터에는 청구 범위만 있고 반영된 범위는 없습니다. 청구 실행의 청구가 아직 반영 범위를 사용하지 않았습니다.",
      "تحتوي هذه البيانات على نطاقات فوترة دون تغطية مطبّقة: لم تطبّق رسوم تشغيلات الفوترة أي تغطية بعد.",
    ),
  openBillRuns: (l: Locale) => t(l, "Open Bill runs", "청구 실행 열기", "فتح تشغيلات الفوترة"),
  period: (l: Locale) => t(l, "Period covered", "반영 기간", "الفترة المغطّاة"),
  state: (l: Locale) => t(l, "State", "상태", "الحالة"),
  quantity: (l: Locale) => t(l, "Quantity", "수량", "الكمية"),
  amount: (l: Locale) => t(l, "Amount", "금액", "المبلغ"),
  calculation: (l: Locale) => t(l, "Charge calculation", "청구 계산", "حساب الرسم"),
  how: (l: Locale) => t(l, "How", "방식", "الطريقة"),
  reversedPart: (l: Locale) => t(l, "reversed", "취소", "معكوس"),
  sourcesTitle: (l: Locale) => t(l, "Prepaid and committed balances", "선불·약정 잔액", "الأرصدة المدفوعة مسبقًا والملتزم بها"),
  sourcesLead: (l: Locale) =>
    t(
      l,
      "A prepaid or committed balance is an amount that charges draw down in parts. Each row shows its limit, what was used and what each charge still holds.",
      "선불·약정 잔액은 청구가 나누어 차감하는 금액입니다. 각 행은 한도, 사용한 금액, 각 청구가 아직 잡고 있는 금액을 보여 줍니다.",
      "الرصيد المدفوع مسبقًا أو الملتزم به مبلغ تسحب منه الرسوم على أجزاء. يعرض كل صف حدّه وما استُخدم منه وما يحجزه كل رسم.",
    ),
  source: (l: Locale) => t(l, "Balance", "잔액", "الرصيد"),
  capacity: (l: Locale) => t(l, "Limit", "한도", "الحد"),
  used: (l: Locale) => t(l, "Used", "사용", "المستخدَم"),
  held: (l: Locale) => t(l, "Held by charges", "청구별 잔여", "المحجوز للرسوم"),
  notStated: (l: Locale) => t(l, "Not stated", "미기재", "غير مذكور"),
  emptySources: (l: Locale) => t(l, "No charge draws on a prepaid or committed balance yet", "아직 선불·약정 잔액을 차감한 청구가 없습니다", "لا يسحب أي رسم من رصيد مدفوع مسبقًا أو ملتزم به بعد"),
  emptySourcesText: (l: Locale) =>
    t(
      l,
      "When a charge applies coverage from a prepayment or commitment, the balance's limit, the amount used and what remains appear here.",
      "청구가 선불금이나 약정에서 반영 범위를 사용하면 잔액의 한도, 사용 금액, 남은 금액이 여기에 표시됩니다.",
      "عندما يطبّق رسمٌ تغطية من دفعة مقدّمة أو التزام، يظهر هنا حدّ الرصيد والمبلغ المستخدَم والمتبقّي.",
    ),
  reversalsTitle: (l: Locale) => t(l, "Reversed coverage", "취소된 반영 범위", "التغطية المعكوسة"),
  reversalsLead: (l: Locale) =>
    t(
      l,
      "A reversal gives back part or all of a charge's applied coverage, for example after a correction. It takes effect only after approval.",
      "반영 취소는 정정 등으로 청구가 사용한 반영 범위의 일부나 전부를 되돌립니다. 승인 후에만 적용됩니다.",
      "يعيد العكس جزءًا من التغطية المطبّقة لرسم أو كلها، مثلًا بعد تصحيح. ولا يسري إلا بعد الموافقة.",
    ),
  reversal: (l: Locale) => t(l, "Reversal", "반영 취소", "العكس"),
  ofCharge: (l: Locale) => t(l, "Of charge coverage", "대상 반영", "من تغطية الرسم"),
  approvedBy: (l: Locale) => t(l, "Approved by", "승인자", "اعتمده"),
  emptyReversals: (l: Locale) => t(l, "Nothing has been reversed", "취소된 반영 범위가 없습니다", "لم يُعكس شيء"),
  emptyReversalsText: (l: Locale) =>
    t(
      l,
      "Reversals can only follow applied coverage. When a correction gives coverage back, the reversal, its amount and its approval appear here.",
      "반영 취소는 반영된 범위가 있어야 생깁니다. 정정으로 반영 범위를 되돌리면 취소 내역, 금액, 승인이 여기에 표시됩니다.",
      "لا يأتي العكس إلا بعد تغطية مطبّقة. عندما يعيد تصحيحٌ التغطية، يظهر هنا العكس ومبلغه وموافقته.",
    ),
  detailsFailed: (l: Locale, n: number) => t(l, `${n} charges could not be read for reversals.`, `청구 ${n}건의 취소 내역을 읽지 못했습니다.`, `تعذّرت قراءة عمليات العكس لـ ${n} من الرسوم.`),
  detailsCapped: (l: Locale) =>
    t(l, "Reversals are read for the first 100 charges only.", "반영 취소는 처음 100건의 청구만 읽었습니다.", "قُرئت عمليات العكس لأول 100 رسم فقط."),
  externalsTitle: (l: Locale) => t(l, "Coverage billed by external order", "외부 주문으로 청구된 반영 범위", "التغطية المفوترة بطلب خارجي"),
  externalsLead: (l: Locale) =>
    t(
      l,
      "Components routed to an external order, such as an ERP order or prepayment, are billed outside Hybrid Billing. Their recorded coverage keeps them from being billed here as well.",
      "ERP 주문이나 선불금처럼 외부 주문으로 지정된 구성 요소는 이 서비스 밖에서 청구됩니다. 기록된 반영 범위가 여기서 다시 청구되는 것을 막습니다.",
      "المكوّنات الموجَّهة إلى طلب خارجي، مثل طلب ERP أو دفعة مقدّمة، تُفوتَر خارج هذه الخدمة. وتمنع تغطيتها المسجّلة فوترتها هنا أيضًا.",
    ),
  reference: (l: Locale) => t(l, "External reference", "외부 참조", "المرجع الخارجي"),
  emptyExternals: (l: Locale) => t(l, "No coverage is billed by external order", "외부 주문으로 청구된 반영 범위가 없습니다", "لا توجد تغطية مفوترة بطلب خارجي"),
  emptyExternalsText: (l: Locale) =>
    t(
      l,
      "None of the shown contracts routes a component to an external order. If one does, the order's coverage appears here.",
      "표시된 계약 중 외부 주문으로 지정된 구성 요소가 없습니다. 지정되면 그 주문의 반영 범위가 여기에 표시됩니다.",
      "لا يوجّه أيٌّ من العقود المعروضة مكوّنًا إلى طلب خارجي. إن حدث ذلك، تظهر هنا تغطية الطلب.",
    ),
  holdsTitle: (l: Locale) => t(l, "Holds", "보류", "الإيقافات"),
  holdsLead: (l: Locale) =>
    t(
      l,
      "A hold stops a charge when its billing route is unknown or its coverage overlaps coverage already applied. It stays until resolved.",
      "보류는 청구 경로가 미확인이거나 반영 범위가 이미 반영된 범위와 겹칠 때 청구를 멈춥니다. 해소될 때까지 유지됩니다.",
      "يوقف الإيقافُ الرسمَ عندما يكون مسار فوترته غير معروف أو تتداخل تغطيته مع تغطية مطبّقة بالفعل. ويبقى حتى تتم معالجته.",
    ),
  hold: (l: Locale) => t(l, "Hold", "보류", "الإيقاف"),
  reason: (l: Locale) => t(l, "Reason", "사유", "السبب"),
  seen: (l: Locale) => t(l, "Times seen", "발생 횟수", "مرات الرصد"),
  emptyHolds: (l: Locale) => t(l, "No charge is on hold", "보류된 청구가 없습니다", "لا يوجد رسم موقوف"),
  emptyHoldsText: (l: Locale) =>
    t(
      l,
      "When a charge meets an unknown billing route or overlapping coverage, it is held and listed here with the reason.",
      "청구가 미확인 청구 경로나 겹치는 반영 범위를 만나면 보류되어 사유와 함께 여기에 표시됩니다.",
      "عندما يصادف رسمٌ مسار فوترة غير معروف أو تغطية متداخلة، يُوقَف ويُدرَج هنا مع السبب.",
    ),
  readFailed: (l: Locale, what: string, name: string) => t(l, `${what} for ${name} could not be read.`, `${name}의 ${what}을(를) 읽지 못했습니다.`, `تعذّرت قراءة ${what} لـ ${name}.`),
  notApplicableWhy: (l: Locale) => t(l, "This component is not billed in Hybrid Billing.", "이 구성 요소는 이 서비스에서 청구하지 않습니다.", "لا يُفوتَر هذا المكوّن في هذه الخدمة."),
  showExact: (l: Locale) => t(l, "Exact", "정확한 값", "القيمة الدقيقة"),
  contractsCapped: (l: Locale) => t(l, "Only the first 500 contracts are shown.", "처음 500개 계약만 표시합니다.", "تُعرض أول 500 عقد فقط."),
};

export const environment = (l: Locale) =>
  t(l, "Billing coverage records from the claims service", "청구 반영 서비스의 반영 범위 기록", "سجلات تغطية الفوترة من خدمة التطبيقات");

export const reviewContext = {
  profile: "claims-reads-v1",
  mode: "service",
  scope: "session-workspace",
  period: "contracts-on-today",
  organization: "all-customers",
  currency: "per-application",
};
