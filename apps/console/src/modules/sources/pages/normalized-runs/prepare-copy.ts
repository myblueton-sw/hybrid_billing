import type { Locale } from "../../../../shared/types";

const t = (l: Locale, en: string, ko: string, ar: string) => (l === "ko" ? ko : l === "ar" ? ar : en);

export const ip = {
  title: (l: Locale) => t(l, "Input review for this run", "이 실행의 입력 데이터 확인", "مراجعة بيانات الإدخال لهذا التشغيل"),
  lead: (l: Locale) =>
    t(l, "Enter the total from the provider's invoice or billing statement for this account and period. The service compares it with the counted run. A second person then confirms the review in Reconciliation; only a confirmed review can be priced.",
      "이 계정과 기간에 대한 공급사 청구서(또는 청구 명세)의 합계를 입력하세요. 서비스가 집계 대상 실행과 비교합니다. 이어서 다른 사람이 대사 화면에서 확인해야 하며, 확인된 입력만 가격을 계산할 수 있습니다.",
      "أدخل الإجمالي من فاتورة المزوّد أو كشف الفوترة لهذا الحساب وهذه الفترة. تقارنه الخدمة بالتشغيل المحتسب. ثم يؤكد شخص ثانٍ المراجعة في المطابقة؛ ولا يمكن تسعير إلا مراجعة مؤكدة."),
  notUsable: (l: Locale) =>
    t(l, "An input review needs a counted run that can be used. Resolve the state above first.",
      "입력 데이터 확인에는 사용할 수 있는 집계 대상 실행이 필요합니다. 먼저 위의 상태를 해결하세요.",
      "تحتاج مراجعة الإدخال إلى تشغيل محتسب قابل للاستخدام. عالج الحالة أعلاه أولًا."),
  open: (l: Locale) => t(l, "Prepare input review", "입력 데이터 확인 준비", "إعداد مراجعة الإدخال"),
  reviewId: (l: Locale) => t(l, "Review ID", "확인 대상 ID", "معرّف المراجعة"),
  run: (l: Locale) => t(l, "Counted run", "집계 대상 실행", "التشغيل المحتسب"),
  document: (l: Locale) => t(l, "Provider document ID", "공급사 문서 ID", "معرّف مستند المزوّد"),
  documentHint: (l: Locale) =>
    t(l, "The invoice or statement number as the provider prints it. Letters, digits and . _ : - only.",
      "공급사가 표기한 청구서 또는 명세 번호입니다. 영문자, 숫자와 . _ : - 만 쓸 수 있습니다.",
      "رقم الفاتورة أو الكشف كما يطبعه المزوّد. أحرف لاتينية وأرقام و . _ : - فقط."),
  revision: (l: Locale) => t(l, "Document revision", "문서 리비전", "نسخة المستند"),
  revisionHint: (l: Locale) =>
    t(l, "1 for the first issue of the document. Use the next number for a corrected document; a revision can be reviewed once.",
      "문서의 첫 발행은 1입니다. 정정된 문서는 다음 번호를 쓰세요. 한 리비전은 한 번만 확인할 수 있습니다.",
      "1 للإصدار الأول من المستند. استخدم الرقم التالي لمستند مصحَّح؛ لا تُراجع النسخة إلا مرة واحدة."),
  field: (l: Locale) => t(l, "Cost column compared", "비교할 비용 열", "عمود التكلفة المقارَن"),
  fieldHint: (l: Locale) =>
    t(l, "The billed cost column of this run (FOCUS: billed_cost). Other cost columns are refused.",
      "이 실행의 청구 비용 열입니다(FOCUS: billed_cost). 다른 비용 열은 거부됩니다.",
      "عمود التكلفة المفوترة لهذا التشغيل (FOCUS: billed_cost). تُرفض أعمدة التكلفة الأخرى."),
  currency: (l: Locale) => t(l, "Currency", "통화", "العملة"),
  currencyHint: (l: Locale) => t(l, "The document currency. Every row of the run must be in it.", "문서 통화입니다. 실행의 모든 행이 이 통화여야 합니다.", "عملة المستند. يجب أن تكون كل صفوف التشغيل بها."),
  total: (l: Locale) => t(l, "Document total", "문서 합계", "إجمالي المستند"),
  totalHint: (l: Locale) =>
    t(l, "Exactly as printed, with a dot for decimals and no thousands separators, for example 1234.56. It is kept as entered, never rounded.",
      "표기된 그대로 입력하세요. 소수점은 점(.)이고 천 단위 구분 기호는 쓰지 않습니다(예: 1234.56). 입력값 그대로 보관하며 반올림하지 않습니다.",
      "كما هو مطبوع تمامًا، بنقطة للكسور العشرية ومن دون فواصل الآلاف، مثل 1234.56. يُحفظ كما أُدخل ولا يُقرَّب أبدًا."),
  totalInvalid: (l: Locale) => t(l, "Enter a decimal number such as 1234.56, without spaces or separators.", "1234.56처럼 공백이나 구분 기호 없는 십진수를 입력하세요.", "أدخل عددًا عشريًا مثل 1234.56 من دون مسافات أو فواصل."),
  revisionInvalid: (l: Locale) => t(l, "Enter a whole number from 1 to 999999.", "1부터 999999까지의 정수를 입력하세요.", "أدخل عددًا صحيحًا من 1 إلى 999999."),
  note: (l: Locale) =>
    t(l, "You prepare the review; you cannot confirm it yourself. A refused attempt keeps its review ID, so the next attempt uses a new one.",
      "이 확인을 준비한 사람은 직접 확인할 수 없습니다. 거부된 시도는 확인 대상 ID를 그대로 차지하므로 다음 시도에는 새 ID를 씁니다.",
      "أنت تُعِدّ المراجعة ولا يمكنك تأكيدها بنفسك. تحتفظ المحاولة المرفوضة بمعرّف المراجعة، لذا تستخدم المحاولة التالية معرّفًا جديدًا."),
  readFailed: (l: Locale) => t(l, "The run's cost columns could not be read. Try again.", "실행의 비용 열을 읽지 못했습니다. 다시 시도하세요.", "تعذّرت قراءة أعمدة التكلفة للتشغيل. حاول مجددًا."),
  noCost: (l: Locale) => t(l, "This run has no cost column with a sum, so it cannot be compared.", "이 실행에는 합계가 있는 비용 열이 없어 비교할 수 없습니다.", "لا يحتوي هذا التشغيل على عمود تكلفة له مجموع، لذا لا يمكن مقارنته."),
  refusedTitle: (l: Locale) => t(l, "Not prepared", "준비되지 않음", "لم تُعَدّ"),
  preparedMatch: (l: Locale) =>
    t(l, "The input review is prepared and the total matches the counted run. Send this review link or review ID to a second person who holds Confirm input data.",
      "입력 데이터 확인을 준비했고 합계가 집계 대상 실행과 일치합니다. 입력 데이터 확인 권한이 있는 다른 사람에게 이 확인 링크나 확인 대상 ID를 보내세요.",
      "أُعدّت مراجعة الإدخال ويتطابق الإجمالي مع التشغيل المحتسب. أرسل رابط المراجعة هذا أو معرّف المراجعة إلى شخص ثانٍ لديه صلاحية تأكيد بيانات الإدخال."),
  preparedDifference: (l: Locale) =>
    t(l, "The input review is prepared but blocked: the entered total differs from the counted run, so it cannot be confirmed. Check the provider document. If the total was mistyped, prepare again with the next document revision; this revision stays recorded.",
      "입력 데이터 확인을 준비했지만 보류되었습니다. 입력한 합계가 집계 대상 실행과 달라 확인할 수 없습니다. 공급사 문서를 확인하세요. 합계를 잘못 입력했다면 다음 문서 리비전으로 다시 준비하세요. 이번 리비전은 기록에 남습니다.",
      "أُعدّت مراجعة الإدخال لكنها موقوفة: الإجمالي المُدخل يختلف عن التشغيل المحتسب، لذا لا يمكن تأكيدها. راجع مستند المزوّد. إن أُدخل الإجمالي خطأً فأعِدّها مجددًا بنسخة المستند التالية؛ تبقى هذه النسخة مسجّلة."),
  openReview: (l: Locale) => t(l, "Review link for the confirmer", "확인자에게 보낼 확인 링크", "رابط المراجعة للمؤكِّد"),
  unexpected: (l: Locale) =>
    t(l, "The server answered, but the answer did not describe this review. Open Reconciliation to check whether it was prepared before trying again.",
      "서버가 응답했지만 이 확인 대상을 설명하지 않았습니다. 다시 시도하기 전에 대사 화면에서 준비되었는지 확인하세요.",
      "ردّ الخادم لكن الرد لم يصف هذه المراجعة. افتح المطابقة للتحقق مما إذا أُعدّت قبل المحاولة مجددًا."),
  refusal: {
    entry: (l: Locale) => t(l, "The entry was refused. Check:", "입력이 거부되었습니다. 다음을 확인하세요.", "رُفض الإدخال. تحقّق مما يلي:"),
    stale: (l: Locale) => t(l, "Refused because something changed. This form is closed. Check:", "변경 사항이 있어 거부되었습니다. 이 양식은 닫혔습니다. 다음을 확인하세요.", "رُفض لأن شيئًا تغيّر. أُغلق هذا النموذج. تحقّق مما يلي:"),
    limit: (l: Locale) =>
      t(l, "The reconciliation store has reached its limit, so no review can be prepared now. Ask the installation operator to check the server.",
        "대사 저장소가 한도에 도달해 지금은 확인을 준비할 수 없습니다. 설치 운영자에게 서버 확인을 요청하세요.",
        "بلغ مخزن المطابقة حده، لذا لا يمكن إعداد مراجعة الآن. اطلب من مشغّل التثبيت فحص الخادم."),
    denied: (l: Locale) =>
      t(l, "You cannot prepare input reviews. It needs the Run reconciliation permission in this workspace, signed in as a person. Ask an installation administrator.",
        "입력 데이터 확인을 준비할 수 없습니다. 이 업무 공간에서 대사 실행 권한이 필요하며 사람 계정으로 로그인해야 합니다. 설치 관리자에게 요청하세요.",
        "لا يمكنك إعداد مراجعات الإدخال. يلزم إذن تشغيل المطابقة في مساحة العمل هذه مع تسجيل الدخول كشخص. اطلب ذلك من مسؤول التثبيت."),
    busy: (l: Locale) =>
      t(l, "The service could not check the run now. Nothing was prepared. Try again in a moment.",
        "서비스가 지금 실행을 확인하지 못했습니다. 준비된 것은 없습니다. 잠시 후 다시 시도하세요.",
        "تعذّر على الخدمة فحص التشغيل الآن. لم يُعَدّ شيء. حاول مجددًا بعد لحظة."),
    conflict: (l: Locale) =>
      t(l, "Something changed on the server while this was sent. Go back and send it again; the current revision is read first.",
        "보내는 동안 서버에서 변경이 있었습니다. 돌아가서 다시 보내세요. 현재 리비전을 먼저 읽습니다.",
        "تغيّر شيء على الخادم أثناء الإرسال. ارجع وأرسله مجددًا؛ تُقرأ النسخة الحالية أولًا."),
    unsupported: (l: Locale) =>
      t(l, "This server does not offer input reviews. Ask the installation operator.",
        "이 서버는 입력 데이터 확인을 제공하지 않습니다. 설치 운영자에게 문의하세요.",
        "لا يوفّر هذا الخادم مراجعات الإدخال. اسأل مشغّل التثبيت."),
  },
  checks: {
    entry: (l: Locale) => [
      t(l, "The column is the billed cost column of this run (FOCUS: billed_cost).", "열이 이 실행의 청구 비용 열인지(FOCUS: billed_cost)", "العمود هو عمود التكلفة المفوترة لهذا التشغيل (FOCUS: billed_cost)."),
      t(l, "The total has no more decimal places than the run's amounts.", "합계의 소수 자릿수가 실행 금액보다 많지 않은지", "لا يزيد عدد المنازل العشرية في الإجمالي على مبالغ التشغيل."),
      t(l, "Every row of the run is in the chosen currency.", "실행의 모든 행이 고른 통화인지", "كل صفوف التشغيل بالعملة المختارة."),
    ],
    stale: (l: Locale) => [
      t(l, "Read the counted run again: is it still counted and usable?", "집계 대상 실행을 다시 조회하세요. 여전히 사용할 수 있는 집계 대상인지", "اقرأ التشغيل المحتسب مجددًا: هل ما زال محتسبًا وقابلًا للاستخدام؟"),
      t(l, "Is this document revision already in another review? Then use the next revision.", "이 문서 리비전이 이미 다른 확인에 쓰였는지. 그렇다면 다음 리비전을 쓰세요.", "هل نسخة المستند هذه في مراجعة أخرى؟ إذن استخدم النسخة التالية."),
      t(l, "Open the form again: a new review ID is used.", "양식을 다시 여세요. 새 확인 대상 ID를 씁니다.", "افتح النموذج مجددًا: يُستخدم معرّف مراجعة جديد."),
    ],
  },
  fieldRefused: {
    document: (l: Locale) => t(l, "Use letters, digits and . _ : - only, up to 128.", "영문자, 숫자와 . _ : - 만 최대 128자까지 쓸 수 있습니다.", "استخدم أحرفًا لاتينية وأرقامًا و . _ : - فقط، حتى 128."),
    document_revision: (l: Locale) => t(l, "Enter a whole number from 1 to 999999.", "1부터 999999까지의 정수를 입력하세요.", "أدخل عددًا صحيحًا من 1 إلى 999999."),
    currency: (l: Locale) => t(l, "Choose the currency of the run's rows.", "실행 행의 통화를 고르세요.", "اختر عملة صفوف التشغيل."),
    field: (l: Locale) => t(l, "Choose the billed cost column (FOCUS: billed_cost).", "청구 비용 열을 고르세요(FOCUS: billed_cost).", "اختر عمود التكلفة المفوترة (FOCUS: billed_cost)."),
    total: (l: Locale) => t(l, "Enter the total exactly as printed, as a decimal number.", "합계를 표기된 그대로 십진수로 입력하세요.", "أدخل الإجمالي كما هو مطبوع تمامًا كعدد عشري."),
  },
};
