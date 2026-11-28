import type { Words } from "../state-view/copy";

export const actors = {
  person: ["Person", "사람", "شخص"],
  ai: ["AI", "AI", "الذكاء الاصطناعي"],
  automation: ["Automation", "자동화", "أتمتة"],
  unknown: ["Actor type not recorded", "행위자 유형 미기록", "نوع الفاعل غير مسجل"],
} as const satisfies Record<string, Words>;

export const words = {
  heading: ["Timeline", "이력", "الخط الزمني"],
  occurred: ["Occurred (UTC)", "발생 시각 (UTC)", "وقت الحدوث (UTC)"],
  received: ["Received (UTC)", "수신 시각 (UTC)", "وقت الاستلام (UTC)"],
  actor: ["Actor", "행위자", "الفاعل"],
  revision: ["Revision", "개정", "المراجعة"],
  reason: ["Reason", "사유", "السبب"],
  missing: ["Not recorded", "기록 없음", "غير مسجل"],
  empty: ["No events in this range.", "이 범위에 이벤트가 없습니다.", "لا توجد أحداث في هذا النطاق."],
  late: ["Received later than it occurred", "발생보다 늦게 수신됨", "استُلم بعد حدوثه"],
  order: ["Listed in the order the service recorded them.", "서비스가 기록한 순서대로 표시합니다.", "مدرجة بالترتيب الذي سجلته الخدمة."],
} as const satisfies Record<string, Words>;
