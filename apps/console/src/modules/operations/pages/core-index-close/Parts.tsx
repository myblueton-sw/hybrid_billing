import { Fragment, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { StatusBadge } from "../../../../shared/controls/StatusBadge";
import type { Cycle, ItemState, Policy } from "./api";
import { closeStanding, when } from "./model";
import { c, itemStateLabel } from "./copy";

export function Ltr({ v }: { v: string | number }) {
  return <bdi dir="ltr" className="u02-ltr">{v}</bdi>;
}

export function Fill({ text, values }: { text: string; values: Record<string, ReactNode> }) {
  const parts = text.split(/(\{\w+\})/);
  return (
    <>
      {parts.map((part, i) => {
        const key = /^\{(\w+)\}$/.exec(part)?.[1];
        return <Fragment key={i}>{key && key in values ? values[key] : part}</Fragment>;
      })}
    </>
  );
}

export function ItemState({ l, state, pastSince }: { l: Locale; state: ItemState; pastSince: string }) {
  if (!pastSince) return <span className="u02-state">{itemStateLabel(l, state)}</span>;
  return (
    <span className="u02-lines">
      {state !== "open" && <span className="u02-state">{itemStateLabel(l, state)}</span>}
      <StatusBadge tone="warning"><Fill text={c.pastSince(l)} values={{ when: <Ltr v={when(pastSince)} /> }} /></StatusBadge>
    </span>
  );
}

export function CloseBadge({ l, cycle }: { l: Locale; cycle: Cycle }) {
  const standing = closeStanding(cycle);
  if (standing === "closed") return <StatusBadge tone="neutral">{c.closeClosed(l)}</StatusBadge>;
  if (standing === "proposed") return <StatusBadge tone="info"><Fill text={c.closeProposed(l)} values={{ who: <Ltr v={cycle.close!.proposer} /> }} /></StatusBadge>;
  return <span className="u02-muted">{c.closeNot(l)}</span>;
}

export function PolicyPanel({ l, policy }: { l: Locale; policy: Policy }) {
  return (
    <section className="u02-policy u02-card" aria-labelledby="u02-policy-title" data-policy={policy.calendarApproval}>
      <h2 id="u02-policy-title">{c.policyHead(l)}</h2>
      <p>{policy.calendarApproval === "on" ? c.policyOn(l) : c.policyOff(l)}</p>
      <p className="u02-muted">
        {policy.changedBy ? <Fill text={c.policyChanged(l)} values={{ who: <Ltr v={policy.changedBy} />, when: <Ltr v={when(policy.changedAt)} /> }} /> : c.policyDefault(l)}
      </p>
    </section>
  );
}
