import type { Locale } from "../../../../shared/types";
import { text as t } from "../../../../shared/copy";
import type { FxCommandId } from "../../../../service/admin";
import type { Group, Problem, Refusal, Right } from "./command-model";

type W = [string, string, string];
const say = (l: Locale, w: W) => t(l, w[0], w[1], w[2]);

const actions: Record<string, W> = {
  observation_record: ["Record a rate revision", "환율 개정 기록", "تسجيل مراجعة سعر"],
  observation_approve: ["Approve this rate revision", "이 환율 개정 승인", "اعتماد مراجعة السعر هذه"],
  observation_void: ["Void this rate revision", "이 환율 개정 무효화", "إلغاء مراجعة السعر هذه"],
  void_approve: ["Approve the void", "무효화 승인", "اعتماد الإلغاء"],
  calendar_record: ["Record a calendar revision", "달력 개정 기록", "تسجيل مراجعة تقويم"],
  calendar_approve: ["Approve this calendar revision", "이 달력 개정 승인", "اعتماد مراجعة التقويم هذه"],
  policy_record: ["Record a policy version", "정책 버전 기록", "تسجيل إصدار سياسة"],
  policy_request_approval: ["Request approval", "승인 요청", "طلب الاعتماد"],
  policy_approve: ["Approve this version", "이 버전 승인", "اعتماد هذا الإصدار"],
  policy_reject: ["Reject this version", "이 버전 반려", "رفض هذا الإصدار"],
  policy_activate: ["Activate this version", "이 버전 활성화", "تفعيل هذا الإصدار"],
  policy_withdraw: ["Withdraw this version", "이 버전 철회", "سحب هذا الإصدار"],
  snapshot_prepare: ["Prepare a rate snapshot", "환율 스냅샷 준비", "إعداد لقطة أسعار"],
  snapshot_check: ["Check against current rates", "현재 환율과 대조", "المقارنة بالأسعار الحالية"],
  snapshot_request_approval: ["Request approval", "승인 요청", "طلب الاعتماد"],
  snapshot_approve: ["Approve this snapshot", "이 스냅샷 승인", "اعتماد هذه اللقطة"],
  snapshot_reject: ["Reject this snapshot", "이 스냅샷 반려", "رفض هذه اللقطة"],
  snapshot_release: ["Release for billing", "청구용 배포", "الإصدار للفوترة"],
  snapshot_withdraw: ["Withdraw this snapshot", "이 스냅샷 철회", "سحب هذه اللقطة"],
  posting_record: ["Record the posting intent", "전기 의도 기록", "تسجيل قصد القيد"],
  feed_configure: ["Set the rate feed", "환율 수집 설정", "ضبط جلب الأسعار"],
  feed_run: ["Fetch rates now", "지금 환율 수집", "جلب الأسعار الآن"],
  quanta_set: ["Change amount rounding increments", "금액 처리 단위 변경", "تغيير وحدات تقريب المبالغ"],
  offset_set: ["Change the rate date time zone", "기준일 시간대 변경", "تغيير المنطقة الزمنية لتاريخ السعر"],
};

const rights: Record<Right, W> = {
  maintain_fx_rates: ["Maintain FX rates", "환율 관리", "إدارة أسعار الصرف"],
  approve_fx_rates: ["Approve FX rates", "환율 승인", "اعتماد أسعار الصرف"],
  author_fx_policies: ["Author FX policies", "환율 정책 작성", "تأليف سياسات الصرف"],
  approve_fx_changes: ["Approve FX changes", "환율 변경 승인", "اعتماد تغييرات الصرف"],
  activate_fx: ["Activate FX", "환율 적용 활성화", "تفعيل الصرف"],
  administer_installation: ["Administer the installation", "설치 관리", "إدارة التثبيت"],
};

