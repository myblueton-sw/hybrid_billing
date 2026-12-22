import { useEffect, useRef } from "react";
import type { Locale } from "../shared/types";
import { text as t } from "../shared/copy";
import { dataNotesId } from "../shared/DataNote";

export type DataSourceKind = "demo" | "service" | "preview";

export function dataSourceLabel(l: Locale, source: DataSourceKind): string {
  return source === "demo"
    ? t(l, "Demo data", "데모 데이터", "البيانات التجريبية")
    : source === "service"
      ? t(l, "Service data", "서비스 데이터", "بيانات الخدمة")
      : t(l, "Preview data", "미리보기 데이터", "بيانات المعاينة");
}

export function dataSourceKind(signedIn: boolean, demoServer: boolean): DataSourceKind {
  return !signedIn ? "preview" : demoServer ? "demo" : "service";
}

export function useHeaderDisclosure() {
  const root = useRef<HTMLDetailsElement>(null);
  useEffect(() => {
    const close = (refocus: boolean) => {
      const node = root.current;
      if (!node?.open) return;
      node.open = false;
      if (refocus) node.querySelector("summary")?.focus();
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || !root.current?.open) return;
      e.stopPropagation();
      e.preventDefault();
      close(root.current.contains(document.activeElement));
    };
    const onOutside = (e: Event) => {
      if (root.current && e.target instanceof Node && !root.current.contains(e.target)) close(false);
    };
    document.addEventListener("keydown", onKey, true);
    document.addEventListener("pointerdown", onOutside);
    document.addEventListener("focusin", onOutside);
    return () => {
      document.removeEventListener("keydown", onKey, true);
      document.removeEventListener("pointerdown", onOutside);
      document.removeEventListener("focusin", onOutside);
    };
  }, []);
  return root;
}

export function DataSource({ l, source, detail }: { l: Locale; source: DataSourceKind; detail: string }) {
  const root = useHeaderDisclosure();
  return (
    <details className="data-source" ref={root}>
      <summary>
        <span className="data-source-badge" data-source-kind={source}>
          {dataSourceLabel(l, source)}
        </span>
        <span className="data-source-about">
          <span className="data-source-about-long">{t(l, "About this data", "이 데이터 안내", "حول هذه البيانات")}</span>
          <span className="data-source-about-short" aria-hidden="true">{t(l, "About", "안내", "حول")}</span>
        </span>
        <span className="data-source-cue" aria-hidden="true" />
      </summary>
      <div className="data-source-panel">
        <p>{detail}</p>
        <p>
          {t(
            l,
            "Values that are not known are shown as unknown, never as zero.",
            "알 수 없는 값은 0이 아니라 미확인으로 표시합니다.",
            "القيم غير المعروفة تُعرض على أنها غير معروفة، ولا تُعرض صفراً أبداً.",
          )}
        </p>
        <div id={dataNotesId} className="data-source-notes" />
      </div>
    </details>
  );
}
