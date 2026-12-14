import type { Locale } from "../../../../shared/types";
import type { OperatingProfile } from "../../../../service/api";
import { useOperatingMode } from "../../../../service/context";

type Tr = [string, string, string];
export const pick = (l: Locale, v: Tr) => (l === "ko" ? v[1] : l === "ar" ? v[2] : v[0]);
const isolated = (v: string) => (/\d[-:]\d/.test(v) && /^[0-9A-Za-z:.+ %–-]+$/.test(v) ? "⁦" + v.replace(/-/g, "‑") + "⁩" : v);
export const fill = (s: string, values: Record<string, string | number>) => s.replace(/\{(\w+)\}/g, (_, k: string) => isolated(String(values[k] ?? "")));

const text = {
  pageLabel: ["Reports", "리포트", "التقارير"],
  heading: ["Cost, charge and margin", "비용, 청구와 마진", "التكلفة والرسوم والهامش"],
  scopeLabel: ["Report scope", "리포트 범위", "نطاق التقرير"],
  from: ["From", "시작 월", "من"],
  to: ["To", "종료 월", "إلى"],
  customer: ["Customer", "고객", "العميل"],
  allCustomers: ["All customers", "모든 고객", "كل العملاء"],
  customerId: ["Customer ID", "고객 ID", "معرّف العميل"],
  customersMore: ["{n} shown; more may exist. You can type a customer ID.", "{n}개 표시, 더 있을 수 있습니다. 고객 ID를 입력할 수 있습니다.", "عُرض {n}؛ قد يوجد المزيد. يمكنك كتابة معرّف العميل."],
  provider: ["Provider", "공급자", "المزوّد"],
  allProviders: ["All providers", "모든 공급자", "كل المزوّدين"],
  providerNone: ["Provider not recorded", "공급자 기록 없음", "المزوّد غير مسجّل"],
  rangeTooLong: ["A report covers at most 12 months. The range was shortened to end at {to}.", "리포트는 최대 12개월입니다. {to}에 끝나도록 범위를 줄였습니다.", "يغطي التقرير 12 شهرًا كحد أقصى. قُصّر النطاق لينتهي في {to}."],
  notice: [
    "Final months come from the close record. Open months are provisional and shown apart. Currencies are never added together.",
    "확정 월은 마감 기록에서 가져옵니다. 열린 월은 잠정이며 따로 표시합니다. 서로 다른 통화는 합산하지 않습니다.",
    "تأتي الأشهر النهائية من سجل الإقفال. الأشهر المفتوحة مؤقتة وتُعرض منفصلة. لا تُجمع العملات المختلفة معًا.",
  ],
  about: ["About this data", "이 데이터에 대해", "حول هذه البيانات"],
  aboutCost: [
    "Cost is the input cost recorded on each calculation, on its cost basis. Cost in another currency is never converted, so margin is not shown for it.",
    "비용은 각 계산에 기록된 입력 비용이며 비용 기준을 따릅니다. 다른 통화의 비용은 환산하지 않으므로 그 마진은 표시하지 않습니다.",
    "التكلفة هي تكلفة الإدخال المسجّلة في كل حساب وفق أساس التكلفة. لا تُحوَّل التكلفة بعملة أخرى، لذا لا يُعرض لها هامش.",
  ],
  aboutCharge: [
    "Charge is the rated total of each calculation. Billed totals come from the recorded conversion; no current exchange rate is read.",
    "청구는 각 계산의 요율 적용 합계입니다. 청구 합계는 기록된 환산에서 가져오며 현재 환율을 읽지 않습니다.",
    "الرسوم هي الإجمالي المسعّر لكل حساب. تأتي إجماليات الفوترة من التحويل المسجّل؛ ولا يُقرأ سعر صرف حالي.",
  ],
  asOf: ["Read at {time}", "{time}에 조회", "قُرئ في {time}"],
  totalsAsOf: ["Totals are as of {time}.", "합계는 {time} 기준입니다.", "الإجماليات حتى {time}."],
  partial: ["Only the first {n} rows were read. Narrow the filters to see the rest.", "처음 {n}개 행만 읽었습니다. 나머지를 보려면 필터를 좁히세요.", "قُرئت أول {n} صفًا فقط. ضيّق عوامل التصفية لرؤية الباقي."],
  tabsLabel: ["Report dimension", "리포트 기준", "بُعد التقرير"],
  tabMonth: ["By month", "월별", "حسب الشهر"],
  tabCustomer: ["By customer", "고객별", "حسب العميل"],
  tabProvider: ["By provider", "공급자별", "حسب المزوّد"],
  legacyLater: ["Not part of this report yet. Showing By month.", "아직 이 리포트에 포함되지 않습니다. 월별을 표시합니다.", "ليس جزءًا من هذا التقرير بعد. يُعرض حسب الشهر."],
  legacyTerms: ["Due dates and overdue amounts are on {link}.", "결제 기한과 연체 금액은 {link}에 있습니다.", "تواريخ الاستحقاق والمبالغ المتأخرة في {link}."],
  legacyTermsLink: ["Home, Due dates and overdue", "홈, 결제 기한·연체", "الرئيسية، مواعيد الاستحقاق والمتأخرات"],
  legacyRecognition: ["Recognition details are on the bill run month, in {link}.", "인식 상세는 청구 실행 월의 {link}에 있습니다.", "تفاصيل الإثبات في شهر تشغيل الفوترة، في {link}."],
  legacyRecognitionLink: ["Bill runs", "청구 실행", "تشغيلات الفوترة"],
  final: ["Final", "확정", "نهائي"],
  provisional: ["Provisional", "잠정", "مؤقت"],
  totalsFinal: ["Final totals", "확정 합계", "الإجماليات النهائية"],
  totalsProvisional: ["Provisional totals", "잠정 합계", "الإجماليات المؤقتة"],
  candidates: ["{n} calculations", "계산 {n}건", "{n} من الحسابات"],
  marginHead: ["Charge and margin", "청구와 마진", "الرسوم والهامش"],
  fxHead: ["Billed and FX", "청구 합계와 환산", "الفوترة والتحويل"],
  colMonth: ["Month", "월", "الشهر"],
  colCustomer: ["Customer", "고객", "العميل"],
  colProvider: ["Provider", "공급자", "المزوّد"],
  colBasis: ["Basis", "기준", "الأساس"],
  colCurrency: ["Currency", "통화", "العملة"],
  colCost: ["Cost ({basis})", "비용({basis})", "التكلفة ({basis})"],
  colCostShort: ["Cost", "비용", "التكلفة"],
  colChargeSale: ["Charge (rated)", "청구(요율 적용)", "الرسوم (مسعّرة)"],
  colChargeBack: ["Charged back (rated)", "내부 청구(요율 적용)", "المحمَّل داخليًا (مسعّر)"],
  colCharge: ["Charge (rated)", "청구(요율 적용)", "الرسوم (مسعّرة)"],
  colMargin: ["Margin", "마진", "الهامش"],
  colPercent: ["Margin %", "마진율", "نسبة الهامش"],
  colPair: ["Currencies", "통화", "العملات"],
  colBilled: ["Billed total", "청구 합계", "إجمالي الفوترة"],
  colQuoted: ["Converted at quoted rate", "고시 환율 환산액", "المحوَّل بالسعر المُعلن"],
  colSpread: ["Spread", "스프레드", "فارق سعر الصرف"],
  colFee: ["FX fee", "환산 수수료", "رسوم التحويل"],
  colRounding: ["Line rounding (included)", "행 반올림 차이(포함됨)", "فرق تقريب البنود (مشمول)"],
  pair: ["{from} to {to}", "{from} → {to}", "{from} إلى {to}"],
  notConverted: ["{currency}, not converted", "{currency}, 환산 없음", "{currency}، دون تحويل"],
  marginHidden: ["Margin applies only to resale sales, and none are in this scope.", "마진은 재판매 판매에만 적용되며 이 범위에는 없습니다.", "يُطبَّق الهامش على مبيعات إعادة البيع فقط، ولا يوجد منها في هذا النطاق."],
  noFx: ["No converted charges in this scope.", "이 범위에 환산된 청구가 없습니다.", "لا توجد رسوم محوَّلة في هذا النطاق."],
  noMatch: ["No calculated charges match these filters.", "이 필터에 맞는 계산된 청구가 없습니다.", "لا توجد رسوم محسوبة تطابق عوامل التصفية هذه."],
  noBillRun: ["No bill run for {month}. Not calculated; this is not a zero.", "{month} 청구 실행 없음. 계산되지 않았으며 0이 아닙니다.", "لا يوجد تشغيل فوترة لشهر {month}. لم يُحسب؛ هذا ليس صفرًا."],
  notRetained: [
    "Figures for {month} cannot be rebuilt: the calculations it closed with are no longer held. The close record is unchanged.",
    "{month} 수치를 다시 만들 수 없습니다. 마감에 쓰인 계산이 더 이상 보관되어 있지 않습니다. 마감 기록은 바뀌지 않았습니다.",
    "لا يمكن إعادة بناء أرقام {month}: لم تعد الحسابات التي أُقفل بها محفوظة. سجل الإقفال لم يتغيّر.",
  ],
  closeMismatch: ["Figures for {month} are not shown: the close record does not match its digest.", "{month} 수치를 표시하지 않습니다. 마감 기록이 다이제스트와 맞지 않습니다.", "لا تُعرض أرقام {month}: سجل الإقفال لا يطابق بصمته."],
  waivedCount: ["{n} waived", "면제 {n}건", "{n} معفى"],
  waivedLive: ["Waived (live)", "면제(실시간)", "معفى (مباشر)"],
  customersCount: ["{n} customers", "고객 {n}곳", "{n} من العملاء"],
  dash: ["—", "—", "—"],
  notApplicable: ["Not applicable", "해당 없음", "لا ينطبق"],
  reasonPath: ["No billing profile path was recorded for this charge.", "이 청구에 청구 프로필 경로가 기록되지 않았습니다.", "لم يُسجَّل مسار ملف الفوترة لهذه الرسوم."],
  reasonNotSale: ["Internal chargeback is not a sale.", "내부 비용 청구는 판매가 아닙니다.", "التحميل الداخلي للتكاليف ليس بيعًا."],
  reasonNotResale: ["Margin applies to resale only.", "마진은 재판매에만 적용됩니다.", "يُطبَّق الهامش على إعادة البيع فقط."],
  reasonCurrencies: ["Some cost is in another currency and no conversion was recorded.", "일부 비용이 다른 통화이고 기록된 환산이 없습니다.", "بعض التكلفة بعملة أخرى ولم يُسجَّل تحويل."],
  reasonPercent: ["No percentage: the charge is zero or negative.", "비율 없음: 청구가 0이거나 음수입니다.", "لا نسبة: الرسوم صفر أو سالبة."],
  reasonSpread: ["This conversion did not record the quoted-rate amount.", "이 환산은 고시 환율 환산액을 기록하지 않았습니다.", "لم يسجّل هذا التحويل المبلغ بالسعر المُعلن."],
  reasonFx: ["The recorded conversion does not add up. Check the bill run for this month.", "기록된 환산이 맞지 않습니다. 이 달의 청구 실행을 확인하세요.", "التحويل المسجّل لا يتطابق. تحقّق من تشغيل الفوترة لهذا الشهر."],
  reasonBilled: ["The billing currency recorded for this charge does not match.", "이 청구에 기록된 청구 통화가 맞지 않습니다.", "عملة الفوترة المسجّلة لهذه الرسوم غير مطابقة."],
  reasonNoCurrency: ["No billing currency was recorded.", "청구 통화가 기록되지 않았습니다.", "لم تُسجَّل عملة الفوترة."],
  reasonUnknown: ["Not shown: {reason}.", "표시하지 않음: {reason}.", "غير معروض: {reason}."],
  roundingNote: ["Already inside the billed total; never added again.", "이미 청구 합계에 포함되어 있으며 다시 더하지 않습니다.", "مشمول في إجمالي الفوترة؛ ولا يُضاف مجددًا."],
  equation: ["Converted at quoted rate + Spread + FX fee = Billed total", "고시 환율 환산액 + 스프레드 + 환산 수수료 = 청구 합계", "المحوَّل بالسعر المُعلن + فارق سعر الصرف + رسوم التحويل = إجمالي الفوترة"],
  evidence: ["Evidence", "근거", "الأدلة"],
  snapshots: ["Rate snapshots", "환율 스냅숏", "لقطات الأسعار"],
  snapshotsMore: ["Only the first {n} snapshots are listed.", "처음 {n}개 스냅숏만 표시합니다.", "تُدرج أول {n} لقطة فقط."],
  sourceTotal: ["Rated total {amount}", "요율 적용 합계 {amount}", "الإجمالي المسعّر {amount}"],
  detailLabel: ["Details for {name}", "{name} 상세", "تفاصيل {name}"],
  open: ["Details", "상세", "التفاصيل"],
  back: ["Back to the report", "리포트로 돌아가기", "العودة إلى التقرير"],
  close: ["Close details", "상세 닫기", "إغلاق التفاصيل"],
  drill: ["{name} {dimension}", "{name} {dimension}", "{name} {dimension}"],
  runLink: ["Open the {month} bill run", "{month} 청구 실행 열기", "فتح تشغيل الفوترة لشهر {month}"],
  runNote: ["Contract-level detail is on the bill run for that month.", "계약 단위 상세는 해당 월의 청구 실행에 있습니다.", "تفاصيل مستوى العقد في تشغيل الفوترة لذلك الشهر."],
  fxLink: ["Converted charges in FX records", "환산 기록의 환산된 청구", "الرسوم المحوَّلة في سجلات التحويل"],
  loading: ["Loading the report…", "리포트를 불러오는 중…", "جارٍ تحميل التقرير…"],
  failedTitle: ["The report could not be loaded", "리포트를 불러오지 못했습니다", "تعذّر تحميل التقرير"],
  failedText: ["Amounts are unknown, not zero. Try again.", "금액은 0이 아니라 알 수 없는 상태입니다. 다시 시도하세요.", "المبالغ غير معروفة وليست صفرًا. حاول مجددًا."],
  retry: ["Try again", "다시 시도", "إعادة المحاولة"],
  deniedTitle: ["You cannot read this report", "이 리포트를 볼 수 없습니다", "لا يمكنك قراءة هذا التقرير"],
  deniedText: ["Reading it needs a closing right: operate closing, approve closing or administer the installation.", "조회하려면 마감 운영, 마감 승인 또는 설치 관리 권한이 필요합니다.", "تتطلب قراءته صلاحية إقفال: تشغيل الإقفال أو اعتماده أو إدارة التثبيت."],
} satisfies Record<string, Tr>;

