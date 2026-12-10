import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent, type ReactNode, type Ref, type RefObject, type SyntheticEvent } from "react";
import type { Locale } from "../types";
import { dialogCopy } from "./copy";
import { closedOutcome, escapeOutcome, focusLost, hide, returnFocus, showModal, tabbable, trapStep } from "./dialog-focus";

export type DialogSize = "small" | "medium" | "large" | "side";

export type DialogProps = {
  l: Locale;
  titleId: string;
  title: ReactNode;
  titleRef?: Ref<HTMLHeadingElement>;
  headerEnd?: ReactNode;
  describedBy?: string;
  onClose: () => void;
  closeBlocked?: boolean | string;
  footer?: ReactNode;
  onSubmit?: (event: FormEvent<HTMLFormElement>) => void;
  size?: DialogSize;
  className?: string;
  dialogRef?: RefObject<HTMLDialogElement | null>;
  returnFocusTo?: RefObject<HTMLElement | null>;
  lang?: string;
  dir?: "ltr" | "rtl";
  children?: ReactNode;
};

function currentFocus(): HTMLElement | null {
  if (typeof document === "undefined") return null;
  return document.activeElement instanceof HTMLElement ? document.activeElement : null;
}

function precedes(a: Element, b: Element): boolean {
  return (a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0;
}

function stops(node: HTMLDialogElement): HTMLElement[] {
  return [...node.querySelectorAll<HTMLElement>(tabbable)].filter((el) => el.getClientRects().length > 0 && !el.closest("[inert]"));
}

export function heldReason(l: Locale, closeBlocked: boolean | string | undefined): string {
  if (!closeBlocked) return "";
  return typeof closeBlocked === "string" ? closeBlocked : dialogCopy.held(l);
}

export function Dialog({ l, titleId, title, titleRef, headerEnd, describedBy, onClose, closeBlocked, footer, onSubmit, size = "medium", className, dialogRef, returnFocusTo, lang, dir, children }: DialogProps) {
  const own = useRef<HTMLDialogElement>(null);
  const node = dialogRef ?? own;
  const opener = useRef<HTMLElement | null>(currentFocus());
  const [held, setHeld] = useState(false);
  const reason = heldReason(l, closeBlocked);
  const heldId = `${titleId}-held`;
  useEffect(() => {
    if (!reason) setHeld(false);
  }, [reason]);
  useEffect(() => {
    const d = node.current;
    if (!d) return;
    showModal(d);
    return () => {
      hide(d);
      const active = currentFocus();
      returnFocus(returnFocusTo?.current ?? opener.current, focusLost(active, document.body, (el) => d.contains(el)));
    };
  }, []);
  const escape = () => {
    if (escapeOutcome(!!reason) === "hold") {
      setHeld(true);
      return;
    }
    onClose();
  };
  const keyDown = (event: KeyboardEvent<HTMLDialogElement>) => {
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      escape();
      return;
    }
    if (event.key !== "Tab") return;
    const d = event.currentTarget;
    const items = stops(d);
    if (items.length === 0) {
      event.preventDefault();
      return;
    }
    const active = currentFocus();
    const target = trapStep(items, active && d.contains(active) && active !== d ? active : null, event.shiftKey, precedes);
    if (!target) return;
    event.preventDefault();
    target.focus();
  };
  const cancel = (event: SyntheticEvent<HTMLDialogElement>) => {
    event.preventDefault();
    escape();
  };
  const closed = (event: SyntheticEvent<HTMLDialogElement>) => {
    const d = event.currentTarget;
    const outcome = closedOutcome(d, !!reason);
    if (outcome === "reopen") {
      showModal(d);
      setHeld(true);
    } else if (outcome === "close") onClose();
  };
  const described = [describedBy, held && reason ? heldId : ""].filter(Boolean).join(" ") || undefined;
  const parts = (
    <>
      <header className="modal-dialog-header">
        <h2 id={titleId} className="modal-dialog-title" tabIndex={titleRef ? -1 : undefined} ref={titleRef}>
          {title}
        </h2>
        {headerEnd}
      </header>
      <div className="modal-dialog-body">{children}</div>
      <p id={heldId} className="modal-dialog-held" role="status">
        {held && reason ? reason : ""}
      </p>
      {footer && <div className="modal-dialog-footer">{footer}</div>}
    </>
  );
  return (
    <dialog
      ref={node}
      className={className ? `modal-dialog ${className}` : "modal-dialog"}
      data-size={size}
      aria-modal="true"
      aria-labelledby={titleId}
      aria-describedby={described}
      lang={lang}
      dir={dir}
      onKeyDown={keyDown}
      onCancel={cancel}
      onClose={closed}
    >
      {onSubmit ? (
        <form className="modal-dialog-form" onSubmit={onSubmit} noValidate>
          {parts}
        </form>
      ) : (
        parts
      )}
    </dialog>
  );
}
