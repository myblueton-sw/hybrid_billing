import { createContext, useCallback, useContext, useEffect, useMemo, useReducer, useState, type ReactNode } from "react";
import type { Locale } from "../types";
import { Button } from "../controls/Button";
import { Icon } from "../controls/Icon";
import type { IconName } from "../controls/icons";
import { toastCopy } from "./copy";
import { autoDismissMs, emptyToasts, toastReducer, type ToastInput, type ToastItem, type ToastTone } from "./toast-model";

export type ToastApi = { show: (toast: ToastInput) => void; dismiss: (id: number) => void; clear: () => void };

const noop: ToastApi = { show: () => undefined, dismiss: () => undefined, clear: () => undefined };

const ToastContext = createContext<ToastApi>(noop);

export function useToast(): ToastApi {
  return useContext(ToastContext);
}

const icons: Record<ToastTone, IconName> = {
  success: "status-success",
  info: "status-info",
  warning: "status-warning",
  error: "status-error",
};

function ToastCard({ l, item, paused, onDismiss }: { l: Locale; item: ToastItem; paused: boolean; onDismiss: (id: number) => void }) {
  const wait = autoDismissMs(item.tone);
  useEffect(() => {
    if (wait === null || paused) return;
    const timer = setTimeout(() => onDismiss(item.id), wait);
    return () => clearTimeout(timer);
  }, [wait, paused, item.id, onDismiss]);
  return (
    <div className="toast" data-tone={item.tone}>
      <Icon name={icons[item.tone]} className="toast-icon" />
      <div className="toast-text">
        <p className="toast-message">
          <strong className="toast-word">{toastCopy.word(l, item.tone)}</strong> {item.message}
        </p>
        {item.detail && <p className="toast-detail">{item.detail}</p>}
      </div>
      <Button variant="ghost" size="compact" icon="close" className="toast-dismiss" aria-label={toastCopy.dismiss(l)} onClick={() => onDismiss(item.id)} />
    </div>
  );
}

export function ToastRegion({ l, items, onDismiss }: { l: Locale; items: readonly ToastItem[]; onDismiss: (id: number) => void }) {
  const [hovered, setHovered] = useState(false);
  const [focused, setFocused] = useState(false);
  return (
    <section
      className="toast-region"
      aria-label={toastCopy.region(l)}
      onMouseEnter={() => setHovered(true)}
      onMouseLeave={() => setHovered(false)}
      onFocus={() => setFocused(true)}
      onBlur={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setFocused(false);
      }}
    >
      <div className="toast-list" role="status" aria-live="polite" aria-relevant="additions text">
        {items.map((item) => (
          <ToastCard key={item.id} l={l} item={item} paused={hovered || focused} onDismiss={onDismiss} />
        ))}
      </div>
    </section>
  );
}

export function ToastProvider({ l, children }: { l: Locale; children: ReactNode }) {
  const [state, dispatch] = useReducer(toastReducer, emptyToasts);
  const dismiss = useCallback((id: number) => dispatch({ type: "dismiss", id }), []);
  const api = useMemo<ToastApi>(() => ({ show: (toast) => dispatch({ type: "show", toast }), dismiss, clear: () => dispatch({ type: "clear" }) }), [dismiss]);
  return (
    <ToastContext.Provider value={api}>
      {children}
      <ToastRegion l={l} items={state.items} onDismiss={dismiss} />
    </ToastContext.Provider>
  );
}
