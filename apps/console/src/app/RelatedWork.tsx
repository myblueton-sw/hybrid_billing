import { useEffect, useRef } from "react";
import type { Locale } from "../shared/types";
import { local } from "../planning/copy";

export type RelatedLink = { id: string; label: string; href: string; onGo: () => void };

export function RelatedWork({ l, links }: { l: Locale; links: RelatedLink[] }) {
  const root = useRef<HTMLDetailsElement>(null);
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const node = root.current;
      if (e.key !== "Escape" || !node?.open) return;
      e.stopPropagation();
      e.preventDefault();
      const inside = node.contains(document.activeElement);
      node.open = false;
      if (inside) node.querySelector("summary")?.focus();
    };
    const onPointer = (e: PointerEvent) => {
      const node = root.current;
      if (node?.open && e.target instanceof Node && !node.contains(e.target)) node.open = false;
    };
    document.addEventListener("keydown", onKey, true);
    document.addEventListener("pointerdown", onPointer);
    return () => {
      document.removeEventListener("keydown", onKey, true);
      document.removeEventListener("pointerdown", onPointer);
    };
  }, []);
  const name = local(l, ["관련 업무", "Related work", "الأعمال ذات الصلة"]);
  return (
    <details ref={root} className="service-related shell-disclosure">
      <summary className="service-related-toggle">
        {name}
        <span className="shell-chevron" aria-hidden="true" />
      </summary>
      <nav className="service-related-menu" aria-label={name}>
        {links.map((link) => (
          <a
            key={link.id}
            href={link.href}
            onClick={(e) => {
              if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
              e.preventDefault();
              root.current?.removeAttribute("open");
              link.onGo();
            }}
          >
            {link.label}
          </a>
        ))}
      </nav>
    </details>
  );
}
