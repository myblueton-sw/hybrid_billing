import type { Locale } from "../../../../shared/types";

type W = [string, string, string];
const t = (l: Locale, w: W) => (l === "ko" ? w[1] : l === "ar" ? w[2] : w[0]);

export const captureReasons: Record<string, W> = {
  input_review_not_eligible: [
    "The input review is not usable for this capture: its current state does not allow it, or it holds no binding for a counted run. Open the review, and if needed prepare a new one for the counted run.",
    "이 계산에 입력 데이터 확인을 사용할 수 없습니다. 현재 상태가 허용하지 않거나 집계 대상 실행의 연결이 없습니다. 확인을 열고, 필요하면 집계 대상 실행으로 새 확인을 준비하세요.",
    "مراجعة الإدخال غير قابلة للاستخدام في هذا الاحتساب: حالتها الحالية لا تسمح بذلك، أو لا تحمل ربطًا لتشغيل محتسب. افتح المراجعة، وأعِدّ مراجعة جديدة للتشغيل المحتسب إن لزم.",
  ],
  input_review_mismatch: [
    "The input review does not match this capture: another run, account or basis, another currency than the policy, or another cost column. Choose the review for this run, or a policy in the review's currency.",
    "입력 데이터 확인이 이 계산과 맞지 않습니다. 실행, 계정, 기준, 정책 통화 또는 비용 열이 다릅니다. 이 실행의 확인이나 확인과 같은 통화의 정책을 고르세요.",
    "مراجعة الإدخال لا تطابق هذا الاحتساب: تشغيل أو حساب أو أساس آخر، أو عملة غير عملة السياسة، أو عمود تكلفة آخر. اختر مراجعة هذا التشغيل، أو سياسة بعملة المراجعة.",
  ],
  link_missing: [
    "No single link connects this run to the policy's contract. Record the link on the charge binding in Billing setup.",
    "이 실행과 정책 계약을 잇는 연결이 하나로 정해지지 않았습니다. 청구 설정의 청구 연결 규칙에서 연결을 기록하세요.",
    "لا يوجد ربط واحد يصل هذا التشغيل بعقد السياسة. سجّل الربط على ربط الرسوم في إعداد الفوترة.",
  ],
  binding_not_in_force: [
    "The linked binding version is not in force for this period. Approve a binding whose dates cover the period, then link the run again.",
    "연결된 연결 규칙 버전이 이 기간에 적용되지 않습니다. 기간을 포함하는 연결 규칙을 승인한 뒤 실행을 다시 연결하세요.",
    "إصدار الربط المربوط غير سارٍ في هذه الفترة. اعتمد ربطًا تغطي تواريخه الفترة، ثم اربط التشغيل مجددًا.",
  ],
  billing_period: [
    "The run's window is not exactly one billing period of the contract. Use a run and link for one whole period.",
    "실행 기간이 계약의 청구 기간 하나와 정확히 같지 않습니다. 한 청구 기간 전체의 실행과 연결을 쓰세요.",
    "نافذة التشغيل ليست فترة فوترة واحدة تامة من العقد. استخدم تشغيلًا وربطًا لفترة كاملة واحدة.",
  ],
  quarterly_cycle: [
    "The contract bills quarterly, and this run does not cover exactly one quarter. Use a run and link for the whole quarter.",
    "계약이 분기 청구인데 이 실행이 정확히 한 분기가 아닙니다. 분기 전체의 실행과 연결을 쓰세요.",
    "يفوتر العقد ربع سنويًا، وهذا التشغيل لا يغطي ربعًا واحدًا تمامًا. استخدم تشغيلًا وربطًا للربع كاملًا.",
  ],
  several_runs: [
    "Two counted runs overlap the link window. Keep one: replace or evict the other in Normalized runs.",
    "두 집계 대상 실행이 연결 기간에서 겹칩니다. 정규화 실행에서 하나를 대체하거나 제외해 하나만 남기세요.",
    "تشغيلان محتسبان يتداخلان في نافذة الربط. أبقِ واحدًا: استبدل الآخر أو أخرجه في عمليات التوحيد.",
  ],
  sellable_missing: [
    "The binding names an outcome column, but the policy sells no outcomes. Add the sellable outcomes to a new policy version.",
    "연결 규칙에 결과 열이 있지만 정책에 판매 결과가 없습니다. 새 정책 버전에 판매 결과를 추가하세요.",
    "يسمّي الربط عمود نتيجة، لكن السياسة لا تبيع أي نتائج. أضف النتائج القابلة للبيع إلى إصدار سياسة جديد.",
  ],
  fx_currency_quanta: [
    "The policy's rounding quantum differs from the currency's quantum. Propose a policy version with the currency's quantum.",
    "정책의 반올림 단위가 통화 단위와 다릅니다. 통화 단위를 쓰는 정책 버전을 제안하세요.",
    "وحدة تقريب السياسة تخالف وحدة العملة. اقترح إصدار سياسة بوحدة العملة.",
  ],
  template_revoked: [
    "The policy's template was revoked or changed. Approve a new template and a policy version built from it.",
    "정책의 템플릿이 철회되었거나 변경되었습니다. 새 템플릿과 그 템플릿으로 만든 정책 버전을 승인하세요.",
    "أُلغي قالب السياسة أو تغيّر. اعتمد قالبًا جديدًا وإصدار سياسة مبنيًا عليه.",
  ],
  binding_fields: [
    "The binding's columns do not fit this capture. Propose a binding version with columns the run has (for FOCUS, quantity pricing_quantity).",
    "연결 규칙의 열이 이 계산과 맞지 않습니다. 실행에 있는 열로 연결 규칙 버전을 제안하세요(FOCUS는 수량 pricing_quantity).",
    "أعمدة الربط لا تلائم هذا الاحتساب. اقترح إصدار ربط بأعمدة موجودة في التشغيل (في FOCUS، الكمية pricing_quantity).",
  ],
  fx_with_v10: [
    "This versioned capture would need currency conversion, which it does not support. Use a policy in the source currency.",
    "이 버전 계산에는 환산이 필요하지만 지원하지 않습니다. 원천 통화의 정책을 쓰세요.",
    "يحتاج هذا الاحتساب المُصدَر إلى تحويل عملة لا يدعمه. استخدم سياسة بعملة المصدر.",
  ],
  formula_with_v10: [
    "This versioned capture would need a formula, which it does not support. Use a policy without formula rules.",
    "이 버전 계산에는 공식이 필요하지만 지원하지 않습니다. 공식 규칙이 없는 정책을 쓰세요.",
    "يحتاج هذا الاحتساب المُصدَر إلى صيغة لا يدعمها. استخدم سياسة بلا قواعد صيغ.",
  ],
  credit_without_usage: [
    "A credit line needs a usage column, and the binding has none. Add the usage column (for FOCUS, sku_price_id) in a new binding version.",
    "크레딧 라인에는 사용량 키 열이 필요한데 연결 규칙에 없습니다. 새 연결 규칙 버전에 사용량 키 열(FOCUS는 sku_price_id)을 추가하세요.",
    "يحتاج سطر الرصيد الدائن إلى عمود استخدام، والربط بلا عمود. أضف عمود الاستخدام (في FOCUS، sku_price_id) في إصدار ربط جديد.",
  ],
  flat_without_lines: [
    "A flat rule applies to this period, but the period has no lines. Narrow the rule's dates or capture a run with lines.",
    "고정 금액 규칙이 이 기간에 적용되지만 라인이 없습니다. 규칙 기간을 좁히거나 라인이 있는 실행을 계산하세요.",
    "تنطبق قاعدة ثابتة على هذه الفترة، لكن الفترة بلا أسطر. ضيّق تواريخ القاعدة أو احتسب تشغيلًا فيه أسطر.",
  ],
  class_not_eligible: [
    "A line's class is not eligible under the policy. Fix the binding's class map or add the class to the policy's eligible classes.",
    "어떤 라인의 분류가 정책 대상이 아닙니다. 연결 규칙의 분류 매핑을 고치거나 정책 대상 분류에 추가하세요.",
    "فئة أحد الأسطر غير مؤهلة في السياسة. صحّح تعيين الفئات في الربط أو أضف الفئة إلى الفئات المؤهلة.",
  ],
  no_rule: [
    "No rule prices some lines. Add a rule for their class or group in a new policy version.",
    "일부 라인에 적용할 규칙이 없습니다. 새 정책 버전에 해당 분류나 그룹의 규칙을 추가하세요.",
    "لا توجد قاعدة تسعّر بعض الأسطر. أضف قاعدة لفئتها أو مجموعتها في إصدار سياسة جديد.",
  ],
  cost_not_known: [
    "Some lines have no known cost. Correct the source rows and normalize the run again.",
    "일부 라인의 비용을 알 수 없습니다. 원천 행을 고치고 실행을 다시 정규화하세요.",
    "بعض الأسطر بلا تكلفة معروفة. صحّح صفوف المصدر ثم أعد توحيد التشغيل.",
  ],
  quantity_not_known: [
    "Some lines have no known quantity, or a quantity whose sign disagrees with its cost. Use pricing_quantity in the binding or correct the source rows.",
    "일부 라인의 수량을 알 수 없거나 수량 부호가 비용 부호와 다릅니다. 연결 규칙에 pricing_quantity를 쓰거나 원천 행을 고치세요.",
    "بعض الأسطر بلا كمية معروفة، أو بكمية تخالف إشارتها إشارة التكلفة. استخدم pricing_quantity في الربط أو صحّح صفوف المصدر.",
  ],
  alias_not_effective: [
    "A SKU alias the policy uses is not in effect for this period. Extend the alias's dates in a new policy version.",
    "정책이 쓰는 SKU 별칭이 이 기간에 적용되지 않습니다. 새 정책 버전에서 별칭 기간을 늘리세요.",
    "اسم SKU البديل الذي تستخدمه السياسة غير سارٍ في هذه الفترة. مدّد تواريخه في إصدار سياسة جديد.",
  ],
  price_not_effective: [
    "A price the policy uses is not in effect for this period. Extend the price's dates in a new policy version.",
    "정책이 쓰는 가격이 이 기간에 적용되지 않습니다. 새 정책 버전에서 가격 기간을 늘리세요.",
    "سعر تستخدمه السياسة غير سارٍ في هذه الفترة. مدّد تواريخه في إصدار سياسة جديد.",
  ],
  rule_held: [
    "A rule is held and cannot price lines. Release it or replace it in a new policy version.",
    "보류된 규칙이 있어 라인에 가격을 매길 수 없습니다. 새 정책 버전에서 해제하거나 바꾸세요.",
    "قاعدة معلّقة ولا يمكنها تسعير الأسطر. أطلقها أو استبدلها في إصدار سياسة جديد.",
  ],
  formula_unavailable: [
    "The policy's formula is not available. Ask the formula owner to approve and activate it, then capture again.",
    "정책의 공식을 사용할 수 없습니다. 공식 담당자에게 승인·활성화를 요청한 뒤 다시 계산하세요.",
    "صيغة السياسة غير متاحة. اطلب من مالك الصيغة اعتمادها وتفعيلها، ثم أعد الاحتساب.",
  ],
  formula_not_effective: [
    "The policy's formula is not in effect for this period. Use a formula version effective for the period.",
    "정책의 공식이 이 기간에 적용되지 않습니다. 이 기간에 적용되는 공식 버전을 쓰세요.",
    "صيغة السياسة غير سارية في هذه الفترة. استخدم إصدار صيغة ساريًا في الفترة.",
  ],
  fx_unavailable: [
    "No released exchange-rate snapshot can convert this charge. Release a snapshot in FX records, then capture again.",
    "이 청구를 환산할 배포된 환율 스냅샷이 없습니다. 환율 운영 기록에서 스냅샷을 배포한 뒤 다시 계산하세요.",
    "لا توجد لقطة أسعار صرف مُصدرة تحوّل هذه الرسوم. أصدر لقطة في سجلات الصرف، ثم أعد الاحتساب.",
  ],
  fx_with_formula: [
    "A charge cannot be both converted and priced by a formula. Use a policy without formula rules, or the source currency.",
    "환산과 공식 가격을 함께 쓸 수 없습니다. 공식 규칙이 없는 정책이나 원천 통화를 쓰세요.",
    "لا يمكن تحويل الرسوم وتسعيرها بصيغة معًا. استخدم سياسة بلا قواعد صيغ، أو عملة المصدر.",
  ],
  fx_snapshot_ambiguous: [
    "More than one exchange-rate snapshot applies. Leave one released snapshot for this customer and period.",
    "적용되는 환율 스냅샷이 둘 이상입니다. 이 고객과 기간에 배포된 스냅샷을 하나만 남기세요.",
    "تنطبق أكثر من لقطة أسعار صرف. أبقِ لقطة مُصدرة واحدة لهذا العميل وهذه الفترة.",
  ],
  unapproved_feed_rate: [
    "The exchange rate comes from a feed that is not approved. Approve the rate in FX records, then capture again.",
    "환율이 승인되지 않은 피드에서 왔습니다. 환율 운영 기록에서 환율을 승인한 뒤 다시 계산하세요.",
    "سعر الصرف من مصدر غير معتمد. اعتمد السعر في سجلات الصرف، ثم أعد الاحتساب.",
  ],
  fx_not_converted: [
    "The charge could not be converted with the snapshot. Check that the snapshot has a rate for this currency pair.",
    "스냅샷으로 청구를 환산하지 못했습니다. 스냅샷에 이 통화 쌍의 환율이 있는지 확인하세요.",
    "تعذّر تحويل الرسوم باللقطة. تحقّق من وجود سعر لزوج العملات هذا في اللقطة.",
  ],
  fx_line_held: [
    "A line's conversion is held. Resolve the held rate in FX records, then capture again.",
    "어떤 라인의 환산이 보류되었습니다. 환율 운영 기록에서 보류된 환율을 해결한 뒤 다시 계산하세요.",
    "تحويل أحد الأسطر معلّق. عالج السعر المعلّق في سجلات الصرف، ثم أعد الاحتساب.",
  ],
  fx_correction_unknown: [
    "The charge being corrected is not known. Check the corrected charge ID.",
    "정정 대상 청구를 찾을 수 없습니다. 정정할 청구 ID를 확인하세요.",
    "الرسوم المراد تصحيحها غير معروفة. تحقّق من معرّف الرسوم المصحّحة.",
  ],
  fx_correction_unconverted: [
    "The charge being corrected was not converted, so there is no conversion to correct. Capture without a correction.",
    "정정 대상 청구는 환산되지 않아 정정할 환산이 없습니다. 정정 없이 계산하세요.",
    "الرسوم المراد تصحيحها لم تُحوَّل، فلا تحويل لتصحيحه. احتسب بلا تصحيح.",
  ],
  source_currency_mixed: [
    "Several source currencies in one pricing scope. The cost data linked to this pricing scope for the period is in more than one currency, so prices cannot be set in one source currency. Next: give each source currency its own pricing scope in Pricing rules › Billing setup, link that currency's cost data to it, then propose a pricing policy for that scope.",
    "한 요금 범위에 원천 통화가 여러 개입니다. 이 기간에 요금 범위에 연결된 비용 데이터의 통화가 둘 이상이라 하나의 원천 통화로 가격을 정할 수 없습니다. 다음 작업: 요금 규칙 › 청구 설정에서 원천 통화마다 별도의 요금 범위를 만들고 그 통화의 비용 데이터를 연결한 뒤, 그 범위에 요금 정책을 제안하세요.",
    "عدة عملات مصدر في نطاق تسعير واحد. بيانات التكلفة المرتبطة بنطاق التسعير هذا للفترة بأكثر من عملة، فلا يمكن تحديد الأسعار بعملة مصدر واحدة. الخطوة التالية: خصّص لكل عملة مصدر نطاق تسعير خاصًا بها في قواعد التسعير › إعداد الفوترة، واربط بيانات تكلفة تلك العملة به، ثم اقترح سياسة تسعير لذلك النطاق.",
  ],
  fx_correction_voided: [
    "The charge being corrected uses a voided rate. Correct it with a released snapshot instead.",
    "정정 대상 청구가 무효화된 환율을 씁니다. 배포된 스냅샷으로 정정하세요.",
    "الرسوم المراد تصحيحها تستخدم سعرًا ملغى. صحّحها بلقطة مُصدرة بدلًا من ذلك.",
  ],
};

export const reasonText = (l: Locale, reason: string) => (captureReasons[reason] ? t(l, captureReasons[reason]) : "");
