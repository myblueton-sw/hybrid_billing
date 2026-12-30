import { checkedTopics, type Answer } from "./cost-assistant";
export type Stream = {
  provider: string;
  service: string;
  affiliate: string;
  region: string;
  resource: string;
  sku: string;
  unit: string;
  covered: number;
  coverageChange: boolean;
  total: string;
  daily: string[];
  monthly: string[];
  forecast: string;
  volume: string | null;
  rate: string | null;
  savings: string | null;
};
export type Report = {
  snapshot: string;
  version: string;
  currency: string;
  months: string[];
  total: string;
  streams: Stream[];
  assistant: Answer;
};
export function micros(value: string) {
  if (typeof value !== "string" || !/^-?\d{1,26}(\.\d{1,6})?$/.test(value))
    throw Error();
  const [whole, part = ""] = value.split(".");
  return BigInt(whole + part.padEnd(6, "0"));
}
export const decimal = (value: bigint) => {
  const s = String(value < 0n ? -value : value).padStart(7, "0");
  return (value < 0n ? "-" : "") + s.slice(0, -6) + "." + s.slice(-6);
};
function total(values: string[]) {
  return values.reduce((n, v) => n + micros(v), 0n);
}
export function aggregate(rows: Stream[]) {
  const optional = (k: "volume" | "rate" | "savings") =>
    rows.some((r) => r[k] === null) ? null : total(rows.map((r) => r[k]!));
  const monthly = [0, 1, 2].map((i) => total(rows.map((r) => r.monthly[i])));
  return {
    rows,
    monthly,
    delta: monthly[2] - monthly[1],
    total: total(rows.map((r) => r.total)),
    forecast: total(rows.map((r) => r.forecast)),
    savings: optional("savings"),
    rate: optional("rate"),
    volume: optional("volume"),
    daily: Array.from({ length: 92 }, (_, i) =>
      total(rows.map((r) => r.daily[i])),
    ),
  };
}
export function group(rows: Stream[], by: (s: Stream) => string) {
  const parts = new Map<string, Stream[]>();
  for (const row of rows) {
    const k = by(row);
    if (!parts.has(k)) parts.set(k, []);
    parts.get(k)!.push(row);
  }
  return [...parts.values()]
    .map(aggregate)
    .sort((a, b) => Number(b.total - a.total));
}
export function checkedReport(r: Report, hash: string) {
  if (
    r.snapshot !== hash ||
    r.version !== "product-v1" ||
    r.currency !== "USD" ||
    JSON.stringify(r.months) !== '["2026-07","2026-08","2026-09"]' ||
    !Array.isArray(r.streams) ||
    !r.streams.length ||
    r.streams.length > 240
  )
    throw Error();
  const ids = new Set<string>();
  for (const s of r.streams) {
    const id = s.provider + ":" + s.resource;
    if (
      ids.has(id) ||
      ![s.service, s.affiliate, s.region, s.resource, s.sku, s.unit].every(
        (x) =>
          typeof x === "string" &&
          /^[A-Za-z0-9][A-Za-z0-9 ._/-]{0,63}$/.test(x),
      ) ||
      !["AWS", "Azure", "GCP", "OCI", "Alibaba", "VMware"].includes(
        s.provider,
      ) ||
      !Number.isInteger(s.covered) ||
      s.covered < 0 ||
      s.covered > 92 ||
      typeof s.coverageChange !== "boolean" ||
      !Array.isArray(s.daily) ||
      s.daily.length !== 92 ||
      !Array.isArray(s.monthly) ||
      s.monthly.length !== 3
    )
      throw Error();
    ids.add(id);
    if (
      s.daily.some((x) => micros(x) < 0n) ||
      total(s.daily) !== micros(s.total) ||
      total(s.daily.slice(-7)) !== micros(s.forecast) ||
      [0, 31, 62].some(
        (start, i) =>
          total(s.daily.slice(start, start + 31)) !== micros(s.monthly[i]),
      )
    )
      throw Error();
    if (
      s.volume !== null &&
      (micros(s.volume) < 0n || micros(s.volume) > micros(s.total))
    )
      throw Error();
    if (s.rate === null || s.volume === null) {
      if (s.savings !== null || s.rate !== null) throw Error();
    } else if (
      micros(s.volume) + micros(s.rate) !== micros(s.savings!) ||
      micros(s.savings!) > micros(s.total)
    )
      throw Error();
  }
  const all = aggregate(r.streams);
  if (
    micros(r.total) !== all.total ||
    checkedTopics(r.assistant).scenario !== null ||
    micros(r.assistant.nextSeven!) !== all.forecast
  )
    throw Error();
  return r;
}

export function peakIndex(daily: bigint[]) {
  return daily.indexOf(daily.reduce((a, b) => (a > b ? a : b)));
}
