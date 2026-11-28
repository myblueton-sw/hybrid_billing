import type { Locale } from "../types";
import type { Mark } from "../state-view/ValueMark";
import { bases, meanings, say, words } from "./copy";

export type Meaning = keyof typeof meanings;
export type CostBasis = keyof typeof bases;
type ProviderMeaning = "provider-provisional" | "provider-final";

export type Axes =
  | { meaning: ProviderMeaning; costBasis?: CostBasis }
  | { meaning: Exclude<Meaning, ProviderMeaning>; costBasis?: never }
  | { meaning?: undefined; costBasis?: never };

export type AmountValue =
  | { kind: "decimal"; display: string; rounded: boolean }
  | { kind: "mark"; mark: Exclude<Mark["mark"], "verified-zero"> }
  | { kind: "verified-zero"; display: string; basis: string };

export type Exact = { exactPermitted: true; exact: string } | { exactPermitted: false };

export type Conversion = { from?: string; to?: string; rate?: string; rateDate?: string; snapshot?: string; value?: string; valueCurrency?: string };

export type AmountInput = Axes & Exact & { currency?: string; value: AmountValue; conversion?: Conversion };

type Parts = { negative: boolean; int: string; frac: string };

const arabic = "٠١٢٣٤٥٦٧٨٩", persian = "۰۱۲۳۴۵۶۷۸۹";

export function normalizeDisplay(raw: string, decimalComma = false): Parts | null {
  let s = "";
  for (const ch of raw.trim()) {
    const a = arabic.indexOf(ch), p = persian.indexOf(ch);
    s += a >= 0 ? String(a) : p >= 0 ? String(p) : ch;
  }
  s = s.replace(/[−‒–]/g, "-");
  const negative = s.startsWith("-");
  if (negative) s = s.slice(1);
  if (decimalComma) s = s.replace(/[.\s  ٬]/g, "").replace(/[,٫]/g, ".");
  else s = s.replace(/[,\s  ٬]/g, "").replace(/٫/g, ".");
  return canonicalParts(s, negative);
}

export function parseCanonical(raw: string): Parts | null {
  if (!/^-?\d+(\.\d+)?$/.test(raw)) return null;
  const negative = raw.startsWith("-");
  return canonicalParts(negative ? raw.slice(1) : raw, negative);
}

function canonicalParts(s: string, negative: boolean): Parts | null {
  if (!/^\d*(\.\d*)?$/.test(s) || s === "" || s === ".") return null;
  const [i, f = ""] = s.split(".");
  const int = i.replace(/^0+/, "") || "0";
  const frac = f.replace(/0+$/, "");
  const zero = int === "0" && frac === "";
  return { negative: zero ? false : negative, int, frac };
}

const same = (a: Parts, b: Parts) => a.negative === b.negative && a.int === b.int && a.frac === b.frac;

export function representationEqual(display: string, exact: string, decimalComma = false): boolean {
  const d = normalizeDisplay(display, decimalComma), e = parseCanonical(exact);
  return !!d && !!e && same(d, e);
}

function increment(digits: string): string {
  const out = digits.split("");
  for (let i = out.length - 1; i >= 0; i--) {
    if (out[i] !== "9") {
      out[i] = String("0123456789".indexOf(out[i]) + 1);
      return out.join("");
    }
    out[i] = "0";
  }
  return "1" + out.join("");
}

export function plausibleRounding(display: string, exact: string, decimalComma = false): boolean {
  const rawFrac = display.split(decimalComma ? "," : /[.٫]/)[1] ?? "";
  const scale = rawFrac.replace(/[^\d٠-٩۰-۹]/g, "").length;
  const d = normalizeDisplay(display, decimalComma), e = parseCanonical(exact);
  if (!d || !e) return false;
  if (scale > (exact.split(".")[1] ?? "").length) return false;
  if (d.negative !== e.negative && !(d.int === "0" && d.frac === "")) return false;
  const exactFrac = exact.split(".")[1] ?? "";
  if (!/[1-9]/.test(exactFrac.slice(scale))) return false;
  const truncated = e.int + exactFrac.padEnd(scale, "0").slice(0, scale);
  const shown = d.int + d.frac.padEnd(scale, "0");
  const strip = (v: string) => v.replace(/^0+/, "") || "0";
  return strip(shown) === strip(truncated) || strip(shown) === strip(increment(truncated));
}

