import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import type { Locale } from "../shared/types";
import type { Session } from "../service/api";
import { c } from "../service/copy";
import { shellCopy } from "./shell-copy";
import { Button } from "../shared/controls/Button";
import { menuKey, openKey } from "./shell-keys";

export type AccountAction = { key: string; label: string; onSelect: () => void; className?: string };

export function AccountMenuView({ l, session, environment, preview, actions, open, focus, onOpen, onClose, onFocus }: {
  l: Locale;
  session?: Session;
  environment: string;
  preview?: ReactNode;
  actions: AccountAction[];
  open: boolean;
  focus: number;
  onOpen: (focus: number) => void;
  onClose: (restore: boolean) => void;
  onFocus: (focus: number) => void;
}) {
  const id = useId();
  const items = useRef<(HTMLButtonElement | null)[]>([]);
  useEffect(() => {
    if (open) items.current[focus]?.focus();
  }, [open, focus]);
  const label = session ? shellCopy.accountOf(l, session.user) : shellCopy.account(l);
  return (
    <div className="account-menu" data-open={open ? "true" : undefined}>
      <Button
        variant="ghost"
        icon="chevron-down"
        iconAt="end"
        className="header-control account-menu-button"
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={id + "menu"}
        aria-label={label}
        onClick={() => (open ? onClose(false) : onOpen(0))}
        onKeyDown={(e) => {
          const next = openKey(e.key, actions.length);
          if (next === null || e.key === "Enter" || e.key === " ") return;
          e.preventDefault();
          onOpen(next);
        }}
      >
        <span className="account-menu-text" data-short={shellCopy.account(l)}>
          {session ? <bdi dir="ltr">{session.user}</bdi> : shellCopy.account(l)}
          {session && <bdi dir="ltr" className="account-workspace" title={c.workspace(l) + " · " + session.workspace}>{session.workspace}</bdi>}
        </span>
      </Button>
      <div className="account-menu-popover" hidden={!open}>
        <dl className="account-menu-identity">
          {session && (
            <>
              <div>
                <dt>{c.workspace(l)}</dt>
                <dd><bdi dir="ltr">{session.workspace}</bdi></dd>
              </div>
              <div>
                <dt>{shellCopy.signedInAs(l)}</dt>
                <dd><bdi dir="ltr">{session.user}</bdi></dd>
              </div>
            </>
          )}
          <div>
            <dt>{shellCopy.environment(l)}</dt>
            <dd><bdi>{environment}</bdi></dd>
          </div>
        </dl>
        {!session && preview && <p className="account-menu-preview">{preview}</p>}
        <ul id={id + "menu"} role="menu" aria-label={label}>
          {actions.map((a, i) => (
            <li key={a.key} role="none">
              <button
                type="button"
                role="menuitem"
                tabIndex={-1}
                className={a.className}
                ref={(node) => {
                  items.current[i] = node;
                }}
                onClick={() => {
                  onClose(true);
                  a.onSelect();
                }}
                onKeyDown={(e) => {
                  const move = menuKey(e.key, i, actions.length);
                  if (!move) return;
                  if ("focus" in move) {
                    e.preventDefault();
                    onFocus(move.focus);
                  } else {
                    if (move.close === "restore") e.preventDefault();
                    onClose(move.close === "restore");
                  }
                }}
              >
                {a.label}
              </button>
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}

export default function AccountMenu({ l, session, environment, preview, actions, onSignOut }: {
  l: Locale;
  session?: Session;
  environment: string;
  preview?: ReactNode;
  actions: AccountAction[];
  onSignOut?: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [focus, setFocus] = useState(0);
  const root = useRef<HTMLDivElement>(null);
  const all: AccountAction[] = onSignOut
    ? [...actions, { key: "sign-out", label: c.signOut(l), onSelect: onSignOut, className: "service-signout" }]
    : actions;
  useEffect(() => {
    if (!open) return;
    const away = (e: PointerEvent) => {
      if (root.current && e.target instanceof Node && !root.current.contains(e.target)) setOpen(false);
    };
    document.addEventListener("pointerdown", away);
    return () => document.removeEventListener("pointerdown", away);
  }, [open]);
  return (
    <div
      ref={root}
      className="account-menu-root"
      onBlur={(e) => {
        if (open && e.relatedTarget instanceof Node && !e.currentTarget.contains(e.relatedTarget)) setOpen(false);
      }}
    >
      <AccountMenuView
        l={l}
        session={session}
        environment={environment}
        preview={preview}
        actions={all}
        open={open}
        focus={focus}
        onOpen={(next) => {
          setFocus(next);
          setOpen(true);
        }}
        onClose={(restore) => {
          setOpen(false);
          if (restore) root.current?.querySelector<HTMLButtonElement>(".account-menu-button")?.focus();
        }}
        onFocus={setFocus}
      />
    </div>
  );
}
