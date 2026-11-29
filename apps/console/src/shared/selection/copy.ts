import type { Words } from "../state-view/copy";
import type { Plural } from "../plural";

export const counts = {
  fixedCount: { en: ["{n} item fixed at {at}", "{n} items fixed at {at}"], ko: "{at} 기준 {n}건 고정",
    ar: ["لم يُثبَّت أي عنصر في {at}", "ثُبّت عنصر واحد في {at}", "ثُبّت عنصران في {at}", "ثُبّتت {n} عناصر في {at}", "ثُبّت {n} عنصرًا في {at}", "ثُبّت {n} عنصر في {at}"] },
  confirmCount: { en: ["Use {n} item", "Use {n} items"], ko: "{n}건으로 진행",
    ar: ["استخدام 0 عنصر", "استخدام عنصر واحد", "استخدام عنصرين", "استخدام {n} عناصر", "استخدام {n} عنصرًا", "استخدام {n} عنصر"] },
  fixAsks: { en: ["This replaces the {n} item selected on pages with a fixed list of everything that matches. Continue?", "This replaces the {n} items selected on pages with a fixed list of everything that matches. Continue?"],
    ko: "페이지에서 선택한 {n}건 대신 조건에 맞는 전체를 고정 목록으로 만듭니다. 계속할까요?",
    ar: ["سيحل هذا محل التحديد في الصفحات بقائمة مثبّتة لكل ما يطابق. هل تتابع؟", "سيحل هذا محل عنصر واحد محدد في الصفحات بقائمة مثبّتة لكل ما يطابق. هل تتابع؟", "سيحل هذا محل عنصرين محددين في الصفحات بقائمة مثبّتة لكل ما يطابق. هل تتابع؟",
      "سيحل هذا محل {n} عناصر محددة في الصفحات بقائمة مثبّتة لكل ما يطابق. هل تتابع؟", "سيحل هذا محل {n} عنصرًا محددًا في الصفحات بقائمة مثبّتة لكل ما يطابق. هل تتابع؟", "سيحل هذا محل {n} عنصر محدد في الصفحات بقائمة مثبّتة لكل ما يطابق. هل تتابع؟"] },
} as const satisfies Record<string, Plural>;

export const words = {
  selection: ["Selection", "선택", "التحديد"],
  tickPage: ["Select this page ({n})", "현재 페이지 선택({n}건)", "تحديد هذه الصفحة ({n})"],
  clearTicks: ["Clear selection", "선택 해제", "مسح التحديد"],
  onPage: ["{n} selected on this page", "현재 페이지에서 {n}건 선택", "{n} محدد في هذه الصفحة"],
  hidden: ["{n} more selected but not shown with the current filters", "현재 필터로 표시되지 않는 선택 {n}건 더 있음", "{n} محدد آخر لا يظهر بعوامل التصفية الحالية"],
  noneTicked: ["Nothing selected", "선택한 항목 없음", "لا شيء محدد"],
  fixMatching: ["Select all matching ({n})", "조건에 맞는 전체 선택({n}건)", "تحديد كل المطابق ({n})"],
  keepTicks: ["Keep the page selection", "페이지 선택 유지", "الإبقاء على تحديد الصفحة"],
  fixing: ["Fixing the list…", "목록을 고정하는 중…", "جارٍ تثبيت القائمة…"],
  fixedList: ["Fixed list", "고정 목록", "القائمة المثبّتة"],
  excluded: ["Excluded by you: {n}", "직접 제외: {n}건", "استبعدتها أنت: {n}"],
  fixedFilters: ["Fixed filters", "고정한 필터", "عوامل التصفية المثبّتة"],
  noFilters: ["No filters: every item that matched when the list was fixed", "필터 없음: 고정 당시 해당한 항목 전체", "بلا عوامل تصفية: كل عنصر طابق عند تثبيت القائمة"],
  keepsOwnFilter: ["The fixed list keeps its own filters. Changing the filters above does not change it.", "고정 목록은 자체 필터를 유지합니다. 위 필터를 바꿔도 목록은 바뀌지 않습니다.", "تحتفظ القائمة المثبّتة بعوامل التصفية الخاصة بها. تغيير عوامل التصفية أعلاه لا يغيّرها."],
  countChanged: ["{n} match now; {seen} were shown before. Check the new number before using this list.", "지금 {n}건이 해당되며, 이전에는 {seen}건으로 표시되었습니다. 이 목록을 쓰기 전에 바뀐 건수를 확인하세요.", "يطابق {n} الآن؛ وعُرض {seen} من قبل. تحقق من العدد الجديد قبل استخدام هذه القائمة."],
  basisChanged: ["The data changed after the screen was loaded. The list was fixed from the data as it is now.", "화면을 불러온 뒤 데이터가 바뀌었습니다. 목록은 현재 데이터로 고정되었습니다.", "تغيّرت البيانات بعد تحميل الشاشة. ثُبّتت القائمة من البيانات الحالية."],
  review: ["Review list", "목록 검토", "مراجعة القائمة"],
  discard: ["Discard list", "목록 버리기", "تجاهل القائمة"],
  fixAgain: ["Fix a new list ({n})", "새 목록 고정({n}건)", "تثبيت قائمة جديدة ({n})"],
  discardAndFix: ["Discard and fix a new list with the current filters", "버리고 현재 필터로 새 목록 고정", "تجاهلها وتثبيت قائمة جديدة بعوامل التصفية الحالية"],
  expires: ["Expires at {at}", "{at}에 만료", "تنتهي في {at}"],
  refused: ["The list was not fixed. Nothing may match, more may match than one list allows, or you may already have the maximum number of open lists.", "목록을 고정하지 못했습니다. 해당 항목이 없거나, 한 목록에 넣을 수 있는 수보다 많거나, 열린 목록이 이미 최대 개수일 수 있습니다.", "لم تُثبَّت القائمة. قد لا يطابق شيء، أو يطابق أكثر مما تسمح به قائمة واحدة، أو قد تكون لديك القائمة المفتوحة القصوى بالفعل."],
} as const satisfies Record<string, Words>;

export const notices = {
  "scope-cleared": ["The workspace or period changed, so the selection and any fixed list were cleared.", "업무 공간이나 기간이 바뀌어 선택과 고정 목록을 비웠습니다.", "تغيّرت مساحة العمل أو الفترة، لذا مُسح التحديد وأي قائمة مثبّتة."],
  expired: ["The fixed list expired or is no longer available. Fix a new list to continue.", "고정 목록이 만료되었거나 더 이상 쓸 수 없습니다. 계속하려면 새 목록을 고정하세요.", "انتهت صلاحية القائمة المثبّتة أو لم تعد متاحة. ثبّت قائمة جديدة للمتابعة."],
  "count-confirmed": ["The new number was confirmed.", "바뀐 건수를 확인했습니다.", "تم تأكيد العدد الجديد."],
  discarded: ["The fixed list was discarded. Nothing was changed.", "고정 목록을 버렸습니다. 아무것도 바뀌지 않았습니다.", "تم تجاهل القائمة المثبّتة. لم يتغيّر شيء."],
} as const satisfies Record<"scope-cleared" | "expired" | "count-confirmed" | "discarded", Words>;
