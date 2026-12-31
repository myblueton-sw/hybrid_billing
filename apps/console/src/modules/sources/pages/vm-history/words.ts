import type { Locale } from "../../../../shared/types";

type W = [string, string, string];
export type Words = Record<string, W>;

export const streamWords: Words = {
  inventory: ["Inventory", "인벤토리", "الجرد"],
  events: ["Events", "이벤트", "الأحداث"],
  samples: ["Samples", "샘플", "العينات"],
};

export const basisWords: Words = {
  event: ["Event", "이벤트", "حدث"],
  bracketed: ["Bracketed", "앞뒤 상태로 확정", "محصور بين حالتين"],
  operator: ["Operator", "운영자 입력", "المشغّل"],
  extended: ["Extended — not billable", "연장 — 청구 불가", "ممدد — غير قابل للفوترة"],
  "": ["Not stated — not billable", "명시되지 않음 — 청구 불가", "غير مذكور — غير قابل للفوترة"],
};

export const roleWords: Words = {
  primary: ["Primary", "주 계측", "أساسي"],
  redundant: ["Redundant — cross-check only", "중복 — 교차 확인용", "احتياطي — للتحقق فقط"],
  estimate: ["Estimate — never billed", "추정 — 청구되지 않음", "تقدير — لا يُفوتر أبداً"],
  "": ["Role not stated — not summed", "역할 미지정 — 합산 안 됨", "الدور غير مذكور — لا يُجمع"],
};

export const quantityWords: Words = {
  energy: ["Energy", "전력량", "الطاقة"],
  power: ["Power", "전력", "القدرة"],
  cpu_used: ["Used CPU ({unit})", "CPU 사용량({unit})", "المعالج المستخدم ({unit})"],
  memory_used: ["Used memory ({unit})", "메모리 사용량({unit})", "الذاكرة المستخدمة ({unit})"],
};

export const kindWords: Words = {
  cumulative: ["Cumulative", "누적값", "تراكمي"],
  interval: ["Interval amount", "구간 합계", "كمية الفترة"],
  level: ["Average level", "평균 수준", "مستوى متوسط"],
};

export const reasonWords: Words = {
  dependency_unavailable: ["Required source evidence unavailable", "필요한 원천 증빙을 확인할 수 없음", "أدلة المصدر المطلوبة غير متاحة"],
  collection_running: ["Collection still running for this day", "이 날짜의 수집이 아직 진행 중", "الجمع ما زال جارياً لهذا اليوم"],
  collection_not_countable: ["Synthetic source — never countable", "합성 원천 — 집계 불가", "مصدر اصطناعي — لا يُحتسب أبداً"],
  collection_superseded: ["No longer reported by the source", "원천이 더 이상 보고하지 않음", "لم يعد المصدر يبلغ عنه"],
  source_retention_exceeded: ["Window expired at the source before collection", "수집 전에 원천에서 구간이 만료됨", "انتهت النافذة في المصدر قبل الجمع"],
  basis_not_billable: ["Configuration known only from a later state", "구성을 이후 상태로만 알 수 있음", "التكوين معروف من حالة لاحقة فقط"],
  role_unstated: ["Counter role not stated", "카운터 역할 미지정", "دور العداد غير مذكور"],
  meter_still: ["Meter reported no energy while the host was on", "호스트가 켜져 있는 동안 계측값이 변하지 않음", "لم يُبلغ العداد عن طاقة أثناء تشغيل المضيف"],
  counters_overlap: ["Two primary meters overlap", "주 계측기 두 개가 겹침", "تداخل عدادين أساسيين"],
  boundary_not_read: ["Period edge falls inside a reading", "기간 경계가 측정값 안에 있음", "حد الفترة يقع داخل قراءة"],
  not_read: ["Not read", "읽지 않음", "لم يُقرأ"],
  no_counter: ["No energy counter", "에너지 카운터 없음", "لا عداد طاقة"],
  counter_reset: ["Meter reset", "계측기 초기화", "إعادة ضبط العداد"],
  counter_decrease: ["Meter value decreased", "계측값 감소", "انخفضت قيمة العداد"],
  counter_gap: ["Gap in readings", "측정값 누락", "فجوة في القراءات"],
  meters_disagree: ["Redundant meter disagrees", "중복 계측기 불일치", "العداد الاحتياطي غير متطابق"],
  not_covered: ["Seconds without configuration", "구성이 없는 초", "ثوانٍ بلا تكوين"],
  cpu_not_stated: ["vCPU not stated", "vCPU 미지정", "vCPU غير مذكور"],
  memory_not_stated: ["Memory not stated", "메모리 미지정", "الذاكرة غير مذكورة"],
  disk_not_stated: ["Disk not stated", "디스크 미지정", "القرص غير مذكور"],
  raw_evicted: ["Raw readings removed after retention", "보존 기간 후 원본 측정값 삭제됨", "أُزيلت القراءات الأولية بعد مدة الاحتفاظ"],
  aggregate_overlap: ["Overlaps another daily usage record", "다른 일별 사용 기록과 겹침", "يتداخل مع سجل استخدام يومي آخر"],
  boundary_settled: ["Period edge split pro rata", "기간 경계를 비례 배분함", "قُسّم حد الفترة بالتناسب"],
  unbilled_seconds: ["Accepted unbilled seconds", "청구하지 않기로 승인된 초", "ثوانٍ مقبولة دون فوترة"],
};

