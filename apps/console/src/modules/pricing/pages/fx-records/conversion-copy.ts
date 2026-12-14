import type { Locale } from "../../../../shared/types";
import type { OperatingProfile } from "../../../../service/api";
import { text as t } from "../../../../shared/copy";
import type { FxReason } from "./conversion-model";

type W = [string, string, string];
const say = (l: Locale, w: W) => t(l, w[0], w[1], w[2]);

const customerWords: Record<OperatingProfile, W> = {
  msp: ["Customer", "고객", "العميل"],
  single_enterprise: ["Department", "부서", "القسم"],
  group: ["Group company", "계열사", "شركة المجموعة"],
};

const billedWords: Record<OperatingProfile, W> = {
  msp: ["Billed", "청구 합계", "الإجمالي المفوتر"],
  single_enterprise: ["Charged back", "내부 비용 청구 합계", "إجمالي التحميل الداخلي للتكاليف"],
  group: ["Billed", "청구 합계", "الإجمالي المفوتر"],
};

const billedNoteWords: Record<OperatingProfile, W> = {
  msp: ["In the billing currency, after conversion. Approval and the invoice use this total.", "환산 후 청구 통화 금액입니다. 승인과 청구서는 이 합계를 씁니다.", "بعملة الفوترة بعد التحويل. يستخدم الاعتماد والفاتورة هذا الإجمالي."],
  single_enterprise: ["In the billing currency, after conversion. Approval and the chargeback statement use this total.", "환산 후 청구 통화 금액입니다. 승인과 내부 비용 청구 명세서는 이 합계를 씁니다.", "بعملة الفوترة بعد التحويل. يستخدم الاعتماد وكشف التحميل الداخلي للتكاليف هذا الإجمالي."],
  group: ["In the billing currency, after conversion. Approval and the invoice or internal statement use this total.", "환산 후 청구 통화 금액입니다. 승인과 청구서·내부 명세서는 이 합계를 씁니다.", "بعملة الفوترة بعد التحويل. يستخدم الاعتماد والفاتورة أو الكشف الداخلي هذا الإجمالي."],
};

const runWords: Record<OperatingProfile, W> = {
  msp: ["Bill runs, Charges", "청구 실행 › 청구 후보", "تشغيلات الفوترة › الرسوم"],
  single_enterprise: ["Chargeback runs, Charges", "내부 비용 청구 실행 › 청구 후보", "تشغيلات التحميل الداخلي للتكاليف › الرسوم"],
  group: ["Bill runs, Charges", "청구 실행 › 청구 후보", "تشغيلات الفوترة › الرسوم"],
};

