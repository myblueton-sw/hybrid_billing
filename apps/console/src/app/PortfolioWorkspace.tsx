import { useEffect, useRef, useId, type ReactNode } from "react";
import { Button } from "../shared/controls/Button";
import { format, type Translator } from "./portfolio-model";

export function Measures({
  items,
}: {
  items: [string, number, "USD" | "count" | "change"][];
}) {
  return (
    <dl className="pf-measures">
      {items.map(([label, value, kind]) => (
        <div key={label}>
          <dt>{label}</dt>
          <dd>
            <bdi dir="ltr">
              {kind === "count"
                ? value.toLocaleString("en-US")
                : (kind === "change" && value > 0 ? "+" : "") + format(value)}
              {kind !== "count" && <small>USD</small>}
            </bdi>
          </dd>
        </div>
      ))}
    </dl>
  );
}

export function DetailDrawer({
  title,
  close,
  t,
  children,
}: {
  title: string;
  close: () => void;
  t: Translator;
  children: ReactNode;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  const id = useId();
  useEffect(() => {
    const node = ref.current!;
    const back = document.activeElement;
    node.showModal();
    return () => {
      node.close();
      if (back instanceof HTMLElement && back.isConnected)
        back.focus({ preventScroll: true });
    };
  }, []);
  return (
    <dialog
      className="pf-drawer"
      aria-labelledby={id}
      ref={ref}
      onCancel={(e) => {
        if (e.target !== e.currentTarget) return;
        e.preventDefault();
        close();
      }}
      onClick={(e) => {
        if (e.target === e.currentTarget) {
          const box = e.currentTarget.getBoundingClientRect();
          if (e.clientX < box.left || e.clientX > box.right) close();
        }
      }}
    >
      <header>
        <h2 id={id}>
          <bdi>{title}</bdi>
        </h2>
        <Button size="compact" onClick={close}>
          {t("Close", "닫기", "إغلاق")}
        </Button>
      </header>
      <div className="pf-drawer-content">{children}</div>
    </dialog>
  );
}

export function Pager({
  t,
  page,
  count,
  go,
}: {
  t: Translator;
  page: number;
  count: number;
  go: (n: number) => void;
}) {
  if (count <= 1) return null;
  return (
    <div className="pf-pages">
      <Button size="compact" blocked={page <= 1} onClick={() => go(page - 1)}>
        {t("Previous", "이전", "السابق")}
      </Button>
      <bdi dir="ltr">
        {page} / {count}
      </bdi>
      <Button
        size="compact"
        blocked={page >= count}
        onClick={() => go(page + 1)}
      >
        {t("Next", "다음", "التالي")}
      </Button>
    </div>
  );
}
