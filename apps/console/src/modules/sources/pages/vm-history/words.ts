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

export function word(l: Locale, words: Words, code: string, values: Record<string, string> = {}): string | null {
  const w = words[code];
  if (!w) return null;
  const text = l === "ko" ? w[1] : l === "ar" ? w[2] : w[0];
  return text.replace(/\{(\w+)\}/g, (_, k: string) => values[k] ?? "");
}