const prerequisite: Record<Group, W> = {
  rate: ["Refused: the value deviates too far from the reference rate, a limit was reached, or this revision is not recorded. Compare it with the Deviation check column, then record a corrected revision with its evidence.", "거부됨: 값이 기준 환율과 너무 다르거나, 한도에 도달했거나, 이 개정이 기록되지 않았습니다. 편차 확인 열과 비교한 뒤 근거와 함께 수정 개정을 기록하세요.", "رُفض: القيمة تبتعد كثيرًا عن السعر المرجعي، أو بلغ حدًّا، أو هذه المراجعة غير مسجّلة. قارنها بعمود فحص الانحراف ثم سجّل مراجعة مصحّحة مع دليلها."],
  calendar: ["Refused: the calendar revision cannot be accepted as entered. Check the period, weekend days and holidays, then record the next revision.", "거부됨: 입력한 달력 개정을 받아들일 수 없습니다. 기간, 주말 요일, 휴일을 확인한 뒤 다음 개정을 기록하세요.", "رُفض: لا يمكن قبول مراجعة التقويم كما أُدخلت. تحقّق من الفترة وأيام العطلة الأسبوعية والعطلات ثم سجّل المراجعة التالية."],
  policy: ["Refused: approval is not recorded yet, the requester no longer holds Author FX policies, or no approval rule is set for FX changes. Ask a second person to approve first; if it was approved, ask the requester to request approval again.", "거부됨: 아직 승인이 기록되지 않았거나, 요청자에게 환율 정책 작성 권한이 더 이상 없거나, 환율 변경 승인 규칙이 설정되지 않았습니다. 먼저 다른 사람에게 승인을 받으세요. 이미 승인되었다면 요청자에게 승인을 다시 요청하게 하세요.", "رُفض: لم يُسجَّل الاعتماد بعد، أو لم يعد مقدّم الطلب يملك صلاحية تأليف سياسات الصرف، أو لا توجد قاعدة اعتماد لتغييرات الصرف. اطلب من شخص ثانٍ الاعتماد أولًا؛ وإن اعتُمد فاطلب من مقدّم الطلب طلب الاعتماد مجددًا."],
  snapshot: ["Refused: approval is not recorded yet, the snapshot mixes purposes or target currencies, it uses fetched rates nobody approved, or the journal has no room. Open the entries and Status and settings, fix the cause, then prepare a new snapshot.", "거부됨: 아직 승인이 기록되지 않았거나, 스냅샷에 용도나 대상 통화가 섞여 있거나, 승인되지 않은 수집 환율을 쓰거나, 저널 공간이 부족합니다. 항목과 상태·설정을 확인해 원인을 해결한 뒤 새 스냅샷을 준비하세요.", "رُفض: لم يُسجَّل الاعتماد بعد، أو تخلط اللقطة الأغراض أو العملات الهدف، أو تستخدم أسعارًا مجلوبة لم يعتمدها أحد، أو لا مساحة في السجل. افتح البنود والحالة والإعدادات وعالج السبب ثم أعدّ لقطة جديدة."],
  feed: ["Refused: no rate provider is configured for this installation, so a fetch cannot run. Record rates by hand under Exchange rates.", "거부됨: 이 설치에는 환율 제공기관이 설정되지 않아 수집을 실행할 수 없습니다. 환율 화면에서 직접 기록하세요.", "رُفض: لا يوجد مزوّد أسعار مضبوط لهذا التثبيت، لذا لا يمكن تشغيل الجلب. سجّل الأسعار يدويًا في أسعار الصرف."],
  settings: ["Refused: the setting cannot change now. Check Status and settings, then try again.", "거부됨: 지금은 설정을 바꿀 수 없습니다. 상태·설정을 확인한 뒤 다시 시도하세요.", "رُفض: لا يمكن تغيير الإعداد الآن. تحقّق من الحالة والإعدادات ثم أعد المحاولة."],
};

const self: Record<Group, W> = {
  rate: ["You recorded or voided this revision, so another person with Approve FX rates must approve it. Ask a colleague to open this rate.", "이 개정을 기록하거나 무효화한 사람은 승인할 수 없습니다. 환율 승인 권한이 있는 다른 사람에게 이 환율을 열어 달라고 요청하세요.", "أنت من سجّل هذه المراجعة أو ألغاها، لذا يجب أن يعتمدها شخص آخر يملك اعتماد أسعار الصرف. اطلب من زميل فتح هذا السعر."],
  calendar: ["You recorded this calendar revision, so another person with Approve FX rates must approve it.", "달력 개정을 기록한 사람은 승인할 수 없습니다. 환율 승인 권한이 있는 다른 사람이 승인해야 합니다.", "أنت من سجّل مراجعة التقويم هذه، لذا يجب أن يعتمدها شخص آخر يملك اعتماد أسعار الصرف."],
  policy: ["You authored or requested this, so a second person must approve it and someone other than you must activate it.", "작성자나 요청자는 승인할 수 없습니다. 다른 사람이 승인하고, 작성자·요청자가 아닌 사람이 활성화해야 합니다.", "أنت من ألّف هذا أو طلبه، لذا يجب أن يعتمده شخص ثانٍ وأن يفعّله شخص غيرك."],
  snapshot: ["You prepared or requested this snapshot, so a second person must approve it and someone other than you must release it.", "준비자나 요청자는 승인할 수 없습니다. 다른 사람이 승인하고, 준비자·요청자가 아닌 사람이 배포해야 합니다.", "أنت من أعدّ هذه اللقطة أو طلبها، لذا يجب أن يعتمدها شخص ثانٍ وأن يصدرها شخص غيرك."],
  feed: ["Another person with the same right must do this.", "같은 권한이 있는 다른 사람이 해야 합니다.", "يجب أن يقوم بذلك شخص آخر يملك الصلاحية نفسها."],
  settings: ["Another person with the same right must do this.", "같은 권한이 있는 다른 사람이 해야 합니다.", "يجب أن يقوم بذلك شخص آخر يملك الصلاحية نفسها."],
};

