import type { Explanation } from "../../../calculation/pages/billing-runs/explain-api";
import { sumDecimals } from "../../../calculation/pages/claim-history/model";
import type { Detail } from "./adjustments-api";

export type EditKind = "discount" | "once" | "fee" | "target_total";
export type Posting = {
  id: string;
  name: string;
  sku: string;
  source: string;
  current: string;
  bundle: boolean;
};

export function postingScope(d: Detail, data?: Explanation | null) {
  const c = data?.top.candidates[0];
  if (
    !data ||
    !c ||
    data.withheld ||
    data.top.candidates.length !== 1 ||
    data.period !== d.period ||
    data.top.contract !== d.contract ||
    data.top.customer !== d.customer ||
    c.id !== d.candidate ||
    c.digest !== d.candidate_digest ||
    (c.convertedCurrency || c.currency) !== d.currency ||
    data.layers.length !== 1 ||
    data.bounds.truncated ||
    data.bounds.accountsTruncated ||
    data.bounds.linesTruncated.length ||
    !data.lines?.totals.complete ||
    data.lines.next ||
    data.lines.items.length !== data.lines.totals.count
  )
    return null;
  const layer = data.layers[0];
  if (
    layer.held ||
    layer.candidate !== c.id ||
    !layer.account ||
    !layer.provider
  )
    return null;
  const lines = new Map(data.lines.items.map((x) => [x.id, x]));
  if (
    lines.size !== data.lines.items.length ||
    data.lines.items.some(
      (x) =>
        x.candidate !== c.id ||
        x.provider !== layer.provider ||
        x.account !== layer.account ||
        x.excluded ||
        x.notSold,
    ) ||
    new Set(d.lines.map((x) => x.id)).size !== d.lines.length ||
    sumDecimals(d.lines.map((x) => x.adjusted)) !== sumDecimals([d.total]) ||
    sumDecimals(d.lines.map((x) => x.amount)) !== sumDecimals([d.source]) ||
    sumDecimals([c.converted || c.total]) !== sumDecimals([d.source])
  )
    return null;
  const rows: Posting[] = [];
  const billable = d.lines.filter((x) => x.id !== "monthly-service-fee");
  for (const x of billable) {
    const src = lines.get(x.id);
    const bundle =
      !src &&
      x.charge === "monthly-bundle" &&
      billable.length === 1 &&
      lines.size > 0;
    if (!bundle && (!src || billable.length !== lines.size)) return null;
    rows.push({
      id: x.id,
      name: src?.service || src?.productName || src?.sku || x.id,
      sku: src?.sku || "",
      source:x.amount, current: x.adjusted,
      bundle,
    });
  }
  if (!rows.length) return null;
  return {
    provider: layer.providerName || layer.provider,
    account: layer.account,
    rows,
    subtotal: sumDecimals(rows.map((x) => x.current)),
  };
}

export function quoteEdit(
  kind: EditKind,
  input: string,
  percent: boolean,
  current: string,
  total: string,
  basis: string,
  scale: number,
  mode = "exact",
) {
  if (
    !/^(0|[1-9]\d{0,29})(\.\d{1,4})?$/.test(input) ||
    !/[1-9]/.test(input) ||
    !Number.isInteger(scale) ||
    scale < 0 ||
    scale > 4
  )
    return null;
  const units = (s: string) => BigInt(s.replace(".", ""));
  const places = (s: string) => s.split(".")[1]?.length ?? 0;
  let magnitude = sumDecimals([input]);
  if (percent) {
    if (kind === "target_total" || kind === "fee") return null;
    const denominator = 10n ** BigInt(places(input) + places(basis) + 2);
    const numerator = units(input) * units(basis) * 10n ** BigInt(scale);
    if (numerator <= 0n || units(input)>100n*10n**BigInt(places(input))) return null;
    const rem=numerator%denominator;
    let quotient=numerator/denominator;
    if(rem){
      if(!["half_even","half_up","away_from_zero","toward_zero","floor","ceiling"].includes(mode))return null;
      if(mode==="away_from_zero" || mode==="floor"&&kind==="discount" || mode==="ceiling"&&kind!=="discount" ||
        (mode==="half_up" || mode==="half_even") && (2n*rem>denominator || 2n*rem===denominator && (mode==="half_up"||quotient%2n===1n)))quotient++;
    }
    if(!quotient)return null;
    const digits = quotient
      .toString()
      .padStart(scale + 1, "0");
    magnitude = sumDecimals([
      scale ? digits.slice(0, -scale) + "." + digits.slice(-scale) : digits,
    ]);
  }
  if (places(magnitude) > scale) return null;
  const delta =
    kind === "target_total"
      ? sumDecimals([magnitude, "-" + current])
      : kind === "discount"
        ? "-" + magnitude
        : magnitude;
  const after = sumDecimals([current, delta]);
  if (after === "0" || after.startsWith("-") || delta === "0") return null;
  return { delta, after, net: sumDecimals([total, delta]) };
}
