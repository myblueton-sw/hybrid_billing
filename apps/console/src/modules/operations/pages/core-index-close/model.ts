import { operationsQuery } from "../../../../shared/scope-query";
import type { ContractParty, Cycle, Item, Progress, Stage } from "./api";
import { closingStages, validCycleID } from "./api";

export type CloseStanding = "not_proposed" | "proposed" | "closed";

export function closeStanding(cycle: Cycle): CloseStanding {
  if (!cycle.close) return "not_proposed";
  return cycle.close.state === "closed" ? "closed" : "proposed";
}

function carried(query: URLSearchParams): string {
  const lang = query.get("lang");
  const next = operationsQuery(query);
  if (lang) next.set("lang", lang);
  return next.toString();
}

function withQuery(path: string, parts: string[]): string {
  const q = parts.filter(Boolean).join("&");
  return q ? `${path}?${q}` : path;
}

export function listHref(query: URLSearchParams): string {
  return withQuery("#/closing", [carried(query)]);
}

export function cycleHref(id: string, query: URLSearchParams, past = ""): string {
  return withQuery("#/closing", ["cycle=" + encodeURIComponent(id), past ? "past=" + encodeURIComponent(past) : "", carried(query)]);
}

export function monthHref(period: string, query: URLSearchParams): string {
  return withQuery("#/billing-runs/" + encodeURIComponent(period), [carried(query)]);
}

export type Selection = { kind: "list" } | { kind: "cycle"; id: string; past: string } | { kind: "unknown" };

export function selectionOf(query: URLSearchParams): Selection {
  const id = query.get("cycle");
  if (id === null || id === "") return { kind: "list" };
  const past = query.get("past") ?? "";
  return validCycleID(id) ? { kind: "cycle", id, past: validCycleID(past) ? past : "" } : { kind: "unknown" };
}

export function pastDueSince(stage: Stage | undefined, item: Item): string {
  if (!stage) return "";
  if (item.state === "open" && stage.progress.openPastDue > 0) return stage.progress.currentDue;
  if (item.state === "held" && stage.progress.heldPastDue > 0) return stage.progress.currentDue;
  return "";
}

export function pastDueRows(rows: readonly ItemRow[], stage: Stage | undefined): ItemRow[] {
  if (!stage) return [];
  return rows.filter((r) => {
    const item = r.byStage.get(stage.stage);
    return !!item && pastDueSince(stage, item) !== "";
  });
}

export function customerTitle(contract: string, party: ContractParty | undefined, names: ReadonlyMap<string, string>): { title: string; sub: string } {
  const title = (party?.customer && names.get(party.customer)) || party?.name || contract;
  const sub = party?.name && party.name !== title ? `${party.name} · ${contract}` : contract === title ? "" : contract;
  return { title, sub };
}

export function orderedStages(stages: readonly Stage[]): Stage[] {
  const rank = (s: string) => {
    const i = (closingStages as readonly string[]).indexOf(s);
    return i < 0 ? closingStages.length : i;
  };
  return [...stages].sort((a, b) => rank(a.stage) - rank(b.stage) || a.stage.localeCompare(b.stage));
}

export function finished(p: Progress): number {
  return p.done + p.waived;
}

export function pastDue(p: Progress): number {
  return p.openPastDue + p.heldPastDue;
}

export function moved(p: Progress): boolean {
  return p.originalDue !== p.currentDue;
}

export type ItemRow = { contract: string; byStage: ReadonlyMap<string, Item> };

export function itemRows(items: readonly Item[]): ItemRow[] {
  const rows = new Map<string, Map<string, Item>>();
  for (const item of items) {
    const row = rows.get(item.contract) ?? new Map<string, Item>();
    row.set(item.stage, item);
    rows.set(item.contract, row);
  }
  return [...rows.keys()].sort().map((contract) => ({ contract, byStage: rows.get(contract)! }));
}

export function mergeItems(earlier: readonly Item[], later: readonly Item[]): Item[] {
  const seen = new Set(earlier.map((x) => x.contract + "/" + x.stage));
  return [...earlier, ...later.filter((x) => !seen.has(x.contract + "/" + x.stage))];
}

export function when(iso: string): string {
  return iso ? iso.replace("T", " ").replace(/:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})$/, (_, __, zone: string) => (zone === "Z" ? " UTC" : " " + zone)) : "—";
}

export function newestFirst(cycles: readonly Cycle[]): Cycle[] {
  return [...cycles].sort((a, b) => b.period.localeCompare(a.period) || a.id.localeCompare(b.id));
}
