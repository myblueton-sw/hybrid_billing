import type { Words } from "../state-view/copy";

export const words = {
  reference: ["Secret reference", "비밀 참조", "مرجع السر"],
  owner: ["Owner", "담당자", "المالك"],
  expires: ["Expires (UTC)", "만료 (UTC)", "ينتهي (UTC)"],
  noExpiry: ["No expiry recorded", "기록된 만료 없음", "لا يوجد انتهاء مسجل"],
  expired: ["Expired", "만료됨", "منتهي"],
  never: ["The secret itself is never shown here. To change it, rotate or replace it.", "비밀값 자체는 여기에 표시하지 않습니다. 바꾸려면 회전하거나 교체하세요.", "لا يُعرض السر نفسه هنا أبدًا. لتغييره، قم بتدويره أو استبداله."],
  rotate: ["Rotate", "회전", "تدوير"],
  replace: ["Replace", "교체", "استبدال"],
  missing: ["Not available", "확인할 수 없음", "غير متاح"],
} as const satisfies Record<string, Words>;
