import type { Locale } from "../shared/types";
import type { OperatingProfile } from "../service/api";
import { local, type Tr } from "./copy";

const purposes: Record<string, Tr> = {
  U01: ["월별 청구 금액과 승인 대기 건, 마감 기한을 확인합니다.", "Check monthly charges, pending approvals and closing deadlines.", "راجع رسوم الشهر والاعتمادات المعلّقة ومواعيد الإقفال."],
  U02: ["월별 마감 단계와 기한, 고객별 진행 상황을 읽기 전용으로 보여 주고 청구 실행의 해당 월로 연결합니다.", "See each month's closing steps, due dates and progress per customer, read-only, with links to the month in Bill runs.", "اعرض خطوات الإقفال لكل شهر ومواعيد استحقاقها وتقدّم كل عميل للقراءة فقط، مع روابط إلى الشهر في تشغيلات الفوترة."],
  S01: ["연결된 비용 데이터 원천과 수집 범위를 확인합니다.", "Review connected cost sources and their collection scope.", "راجع مصادر التكلفة المتصلة ونطاق جمع البيانات."],
  S02: ["새 클라우드 청구 원천을 단계별로 설정하고 개통을 위해 인계합니다.", "Set up a new cloud billing source step by step and hand it over for activation.", "اضبط مصدر فوترة سحابياً جديداً خطوة بخطوة وسلّمه للتفعيل."],
  S03: ["받은 파일을 점검하고 청구 기간별 누락이나 충돌을 확인합니다.", "Check received files for gaps and conflicts by billing period.", "راجع الملفات المستلمة وتحقّق من النواقص والتعارضات حسب فترة الفوترة."],
  S04: ["월별 원천 비용을 공급자와 계정별로 비교하고 세부 내역을 확인합니다.", "Compare monthly source costs by provider and account and inspect the underlying records.", "قارن تكاليف المصدر الشهرية حسب المزوّد والحساب وراجع السجلات."],
  S05: ["수집 데이터의 근거가 되는 원본 파일과 보존된 증빙을 찾습니다.", "Find the original source files and preserved evidence behind collected data.", "اعثر على ملفات المصدر الأصلية والأدلة المحفوظة وراء البيانات المجمّعة."],
  S06: ["원천 입력을 비교하고 차이를 해소한 뒤 계산용 입력으로 확정합니다.", "Compare source inputs, resolve differences and publish inputs for calculation.", "قارن مدخلات المصدر وعالج الفروق وانشر المدخلات للحساب."],
  B01: ["인프라 원가를 배분하기 전에 비용 구성을 검토합니다.", "Review infrastructure costs before allocating them.", "راجع تفاصيل تكاليف البنية التحتية قبل توزيعها."],
  B02: ["VM 수집, 자산, 일별 사용 기록, 귀속과 사용량 명세를 확인합니다.", "Review VM collection, assets, daily usage records, attribution and usage statements.", "راجع جمع الأجهزة الافتراضية والأصول وسجلات الاستخدام اليومية والإسناد وكشوف الاستخدام."],
  B03: ["공유 비용을 어떤 조직과 계약에 배분하는지 확인합니다.", "Check which organizations and contracts receive shared costs.", "راجع المؤسسات والعقود التي تُوزَّع عليها التكاليف المشتركة."],
  B04: ["사용량이나 원가를 기준으로 판매 요율을 설정합니다.", "Set selling rates based on usage or cost.", "حدّد أسعار البيع على أساس الاستخدام أو التكلفة."],
  B05: ["청구 금액 계산에 적용할 환율과 반올림 방식을 설정합니다.", "Set exchange rates and rounding rules for billing.", "حدّد أسعار الصرف وقواعد التقريب المستخدمة في الفوترة."],
  B06: ["약정 구매 내역과 각 약정의 혜택 적용 방식을 확인합니다.", "Review purchased commitments and how their benefits apply.", "راجع الالتزامات المشتراة وكيفية تطبيق مزاياها."],
  B07: ["Marketplace 거래 후보와 원천 근거를 확인합니다.", "Review potential marketplace transactions and their source records.", "راجع معاملات السوق المحتملة وسجلاتها المصدرية."],
  B08: ["고객별 청구 금액을 검토하고 월 마감을 막는 사유를 확인합니다.", "Review customer charges and see what prevents closing the month.", "راجع رسوم العملاء وأسباب تعذّر إقفال الشهر."],
  B09: ["요청별 금액과 근거를 확인한 후 승인하거나 반려합니다.", "Check the amounts and evidence before approving or rejecting a request.", "راجع المبالغ والمستندات الداعمة قبل اعتماد الطلب أو رفضه."],
  I01: ["고객과 청구 월을 선택해 청구 항목, 세금, 총액을 확인합니다.", "Review invoice items, tax and totals by customer and month.", "راجع بنود الفاتورة والضرائب والإجمالي حسب العميل والشهر."],
  M01: ["사용자를 초대하고 계정과 접근 권한을 관리합니다.", "Invite users and manage accounts and access.", "ادعُ المستخدمين وأدر الحسابات وصلاحيات الوصول."],
  P02: ["외부 시스템과 연결할 API 클라이언트, 모듈, 전달 채널을 관리합니다.", "Manage API clients, modules and delivery channels for connected systems.", "أدر عملاء واجهات البرمجة والوحدات وقنوات التسليم للأنظمة المتصلة."],
  P04: ["증빙 보존 조치, 보관 기간, 삭제 요청을 관리합니다.", "Manage evidence holds, retention and deletion requests.", "أدر حجوزات الأدلة والاحتفاظ وطلبات الحذف."],
  L01: ["업무 공간에 로그인하고 2단계 인증으로 본인을 확인합니다.", "Sign in to your workspace and confirm your identity with a second factor.", "سجّل الدخول إلى مساحة عملك وأكّد هويتك بعامل تحقق ثانٍ."],
  L02: ["초대를 수락하거나 새 업무 공간을 활성화하고 로그인 방법을 설정합니다.", "Accept an invitation or activate a new workspace and set up how you sign in.", "اقبل دعوة أو فعّل مساحة عمل جديدة واضبط طريقة تسجيل دخولك."],
  L03: ["로그인 수단을 잃었을 때 접근을 복구하거나 승인된 긴급 접근을 사용합니다.", "Regain access after losing a sign-in method, or use approved emergency access.", "استعد الوصول بعد فقدان وسيلة تسجيل الدخول، أو استخدم الوصول الطارئ المعتمد."],
  U03: ["나에게 배정된 작업과 받은 알림을 확인합니다.", "See the tasks assigned to you and the notifications sent to you.", "اطّلع على المهام المسندة إليك والإشعارات المرسلة إليك."],
  U04: ["점검에서 발견된 비정상 청구 결과를 검토하고 처리 결과를 기록합니다.", "Review unusual billing results found by checks and record how each was resolved.", "راجع نتائج الفوترة غير المعتادة التي كشفتها الفحوصات وسجّل كيفية معالجة كل منها."],
  O01: ["조직별 계정과 그룹을 찾고 변경 이력을 확인합니다.", "Find accounts and groups by organization and review changes.", "ابحث عن الحسابات والمجموعات حسب المؤسسة وراجع التغييرات."],
  O02: ["조직·관계 변경을 계획하고 영향을 확인한 뒤 승인을 요청합니다.", "Plan a change to organizations or relationships, check its impact and send it for approval.", "خطّط لتغيير في المؤسسات أو العلاقات وتحقّق من أثره وأرسله للموافقة."],
  O03: ["고객에게 청구할 상품과 계약 기간, 청구 일정을 설정합니다.", "Set the products, contract dates and billing schedule for each customer.", "حدّد المنتجات ومدة العقد وجدول الفوترة لكل عميل."],
  O04: ["고객별 계약과 청구 현황을 확인하고 필요한 작업을 시작합니다.", "Review each customer’s contracts and charges, then open the next task.", "راجع عقود كل عميل ورسومه وانتقل إلى المهمة التالية."],
  B10: ["각 청구 금액이 적용·부분 적용·취소된 이력과 참조를 추적합니다.", "Trace how each charge was applied, partly applied or reversed, with its references.", "تتبّع كيفية تطبيق كل رسم أو تطبيقه جزئياً أو عكسه مع مراجعه."],
  B11: ["고객 잔액, 예약된 크레딧, 크레딧 문의를 확인하며, 조정 기록은 크레딧 서비스가 연결되지 않아 아직 사용할 수 없습니다.", "Check customer balances, reserved credits and credit cases; recording adjustments needs the credit service, which is not connected.", "تحقّق من أرصدة العملاء والائتمانات المحجوزة وحالات الائتمان؛ يتطلب تسجيل التعديلات خدمة الائتمان، وهي غير متصلة."],
  I02: ["ERP에 제출한 청구 금액과 반영 결과를 대조합니다.", "Compare submitted charges with the results recorded by the ERP.", "قارن الرسوم المرسلة بالنتائج المسجلة في نظام تخطيط الموارد."],
  I03: ["청구 파일을 후속 시스템에 인계하고 인계별 반영 결과를 확인합니다.", "Hand over billing files to downstream systems and check the outcome of each handoff.", "سلّم ملفات الفوترة إلى الأنظمة اللاحقة وتحقّق من نتيجة كل تسليم."],
  I04: ["고객에게 공개할 범위를 정하고 전달 패키지를 준비합니다.", "Decide what customers may see and prepare the packages delivered to them.", "حدّد ما يمكن للعملاء رؤيته وجهّز الحزم المرسلة إليهم."],
  R01: ["고객·공급자별 월간 원가와 청구액, 마진을 잠정·확정으로 구분해 비교합니다.", "Compare provisional and final monthly costs, charges and margins by customer and provider.", "قارن التكاليف والرسوم والهوامش الشهرية الأولية والنهائية حسب العميل والمزوّد."],
  R02: ["누가 언제 어떤 청구 기록을 바꿨는지와 그 결과를 찾습니다.", "Find who changed which billing records, when, and with what result.", "اعثر على من غيّر أي سجلات فوترة ومتى وبأي نتيجة."],
  A01: ["Assistant에게 업무 계획을 요청하고 제안된 단계와 결과를 검토합니다.", "Ask the assistant to plan work, then review its proposed steps and results.", "اطلب من المساعد تخطيط العمل، ثم راجع الخطوات المقترحة والنتائج."],
  M02: ["ID 제공자와 사용자가 지켜야 할 로그인 규칙을 설정합니다.", "Configure identity providers and the sign-in rules users must meet.", "اضبط مزوّدي الهوية وقواعد تسجيل الدخول التي يجب أن يستوفيها المستخدمون."],
  M03: ["역할과 위임을 부여하고 사용자별 실제 접근 권한을 확인합니다.", "Assign roles and delegations and see the access each user actually has.", "امنح الأدوار والتفويضات واطّلع على الوصول الفعلي لكل مستخدم."],
  M04: ["다른 시스템이 사용하는 서비스 계정과 자격 증명을 관리합니다.", "Manage the service accounts that other systems use, and their credentials.", "أدر حسابات الخدمة التي تستخدمها الأنظمة الأخرى وبيانات اعتمادها."],
  M05: ["내 로그인 수단, 복구 수단, 세션, 알림을 관리합니다.", "Manage your own sign-in methods, recovery options, sessions and notifications.", "أدر وسائل تسجيل دخولك وخيارات الاسترداد والجلسات والإشعارات الخاصة بك."],
  P01: ["설치 계획과 진단 결과를 검토하고 필요한 지원을 요청합니다.", "Review installation plans and diagnostics before requesting support.", "راجع خطة التثبيت ونتائج التشخيص واطلب الدعم عند الحاجة."],
  P03: ["복구·이관 전에 백업, 격리, 대사 상태를 확인하고 중단된 실행을 재개합니다.", "Check backups, isolation and reconciliation before recovery or migration, and resume interrupted runs.", "تحقّق من النسخ الاحتياطية والعزل والمطابقة قبل الاسترداد أو الترحيل، واستأنف التشغيلات المتوقفة."],
  P05: ["지원되는 환경 조합과 출시별로 기록된 증거를 확인합니다.", "See which environments are supported and the evidence recorded for each release.", "اطّلع على البيئات المدعومة والأدلة المسجّلة لكل إصدار."],
  P06: ["예제 데이터로 준비된 데모 시나리오를 실행하고 결과를 확인합니다.", "Run prepared demo scenarios on sample data and review their results.", "شغّل سيناريوهات العرض المعدّة على بيانات تجريبية وراجع نتائجها."],
  P07: ["라이선스 권한, 오프라인 활성화, 제3자 고지를 확인합니다.", "Check licence entitlements, offline activation and third-party notices.", "تحقّق من استحقاقات الترخيص والتفعيل دون اتصال وإشعارات الأطراف الثالثة."],
  C01: ["우리 조직의 현재 청구 금액, 사용량, 알림을 확인합니다.", "See current charges, usage and notices for your organization.", "اطّلع على الرسوم والاستخدام والإشعارات الحالية لمؤسستك."],
  C02: ["인보이스와 명세의 상세·사용량을 확인하고 내려받습니다.", "Find your invoices and statements, check their details and usage, and download them.", "اعثر على فواتيرك وبياناتك، وتحقّق من تفاصيلها واستخدامها، ونزّلها."],
  C03: ["청구 관련 문의를 남기고 답변과 처리 결과를 확인합니다.", "Ask a billing question, follow the replies and see how it was resolved.", "اطرح سؤالاً عن الفوترة وتابع الردود واطّلع على كيفية حلّه."],
};