const plain: Record<Exclude<Refusal, "self" | "prerequisite" | "denied" | "unknown">, W> = {
  stale: ["The record changed after you opened it, so the approval no longer matches. Close this form, reopen the record and check the new values; the requester asks for approval again.", "열어 본 뒤 기록이 바뀌어 승인 대상이 더 이상 일치하지 않습니다. 이 양식을 닫고 기록을 다시 열어 새 값을 확인하세요. 요청자가 승인을 다시 요청해야 합니다.", "تغيّر السجل بعد فتحه، فلم يعد الاعتماد مطابقًا. أغلق النموذج وأعد فتح السجل وتحقّق من القيم الجديدة؛ ويطلب مقدّم الطلب الاعتماد مجددًا."],
  conflict: ["This number is already used with other values, or the records changed while you worked. Reopen the record, take the next revision or version number and send again.", "이 번호가 다른 값으로 이미 쓰였거나 작업 중에 기록이 바뀌었습니다. 기록을 다시 열어 다음 개정·버전 번호로 다시 보내세요.", "هذا الرقم مستخدم بقيم أخرى، أو تغيّرت السجلات أثناء عملك. أعد فتح السجل وخذ رقم المراجعة أو الإصدار التالي وأرسل مجددًا."],
  stage: ["This record is not in a state that allows this action: it may be released, withdrawn, already decided, or another person's request is open. Reopen it to see its state.", "이 기록은 현재 상태에서 이 작업을 할 수 없습니다. 이미 배포·철회·결정되었거나 다른 사람의 요청이 열려 있을 수 있습니다. 다시 열어 상태를 확인하세요.", "حالة هذا السجل لا تسمح بهذا الإجراء: ربما أُصدر أو سُحب أو حُسم، أو يوجد طلب مفتوح لشخص آخر. أعد فتحه لمعرفة حالته."],
  invalid: ["Refused: check the values you entered against the hints under each field.", "거부됨: 각 항목 아래 안내에 맞게 입력값을 확인하세요.", "رُفض: تحقّق من القيم المدخلة وفق التلميحات تحت كل حقل."],
  capability: ["Release is turned off here: the rate provider is off or the owner's rate decisions are still pending. Billing and accounting rates cannot be released until the owner names them. See Status and settings.", "여기서는 배포가 꺼져 있습니다. 환율 제공기관이 꺼져 있거나 소유자의 환율 결정이 아직 대기 중입니다. 소유자가 정하기 전에는 청구·회계 환율을 배포할 수 없습니다. 상태·설정을 확인하세요.", "الإصدار متوقف هنا: مزوّد الأسعار متوقف أو قرارات المالك بشأن الأسعار ما زالت معلّقة. لا يمكن إصدار أسعار الفوترة والمحاسبة حتى يحددها المالك. راجع الحالة والإعدادات."],
  limit: ["A limit was reached. Send fewer items, or ask an installation administrator to review the limit.", "한도에 도달했습니다. 항목 수를 줄이거나 설치 관리자에게 한도 검토를 요청하세요.", "بُلغ حدّ. أرسل عناصر أقل، أو اطلب من مسؤول التثبيت مراجعة الحد."],
  missing: ["The record was not found in this workspace. Close this form and reopen the list.", "이 작업 공간에서 기록을 찾지 못했습니다. 양식을 닫고 목록을 다시 여세요.", "لم يُعثر على السجل في مساحة العمل هذه. أغلق النموذج وأعد فتح القائمة."],
  busy: ["FX records are stopped or unavailable. Check Status and settings, then try again.", "환율 기록이 중지되었거나 사용할 수 없습니다. 상태·설정을 확인한 뒤 다시 시도하세요.", "سجلات الصرف متوقفة أو غير متاحة. تحقّق من الحالة والإعدادات ثم أعد المحاولة."],
  limited: ["Too many requests. Wait a moment and send again; the same request is reused.", "요청이 너무 많습니다. 잠시 후 다시 보내세요. 같은 요청을 재사용합니다.", "طلبات كثيرة جدًا. انتظر قليلًا وأرسل مجددًا؛ يُعاد استخدام الطلب نفسه."],
};

const problems: Record<Exclude<Problem, "">, W> = {
  date: ["Use a date as YYYY-MM-DD.", "날짜는 YYYY-MM-DD 형식으로 입력하세요.", "استخدم تاريخًا بصيغة YYYY-MM-DD."],
  currency: ["Use a three-letter currency code in capitals, such as USD.", "USD처럼 대문자 세 글자 통화 코드를 입력하세요.", "استخدم رمز عملة من ثلاثة أحرف كبيرة مثل USD."],
  same: ["The two currencies must differ.", "두 통화는 서로 달라야 합니다.", "يجب أن تختلف العملتان."],
  positive: ["Use a positive decimal number with a dot, such as 1350.25.", "1350.25처럼 점을 쓴 양의 소수를 입력하세요.", "استخدم عددًا عشريًا موجبًا بنقطة مثل 1350.25."],
  share: ["Use a decimal of zero or more, such as 0.005.", "0.005처럼 0 이상의 소수를 입력하세요.", "استخدم عددًا عشريًا صفرًا أو أكثر مثل 0.005."],
  accounting: ["An accounting rate has no spread and no fee. Enter 0.", "회계 환율에는 스프레드와 수수료가 없습니다. 0을 입력하세요.", "سعر المحاسبة بلا هامش ولا رسوم. أدخل 0."],
  unit: ["Choose 1, 10, 100, 1000 or 10000.", "1, 10, 100, 1000, 10000 중에서 고르세요.", "اختر 1 أو 10 أو 100 أو 1000 أو 10000."],
  quantum: ["Choose 1, 0.1, 0.01, 0.001 or 0.0001.", "1, 0.1, 0.01, 0.001, 0.0001 중에서 고르세요.", "اختر 1 أو 0.1 أو 0.01 أو 0.001 أو 0.0001."],
  whole: ["Use a whole number from 1.", "1 이상의 정수를 입력하세요.", "استخدم عددًا صحيحًا من 1."],
  scale: ["Use a whole number from 0 to 8.", "0부터 8까지의 정수를 입력하세요.", "استخدم عددًا صحيحًا من 0 إلى 8."],
  weekend: ["List weekday numbers 0 to 6 separated by commas; 0 is Sunday.", "0~6 요일 번호를 쉼표로 구분해 입력하세요. 0은 일요일입니다.", "اذكر أرقام الأيام من 0 إلى 6 مفصولة بفواصل؛ 0 هو الأحد."],
  holidays: ["List dates as YYYY-MM-DD separated by commas.", "날짜를 YYYY-MM-DD 형식으로 쉼표로 구분해 입력하세요.", "اذكر التواريخ بصيغة YYYY-MM-DD مفصولة بفواصل."],
  needs: ["Each request is purpose,from,to,customer,contract,date; separate requests with a semicolon.", "각 요청은 용도,원 통화,대상 통화,고객,계약,날짜이며 요청끼리는 세미콜론으로 구분합니다.", "كل طلب هو الغرض,من,إلى,العميل,العقد,التاريخ؛ افصل الطلبات بفاصلة منقوطة."],
  pairs: ["List pairs as BASE/QUOTE separated by commas, such as USD/KRW.", "USD/KRW처럼 기준/상대 통화쌍을 쉼표로 구분해 입력하세요.", "اذكر الأزواج بصيغة الأساس/المقابل مفصولة بفواصل مثل USD/KRW."],
  quanta: ["List CODE:increment separated by commas, such as USD:0.01,KRW:1; each code once.", "USD:0.01,KRW:1처럼 통화:단위를 쉼표로 구분해 입력하세요. 통화마다 한 번만 씁니다.", "اذكر الرمز:الوحدة مفصولة بفواصل مثل USD:0.01,KRW:1؛ كل رمز مرة واحدة."],
  offset: ["Use minutes from -720 to 840, such as 540 for UTC+9.", "-720~840 사이의 분을 입력하세요. UTC+9는 540입니다.", "استخدم دقائق من ‎-720 إلى 840، مثل 540 لـ UTC+9."],
};

