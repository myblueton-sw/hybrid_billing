import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import type { Locale } from "../../../shared/types";
import { t, type CopyKey } from "./screen-copy";
import type { Problem } from "./api";
import { Button } from "../../../shared/controls/Button";

export type Say = (message: string, clearAfter?: number) => void;

export function useLive(): [string, Say] {
  const [message, setMessage] = useState("");
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(() => () => {
    if (timer.current) clearTimeout(timer.current);
  }, []);
  const say = useCallback<Say>((next, clearAfter = 0) => {
    if (timer.current) clearTimeout(timer.current);
    setMessage("");
    setTimeout(() => setMessage(next), 50);
    if (clearAfter > 0) timer.current = setTimeout(() => setMessage(""), clearAfter);
  }, []);
  return [message, say];
}

export function LiveRegion({ message, id }: { message: string; id?: string }) {
  return (
    <div id={id} className="sr-only" role="status" aria-live="polite">
      {message}
    </div>
  );
}

export type Write = (value: string) => Promise<void>;

export const clipboardWrite: Write = (value) =>
  typeof navigator !== "undefined" && navigator.clipboard ? navigator.clipboard.writeText(value) : Promise.reject(new Error("clipboard"));

export async function copyValue(write: Write, value: string, done: (ok: boolean) => void): Promise<boolean> {
  let ok = true;
  try {
    await write(value);
  } catch {
    ok = false;
  }
  done(ok);
  return ok;
}

export function CopyButton({ l, value, name, text, say, success = "copy.copied", write = clipboardWrite }: {
  l: Locale; value: string; name: string; text?: string; say: Say; success?: CopyKey; write?: Write;
}) {
  return (
    <Button className="cloud-copy"
      aria-label={text ? undefined : t(l, "copy.label", { name })}
      onClick={() => void copyValue(write, value, (ok) => say(t(l, ok ? success : "copy.failed"), 2000))}
    >
      {text ?? t(l, "copy.copy")}
    </Button>
  );
}

export function Ltr({ children, mono = false }: { children: ReactNode; mono?: boolean }) {
  return (
    <bdi dir="ltr" className={mono ? "cloud-mono" : undefined}>
      {children}
    </bdi>
  );
}

export function slot(text: string, name: string, node: ReactNode): ReactNode {
  const at = text.indexOf(`{${name}}`);
  if (at < 0) return text;
  return (
    <>
      {text.slice(0, at)}
      {node}
      {text.slice(at + name.length + 2)}
    </>
  );
}

export function External({ l, href, children }: { l: Locale; href: string; children: ReactNode }) {
  return (
    <a href={href} target="_blank" rel="noopener noreferrer">
      {children} {t(l, "link.newWindow")}
    </a>
  );
}

const problemKey: Record<Problem, CopyKey> = {
  overlap: "err.overlap",
  signedOut: "err.other",
  denied: "err.denied",
  busy: "err.busy",
  stale: "err.stale",
  missing: "err.missing",
  reauth: "err.reauth",
  invalid: "err.invalid",
  stage: "err.stage",
  limit: "err.limit",
  other: "err.other",
};

export function ProblemNote({ l, problem, saving = false, onRetry, onReload }: { l: Locale; problem: Problem; saving?: boolean; onRetry?: () => void; onReload?: () => void }) {
  return (
    <div role="alert" className="cloud-problem" data-problem={problem}>
      <p>
        {saving && problem !== "reauth" && problem !== "invalid" && problem !== "other" && <strong>{t(l, "err.notSaved")} </strong>}
        {t(l, problemKey[problem])}
      </p>
      {problem === "stale" && onReload && (
        <Button onClick={onReload}>
          {t(l, "err.staleAction")}
        </Button>
      )}
      {problem === "busy" && onRetry && (
        <Button onClick={onRetry}>
          {t(l, "err.busyAction")}
        </Button>
      )}
    </div>
  );
}

export function displayDate(value: string): string {
  return Number.isFinite(Date.parse(value)) ? new Date(value).toISOString().slice(0, 10) : "";
}

export function focusLater(id: string) {
  if (typeof document === "undefined") return;
  requestAnimationFrame(() => document.getElementById(id)?.focus());
}
