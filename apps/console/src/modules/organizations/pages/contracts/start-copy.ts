import type { Locale } from "../../../../shared/types";
import { text as t } from "../../../../shared/copy";

type Words = Record<string, [string, string, string]>;

const pick = (l: Locale, table: Words, key: string) => {
  const w = table[key] ?? table.fallback;
  return t(l, w[0], w[1], w[2]);
};

const problemWords: Words = {
  missing: ["Enter a value.", "값을 입력하세요.", "أدخل قيمة."],
  long: ["This is too long.", "너무 깁니다.", "هذا طويل جدًا."],
  control: ["Remove line breaks and control characters.", "줄바꿈과 제어 문자를 지우세요.", "احذف فواصل الأسطر وأحرف التحكم."],
  choose: ["Choose a value.", "값을 선택하세요.", "اختر قيمة."],
  format: ["Enter a date as YYYY-MM-DD.", "날짜를 YYYY-MM-DD 형식으로 입력하세요.", "أدخل التاريخ بصيغة YYYY-MM-DD."],
  past: ["Choose today or a later day.", "오늘 또는 이후 날짜를 선택하세요.", "اختر اليوم أو يومًا لاحقًا."],
  horizon: ["Choose a day within the next ten years.", "앞으로 10년 이내의 날짜를 선택하세요.", "اختر يومًا خلال السنوات العشر القادمة."],
  order: ["The term end must be after the start.", "기간 종료일은 시작일보다 뒤여야 합니다.", "يجب أن تكون نهاية المدة بعد البدء."],
  confirm: ["Confirm the customer and seller of the approved terms.", "승인된 계약 조건의 고객과 판매사를 확인하세요.", "أكّد العميل والبائع في الشروط المعتمدة."],
  id: ["Use 1 to 128 letters, digits, dots, hyphens, underscores or colons.", "영문자, 숫자, 점, 하이픈, 밑줄, 콜론으로 1~128자를 입력하세요.", "استخدم من 1 إلى 128 حرفًا أو رقمًا أو نقطة أو شرطة أو شرطة سفلية أو نقطتين."],
  same: ["The seller must be a different legal entity from the customer.", "판매사는 고객과 다른 법인이어야 합니다.", "يجب أن يكون البائع كيانًا قانونيًا مختلفًا عن العميل."],
  none: ["Add at least one component.", "구성요소를 하나 이상 추가하세요.", "أضف مكوّنًا واحدًا على الأقل."],
  many: ["Keep to 32 components or fewer.", "구성요소는 32개 이하로 유지하세요.", "اكتفِ بـ 32 مكوّنًا أو أقل."],
  repeated: ["Each component needs its own ID.", "구성요소마다 다른 ID가 필요합니다.", "يحتاج كل مكوّن إلى معرّف خاص به."],
  kind: ["Choose a component kind.", "구성요소 종류를 선택하세요.", "اختر نوع المكوّن."],
  payer_missing: ["Choose who pays the provider for this charge.", "이 요금을 공급사에 누가 지급하는지 선택하세요.", "اختر من يدفع هذه الرسوم للمزوّد."],
  direct_payer: ["In a direct contract the customer pays the provider.", "직접 계약에서는 고객이 공급사에 지급합니다.", "في العقد المباشر يدفع العميل للمزوّد."],
  direct_billable: ["In a direct contract the seller does not bill provider charges.", "직접 계약에서는 판매사가 공급사 요금을 청구하지 않습니다.", "في العقد المباشر لا يفوتر البائع رسوم المزوّد."],
  billable_payer: ["The seller can bill a provider charge only when the seller pays the provider.", "판매사가 공급사에 지급할 때만 판매사가 공급사 요금을 청구할 수 있습니다.", "لا يفوتر البائع رسوم المزوّد إلا إذا كان هو من يدفع للمزوّد."],
  fallback: ["Check this value.", "이 값을 확인하세요.", "تحقّق من هذه القيمة."],
};

const payerWords: Words = {
  customer: ["Customer", "고객", "العميل"],
  seller: ["Seller", "판매사", "البائع"],
  none: ["Not chosen", "선택 안 함", "لم يُحدَّد"],
  fallback: ["Not chosen", "선택 안 함", "لم يُحدَّد"],
};

const continuationWords: Words = {
  until_ended: ["Until ended", "종료할 때까지", "حتى الإنهاء"],
  fixed_term: ["Fixed term", "기간 지정", "مدة محددة"],
  fallback: ["Choose", "선택", "اختر"],
};

