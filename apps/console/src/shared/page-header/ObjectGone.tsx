import type { Locale } from "../types";

const pick = (l: Locale, w: readonly [string, string, string]) => (l === "ko" ? w[1] : l === "ar" ? w[2] : w[0]);

export const goneWords = {
  title: ["This item can't be shown here", "이 항목은 여기에서 표시할 수 없습니다", "لا يمكن عرض هذا العنصر هنا"],
  body: ["Return to the list in the current scope.", "현재 범위의 목록으로 돌아가세요.", "عد إلى القائمة ضمن النطاق الحالي."],
  back: ["Return to", "돌아가기:", "العودة إلى"],
} as const;

export function ObjectGone({ l, listHref, listLabel }: { l: Locale; listHref: string; listLabel: string }) {
  return (
    <section className="state-view object-gone" data-kind="gone" aria-labelledby="object-gone-title">
      <h2 id="object-gone-title" className="state-view-title">{pick(l, goneWords.title)}</h2>
      <p className="state-view-note">{pick(l, goneWords.body)}</p>
      <p className="object-gone-actions">
        <a href={listHref}>
          {pick(l, goneWords.back)} {listLabel}
        </a>
      </p>
    </section>
  );
}
