import type { Locale } from "../../../../shared/types";

type Tr = [string, string, string];
const pick = (l: Locale, v: Tr) => (l === "ko" ? v[1] : l === "ar" ? v[2] : v[0]);
const known = (table: Record<string, Tr>, fallback: Tr) => (l: Locale, key: string) => pick(l, table[key] ?? fallback);
const fill = (s: string, values: Record<string, string | number>) => s.replace(/\{(\w+)\}/g, (_, k: string) => String(values[k] ?? ""));

export const stepLabel = known({
  costs_above_zero: ["Source cost of the lines above zero", "0보다 큰 줄의 원천 비용", "تكلفة المصدر للبنود الموجبة"],
  costs_below_zero: ["Source cost of the lines below zero (credits)", "0보다 작은 줄의 원천 비용(크레딧)", "تكلفة المصدر للبنود السالبة (أرصدة دائنة)"],
  quantity: ["Quantity", "수량", "الكمية"],
  included: ["Included quantity", "포함 수량", "الكمية المشمولة"],
  above_included: ["Quantity above the included amount", "포함 수량 초과분", "الكمية الزائدة عن المشمول"],
  tier: ["Tier price", "구간 가격", "سعر الشريحة"],
  base: ["Rule applied", "규칙 적용", "تطبيق القاعدة"],
  base_amount: ["Rounded to the rule's unit", "규칙의 단위로 반올림", "التقريب إلى وحدة القاعدة"],
  passed: ["Credits passed through at cost", "원가로 그대로 넘긴 크레딧", "أرصدة دائنة مُمرَّرة بالتكلفة"],
  passed_amount: ["Credits rounded to the rule's unit", "규칙의 단위로 반올림한 크레딧", "الأرصدة الدائنة مقرّبة إلى وحدة القاعدة"],
  discount: ["Discount", "할인", "الخصم"],
  minimum: ["Minimum charge", "최소 청구 금액", "الحد الأدنى للرسوم"],
  maximum: ["Maximum charge", "최대 청구 금액", "الحد الأقصى للرسوم"],
  total: ["Total for this rule", "이 규칙의 합계", "إجمالي هذه القاعدة"],
  held: ["Rule on hold", "보류된 규칙", "قاعدة محتجَزة"],
  formula: ["Formula", "수식", "الصيغة"],
  formula_held: ["Formula on hold", "보류된 수식", "صيغة محتجَزة"],
  source: ["Source amount", "원천 금액", "مبلغ المصدر"],
  basis_costs: ["Costs the fee is based on", "수수료 기준 비용", "التكاليف التي تستند إليها الرسوم"],
}, ["Recorded step", "기록된 단계", "خطوة مسجّلة"]);

export const excludedReason = known({
  class_not_eligible: ["This kind of line is not charged under the contract", "계약상 청구하지 않는 유형의 줄", "نوع بند لا تُفرض عليه رسوم بموجب العقد"],
  no_rule: ["No pricing rule covers this line", "이 줄에 해당하는 요금 규칙이 없음", "لا تغطي أي قاعدة تسعير هذا البند"],
  cost_not_known: ["The source cost is not known", "원천 비용을 알 수 없음", "تكلفة المصدر غير معروفة"],
  quantity_not_known: ["The quantity is not known", "수량을 알 수 없음", "الكمية غير معروفة"],
  rule_held: ["The pricing rule is on hold", "요금 규칙이 보류됨", "قاعدة التسعير محتجَزة"],
  alias_not_effective: ["The product name mapping was not in force", "제품 이름 연결이 유효하지 않았음", "لم يكن ربط اسم المنتج ساريًا"],
  price_not_effective: ["No price was in force for the period", "해당 기간에 유효한 가격이 없음", "لم يكن هناك سعر سارٍ للفترة"],
}, ["Excluded for a recorded reason", "기록된 사유로 제외됨", "مستبعد لسبب مسجّل"]);

export const chargeKind = known({
  rated: ["priced", "요금 적용", "مُسعَّر"],
  passed_at_cost: ["passed at cost", "원가 그대로", "بالتكلفة"],
  flat: ["flat fee", "정액 수수료", "رسوم ثابتة"],
  discount: ["discount", "할인", "خصم"],
  minimum_top_up: ["minimum top-up", "최소 금액 보충", "استكمال الحد الأدنى"],
  maximum_cap: ["maximum cap", "최대 금액 상한", "سقف الحد الأقصى"],
  basis_fee: ["fee on a cost basis", "비용 기준 수수료", "رسوم على أساس التكلفة"],
}, ["recorded kind", "기록된 유형", "نوع مسجّل"]);

