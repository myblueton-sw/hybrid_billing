import type { Locale } from "../../../../shared/types";
import { rationaleProblem } from "../../../../shared/preservation/model";
import { translator } from "./adjustments-copy";

export type EntryType = "general" | "ri" | "sp" | "credit" | "fee" | "once" | "target_total";
export const rateOnly = (type: EntryType) => type === "ri" || type === "sp";
export const editKind = (type: EntryType) =>
  type === "fee" || type === "once" || type === "target_total" ? type : "discount";

export function entryLabels(l: Locale) {
  const t = (ko: string, en: string, ar: string) => l === "ko" ? ko : l === "ar" ? ar : en;
  return {
    general: t("일반 할인", "General discount", "خصم عام"),
    ri: t("예약 인스턴스 할인 (RI)", "Reserved Instance (RI)", "خصم مثيل محجوز (RI)"),
    sp: t("절감형 플랜 할인 (SP)", "Savings Plans (SP)", "خصم خطط التوفير (SP)"),
    credit: t("크레딧 차감", "Credit", "رصيد دائن"),
    once: t("추가 요금", "Additional charge", "رسوم إضافية"),
    fee: t("이번 달 고정 요금", "This month’s fee", "رسوم هذا الشهر"),
    target_total: translator(l)("target_total"),
  };
}

export function entryTitle(l: Locale, id: string, kind: string) {
  const [prefix, subtype] = id.split("-");
  if (prefix === "discount" && ["general","ri","sp","credit"].includes(subtype))
    return entryLabels(l)[subtype as EntryType];
  return translator(l)(["fee","discount","once"].includes(prefix) ? prefix : kind);
}

export function EntryTypeField({l, type, change, scoped}: {
  l: Locale; type: EntryType; change: (type: EntryType) => void; scoped?: boolean;
}) {
  return <label className="entry-field">
    {l === "ko" ? "조정 유형" : l === "ar" ? "نوع التسوية" : "Adjustment type"}
    <select value={type} onChange={e => change(e.target.value as EntryType)}>
      {Object.entries(entryLabels(l)).map(([key,label]) =>
        (scoped || key !== "target_total") && <option key={key} value={key}>{label}</option>)}
    </select>
  </label>;
}

export function EntryNote({l, note, change}: {l: Locale; note: string; change: (v: string) => void}) {
  const t = (ko: string, en: string, ar: string) => l === "ko" ? ko : l === "ar" ? ar : en;
  const problem = rationaleProblem(note);
  return <label className="entry-field adjustment-note">
    {t("항목 설명 (필수)", "Item description (required)", "وصف البند (مطلوب)")}
    <input required dir="auto" value={note} onChange={e=>change(e.target.value)} aria-invalid={!!note && !!problem}
      placeholder={t("적용 대상과 사유", "What this covers and why", "نطاق التعديل وسببه")}/>
    {note && problem && <small role="alert">{problem === "long"
      ? t("256바이트 이내로 작성하세요.", "Use up to 256 bytes.", "اكتب 256 بايت كحد أقصى.")
      : t("설명을 입력하세요.", "Enter a description.", "أدخل الوصف.")}</small>}
  </label>;
}

export function EntryHint({l,type}: {l: Locale; type: EntryType}) {
  const t = (ko: string, en: string, ar: string) => l === "ko" ? ko : l === "ar" ? ar : en;
  if (rateOnly(type)) return <span>{t("선택한 서비스 순액에 수동으로 적용합니다. 이미 반영된 약정 할인은 제외하세요.", "Manual rate on the selected line net. Exclude benefits already applied.", "نسبة يدوية على صافي البند المحدد. استبعد المزايا المطبقة مسبقًا.")}</span>;
  if (type === "credit") return <span>{t("이미 반영된 크레딧을 제외한 차감액을 입력하세요.", "Enter only the credit still due.", "أدخل الرصيد المتبقي فقط.")}</span>;
  return null;
}

export const invalidAlias = (v:string) => Array.from(v.trim()).length>48 || /[^\p{L}\p{M}\p{N}\p{P}\p{S} ]/u.test(v);

export function EntryAlias({l,value,change}:{l:Locale;value:string;change:(v:string)=>void}) {
  return <label className="entry-field entry-alias">
    {l==="ko"?"운영자 별칭 (선택)":l==="ar"?"اسم داخلي (اختياري)":"Internal alias (optional)"}
    <input value={value} dir="auto" aria-invalid={invalidAlias(value)} onChange={e=>change(e.target.value)}/>
    {invalidAlias(value) && <small role="alert">{l==="ko"?"표시 가능한 문자 48자 이내로 입력하세요.":l==="ar"?"استخدم 48 حرفًا ظاهرًا كحد أقصى.":"Use up to 48 printable characters."}</small>}
  </label>;
}