export const resultWords: Words = {
  complete: ["Complete — billable", "완전 — 청구 가능", "مكتمل — قابل للفوترة"],
  settled: ["Settled — billable", "정산됨 — 청구 가능", "مُسوّى — قابل للفوترة"],
  incomplete: ["Incomplete — not billable", "불완전 — 청구 불가", "غير مكتمل — غير قابل للفوترة"],
  not_applicable: ["Not applicable", "해당 없음", "لا ينطبق"],
};

export const recordStateWords: Words = {
  approved: ["Approved", "승인됨", "معتمد"],
  superseded: ["Replaced by a later revision", "이후 개정으로 대체됨", "استُبدل بمراجعة لاحقة"],
};

export const standingWords: Words = {
  superseded_pending: ["Needs action: Changed after approval — a new revision is needed.", "조치 필요: 승인 후 변경됨 — 새 개정이 필요합니다.", "يلزم إجراء: تغيّر بعد الاعتماد — يلزم إصدار مراجعة جديدة."],
  raw_evicted: ["Raw readings removed — record no longer usable.", "원본 측정값 삭제됨 — 더 이상 사용할 수 없는 기록입니다.", "أُزيلت القراءات الأولية — لم يعد السجل صالحاً للاستخدام."],
};

export const blockerWords: Words = {
  ...reasonWords,
  aggregate_overlap: ["Overlaps another attribution record of this host", "이 호스트의 다른 귀속 기록과 겹침", "يتداخل مع سجل إسناد آخر لهذا المضيف"],
  host_incomplete: ["Host energy incomplete or no approved daily usage record", "호스트 에너지가 불완전하거나 승인된 일별 사용 기록 없음", "طاقة المضيف غير مكتملة أو لا يوجد سجل استخدام يومي معتمد"],
  host_capacity_unknown: ["Host configuration incomplete", "호스트 구성이 불완전함", "تكوين المضيف غير مكتمل"],
  vm_incomplete: ["A VM on the host has no usable daily usage record", "호스트의 VM에 사용 가능한 일별 사용 기록 없음", "جهاز افتراضي على المضيف بلا سجل استخدام يومي صالح"],
  organisation_unmapped: ["An organisation key is not mapped", "조직 키가 매핑되지 않음", "مفتاح مؤسسة غير مربوط"],
  facts_changed: ["Facts changed since the daily usage record", "일별 사용 기록 이후 사실이 바뀜", "تغيّرت الحقائق منذ سجل الاستخدام اليومي"],
  superseded_pending: ["Needs action: Changed after recording — record the day again.", "조치 필요: 기록 후 변경됨 — 날짜를 다시 기록하세요.", "يلزم إجراء: تغيّر بعد التسجيل — سجّل اليوم مرة أخرى."],
  dependency_unavailable: ["A required check is unavailable right now", "필요한 확인을 지금 사용할 수 없음", "فحص مطلوب غير متاح الآن"],
};