const requestStates: Record<string, W> = {
  pending: ["Waiting for a second person", "다른 사람의 승인 대기", "بانتظار شخص ثانٍ"],
  withdrawn: ["Withdrawn; request approval again", "철회됨, 다시 승인 요청", "مسحوب؛ اطلب الاعتماد مجددًا"],
  superseded: ["Replaced by a newer request", "새 요청으로 대체됨", "استُبدل بطلب أحدث"],
  confirmed: ["Approved and carried out", "승인 후 실행됨", "اعتُمد ونُفّذ"],
  not_found: ["No longer held after a restart; request approval again", "재시작 뒤 더 이상 보관되지 않음, 다시 승인 요청", "لم يعد محفوظًا بعد إعادة التشغيل؛ اطلب الاعتماد مجددًا"],
  unavailable: ["Approval state unavailable: this server runs without an approvals store. Check Status and settings.", "승인 상태를 알 수 없음: 이 서버는 승인 저장소 없이 실행 중입니다. 상태·설정을 확인하세요.", "حالة الاعتماد غير متاحة: يعمل هذا الخادم دون مخزن للاعتمادات. راجع الحالة والإعدادات."],
};

const policyRequestStates: Record<string, W> = {
  approved: ["Approved; ready to activate", "승인됨, 활성화 가능", "معتمد؛ جاهز للتفعيل"],
  rejected: ["Rejected. You can request approval again for this same version, or record a corrected version and request approval for it.", "반려됨. 같은 버전으로 다시 승인을 요청하거나, 수정한 버전을 기록한 뒤 그 버전의 승인을 요청할 수 있습니다.", "مرفوض. يمكنك طلب الاعتماد مجددًا لهذا الإصدار نفسه، أو تسجيل إصدار مصحّح وطلب اعتماده."],
};

const snapshotRequestStates: Record<string, W> = {
  approved: ["Approved; ready to release", "승인됨, 배포 가능", "معتمد؛ جاهز للإصدار"],
  rejected: ["Rejected. You can request approval again for this same snapshot, or prepare a corrected snapshot and request approval for it.", "반려됨. 같은 스냅샷으로 다시 승인을 요청하거나, 수정한 스냅샷을 준비한 뒤 그 스냅샷의 승인을 요청할 수 있습니다.", "مرفوض. يمكنك طلب الاعتماد مجددًا لهذه اللقطة نفسها، أو إعداد لقطة مصحّحة وطلب اعتمادها."],
};

const shortRequestStates: Record<string, W> = {
  pending: ["Approval requested", "승인 요청됨", "طُلب الاعتماد"],
  approved: ["Approved", "승인됨", "معتمد"],
  rejected: ["Rejected", "반려됨", "مرفوض"],
  withdrawn: ["Request withdrawn", "요청 철회됨", "سُحب الطلب"],
  superseded: ["Request replaced", "요청 대체됨", "استُبدل الطلب"],
  confirmed: ["Approved and carried out", "승인 후 실행됨", "اعتُمد ونُفّذ"],
  not_found: ["Request lost at restart", "재시작으로 요청 유실", "فُقد الطلب عند إعادة التشغيل"],
  unavailable: ["Approval state unavailable", "승인 상태 알 수 없음", "حالة الاعتماد غير متاحة"],
};

