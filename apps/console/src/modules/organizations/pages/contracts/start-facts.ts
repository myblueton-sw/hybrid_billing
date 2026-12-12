import type { Locale } from "../../../../shared/types";
import type { ContractProposal } from "../../../../service/contracts";
import { day } from "./live-format";
import { kp } from "./proposal-copy";
import { ks } from "./start-copy";

export function startFacts(l: Locale, p: ContractProposal): [string, string][] {
  const s = p.start;
  if (p.kind !== "start" || !s) return [];
  const v = s.policy;
  return [
    [ks.name(l), s.name],
    [kp.from(l), kp.fromDay(l, day(l, s.from))],
    [ks.continuation(l), ks.continuationName(l, s.continuation)],
    [kp.termEnd(l), s.term_end ? day(l, s.term_end) : kp.openEnded(l)],
    [kp.colCycle(l), kp.policy(l, v.billing_cycle)],
    [ks.dayBasis(l), kp.policy(l, v.day_basis)],
    [kp.colSuspended(l), kp.policy(l, v.suspended)],
    [kp.colRemainder(l), kp.policy(l, v.remainder)],
    [kp.colGrace(l), kp.graceDays(l, v.grace_days)],
  ];
}
