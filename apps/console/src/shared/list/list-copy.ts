import type { Locale } from "../types";
import type { Plural } from "../plural";

const t = (l: Locale, en: string, ko: string, ar: string) => (l === "ko" ? ko : l === "ar" ? ar : en);

export const lc = {
  exact: (l: Locale) => t(l, "Matching count", "일치 항목 수", "عدد النتائج المطابقة"),
  lower: (l: Locale) => t(l, "Matching count, at least", "일치 항목 수, 최소", "عدد النتائج المطابقة، على الأقل"),
  reference: (l: Locale) => t(l, "List reference time", "목록 기준 시각", "وقت مرجع القائمة"),
  size: (l: Locale) => t(l, "Rows per page", "페이지당 항목 수", "صفوف لكل صفحة"),
  first: (l: Locale) => t(l, "First", "처음", "الأول"),
  previous: (l: Locale) => t(l, "Previous", "이전", "السابق"),
  next: (l: Locale) => t(l, "Next", "다음", "التالي"),
  atFirst: (l: Locale) => t(l, "This is the first page.", "첫 페이지입니다.", "هذه هي الصفحة الأولى."),
  noPrevious: (l: Locale) => t(l, "The previous page position was not kept. Use First.", "이전 페이지 위치가 유지되지 않았습니다. '처음'을 사용하세요.", "لم يُحفظ موضع الصفحة السابقة. استخدم «الأول»."),
  noNext: (l: Locale) => t(l, "There is no later page.", "다음 페이지가 없습니다.", "لا توجد صفحة تالية."),
  filters: (l: Locale) => t(l, "Filters", "필터", "عوامل التصفية"),
  toggle: (l: Locale, n: number) => t(l, `Filters (${n} applied)`, `필터(${n}개 적용)`, `عوامل التصفية (المطبّق: ${n})`),
  close: (l: Locale) => t(l, "Close", "닫기", "إغلاق"),
  applied: (l: Locale) => t(l, "Applied filters", "적용된 필터", "عوامل التصفية المطبّقة"),
  remove: (l: Locale) => t(l, "Remove filter", "필터 제거", "إزالة عامل التصفية"),
  restartLead: (l: Locale) => t(l, "The list changed while you were paging.", "페이지를 넘기는 동안 목록이 바뀌었습니다.", "تغيّرت القائمة أثناء التنقل بين الصفحات."),
  restartNone: (l: Locale) => t(l, "Start again from the first page.", "첫 페이지부터 다시 시작하세요.", "ابدأ من جديد من الصفحة الأولى."),
  restartKept: (l: Locale) => t(l, "Start again from the first page. Your selected items stay selected and are checked again before any action runs.", "첫 페이지부터 다시 시작하세요. 선택한 항목은 유지되며 작업을 실행하기 전에 다시 확인합니다.", "ابدأ من جديد من الصفحة الأولى. تبقى العناصر المحددة محددة، ويُعاد التحقق منها قبل تنفيذ أي إجراء."),
  restartRebuild: (l: Locale) => t(l, "Start again from the first page. Your selection and the basis it was made on no longer apply and must be made again.", "첫 페이지부터 다시 시작하세요. 기존 선택과 그 기준은 더 이상 유효하지 않으므로 다시 선택해야 합니다.", "ابدأ من جديد من الصفحة الأولى. لم يعد تحديدك والأساس الذي بُني عليه صالحين، ويجب إجراؤه من جديد."),
  startAgain: (l: Locale) => t(l, "Start again", "처음부터 다시", "البدء من جديد"),
  clear: (l: Locale) => t(l, "Clear filters", "필터 모두 해제", "مسح جميع عوامل التصفية"),
  noMatch: (l: Locale) => t(l, "No matches for these filters.", "이 필터와 일치하는 항목이 없습니다.", "لا توجد نتائج مطابقة لعوامل التصفية هذه."),
  pages: (l: Locale, title: string) => t(l, `${title}, pages`, `${title} 페이지`, `صفحات ${title}`),
  onPage: (l: Locale, n: number) => t(l, `Rows on this page: ${n}`, `이 페이지의 항목: ${n}`, `الصفوف في هذه الصفحة: ${n}`),
  lowered: (l: Locale, n: number) =>
    t(l, `The installation limits rows per page to ${n}.`, `설치 설정에 따라 페이지당 항목 수가 ${n}개로 제한됩니다.`, `يحدّ إعداد التثبيت عدد الصفوف في الصفحة بـ ${n}.`),
  selected: (l: Locale) => t(l, "Selected", "선택됨", "محدد"),
  shown: (l: Locale, n: number, more: boolean) => more
    ? t(l, `${n} shown; more may exist`, `${n}개 표시, 더 있을 수 있음`, `المعروض: ${n}؛ قد يوجد المزيد`)
    : t(l, `${n} shown; end of list`, `${n}개 표시, 목록 끝`, `المعروض: ${n}؛ نهاية القائمة`),
  noneShown: (l: Locale) => t(l, "No items shown.", "표시된 항목이 없습니다.", "لا توجد عناصر معروضة."),
  density: (l: Locale) => t(l, "Row spacing", "행 간격", "تباعد الصفوف"),
  standard: (l: Locale) => t(l, "Standard", "기본", "عادي"),
  compact: (l: Locale) => t(l, "Compact", "좁게", "مضغوط"),
  scrollHint: (l: Locale) => t(l, "Scroll sideways to see every column.", "모든 열을 보려면 가로로 스크롤하세요.", "مرّر أفقيًا لرؤية جميع الأعمدة."),
  selectedCount: (l: Locale, n: number) => t(l, `${n} selected`, `${n}개 선택됨`, `المحدد: ${n}`),
  bulk: (l: Locale) => t(l, "Actions for selected rows", "선택한 행 작업", "إجراءات الصفوف المحددة"),
  settingsTitle: (l: Locale) => t(l, "List settings", "목록 설정", "إعدادات القوائم"),
  settingsLead: (l: Locale) =>
    t(l, "Set by the installation; they apply to every list on this screen.", "설치 시 정해지며 이 화면의 모든 목록에 적용됩니다.", "يحدّدها التثبيت وتنطبق على جميع القوائم في هذه الشاشة."),
  colSetting: (l: Locale) => t(l, "Setting", "설정", "الإعداد"),
  colValue: (l: Locale) => t(l, "Value", "값", "القيمة"),
  colRange: (l: Locale) => t(l, "Allowed range", "허용 범위", "النطاق المسموح"),
  colSource: (l: Locale) => t(l, "Source", "출처", "المصدر"),
  range: (l: Locale, min: number, max: number, def: number) =>
    t(l, `${min}–${max}, default ${def}`, `${min}~${max}, 기본값 ${def}`, `من ${min} إلى ${max}، الافتراضي ${def}`),
  source: (l: Locale, source: string) =>
    source === "start_flag" ? t(l, "Set when the server started", "서버 시작 시 지정", "حُدّد عند بدء الخادم")
      : source === "fixed" ? t(l, "Fixed until decided", "결정 전까지 고정", "ثابت حتى يُتّخذ القرار") : t(l, "Installation default", "설치 기본값", "الإعداد الافتراضي للتثبيت"),
  name: {
    service_query_page_size: (l: Locale) => t(l, "Most rows per page", "페이지당 최대 항목 수", "الحد الأقصى للصفوف في الصفحة"),
    service_query_scan: (l: Locale) => t(l, "Records checked per read, at most", "조회당 최대 확인 항목 수", "الحد الأقصى للسجلات المفحوصة في كل قراءة"),
    service_query_lifetime_seconds: (l: Locale) => t(l, "Page position stays valid for", "페이지 위치 유효 시간", "مدة صلاحية موضع الصفحة"),
  } as Record<string, (l: Locale) => string>,
  unit: {
    rows: { en: ["1 row", "{n} rows"], ko: "{n}행", ar: ["{n} صف", "صف واحد", "صفّان", "{n} صفوف", "{n} صفًا", "{n} صف"] },
    "work units": { en: ["1 record", "{n} records"], ko: "{n}건", ar: ["{n} سجل", "سجل واحد", "سجلّان", "{n} سجلات", "{n} سجلًا", "{n} سجل"] },
    seconds: { en: ["1 second", "{n} seconds"], ko: "{n}초", ar: ["{n} ثانية", "ثانية واحدة", "ثانيتان", "{n} ثوانٍ", "{n} ثانية", "{n} ثانية"] },
  } as Record<string, Plural>,
  scanRange: {
    en: ["The search checks up to 1 record per step and stopped before the end of the list. There may be more matches: continue, or change the filters.",
      "The search checks up to {n} records per step and stopped before the end of the list. There may be more matches: continue, or change the filters."],
    ko: "검색은 한 번에 최대 {n}건을 확인하며, 목록 끝에 닿기 전에 멈췄습니다. 일치하는 항목이 더 있을 수 있으니 계속 검색하거나 필터를 바꾸세요.",
    ar: ["يفحص البحث حتى {n} سجل في كل خطوة، وتوقف قبل نهاية القائمة. قد توجد نتائج مطابقة أخرى: تابع البحث أو غيّر عوامل التصفية.",
      "يفحص البحث سجلًا واحدًا في كل خطوة، وتوقف قبل نهاية القائمة. قد توجد نتائج مطابقة أخرى: تابع البحث أو غيّر عوامل التصفية.",
      "يفحص البحث حتى سجلّين في كل خطوة، وتوقف قبل نهاية القائمة. قد توجد نتائج مطابقة أخرى: تابع البحث أو غيّر عوامل التصفية.",
      "يفحص البحث حتى {n} سجلات في كل خطوة، وتوقف قبل نهاية القائمة. قد توجد نتائج مطابقة أخرى: تابع البحث أو غيّر عوامل التصفية.",
      "يفحص البحث حتى {n} سجلًا في كل خطوة، وتوقف قبل نهاية القائمة. قد توجد نتائج مطابقة أخرى: تابع البحث أو غيّر عوامل التصفية.",
      "يفحص البحث حتى {n} سجل في كل خطوة، وتوقف قبل نهاية القائمة. قد توجد نتائج مطابقة أخرى: تابع البحث أو غيّر عوامل التصفية."],
  } as Plural,
  scanStopped: (l: Locale) => t(l, "The search stopped before the end of the list. There may be more matches: continue, or change the filters.",
    "목록 끝에 닿기 전에 검색이 멈췄습니다. 일치하는 항목이 더 있을 수 있으니 계속 검색하거나 필터를 바꾸세요.",
    "توقف البحث قبل نهاية القائمة. قد توجد نتائج مطابقة أخرى: تابع البحث أو غيّر عوامل التصفية."),
};
