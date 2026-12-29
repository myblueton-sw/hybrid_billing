import {
  useEffect,
  useRef,
  useId,
  useLayoutEffect,
  useState,
  type ReactNode,
} from "react";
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

export function DetailButton({
  active,
  select,
  children,
}: {
  active: boolean;
  select: () => void;
  children: ReactNode;
}) {
  return (
    <button
      className="pf-link"
      type="button"
      aria-expanded={active}
      onClick={(event) => {
        event.currentTarget.focus({ preventScroll: true });
        select();
      }}
    >
      {children} <span aria-hidden="true">{active ? "✓" : "›"}</span>
    </button>
  );
}

type DetailProps = {
  title: string;
  subtitle: ReactNode;
  close?: () => void;
  t: Translator;
  children: ReactNode;
};

export function DetailDrawer(props: DetailProps) {
  if (props.close) return <ComparisonDrawer {...props} close={props.close} />;
  return (
    <section className="pf-inline-detail">
      <header>
        <h2><bdi>{props.title}</bdi></h2>
        <span className="pf-muted">{props.subtitle}</span>
      </header>
      {props.children}
    </section>
  );
}

function ComparisonDrawer({
  title,
  subtitle,
  close,
  t,
  children,
}: Required<DetailProps>) {
  const [wide, setWide] = useState(
    () => window.matchMedia("(min-width: 64rem)").matches,
  );
  const dialog = useRef<HTMLDialogElement>(null);
  const heading = useRef<HTMLElement>(null);
  const id = useId();
  useEffect(() => {
    const media = window.matchMedia("(min-width: 64rem)");
    const update = () => setWide(media.matches);
    media.addEventListener("change", update);
    return () => media.removeEventListener("change", update);
  }, []);
  useLayoutEffect(() => {
    const back = heading.current
      ?.closest(".pf-inspect")
      ?.querySelector(".pf-link[aria-expanded=true]");
    const node = dialog.current;
    if (node) node.showModal();
    else {
      const header = heading.current!;
      header.querySelector("button")?.focus({ preventScroll: true });
      const top = header.getBoundingClientRect().top;
      if (top < 80 || top > window.innerHeight / 2)
        header.scrollIntoView({ block: "start" });
    }
    return () => {
      node?.close();
      if (back instanceof HTMLElement && back.isConnected)
        back.focus({ preventScroll: true });
    };
  }, [wide]);
  useEffect(() => {
    if (!wide) return;
    function dismiss(event: KeyboardEvent) {
      if (
        event.key === "Escape" &&
        !event.defaultPrevented &&
        event.target instanceof Element &&
        event.target.closest(".pf-inspect") &&
        !event.target.closest("dialog, [aria-expanded=true][role=combobox]")
      )
        close();
    }
    document.addEventListener("keydown", dismiss);
    return () => document.removeEventListener("keydown", dismiss);
  }, [wide, close]);
  const content = (
    <>
      <header ref={heading}>
        <div>
          <h2 id={id}>
            <bdi>{title}</bdi>
          </h2>
          <small>{subtitle}</small>
        </div>
        <Button size="compact" onClick={close}>
          {t("Close", "닫기", "إغلاق")}
        </Button>
      </header>
      <div className="pf-drawer-content">{children}</div>
    </>
  );
  return wide ? (
    <aside className="pf-drawer" aria-labelledby={id}>
      {content}
    </aside>
  ) : (
    <dialog
      className="pf-drawer"
      aria-labelledby={id}
      ref={dialog}
      onCancel={(event) => {
        if (event.target !== event.currentTarget) return;
        event.preventDefault();
        close();
      }}
    >
      {content}
    </dialog>
  );
}

export function DetailAmounts({ items }: { items: [string, number][] }) {
  return (
    <dl className="pf-detail-amounts">
      {items.map(([label, value]) => (
        <div key={label}>
          <dt>{label}</dt>
          <dd>
            <bdi dir="ltr">
              {format(value)} <small>USD</small>
            </bdi>
          </dd>
        </div>
      ))}
    </dl>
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
