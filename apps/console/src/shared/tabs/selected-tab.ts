import { useLayoutEffect, type RefObject } from "react";

export function revealSelectedTab(list: HTMLElement) {
  const tab = list.querySelector<HTMLElement>(':scope > [aria-current], :scope > [aria-selected="true"]');
  if (!tab) return;
  const outer = list.getBoundingClientRect(), inner = tab.getBoundingClientRect();
  if (inner.left < outer.left) list.scrollLeft -= outer.left - inner.left;
  else if (inner.right > outer.right) list.scrollLeft += inner.right - outer.right;
}

export function useSelectedTabInView(ref: RefObject<HTMLElement | null>, selection: string) {
  useLayoutEffect(() => {
    const list = ref.current;
    if (!list) return;
    revealSelectedTab(list);
    let active = true;
    document.fonts?.ready.then(() => { if (active && ref.current) revealSelectedTab(ref.current); });
    return () => { active = false; };
  }, [ref, selection]);
}
