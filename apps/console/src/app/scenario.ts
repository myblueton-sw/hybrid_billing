import type { Answer } from "./cost-assistant";

export type Offer = {
  sku: string;
  region: string;
  years: string;
  count: string;
  ri: string;
  sp: string;
  confirmed: boolean;
};
type Alternative = { hourly: string; cost: string; savings: string };
export type Comparison = { offer: Offer } & (
  | { reason: string }
  | {
      hours: number;
      baseline: string;
      avoided: string;
      unused: string;
      ri: Alternative;
      sp: Alternative;
    }
);
export type Summary = {
  rows: number;
  months: string[];
  monthly: string[];
  total: string;
  affiliates: { name: string; amounts: string[] }[];
};
export const sample: Offer = {
  sku: "HANUL-M7I-4XL",
  region: "ap-northeast-2",
  years: "1",
  count: "2900",
  ri: "0.62",
  sp: "0.71",
  confirmed: true,
};
export const blank: Offer = {
  sku: "",
  region: "",
  years: "1",
  count: "",
  ri: "",
  sp: "",
  confirmed: false,
};
const decimal = (x: unknown) =>
  typeof x === "string" && /^-?\d+(\.\d+)?$/.test(x);

export function verifyComparison(
  offer: Offer | undefined,
  result: Comparison | null,
) {
  if (!offer && result === null) return;
  if (
    !offer ||
    !result ||
    (Object.keys(offer) as (keyof Offer)[]).some(
      (k) => offer[k] !== result.offer[k],
    )
  )
    throw Error();
  if ("reason" in result) {
    if (
      !["window", "evidence", "precision", "no_usage"].includes(result.reason)
    )
      throw Error();
    return;
  }
  if (
    !Number.isInteger(result.hours) ||
    result.hours < 1 ||
    result.hours > 2208 ||
    ![
      result.baseline,
      result.avoided,
      result.unused,
      ...[result.ri, result.sp].flatMap((x) => [x.hourly, x.cost, x.savings]),
    ].every(decimal)
  )
    throw Error();
}

export async function pack(file: File) {
  if (!file.size || file.size > 12 * 1024 * 1024) throw Error();
  const data = await file.arrayBuffer();
  const hash = await crypto.subtle.digest("SHA-256", data);
  const snapshot = Array.from(new Uint8Array(hash), (x) =>
    x.toString(16).padStart(2, "0"),
  ).join("");
  const compressed = await new Response(
    new Blob([data]).stream().pipeThrough(new CompressionStream("gzip")),
  ).arrayBuffer();
  if (compressed.byteLength > 750000) throw Error();
  let binary = "";
  for (let i = 0; i < compressed.byteLength; i += 8192)
    binary += String.fromCharCode(
      ...new Uint8Array(
        compressed,
        i,
        Math.min(8192, compressed.byteLength - i),
      ),
    );
  return { snapshot, csv: btoa(binary) };
}

export function checkedUpload(
  result: { snapshot: string; summary: Summary; assistant: Answer },
  digest: string,
) {
  const s = result.summary;
  if (
    result.snapshot !== digest ||
    s.rows !== 23000 ||
    s.months.join() !== "2026-07,2026-08,2026-09" ||
    s.affiliates.length !== 5 ||
    !decimal(s.total) ||
    ![s.monthly, ...s.affiliates.map((x) => x.amounts)].every(
      (x) => x.length === 3 && x.every(decimal),
    )
  )
    throw Error();
  return { ...result.assistant, summary: s };
}
