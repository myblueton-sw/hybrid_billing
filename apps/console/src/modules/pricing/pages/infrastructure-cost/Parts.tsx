import type { ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { StatusBadge } from "../../../../shared/controls/StatusBadge";
import { moneyText } from "../../../calculation/pages/billing-runs/runs-model";
import type { Calculation, VersionState } from "./api";
import { periodText, stamp } from "./model";
import { c, calculationLabel, versionStateLabel } from "./copy";

type Tone = "success" | "warning" | "danger" | "info" | "neutral";
const stateTone: Record<VersionState, Tone> = { draft: "warning", approval_recorded: "success", withdrawn: "neutral" };
const calcTone: Record<Calculation, Tone> = { ready: "success", not_ready: "warning", withdrawn: "neutral" };

export function StateBadge({ l, state }: { l: Locale; state: VersionState }) {
  return <StatusBadge tone={stateTone[state]}>{versionStateLabel(l, state)}</StatusBadge>;
}

export function CalcBadge({ l, state }: { l: Locale; state: Calculation }) {
  return <StatusBadge tone={calcTone[state]}>{calculationLabel(l, state)}</StatusBadge>;
}

export function Money({ amount, currency, exact = false }: { amount: string; currency: string; exact?: boolean }) {
  return <bdi dir="ltr" className="b01-amount" title={`${amount} ${currency}`}>{moneyText(amount, currency, exact)}</bdi>;
}

export function Period({ l, start, end }: { l: Locale; start: string; end: string }) {
  const p = periodText(start, end);
  if ("month" in p) return <bdi dir="ltr" title={`${start} – ${end}`}>{p.month}</bdi>;
  return <span title={`${start} – ${end}`}>{c.endExclusive(l, "\u2068" + p.from + "\u2069", "\u2068" + p.to + "\u2069")}</span>;
}

export const Ltr = ({ v }: { v: string | number }) => <bdi dir="ltr">{v}</bdi>;

export function Id({ v }: { v: string }) {
  return <bdi dir="ltr" className="b01-id" title={v || undefined}>{v || "—"}</bdi>;
}

export function When({ v }: { v: string }) {
  return <bdi dir="ltr">{stamp(v)}</bdi>;
}

export function Person({ l, id, viewer }: { l: Locale; id: string; viewer: string }) {
  return <><Id v={id} />{viewer && id === viewer && <> <span className="b01-muted">{c.youMark(l)}</span></>}</>;
}

export function Facts({ items }: { items: [string, ReactNode][] }) {
  return (
    <dl className="b01-facts">
      {items.map(([label, value]) => <div key={label}><dt>{label}</dt><dd>{value}</dd></div>)}
    </dl>
  );
}

export function Section({ id, title, note, children }: { id: string; title: string; note?: ReactNode; children: ReactNode }) {
  return (
    <section className="b01-section" aria-labelledby={id} data-b01-section={id.replace(/^b01-/, "")}>
      <h3 id={id}>{title}</h3>
      {note && <p className="b01-muted b01-text">{note}</p>}
      {children}
    </section>
  );
}
