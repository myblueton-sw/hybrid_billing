import { useSyncExternalStore } from "react";

const narrowQuery = "(max-width: 767px)";

export function useNarrowList(): boolean {
  return useSyncExternalStore(
    (callback) => {
      if (typeof window === "undefined" || !window.matchMedia) return () => undefined;
      const list = window.matchMedia(narrowQuery);
      list.addEventListener("change", callback);
      return () => list.removeEventListener("change", callback);
    },
    () => (typeof window !== "undefined" && !!window.matchMedia ? window.matchMedia(narrowQuery).matches : false),
    () => false,
  );
}