export const exclusionWords: Words = {
  ...blockerWords,
  use_pending: ["Waiting for an energy use", "에너지 사용 대기", "بانتظار استخدام طاقة"],
  energy_unavailable: ["Energy not available yet", "에너지를 아직 사용할 수 없음", "الطاقة غير متاحة بعد"],
  energy_stale: ["Attribution changed after recording", "기록 후 귀속이 바뀜", "تغيّر الإسناد بعد التسجيل"],
  energy_charge_off: ["Energy charge off — not billed", "에너지 과금 꺼짐 — 청구 안 됨", "احتساب الطاقة متوقف — لا يُفوتر"],
  attribution_unrecorded: ["Attribution not recorded for this day", "이 날짜의 귀속이 기록되지 않음", "لم يُسجَّل الإسناد لهذا اليوم"],
  zone_change_straddled: ["Not a whole day: the billing zone changed on this day", "하루 전체가 아님: 이 날짜에 청구 시간대가 바뀜", "ليس يوماً كاملاً: تغيّرت منطقة الفوترة في هذا اليوم"],
  quantity_unavailable: ["Usage not available yet", "사용량을 아직 사용할 수 없음", "الاستخدام غير متاح بعد"],
  aggregate_unapproved: ["No approved daily usage record", "승인된 일별 사용 기록 없음", "لا يوجد سجل استخدام يومي معتمد"],
  organisation_split_in_day: ["The organisation changed within the day", "하루 중 조직이 바뀜", "تغيّرت المؤسسة خلال اليوم"],
  quantity_basis_unsupported: ["Capacity basis not supported", "지원하지 않는 용량 기준", "أساس السعة غير مدعوم"],
  seconds_not_disjoint: ["Overlapping configuration seconds", "구성 초가 겹침", "ثواني تكوين متداخلة"],
};

export const lineWords: Words = {
  "vm.vcpu_hour": ["vCPU hours", "vCPU 시간", "ساعات vCPU"],
  "vm.memory_gib_hour": ["Memory GiB-hours", "메모리 GiB-시간", "ساعات GiB للذاكرة"],
  "vm.disk_gib_hour": ["Disk GiB-hours", "디스크 GiB-시간", "ساعات GiB للقرص"],
  "vm.energy_kwh": ["Energy (kWh)", "에너지(kWh)", "الطاقة (kWh)"],
};

export const useStateWords: Words = {
  active: ["In use", "사용 중", "قيد الاستخدام"],
  released: ["Released", "해제됨", "مُحرَّر"],
};

export const versionStateWords: Words = {
  active: ["In effect", "적용 중", "ساري"],
  proposed: ["Waiting for approval", "승인 대기", "بانتظار الاعتماد"],
  replaced: ["Replaced by a later version", "이후 버전으로 대체됨", "استُبدل بإصدار لاحق"],
  closed: ["Closed without taking effect", "적용되지 않고 종료됨", "أُغلق دون أن يسري"],
};

export const boundaryWords: Words = {
  none: ["Not split — the result is incomplete", "나누지 않음 — 결과가 불완전함", "لا تُقسَّم — النتيجة غير مكتملة"],
  pro_rata_seconds: ["Split by seconds (pro rata)", "초 단위 비례 분할", "تُقسَّم بالثواني (بالتناسب)"],
};

export const chargeWords: Words = {
  on: ["On — daily usage records take energy uses", "켜짐 — 일별 사용 기록이 에너지 사용을 확보함", "مفعّلة — تحجز سجلات الاستخدام اليومية استخدامات الطاقة"],
  off: ["Off — no energy is billed", "꺼짐 — 에너지를 청구하지 않음", "معطّلة — لا تُفوتر الطاقة"],
};

export const measuredWords: Words = {
  allocated: ["Allocated", "할당량", "المخصص"],
  used: ["Used", "사용량", "المستخدم"],
};

export const capacityUnitWords: Words = {
  logical_cpu: ["Logical CPU", "논리 CPU", "معالج منطقي"],
};

export const roundingWords: Words = {
  floor: ["Round down", "내림", "تقريب للأسفل"],
};

export function word(l: Locale, words: Words, code: string, values: Record<string, string> = {}): string | null {
  const w = words[code];
  if (!w) return null;
  const text = l === "ko" ? w[1] : l === "ar" ? w[2] : w[0];
  return text.replace(/\{(\w+)\}/g, (_, k: string) => values[k] ?? "");
}