const reasonWords: Record<FxReason, { title: W; next: W }> = {
  source_currency_mixed: {
    title: ["Several source currencies in one pricing scope", "한 요금 범위에 원천 통화가 여러 개", "عدة عملات مصدر في نطاق تسعير واحد"],
    next: [
      "The cost data linked to this pricing scope for the period is in more than one currency, so prices cannot be set in one source currency. Proposing, approving and calculating are refused. Next: give each source currency its own pricing scope in Pricing rules, Billing setup, link that currency's cost data to it, then propose a pricing policy for that scope.",
      "이 기간에 요금 범위에 연결된 비용 데이터의 통화가 둘 이상이라 하나의 원천 통화로 가격을 정할 수 없습니다. 제안·승인·계산이 모두 거절됩니다. 다음 작업: 요금 규칙 › 청구 설정에서 원천 통화마다 별도의 요금 범위를 만들고 그 통화의 비용 데이터를 연결한 뒤, 그 범위에 요금 정책을 제안하세요.",
      "بيانات التكلفة المرتبطة بنطاق التسعير هذا للفترة بأكثر من عملة، فلا يمكن تحديد الأسعار بعملة مصدر واحدة. يُرفض الاقتراح والاعتماد والاحتساب. الخطوة التالية: خصّص لكل عملة مصدر نطاق تسعير خاصًا بها في قواعد التسعير › إعداد الفوترة، واربط بيانات تكلفة تلك العملة به، ثم اقترح سياسة تسعير لذلك النطاق.",
    ],
  },
  fx_snapshot_not_released: {
    title: ["No released rate snapshot holds this conversion", "이 환산을 담은 배포된 환율 스냅샷 없음", "لا توجد لقطة أسعار مُصدرة تتضمن هذا التحويل"],
    next: [
      "Next: prepare a snapshot in Rate snapshots and have a second person release it, then calculate the charge again.",
      "다음 작업: 환율 스냅샷에서 스냅샷을 준비하고 다른 한 사람이 배포하게 한 뒤 청구 금액을 다시 계산하세요.",
      "الخطوة التالية: أعدّ لقطة في لقطات الأسعار واطلب من شخص ثانٍ إصدارها، ثم احتسب الرسوم مجددًا.",
    ],
  },
  fx_snapshot_ambiguous: {
    title: ["Two released snapshots hold the same conversion", "같은 환산을 담은 배포된 스냅샷이 두 개", "لقطتان مُصدرتان تتضمنان التحويل نفسه"],
    next: [
      "Next: in Rate snapshots, withdraw the snapshot that should not apply, then calculate the charge again.",
      "다음 작업: 환율 스냅샷에서 적용하지 않을 스냅샷을 철회한 뒤 청구 금액을 다시 계산하세요.",
      "الخطوة التالية: في لقطات الأسعار، اسحب اللقطة التي لا ينبغي تطبيقها، ثم احتسب الرسوم مجددًا.",
    ],
  },
  fx_line_held: {
    title: ["The snapshot holds this conversion without a usable rate", "스냅샷에 이 환산의 사용할 수 있는 환율이 없음", "تتضمن اللقطة هذا التحويل دون سعر صالح"],
    next: [
      "For example, the policy's amount rounding increment differs from the installation's increment for that currency. Next: correct the rate policy, prepare a new snapshot and have it released.",
      "예를 들어 정책의 금액 처리 단위가 설치의 해당 통화 단위와 다릅니다. 다음 작업: 환율 정책을 고치고 새 스냅샷을 준비해 배포받으세요.",
      "مثلًا، تختلف وحدة تقريب المبلغ في السياسة عن وحدة التثبيت لتلك العملة. الخطوة التالية: صحّح سياسة السعر وأعدّ لقطة جديدة واطلب إصدارها.",
    ],
  },
  unapproved_feed_rate: {
    title: ["A fetched rate is not approved yet", "수집한 환율이 아직 승인되지 않음", "سعر مجلوب لم يُعتمد بعد"],
    next: [
      "Next: have a second person approve the rate in Exchange rates, then prepare and release a snapshot.",
      "다음 작업: 환율에서 다른 한 사람이 그 환율을 승인하게 한 뒤 스냅샷을 준비하고 배포하세요.",
      "الخطوة التالية: اطلب من شخص ثانٍ اعتماد السعر في أسعار الصرف، ثم أعدّ لقطة وأصدرها.",
    ],
  },
};