export const notChargedReason = known({
  no_link: ["The account is attributed to this customer, but no charge binding names it.", "이 고객에게 귀속된 계정이지만 이를 지정한 청구 연결 규칙이 없습니다.", "الحساب منسوب إلى هذا العميل، لكن لا يوجد ربط رسوم يذكره."],
  link_pending: ["Only a charge binding proposal names the account; it is waiting for approval.", "이 계정을 지정한 청구 연결 규칙은 승인 대기 중인 제안뿐입니다.", "لا يذكر الحساب إلا اقتراح ربط رسوم ينتظر الاعتماد."],
  no_data: ["The account is bound, but no usage run exists for it in this month.", "계정은 연결되었지만 이 달의 사용량 실행이 없습니다.", "الحساب مربوط، لكن لا يوجد تشغيل استخدام له في هذا الشهر."],
  data_not_usable: ["Usage runs exist for this month, but none is counted.", "이 달의 사용량 실행은 있지만 집계된 실행이 없습니다.", "توجد تشغيلات استخدام لهذا الشهر، لكن لا يُحتسب أيٌّ منها."],
  not_linked: ["A counted usage run exists, but it is not linked to the contract for this month.", "집계된 사용량 실행은 있지만 이 달의 계약에 연결되지 않았습니다.", "يوجد تشغيل استخدام محتسب، لكنه غير مربوط بالعقد لهذا الشهر."],
  no_pricing_policy: ["The account is linked, but no approved pricing policy covers this month.", "계정은 연결되었지만 이 달을 다루는 승인된 요금 정책이 없습니다.", "الحساب مربوط، لكن لا تغطي هذا الشهر أي سياسة تسعير معتمدة."],
  not_calculated: ["Everything is in place, but the charge has not been calculated.", "준비는 끝났지만 청구 금액을 계산하지 않았습니다.", "كل شيء جاهز، لكن الرسوم لم تُحتسب."],
  changed_after_calculation: ["Only an earlier calculation exists; the inputs changed after it.", "이전 계산만 있고 그 뒤에 입력이 바뀌었습니다.", "لا يوجد إلا حساب سابق، وتغيّرت المدخلات بعده."],
  bound_to_other_customer: ["The account is attributed to this customer, but another customer's contract charges it.", "이 고객에게 귀속된 계정이지만 다른 고객의 계약이 청구합니다.", "الحساب منسوب إلى هذا العميل، لكن عقد عميل آخر يفرض عليه الرسوم."],
  unknown: ["The reason could not be determined.", "사유를 확인할 수 없습니다.", "تعذّر تحديد السبب."],
}, ["The reason could not be determined.", "사유를 확인할 수 없습니다.", "تعذّر تحديد السبب."]);

export const dataLabel = known({
  received: ["Usage received", "사용량 수신됨", "استُلم الاستخدام"],
  not_received: ["Usage not received", "사용량 수신 안 됨", "لم يُستلم الاستخدام"],
  unknown: ["Usage receipt unknown", "사용량 수신 여부 알 수 없음", "استلام الاستخدام غير معروف"],
}, ["Usage receipt unknown", "사용량 수신 여부 알 수 없음", "استلام الاستخدام غير معروف"]);

export const sourceLabel = known({
  charge_binding: ["Found in a charge binding", "청구 연결 규칙에서 확인", "وُجد في ربط رسوم"],
  charge_binding_proposal: ["Found in a binding proposal", "연결 규칙 제안에서 확인", "وُجد في اقتراح ربط"],
  stale_candidate: ["Found in an earlier calculation", "이전 계산에서 확인", "وُجد في حساب سابق"],
  payer_attribution: ["Found in payer attribution", "지급 계정 귀속에서 확인", "وُجد في نسبة الدافع"],
}, ["Found in a recorded source", "기록된 출처에서 확인", "وُجد في مصدر مسجّل"]);