const cycleWords: Words = {
  monthly: ["Monthly", "매월", "شهري"],
  quarterly: ["Quarterly", "분기별", "ربع سنوي"],
  fallback: ["Choose", "선택", "اختر"],
};

const offerWords: Words = {
  pending_terms: ["Terms for this contract are waiting for approval. Approve or withdraw them below.", "이 계약의 계약 조건이 승인을 기다립니다. 아래에서 승인하거나 철회하세요.", "شروط هذا العقد بانتظار الاعتماد. اعتمدها أو اسحبها أدناه."],
  pending_start: ["A start for this contract is waiting for approval.", "이 계약의 시작이 승인을 기다립니다.", "بدء هذا العقد بانتظار الاعتماد."],
  started_terms: ["This contract has started. Change its terms from the contract in the list.", "이 계약은 시작되었습니다. 목록의 계약에서 계약 조건을 변경하세요.", "بدأ هذا العقد. غيّر شروطه من العقد في القائمة."],
  started_start: ["This contract has already started.", "이 계약은 이미 시작되었습니다.", "بدأ هذا العقد بالفعل."],
  no_right: ["You cannot propose contract changes because you do not hold the right to operate contracts.", "계약 운영 권한이 없어 계약 변경을 제안할 수 없습니다.", "لا يمكنك اقتراح تغييرات على العقد لأنك لا تملك صلاحية تشغيل العقود."],
  terms_first_start: ["Propose the terms first. The start can be proposed after another administrator approves them.", "먼저 계약 조건을 제안하세요. 다른 관리자가 승인하면 시작을 제안할 수 있습니다.", "اقترح الشروط أولًا. يمكن اقتراح البدء بعد أن يعتمدها مسؤول آخر."],
  fallback: ["Not available now.", "지금은 할 수 없습니다.", "غير متاح الآن."],
};

const refusalWords: Words = {
  self: ["You proposed this, so you cannot approve it. Another administrator with approval rights must approve it.", "내가 제안한 것이라 승인할 수 없습니다. 승인 권한이 있는 다른 관리자가 승인해야 합니다.", "أنت من اقترح هذا، لذا لا يمكنك اعتماده. يجب أن يعتمده مسؤول آخر يملك صلاحية الاعتماد."],
  terms_first: ["The start was refused. Either the contract has no approved terms yet, the billing profile is not active or does not match the terms' customer and seller, or the workspace has reached its limit on contracts or contract proposals.", "시작이 거부되었습니다. 계약 조건이 아직 승인되지 않았거나, 청구 프로필이 활성 상태가 아니거나 계약 조건의 고객·판매사와 맞지 않거나, 작업 공간의 계약 수 또는 계약 제안 수 한도에 도달했습니다.", "رُفض البدء. إما أن العقد ليست له شروط معتمدة بعد، أو أن ملف الفوترة غير نشط أو لا يطابق العميل والبائع في الشروط، أو أن مساحة العمل بلغت حدّها من العقود أو اقتراحات العقود."],
  terms_limit: ["The terms were refused because the workspace has reached its limit on contracts, contract proposals or terms revisions. Ask an administrator to raise the limit or withdraw unused proposals.", "작업 공간의 계약 수, 계약 제안 수 또는 계약 조건 개정 수 한도에 도달해 계약 조건이 거부되었습니다. 관리자에게 한도 상향을 요청하거나 쓰지 않는 제안을 철회하세요.", "رُفضت الشروط لأن مساحة العمل بلغت حدّها من العقود أو اقتراحات العقود أو مراجعات الشروط. اطلب من مسؤول رفع الحد أو اسحب الاقتراحات غير المستخدمة."],
  terms_pending: ["Terms for this contract are already waiting for approval.", "이 계약의 계약 조건이 이미 승인을 기다리고 있습니다.", "شروط هذا العقد بانتظار الاعتماد بالفعل."],
  already: ["This contract has already started, or its start is already waiting for approval.", "이 계약은 이미 시작되었거나 시작이 이미 승인을 기다리고 있습니다.", "بدأ هذا العقد بالفعل، أو أن بدءه بانتظار الاعتماد."],
  changed: ["Something changed while you were working. The contract was read again; check the values and send again.", "작업하는 동안 변경이 있었습니다. 계약을 다시 읽었으니 값을 확인하고 다시 보내세요.", "تغيّر شيء أثناء عملك. أُعيدت قراءة العقد؛ تحقّق من القيم وأرسل مرة أخرى."],
  denied: ["You do not have the right to do this.", "이 작업을 할 권한이 없습니다.", "لا تملك صلاحية القيام بهذا."],
  signin: ["Your session ended. Sign in again.", "세션이 끝났습니다. 다시 로그인하세요.", "انتهت جلستك. سجّل الدخول مرة أخرى."],
  limited: ["Too many requests. Wait a minute and send again.", "요청이 너무 많습니다. 잠시 후 다시 보내세요.", "طلبات كثيرة جدًا. انتظر دقيقة وأرسل مرة أخرى."],
  field: ["The server refused a value. Check the marked fields.", "서버가 값을 거부했습니다. 표시된 항목을 확인하세요.", "رفض الخادم قيمة. تحقّق من الحقول المحددة."],
  reason: ["The server refused the reason. Check it and send again.", "서버가 사유를 거부했습니다. 확인하고 다시 보내세요.", "رفض الخادم السبب. تحقّق منه وأرسل مرة أخرى."],
  retry: ["The result is not known yet. Send again; the same request is reused, so it is not applied twice.", "결과를 아직 알 수 없습니다. 다시 보내세요. 같은 요청을 다시 쓰므로 두 번 적용되지 않습니다.", "النتيجة غير معروفة بعد. أرسل مرة أخرى؛ يُعاد استخدام الطلب نفسه فلا يُطبَّق مرتين."],
  failed: ["The request failed. Try again.", "요청이 실패했습니다. 다시 시도하세요.", "فشل الطلب. حاول مرة أخرى."],
  fallback: ["The request failed. Try again.", "요청이 실패했습니다. 다시 시도하세요.", "فشل الطلب. حاول مرة أخرى."],
};

