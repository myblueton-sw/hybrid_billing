import type { ButtonHTMLAttributes, MouseEvent, ReactNode, Ref } from "react";
import { Icon } from "./Icon";
import type { IconName } from "./icons";

export type ButtonVariant = "primary" | "secondary" | "ghost" | "destructive";
export type ButtonSize = "default" | "compact";

export type ButtonProps = Omit<ButtonHTMLAttributes<HTMLButtonElement>, "disabled" | "type" | "aria-disabled"> & {
  variant?: ButtonVariant;
  size?: ButtonSize;
  type?: "button" | "submit" | "reset";
  blocked?: boolean;
  reasonId?: string;
  busy?: boolean;
  busyLabel?: string;
  icon?: IconName;
  iconAt?: "start" | "end";
  ref?: Ref<HTMLButtonElement>;
  children?: ReactNode;
};

export function describedBy(...ids: (string | undefined | false)[]) {
  const list = ids.filter((id): id is string => !!id);
  return list.length > 0 ? list.join(" ") : undefined;
}

export function Button({ variant = "secondary", size = "default", type = "button", blocked = false, reasonId, busy = false, busyLabel, icon, iconAt = "start", className, onClick, children, "aria-busy": ariaBusy, ...rest }: ButtonProps) {
  const inert = blocked || busy;
  const click = (e: MouseEvent<HTMLButtonElement>) => {
    if (inert) {
      e.preventDefault();
      return;
    }
    onClick?.(e);
  };
  const mark = icon ? <Icon name={icon} className="button-icon" /> : null;
  const showBusy = busy && !!busyLabel;
  const button = (
    <button
      {...rest}
      type={type}
      className={className ? `button ${className}` : "button"}
      data-variant={variant}
      data-size={size === "compact" ? "compact" : undefined}
      aria-disabled={blocked ? "true" : undefined}
      aria-busy={busy || ariaBusy === true || ariaBusy === "true" ? "true" : undefined}
      aria-describedby={describedBy(rest["aria-describedby"], blocked && reasonId)}
      onClick={click}
    >
      {showBusy ? (
        <>
          <span className="button-busy-mark" aria-hidden="true" />
          {busyLabel}
        </>
      ) : (
        <>
          {iconAt === "start" && mark}
          {children}
          {iconAt === "end" && mark}
        </>
      )}
    </button>
  );
  if (busyLabel === undefined) return button;
  return (
    <>
      {button}
      <span className="visually-hidden" role="status" aria-live="polite">{showBusy ? busyLabel : ""}</span>
    </>
  );
}

export function RefreshButton({ children, ...props }: ButtonProps) {
  return <Button {...props} data-refresh="">
    <svg aria-hidden="true" width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" strokeLinejoin="round">
      <path d="M20 10a8 8 0 1 0-1.4 7M20 4v6h-6"/>
    </svg>
    {children}
  </Button>;
}
