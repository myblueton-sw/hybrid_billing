import type { Locale } from "../shared/types";
import { local, type Tr } from "./copy";

const purposes: Record<string, Tr> = {
  U01: ["선택한 범위의 수집된 클라우드 비용을 월·공급사·계정별로 확인합니다.", "See collected cloud costs by month, provider and account for the selected scope.", "اطّلع على تكاليف السحابة المجمّعة حسب الشهر والمزوّد والحساب للنطاق المحدد."],
  U02: ["정산 주기별로 차단·기한 초과·완료된 마감 대상과 담당자를 확인합니다.", "Track which closing targets in a settlement cycle are blocked, overdue or complete, and who owns each.", "تابع أهداف الإقفال المحظورة أو المتأخرة أو المكتملة في دورة التسوية ومسؤول كل منها."],
  S01: ["조회 권한이 있는 등록된 원천 연결과 지원 범위를 확인합니다.", "See the registered source connections you may view and what each supports.", "اطّلع على اتصالات المصادر المسجلة المسموح لك بعرضها وما يدعمه كل منها."],
  S02: ["새 클라우드 청구 원천을 단계별로 설정하고 개통을 위해 인계합니다.", "Set up a new cloud billing source step by step and hand it over for activation.", "اضبط مصدر فوترة سحابياً جديداً خطوة بخطوة وسلّمه للتفعيل."],
  S03: ["수신된 원천 파일, 격리된 파일, 기간별 완전성을 확인합니다.", "Check received source files, quarantined files and whether each period is complete.", "تحقّق من ملفات المصدر المستلمة والملفات المعزولة واكتمال كل فترة."],
  S04: ["정규화된 비용·사용량 행과 이를 만든 실행을 확인합니다.", "Inspect normalized cost and usage rows and the runs that produced them.", "افحص صفوف التكلفة والاستخدام الموحدة والتشغيلات التي أنتجتها."],
  S05: ["수집 데이터의 근거가 되는 원본 파일과 보존된 증빙을 찾습니다.", "Find the original source files and preserved evidence behind collected data.", "اعثر على ملفات المصدر الأصلية والأدلة المحفوظة وراء البيانات المجمّعة."],
  S06: ["원천 입력을 비교하고 차이를 해소한 뒤 계산용 입력으로 확정합니다.", "Compare source inputs, resolve differences and publish inputs for calculation.", "قارن مدخلات المصدر وعالج الفروق وانشر المدخلات للحساب."],
  B01: ["배분 전 인프라 원가가 어떻게 구성되는지 확인합니다.", "See how infrastructure costs are composed before they are allocated.", "اطّلع على مكوّنات تكلفة البنية التحتية قبل توزيعها."],
  B02: ["자산과 기록된 계측값을 확인합니다.", "Review assets and the measurements recorded for them.", "راجع الأصول والقياسات المسجّلة لها."],
  B03: ["공유 비용을 조직·계약에 나누는 방식을 정의합니다.", "Define how shared costs are split across organizations and contracts.", "حدّد طريقة توزيع التكاليف المشتركة على المؤسسات والعقود."],
  B04: ["사용량과 원가에 적용할 판매 요금을 설정합니다.", "Set the sales prices applied to usage and costs.", "اضبط أسعار البيع المطبقة على الاستخدام والتكاليف."],
  B05: ["계산에 쓰는 환율과 반올림 규칙을 설정합니다.", "Set the exchange rates and rounding rules used in calculation.", "اضبط أسعار الصرف وقواعد التقريب المستخدمة في الحساب."],
  B06: ["약정 구매와 혜택 적용 방식을 확인합니다.", "Track commitment purchases and how their benefits are applied.", "تابع مشتريات الالتزام وكيفية تطبيق منافعها."],
  B07: ["Marketplace 거래와 청구 반영 방식을 확인합니다.", "Review marketplace transactions and how they enter billing.", "راجع معاملات السوق وكيفية دخولها في الفوترة."],
  B08: ["청구 계산을 실행하고 변경 전후 결과를 비교합니다.", "Run billing calculations and compare results before and after a change.", "شغّل احتساب الفوترة وقارن النتائج قبل التغيير وبعده."],
  B09: ["승인이 필요한 요청을 검토하고 결정을 기록합니다.", "Review requests that need approval and record your decision.", "راجع الطلبات التي تحتاج إلى موافقة وسجّل قرارك."],
  I01: ["기간·법인별로 발행된 인보이스와 내부 명세를 조회합니다.", "Look up issued invoices and internal statements by period and entity.", "ابحث عن الفواتير الصادرة والبيانات الداخلية حسب الفترة والكيان."],
  M01: ["사용자를 만들고 초대를 관리하며 접근을 회수합니다.", "Create users, manage invitations and revoke access.", "أنشئ المستخدمين وأدر الدعوات وألغِ الوصول."],
  P02: ["이 업무 공간의 API 클라이언트, 모듈, 전달 채널을 관리합니다.", "Manage API clients, modules and delivery channels for this workspace.", "أدر عملاء واجهة البرمجة والوحدات وقنوات التسليم لمساحة العمل هذه."],
  P04: ["증빙 보존 조치, 보관 기간, 삭제 요청을 관리합니다.", "Manage evidence holds, retention and deletion requests.", "أدر حجوزات الأدلة والاحتفاظ وطلبات الحذف."],
};

export function purposeOf(l: Locale, id: string): string | undefined {
  const found = purposes[id];
  return found ? local(l, found) : undefined;
}