export const c = {
  action: (l: Locale, cmd: FxCommandId) => say(l, actions[cmd.slice(3)] ?? [cmd, cmd, cmd]),
  right: (l: Locale, r: Right) => say(l, rights[r]),
  refusal: (l: Locale, r: Refusal, g: Group, right: string) =>
    r === "unknown" ? "" : r === "prerequisite" ? say(l, prerequisite[g]) : r === "self" ? say(l, self[g])
      : r === "denied" ? t(l, `You do not hold ${right} for this workspace. Ask an installation administrator to grant it, or ask a colleague who holds it.`, `이 작업 공간에서 '${right}' 권한이 없습니다. 설치 관리자에게 권한을 요청하거나 권한이 있는 동료에게 부탁하세요.`, `لا تملك صلاحية ${right} في مساحة العمل هذه. اطلب منحها من مسؤول التثبيت أو اطلب من زميل يملكها.`)
        : say(l, plain[r]),
  refusedTitle: (l: Locale) => t(l, "Not done", "처리되지 않음", "لم يتم"),
  problem: (l: Locale, p: Exclude<Problem, "">) => say(l, problems[p]),
  blockedSelf: (l: Locale, g: Group) => say(l, self[g]),
  done: (l: Locale, action: string, state: string) => t(l, `Done: ${action}. State now: ${state}.`, `완료: ${action}. 현재 상태: ${state}.`, `تم: ${action}. الحالة الآن: ${state}.`),
  insertExample: (l: Locale) => t(l, "Insert example values", "예시 값 넣기", "إدراج قيم مثال"),
  exampleNote: (l: Locale) => t(l, "Example values come from the server's accepted test records. They replace what you typed; change them to your real values before sending.", "예시 값은 서버가 받아들인 시험 기록에서 가져왔습니다. 입력한 내용을 대체하므로 보내기 전에 실제 값으로 바꾸세요.", "قيم المثال مأخوذة من سجلات اختبار قبلها الخادم. تحلّ محل ما كتبته؛ غيّرها إلى قيمك الحقيقية قبل الإرسال."),
  actions: (l: Locale) => t(l, "Actions", "작업", "الإجراءات"),
  proposerNote: (l: Locale, g: Group) => g === "snapshot"
    ? t(l, "This asks for approval only. A second person with Approve FX changes must approve, and someone other than you with Activate FX releases it. Nothing is used for billing before release.", "승인 요청만 보냅니다. 환율 변경 승인 권한이 있는 다른 사람이 승인하고, 환율 적용 활성화 권한이 있는 요청자 외의 사람이 배포해야 합니다. 배포 전에는 청구에 쓰이지 않습니다.", "يطلب هذا الاعتماد فقط. يجب أن يعتمده شخص ثانٍ يملك اعتماد تغييرات الصرف، وأن يصدره شخص غيرك يملك تفعيل الصرف. لا يُستخدم شيء في الفوترة قبل الإصدار.")
    : t(l, "This asks for approval only. A second person with Approve FX changes must approve, and someone other than you with Activate FX activates it. Rates do not change before activation.", "승인 요청만 보냅니다. 환율 변경 승인 권한이 있는 다른 사람이 승인하고, 환율 적용 활성화 권한이 있는 요청자 외의 사람이 활성화해야 합니다. 활성화 전에는 환율이 바뀌지 않습니다.", "يطلب هذا الاعتماد فقط. يجب أن يعتمده شخص ثانٍ يملك اعتماد تغييرات الصرف، وأن يفعّله شخص غيرك يملك تفعيل الصرف. لا تتغيّر الأسعار قبل التفعيل."),
  recordNote: (l: Locale) => t(l, "This records a draft that needs a second person's approval before it can be used.", "다른 사람의 승인을 받아야 쓸 수 있는 초안을 기록합니다.", "يسجّل هذا مسودة تحتاج اعتماد شخص ثانٍ قبل استخدامها."),
  approverNote: (l: Locale, digest: string) => t(l, `You approve exactly the values below, fingerprint ${digest}. If the record changes, this approval is refused and must be requested again.`, `아래 값 그대로를 승인합니다. 지문 ${digest}. 기록이 바뀌면 이 승인은 거부되며 다시 요청해야 합니다.`, `أنت تعتمد القيم أدناه تمامًا، البصمة ${digest}. إن تغيّر السجل يُرفض هذا الاعتماد ويجب طلبه مجددًا.`),
  rejectNote: (l: Locale) => t(l, "Rejecting closes this request. The author can record a corrected version and request approval again.", "반려하면 이 요청이 닫힙니다. 작성자는 수정한 버전을 기록하고 승인을 다시 요청할 수 있습니다.", "يغلق الرفض هذا الطلب. يمكن للمؤلف تسجيل إصدار مصحّح وطلب الاعتماد مجددًا."),
  activateNote: (l: Locale) => t(l, "Activation works only after a second person approved. It applies the approved values; billing then uses this version from its effective date.", "다른 사람이 승인한 뒤에만 활성화할 수 있습니다. 승인된 값이 적용되고 청구는 효력일부터 이 버전을 사용합니다.", "يعمل التفعيل فقط بعد اعتماد شخص ثانٍ. يطبّق القيم المعتمدة؛ ثم تستخدم الفوترة هذا الإصدار من تاريخ سريانه."),
  releaseNote: (l: Locale) => t(l, "Release works only after a second person approved. Released rates are used for billing and recorded for audit.", "다른 사람이 승인한 뒤에만 배포할 수 있습니다. 배포된 환율은 청구에 쓰이고 감사용으로 기록됩니다.", "يعمل الإصدار فقط بعد اعتماد شخص ثانٍ. تُستخدم الأسعار المُصدرة في الفوترة وتُسجَّل للتدقيق."),
  withdrawNote: (l: Locale) => t(l, "Withdrawing stops this record from being used. It stays in the history and cannot be undone.", "철회하면 이 기록은 더 이상 쓰이지 않습니다. 이력에는 남으며 되돌릴 수 없습니다.", "يوقف السحب استخدام هذا السجل. يبقى في السجل التاريخي ولا يمكن التراجع عنه."),
  checkNote: (l: Locale) => t(l, "Checking compares the snapshot with current rates and changes nothing.", "현재 환율과 비교만 하며 아무것도 바꾸지 않습니다.", "يقارن الفحص اللقطة بالأسعار الحالية ولا يغيّر شيئًا."),
  feedRunNote: (l: Locale) => t(l, "This starts a fetch for the set pairs now. Fetched rates still need approval before use.", "설정한 통화쌍의 환율을 지금 수집합니다. 수집한 환율도 쓰기 전에 승인이 필요합니다.", "يجلب هذا أسعار الأزواج المضبوطة الآن. تحتاج الأسعار المجلوبة إلى اعتماد قبل استخدامها."),
  feedReplaces: (l: Locale) => t(l, "Setting the feed replaces the current feed shown above for this workspace.", "설정하면 위에 표시된 이 작업 공간의 현재 수집 설정을 대체합니다.", "يستبدل ضبط الجلب الإعداد الحالي المعروض أعلاه لمساحة العمل هذه."),
  feedCurrent: (l: Locale) => t(l, "Current feed", "현재 수집 설정", "الجلب الحالي"),
  feedSourceSeries: (l: Locale) => t(l, "Rate source and series", "환율 출처와 시리즈", "مصدر السعر والسلسلة"),
  feedNone: (l: Locale) => t(l, "No feed is set for this workspace; rates are recorded by hand until one is set.", "이 작업 공간에는 수집 설정이 없습니다. 설정하기 전까지 환율은 직접 기록합니다.", "لا يوجد جلب مضبوط لمساحة العمل هذه؛ تُسجَّل الأسعار يدويًا حتى يُضبط."),
  unapproved: (l: Locale, g: Group) => g === "snapshot"
    ? t(l, "Release opens after a second person approves this request.", "다른 사람이 이 요청을 승인하면 배포할 수 있습니다.", "يُتاح الإصدار بعد أن يعتمد شخص ثانٍ هذا الطلب.")
    : t(l, "Activation opens after a second person approves this request.", "다른 사람이 이 요청을 승인하면 활성화할 수 있습니다.", "يُتاح التفعيل بعد أن يعتمد شخص ثانٍ هذا الطلب."),
  approvalTitle: (l: Locale) => t(l, "Approval request", "승인 요청", "طلب الاعتماد"),
  requestState: (l: Locale, s: string, g: Group) => say(l, (g === "snapshot" ? snapshotRequestStates : policyRequestStates)[s] ?? requestStates[s] ?? [s, s, s]),
  requestShort: (l: Locale, s: string, approvers: string[]) => s === "approved" && approvers.length > 0
    ? t(l, `Approved by ${approvers.join(", ")}`, `${approvers.join(", ")} 승인`, `اعتمده ${approvers.join("، ")}`)
    : say(l, shortRequestStates[s] ?? [s, s, s]),
  notCurrent: (l: Locale) => t(l, "The record changed after this request; the requester asks for approval again.", "요청 뒤 기록이 바뀌었습니다. 요청자가 다시 승인을 요청합니다.", "تغيّر السجل بعد هذا الطلب؛ يطلب مقدّم الطلب الاعتماد مجددًا."),
  requestedByOther: (l: Locale) => t(l, "Another person's approval request is still open for this record, so only that person can request approval again.", "이 기록에는 다른 사람의 승인 요청이 아직 열려 있어 그 사람만 다시 승인을 요청할 수 있습니다.", "لا يزال طلب اعتماد شخص آخر مفتوحًا لهذا السجل، لذا لا يطلب الاعتماد مجددًا إلا ذلك الشخص."),
  decisionsTitle: (l: Locale) => t(l, "Decisions", "결정", "القرارات"),
  verdict: (l: Locale, v: string) => say(l, v === "reject" ? ["Rejected", "반려", "رُفض"] : v === "approve" ? ["Approved", "승인", "اعتُمد"] : [v, v, v]),
  voidNote: (l: Locale) => t(l, "Voiding stops this revision from being used once a second person approves the void. It stays in the history.", "다른 사람이 무효화를 승인하면 이 개정은 더 이상 쓰이지 않습니다. 이력에는 남습니다.", "يتوقف استخدام هذه المراجعة بعد أن يعتمد شخص ثانٍ الإلغاء. وتبقى في السجل التاريخي."),
  accountingFixed: (l: Locale) => t(l, "Accounting rates use no spread and no fee; both are recorded as 0.", "회계 환율에는 스프레드와 수수료가 없으며 둘 다 0으로 기록됩니다.", "لا تستخدم أسعار المحاسبة هامشًا ولا رسومًا؛ ويُسجَّل كلاهما 0."),
  approveRateNote: (l: Locale) => t(l, "You approve exactly the revision below. Once approved it can be used for conversions; to change it later, record a new revision.", "아래 개정 그대로를 승인합니다. 승인하면 환산에 쓰일 수 있으며, 나중에 바꾸려면 새 개정을 기록하세요.", "أنت تعتمد المراجعة أدناه تمامًا. بعد الاعتماد يمكن استخدامها في التحويل؛ ولتغييرها لاحقًا سجّل مراجعة جديدة."),
  approveVoidNote: (l: Locale) => t(l, "You approve the void below. The revision then stops being used; it stays in the history.", "아래 무효화를 승인합니다. 그러면 이 개정은 더 이상 쓰이지 않으며 이력에는 남습니다.", "أنت تعتمد الإلغاء أدناه. يتوقف بعدها استخدام المراجعة وتبقى في السجل التاريخي."),
  approveCalendarNote: (l: Locale) => t(l, "You approve exactly the period, weekend days and holidays below. Business-day rules use them once approved.", "아래 기간·주말 요일·휴일 그대로를 승인합니다. 승인하면 영업일 규칙에 쓰입니다.", "أنت تعتمد الفترة وأيام العطلة الأسبوعية والعطلات أدناه تمامًا. تستخدمها قواعد أيام العمل بعد الاعتماد."),
  nextVersion: (l: Locale) => t(l, "Record the next version", "다음 버전 기록", "تسجيل الإصدار التالي"),
  nextVersionNote: (l: Locale) => t(l, "Policy, scope, currency pair and purpose stay as recorded. The method and values start from the latest version.", "정책·적용 범위·통화쌍·용도는 기록된 대로 유지됩니다. 방식과 값은 최신 버전에서 시작합니다.", "تبقى السياسة والنطاق وزوج العملات والغرض كما سُجّلت. وتبدأ الطريقة والقيم من أحدث إصدار."),
  voidedBy: (l: Locale) => t(l, "Voided by", "무효화한 사람", "ألغاها"),
  weekdays: (l: Locale) => (l === "ko" ? ["일", "월", "화", "수", "목", "금", "토"] : l === "ar" ? ["الأحد", "الاثنين", "الثلاثاء", "الأربعاء", "الخميس", "الجمعة", "السبت"] : ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"]),
  settingsNote: (l: Locale) => t(l, "Changes apply to new rate work at once. Released snapshots keep the values they were made with.", "변경 사항은 새 환율 작업에 바로 적용됩니다. 배포된 스냅샷은 만들 때의 값을 유지합니다.", "تنطبق التغييرات على أعمال الأسعار الجديدة فورًا. تحتفظ اللقطات المُصدرة بالقيم التي أُعدّت بها."),
  method: (l: Locale) => t(l, "Rate method", "환율 결정 방식", "طريقة السعر"),
  methodHint: (l: Locale) => t(l, "The method decides which fields follow. Dated uses one day's rate, monthly average uses a month, fixed uses a contract rate, default allowed lets the contract fall back to the customer policy, ended stops the policy.", "방식에 따라 아래 항목이 달라집니다. 일자 기준은 하루의 환율, 월평균은 한 달, 고정은 계약 환율을 쓰며, 기본값 허용은 고객 정책으로 넘기고, 종료는 정책을 끝냅니다.", "تحدد الطريقة الحقول التالية. المؤرَّخة تستخدم سعر يوم، والمتوسط الشهري شهرًا، والثابتة سعر العقد، والسماح بالافتراضي يحيل العقد إلى سياسة العميل، والمنتهية توقف السياسة."),
  methods: (l: Locale, m: string) => say(l, ({ dated: ["Dated", "일자 기준", "مؤرَّخة"], monthly_average: ["Monthly average", "월평균", "متوسط شهري"], fixed: ["Fixed", "고정", "ثابتة"], default_allowed: ["Default allowed", "기본값 허용", "السماح بالافتراضي"], ended: ["Ended", "종료", "منتهية"] } as Record<string, W>)[m] ?? [m, m, m]),
  newPolicy: (l: Locale) => t(l, "New policy or version", "새 정책 또는 버전", "سياسة أو إصدار جديد"),
  newRate: (l: Locale) => t(l, "Record a rate", "환율 기록", "تسجيل سعر"),
  newSnapshot: (l: Locale) => t(l, "Prepare a snapshot", "스냅샷 준비", "إعداد لقطة"),
  calendarLookup: (l: Locale) => t(l, "Calendar ID", "달력 ID", "معرّف التقويم"),
  calendarHint: (l: Locale) => t(l, "Enter the calendar a policy or the rate feed names, such as kr. There is no list of calendars yet.", "정책이나 환율 수집 설정에 적힌 달력 ID를 입력하세요(예: kr). 달력 목록은 아직 없습니다.", "أدخل معرّف التقويم الذي تذكره سياسة أو جلب الأسعار، مثل kr. لا توجد قائمة بالتقاويم بعد."),
  open: (l: Locale) => t(l, "Open", "열기", "فتح"),
  calendarEmpty: (l: Locale) => t(l, "No calendar has this ID in this workspace. Record its first revision below.", "이 작업 공간에 이 ID의 달력이 없습니다. 아래에서 첫 개정을 기록하세요.", "لا يوجد تقويم بهذا المعرّف في مساحة العمل هذه. سجّل مراجعته الأولى أدناه."),
  weekend: (l: Locale) => t(l, "Weekend days", "주말 요일", "أيام العطلة الأسبوعية"),
  holidays: (l: Locale) => t(l, "Holidays", "휴일", "العطلات"),
  period: (l: Locale) => t(l, "Period", "기간", "الفترة"),
  settingsTitle: (l: Locale) => t(l, "Change settings", "설정 변경", "تغيير الإعدادات"),
  feedTitle: (l: Locale) => t(l, "Rate feed", "환율 수집", "جلب الأسعار"),
};

export const field = {
  label: (l: Locale, name: string) => say(l, labels[name] ?? [name, name, name]),
  hint: (l: Locale, name: string) => (hints[name] ? say(l, hints[name]) : ""),
};

const labels: Record<string, W> = {
  source: ["Rate source", "환율 출처", "مصدر السعر"], series: ["Series", "시리즈", "السلسلة"], base: ["Base currency", "기준 통화", "العملة الأساسية"], quote: ["Quote currency", "상대 통화", "عملة التسعير"],
  date: ["Rate date", "환율 일자", "تاريخ السعر"], revision: ["Revision number", "개정 번호", "رقم المراجعة"], unit: ["Per units of base", "기준 통화 단위", "لكل وحدات من الأساس"], value: ["Rate", "환율", "السعر"],
  origin: ["Origin", "출처 유형", "نوع المصدر"], evidence: ["Evidence reference", "근거 참조", "مرجع الدليل"], reason: ["Reason", "사유", "السبب"],
  calendar: ["Business-day calendar", "영업일 달력", "تقويم أيام العمل"], from: ["From", "시작일", "من"], to: ["To", "종료일", "إلى"], weekend: ["Weekend days", "주말 요일", "أيام العطلة الأسبوعية"], holidays: ["Holidays", "휴일", "العطلات"],
  policy: ["Policy ID", "정책 ID", "معرّف السياسة"], level: ["Applies at", "적용 수준", "ينطبق على"], key: ["Customer or contract ID", "고객 또는 계약 ID", "معرّف العميل أو العقد"], purpose: ["Purpose", "용도", "الغرض"],
  target: ["Target currency", "대상 통화", "العملة الهدف"], version: ["Version number", "버전 번호", "رقم الإصدار"], effective: ["Effective from", "효력 시작일", "يسري من"],
  rate_source: ["Rate source", "환율 출처", "مصدر السعر"], construction: ["Construction", "산출 방식", "طريقة البناء"], pivot: ["Pivot currency (cross only)", "교차 기준 통화(교차만)", "عملة الوسيط (للتقاطع فقط)"],
  rule: ["Missing-day rule", "누락일 규칙", "قاعدة اليوم المفقود"], max_days: ["Look back at most (days)", "최대 소급 일수", "أقصى رجوع (أيام)"], month: ["Month", "대상 월", "الشهر"], averaging: ["Averaging", "평균 방식", "طريقة المتوسط"],
  spread: ["Spread (share)", "스프레드(비율)", "الهامش (نسبة)"], fee: ["Conversion fee (share)", "환산 수수료(비율)", "رسوم التحويل (نسبة)"], quote_scale: ["Rate decimals", "환율 소수 자릿수", "منازل السعر العشرية"],
  quote_mode: ["Rate rounding", "환율 반올림", "تقريب السعر"], tolerance: ["Reference tolerance (share)", "기준 허용 오차(비율)", "التسامح المرجعي (نسبة)"], quantum: ["Amount rounding increment", "금액 처리 단위", "وحدة تقريب المبلغ"],
  amount_mode: ["Amount rounding", "금액 반올림", "تقريب المبلغ"], snapshot: ["Snapshot ID", "스냅샷 ID", "معرّف اللقطة"], needs: ["Conversion requests", "환산 요청", "طلبات التحويل"],
  pairs: ["Currency pairs", "통화쌍", "أزواج العملات"], currency_quanta: ["Amount rounding increments", "금액 처리 단위", "وحدات تقريب المبالغ"], offset_minutes: ["Rate date time zone (minutes from UTC)", "기준일 시간대(UTC 기준 분)", "المنطقة الزمنية لتاريخ السعر (دقائق من UTC)"],
  document: ["Document ID", "문서 ID", "معرّف المستند"], digest: ["Fingerprint", "지문", "البصمة"],
};

const hints: Record<string, W> = {
  evidence: ["The ID of the source document, such as a bank notice or gazette entry.", "은행 고시나 관보 항목 같은 근거 문서의 ID입니다.", "معرّف المستند المصدر، مثل إشعار مصرفي أو قيد جريدة رسمية."],
  revision: ["Use the next number. An existing number with the same values is accepted again; with other values it is refused.", "다음 번호를 쓰세요. 같은 값의 기존 번호는 다시 받아들이고, 다른 값이면 거부됩니다.", "استخدم الرقم التالي. يُقبل رقم موجود بالقيم نفسها مجددًا؛ وبقيم أخرى يُرفض."],
  version: ["Use the next number for this policy.", "이 정책의 다음 번호를 쓰세요.", "استخدم الرقم التالي لهذه السياسة."],
  key: ["Required for customer and contract levels; leave empty for MSP.", "고객·계약 수준은 필수이며 MSP는 비워 둡니다.", "مطلوب لمستويي العميل والعقد؛ اتركه فارغًا لـ MSP."],
  calendar: ["Needed when the rule or averaging uses business days.", "규칙이나 평균 방식이 영업일을 쓸 때 필요합니다.", "مطلوب عندما تستخدم القاعدة أو المتوسط أيام العمل."],
  max_days: ["Needed for the previous business day rule, 1 to 31; leave empty for hold.", "직전 영업일 규칙에 필요하며 1~31입니다. 보류 규칙이면 비워 둡니다.", "مطلوب لقاعدة يوم العمل السابق، من 1 إلى 31؛ اتركه فارغًا للتعليق."],
  pivot: ["Only for cross construction; a third currency.", "교차 산출에서만 쓰며 제3의 통화입니다.", "للبناء المتقاطع فقط؛ عملة ثالثة."],
  tolerance: ["The largest allowed share of difference from the reference rate, at most 0.01.", "기준 환율과의 허용 차이 비율이며 최대 0.01입니다.", "أكبر نسبة فرق مسموحة عن السعر المرجعي، 0.01 كحد أقصى."],
  needs: ["Insert example shows the form.", "예시 값 넣기로 형식을 볼 수 있습니다.", "يعرض إدراج المثال الصيغة."],
};
