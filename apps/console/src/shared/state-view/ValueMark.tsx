import type { Locale } from "../types";
import { marks, misc, pick } from "./copy";

export type Mark = { mark: "verified-zero"; value: string; basis: string } | { mark: keyof typeof marks };

export function ValueMark({ l, value }: { l: Locale; value: Mark }) {
  if (value.mark === "verified-zero")
    return (
      <span className="value-mark" data-mark="verified-zero">
        <bdi dir="ltr">{value.value}</bdi> <span className="value-mark-qual">{pick(l, misc.verified)}</span>
        <span className="visually-hidden"> {value.basis}</span>
      </span>
    );
  return <span className="value-mark" data-mark={value.mark}>{pick(l, marks[value.mark])}</span>;
}
