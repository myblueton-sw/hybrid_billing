import { parseCanonical } from "../amount/amount-model";

export type CellKind = "text" | "num" | "amount" | "id" | "date";
export type SortDirection = "ascending" | "descending";
export type SortState = { key: string; direction: SortDirection } | null;
export type Density = "standard" | "compact";
export type Show = "always" | "wide" | "narrow";

export const densityPrefix = "hb.table-density.";

const kindClass: Record<CellKind, string> = {
  text: "",
  num: "cell-num",
  amount: "cell-num cell-amount",
  id: "cell-id",
  date: "cell-date",
};

const kindCol: Record<CellKind, string> = {
  text: "col-text",
  num: "col-count",
  amount: "col-amount",
  id: "col-id",
  date: "col-date",
};

export function cellClass(kind: CellKind = "text", extra?: string): string | undefined {
  const out = [kindClass[kind], extra ?? ""].filter(Boolean).join(" ");
  return out || undefined;
}

export function headerKind(kind: CellKind = "text"): CellKind {
  return kind === "num" || kind === "amount" ? kind : "text";
}

export function colClass(kind: CellKind = "text", override?: string): string {
  return override ?? kindCol[kind];
}

export function nextSort(state: SortState, key: string): SortState {
  if (!state || state.key !== key) return { key, direction: "ascending" };
  if (state.direction === "ascending") return { key, direction: "descending" };
  return null;
}

export function ariaSort(state: SortState, key: string): SortDirection | undefined {
  return state && state.key === key ? state.direction : undefined;
}

export function sortRows<R>(rows: readonly R[], compare: ((a: R, b: R) => number) | undefined, state: SortState): R[] {
  if (!state || !compare) return [...rows];
  const sign = state.direction === "ascending" ? 1 : -1;
  return rows
    .map((row, index) => ({ row, index }))
    .sort((a, b) => sign * compare(a.row, b.row) || a.index - b.index)
    .map((x) => x.row);
}

export function sortAllowed(complete: boolean, compare: unknown): boolean {
  return complete && typeof compare === "function";
}

export function compareDecimal(a: string, b: string): number {
  const x = parseCanonical(a), y = parseCanonical(b);
  if (!x || !y) return x ? -1 : y ? 1 : 0;
  if (x.negative !== y.negative) return x.negative ? -1 : 1;
  const sign = x.negative ? -1 : 1;
  if (x.int.length !== y.int.length) return sign * (x.int.length - y.int.length);
  if (x.int !== y.int) return sign * (x.int < y.int ? -1 : 1);
  const width = Math.max(x.frac.length, y.frac.length);
  const fx = x.frac.padEnd(width, "0"), fy = y.frac.padEnd(width, "0");
  return fx === fy ? 0 : sign * (fx < fy ? -1 : 1);
}

export function compareText(tag: string): (a: string, b: string) => number {
  const collator = new Intl.Collator(tag, { numeric: true, sensitivity: "base" });
  return (a, b) => collator.compare(a, b);
}

type Store = Pick<Storage, "getItem" | "setItem">;

export function readDensity(store: Store | undefined, id: string): Density {
  try {
    return store?.getItem(densityPrefix + id) === "compact" ? "compact" : "standard";
  } catch {
    return "standard";
  }
}

export function writeDensity(store: Store | undefined, id: string, density: Density): void {
  try {
    store?.setItem(densityPrefix + id, density);
  } catch {
    return;
  }
}

export function skeletonCells(columns: readonly { show?: Show }[], select: boolean): number {
  return columns.length + (select ? 1 : 0);
}
