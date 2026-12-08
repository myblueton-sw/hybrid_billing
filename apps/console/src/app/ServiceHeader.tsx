import type { ReactNode, RefObject } from "react";
import type { Locale } from "../shared/types";
import { shellCopy } from "./shell-copy";

export const navPanelId = "service-nav";

export function NavToggle({ l, open, onToggle, toggleRef }: {
  l: Locale;
  open: boolean;
  onToggle: () => void;
  toggleRef?: RefObject<HTMLButtonElement | null>;
}) {
  return (
    <button
      ref={toggleRef}
      type="button"
      className="header-control planning-menu-button"
      aria-expanded={open}
      aria-controls={navPanelId}
      onClick={onToggle}
    >
      {shellCopy.menu(l)}
      <span className="shell-chevron" aria-hidden="true" />
    </button>
  );
}

export default function ServiceHeader({ logo, toggle, homeHref, onHome, environment, utilities, account }: {
  logo: string;
  toggle?: ReactNode;
  homeHref: string;
  onHome: () => void;
  environment: ReactNode;
  utilities?: ReactNode;
  account: ReactNode;
}) {
  return (
    <header className="planning-header shell-header">
      <div className="shell-header-start">
        {toggle}
        <a
          className="brand"
          dir="ltr"
          href={homeHref}
          onClick={(e) => {
            e.preventDefault();
            onHome();
          }}
        >
          <img className="brand-logo" src={logo} width="155" height="32" alt="Hybrid Billing" />
        </a>
        <span className="planning-installation">{environment}</span>
      </div>
      <div className="shell-header-end">
        {utilities}
        {account}
      </div>
    </header>
  );
}
