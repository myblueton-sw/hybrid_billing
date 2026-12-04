import { useEffect, useRef } from "react";
import type { Locale } from "../types";
import { useService } from "../../service/context";
import { deniedGuidance, misc, pick, type Words } from "./copy";
import { StateView } from "./StateView";
import { HidePageChrome } from "../page-chrome";

export const signedOutTitleId = "signed-out-title";

export function signInHref(l: Locale, at: { search: string; hash: string }): string {
  const query = new URLSearchParams(at.search);
  query.set("service", "api");
  query.set("lang", l);
  return `?${query.toString()}${at.hash}`;
}

export function SignedOut({ l, headingLevel = 2, at }: {
  l: Locale;
  headingLevel?: 2 | 3 | 4;
  at?: { search: string; hash: string };
}) {
  const service = useService();
  if (service) {
    const end = service.endSession ?? service.signOut;
    return (
      <StateView
        l={l}
        id="signed-out"
        headingLevel={headingLevel}
        evidence={{ kind: "session-ended" }}
        actions={[{ label: pick(l, misc.signInAgain), onPress: end }]}
      />
    );
  }
  const where = at ?? (typeof location === "undefined" ? { search: "", hash: "" } : location);
  return (
    <StateView
      l={l}
      id="signed-out"
      headingLevel={headingLevel}
      evidence={{ kind: "signed-out" }}
      actions={[{ label: pick(l, misc.signIn), href: signInHref(l, where) }]}
    />
  );
}

export function focusPageHeading(): void {
  requestAnimationFrame(() => {
    const heading = document.querySelector<HTMLElement>("main .page-header h1") ?? document.querySelector<HTMLElement>("main h1");
    if (!heading) return;
    if (!heading.hasAttribute("tabindex")) heading.tabIndex = -1;
    heading.focus();
  });
}

function press(recheck: () => unknown, rechecked: { current: boolean }) {
  rechecked.current = true;
  const pending = recheck();
  if (pending instanceof Promise) void pending.finally(() => setTimeout(() => { rechecked.current = false; }, 250));
}

export function Denied({ l, target, action = misc.readAction, headingLevel = 2, id = "denied", error, onRecheck, wholePage = false }: { l: Locale; target: string; action?: Words; headingLevel?: 2 | 3 | 4; id?: string; error?: unknown; onRecheck?: () => unknown; wholePage?: boolean }) {
  const rechecked = useRef(false);
  useEffect(() => () => {
    if (rechecked.current) focusPageHeading();
  }, []);
  const { code, requestId } = deniedReference(error);
  const outOfScope = code === "scope_denied";
  const recheck = onRecheck ?? (() => location.reload());
  return (
    <>
    {wholePage && <HidePageChrome />}
    <StateView
      l={l}
      id={id}
      headingLevel={headingLevel}
      evidence={{ kind: "denied", action: pick(l, action), target, outOfScope }}
      fromAction
      factsInReference
      guidance={outOfScope ? pick(l, misc.outOfScope) : deniedGuidance(l, target)}
      reference={[code, requestId].filter(Boolean).join(" · ") || undefined}
      actions={[{ label: pick(l, misc.recheckAccess), onPress: () => press(recheck, rechecked) }]}
    />
    </>
  );
}

function deniedReference(error: unknown): { code: string; requestId: string } {
  if (typeof error === "string") return { code: error, requestId: "" };
  if (typeof error !== "object" || error === null) return { code: "", requestId: "" };
  const { code, requestId, request } = error as { code?: unknown; requestId?: unknown; request?: unknown };
  const id = typeof requestId === "string" && requestId ? requestId : typeof request === "string" ? request : "";
  return { code: typeof code === "string" ? code : "", requestId: id };
}

export function isDenied(error: unknown): boolean {
  const code = typeof error === "string" ? error : typeof error === "object" && error !== null ? (error as { code?: unknown }).code : undefined;
  return code === "permission_denied" || code === "scope_denied";
}

export function PreviewLabel({ l }: { l: Locale }) {
  return <span className="preview-session-label">{pick(l, misc.preview)}</span>;
}

export function isSignedOut(error: unknown): boolean {
  if (error === "unauthenticated") return true;
  return typeof error === "object" && error !== null && (error as { code?: unknown }).code === "unauthenticated";
}

export function requeryBlock(blocked: boolean) {
  return blocked ? { "aria-disabled": true as const, "aria-describedby": signedOutTitleId, "data-blocked": "signed-out" } : {};
}
