import type { Locale } from "../shared/types";
import type { OperatingProfile } from "../service/api";
import { local, type Tr } from "./copy";

const purposes: Record<string, Tr> = {
  U01: ["이 달의 통화별 금액과 처리할 일을 확인하고, 작업할 화면을 엽니다.", "See this month's money per currency and what needs action, and open the screen where the work is done.", "اطّلع على مبالغ هذا الشهر لكل عملة وما يتطلّب إجراءً، وافتح الشاشة التي يُنجز فيها العمل."],
  U02: ["월별 마감 단계와 기한, 고객별 진행 상황을 읽기 전용으로 보여 주고 청구 실행의 해당 월로 연결합니다.", "See each month's closing steps, due dates and progress per customer, read-only, with links to the month in Bill runs.", "اعرض خطوات الإقفال لكل شهر ومواعيد استحقاقها وتقدّم كل عميل للقراءة فقط، مع روابط إلى الشهر في تشغيلات الفوترة."],
  S01: ["조회 권한이 있는 등록된 원천 연결과 지원 범위를 확인합니다.", "See the registered source connections you may view and what each supports.", "اطّلع على اتصالات المصادر المسجلة المسموح لك بعرضها وما يدعمه كل منها."],
  S02: ["새 클라우드 청구 원천을 단계별로 설정하고 개통을 위해 인계합니다.", "Set up a new cloud billing source step by step and hand it over for activation.", "اضبط مصدر فوترة سحابياً جديداً خطوة بخطوة وسلّمه للتفعيل."],
  S03: ["수신된 원천 파일, 격리된 파일, 기간별 완전성을 확인합니다.", "Check received source files, quarantined files and whether each period is complete.", "تحقّق من ملفات المصدر المستلمة والملفات المعزولة واكتمال كل فترة."],
  S04: ["수집된 원천 비용을 월·공급사·계정별로 살펴보고, 그 바탕이 된 행과 실행을 확인합니다.", "Explore collected source costs by month, provider and account, and inspect the rows and runs behind them.", "استكشف تكاليف المصدر المجمعة حسب الشهر والمزود والحساب، وافحص الصفوف والتشغيلات التي تستند إليها."],
  S05: ["수집 데이터의 근거가 되는 원본 파일과 보존된 증빙을 찾습니다.", "Find the original source files and preserved evidence behind collected data.", "اعثر على ملفات المصدر الأصلية والأدلة المحفوظة وراء البيانات المجمّعة."],
  S06: ["원천 입력을 비교하고 차이를 해소한 뒤 계산용 입력으로 확정합니다.", "Compare source inputs, resolve differences and publish inputs for calculation.", "قارن مدخلات المصدر وعالج الفروق وانشر المدخلات للحساب."],
  B01: ["배분 전 인프라 원가가 어떻게 구성되는지 확인합니다.", "See how infrastructure costs are composed before they are allocated.", "اطّلع على مكوّنات تكلفة البنية التحتية قبل توزيعها."],
  B02: ["VM 수집, 자산, 일별 사용 기록, 귀속과 사용량 명세를 확인합니다.", "Review VM collection, assets, daily usage records, attribution and usage statements.", "راجع جمع الأجهزة الافتراضية والأصول وسجلات الاستخدام اليومية والإسناد وكشوف الاستخدام."],
  B03: ["공유 비용을 조직·계약에 나누는 방식을 정의합니다.", "Define how shared costs are split across organizations and contracts.", "حدّد طريقة توزيع التكاليف المشتركة على المؤسسات والعقود."],
  B04: ["사용량과 원가에 적용할 판매 요금을 설정합니다.", "Set the sales prices applied to usage and costs.", "اضبط أسعار البيع المطبقة على الاستخدام والتكاليف."],
  B05: ["계산에 쓰는 환율과 반올림 규칙을 설정합니다.", "Set the exchange rates and rounding rules used in calculation.", "اضبط أسعار الصرف وقواعد التقريب المستخدمة في الحساب."],
  B06: ["약정 구매와 혜택 적용 방식을 확인합니다.", "Track commitment purchases and how their benefits are applied.", "تابع مشتريات الالتزام وكيفية تطبيق منافعها."],
  B07: ["Marketplace 거래와 청구 반영 방식을 확인합니다.", "Review marketplace transactions and how they enter billing.", "راجع معاملات السوق وكيفية دخولها في الفوترة."],
  B08: ["월 마감 전에 고객별 청구 금액과 승인 상태를 확인합니다.", "Review customer charges and approvals before closing the month.", "راجع رسوم العملاء والموافقات قبل إقفال الشهر."],
  B09: ["승인이 필요한 요청을 검토하고 결정을 기록합니다.", "Review requests that need approval and record your decision.", "راجع الطلبات التي تحتاج إلى موافقة وسجّل قرارك."],
  I01: ["월·고객별 청구서를 조회합니다.", "Look up invoices by month and customer.", "ابحث عن الفواتير حسب الشهر والعميل."],
  M01: ["사용자를 만들고 초대를 관리하며 접근을 회수합니다.", "Create users, manage invitations and revoke access.", "أنشئ المستخدمين وأدر الدعوات وألغِ الوصول."],
  P02: ["이 업무 공간의 API 클라이언트, 모듈, 전달 채널을 관리합니다.", "Manage API clients, modules and delivery channels for this workspace.", "أدر عملاء واجهة البرمجة والوحدات وقنوات التسليم لمساحة العمل هذه."],
  P04: ["증빙 보존 조치, 보관 기간, 삭제 요청을 관리합니다.", "Manage evidence holds, retention and deletion requests.", "أدر حجوزات الأدلة والاحتفاظ وطلبات الحذف."],
  L01: ["업무 공간에 로그인하고 2단계 인증으로 본인을 확인합니다.", "Sign in to your workspace and confirm your identity with a second factor.", "سجّل الدخول إلى مساحة عملك وأكّد هويتك بعامل تحقق ثانٍ."],
  L02: ["초대를 수락하거나 새 업무 공간을 활성화하고 로그인 방법을 설정합니다.", "Accept an invitation or activate a new workspace and set up how you sign in.", "اقبل دعوة أو فعّل مساحة عمل جديدة واضبط طريقة تسجيل دخولك."],
  L03: ["로그인 수단을 잃었을 때 접근을 복구하거나 승인된 긴급 접근을 사용합니다.", "Regain access after losing a sign-in method, or use approved emergency access.", "استعد الوصول بعد فقدان وسيلة تسجيل الدخول، أو استخدم الوصول الطارئ المعتمد."],
  U03: ["나에게 배정된 작업과 받은 알림을 확인합니다.", "See the tasks assigned to you and the notifications sent to you.", "اطّلع على المهام المسندة إليك والإشعارات المرسلة إليك."],
  U04: ["점검에서 발견된 비정상 청구 결과를 검토하고 처리 결과를 기록합니다.", "Review unusual billing results found by checks and record how each was resolved.", "راجع نتائج الفوترة غير المعتادة التي كشفتها الفحوصات وسجّل كيفية معالجة كل منها."],
  O01: ["조직 구조와 계정·그룹, 그리고 시간에 따른 변경을 탐색합니다.", "Browse the organization tree, its accounts and groups, and how they changed over time.", "تصفّح شجرة المؤسسات وحساباتها ومجموعاتها وتغيّرها عبر الوقت."],
  O02: ["조직·관계 변경을 계획하고 영향을 확인한 뒤 승인을 요청합니다.", "Plan a change to organizations or relationships, check its impact and send it for approval.", "خطّط لتغيير في المؤسسات أو العلاقات وتحقّق من أثره وأرسله للموافقة."],
  O03: ["고객별 청구 방식을 정하는 계약 당사자·일정·상품·문서를 설정합니다.", "Set up the contract parties, schedules, products and documents that decide how each customer is billed.", "اضبط أطراف العقد وجداوله ومنتجاته ومستنداته التي تحدد طريقة فوترة كل عميل."],
  O04: ["고객별 계정, 계약, 요금, 월별 청구와 승인을 한곳에서 조회하고, 변경은 각 담당 화면에서 합니다.", "See each customer's accounts, contract, pricing, monthly charges and approvals in one place; each change opens on its own screen.", "اطّلع في مكان واحد على حسابات كل عميل وعقده وتسعيره ورسومه الشهرية وموافقاته؛ يُفتح كل تغيير في شاشته الخاصة."],
  B10: ["각 청구 금액이 적용·부분 적용·취소된 이력과 참조를 추적합니다.", "Trace how each charge was applied, partly applied or reversed, with its references.", "تتبّع كيفية تطبيق كل رسم أو تطبيقه جزئياً أو عكسه مع مراجعه."],
  B11: ["고객 잔액, 예약된 크레딧, 크레딧 문의를 확인하며, 조정 기록은 크레딧 서비스가 연결되지 않아 아직 사용할 수 없습니다.", "Check customer balances, reserved credits and credit cases; recording adjustments needs the credit service, which is not connected.", "تحقّق من أرصدة العملاء والائتمانات المحجوزة وحالات الائتمان؛ يتطلب تسجيل التعديلات خدمة الائتمان، وهي غير متصلة."],
  I02: ["청구 결과를 ERP로 제출하고 ERP가 반영한 내용을 확인합니다.", "Send billing results to the ERP and confirm what the ERP accepted.", "أرسل نتائج الفوترة إلى نظام ERP وتأكّد مما قبله."],
  I03: ["청구 파일을 후속 시스템에 인계하고 인계별 반영 결과를 확인합니다.", "Hand over billing files to downstream systems and check the outcome of each handoff.", "سلّم ملفات الفوترة إلى الأنظمة اللاحقة وتحقّق من نتيجة كل تسليم."],
  I04: ["고객에게 공개할 범위를 정하고 전달 패키지를 준비합니다.", "Decide what customers may see and prepare the packages delivered to them.", "حدّد ما يمكن للعملاء رؤيته وجهّز الحزم المرسلة إليهم."],
  R01: ["월·고객·공급자별 비용, 청구, 마진과 환산 차이를 확정과 잠정으로 나누어 조회합니다.", "See cost, charge, margin and the FX difference by month, customer and provider, with final and provisional figures kept apart.", "اطّلع على التكلفة والرسوم والهامش وفرق التحويل حسب الشهر والعميل والمزوّد، مع فصل الأرقام النهائية عن المؤقتة."],
  R02: ["누가 언제 어떤 청구 기록을 바꿨는지와 그 결과를 찾습니다.", "Find who changed which billing records, when, and with what result.", "اعثر على من غيّر أي سجلات فوترة ومتى وبأي نتيجة."],
  A01: ["Assistant에게 업무 계획을 요청하고 제안된 단계와 결과를 검토합니다.", "Ask the assistant to plan work, then review its proposed steps and results.", "اطلب من المساعد تخطيط العمل، ثم راجع الخطوات المقترحة والنتائج."],
  M02: ["ID 제공자와 사용자가 지켜야 할 로그인 규칙을 설정합니다.", "Configure identity providers and the sign-in rules users must meet.", "اضبط مزوّدي الهوية وقواعد تسجيل الدخول التي يجب أن يستوفيها المستخدمون."],
  M03: ["역할과 위임을 부여하고 사용자별 실제 접근 권한을 확인합니다.", "Assign roles and delegations and see the access each user actually has.", "امنح الأدوار والتفويضات واطّلع على الوصول الفعلي لكل مستخدم."],
  M04: ["다른 시스템이 사용하는 서비스 계정과 자격 증명을 관리합니다.", "Manage the service accounts that other systems use, and their credentials.", "أدر حسابات الخدمة التي تستخدمها الأنظمة الأخرى وبيانات اعتمادها."],
  M05: ["내 로그인 수단, 복구 수단, 세션, 알림을 관리합니다.", "Manage your own sign-in methods, recovery options, sessions and notifications.", "أدر وسائل تسجيل دخولك وخيارات الاسترداد والجلسات والإشعارات الخاصة بك."],
  P01: ["설치 계획과 진단 결과를 확인하고 이 설치에 대한 지원을 요청합니다.", "Check the installation plan and diagnostics, and request support for this installation.", "تحقّق من خطة التثبيت ونتائج التشخيص واطلب الدعم لهذا التثبيت."],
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
