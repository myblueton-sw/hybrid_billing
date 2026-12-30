import type { Comparison, Summary } from "./scenario";
type Group = { key: [string | null]; sum: string };
export type Evidence = {
  query: {
    connections: string[];
    revision: number;
    time: { from: string; until: string };
    filters: { BillingMonth: string[]; BillingCurrency: string[] };
  };
  snapshot: string;
  part: { groups: Group[]; sum: string; unit: string; buckets: unknown[] };
};
export const topics = [
  "cost",
  "forecast",
  "commitments",
  "operations",
] as const;
const checks = [
  "rates",
  "concentration",
  "change",
  "baseline",
  "history",
  "coverage",
  "utilization",
] as const;
export type Answer = {
  scenario: Comparison | null;
  summary?: Summary;
  check: (typeof checks)[number] | null;
  focus: (typeof topics)[number] | null;
  month: string;
  top: Group | null;
  change: string | null;
  nextSeven: string | null;
};
type Result = {
  snapshot: string;
  partitions: Evidence["part"][];
  releases: {
    connection: string;
    revision: number;
    start: string;
    end: string;
  }[];
  assistant: Answer;
};

export function checkedAnswer(e: Evidence, r: Result) {
  const q = e.query;
  const a = checkedTopics(r.assistant);
  const source = r.releases[0];
  if (
    !a ||
    !source ||
    r.releases.length !== 1 ||
    source.connection !== q.connections[0] ||
    source.revision !== q.revision ||
    source.start !== q.time.from ||
    source.end !== q.time.until ||
    e.snapshot !== r.snapshot ||
    a.month !== q.filters.BillingMonth[0] ||
    e.part.unit !== q.filters.BillingCurrency[0] ||
    JSON.stringify(r.partitions) !== JSON.stringify([e.part]) ||
    (a.top !== null &&
      !e.part.groups.some((g) => JSON.stringify(g) === JSON.stringify(a.top)))
  )
    throw Error();
  return a;
}

export function checkedTopics(a: Answer) {
  if (
    !a ||
    (a.check !== null && (!a.focus || !checks.includes(a.check))) ||
    (a.focus !== null && !topics.includes(a.focus)) ||
    ![a.change, a.nextSeven].every(
      (x) => x === null || (typeof x === "string" && /^-?\d+(\.\d+)?$/.test(x)),
    )
  )
    throw Error();
  return a;
}
