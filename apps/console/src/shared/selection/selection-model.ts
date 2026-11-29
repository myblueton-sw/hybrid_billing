import type { FixedList } from "../../service/target-lists";

export type Notice = "" | "scope-cleared" | "expired" | "count-confirmed" | "discarded";

export type SelectionState = {
  scope: string;
  filter: string;
  ticked: ReadonlySet<string>;
  fixed: FixedList | null;
  fixedFilter: string;
  confirmed: boolean;
  notice: Notice;
};

export type SelectionView = {
  onPage: number;
  hidden: number;
  canTickPage: boolean;
  fixed: null | {
    list: FixedList;
    keepsOwnFilter: boolean;
    awaitsConfirm: boolean;
    usable: boolean;
  };
  notice: Notice;
};

export function initialSelection(scope: string, filter: string): SelectionState {
  return { scope, filter, ticked: new Set(), fixed: null, fixedFilter: "", confirmed: false, notice: "" };
}

export function tick(s: SelectionState, id: string, on: boolean): SelectionState {
  if (s.fixed) return s;
  const ticked = new Set(s.ticked);
  if (on) ticked.add(id);
  else ticked.delete(id);
  return { ...s, ticked, notice: "" };
}

export function tickPage(s: SelectionState, ids: readonly string[], on: boolean): SelectionState {
  if (s.fixed) return s;
  const ticked = new Set(s.ticked);
  for (const id of ids) {
    if (on) ticked.add(id);
    else ticked.delete(id);
  }
  return { ...s, ticked, notice: "" };
}

export function clearTicks(s: SelectionState): SelectionState {
  return { ...s, ticked: new Set(), notice: "" };
}

export function fixAsksFirst(s: SelectionState): boolean {
  return s.ticked.size > 0;
}

export type FixRequest = { scope: string; filter: string };

export function fixRequest(s: SelectionState): FixRequest {
  return { scope: s.scope, filter: s.filter };
}

export function fixedList(s: SelectionState, list: FixedList, sent: FixRequest): { state: SelectionState; discard: FixedList | null } {
  if (sent.scope !== s.scope || s.fixed) return { state: s, discard: list };
  return { state: { ...s, ticked: new Set(), fixed: list, fixedFilter: sent.filter, confirmed: !list.count_changed, notice: "" }, discard: null };
}

export function changedList(s: SelectionState, list: FixedList): SelectionState {
  if (!s.fixed || s.fixed.id !== list.id) return s;
  return { ...s, fixed: list, notice: "" };
}

export function confirmCount(s: SelectionState): SelectionState {
  if (!s.fixed || s.confirmed) return s;
  return { ...s, confirmed: true, notice: "count-confirmed" };
}

export function scopeChanged(s: SelectionState, scope: string, filter: string): { state: SelectionState; discard: FixedList | null } {
  if (scope === s.scope) return { state: filterChanged(s, filter), discard: null };
  const lost = s.fixed !== null || s.ticked.size > 0;
  return { state: { ...initialSelection(scope, filter), notice: lost ? "scope-cleared" : "" }, discard: s.fixed };
}

export function filterChanged(s: SelectionState, filter: string): SelectionState {
  return filter === s.filter ? s : { ...s, filter };
}

export function listLost(s: SelectionState, reason: "expired" | "discarded"): SelectionState {
  return { ...s, fixed: null, fixedFilter: "", confirmed: false, notice: reason };
}

export function selectionView(s: SelectionState, visible: readonly string[]): SelectionView {
  const shown = new Set(visible);
  let onPage = 0;
  for (const id of s.ticked) if (shown.has(id)) onPage++;
  const fixed = s.fixed && { list: s.fixed, keepsOwnFilter: s.fixedFilter !== s.filter, awaitsConfirm: !s.confirmed, usable: s.confirmed };
  return { onPage, hidden: s.ticked.size - onPage, canTickPage: !s.fixed && visible.length > 0, fixed, notice: s.notice };
}
