import { useEffect, useState } from "react";

export const wideQuery = "(min-width: 1280px)";

export function useWide(): boolean {
  const media = typeof window !== "undefined" && typeof window.matchMedia === "function" ? window.matchMedia(wideQuery) : null;
  const [wide, setWide] = useState(media?.matches ?? true);
  useEffect(() => {
    if (!media) return;
    const on = () => setWide(media.matches);
    on();
    media.addEventListener("change", on);
    return () => media.removeEventListener("change", on);
  }, []);
  return wide;
}
