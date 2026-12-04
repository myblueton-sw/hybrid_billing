import type { Locale } from "../types";
import { misc, pick } from "./copy";

export function TechnicalRef({ l, code }: { l: Locale; code: string }) {
  if (!code) return null;
  return (
    <details className="tech-ref">
      <summary>{pick(l, misc.technical)}</summary>
      <bdi dir="ltr" className="tech-ref-code">{code}</bdi>
    </details>
  );
}
