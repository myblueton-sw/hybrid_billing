import { useId, useState } from "react";
import type { Locale } from "../types";
import { text as t } from "../copy";

export const rowListLimit = 8;

export function useRowListMore(scope: string, count: number) {
  const limit = rowListLimit;
  const [opened, setOpened] = useState<string | null>(null);
  const id = useId();
  const expanded = opened === scope;
  const more = count > limit;
  return {
    table: { id, "data-row-limit": more && !expanded ? "" : undefined },
    control: { id, count, limit, more, expanded, toggle: () => setOpened(expanded ? null : scope) },
  };
}

export function RowListMore({ value, locale: l }: { value: ReturnType<typeof useRowListMore>["control"]; locale: Locale }) {
  if (!value.more) return null;
  const hidden = value.count - value.limit;
  return (
    <div className="row-list-more">
      <button type="button" aria-controls={value.id} aria-expanded={value.expanded} onClick={value.toggle}>
        {value.expanded
          ? t(l, `Show the first ${value.limit} rows only`, `처음 ${value.limit}행만 보기`, `عرض الصفوف الأولى فقط (${value.limit})`)
          : t(l, `Show ${hidden} more rows on this page`, `이 페이지의 ${hidden}행 더 보기`, `عرض باقي صفوف هذه الصفحة (${hidden})`)}
      </button>
    </div>
  );
}
