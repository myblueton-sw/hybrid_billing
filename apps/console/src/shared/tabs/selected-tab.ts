import { useEffect, useLayoutEffect, type RefObject } from "react";

export function revealSelectedTab(list: HTMLElement) {
  const tab = list.querySelector<HTMLElement>(':scope > [aria-current], :scope > [aria-selected="true"]');
  if (tab) revealTab(list, tab);
}

function revealTab(list: HTMLElement, tab: HTMLElement) {
  const outer = list.getBoundingClientRect(), inner = tab.getBoundingClientRect();
  if (inner.left < outer.left) list.scrollLeft -= outer.left - inner.left;
  else if (inner.right > outer.right) list.scrollLeft += inner.right - outer.right;
}

export function markTabOverflow(list: HTMLElement) {
  const offset = Math.abs(list.scrollLeft);
  const room = list.scrollWidth - list.clientWidth;
  list.toggleAttribute("data-more-start", room > 1 && offset > 1);
  list.toggleAttribute("data-more-end", room > 1 && offset < room - 1);
}

export function useSelectedTabInView(ref: RefObject<HTMLElement | null>, selection: string) {
  useLayoutEffect(() => {
    const list = ref.current;
    if (!list) return;
    revealSelectedTab(list);
    markTabOverflow(list);
    let active = true;
    document.fonts?.ready.then(() => {
      if (active && ref.current) {
        revealSelectedTab(ref.current);
        markTabOverflow(ref.current);
      }
    });
    return () => { active = false; };
  }, [ref, selection]);
  useEffect(() => {
    const list = ref.current;
    if (!list) return;
    const mark = () => markTabOverflow(list);
    const focus = (e: FocusEvent) => {
      if (e.target instanceof HTMLElement && e.target.parentElement === list) revealTab(list, e.target);
    };
    list.addEventListener("scroll", mark, { passive: true });
    list.addEventListener("focusin", focus);
    const observer = typeof ResizeObserver === "undefined" ? undefined : new ResizeObserver(() => { revealSelectedTab(list); mark(); });
    observer?.observe(list);
    return () => {
      list.removeEventListener("scroll", mark);
      list.removeEventListener("focusin", focus);
      observer?.disconnect();
    };
  }, [ref]);
}
