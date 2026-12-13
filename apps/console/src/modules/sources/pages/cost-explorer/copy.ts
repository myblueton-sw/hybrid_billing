import type { Locale } from "../../../../shared/types";
import { text as t } from "../../../../shared/copy";
import type { Basis } from "../../collected-focus/api";

export const explorerTabKey = "overview";

export const explorerLabel: [string, string, string] = ["비용 탐색기", "Cost explorer", "مستكشف التكاليف"];

export const overviewTabLabel: [string, string, string] = ["개요", "Overview", "نظرة عامة"];

export function explorerTab(l: Locale, key: string): string | undefined {
  return key === explorerTabKey ? t(l, overviewTabLabel[1], overviewTabLabel[0], overviewTabLabel[2]) : undefined;
}

export const xc = {
  basisLabel: (l: Locale, b: Basis) =>
    b === "billed_cost" ? t(l, "Billed cost", "청구 비용", "التكلفة المفوترة") : t(l, "Effective cost", "실효 비용", "التكلفة الفعلية"),
  month: (l: Locale) => t(l, "Charge-start month", "과금 시작 월", "شهر بدء الرسوم"),
  allMonths: (l: Locale) => t(l, "All collected periods", "전체 수집 기간", "كل الفترات المجمعة"),
  provider: (l: Locale) => t(l, "Provider", "공급사", "المزود"),
  allProviders: (l: Locale) => t(l, "All providers", "전체 공급사", "كل المزودين"),
  basis: (l: Locale) => t(l, "Cost basis", "비용 기준", "أساس التكلفة"),
  reset: (l: Locale) => t(l, "Reset scope", "범위 초기화", "إعادة النطاق"),
  refresh: (l: Locale) => t(l, "Refresh", "새로 고침", "تحديث"),
  filters: (l: Locale) => t(l, "Cost scope", "비용 조회 범위", "نطاق التكلفة"),
  reading: (l: Locale) => t(l, "Reading collected FOCUS data", "수집된 FOCUS 데이터 조회 중", "جارٍ قراءة بيانات FOCUS المجمعة"),
  readingNote: (l: Locale) =>
    t(l, "Verifying authorized accounts and sealed source revisions.", "허용된 계정과 확정된 수집 리비전을 확인하고 있습니다.", "التحقق من الحسابات المصرح بها وإصدارات المصدر."),
  unavailable: (l: Locale) => t(l, "Collected data unavailable", "수집 데이터 조회 불가", "البيانات المجمعة غير متاحة"),
  unavailableNote: (l: Locale) =>
    t(
      l,
      "The source, permission or selection could not be verified. Refresh to start a new query; previous amounts are cleared.",
      "원천·권한·조회 범위를 확인하지 못했습니다. 새로 조회하면 현재 범위에서 다시 시작합니다. 이전 금액은 제거했습니다.",
      "تعذر التحقق من المصدر أو الصلاحية أو النطاق. أعد الاستعلام؛ تم مسح المبالغ السابقة.",
    ),
  samples: (l: Locale) => t(l, "Collected FOCUS samples", "수집된 FOCUS 샘플", "عينات FOCUS مجمعة"),
  noFx: (l: Locale) => t(l, "No FX conversion · query only", "환산 없음 · 조회 전용", "دون تحويل عملة · للقراءة فقط"),
  notCharges: (l: Locale) =>
    t(
      l,
      "Source costs by charge-start month, without proration. Not customer charges, sales or approved allocations.",
      "과금 시작 월 기준 원천 비용이며 기간 배분하지 않습니다. 고객 청구·판매·승인된 배분 금액이 아닙니다.",
      "تكاليف المصدر حسب شهر بدء الرسوم دون توزيع زمني. ليست رسوم العملاء أو المبيعات أو التخصيصات المعتمدة.",
    ),
  summary: (l: Locale) => t(l, "Cost summary", "비용 요약", "ملخص التكلفة"),
  rows: (l: Locale) => t(l, "Rows", "행", "صفوف"),
  noneMissing: (l: Locale) => t(l, "No values missing", "값 누락 없음", "دون قيم مفقودة"),
  noRows: (l: Locale) => t(l, "No matching rows", "해당 범위 행 없음", "لا صفوف مطابقة"),
  scope: (l: Locale) => t(l, "Selected scope", "선택 범위", "النطاق المحدد"),
  rowFact: (l: Locale, shown: string, of: string) => t(l, `${shown} / ${of} authorized rows`, `권한 범위 행 ${of}개 중 ${shown}개`, `${shown} / ${of} صفوف مصرح بها`),
  accountFact: (l: Locale, n: string) => t(l, `${n} account scopes`, `계정 범위 ${n}개`, `${n} نطاقات حسابات`),
  providerFact: (l: Locale, n: string) => t(l, `${n} providers`, `공급사 ${n}개`, `${n} مزودين`),
  rowCount: (l: Locale, n: string) => t(l, `${n} rows`, `${n}행`, `${n} صفوف`),
  billedShort: (l: Locale) => t(l, "Billed", "청구", "المفوترة"),
  effectiveShort: (l: Locale) => t(l, "Effective", "실효", "الفعلية"),
  tenantCaption: (l: Locale, v: string) => t(l, `Internal sample tenant: ${v}`, `내부 샘플 테넌트: ${v}`, `مستأجر تجريبي داخلي: ${v}`),
  composition: (l: Locale) => t(l, "Provider composition", "공급사별 구성", "توزيع المزودين"),
  compositionTable: (l: Locale) => t(l, "Provider amounts", "공급사별 금액", "مبالغ المزودين"),
  total: (l: Locale, c: string) => t(l, `${c} total`, `${c} 합계`, `المجموع ${c}`),
  accounts: (l: Locale) => t(l, "Organization and account mapping", "조직·계정 매핑", "ربط المؤسسة والحسابات"),
  accountsNote: (l: Locale) =>
    t(
      l,
      "Observed billing and subaccounts · internal sample membership",
      "수집된 결제·하위 계정 · 내부 샘플 소속",
      "حسابات فوترة وحسابات فرعية مرصودة · عضوية تجريبية داخلية",
    ),
  clearAccount: (l: Locale) => t(l, "Clear account scope", "계정 범위 해제", "مسح نطاق الحساب"),
  search: (l: Locale) => t(l, "Search account mapping only", "계정 매핑 목록 내 검색", "البحث في ربط الحسابات فقط"),
  searchAction: (l: Locale) => t(l, "Search", "검색", "بحث"),
  accountTable: (l: Locale) => t(l, "Account mapping", "계정 매핑", "ربط الحسابات"),
  tenant: (l: Locale) => t(l, "Internal sample tenant", "내부 샘플 테넌트", "مستأجر تجريبي داخلي"),
  billedEffective: (l: Locale) => t(l, "Billed / effective cost", "청구 비용 / 실효 비용", "التكلفة المفوترة / الفعلية"),
  noAccounts: (l: Locale) =>
    t(
      l,
      "No matching account mappings. Cost totals are unchanged by list search.",
      "검색된 계정 매핑이 없습니다. 목록 검색은 비용 합계를 변경하지 않습니다.",
      "لا روابط حسابات مطابقة. بحث القائمة لا يغير إجماليات التكلفة.",
    ),
  accountPages: (l: Locale) => t(l, "Account pages", "계정 페이지", "صفحات الحسابات"),
  previous: (l: Locale) => t(l, "Previous", "이전", "السابق"),
  next: (l: Locale) => t(l, "Next", "다음", "التالي"),
  openRows: (l: Locale) => t(l, "Open the collected rows for this scope", "이 범위의 수집 행 열기", "فتح الصفوف المجمعة لهذا النطاق"),
};