export const cv = {
  customer: (l: Locale, m: OperatingProfile) => say(l, customerWords[m]),
  billed: (l: Locale, m: OperatingProfile) => say(l, billedWords[m]),
  billedNote: (l: Locale, m: OperatingProfile) => say(l, billedNoteWords[m]),
  run: (l: Locale, m: OperatingProfile) => say(l, runWords[m]),
  reasonTitle: (l: Locale, r: FxReason) => say(l, reasonWords[r].title),
  reasonNext: (l: Locale, r: FxReason) => say(l, reasonWords[r].next),
  rated: (l: Locale) => t(l, "Rated", "계산 합계", "الإجمالي المحتسب"),
  ratedNote: (l: Locale) => t(l, "In the source currency, before conversion. The bill run shows this as the charge.", "환산 전 원천 통화 금액입니다. 청구 실행은 이 금액을 청구 금액으로 표시합니다.", "بعملة المصدر قبل التحويل. يعرضه تشغيل الفوترة على أنه الرسوم."),
  colRated: (l: Locale) => t(l, "Rated (source currency)", "계산 합계(원천 통화)", "الإجمالي المحتسب (عملة المصدر)"),
  colBilled: (l: Locale, m: OperatingProfile) => t(l, `${say("en", billedWords[m])} (billing currency)`, `${say("ko", billedWords[m])}(청구 통화)`, `${say("ar", billedWords[m])} (عملة الفوترة)`),
  colCharge: (l: Locale) => t(l, "Charge candidate", "청구 후보", "مرشّح الرسوم"),
  colPeriod: (l: Locale) => t(l, "Charge period", "청구 기간", "فترة الرسوم"),
  lead: (l: Locale) => t(l, "Prices stay in the source currency. A charge is rated in its source currency and converted to the billing currency when it is calculated for billing, with a released rate snapshot. The rated and billed totals are two separate figures; they are never added together.", "가격은 원천 통화로 유지됩니다. 청구 금액은 원천 통화로 계산된 뒤, 청구용으로 계산할 때 배포된 환율 스냅샷으로 청구 통화로 환산됩니다. 계산 합계와 청구 합계는 서로 다른 두 금액이며 합산하지 않습니다.", "تبقى الأسعار بعملة المصدر. تُحتسب الرسوم بعملة مصدرها ثم تُحوَّل إلى عملة الفوترة عند احتسابها للفوترة، بلقطة أسعار مُصدرة. الإجمالي المحتسب والإجمالي المفوتر رقمان منفصلان ولا يُجمعان أبدًا."),
  stepsTitle: (l: Locale) => t(l, "How a charge is converted", "청구 금액이 환산되는 순서", "كيف تُحوَّل الرسوم"),
  step1: (l: Locale) => t(l, "Link the cost data to the pricing scope before you propose the pricing policy. The policy is then in the source currency.", "요금 정책을 제안하기 전에 비용 데이터를 요금 범위에 연결하세요. 그러면 정책이 원천 통화로 정해집니다.", "اربط بيانات التكلفة بنطاق التسعير قبل اقتراح سياسة التسعير. تكون السياسة عندئذ بعملة المصدر."),
  step1Link: (l: Locale) => t(l, "Pricing rules, Billing setup", "요금 규칙 › 청구 설정", "قواعد التسعير › إعداد الفوترة"),
  step2: (l: Locale) => t(l, "Record a rate policy for billing; a second person approves it.", "청구용 환율 정책을 기록하고 다른 한 사람이 승인합니다.", "سجّل سياسة سعر للفوترة؛ ويعتمدها شخص ثانٍ."),
  step3: (l: Locale) => t(l, "Prepare a rate snapshot; a second person releases it.", "환율 스냅샷을 준비하고 다른 한 사람이 배포합니다.", "أعدّ لقطة أسعار؛ ويصدرها شخص ثانٍ."),
  step4: (l: Locale) => t(l, "Calculate the charge. It is rated in the source currency and converted with the released snapshot.", "청구 금액을 계산합니다. 원천 통화로 계산된 뒤 배포된 스냅샷으로 환산됩니다.", "احتسب الرسوم. تُحتسب بعملة المصدر ثم تُحوَّل باللقطة المُصدرة."),
  refusalsTitle: (l: Locale) => t(l, "When a charge is not converted", "청구 금액이 환산되지 않을 때", "عندما لا تُحوَّل الرسوم"),
  refusalsLead: (l: Locale) => t(l, "Calculating the charge is refused with one of these reasons. The code beside each reason is the one shown with the refusal.", "청구 금액 계산이 아래 사유 중 하나로 거절됩니다. 각 사유 옆의 코드가 거절 화면에 함께 표시되는 코드입니다.", "يُرفض احتساب الرسوم لأحد هذه الأسباب. الرمز بجانب كل سبب هو الرمز الذي يظهر مع الرفض."),
  listTitle: (l: Locale) => t(l, "Charges converted with a released snapshot", "배포된 스냅샷으로 환산된 청구", "الرسوم المحوّلة بلقطة مُصدرة"),
  unconverted: (l: Locale, n: number) => t(l, `${n} other charge candidates have no conversion: they are billed in the currency they were rated in.`, `환산이 없는 다른 청구 후보 ${n}건은 계산한 통화 그대로 청구됩니다.`, `${n} من مرشّحي الرسوم الآخرين بلا تحويل: تُفوتر بالعملة التي احتُسبت بها.`),
  shown: (l: Locale, n: number, end: boolean) => end ? t(l, `${n} shown; end of list`, `${n}건 표시, 목록 끝`, `${n} معروضة؛ نهاية القائمة`) : t(l, `${n} shown; more below`, `${n}건 표시, 아래에 더 있음`, `${n} معروضة؛ المزيد أدناه`),
  more: (l: Locale) => t(l, "Show more charges", "청구 더 보기", "عرض مزيد من الرسوم"),
  totalsTitle: (l: Locale) => t(l, "Two totals, kept apart", "따로 표시하는 두 합계", "إجماليان منفصلان"),
  componentsTitle: (l: Locale) => t(l, "Spread, fee and rounding", "스프레드·수수료·반올림", "الهامش والرسوم والتقريب"),
  componentsLead: (l: Locale) => t(l, "Each part of the conversion is shown on its own; none is netted against another.", "환산의 각 부분을 따로 표시하며 서로 상계하지 않습니다.", "يُعرض كل جزء من التحويل وحده؛ ولا يُقاصّ أي جزء بآخر."),
  spread: (l: Locale) => t(l, "Spread", "스프레드", "الهامش"),
  spreadValue: (l: Locale) => t(l, "Spread, as recorded in the policy", "스프레드(정책에 기록된 값)", "الهامش كما سُجّل في السياسة"),
  spreadNote: (l: Locale) => t(l, "The spread is built into the sales rate. Its amount is not recorded on its own for the charge.", "스프레드는 판매 환율에 포함되어 있습니다. 청구에 스프레드 금액이 따로 기록되지는 않습니다.", "الهامش مُدرج في سعر البيع. لا يُسجّل مبلغه وحده للرسوم."),
  fee: (l: Locale) => t(l, "FX fee", "환산 수수료", "رسوم التحويل"),
  feeTotal: (l: Locale) => t(l, "Fees, sum of lines", "수수료(행 합계)", "الرسوم، مجموع البنود"),
  rounding: (l: Locale) => t(l, "Rounding", "반올림", "التقريب"),
  roundingNote: (l: Locale) => t(l, "A line rounding difference is the sum of rounded lines minus the total converted once. It is already inside the billed total and is not a separate line.", "행 반올림 차이는 행별로 반올림한 합계에서 합계를 한 번에 환산한 값을 뺀 것입니다. 이미 청구 합계에 들어 있으며 별도 행이 아닙니다.", "فرق تقريب البنود هو مجموع البنود المقرّبة ناقص الإجمالي المحوّل مرة واحدة. وهو مُدرج في الإجمالي المفوتر وليس بندًا منفصلًا."),
  amountDiff: (l: Locale) => t(l, "Line rounding difference, converted amounts", "행 반올림 차이(환산 금액)", "فرق تقريب البنود، المبالغ المحوّلة"),
  feeDiff: (l: Locale) => t(l, "Line rounding difference, fees", "행 반올림 차이(수수료)", "فرق تقريب البنود، الرسوم"),
  rateFacts: (l: Locale) => t(l, "Applied rate", "적용 환율", "السعر المطبّق"),
  amountsFrom: (l: Locale, period: string, contract: string) => t(l, `Fee and rounding amounts come from the ${period} bill run for contract ${contract}.`, `수수료·반올림 금액은 계약 ${contract}의 ${period} 청구 실행에서 읽습니다.`, `تأتي مبالغ الرسوم والتقريب من تشغيل الفوترة ${period} للعقد ${contract}.`),
  noRun: (l: Locale) => t(l, "No bill run for this month includes this contract yet, so the fee total and line rounding differences are not shown. They appear once the month's bill run lists this charge.", "아직 이 달의 청구 실행에 이 계약이 없어 수수료 합계와 행 반올림 차이를 표시하지 않습니다. 이 달 청구 실행에 이 청구가 나타나면 표시됩니다.", "لا يتضمن أي تشغيل فوترة لهذا الشهر هذا العقد بعد، لذا لا يظهر إجمالي الرسوم وفروق تقريب البنود. تظهر عندما يدرج تشغيل الشهر هذه الرسوم."),
  notListed: (l: Locale) => t(l, "The bill run does not list this charge as current, so the fee total and line rounding differences are not shown. A newer calculation may have replaced it.", "청구 실행이 이 청구를 현재 계산으로 표시하지 않아 수수료 합계와 행 반올림 차이를 표시하지 않습니다. 새 계산으로 대체되었을 수 있습니다.", "لا يدرج تشغيل الفوترة هذه الرسوم على أنها حالية، لذا لا يظهر إجمالي الرسوم وفروق تقريب البنود. ربما حلّ محلها احتساب أحدث."),
  notConverted: (l: Locale) => t(l, "The bill run records no conversion for this charge. Do not rely on the billed total; calculate the charge again.", "청구 실행에 이 청구의 환산 기록이 없습니다. 청구 합계를 그대로 쓰지 말고 청구 금액을 다시 계산하세요.", "لا يسجّل تشغيل الفوترة أي تحويل لهذه الرسوم. لا تعتمد على الإجمالي المفوتر؛ احتسب الرسوم مجددًا."),
  amountsUnknown: (l: Locale) => t(l, "The fee total and line rounding differences are not shown because the applied rate entry could not be identified.", "적용 환율 항목을 확인할 수 없어 수수료 합계와 행 반올림 차이를 표시하지 않습니다.", "لا يظهر إجمالي الرسوم وفروق تقريب البنود لتعذّر تحديد بند السعر المطبّق."),
  amountsFailed: (l: Locale) => t(l, "The bill run could not be read, so the fee total and line rounding differences are not shown.", "청구 실행을 조회하지 못해 수수료 합계와 행 반올림 차이를 표시하지 않습니다.", "تعذّرت قراءة تشغيل الفوترة، لذا لا يظهر إجمالي الرسوم وفروق تقريب البنود."),
  notStated: (l: Locale) => t(l, "Not shown", "표시 안 함", "غير معروض"),
  entrySeveral: (l: Locale, n: number) => t(l, `The snapshot holds ${n} billing rates for this customer and currency pair. Open the snapshot in Rate snapshots to compare them.`, `스냅샷에 이 고객·통화쌍의 청구 환율이 ${n}개 있습니다. 환율 스냅샷에서 스냅샷을 열어 비교하세요.`, `تتضمن اللقطة ${n} أسعار فوترة لهذا العميل وزوج العملات. افتح اللقطة في لقطات الأسعار للمقارنة.`),
  entryNone: (l: Locale) => t(l, "The snapshot no longer lists a billing rate for this customer and currency pair. Open the snapshot in Rate snapshots.", "스냅샷에 이 고객·통화쌍의 청구 환율이 더 이상 없습니다. 환율 스냅샷에서 스냅샷을 여세요.", "لم تعد اللقطة تتضمن سعر فوترة لهذا العميل وزوج العملات. افتح اللقطة في لقطات الأسعار."),
  snapshotState: (l: Locale) => t(l, "Snapshot state", "스냅샷 상태", "حالة اللقطة"),
};
