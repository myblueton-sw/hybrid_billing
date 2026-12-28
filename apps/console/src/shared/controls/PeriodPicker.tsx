import { useId, useRef, useState } from "react";
import type { Locale } from "../types";
import { Icon } from "./Icon";

type Props = {
  l: Locale;
  label: string;
  value: string;
  periods: readonly string[];
  automatic?: string;
  resolved?: string;
  onChange: (period: string) => void;
};

export function PeriodPicker({ l, label, value, periods, automatic, resolved, onChange }: Props) {
  const id = useId();
  const popup = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const current = value || resolved || "";
  const years = Array.from(new Set(periods.map(p => p.slice(0, 4)))).sort();
  const initial = years.includes(current.slice(0, 4)) ? current.slice(0, 4) : years.at(-1) ?? "";
  const [view, setView] = useState("");
  const year = years.includes(view) ? view : initial;
  const formatter = new Intl.DateTimeFormat(l, { month: "short", calendar: "gregory", timeZone: "UTC" });
  const choose = (period: string) => {
    popup.current?.hidePopover();
    trigger.current?.focus();
    if (period !== value) onChange(period);
  };
  if (typeof HTMLElement !== "undefined" && !("showPopover" in HTMLElement.prototype)) {
    return <select aria-label={label} value={value} onChange={e => onChange(e.target.value)}>
      {automatic && <option value="">{automatic}</option>}
      {value && !periods.includes(value) && <option value={value}>{value}</option>}
      {periods.map(p => <option key={p} value={p}>{p}</option>)}
    </select>;
  }
  return <>
    <button type="button" ref={trigger} className="period-trigger" popoverTarget={id}
      aria-haspopup="dialog" aria-label={label + " · " + (value || automatic || current)}
      onClick={() => setView(initial)}>
      <svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round">
        <rect x="3" y="5" width="18" height="16" rx="2"/><path d="M7 3v4m10-4v4M3 10h18m-14 4h2m3 0h2m-7 3h2"/>
      </svg>
      <bdi dir="ltr">{current || "—"}</bdi>
      {!value && automatic && <span className="period-auto">{l === "ko" ? "자동" : l === "ar" ? "تلقائي" : "Auto"}</span>}
      <Icon name="chevron-down" />
    </button>
    <div ref={popup} popover="auto" id={id} className="period-popup" role="dialog" aria-label={label}
      onToggle={e => {
        if (!e.currentTarget.matches(":popover-open")) return;
        const active = e.currentTarget.querySelector<HTMLElement>(".period-grid button");
        (e.currentTarget.querySelector<HTMLElement>('[aria-current="date"]') ?? active ?? e.currentTarget.querySelector("button"))?.focus();
      }}>
      <div className="period-header">
        <strong>{label}</strong>
        {years.length > 1 ? <select aria-label={l === "ko" ? "연도" : l === "ar" ? "السنة" : "Year"} value={year} onChange={e => setView(e.target.value)}>
          {years.map(y => <option key={y} value={y}>{y}</option>)}
        </select> : <strong><bdi dir="ltr">{year}</bdi></strong>}
      </div>
      {year && <div className="period-grid" onKeyDown={e => {
        const items = Array.from(e.currentTarget.querySelectorAll("button"));
        const at = items.indexOf(e.target as HTMLButtonElement);
        const step = l === "ar" ? -1 : 1;
        const moves: Record<string, number> = { ArrowLeft: -step, ArrowRight: step, ArrowDown: 3, ArrowUp: -3 };
        if (!moves[e.key] || at < 0) return;
        e.preventDefault();
        const pos = Number(items[at].dataset.month);
        const next = items.find(item => Number(item.dataset.month) === pos + moves[e.key]);
        (next ?? items[at + Math.sign(moves[e.key])])?.focus();
      }}>
        {Array.from({ length: 12 }, (_, i) => {
          const month = year + "-" + String(i + 1).padStart(2, "0");
          const name = formatter.format(Date.UTC(2024, i, 1));
          return periods.includes(month)
            ? <button key={month} type="button" data-month={i} aria-label={month} aria-current={month === current ? "date" : undefined}
                onClick={() => choose(month)}>{name}</button>
            : <span key={month}>{name}</span>;
        })}
      </div>}
      {automatic && (value ? <button className="period-reset" type="button" onClick={() => choose("")}>{automatic}</button>
        : <p className="period-default">{automatic}</p>)}
    </div>
  </>;
}
