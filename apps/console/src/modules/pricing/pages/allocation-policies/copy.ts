import { createElement, Fragment, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";

type Tr = [string, string, string];
export const pick = (l: Locale, v: Tr) => (l === "ko" ? v[1] : l === "ar" ? v[2] : v[0]);
const known = (table: Record<string, Tr>, fallback: Tr) => (l: Locale, key: string) => pick(l, table[key] ?? fallback);
export const fill = (s: string, values: Record<string, string | number>) => s.replace(/\{(\w+)\}/g, (_, k: string) => String(values[k] ?? ""));
const w = (en: string, ko: string, ar: string) => (l: Locale) => pick(l, [en, ko, ar]);
export const nodes = (s: string, values: Record<string, ReactNode>) => createElement(Fragment, null, ...s.split(/(\{\w+\})/).map((part) => {
  const key = /^\{(\w+)\}$/.exec(part)?.[1];
  return key ? values[key] ?? "" : part;
}));
export const isolate = (v: string) => "⁨" + v + "⁩";

export const approvalLabel = known({
  awaiting_approval: ["Awaiting approval", "승인 대기", "بانتظار الاعتماد"],
  approved: ["Approved", "승인됨", "معتمد"],
  simulation_only: ["Simulation only", "시뮬레이션 전용", "للمحاكاة فقط"],
}, ["Unknown approval", "알 수 없는 승인 상태", "حالة اعتماد غير معروفة"]);

export const purposeLabel = known({
  chargeback: ["Internal allocation", "내부 비용 배분", "التوزيع الداخلي للتكاليف"],
  showback: ["Cost reporting", "비용 보고", "عرض التكاليف"],
  simulation: ["Simulation", "시뮬레이션", "محاكاة"],
}, ["Other purpose", "기타 목적", "غرض آخر"]);

export const runStateLabel = known({
  staging: ["Staging", "입력 중", "قيد الإدخال"],
  held: ["Held", "보류", "معلّق"],
  sealed: ["Sealed", "확정됨", "مختوم"],
  published: ["Published", "게시됨", "منشور"],
  withdrawn: ["Withdrawn", "철회됨", "مسحوب"],
}, ["Unknown state", "알 수 없는 상태", "حالة غير معروفة"]);

export const calculationLabel = known({
  ready: ["Calculated", "계산됨", "مُحتسب"],
  review: ["In review", "검토 중", "قيد المراجعة"],
  not_ready: ["Not calculated", "계산 안 됨", "غير مُحتسب"],
  withdrawn: ["Withdrawn, not used", "철회됨, 사용 안 함", "مسحوب، غير مستخدم"],
}, ["Unknown", "알 수 없음", "غير معروف"]);

export const bearerLabel = known({
  organization: ["Organizations", "조직", "المؤسسات"],
  msp: ["Service provider", "서비스 제공자", "مزوّد الخدمة"],
  unattributed: ["Unattributed", "미귀속", "غير مُسند"],
}, ["Other bearer", "기타 부담 주체", "جهة تحمّل أخرى"]);

export const denominatorLabel = known({
  capacity: ["Share of capacity", "용량 대비 비율", "حصة من السعة"],
  amount: ["Share of the amount", "금액 대비 비율", "حصة من المبلغ"],
  weights: ["Share of the summed weights", "가중치 합계 대비 비율", "حصة من مجموع الأوزان"],
}, ["Other basis", "기타 기준", "أساس آخر"]);

export const stepLabel = known({
  direct: ["Direct", "직접", "مباشر"],
  tag: ["By tag", "태그 기준", "حسب الوسم"],
  ratio: ["Fixed ratio", "고정 비율", "نسبة ثابتة"],
  usage: ["By usage", "사용량 기준", "حسب الاستخدام"],
  reservation: ["By reservation", "예약 기준", "حسب الحجز"],
  common: ["Common cost", "공통 원가", "تكلفة مشتركة"],
}, ["Other step", "기타 단계", "خطوة أخرى"]);

export const commonKeyLabel = known({
  residual: ["To the residual bearer", "잔여 부담 주체에게", "إلى جهة التحمّل المتبقية"],
  proportional_to_prior: ["In proportion to the earlier steps", "앞 단계 비율대로", "بالتناسب مع الخطوات السابقة"],
}, ["Other rule", "기타 규칙", "قاعدة أخرى"]);

export const residualReasonLabel = known({
  below_capacity: ["Unused capacity", "미사용 용량", "سعة غير مستخدمة"],
  rounding: ["Rounding remainder", "반올림 잔액", "باقي التقريب"],
  common_cost: ["Common cost to the residual bearer", "잔여 부담 주체의 공통 원가", "تكلفة مشتركة على جهة التحمّل المتبقية"],
  per_step: ["Remainders of each step", "단계별 잔액", "بواقي كل خطوة"],
  recorded_alternative: ["Recorded settlement", "기록된 정산", "تسوية مسجّلة"],
}, ["Other remainder", "기타 잔액", "باقٍ آخر"]);

export const holdLabel = known({
  weight_not_known: ["A weight is not known", "알 수 없는 가중치가 있음", "يوجد وزن غير معروف"],
  zero_denominator: ["The weights add up to zero", "가중치 합계가 0임", "مجموع الأوزان صفر"],
  over_capacity: ["The weights exceed the capacity", "가중치가 용량을 초과함", "الأوزان تتجاوز السعة"],
  attribution_mismatch: ["A target has two bearers", "한 대상에 부담 주체가 둘임", "لهدف واحد جهتا تحمّل"],
}, ["Other hold", "기타 보류 사유", "سبب تعليق آخر"]);

export const withdrawReasonLabel = known({
  entered_in_error: ["Entered in error", "잘못 입력함", "أُدخل خطأً"],
  operator: ["Withdrawn by an administrator", "관리자가 철회함", "سحبه مسؤول"],
  superseded: ["Replaced by a later internal allocation", "이후 내부 비용 배분으로 대체됨", "استُبدل بتوزيع داخلي لاحق"],
}, ["Other reason", "기타 사유", "سبب آخر"]);

export const reasonText = known({
  chunks_missing: ["{staged} of {declared} weight chunks are staged.", "가중치 묶음 {declared}개 중 {staged}개가 입력되었습니다.", "أُدخلت {staged} من {declared} من دفعات الأوزان."],
  seal_pending: ["Every weight chunk is staged; the run is not sealed yet.", "가중치 묶음이 모두 입력되었지만 실행이 아직 확정되지 않았습니다.", "أُدخلت كل دفعات الأوزان؛ لم يُختم التشغيل بعد."],
  weight_not_known: ["{n} targets have no known weight, so the run is held.", "가중치를 알 수 없는 대상이 {n}개 있어 실행이 보류되었습니다.", "{n} من الأهداف بلا وزن معروف، لذا عُلّق التشغيل."],
  zero_denominator: ["The weights add up to zero, so the amount cannot be divided. The run is held.", "가중치 합계가 0이라 금액을 나눌 수 없어 실행이 보류되었습니다.", "مجموع الأوزان صفر، لذا لا يمكن تقسيم المبلغ. عُلّق التشغيل."],
  over_capacity: ["The staged weights ({sum}) exceed the capacity ({capacity}), so the run is held.", "입력된 가중치({sum})가 용량({capacity})을 넘어 실행이 보류되었습니다.", "الأوزان المُدخلة ({sum}) تتجاوز السعة ({capacity})، لذا عُلّق التشغيل."],
  attribution_mismatch: ["A target was staged with two different bearers, so the run is held.", "한 대상이 서로 다른 부담 주체로 입력되어 실행이 보류되었습니다.", "أُدخل هدف بجهتي تحمّل مختلفتين، لذا عُلّق التشغيل."],
  settlement_pending: ["A settlement is proposed and waits for another administrator's approval.", "정산이 제안되어 다른 관리자의 승인을 기다리고 있습니다.", "اقتُرحت تسوية وهي بانتظار اعتماد مسؤول آخر."],
  publication_pending: ["The run is sealed and waits for publication.", "실행이 확정되어 게시를 기다리고 있습니다.", "التشغيل مختوم وبانتظار النشر."],
  review_pending: ["The internal allocation is sealed and waits for review.", "내부 비용 배분이 확정되어 검토를 기다리고 있습니다.", "التوزيع الداخلي مختوم وبانتظار المراجعة."],
  entered_in_error: ["This run was withdrawn as entered in error. It is not used.", "이 실행은 잘못 입력되어 철회되었습니다. 사용되지 않습니다.", "سُحب هذا التشغيل لأنه أُدخل خطأً. لا يُستخدم."],
  operator: ["An administrator withdrew this run. It is not used.", "관리자가 이 실행을 철회했습니다. 사용되지 않습니다.", "سحب مسؤول هذا التشغيل. لا يُستخدم."],
  superseded: ["A later internal allocation for the same period replaced this run. It is not used.", "같은 기간의 이후 내부 비용 배분이 이 실행을 대체했습니다. 사용되지 않습니다.", "استبدل توزيع داخلي لاحق للفترة نفسها هذا التشغيل. لا يُستخدم."],
}, ["Another reason was reported.", "다른 사유가 보고되었습니다.", "أُبلغ عن سبب آخر."]);

export const reasonNext = known({
  chunks_missing: ["Stage the remaining chunks.", "남은 묶음을 입력하세요.", "أدخل الدفعات المتبقية."],
  seal_pending: ["Seal the run to calculate its shares.", "실행을 확정해 배분액을 계산하세요.", "اختم التشغيل لاحتساب حصصه."],
  weight_not_known: ["Withdraw this run and start a new one in which every weight is known.", "이 실행을 철회하고 모든 가중치를 아는 새 실행을 시작하세요.", "اسحب هذا التشغيل وابدأ تشغيلًا جديدًا تكون فيه كل الأوزان معروفة."],
  zero_denominator: ["Propose a settlement that sends the amount to the service provider or to unattributed. Another administrator approves it.", "금액을 서비스 제공자나 미귀속으로 보내는 정산을 제안하세요. 다른 관리자가 승인합니다.", "اقترح تسوية تُرسل المبلغ إلى مزوّد الخدمة أو إلى غير المُسند. يعتمدها مسؤول آخر."],
  over_capacity: ["Withdraw this run and start one whose weights fit the capacity, or open a version with more capacity.", "이 실행을 철회하고 용량 안의 가중치로 새 실행을 시작하거나, 용량을 늘린 버전을 여세요.", "اسحب هذا التشغيل وابدأ تشغيلًا تناسب أوزانه السعة، أو افتح إصدارًا بسعة أكبر."],
  attribution_mismatch: ["Withdraw this run and stage each target with one bearer.", "이 실행을 철회하고 대상마다 부담 주체 하나로 입력하세요.", "اسحب هذا التشغيل وأدخل كل هدف بجهة تحمّل واحدة."],
  settlement_pending: ["An administrator other than the proposer approves it under Actions.", "제안자가 아닌 관리자가 작업 영역에서 승인합니다.", "يعتمدها ضمن الإجراءات مسؤولٌ غير المقترِح."],
  publication_pending: ["Publish it under Actions. An internal allocation is published by an administrator who did not prepare it.", "작업 영역에서 게시하세요. 내부 비용 배분은 준비에 참여하지 않은 관리자가 게시합니다.", "انشره ضمن الإجراءات. يَنشر التحميلَ الداخلي مسؤولٌ لم يشارك في إعداده."],
  review_pending: ["An administrator who did not open the version, start the run, stage a chunk or propose a settlement reviews it under Actions.", "버전 생성자가 아니고, 실행을 시작하거나, 묶음을 입력하거나, 정산을 제안하지 않은 관리자가 작업 영역에서 검토합니다.", "يراجعه ضمن الإجراءات مسؤولٌ لم يفتح الإصدار ولم يبدأ التشغيل ولم يُدخل دفعة ولم يقترح تسوية."],
  entered_in_error: ["Start a new run if this allocation is still needed.", "이 배분이 여전히 필요하면 새 실행을 시작하세요.", "ابدأ تشغيلًا جديدًا إن كان هذا التوزيع لا يزال مطلوبًا."],
  operator: ["Start a new run if this allocation is still needed.", "이 배분이 여전히 필요하면 새 실행을 시작하세요.", "ابدأ تشغيلًا جديدًا إن كان هذا التوزيع لا يزال مطلوبًا."],
  superseded: ["See the internal allocation that replaced it.", "대체한 내부 비용 배분을 확인하세요.", "راجع التوزيع الداخلي الذي استبدله."],
}, ["Check the run.", "실행을 확인하세요.", "تحقّق من التشغيل."]);

const via: Record<string, string> = {
  chunks_missing: "shared_pool.stage", seal_pending: "shared_pool.seal", weight_not_known: "shared_pool.withdraw, shared_pool.run_start",
  over_capacity: "shared_pool.withdraw, shared_pool.run_start, shared_pool.open", attribution_mismatch: "shared_pool.withdraw, shared_pool.run_start",
  zero_denominator: "shared_pool.settle_propose", entered_in_error: "shared_pool.run_start", operator: "shared_pool.run_start",
};

export const reasonVia = (l: Locale, reason: string, pending: boolean) => {
  const command = via[reason];
  if (!command || (reason === "zero_denominator" && pending)) return "";
  return " " + fill(pick(l, ["Do this through the shared pool API ({command}) until this screen supports it.", "이 화면에서 지원하기 전까지는 공유 원가 풀 API({command})로 처리하세요.", "نفّذ ذلك عبر واجهة تجمّعات التكلفة المشتركة ({command}) إلى أن تدعمه هذه الشاشة."]), { command: isolate(command) });
};

export const gateText = known({
  you_opened: ["You opened this version, so another administrator must do this.", "내가 생성한 버전이므로 다른 관리자가 해야 합니다.", "أنت من فتح هذا الإصدار، لذا يجب أن يقوم بذلك مسؤول آخر."],
  you_started: ["You started this run, so another administrator must do this.", "내가 시작한 실행이므로 다른 관리자가 해야 합니다.", "أنت من بدأ هذا التشغيل، لذا يجب أن يقوم بذلك مسؤول آخر."],
  you_proposed: ["You proposed a settlement in this run, so another administrator must do this.", "이 실행에서 정산을 제안했으므로 다른 관리자가 해야 합니다.", "اقترحت تسوية في هذا التشغيل، لذا يجب أن يقوم بذلك مسؤول آخر."],
  you_proposed_pending: ["You proposed this settlement, so another administrator must approve it.", "내가 제안한 정산이므로 다른 관리자가 승인해야 합니다.", "أنت من اقترح هذه التسوية، لذا يجب أن يعتمدها مسؤول آخر."],
  not_reviewed: ["An internal allocation is published only after its review is recorded. Review it first.", "내부 비용 배분은 검토가 기록된 뒤에만 게시됩니다. 먼저 검토하세요.", "لا يُنشر التوزيع الداخلي إلا بعد تسجيل مراجعته. راجعه أولًا."],
  purpose_not_served: ["A cost report is published only from an approved version. Record the version's approval first.", "비용 보고는 승인된 버전에서만 게시됩니다. 먼저 버전 승인을 기록하세요.", "لا يُنشر عرض التكاليف إلا من إصدار معتمد. سجّل اعتماد الإصدار أولًا."],
  share_in_use: ["Shares of this run are in use, so it cannot be withdrawn.", "이 실행의 배분액이 사용 중이어서 철회할 수 없습니다.", "حصص هذا التشغيل مستخدمة، لذا لا يمكن سحبه."],
  viewer_unknown: ["Your sign-in could not be confirmed. Sign in again to act.", "로그인을 확인할 수 없습니다. 다시 로그인한 뒤 진행하세요.", "تعذّر تأكيد تسجيل دخولك. سجّل الدخول مجددًا للمتابعة."],
}, ["This action is not available.", "이 작업을 할 수 없습니다.", "هذا الإجراء غير متاح."]);

export const refusalText = known({
  self_approval_denied: ["The server refused: you took part in preparing this, so another administrator must do it.", "서버가 거부했습니다. 준비에 참여했으므로 다른 관리자가 해야 합니다.", "رفض الخادم: شاركت في إعداد هذا، لذا يجب أن يقوم به مسؤول آخر."],
  run_unreviewed: ["The internal allocation has no recorded review. Review it before publishing.", "내부 비용 배분에 기록된 검토가 없습니다. 게시 전에 검토하세요.", "لا توجد مراجعة مسجّلة للتوزيع الداخلي. راجعه قبل النشر."],
  review_stale: ["The digest sent does not match the review on record for this run. Reload the pool; publication then names the digest of the recorded review. If it is still refused, give the pool and run to your administrator.", "보낸 다이제스트가 이 실행에 기록된 검토와 맞지 않습니다. 풀을 다시 불러오면 게시할 때 기록된 검토의 다이제스트를 지정합니다. 그래도 거부되면 풀과 실행을 관리자에게 알리세요.", "لا يطابق الملخّص المُرسل المراجعة المسجّلة لهذا التشغيل. أعد تحميل التجمّع؛ عندها يذكر النشر ملخّص المراجعة المسجّلة. وإن استمر الرفض فأبلغ مسؤولك بالتجمّع والتشغيل."],
  chargeback_overlap: ["Another internal allocation is published for an overlapping period. Only an internal allocation for the same period can replace it.", "기간이 겹치는 다른 내부 비용 배분이 게시되어 있습니다. 같은 기간의 내부 비용 배분만 대체할 수 있습니다.", "نُشر توزيع داخلي آخر لفترة متداخلة. لا يستبدله إلا توزيع داخلي للفترة نفسها."],
  share_in_use: ["Shares are in use, so this cannot be done.", "배분액이 사용 중이어서 할 수 없습니다.", "الحصص مستخدمة، لذا لا يمكن ذلك."],
  purpose_not_served: ["This version does not serve that purpose. A stepped version serves simulation only.", "이 버전은 그 목적에 쓸 수 없습니다. 단계형 버전은 시뮬레이션 전용입니다.", "هذا الإصدار لا يخدم ذلك الغرض. الإصدار المتدرّج للمحاكاة فقط."],
  rejected: ["The run or version is not in a state that allows this.", "실행이나 버전이 이 작업을 허용하는 상태가 아닙니다.", "التشغيل أو الإصدار ليس في حالة تسمح بذلك."],
  not_found: ["The version or run no longer exists.", "버전이나 실행이 더 이상 없습니다.", "لم يعد الإصدار أو التشغيل موجودًا."],
  limit: ["A limit of the shared pool service was reached.", "공유 원가 풀 서비스의 한도에 도달했습니다.", "بُلغ حدّ في خدمة تجمّعات التكلفة المشتركة."],
  invalid_stage: ["A different decision is already recorded.", "다른 결정이 이미 기록되어 있습니다.", "سُجّل بالفعل قرار مختلف."],
  revision_conflict: ["This pool changed since you opened it. Reload to see the current state, then try again.", "이 풀을 연 뒤 내용이 바뀌었습니다. 다시 불러와 현재 상태를 확인한 뒤 다시 시도하세요.", "تغيّر هذا التجمّع منذ فتحته. أعد التحميل لترى حالته الحالية، ثم حاول مجددًا."],
  permission_denied: ["You do not have the installation administrator right.", "설치 관리자 권한이 없습니다.", "ليس لديك صلاحية مسؤول التثبيت."],
}, ["The server refused this action.", "서버가 이 작업을 거부했습니다.", "رفض الخادم هذا الإجراء."]);

export const tabText = known({
  policies: ["Allocation policy", "배분 정책", "سياسة التوزيع"],
  pools: ["Allocation basis", "배분 기준액", "مبلغ أساس التوزيع"],
  simulation: ["Allocation preview", "배분 미리보기", "معاينة التوزيع"],
  comparison: ["Result comparison", "결과 비교", "مقارنة النتائج"],
}, ["Allocation policy", "배분 정책", "سياسة التوزيع"]);

export const c = {
  rights: w(
    "You can review shared cost pools and their allocation runs, record a version's approval, review and publish a run, approve a settlement and withdraw a run. Opening pools, starting runs and staging weights are not available on this screen yet.",
    "공유 원가 풀과 배분 실행을 검토하고, 버전 승인을 기록하고, 실행을 검토·게시하고, 정산을 승인하고, 실행을 철회할 수 있습니다. 풀 열기, 실행 시작, 가중치 입력은 아직 이 화면에서 할 수 없습니다.",
    "يمكنك مراجعة تجمّعات التكلفة المشتركة وتشغيلات توزيعها، وتسجيل اعتماد إصدار، ومراجعة تشغيل ونشره، واعتماد تسوية، وسحب تشغيل. فتح التجمّعات وبدء التشغيلات وإدخال الأوزان غير متاح في هذه الشاشة بعد.",
  ),
  rightsSource: w("Every action needs the installation administrator right.", "모든 작업에는 설치 관리자 권한이 필요합니다.", "يحتاج كل إجراء إلى صلاحية مسؤول التثبيت."),
  listTitle: w("Shared cost pools", "공유 원가 풀", "تجمّعات التكلفة المشتركة"),
  listNote: w(
    "Each pool version states one period's shared amount in one currency. A run divides it into shares; allocated plus unallocated always equals the total, and amounts are never added across currencies.",
    "각 풀 버전은 한 기간의 공유 금액을 한 통화로 정합니다. 실행이 이를 배분액으로 나누며, 배분액과 미배분액의 합은 언제나 합계와 같고 통화가 다른 금액은 더하지 않습니다.",
    "يحدّد كل إصدار من التجمّع المبلغ المشترك لفترة واحدة بعملة واحدة. يقسّمه التشغيل إلى حصص؛ المُوزّع مع غير الموزّع يساوي الإجمالي دائمًا، ولا تُجمع المبالغ عبر العملات.",
  ),
  colPool: w("Pool", "풀", "التجمّع"),
  colApproval: w("Version approval", "버전 승인", "اعتماد الإصدار"),
  colRuns: w("Runs of the latest version", "최신 버전의 실행", "تشغيلات أحدث إصدار"),
  colChargebacks: w("Published internal allocations", "게시된 내부 비용 배분", "التوزيعات الداخلية المنشورة"),
  versionOf: (l: Locale, v: number, n: number) => fill(pick(l, ["v{v} of {n}", "v{v} / 전체 {n}", "الإصدار {v} من {n}"]), { v, n }),
  noRuns: w("No run yet", "아직 실행 없음", "لا يوجد تشغيل بعد"),
  noChargebacks: w("No internal allocation is published", "게시된 내부 비용 배분 없음", "لا يوجد توزيع داخلي منشور"),
  approvedBy: (l: Locale, who: string) => fill(pick(l, ["by {who}", "승인자 {who}", "بواسطة {who}"]), { who: isolate(who) }),
  shownMore: (l: Locale, n: number) => fill(pick(l, ["{n} shown; more may exist", "{n}개 표시, 더 있을 수 있음", "عُرض {n}؛ قد يوجد المزيد"]), { n }),
  shownEnd: (l: Locale, n: number) => fill(pick(l, ["{n} shown; end of list", "{n}개 표시, 목록 끝", "عُرض {n}؛ نهاية القائمة"]), { n }),
  more: w("Show more pools", "풀 더 보기", "عرض المزيد من التجمّعات"),
  moreFailed: w("More pools could not be loaded. Try again.", "풀을 더 불러오지 못했습니다. 다시 시도하세요.", "تعذّر تحميل المزيد من التجمّعات. حاول مجددًا."),
  emptyTitle: w("No shared cost pools yet", "아직 공유 원가 풀이 없습니다", "لا توجد تجمّعات تكلفة مشتركة بعد"),
  emptyText: w(
    "This is not a zero amount. Ask the installation administrator to create a shared cost pool and supply the weights. Review the allocation here once calculated.",
    "금액이 0이라는 뜻은 아닙니다. 설치 관리자에게 공유 원가 풀 생성과 가중치 등록을 요청하세요. 계산이 끝나면 여기서 배분 금액을 검토할 수 있습니다.",
    "هذا لا يعني مبلغًا صفريًا. اطلب من مسؤول التثبيت إعداد تجمّع تكلفة مشترك والأوزان ثم راجع التوزيع هنا بعد الحساب.",
  ),
  chooseFor: (l: Locale, tab: string) => fill(pick(l, ["Choose a pool to see its {tab}.", "풀을 선택하면 다음 내용을 볼 수 있습니다: {tab}.", "اختر تجمّعًا لعرض {tab}."]), { tab }),
  loading: w("Loading shared cost pools…", "공유 원가 풀을 불러오는 중…", "جارٍ تحميل تجمّعات التكلفة المشتركة…"),
  loadingPool: w("Loading the pool…", "풀을 불러오는 중…", "جارٍ تحميل التجمّع…"),
  failedTitle: w("Shared cost pools could not be loaded", "공유 원가 풀을 불러오지 못했습니다", "تعذّر تحميل تجمّعات التكلفة المشتركة"),
  failedText: w("Nothing is shown as zero. Try again; if it keeps failing, give the reference below to your administrator.", "어떤 값도 0으로 표시하지 않았습니다. 다시 시도하고, 계속 실패하면 아래 참조를 관리자에게 전달하세요.", "لم يُعرض أي شيء كصفر. حاول مجددًا؛ وإن استمر الفشل فأعطِ المرجع أدناه لمسؤولك."),
  retry: w("Try again", "다시 시도", "حاول مجددًا"),
  missingTitle: w("This pool, version or run was not found", "이 풀, 버전 또는 실행을 찾을 수 없습니다", "لم يُعثر على هذا التجمّع أو الإصدار أو التشغيل"),
  missingText: w("It may be in another workspace, or the link is wrong.", "다른 작업 공간에 있거나 링크가 잘못되었을 수 있습니다.", "ربما يكون في مساحة عمل أخرى، أو أن الرابط غير صحيح."),
  unknownLink: w("The pool link is not valid, so the list is shown.", "풀 링크가 올바르지 않아 목록을 표시합니다.", "رابط التجمّع غير صالح، لذا تُعرض القائمة."),
  back: w("All shared cost pools", "전체 공유 원가 풀", "كل تجمّعات التكلفة المشتركة"),
  poolLabel: w("Shared cost pool", "공유 원가 풀", "تجمّع التكلفة المشتركة"),
  runLabel: w("Run", "실행", "التشغيل"),
  chosenRun: (l: Locale, id: string, state: string) => fill(pick(l, ["No run was named, so the {state} run {id} is shown. Choose another under Allocation preview.", "실행을 지정하지 않아 {state} 상태의 실행을 표시합니다: {id}. 배분 미리보기에서 다른 실행을 고를 수 있습니다.", "لم يُحدَّد تشغيل، لذا يُعرض التشغيل {id} بحالة {state}. اختر غيره ضمن معاينة التوزيع."]), { id: isolate(id), state }),
  noRun: w("This version has no run yet. Runs are started through the shared pool API (shared_pool.run_start) until this screen supports it.", "이 버전에는 아직 실행이 없습니다. 이 화면에서 지원하기 전까지는 공유 원가 풀 API(shared_pool.run_start)로 실행을 시작합니다.", "لا يوجد تشغيل لهذا الإصدار بعد. تُبدأ التشغيلات عبر واجهة تجمّعات التكلفة المشتركة (shared_pool.run_start) إلى أن تدعمه هذه الشاشة."),
  facts: {
    version: w("Version", "버전", "الإصدار"),
    period: w("Period", "기간", "الفترة"),
    total: w("Pool total", "풀 합계", "إجمالي التجمّع"),
    quantum: w("Rounding unit", "반올림 단위", "وحدة التقريب"),
    basis: w("Basis", "배분 기준", "الأساس"),
    capacity: w("Capacity", "용량", "السعة"),
    residualBearer: w("Remainder borne by", "잔액 부담 주체", "يتحمّل الباقي"),
    algorithm: w("Calculation method", "계산 방식", "طريقة الحساب"),
    opener: w("Opened by", "생성자", "فتحه"),
    approver: w("Approved by", "승인자", "اعتمده"),
    approval: w("Approval", "승인", "الاعتماد"),
    purpose: w("Purpose", "목적", "الغرض"),
    starter: w("Started by", "시작한 사람", "بدأه"),
    started: w("Started", "시작 시각", "وقت البدء"),
    changed: w("Last changed", "마지막 변경", "آخر تغيير"),
    chunks: w("Weight chunks staged", "입력된 가중치 묶음", "دفعات الأوزان المُدخلة"),
    targets: w("Targets", "대상", "الأهداف"),
    notKnown: w("Targets without a known weight", "가중치를 알 수 없는 대상", "أهداف بلا وزن معروف"),
    weightSum: w("Sum of weights", "가중치 합계", "مجموع الأوزان"),
    denominator: w("Divided by", "나눈 값", "مقسوم على"),
    hold: w("Held because", "보류 사유", "سبب التعليق"),
    residualRecorded: w("Unallocated recorded at publication", "게시 때 기록된 미배분액", "غير الموزّع المسجّل عند النشر"),
    holdStep: w("Held at step", "보류된 단계", "الخطوة المعلّقة"),
    publisher: w("Published by", "게시한 사람", "نشره"),
    digest: w("Run digest", "실행 다이제스트", "ملخّص التشغيل"),
    supersedes: w("Replaces", "대체 대상", "يستبدل"),
    supersededBy: w("Replaced by", "대체한 실행", "استُبدل بـ"),
    withdrawer: w("Withdrawn by", "철회한 사람", "سحبه"),
    withdrawReason: w("Withdrawal reason", "철회 사유", "سبب السحب"),
  },
  chunksOf: (l: Locale, staged: number, declared: number) => fill(pick(l, ["{staged} of {declared}", "{declared}개 중 {staged}개", "{staged} من {declared}"]), { staged, declared }),
  refLine: (l: Locale, v: number, run: string) => fill(pick(l, ["v{v} · {run}", "v{v} · {run}", "الإصدار {v} · {run}"]), { v, run: isolate(run) }),
  endExclusive: (l: Locale, from: string, to: string) => fill(pick(l, ["{from} to {to} (end not included)", "{from}부터 {to} 전까지", "من {from} إلى {to} (النهاية غير مشمولة)"]), { from, to }),
  none: w("None", "없음", "لا يوجد"),
  youMark: w("(you)", "(나)", "(أنت)"),
  statusReviewTitle: w("Before publication", "게시 전 확인 사항", "قبل النشر"),
  statusTitle: w("Before the shares are calculated", "배분액 계산 전 확인 사항", "قبل احتساب الحصص"),
  statusReady: w("Published. The shares below are fixed and may be used.", "게시되었습니다. 아래 배분액은 고정되어 사용할 수 있습니다.", "منشور. الحصص أدناه ثابتة ويمكن استخدامها."),
  statusReadyTitle: w("Calculation", "계산", "الاحتساب"),
  statusWithdrawn: w("Status", "상태", "الحالة"),
  nextStep: w("Next step:", "다음 단계:", "الخطوة التالية:"),
  residualDiffers: (l: Locale, unallocated: ReactNode) => nodes(pick(l, ["This differs from the conservation's unallocated {unallocated}; do not use these shares.", "합계 검증의 미배분액과 다릅니다: {unallocated}. 이 배분액을 사용하지 마세요.", "يختلف هذا عن غير الموزّع في حفظ الإجمالي {unallocated}؛ لا تستخدم هذه الحصص."]), { unallocated }),
  earlierVersion: w("(earlier version)", "(이전 버전)", "(إصدار سابق)"),
  scoped: (l: Locale, scope: string) => fill(pick(l, ["{scope}:", "{scope}:", "{scope}:"]), { scope }),
  conservationTitle: w("Conservation", "합계 검증", "حفظ الإجمالي"),
  conservationNote: w("Allocated + Unallocated = Total, in the version's currency.", "배분액 + 미배분액 = 합계, 버전 통화 기준입니다.", "المُوزّع + غير الموزّع = الإجمالي، بعملة الإصدار."),
  allocated: w("Allocated", "배분액", "المُوزّع"),
  allocatedNote: w("Shares to staged targets, including targets whose bearer is unattributed.", "입력된 대상에 배분된 금액이며, 부담 주체가 미귀속인 대상도 포함합니다.", "حصص الأهداف المُدخلة، بما فيها الأهداف التي جهة تحمّلها غير مُسندة."),
  unallocated: w("Unallocated", "미배분액", "غير الموزّع"),
  unallocatedNote: (l: Locale, bearer: string) => fill(pick(l, ["Residual shares: unused capacity, rounding, common cost or a recorded settlement. Borne by {bearer}; never billed to an organization.", "잔여 배분액(미사용 용량, 반올림, 공통 원가 또는 기록된 정산)입니다. 부담 주체: {bearer}. 조직에 청구하지 않습니다.", "الحصص المتبقية: سعة غير مستخدمة أو تقريب أو تكلفة مشتركة أو تسوية مسجّلة. يتحمّلها {bearer}؛ ولا تُفوتر لمؤسسة."]), { bearer }),
  total: w("Total", "합계", "الإجمالي"),
  totalNote: w("The amount the version states for the period.", "버전이 이 기간에 대해 정한 금액입니다.", "المبلغ الذي يحدّده الإصدار للفترة."),
  plus: "+",
  equals: "=",
  balanced: w("Balanced: allocated plus unallocated equals the total.", "균형: 배분액과 미배분액의 합이 합계와 같습니다.", "متوازن: المُوزّع مع غير الموزّع يساوي الإجمالي."),
  balancedShort: w("Balanced", "균형", "متوازن"),
  unbalancedShort: w("Not balanced", "불균형", "غير متوازن"),
  unbalancedTitle: w("Not balanced. Do not use these shares; give the pool and run to your administrator.", "불균형입니다. 이 배분액을 사용하지 말고 풀과 실행을 관리자에게 알리세요.", "غير متوازن. لا تستخدم هذه الحصص؛ وأبلغ مسؤولك بالتجمّع والتشغيل."),
  unbalancedParts: (l: Locale, gap: ReactNode) => nodes(pick(l, ["Allocated plus unallocated differs from the total by {gap}.", "배분액과 미배분액의 합이 합계와 {gap}만큼 다릅니다.", "يختلف المُوزّع مع غير الموزّع عن الإجمالي بمقدار {gap}."]), { gap }),
  unbalancedBearers: (l: Locale, sum: ReactNode, total: ReactNode) => nodes(pick(l, ["Bearer amounts add up to {sum}; the total is {total}.", "부담 주체별 금액의 합은 {sum}이고, 합계는 {total}입니다.", "مجموع مبالغ جهات التحمّل {sum}، والإجمالي {total}."]), { sum, total }),
  unbalancedFlag: w("The amounts add up, but the server marked this run as not balanced. Do not use these shares.", "금액의 합은 맞지만 서버가 이 실행을 불균형으로 표시했습니다. 이 배분액을 사용하지 마세요.", "المبالغ متطابقة، لكن الخادم وسم هذا التشغيل بأنه غير متوازن. لا تستخدم هذه الحصص."),
  unbalancedFlagAlso: w("The server also marked this run as not balanced.", "서버도 이 실행을 불균형으로 표시했습니다.", "وسم الخادم هذا التشغيل أيضًا بأنه غير متوازن."),
  serverDisagrees: w("The server reported this run as balanced, but the amounts it sent do not add up.", "서버는 이 실행이 균형이라고 보고했지만 보낸 금액의 합이 맞지 않습니다.", "أبلغ الخادم أن هذا التشغيل متوازن، لكن المبالغ التي أرسلها لا تتطابق."),
  exactLine: (l: Locale, a: string, u: string, t: string) => fill(pick(l, ["Shown at currency precision. Exact: {a} + {u} = {t}.", "통화 단위로 표시했습니다. 정확한 값: {a} + {u} = {t}.", "معروض بدقة العملة. القيم الدقيقة: {a} + {u} = {t}."]), { a: isolate(a), u: isolate(u), t: isolate(t) }),
  notCalculated: w("Not calculated, this is not zero.", "계산되지 않았습니다. 0이 아닙니다.", "غير مُحتسب، وهذا ليس صفرًا."),
  notCalculatedShort: w("Not calculated", "계산 안 됨", "غير مُحتسب"),
  conservationWhy: w("Shares are readable once an internal allocation is sealed or any run is published. Until then allocated and unallocated are not calculated.", "배분액은 내부 비용 배분이 확정되거나 실행이 게시되면 볼 수 있습니다. 그 전까지 배분액과 미배분액은 계산되지 않은 상태입니다.", "تصبح الحصص مقروءة عند ختم توزيع داخلي أو نشر أي تشغيل. حتى ذلك الحين لا يُحتسب المُوزّع ولا غير الموزّع."),
  conservationWithdrawn: w("This run was withdrawn before its shares were readable.", "이 실행은 배분액을 볼 수 있기 전에 철회되었습니다.", "سُحب هذا التشغيل قبل أن تصبح حصصه مقروءة."),
  byBearer: w("Who bears the amount", "금액 부담 주체", "مَن يتحمّل المبلغ"),
  byBearerNote: w("Service provider and unattributed amounts are not billed to an organization.", "서비스 제공자와 미귀속 금액은 조직에 청구하지 않습니다.", "لا تُفوتر مبالغ مزوّد الخدمة وغير المُسند لمؤسسة."),
  colBearer: w("Bearer", "부담 주체", "جهة التحمّل"),
  colAmount: w("Amount", "금액", "المبلغ"),
  notBilled: w("Not billed", "청구 안 함", "لا يُفوتر"),
  runsTitle: w("Runs of this version", "이 버전의 실행", "تشغيلات هذا الإصدار"),
  colRun: w("Run", "실행", "التشغيل"),
  colPurpose: w("Purpose", "목적", "الغرض"),
  colState: w("State", "상태", "الحالة"),
  colCalc: w("Calculation", "계산", "الاحتساب"),
  colConservation: w("Allocated + Unallocated = Total", "배분액 + 미배분액 = 합계", "المُوزّع + غير الموزّع = الإجمالي"),
  shown: w("Shown", "표시 중", "معروض"),
  open: w("Open", "열기", "فتح"),
  runFactsTitle: w("Run details", "실행 정보", "تفاصيل التشغيل"),
  stepsViewTitle: w("Steps of this run", "이 실행의 단계", "خطوات هذا التشغيل"),
  colStep: w("Step", "단계", "الخطوة"),
  colStaged: w("Chunks staged", "입력된 묶음", "الدفعات المُدخلة"),
  colRemainder: w("Remainder", "잔액", "الباقي"),
  settlementsTitle: w("Settlements", "정산", "التسويات"),
  settlementsNote: w("A held run whose weights add up to zero is settled by sending its amount to the service provider or to unattributed. The proposer cannot approve it.", "가중치 합계가 0이라 보류된 실행은 금액을 서비스 제공자나 미귀속으로 보내 정산합니다. 제안자는 승인할 수 없습니다.", "يُسوّى التشغيل المعلّق الذي مجموع أوزانه صفر بإرسال مبلغه إلى مزوّد الخدمة أو إلى غير المُسند. لا يمكن للمقترِح اعتماده."),
  settlementsNone: w("No settlement is proposed or recorded.", "제안되거나 기록된 정산이 없습니다.", "لا توجد تسوية مقترحة أو مسجّلة."),
  colReference: w("Reference", "참조", "المرجع"),
  colDeviation: w("Differs from the version's bearer", "버전의 부담 주체와 다름", "تختلف عن جهة تحمّل الإصدار"),
  colProposer: w("Proposed by", "제안자", "اقترحه"),
  colApprover: w("Approved by", "승인자", "اعتمده"),
  waiting: w("Waiting for approval", "승인 대기", "بانتظار الاعتماد"),
  yes: w("Yes", "예", "نعم"),
  no: w("No", "아니요", "لا"),
  sharesTitle: w("Shares per target", "대상별 배분액", "الحصص لكل هدف"),
  sharesNote: w("Each staged target's share. The unallocated remainder is listed as its own row and is never hidden.", "입력된 대상별 배분액입니다. 미배분 잔액은 별도 행으로 표시하며 숨기지 않습니다.", "حصة كل هدف مُدخل. يُدرج الباقي غير الموزّع في صفه الخاص ولا يُخفى أبدًا."),
  sharesNone: w("No shares, because the run is not calculated.", "실행이 계산되지 않아 배분액이 없습니다.", "لا حصص، لأن التشغيل غير مُحتسب."),
  colTarget: w("Target", "대상", "الهدف"),
  colWeight: w("Weight", "가중치", "الوزن"),
  remainderRow: (l: Locale, reason: string) => reason ? fill(pick(l, ["Unallocated remainder ({reason})", "미배분 잔액({reason})", "الباقي غير الموزّع ({reason})"]), { reason }) : pick(l, ["Unallocated remainder", "미배분 잔액", "الباقي غير الموزّع"]),
  totalsTitle: w("Total per target", "대상별 합계", "الإجمالي لكل هدف"),
  totalsNote: w("Recorded at publication, across all steps.", "게시할 때 모든 단계를 합해 기록됩니다.", "يُسجَّل عند النشر، عبر كل الخطوات."),
  totalsNone: w("Totals are recorded when the run is published.", "합계는 실행을 게시할 때 기록됩니다.", "تُسجَّل الإجماليات عند نشر التشغيل."),
  usesTitle: w("Where shares are used", "배분액 사용처", "أين تُستخدم الحصص"),
  usesNote: w("Read-only. Charges and cost of sale take shares; taking and releasing them is not done on this screen.", "읽기 전용입니다. 청구와 매출 원가가 배분액을 사용하며, 사용과 해제는 이 화면에서 하지 않습니다.", "للقراءة فقط. تأخذ الرسوم وتكلفة المبيعات الحصص؛ ولا يتم أخذها أو إطلاقها في هذه الشاشة."),
  usesNone: w("No share of this run is used.", "이 실행의 배분액은 사용되지 않았습니다.", "لم تُستخدم أي حصة من هذا التشغيل."),
  usesNotYet: w("Shares are used only after publication.", "배분액은 게시한 뒤에만 사용됩니다.", "لا تُستخدم الحصص إلا بعد النشر."),
  colConsumer: w("Used by", "사용처", "المستخدِم"),
  colActor: w("By", "처리자", "بواسطة"),
  colTaken: w("Taken", "사용 시각", "وقت الأخذ"),
  reviewTitle: w("Review", "검토", "المراجعة"),
  reviewNotChargeback: w("Only internal allocations require review. Cost reports and simulations are published without review.", "내부 비용 배분만 검토합니다. 비용 보고와 시뮬레이션 실행은 검토 없이 게시합니다.", "لا يُراجَع إلا التوزيع الداخلي. تُنشر تشغيلات عرض التكاليف والمحاكاة دون مراجعة."),
  reviewNotYet: w("The internal allocation is not sealed yet, so there is nothing to review.", "내부 비용 배분이 아직 확정되지 않아 검토할 내용이 없습니다.", "لم يُختم التوزيع الداخلي بعد، لذا لا شيء للمراجعة."),
  reviewNone: w("Not reviewed yet.", "아직 검토하지 않았습니다.", "لم تتم المراجعة بعد."),
  reviewedBy: w("Reviewed by", "검토자", "راجعه"),
  reviewDigest: w("Digest to publish", "게시할 다이제스트", "الملخّص المطلوب نشره"),
  comparedWith: (l: Locale, ref: ReactNode) => nodes(pick(l, ["Compared with the published internal allocation {ref} for the same period. Publishing replaces it.", "같은 기간에 게시된 내부 비용 배분 {ref}와 비교했습니다. 게시하면 그것을 대체합니다.", "مقارنة بالتوزيع الداخلي المنشور {ref} للفترة نفسها. النشر يستبدله."]), { ref }),
  comparedNone: w("No internal allocation is published for this period, so each target's amount is new.", "이 기간에 게시된 내부 비용 배분이 없어 대상별 금액이 모두 새로 생깁니다.", "لا يوجد توزيع داخلي منشور لهذه الفترة، لذا مبلغ كل هدف جديد."),
  differencesTitle: w("Differences per target", "대상별 차이", "الفروق لكل هدف"),
  colThisRun: w("This run", "이 실행", "هذا التشغيل"),
  colPublished: w("Published internal allocation", "게시된 내부 비용 배분", "التوزيع الداخلي المنشور"),
  colDifference: w("Difference", "차이", "الفرق"),
  notInRun: w("Not in this run", "이 실행에 없음", "ليس في هذا التشغيل"),
  notInPublished: w("Not in the published internal allocation", "게시본에 없음", "ليس في المنشور"),
  publicationTitle: w("Publication", "게시", "النشر"),
  publishedBy: (l: Locale, who: ReactNode) => nodes(pick(l, ["Published by {who}. The shares are fixed.", "게시자: {who}. 배분액이 고정되었습니다.", "نشره {who}. الحصص ثابتة."]), { who }),
  notPublished: w("Not published. Shares of an unpublished run are not used.", "게시되지 않았습니다. 게시되지 않은 실행의 배분액은 사용하지 않습니다.", "غير منشور. لا تُستخدم حصص تشغيل غير منشور."),
  versionTitle: w("Version and basis", "버전과 배분 기준", "الإصدار والأساس"),
  stepsTitle: w("Steps", "단계", "الخطوات"),
  stepsNote: w("A stepped version divides the amount step by step. It is never approved and serves simulation only.", "단계형 버전은 금액을 단계별로 나눕니다. 승인되지 않으며 시뮬레이션 전용입니다.", "يقسّم الإصدار المتدرّج المبلغ خطوة بخطوة. لا يُعتمد أبدًا وهو للمحاكاة فقط."),
  colRule: w("Rule", "규칙", "القاعدة"),
  historyTitle: w("Version history", "버전 이력", "سجل الإصدارات"),
  colVersion: w("Version", "버전", "الإصدار"),
  colPeriod: w("Period", "기간", "الفترة"),
  colTotal: w("Pool total", "풀 합계", "إجمالي التجمّع"),
  actionsTitle: w("Actions", "작업", "الإجراءات"),
  versionRule: (l: Locale, opener: string) => fill(pick(l, [
    "Four-eyes rule for the version: its approval is recorded by an administrator other than the opener ({opener}).",
    "버전의 4-eyes 원칙: 승인은 생성자({opener})가 아닌 관리자가 기록합니다.",
    "قاعدة الأعين الأربع للإصدار: يسجّل اعتماده مسؤولٌ غير من فتحه ({opener}).",
  ]), { opener }),
  runRule: (l: Locale, opener: string, starter: string, proposers: string) => fill(pick(l, proposers ? [
    "Four-eyes rule for the internal allocation, so that no one releases shares they prepared: review and publication are done by an administrator who did not open the version ({opener}), start the run ({starter}), stage a weight chunk or propose a settlement ({proposers}).",
    "직접 준비한 배분액을 스스로 내보내지 않도록 내부 비용 배분에 4-eyes 원칙을 적용합니다. 검토와 게시는 버전 생성자({opener}), 실행 시작자({starter}), 가중치 묶음 입력자, 정산 제안자({proposers})가 아닌 관리자가 합니다.",
    "قاعدة الأعين الأربع للتوزيع الداخلي، كي لا يُطلق أحد حصصًا أعدّها: يقوم بالمراجعة والنشر مسؤولٌ لم يفتح الإصدار ({opener}) ولم يبدأ التشغيل ({starter}) ولم يُدخل دفعة أوزان ولم يقترح تسوية ({proposers}).",
  ] : [
    "Four-eyes rule for the internal allocation, so that no one releases shares they prepared: review and publication are done by an administrator who did not open the version ({opener}), start the run ({starter}) or stage a weight chunk.",
    "직접 준비한 배분액을 스스로 내보내지 않도록 내부 비용 배분에 4-eyes 원칙을 적용합니다. 검토와 게시는 버전 생성자({opener}), 실행 시작자({starter}), 가중치 묶음 입력자가 아닌 관리자가 합니다.",
    "قاعدة الأعين الأربع للتوزيع الداخلي، كي لا يُطلق أحد حصصًا أعدّها: يقوم بالمراجعة والنشر مسؤولٌ لم يفتح الإصدار ({opener}) ولم يبدأ التشغيل ({starter}) ولم يُدخل دفعة أوزان.",
  ]), { opener, starter, proposers }),
  stagersUnseen: w("This screen cannot see who staged weight chunks; the server checks that as well and refuses a stager.", "이 화면은 가중치 묶음을 입력한 사람을 볼 수 없습니다. 서버가 이를 함께 확인해 입력한 사람을 거부합니다.", "لا ترى هذه الشاشة من أدخل دفعات الأوزان؛ يتحقق الخادم من ذلك أيضًا ويرفض من أدخلها."),
  settleRule: (l: Locale, proposer: string, mine: boolean) => fill(pick(l, mine ? ["Settlement proposed by {proposer}. It needs approval by another administrator; you cannot approve it.", "정산 제안자: {proposer}. 다른 관리자의 승인이 필요하며, 내가 승인할 수 없습니다.", "اقترح التسوية: {proposer}. تحتاج إلى اعتماد مسؤول آخر؛ ولا يمكنك اعتمادها."] : ["Settlement proposed by {proposer}. It needs approval by an administrator other than the proposer.", "정산 제안자: {proposer}. 제안자가 아닌 관리자가 승인합니다.", "اقترح التسوية: {proposer}. يعتمدها مسؤول غير المقترح."]), { proposer }),
  youMayRun: w("You did not open the version, start the run or propose a settlement, so you may review and publish it unless you staged a weight chunk.", "버전 생성자가 아니고 실행을 시작하거나 정산을 제안하지 않았으므로, 가중치 묶음을 입력하지 않았다면 검토하고 게시할 수 있습니다.", "لم تفتح الإصدار ولم تبدأ التشغيل ولم تقترح تسوية، لذا يمكنك مراجعته ونشره ما لم تكن قد أدخلت دفعة أوزان."),
  youMayVersion: w("You did not open this version, so you may record its approval.", "이 버전의 생성자가 아니므로 승인을 기록할 수 있습니다.", "لم تفتح هذا الإصدار، لذا يمكنك تسجيل اعتماده."),
  simulationOnly: w("This version is stepped and serves simulation only, so it is never approved.", "이 버전은 단계형이라 시뮬레이션 전용이며 승인되지 않습니다.", "هذا الإصدار متدرّج وللمحاكاة فقط، لذا لا يُعتمد أبدًا."),
  approvedState: (l: Locale, who: string) => fill(pick(l, ["Version approved by {who}.", "버전 승인자: {who}.", "اعتُمد الإصدار بواسطة {who}."]), { who }),
  person: (l: Locale, id: string, viewer: string) => isolate(id) + (id && id === viewer ? " " + pick(l, ["(you)", "(나)", "(أنت)"]) : ""),
  runWithdrawnState: w("This run is withdrawn. No action is available for it.", "이 실행은 철회되었습니다. 할 수 있는 작업이 없습니다.", "هذا التشغيل مسحوب. لا يتوفر أي إجراء له."),
  runPublishedState: w("This run is published. Withdrawing it stops the use of its shares and cannot be undone.", "이 실행은 게시되었습니다. 철회하면 배분액 사용이 중단되며 되돌릴 수 없습니다.", "هذا التشغيل منشور. سحبه يوقف استخدام حصصه ولا يمكن التراجع عنه."),
  runAuthoring: w("Staging, sealing and proposing a settlement are done through the shared pool API until this screen supports them.", "가중치 입력, 확정, 정산 제안은 이 화면에서 지원하기 전까지 공유 원가 풀 API로 처리합니다.", "يتم الإدخال والختم واقتراح التسوية عبر واجهة تجمّعات التكلفة المشتركة إلى أن تدعمها هذه الشاشة."),
  reload: w("Reload the pool", "풀 다시 불러오기", "إعادة تحميل التجمّع"),
  approve: w("Record version approval", "버전 승인 기록", "تسجيل اعتماد الإصدار"),
  review: w("Review internal allocation", "내부 비용 배분 검토", "مراجعة التوزيع الداخلي"),
  publish: w("Publish run", "실행 게시", "نشر التشغيل"),
  settle: w("Approve settlement", "정산 승인", "اعتماد التسوية"),
  withdraw: w("Withdraw run", "실행 철회", "سحب التشغيل"),
  approveNote: w("You record the approval as yourself. The server refuses it if you opened this version. Runs for internal cost allocation and cost reporting can then use it.", "본인 이름으로 승인을 기록합니다. 이 버전의 생성자라면 서버가 거부합니다. 이후 내부 비용 배분과 비용 보고 실행에 쓸 수 있습니다.", "تسجّل الاعتماد باسمك. يرفضه الخادم إن كنت فتحت هذا الإصدار. بعدها يمكن لعمليات احتساب التكاليف الداخلية وعرض التكاليف استخدامه."),
  reviewNote: w("You review the sealed shares as yourself. The server records the run digest; publication must name that digest.", "본인 이름으로 확정된 배분액을 검토합니다. 서버가 실행 다이제스트를 기록하며, 게시할 때 그 다이제스트를 지정해야 합니다.", "تراجع الحصص المختومة باسمك. يسجّل الخادم ملخّص التشغيل؛ ويجب أن يذكر النشر ذلك الملخّص."),
  publishNote: w("You publish as yourself. The shares become fixed and may be used by charges. For an internal allocation the reviewed digest is sent, and an internal allocation already published for the same period is replaced.", "본인 이름으로 게시합니다. 배분액이 고정되어 청구에 쓰일 수 있습니다. 내부 비용 배분은 검토한 다이제스트를 보내며, 같은 기간에 이미 게시된 내부 비용 배분을 대체합니다.", "تنشر باسمك. تصبح الحصص ثابتة ويمكن أن تستخدمها الرسوم. للتوزيع الداخلي يُرسل الملخّص المُراجَع، ويُستبدل أي توزيع داخلي منشور للفترة نفسها."),
  settleNote: w("You approve the proposed settlement as yourself. The server refuses it if you proposed it. The run is recalculated with the settlement.", "본인 이름으로 제안된 정산을 승인합니다. 직접 제안했다면 서버가 거부합니다. 실행은 정산을 반영해 다시 계산됩니다.", "تعتمد التسوية المقترحة باسمك. يرفضها الخادم إن كنت من اقترحها. يُعاد احتساب التشغيل مع التسوية."),
  withdrawNote: w("Withdrawing stops this run from being used. It is kept for the record and cannot be undone.", "철회하면 이 실행은 더 이상 사용되지 않습니다. 기록으로 남으며 되돌릴 수 없습니다.", "السحب يوقف استخدام هذا التشغيل. يُحتفظ به للسجل ولا يمكن التراجع عنه."),
  refused: w("The server refused this action", "서버가 이 작업을 거부했습니다", "رفض الخادم هذا الإجراء"),
  approvedDone: w("Version approval recorded.", "버전 승인을 기록했습니다.", "سُجّل اعتماد الإصدار."),
  reviewedDone: (l: Locale, digest: string) => fill(pick(l, ["Review recorded. Publication will name digest {digest}.", "검토를 기록했습니다. 게시할 때 지정할 다이제스트: {digest}.", "سُجّلت المراجعة. سيذكر النشر الملخّص {digest}."]), { digest: isolate(digest) }),
  publishedDone: w("Run published. Its shares are fixed.", "실행을 게시했습니다. 배분액이 고정되었습니다.", "نُشر التشغيل. حصصه ثابتة."),
  settledDone: w("Settlement approved.", "정산을 승인했습니다.", "اعتُمدت التسوية."),
  withdrawnDone: w("Run withdrawn.", "실행을 철회했습니다.", "سُحب التشغيل."),
  reason: w("Reason for withdrawal", "철회 사유", "سبب السحب"),
};
