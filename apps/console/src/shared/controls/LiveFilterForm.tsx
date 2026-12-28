import {
  useEffect,
  useRef,
  useState,
  type ComponentPropsWithoutRef,
} from "react";

export function useFilterDraft<T extends Record<string, string>>(applied: T) {
  const scope = JSON.stringify(applied);
  const [current, update] = useState({ scope, draft: applied });
  if (current.scope !== scope) update({ scope, draft: applied });
  return [
    current.scope === scope ? current.draft : applied,
    (draft: T) => update({ scope, draft }),
  ] as const;
}

type Props = ComponentPropsWithoutRef<"form"> & { textOnly?: boolean };
export function LiveFilterForm({ textOnly, onSubmit, ...props }: Props) {
  const timer = useRef<number | undefined>(undefined);
  const composing = useRef(false);
  function cancel() {
    window.clearTimeout(timer.current);
    timer.current = undefined;
  }
  useEffect(() => cancel, []);
  function schedule(form: HTMLFormElement, field: EventTarget) {
    cancel();
    if (composing.current) return;
    const input =
      field instanceof HTMLInputElement &&
      ["search", "text"].includes(field.type);
    if (textOnly && !input) return;
    const url = location.href;
    const suggestion =
      input &&
      field.list &&
      Array.from(field.list.options).some((o) => o.value === field.value);
    timer.current = window.setTimeout(
      () => {
        if (form.isConnected && location.href === url && !composing.current)
          form.requestSubmit();
      },
      input && field.value && !suggestion ? 400 : 0,
    );
  }
  return (
    <form
      {...props}
      data-live-filter=""
      onCompositionStart={() => {
        cancel();
        composing.current = true;
      }}
      onCompositionEnd={(e) => {
        composing.current = false;
        schedule(e.currentTarget, e.target);
      }}
      onChange={(e) => schedule(e.currentTarget, e.target)}
      onResetCapture={cancel}
      onClickCapture={(e) => {
        if (
          e.target instanceof Element &&
          e.target.closest(
            "[data-reset],button[type=reset],button[type=button]:not([aria-expanded])",
          )
        )
          cancel();
      }}
      onSubmit={(e) => {
        e.preventDefault();
        cancel();
        if (!composing.current) onSubmit?.(e);
      }}
    />
  );
}