const sourceWords: Words = {
  pending_terms: ["from the terms waiting for approval", "승인 대기 중인 계약 조건 기준", "من الشروط المنتظرة للاعتماد"],
  pending_start: ["from the start waiting for approval", "승인 대기 중인 시작 기준", "من البدء المنتظر للاعتماد"],
  proposed_here: ["from the terms you proposed in this session", "이번 세션에서 제안한 계약 조건 기준", "من الشروط التي اقترحتها في هذه الجلسة"],
  fallback: ["", "", ""],
};

export const ks = {
  title: (l: Locale) => t(l, "Contracts not started yet", "시작 전 계약", "عقود لم تبدأ بعد"),
  lead: (l: Locale) => t(l, "A new contract needs approved terms, then an approved start. One administrator proposes each step and another approves it.", "새 계약에는 승인된 계약 조건과 승인된 시작이 필요합니다. 단계마다 한 관리자가 제안하고 다른 관리자가 승인합니다.", "يحتاج العقد الجديد إلى شروط معتمدة ثم بدء معتمد. يقترح مسؤول كل خطوة ويعتمدها مسؤول آخر."),
  contractId: (l: Locale) => t(l, "Contract ID", "계약 ID", "معرّف العقد"),
  contractIdHint: (l: Locale) => t(l, "Open a contract that has not started, or enter a new ID to propose its terms.", "시작 전 계약을 열거나, 새 ID를 입력해 계약 조건을 제안하세요.", "افتح عقدًا لم يبدأ، أو أدخل معرّفًا جديدًا لاقتراح شروطه."),
  open: (l: Locale) => t(l, "Open", "열기", "فتح"),
  close: (l: Locale) => t(l, "Close", "닫기", "إغلاق"),
  loading: (l: Locale) => t(l, "Reading the contract…", "계약을 읽는 중…", "جارٍ قراءة العقد…"),
  readFailed: (l: Locale) => t(l, "The contract could not be read.", "계약을 읽을 수 없습니다.", "تعذّرت قراءة العقد."),
  tryAgain: (l: Locale) => t(l, "Try again", "다시 시도", "حاول مرة أخرى"),
  missing: (l: Locale) => t(l, "No contract with this ID yet. Propose its terms to create it.", "이 ID의 계약이 아직 없습니다. 계약 조건을 제안하면 만들어집니다.", "لا يوجد عقد بهذا المعرّف بعد. اقترح شروطه لإنشائه."),
  started: (l: Locale) => t(l, "This contract has started.", "이 계약은 시작되었습니다.", "بدأ هذا العقد."),
  openInList: (l: Locale) => t(l, "Open the contract", "계약 열기", "فتح العقد"),
  nothingPending: (l: Locale) => t(l, "No proposal is waiting for this contract. When its terms are approved, propose the start.", "이 계약에 승인 대기 중인 제안이 없습니다. 계약 조건이 승인되었다면 시작을 제안하세요.", "لا يوجد اقتراح بانتظار هذا العقد. عند اعتماد شروطه، اقترح البدء."),
  proposeTerms: (l: Locale) => t(l, "Propose contract terms", "계약 조건 제안", "اقتراح شروط العقد"),
  proposeStart: (l: Locale) => t(l, "Propose contract start", "계약 시작 제안", "اقتراح بدء العقد"),
  offer: (l: Locale, key: string) => pick(l, offerWords, key),
  fourEyes: (l: Locale) => t(l, "A second administrator with approval rights approves this, because contract terms decide what is billed. You cannot approve your own proposal.", "계약 조건이 무엇을 청구할지 정하므로 승인 권한이 있는 두 번째 관리자가 승인합니다. 자신의 제안은 승인할 수 없습니다.", "يعتمد هذا مسؤول ثانٍ يملك صلاحية الاعتماد، لأن شروط العقد تحدد ما يُفوتر. لا يمكنك اعتماد اقتراحك."),
  profile: (l: Locale) => t(l, "Billing profile", "청구 프로필", "ملف الفوترة"),
  profileHint: (l: Locale) => t(l, "Charges are captured for this profile's buyer, issued by its issuer.", "이 프로필의 발행 주체가 구매 주체에게 청구하는 요금으로 집계됩니다.", "تُحتسب الرسوم لمشتري هذا الملف ويصدرها مُصدِره."),
  chooseProfile: (l: Locale) => t(l, "Choose a billing profile", "청구 프로필 선택", "اختر ملف فوترة"),
  noProfiles: (l: Locale) => t(l, "No active external invoice billing profile with a buyer and issuer. Add one in Customer setup first.", "구매 주체와 발행 주체가 있는 활성 외부 청구서 청구 프로필이 없습니다. 먼저 고객 설정에서 추가하세요.", "لا يوجد ملف فوترة نشط للفواتير الخارجية له مشترٍ ومُصدِر. أضف واحدًا في إعداد العملاء أولًا."),
  customer: (l: Locale) => t(l, "Customer", "고객", "العميل"),
  seller: (l: Locale) => t(l, "Seller", "판매사", "البائع"),
  choose: (l: Locale) => t(l, "Choose", "선택", "اختر"),
  path: (l: Locale) => t(l, "Transaction path", "거래 경로", "مسار المعاملة"),
  providerRef: (l: Locale) => t(l, "Provider reference", "공급사 참조", "مرجع المزوّد"),
  providerRefHint: (l: Locale) => t(l, "The provider's reference for this agreement, such as an agreement number. It cannot change in later revisions.", "계약 번호처럼 공급사가 이 계약에 붙인 참조입니다. 이후 개정에서 바꿀 수 없습니다.", "مرجع المزوّد لهذه الاتفاقية، مثل رقم الاتفاقية. لا يمكن تغييره في المراجعات اللاحقة."),
  components: (l: Locale) => t(l, "Components", "구성요소", "المكوّنات"),
  componentsHint: (l: Locale) => t(l, "What the contract covers. Provider charges are cloud usage; seller services are your own fees.", "계약이 다루는 항목입니다. 공급사 요금은 클라우드 사용료이고, 판매사 서비스는 자체 수수료입니다.", "ما يغطيه العقد. رسوم المزوّد هي استخدام السحابة؛ وخدمات البائع هي رسومك الخاصة."),
  componentId: (l: Locale) => t(l, "Component ID", "구성요소 ID", "معرّف المكوّن"),
  componentKind: (l: Locale) => t(l, "Kind", "종류", "النوع"),
  payer: (l: Locale) => t(l, "Pays the provider", "공급사에 지급", "يدفع للمزوّد"),
  payerName: (l: Locale, key: string) => pick(l, payerWords, key),
  billable: (l: Locale) => t(l, "Seller bills it", "판매사가 청구", "يفوترها البائع"),
  notApplicable: (l: Locale) => t(l, "Not applicable", "해당 없음", "لا ينطبق"),
  addComponent: (l: Locale) => t(l, "Add a component", "구성요소 추가", "إضافة مكوّن"),
  remove: (l: Locale) => t(l, "Remove", "삭제", "إزالة"),
  removeComponent: (l: Locale, id: string) => t(l, `Remove ${id || "this component"}`, `${id || "이 구성요소"} 삭제`, `إزالة ${id || "هذا المكوّن"}`),
  name: (l: Locale) => t(l, "Contract name", "계약 이름", "اسم العقد"),
  nameHint: (l: Locale) => t(l, "Up to 120 characters (fewer for non-Latin text), one line.", "한 줄, 최대 120자(한글 등 라틴 문자가 아닌 글자는 더 적게).", "سطر واحد، حتى 120 حرفًا (أقل للنص غير اللاتيني)."),
  from: (l: Locale) => t(l, "Starts on", "시작일", "يبدأ في"),
  fromHint: (l: Locale) => t(l, "Today or later, in UTC.", "오늘 또는 이후, UTC 기준.", "اليوم أو لاحقًا، بتوقيت UTC."),
  continuation: (l: Locale) => t(l, "Runs", "계약 기간", "المدة"),
  continuationName: (l: Locale, key: string) => pick(l, continuationWords, key),
  termEnd: (l: Locale) => t(l, "Term ends on", "기간 종료일", "تنتهي المدة في"),
  termEndHint: (l: Locale) => t(l, "Excluded: the last billed day is the day before.", "종료일은 제외되며, 마지막 청구일은 그 전날입니다.", "غير مشمول: آخر يوم مفوتر هو اليوم السابق."),
  cycle: (l: Locale) => t(l, "Billing cycle", "청구 주기", "دورة الفوترة"),
  cycleName: (l: Locale, key: string) => pick(l, cycleWords, key),
  reason: (l: Locale) => t(l, "Reason", "사유", "السبب"),
  reasonHint: (l: Locale, n: number) => t(l, `Required. ${n} of 256 bytes used. Do not enter customer data.`, `필수. 256바이트 중 ${n}바이트 사용. 고객 정보를 입력하지 마세요.`, `مطلوب. استُخدم ${n} من 256 بايت. لا تُدخل بيانات العملاء.`),
  cancel: (l: Locale) => t(l, "Cancel", "취소", "إلغاء"),
  sending: (l: Locale) => t(l, "Sending…", "보내는 중…", "جارٍ الإرسال…"),
  problem: (l: Locale, key: string) => pick(l, problemWords, key),
  match: (l: Locale, customer: string, seller: string) => t(l, `Matches the billing profile: customer ${customer} is its buyer and seller ${seller} is its issuer, so charges for this contract can be captured.`, `청구 프로필과 일치합니다. 고객 ${customer}이(가) 구매 주체이고 판매사 ${seller}이(가) 발행 주체이므로 이 계약의 요금을 집계할 수 있습니다.`, `مطابق لملف الفوترة: العميل ${customer} هو المشتري والبائع ${seller} هو المُصدِر، لذا يمكن احتساب رسوم هذا العقد.`),
  mismatch: (l: Locale, check: string, buyer: string, issuer: string) => {
    switch (check) {
      case "customer": return t(l, `Does not match: the customer must be the billing profile's buyer, ${buyer}. Otherwise charges cannot be captured.`, `일치하지 않습니다. 고객은 청구 프로필의 구매 주체(${buyer})여야 합니다. 그렇지 않으면 요금을 집계할 수 없습니다.`, `غير مطابق: يجب أن يكون العميل هو مشتري ملف الفوترة، ${buyer}. وإلا فلا يمكن احتساب الرسوم.`);
      case "seller": return t(l, `Does not match: the seller must be the billing profile's issuer, ${issuer}. Otherwise charges cannot be captured.`, `일치하지 않습니다. 판매사는 청구 프로필의 발행 주체(${issuer})여야 합니다. 그렇지 않으면 요금을 집계할 수 없습니다.`, `غير مطابق: يجب أن يكون البائع هو مُصدِر ملف الفوترة، ${issuer}. وإلا فلا يمكن احتساب الرسوم.`);
      case "both": return t(l, `Does not match: the customer must be the billing profile's buyer, ${buyer}, and the seller its issuer, ${issuer}. Otherwise charges cannot be captured.`, `일치하지 않습니다. 고객은 청구 프로필의 구매 주체(${buyer}), 판매사는 발행 주체(${issuer})여야 합니다. 그렇지 않으면 요금을 집계할 수 없습니다.`, `غير مطابق: يجب أن يكون العميل هو مشتري ملف الفوترة، ${buyer}، والبائع هو مُصدِره، ${issuer}. وإلا فلا يمكن احتساب الرسوم.`);
      case "inactive": return t(l, "This billing profile is not active. Choose an active one.", "이 청구 프로필은 활성 상태가 아닙니다. 활성 프로필을 선택하세요.", "ملف الفوترة هذا غير نشط. اختر ملفًا نشطًا.");
      case "path": return t(l, "Only external invoice billing profiles can start a contract here. Internal cost allocation profiles are not supported yet.", "여기서는 외부 청구서 청구 프로필로만 계약을 시작할 수 있습니다. 내부 비용 배분 프로필은 아직 지원하지 않습니다.", "لا يمكن بدء عقد هنا إلا بملفات فوترة الفواتير الخارجية. ملفات التوزيع الداخلي غير مدعومة بعد.");
      case "no_issuer": return t(l, "This billing profile has no issuer. Choose one that has.", "이 청구 프로필에는 발행 주체가 없습니다. 발행 주체가 있는 프로필을 선택하세요.", "ملف الفوترة هذا بلا مُصدِر. اختر ملفًا له مُصدِر.");
      case "no_customer": return t(l, "Choose the customer.", "고객을 선택하세요.", "اختر العميل.");
    }
    return t(l, "Choose a billing profile to check the customer and seller.", "고객과 판매사를 확인하려면 청구 프로필을 선택하세요.", "اختر ملف فوترة للتحقق من العميل والبائع.");
  },
  checkTitle: (l: Locale) => t(l, "Customer and seller check", "고객·판매사 확인", "التحقق من العميل والبائع"),
  known: (l: Locale, customer: string, seller: string, source: string) => t(l, `The terms name customer ${customer} and seller ${seller} (${pick("en", sourceWords, source)}).`, `계약 조건의 고객은 ${customer}, 판매사는 ${seller}입니다(${pick("ko", sourceWords, source)}).`, `تسمّي الشروط العميل ${customer} والبائع ${seller} (${pick("ar", sourceWords, source)}).`),
  unknownTerms: (l: Locale) => t(l, "The approved terms of a contract that has not started cannot be read on this screen. The server checks them again when the start is proposed and approved.", "시작 전 계약의 승인된 계약 조건은 이 화면에서 읽을 수 없습니다. 시작을 제안하고 승인할 때 서버가 다시 확인합니다.", "لا يمكن قراءة الشروط المعتمدة لعقد لم يبدأ على هذه الشاشة. يتحقق منها الخادم مرة أخرى عند اقتراح البدء واعتماده."),
  confirmParties: (l: Locale, buyer: string, issuer: string) => t(l, `I checked that the approved terms name ${buyer} as customer and ${issuer} as seller.`, `승인된 계약 조건의 고객이 ${buyer}, 판매사가 ${issuer}인 것을 확인했습니다.`, `تحقّقتُ من أن الشروط المعتمدة تسمّي ${buyer} عميلًا و${issuer} بائعًا.`),
  refusal: (l: Locale, key: string) => pick(l, refusalWords, key),
  termsProposed: (l: Locale) => t(l, "Contract terms proposed. They wait for another administrator's approval; then propose the start.", "계약 조건을 제안했습니다. 다른 관리자의 승인을 기다립니다. 승인되면 시작을 제안하세요.", "تم اقتراح شروط العقد. بانتظار اعتماد مسؤول آخر؛ ثم اقترح البدء."),
  startProposed: (l: Locale) => t(l, "Contract start proposed. It waits for another administrator's approval.", "계약 시작을 제안했습니다. 다른 관리자의 승인을 기다립니다.", "تم اقتراح بدء العقد. بانتظار اعتماد مسؤول آخر."),
  rightsMissing: (l: Locale) => t(l, "You cannot view this contract's proposals because you do not hold a contract right.", "계약 권한이 없어 이 계약의 제안을 볼 수 없습니다.", "لا يمكنك عرض اقتراحات هذا العقد لأنك لا تملك صلاحية على العقود."),
  dayBasis: (l: Locale) => t(l, "Day basis", "일수 기준", "أساس احتساب الأيام"),
  profileFact: (l: Locale) => t(l, "Billing profile", "청구 프로필", "ملف الفوترة"),
  buyerIssuer: (l: Locale, buyer: string, issuer: string) => t(l, `Buyer ${buyer} · issuer ${issuer}`, `구매 주체 ${buyer} · 발행 주체 ${issuer}`, `المشتري ${buyer} · المُصدِر ${issuer}`),
};

export const startTables = { problemWords, payerWords, continuationWords, cycleWords, offerWords, refusalWords, sourceWords };
