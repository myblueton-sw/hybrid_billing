type Total = {
  sum: string | null;
  matched: number;
  known: number;
  coverage: "complete" | "partial" | "unavailable";
};
type Bucket = Total & { start: string };
type Partition = Total & {
  unit: string;
  kind: string;
  additive: boolean;
  groups: (Total & { key: [string] })[];
  buckets: Bucket[];
};
export type FocusQuery = {
  measure: "BilledCost" | "EffectiveCost";
  matched: number;
  partitions: Partition[];
  trend?: Bucket[];
};

export function coefficient(value: string) {
  if (!/^-?\d{1,64}(?:\.\d{1,18})?$/.test(value)) throw Error("amount");
  const [whole, fraction = ""] = value.split(".");
  return BigInt(whole + fraction.padEnd(18, "0"));
}

function reconcile(part: Partition, rows: Total[]) {
  let sum = 0n, matched = 0, known = 0;
  for (const row of rows) {
    if (!Number.isSafeInteger(row.matched) || row.matched < 1 ||
        !Number.isSafeInteger(row.known) || row.known < 0 || row.known > row.matched ||
        (row.sum === null) !== (row.known === 0)) throw Error("coverage");
    matched += row.matched;
    known += row.known;
    if (row.sum !== null) sum += coefficient(row.sum);
  }
  if (matched !== part.matched || known !== part.known ||
      (known ? sum !== coefficient(part.sum!) : part.sum !== null) ||
      part.coverage !== (!known ? "unavailable" : known === matched ? "complete" : "partial"))
    throw Error("amount");
}

export function queryParts(query: FocusQuery, measure: FocusQuery["measure"], kind: string, count: number) {
  if (query.measure !== measure || query.matched !== count ||
      query.partitions.reduce((n,p)=>n+p.matched,0) !== count ||
      new Set(query.partitions.map(p=>p.unit)).size !== query.partitions.length)
    throw Error("scope");
  for (const p of query.partitions) {
    if (!p.additive || p.kind !== kind || !/^[A-Z]{3}$/.test(p.unit) ||
        p.matched < 1 || new Set(p.groups.map(g=>g.key[0])).size !== p.groups.length ||
        new Set(p.buckets.map(b=>b.start)).size !== p.buckets.length) throw Error("scope");
    reconcile(p,p.groups);
    reconcile(p,p.buckets);
  }
  return query.partitions;
}

export function billedScope(query: FocusQuery, kind: string, rows: number, unit: string, month: string) {
  const parts = queryParts(query, "BilledCost", kind, rows);
  if (!rows && !parts.length) return;
  const [p] = parts;
  if (parts.length !== 1 || p.unit !== unit || p.coverage !== "complete" ||
      p.buckets.length !== 1 || p.buckets[0].start !== month) throw Error("scope");
  return p;
}
