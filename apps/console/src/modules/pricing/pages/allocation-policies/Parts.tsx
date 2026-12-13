import type { ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { StatusBadge } from "../../../../shared/controls/StatusBadge";
import { moneyText } from "../../../calculation/pages/billing-runs/runs-model";
import type { Approval, Calculation, RunState } from "./api";
import { periodText, stamp } from "./model";
import { approvalLabel, c, calculationLabel, runStateLabel } from "./copy";

type Tone = "success" | "warning" | "danger" | "info" | "neutral";
const approvalTone: Record<Approval, Tone> = { awaiting_approval: "warning", approved: "success", simulation_only: "neutral" };
const stateTone: Record<RunState, Tone> = { staging: "warning", held: "warning", sealed: "info", published: "success", withdrawn: "neutral" };
const calcTone: Record<Calculation, Tone> = { ready: "success", review: "info", not_ready: "warning", withdrawn: "neutral" };

export function ApprovalBadge({ l, approval }: { l: Locale; approval: Approval }) {
  return <StatusBadge tone={approvalTone[approval]}>{approvalLabel(l, approval)}</StatusBadge>;
}

export function StateBadge({ l, state }: { l: Locale; state: RunState }) {
  return <StatusBadge tone={stateTone[state]}>{runStateLabel(l, state)}</StatusBadge>;
}

export function CalcBadge({ l, state }: { l: Locale; state: Calculation }) {
  return <StatusBadge tone={calcTone[state]}>{calculationLabel(l, state)}</StatusBadge>;
}

export function Money({ amount, currency, exact = false }: { amount: string; currency: string; exact?: boolean }) {
  return <bdi dir="ltr" className="b03-amount" title={`${amount} ${currency}`}>{moneyText(amount, currency, exact)}</bdi>;
}

export function Period({ l, start, end }: { l: Locale; start: string; end: string }) {
  const p = periodText(start, end);
  if ("month" in p) return <bdi dir="ltr" title={`${start} – ${end}`}>{p.month}</bdi>;
  return <span title={`${start} – ${end}`}>{c.endExclusive(l, "⁨" + p.from + "⁩", "⁨" + p.to + "⁩")}</span>;
}

export const Ltr = ({ v }: { v: string | number }) => <bdi dir="ltr">{v}</bdi>;

export function Id({ v }: { v: string }) {
  return <bdi dir="ltr" className="b03-id" title={v || undefined}>{v || "—"}</bdi>;
}

export function When({ v }: { v: string }) {
  return <bdi dir="ltr">{stamp(v)}</bdi>;
}

export function Person({ l, id, viewer }: { l: Locale; id: string; viewer: string }) {
  if (!id) return <>—</>;
  return <><Id v={id} />{viewer && id === viewer && <> <span className="b03-muted">{c.youMark(l)}</span></>}</>;
}

export function Facts({ items }: { items: [string, ReactNode][] }) {
  return (
    <dl className="b03-facts">
      {items.map(([label, value]) => <div key={label}><dt>{label}</dt><dd>{value}</dd></div>)}
    </dl>
  );
}

export function Section({ id, title, note, children }: { id: string; title: string; note?: ReactNode; children: ReactNode }) {
  return (
    <section className="b03-section" aria-labelledby={id} data-b03-section={id.replace(/^b03-/, "")}>
      <h3 id={id}>{title}</h3>
      {note && <p className="b03-muted b03-text">{note}</p>}
      {children}
    </section>
  );
}
