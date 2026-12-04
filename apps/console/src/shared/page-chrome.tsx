import { createContext, useContext, useEffect } from "react";

export const PageChrome = createContext<((change: 1 | -1) => void) | null>(null);

export function HidePageChrome() {
  const count = useContext(PageChrome);
  useEffect(() => {
    if (!count) return;
    count(1);
    return () => count(-1);
  }, [count]);
  return null;
}