export const hintLabel = known({
  "charge_binding.propose": ["Propose a charge binding in Pricing rules", "요금 규칙에서 청구 연결 규칙 제안", "اقترح ربط رسوم في قواعد التسعير"],
  "charge_binding.approve": ["Decide the binding proposal in Pricing rules", "요금 규칙에서 연결 규칙 제안 결정", "قرّر اقتراح الربط في قواعد التسعير"],
  "charge_link.record": ["Link the usage run in Pricing rules", "요금 규칙에서 사용량 실행 연결", "اربط تشغيل الاستخدام في قواعد التسعير"],
  "pricing_policy.propose": ["Propose a pricing policy in Pricing rules", "요금 규칙에서 요금 정책 제안", "اقترح سياسة تسعير في قواعد التسعير"],
  "pricing_policy.capture": ["Calculate the charge in Charges", "청구 후보에서 청구 금액 계산", "احتسب الرسوم في الرسوم"],
  "normalization.normalization_run": ["Run the usage normalization in Cost explorer", "비용 탐색기에서 사용량 정규화 실행", "شغّل توحيد الاستخدام في مستكشف التكاليف"],
  "normalization.normalized_run_replace_propose": ["Propose a replacement run in Cost explorer", "비용 탐색기에서 대체 실행 제안", "اقترح تشغيلًا بديلًا في مستكشف التكاليف"],
}, ["", "", ""]);

