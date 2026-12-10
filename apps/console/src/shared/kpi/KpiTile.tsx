import { Children, isValidElement, useId, type CSSProperties, type ReactNode } from "react";
import type { Locale } from "../types";
import { StatusBadge, type BadgeTone } from "../controls/StatusBadge";
import { columnVars } from "./columns";
import { kpiCopy } from "./copy";

export type KpiState = "ready" | "loading" | "empty" | "unavailable" | "error";

export type KpiDelta = { direction: "increase" | "decrease" | "unchanged"; value: string; comparison: ReactNode };

type DataAttributes = { [key: `data-${string}`]: string | number | undefined };

export type KpiTileProps = {
  locale: Locale;
  label: ReactNode;
  state?: KpiState;
  value?: ReactNode;
  unit?: ReactNode;
  message?: ReactNode;
  note?: ReactNode;
  delta?: KpiDelta;
  status?: { tone: BadgeTone; text: ReactNode };
  href?: string;
  data?: DataAttributes;
  valueData?: DataAttributes;
};

function Figure({ locale: l, state, value, unit, message, valueData }: Pick<KpiTileProps, "locale" | "value" | "unit" | "message" | "valueData"> & { state: KpiState }) {
  if (state === "ready") {
    return (
      <p className="kpi-figure">
        <span className="kpi-value" {...valueData}>{value}</span>
        {unit !== undefined && <span className="kpi-unit">{unit}</span>}
      </p>
    );
  }
  if (state === "loading") {
    return (
      <p className="kpi-figure kpi-loading">
        <span className="sr-only">{kpiCopy.loading(l)}</span>
        <span className="kpi-skeleton" aria-hidden="true" />
      </p>
    );
  }
  if (state === "error") {
    return (
      <p className="kpi-message" data-kpi-message="error" {...valueData}>
        <span className="kpi-error-lead">{kpiCopy.errorLead(l)}</span> {message ?? kpiCopy.error(l)}
      </p>
    );
  }
  return (
    <p className="kpi-message" data-kpi-message={state} {...valueData}>
      {message ?? (state === "unavailable" ? kpiCopy.unavailable(l) : null)}
    </p>
  );
}

function Delta({ locale: l, delta }: { locale: Locale; delta: KpiDelta }) {
  return (
    <p className="kpi-delta" data-direction={delta.direction}>
      <span className="kpi-delta-word">{kpiCopy[delta.direction](l)}</span> <bdi dir="ltr">{delta.value}</bdi> {delta.comparison}
    </p>
  );
}

export function KpiTile({ locale, label, state = "ready", value, unit, message, note, delta, status, href, data, valueData }: KpiTileProps) {
  const id = useId();
  return (
    <div role="group" aria-labelledby={id} className="kpi-tile" data-kpi-state={state} aria-busy={state === "loading" ? true : undefined} {...data}>
      <div className="kpi-head">
        {href ? <a id={id} className="kpi-label kpi-link" href={href}>{label}</a> : <span id={id} className="kpi-label">{label}</span>}
        {status && <StatusBadge tone={status.tone}>{status.text}</StatusBadge>}
      </div>
      <Figure locale={locale} state={state} value={value} unit={unit} message={message} valueData={valueData} />
      {delta && state === "ready" && <Delta locale={locale} delta={delta} />}
      {note !== undefined && note !== null && <p className="kpi-note">{note}</p>}
    </div>
  );
}

export function KpiGroup({ label, labelledBy, as: Tag = "section", width = "standard", className, data, children }: {
  label?: string;
  labelledBy?: string;
  as?: "section" | "div";
  width?: "standard" | "wide";
  className?: string;
  data?: DataAttributes;
  children: ReactNode;
}) {
  const count = Children.toArray(children).filter(isValidElement).length;
  return (
    <Tag className={className ? `kpi-group ${className}` : "kpi-group"} aria-label={label} aria-labelledby={labelledBy} data-kpi-width={width} style={{ ...columnVars(count), "--kpi-count": String(count) } as CSSProperties} {...data}>
      <div className="kpi-grid">{children}</div>
    </Tag>
  );
}