export type Key = keyof typeof text;

const modeText: Record<Exclude<OperatingProfile, "msp">, Partial<Record<Key, Tr>>> = {
  single_enterprise: {
    customer: ["Department", "부서", "القسم"],
    allCustomers: ["All departments", "모든 부서", "كل الأقسام"],
    customerId: ["Department ID", "부서 ID", "معرّف القسم"],
    customersMore: ["{n} shown; more may exist. You can type a department ID.", "{n}개 표시, 더 있을 수 있습니다. 부서 ID를 입력할 수 있습니다.", "عُرض {n}؛ قد يوجد المزيد. يمكنك كتابة معرّف القسم."],
    tabCustomer: ["By department", "부서별", "حسب القسم"],
    colCustomer: ["Department", "부서", "القسم"],
    customersCount: ["{n} departments", "부서 {n}곳", "{n} من الأقسام"],
    runLink: ["Open the {month} chargeback run", "{month} 내부 비용 청구 실행 열기", "فتح تشغيل التحميل الداخلي لشهر {month}"],
    runNote: ["Contract-level detail is on the chargeback run for that month.", "계약 단위 상세는 해당 월의 내부 비용 청구 실행에 있습니다.", "تفاصيل مستوى العقد في تشغيل التحميل الداخلي لذلك الشهر."],
    noBillRun: ["No chargeback run for {month}. Not calculated; this is not a zero.", "{month} 내부 비용 청구 실행 없음. 계산되지 않았으며 0이 아닙니다.", "لا يوجد تشغيل تحميل داخلي لشهر {month}. لم يُحسب؛ هذا ليس صفرًا."],
    reasonFx: ["The recorded conversion does not add up. Check the chargeback run for this month.", "기록된 환산이 맞지 않습니다. 이 달의 내부 비용 청구 실행을 확인하세요.", "التحويل المسجّل لا يتطابق. تحقّق من تشغيل التحميل الداخلي لهذا الشهر."],
    legacyRecognitionLink: ["Chargeback runs", "내부 비용 청구 실행", "تشغيلات التحميل الداخلي"],
    legacyRecognition: ["Recognition details are on the chargeback run month, in {link}.", "인식 상세는 내부 비용 청구 실행 월의 {link}에 있습니다.", "تفاصيل الإثبات في شهر تشغيل التحميل الداخلي، في {link}."],
  },
  group: {
    customer: ["Group company", "계열사", "الشركة"],
    allCustomers: ["All group companies", "모든 계열사", "كل شركات المجموعة"],
    customerId: ["Group company ID", "계열사 ID", "معرّف الشركة"],
    customersMore: ["{n} shown; more may exist. You can type a group company ID.", "{n}개 표시, 더 있을 수 있습니다. 계열사 ID를 입력할 수 있습니다.", "عُرض {n}؛ قد يوجد المزيد. يمكنك كتابة معرّف الشركة."],
    tabCustomer: ["By group company", "계열사별", "حسب الشركة"],
    colCustomer: ["Group company", "계열사", "الشركة"],
    customersCount: ["{n} group companies", "계열사 {n}곳", "{n} من شركات المجموعة"],
  },
};

export function reportCopy(mode: OperatingProfile) {
  const word = (l: Locale, key: Key) => pick(l, (mode === "msp" ? undefined : modeText[mode][key]) ?? text[key]);
  return { t: (l: Locale, key: Key, values?: Record<string, string | number>) => (values ? fill(word(l, key), values) : word(l, key)), raw: word };
}

export const copyKeys = Object.keys(text) as Key[];
export const modeKeys = (mode: Exclude<OperatingProfile, "msp">) => Object.keys(modeText[mode]) as Key[];
export type ReportCopy = ReturnType<typeof reportCopy>;
export const useReportCopy = () => reportCopy(useOperatingMode().profile);
