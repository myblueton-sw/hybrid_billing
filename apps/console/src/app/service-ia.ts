import { titles, type Tr } from "../planning/copy";
import type { OperatingProfile } from "../service/api";
export type ByMode<T> = { msp: T } & Partial<Record<OperatingProfile, T>>;
export type ServiceSection = {
  key: string;
  label: ByMode<Tr>;
  screens: ByMode<readonly string[]>;
  direct?: boolean;
};
export function inMode<T>(value: ByMode<T>, mode: OperatingProfile): T {
  return value[mode] ?? value.msp;
}
export const serviceSections: readonly ServiceSection[] = [
  { key: "home", label: { msp: ["홈", "Home", "الرئيسية"] }, screens: { msp: ["U01"] }, direct: true },
  {
    key: "billing",
    label: { msp: ["청구", "Billing", "الفوترة"] },
    screens: { msp: ["B08", "B09", "I01", "B11", "I02"] },
  },
  {
    key: "customers",
    label: {
      msp: ["고객", "Customers", "العملاء"],
      single_enterprise: ["부서", "Departments", "الأقسام"],
      group: ["계열사", "Group companies", "شركات المجموعة"],
    },
    screens: {
      msp: ["O04", "O03", "O01"],
      single_enterprise: ["O04", "O01", "O03"],
      group: ["O01", "O04", "O03"],
    },
  },
  {
    key: "pricing",
    label: { msp: ["요금", "Pricing", "التسعير"] },
    screens: { msp: ["B04", "B05"] },
  },
  {
    key: "costs",
    label: { msp: ["비용", "Costs", "التكاليف"] },
    screens: {
      msp: ["S04", "B01", "B03", "B06", "B07"],
      single_enterprise: ["B03", "S04", "B01", "B06", "B07"],
    },
  },
  {
    key: "data",
    label: { msp: ["데이터 수집", "Data collection", "جمع البيانات"] },
    screens: { msp: ["S01", "S03"] },
  },
  { key: "reports", label: { msp: ["리포트", "Reports", "التقارير"] }, screens: { msp: ["R01"] }, direct: true },
  {
    key: "administration",
    label: { msp: ["관리 설정", "Administration", "الإدارة"] },
    screens: { msp: ["M01", "P02", "P01"] },
  },
];
export const contextualGroups = [
  { parent: "U01", screens: ["U04"] },
  { parent: "B08", screens: ["U02", "S06"] },
  { parent: "I01", screens: ["B10"] },
  { parent: "I02", screens: ["I03", "I04"] },
  { parent: "O01", screens: ["O02"] },
  { parent: "B01", screens: ["B02"] },
  { parent: "S01", screens: ["S02"] },
  { parent: "S03", screens: ["S05"] },
  { parent: "R01", screens: ["R02"] },
  { parent: "M01", screens: ["M02", "M03", "M04"] },
  { parent: "P01", screens: ["P03", "P04", "P05", "P06", "P07"] },
] as const;
export const outsideServiceNavigation = [
  "A01",
  "U03",
  "M05",
  "C01",
  "C02",
  "C03",
  "L01",
  "L02",
  "L03",
] as const;
export const screenLabels: Record<string, Tr> = {
  U01: ["홈", "Home", "الرئيسية"],
  U04: ["처리 필요 항목 전체", "All actions needed", "جميع الإجراءات المطلوبة"],
  U02: ["마감 관리", "Closing", "إدارة الإقفال"],
  B08: ["청구 실행", "Bill runs", "تشغيلات الفوترة"],
  S06: ["대사", "Reconciliation", "المطابقة"],
  B09: ["승인함", "Approvals", "الموافقات"],
  I01: ["청구서", "Invoices", "الفواتير"],
  B10: ["청구 반영 추적", "Billing coverage trace", "تتبّع تغطية الفوترة"],
  B11: ["크레딧·문의", "Credits and inquiries", "الأرصدة الدائنة والاستفسارات"],
  I02: ["인계·전달", "Handoff and delivery", "التسليم والإرسال"],
  I03: ["파일 인계", "File handoff", "تسليم الملفات"],
  I04: ["전달 패키지", "Delivery packages", "حزم الإرسال"],
  O04: ["고객", "Customers", "العملاء"],
  O03: ["계약", "Contracts", "العقود"],
  O01: ["조직 구조", "Organization structure", "الهيكل التنظيمي"],
  O02: ["조직 변경", "Organization changes", "تغييرات المؤسسة"],
  B04: ["요금 규칙", "Pricing rules", "قواعد التسعير"],
  B05: ["환율·반올림", "Exchange rates and rounding", "أسعار الصرف والتقريب"],
  S04: ["비용 탐색기", "Cost explorer", "مستكشف التكاليف"],
  B01: [
    "인프라 원가 구성",
    "Infrastructure cost composition",
    "مكوّنات تكلفة البنية التحتية",
  ],
  B02: ["계측·자산 이력", "Metering and asset history", "سجل القياس والأصول"],
  B03: ["배분", "Allocation", "التوزيع"],
  B06: ["약정", "Commitments", "الالتزامات"],
  B07: ["마켓플레이스", "Marketplace", "سوق Marketplace"],
  S01: ["연결", "Connections", "الاتصالات"],
  S02: ["온보딩", "Onboarding", "التهيئة"],
  S03: ["수집 내역", "Received inputs", "المدخلات المستلمة"],
  S05: ["증빙", "Evidence", "الأدلة"],
  R01: ["리포트", "Reports", "التقارير"],
  R02: ["이력·감사", "History and audit", "السجل والتدقيق"],
  M01: ["사용자·접근", "Users and access", "المستخدمون والوصول"],
  M02: ["로그인 방식", "Sign-in methods", "طرق تسجيل الدخول"],
  M03: ["역할·권한 부여", "Roles and grants", "الأدوار والصلاحيات الممنوحة"],
  M04: ["서비스 계정", "Service accounts", "حسابات الخدمة"],
  P02: ["연동", "Integrations", "التكاملات"],
  P01: ["설치·운영", "Installation and operations", "التثبيت والتشغيل"],
  P03: ["복구", "Recovery", "الاسترداد"],
  P04: ["데이터 보존", "Data retention", "الاحتفاظ بالبيانات"],
  P05: ["릴리스 증빙", "Release evidence", "أدلة الإصدار"],
  P06: ["데모 데이터", "Demo data", "البيانات التجريبية"],
  P07: ["라이선스", "Licenses", "التراخيص"],
};
export const modeScreenLabels: Record<Exclude<OperatingProfile, "msp">, Record<string, Tr>> = {
  single_enterprise: {
    O04: ["부서", "Departments", "الأقسام"],
    B08: ["내부 비용 청구 실행", "Chargeback runs", "تشغيلات التحميل الداخلي للتكاليف"],
    I01: ["내부 비용 청구 명세서", "Chargeback statements", "كشوف التحميل الداخلي للتكاليف"],
  },
  group: {
    O04: ["계열사", "Group companies", "شركات المجموعة"],
    I01: ["청구서·내부 명세서", "Invoices and internal statements", "الفواتير والكشوف الداخلية"],
  },
};
export function screenLabel(id: string, mode: OperatingProfile = "msp"): Tr {
  return (mode === "msp" ? undefined : modeScreenLabels[mode][id]) ?? screenLabels[id] ?? titles[id] ?? [id, id, id];
}
export function parentFor(screen: string): string {
  return (
    contextualGroups.find((g) =>
      (g.screens as readonly string[]).includes(screen),
    )?.parent ?? screen
  );
}
export function sectionFor(screen: string) {
  const parent = parentFor(screen);
  return serviceSections.find((s) => s.screens.msp.includes(parent));
}
export function sectionLabelFor(screen: string, mode: OperatingProfile): Tr | undefined {
  const section = sectionFor(screen);
  return section && inMode(section.label, mode);
}
export function relatedScreens(screen: string): readonly string[] {
  const group = contextualGroups.find((g) => g.parent === parentFor(screen));
  return group
    ? [group.parent, ...group.screens].filter((id) => id !== screen)
    : [];
}
export function navigationScreenIds(
  section: ServiceSection,
  allowed: ReadonlySet<string>,
  mode: OperatingProfile = "msp",
): string[] {
  return inMode(section.screens, mode).flatMap((id) =>
    allowed.has(id)
      ? [id]
      : contextualGroups
          .filter((g) => g.parent === id)
          .flatMap((g) => g.screens.filter((child) => allowed.has(child))),
  );
}