const modePurposes: Partial<Record<OperatingProfile, Record<string, Tr>>> = {
  single_enterprise: {
    B08: ["월 마감 전에 부서별 내부 청구 금액과 승인 상태를 확인합니다.", "Review department charges and approvals before closing the month.", "راجع رسوم الأقسام والموافقات قبل إقفال الشهر."],
    I01: ["월·부서별 내부 비용 청구 명세서를 조회합니다.", "Look up chargeback statements by month and department.", "ابحث عن كشوف التحميل الداخلي للتكاليف حسب الشهر والقسم."],
    R01: ["월·부서·공급자별 비용, 내부 청구와 환산 차이를 확정과 잠정으로 나누어 조회합니다.", "See cost, charged-back amounts and the FX difference by month, department and provider, with final and provisional figures kept apart.", "اطّلع على التكلفة والمبالغ المحمَّلة داخليًا وفرق التحويل حسب الشهر والقسم والمزوّد، مع فصل الأرقام النهائية عن المؤقتة."],
    O04: ["부서별 계정, 계약, 요금, 월별 청구와 승인을 한곳에서 조회하고, 변경은 각 담당 화면에서 합니다.", "See each department's accounts, contract, pricing, monthly charges and approvals in one place; each change opens on its own screen.", "اطّلع في مكان واحد على حسابات كل قسم وعقده وتسعيره ورسومه الشهرية وموافقاته؛ يُفتح كل تغيير في شاشته الخاصة."],
  },
  group: {
    B08: ["월 마감 전에 계열사별 청구 금액과 승인 상태를 확인합니다.", "Review group company charges and approvals before closing the month.", "راجع رسوم شركات المجموعة والموافقات قبل إقفال الشهر."],
    I01: ["월·계열사별 청구서·내부 명세서를 조회합니다.", "Look up invoices and internal statements by month and group company.", "ابحث عن الفواتير والكشوف الداخلية حسب الشهر والشركة."],
    R01: ["월·계열사·공급자별 비용, 청구, 마진과 환산 차이를 확정과 잠정으로 나누어 조회합니다.", "See cost, charge, margin and the FX difference by month, group company and provider, with final and provisional figures kept apart.", "اطّلع على التكلفة والرسوم والهامش وفرق التحويل حسب الشهر والشركة والمزوّد، مع فصل الأرقام النهائية عن المؤقتة."],
    O04: ["계열사별 계정, 계약, 요금, 월별 청구와 승인을 한곳에서 조회하고, 변경은 각 담당 화면에서 합니다.", "See each group company's accounts, contract, pricing, monthly charges and approvals in one place; each change opens on its own screen.", "اطّلع في مكان واحد على حسابات كل شركة في المجموعة وعقدها وتسعيرها ورسومها الشهرية وموافقاتها؛ يُفتح كل تغيير في شاشته الخاصة."],
  },
};
export function purposeOf(l: Locale, id: string, mode: OperatingProfile = "msp"): string | undefined {
  const found = modePurposes[mode]?.[id] ?? purposes[id];
  return found ? local(l, found) : undefined;
}