export function zeroEquivalent(display: string, decimalComma = false): boolean {
  const d = normalizeDisplay(display, decimalComma);
  return !!d && d.int === "0" && d.frac === "";
}

export type Note = "rounded" | "rounded-hidden" | "mismatch" | "zero-unverified";

export type AmountText = {
  meaning: string;
  meaningMissing: boolean;
  basis: string;
  currency: string;
  currencyMissing: boolean;
  display: string;
  mark: Exclude<Mark["mark"], "verified-zero"> | "";
  verifiedBasis: string;
  notes: Note[];
  noteTexts: string[];
  conversion: { line: string[] } | { missing: string } | null;
  exact: string;
};

export function amountText(input: AmountInput, l: Locale, decimalComma = false): AmountText {
  const out: AmountText = {
    meaning: input.meaning ? say(l, meanings[input.meaning]) : say(l, words.noMeaning),
    meaningMissing: !input.meaning,
    basis: input.costBasis ? say(l, bases[input.costBasis]) : "",
    currency: input.currency || say(l, words.noCurrency),
    currencyMissing: !input.currency,
    display: "",
    mark: "",
    verifiedBasis: "",
    notes: [],
    noteTexts: [],
    conversion: null,
    exact: input.exactPermitted === true && typeof input.exact === "string" ? input.exact : "",
  };
  const v = input.value;
  const permitted = input.exactPermitted === true && typeof (input as { exact?: unknown }).exact === "string";
  if (v.kind === "mark") out.mark = v.mark;
  else if (v.kind === "verified-zero") {
    out.display = v.display;
    const exactZero = !permitted || (() => { const e = parseCanonical((input as { exact: string }).exact); return !!e && e.int === "0" && e.frac === ""; })();
    if (zeroEquivalent(v.display, decimalComma) && exactZero) out.verifiedBasis = v.basis;
    else out.notes.push("mismatch");
  } else {
    out.display = v.display;
    if (permitted) {
      const exact = (input as { exact: string }).exact;
      const equal = representationEqual(v.display, exact, decimalComma);
      if (equal === v.rounded || (!equal && !plausibleRounding(v.display, exact, decimalComma))) out.notes.push("mismatch");
      else if (v.rounded) out.notes.push("rounded");
      else if (zeroEquivalent(v.display, decimalComma)) out.notes.push("zero-unverified");
    } else {
      if (zeroEquivalent(v.display, decimalComma)) out.notes.push("zero-unverified");
      if (v.rounded) out.notes.push("rounded-hidden");
    }
  }
  const noteWords = { rounded: words.rounded, "rounded-hidden": words.roundedHidden, mismatch: words.mismatch, "zero-unverified": words.zeroUnverified } as const;
  out.noteTexts = out.notes.map((n) => say(l, noteWords[n]));
  const c = input.conversion;
  if (c) {
    const missing = ([["from", c.from], ["to", c.to], ["rate", c.rate], ["rateDate", c.rateDate], ["snapshot", c.snapshot], ["value", c.value], ["valueCurrency", c.valueCurrency]] as const).filter(([, x]) => !x).map(([k]) => say(l, k === "rateDate" ? words.rateDate : k === "snapshot" ? words.snapshot : k === "valueCurrency" ? words.valueCurrency : words[k]));
    const crossed = c.from !== input.currency || c.to !== c.valueCurrency;
    if (missing.length) out.conversion = { missing: `${say(l, words.conversionMissing)}: ${missing.join(", ")} ${say(l, words.notStated)}` };
    else if (crossed) out.conversion = { missing: say(l, words.mismatch) };
    else out.conversion = { line: [`≈ ${c.to} ${c.value}`, `1 ${c.from} = ${c.rate} ${c.to}`, `${say(l, words.rateDate)} ${c.rateDate}`, `${say(l, words.snapshot)} ${c.snapshot}`] };
  }
  return out;
}
