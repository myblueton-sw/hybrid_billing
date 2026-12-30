import { checkedTopics, topics, type Answer } from "./cost-assistant";
export type Offer = {
  name: string;
  discount: number;
  unit: "budget" | "instances" | "annual" | "cores";
  size: string;
  cost: string;
  saving: string;
};
export type Outlook = {
  month: string;
  validationMonth: string;
  daily: string[];
  total: string;
  validation: string;
  reason: "scope" | "covered" | "basis" | "inventory" | null;
  offers: Offer[];
};
export const diagnostics = [
  "credits",
  "inventory",
  "usage",
  "rate",
  "coverage",
  "idle",
  "error",
  "baseline",
] as const;
export type Stream = {
  quantityEffects?: string[];
  diagnostic?: (typeof diagnostics)[number];
  outlook: Outlook;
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
  ranking?: (typeof topics)[number];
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
export function best(row: Stream) {
  return row.outlook.offers.reduce<Offer | null>(
    (winner, item) =>
      micros(item.saving) > (winner ? micros(winner.saving) : 0n)
        ? item
        : winner,
    null,
  );
}
export function aggregate(rows: Stream[]) {
  const eligible = rows.filter((r) => r.outlook.offers.length);
  const commitment = eligible.length
    ? eligible.reduce((v, r) => v + micros(best(r)?.saving ?? "0"), 0n)
    : null;
  const forecast = total(rows.map((r) => r.outlook.total));
  const optional = (k: "volume" | "rate" | "savings") =>
    rows.some((r) => r[k] === null) ? null : total(rows.map((r) => r[k]!));
  const monthly = [0, 1, 2].map((i) => total(rows.map((r) => r.monthly[i])));
  return {
    rows,
    monthly,
    delta: monthly[2] - monthly[1],
    total: total(rows.map((r) => r.total)),
    forecast,
    eligible,
    commitment,
    after: commitment === null ? null : forecast - commitment,
    validation: total(rows.map((r) => r.outlook.validation)),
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
    (r.ranking !== undefined && !topics.includes(r.ranking)) ||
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
    if (s.quantityEffects !== undefined) {
      if (!Array.isArray(s.quantityEffects) || s.quantityEffects.length !== 2)
        throw Error();
      s.quantityEffects.forEach(micros);
    }
    if (
      s.diagnostic !== undefined &&
      (!diagnostics.includes(s.diagnostic) || !s.quantityEffects)
    )
      throw Error();
    ids.add(id);
    const o = s.outlook;
    if (
      !o ||
      o.month !== "2026-10" ||
      o.validationMonth !== "2026-09" ||
      !Array.isArray(o.daily) ||
      o.daily.length !== 31 ||
      o.daily.some((v) => micros(v) < 0n) ||
      total(o.daily) !== micros(o.total) ||
      micros(o.validation) < 0n ||
      !Array.isArray(o.offers) ||
      o.offers.length > 2 ||
      (o.offers.length
        ? o.reason !== null || s.covered > 0
        : !["scope", "basis", "covered", "inventory"].includes(
            o.reason ?? "",
          )) ||
      new Set(o.offers.map((v) => v.name)).size !== o.offers.length
    )
      throw Error();
    for (const a of o.offers) {
      if (
        typeof a.name !== "string" ||
        !/^[A-Za-z][A-Za-z0-9 ]{1,30}$/.test(a.name) ||
        !["budget", "instances", "annual", "cores"].includes(a.unit) ||
        !Number.isInteger(a.discount) ||
        a.discount < 0 ||
        a.discount >= 100 ||
        micros(a.size) <= 0n ||
        micros(a.cost) < 0n ||
        micros(a.saving) + micros(a.cost) !== micros(o.total)
      )
        throw Error();
    }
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
    micros(r.assistant.nextSeven!) !== total(all.rows.map((s) => s.forecast))
  )
    throw Error();
  return r;
}

export function peakIndex(daily: bigint[]) {
  return daily.indexOf(daily.reduce((a, b) => (a > b ? a : b)));
}

export function drivers(data: ReturnType<typeof aggregate>, index: 0 | 1) {
  const delta = data.monthly[index + 1] - data.monthly[index];
  if (data.rows.some((s) => !s.quantityEffects)) return null;
  const usage = total(data.rows.map((s) => s.quantityEffects![index]));
  return { usage, rate: delta - usage, delta };
}

export function rankingFor(report: Report, prompt: string) {
  if (report.assistant.focus) return report.assistant.focus;
  if (report.ranking) return report.ranking;
  if (
    /(?:^|[^a-z0-9])(?:ri|sp)(?![a-z0-9])|savings? plans?|reserved instance|약정|예약|التزام|التوفير/i.test(
      prompt,
    )
  )
    return "commitments";
  if (/forecast|predict|next|예측|예상|다음|توقع|المقبل/i.test(prompt))
    return "forecast";
  if (/save|saving|waste|reduce|절감|줄이|최적화|توفير|خفض/i.test(prompt))
    return "operations";
  return "cost";
}