const e = {
  title: ["Charge explanation for {name}", "{name} 청구 금액 설명", "شرح رسوم {name}"],
  short: ["Charge explanation", "청구 금액 설명", "شرح الرسوم"],
  openFull: ["Explain this charge", "이 청구 금액 설명 보기", "اشرح هذه الرسوم"],
  topHead: ["Cost, charge and margin", "비용·청구 금액·마진", "التكلفة والرسوم والهامش"],
  approval: ["Approval", "승인", "الاعتماد"],
  asOf: ["As of", "기준 시각", "حتى"],
  contract: ["Contract", "계약", "العقد"],
  layersHead: ["Pricing layer order", "요금 적용 순서", "ترتيب طبقات التسعير"],
  layersNote: ["Read from each recorded calculation, in the recorded order. Nothing is recalculated here.", "기록된 각 계산에서 기록된 순서대로 읽습니다. 여기서 다시 계산하지 않습니다.", "تُقرأ من كل حساب مسجّل بالترتيب المسجّل. لا يُعاد الاحتساب هنا."],
  layerFor: ["Account {account} · {provider} · {currency}", "계정 {account} · {provider} · {currency}", "الحساب {account} · {provider} · {currency}"],
  ruleTotal: ["Rule {rule}, total {total}", "규칙 {rule}, 합계 {total}", "القاعدة {rule}، الإجمالي {total}"],
  stepFrom: ["from {basis}", "기준 {basis}", "من {basis}"],
  stepParam: ["parameter {parameter}", "매개변수 {parameter}", "المعامل {parameter}"],
  approx: ["approximately", "약", "تقريبًا"],
  heldRule: ["A pricing rule in this calculation is on hold. Lines that need it are not charged until it is released.", "이 계산의 요금 규칙 하나가 보류되어 있습니다. 그 규칙이 필요한 줄은 보류가 풀릴 때까지 청구되지 않습니다.", "إحدى قواعد التسعير في هذا الحساب محتجَزة. لا تُفرض رسوم على البنود التي تحتاجها حتى يُرفع الاحتجاز."],
  noLayers: ["No current calculation, so no pricing layers are recorded.", "현재 계산이 없어 기록된 요금 적용 단계가 없습니다.", "لا يوجد حساب حالي، لذا لا توجد طبقات تسعير مسجّلة."],
  linesHead: ["Lines", "청구 줄", "البنود"],
  colAccount: ["Account", "계정", "الحساب"],
  colService: ["Service", "서비스", "الخدمة"],
  colSku: ["SKU", "SKU", "SKU"],
  colQuantity: ["Quantity", "수량", "الكمية"],
  colUnit: ["Unit cost", "단가", "تكلفة الوحدة"],
  colCost: ["Cost", "비용", "التكلفة"],
  colRule: ["Rule and rate", "규칙·요율", "القاعدة والسعر"],
  colCharge: ["Charge", "청구 금액", "الرسوم"],
  colSource: ["Source", "원천", "المصدر"],
  unitNote: ["Unit cost is cost divided by quantity, for display only. It is blank when the quantity is missing or zero.", "단가는 비용을 수량으로 나눈 값으로, 표시용입니다. 수량이 없거나 0이면 비워 둡니다.", "تكلفة الوحدة هي التكلفة مقسومة على الكمية، للعرض فقط. تبقى فارغة إذا كانت الكمية مفقودة أو صفرًا."],
  noCharge: ["No charge on this line", "이 줄의 청구 금액 없음", "لا رسوم على هذا البند"],
  excludedLine: ["Excluded: {reason}", "제외: {reason}", "مستبعد: {reason}"],
  notSoldLine: ["Not sold: {outcome}", "판매하지 않음: {outcome}", "غير مُباع: {outcome}"],
  rate: ["rate {rate}", "요율 {rate}", "السعر {rate}"],
  sourceRow: ["Row {position} of {document}", "{document}의 {position}행", "الصف {position} من {document}"],
  sourceLink: ["Open in Cost explorer", "비용 탐색기에서 열기", "افتح في مستكشف التكاليف"],
  noSource: ["No source row recorded", "기록된 원천 행 없음", "لا يوجد صف مصدر مسجّل"],
  notGiven: ["Not given", "제공되지 않음", "غير متوفر"],
  totalsHead: ["Totals for every listed line", "나열된 모든 줄의 합계", "الإجماليات لكل البنود المدرجة"],
  totalsCount: ["{count} lines in the calculation; {listed} listed; {excluded} excluded; {notSold} not sold", "계산의 줄 {count}개, 나열 {listed}개, 제외 {excluded}개, 판매하지 않음 {notSold}개", "{count} بندًا في الحساب؛ {listed} مدرجة؛ {excluded} مستبعدة؛ {notSold} غير مُباعة"],
  totalsCost: ["Cost of the listed lines", "나열된 줄의 비용", "تكلفة البنود المدرجة"],
  totalsCharge: ["Charge on the lines", "줄에 붙은 청구 금액", "الرسوم على البنود"],
  totalsFees: ["Fees not tied to a line", "줄에 묶이지 않은 수수료", "رسوم غير مرتبطة ببند"],
  totalsNone: ["None", "없음", "لا يوجد"],
  totalsIncomplete: ["These totals cover the listed lines only. Some lines were not listed; see the limits below.", "이 합계는 나열된 줄만 다룹니다. 나열되지 않은 줄이 있으니 아래 한도를 확인하세요.", "تغطي هذه الإجماليات البنود المدرجة فقط. لم تُدرج بعض البنود؛ راجع الحدود أدناه."],
  totalsServer: ["Totals come from the server and are the same on every page.", "합계는 서버에서 계산하며 모든 페이지에서 같습니다.", "تأتي الإجماليات من الخادم وهي نفسها في كل صفحة."],
  shownOf: ["{shown} of {listed} lines shown", "줄 {listed}개 중 {shown}개 표시", "عُرض {shown} من {listed} بندًا"],
  moreLines: ["Show more lines", "줄 더 보기", "عرض مزيد من البنود"],
  moreFailed: ["The next lines could not be read. The lines above are unchanged.", "다음 줄을 읽지 못했습니다. 위의 줄은 그대로입니다.", "تعذّرت قراءة البنود التالية. البنود أعلاه لم تتغيّر."],
  noLines: ["No lines are listed for this customer and month.", "이 고객과 달에 나열된 줄이 없습니다.", "لا توجد بنود مدرجة لهذا العميل والشهر."],
  excludedHead: ["Excluded lines", "제외된 줄", "البنود المستبعدة"],
  excludedGroup: ["{reason}: {n} lines", "{reason}: {n}개", "{reason}: {n} بندًا"],
  noneExcluded: ["No line is excluded.", "제외된 줄이 없습니다.", "لا يوجد بند مستبعد."],
  feesHead: ["Fees not tied to a line", "줄에 묶이지 않은 수수료", "رسوم غير مرتبطة ببند"],
  noFees: ["No fee outside the lines.", "줄 밖의 수수료가 없습니다.", "لا توجد رسوم خارج البنود."],
  feeRule: ["Rule {rule}, {kind}", "규칙 {rule}, {kind}", "القاعدة {rule}، {kind}"],
  notChargedHead: ["Accounts not charged", "청구되지 않은 계정", "الحسابات غير المفروض عليها رسوم"],
  noneNotCharged: ["Every account found for this customer and month has a current calculation.", "이 고객과 달에서 찾은 모든 계정에 현재 계산이 있습니다.", "لكل حساب وُجد لهذا العميل والشهر حساب حالي."],
  hintNote: ["Suggested by the server. The command checks your rights and the current state again when you run it.", "서버가 제안한 작업입니다. 실행할 때 권한과 현재 상태를 다시 확인합니다.", "اقتراح من الخادم. يتحقق الأمر من صلاحياتك والحالة الحالية مجددًا عند تشغيله."],
  noHint: ["No action is offered to you for this account.", "이 계정에 대해 제안된 작업이 없습니다.", "لا يُقترح عليك أي إجراء لهذا الحساب."],
  providerUnknown: ["Provider not recorded", "제공자 기록 없음", "المزوّد غير مسجّل"],
  evidenceHead: ["Evidence", "근거", "الأدلة"],
  evidenceNote: ["Digests and references that tie this charge to its inputs.", "이 청구 금액을 입력과 연결하는 다이제스트와 참조입니다.", "الملخّصات والمراجع التي تربط هذه الرسوم بمدخلاتها."],
  evCandidate: ["Calculation", "계산", "الحساب"],
  evDigest: ["Calculation digest", "계산 다이제스트", "ملخّص الحساب"],
  evApproval: ["Approval request", "승인 요청", "طلب الاعتماد"],
  evRun: ["Usage run", "사용량 실행", "تشغيل الاستخدام"],
  evMapping: ["Mapping", "매핑", "الربط"],
  evProfile: ["Profile", "프로필", "الملف"],
  evSource: ["Source manifest", "원천 매니페스트", "بيان المصدر"],
  evInput: ["Recorded input review", "기록된 입력 검토", "مراجعة المدخلات المسجّلة"],
  evBinding: ["Recorded binding", "기록된 연결 규칙", "الربط المسجّل"],
  withheld: ["Line detail needs the cost-view permission. Cost, charge and margin, the pricing layer order and the accounts not charged are still shown.", "줄 상세는 비용 조회 권한이 있어야 볼 수 있습니다. 비용·청구 금액·마진, 요금 적용 순서와 청구되지 않은 계정은 계속 표시합니다.", "تتطلب تفاصيل البنود صلاحية عرض التكلفة. تظل التكلفة والرسوم والهامش وترتيب طبقات التسعير والحسابات غير المفروض عليها رسوم معروضة."],
  boundsCandidates: ["Only {listed} of {candidates} calculations are listed. Cost, charge and margin at the top cover all of them.", "계산 {candidates}개 중 {listed}개만 나열합니다. 맨 위의 비용·청구 금액·마진은 모두를 포함합니다.", "لا يُدرج إلا {listed} من {candidates} حسابًا. تغطي التكلفة والرسوم والهامش في الأعلى جميعها."],
  boundsLines: ["Lines of calculation {candidate} stop at {listed} of {total}.", "계산 {candidate}의 줄은 {total}개 중 {listed}개까지만 나열합니다.", "تتوقف بنود الحساب {candidate} عند {listed} من {total}."],
  boundsAccounts: ["Accounts not charged are listed up to {max}; more exist.", "청구되지 않은 계정은 {max}개까지만 나열하며 더 있습니다.", "تُدرج الحسابات غير المفروض عليها رسوم حتى {max}؛ ويوجد المزيد."],
  loading: ["Reading the charge explanation…", "청구 금액 설명을 읽는 중입니다…", "جارٍ قراءة شرح الرسوم…"],
  failedTitle: ["The charge explanation could not be read", "청구 금액 설명을 읽지 못했습니다", "تعذّرت قراءة شرح الرسوم"],
  failedText: ["Nothing is shown because the read failed. The amounts are unknown, not zero.", "읽기에 실패해 아무것도 표시하지 않습니다. 금액은 0이 아니라 알 수 없는 상태입니다.", "لا يُعرض شيء لأن القراءة فشلت. المبالغ غير معروفة، وليست صفرًا."],
  missingTitle: ["This customer is not in the {period} bill run", "이 고객은 {period} 청구 실행에 없습니다", "هذا العميل ليس في تشغيل فوترة {period}"],
  missingText: ["The address names a contract that is not a customer of that month's bill run, or it is not in your workspace.", "주소의 계약이 그 달 청구 실행의 고객이 아니거나 이 작업 공간에 없습니다.", "يذكر العنوان عقدًا ليس عميلًا في تشغيل فوترة ذلك الشهر، أو أنه ليس في مساحة عملك."],
  notFoundForRequest: ["No bill-run customer of {period} carries this request, so its charge explanation cannot be shown.", "{period} 청구 실행에 이 요청을 가진 고객이 없어 청구 금액 설명을 표시할 수 없습니다.", "لا يحمل أي عميل في تشغيل فوترة {period} هذا الطلب، لذا لا يمكن عرض شرح رسومه."],
  noPeriod: ["The request does not say its month, so its charge explanation cannot be found.", "요청에 월 정보가 없어 청구 금액 설명을 찾을 수 없습니다.", "لا يذكر الطلب شهره، لذا تعذّر العثور على شرح رسومه."],
  openPage: ["Open the full charge explanation", "청구 금액 설명 전체 보기", "افتح شرح الرسوم كاملًا"],
} satisfies Record<string, Tr>;

export type ExplainKey = keyof typeof e;
export const x = (l: Locale, key: ExplainKey, values: Record<string, string | number> = {}) => fill(pick(l, e[key]), values);
export const xRaw = (l: Locale, key: ExplainKey) => pick(l, e[key]);
