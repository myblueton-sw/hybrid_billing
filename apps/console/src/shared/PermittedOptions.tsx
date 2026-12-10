import type { Locale } from "./types";

const words = {
  unavailable: ["Not available", "선택할 수 없음", "غير متاح"],
} as const;

const say = (l: Locale, w: readonly [string, string, string]) => (l === "ko" ? w[1] : l === "ar" ? w[2] : w[0]);

export function permittedChoice(current: string, listed: readonly string[] | undefined, skip: readonly string[] = []): "none" | "listed" | "unavailable" {
  if (!current || skip.includes(current)) return "none";
  return listed?.includes(current) ? "listed" : "unavailable";
}

export function PermittedOptions({ l, current, listed, skip = [], label }: { l: Locale; current: string; listed: readonly string[] | undefined; skip?: readonly string[]; label?: (v: string) => string }) {
  const choice = permittedChoice(current, listed, skip);
  return (
    <>
      {(listed ?? []).filter((v) => v && !skip.includes(v)).map((v) => <option key={v} value={v}>{label ? label(v) : v}</option>)}
      {choice === "unavailable" && (
        <option key={"held:" + current} value={current} disabled>
          {say(l, words.unavailable)}
        </option>
      )}
    </>
  );
}
