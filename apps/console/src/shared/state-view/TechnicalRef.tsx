import type { ReactNode } from "react";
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

export function SentenceRef({ l, code, children }: { l: Locale; code: string; children: ReactNode }) {
  return (
    <>
      {children}
      <TechnicalRef l={l} code={code} />
    </>
  );
}
