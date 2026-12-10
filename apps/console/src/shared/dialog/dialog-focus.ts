export const tabbable = [
  "a[href]",
  "area[href]",
  "button:not([disabled])",
  "input:not([disabled]):not([type=hidden])",
  "select:not([disabled])",
  "textarea:not([disabled])",
  "summary",
  "iframe",
  "[contenteditable=true]",
  "[tabindex]:not([tabindex='-1'])",
].join(", ");

export type ModalNode = { open: boolean; showModal?: () => void; close: () => void; dataset?: Record<string, string | undefined> };
export type Focusable = { isConnected: boolean; focus: () => void };

export function showModal(node: ModalNode): void {
  if (!node.open && typeof node.showModal === "function") node.showModal();
}

export function hide(node: ModalNode | null | undefined): void {
  if (!node?.open) return;
  if (node.dataset) node.dataset.closing = "intended";
  node.close();
}

export const closeDialog = hide;

export type ClosedOutcome = "ignore" | "reopen" | "close";

export function closedOutcome(node: ModalNode, blocked: boolean): ClosedOutcome {
  const intended = node.dataset?.closing === "intended";
  if (node.dataset) delete node.dataset.closing;
  if (intended || node.open) return "ignore";
  return blocked ? "reopen" : "close";
}

export function focusLost<T>(active: T | null, body: T | null, inside: (node: T) => boolean): boolean {
  return active === null || active === body || inside(active);
}

export function returnFocus(opener: Focusable | null, lost: boolean): boolean {
  if (!lost || !opener || !opener.isConnected) return false;
  opener.focus();
  return true;
}

export function trapStep<T>(items: readonly T[], active: T | null, backwards: boolean, precedes: (a: T, b: T) => boolean): T | null {
  const first = items[0];
  const last = items[items.length - 1];
  if (first === undefined || last === undefined) return null;
  if (backwards) return active === null || active === first || precedes(active, first) ? last : null;
  return active === null || active === last || precedes(last, active) ? first : null;
}

export type EscapeOutcome = "close" | "hold";

export function escapeOutcome(blocked: boolean): EscapeOutcome {
  return blocked ? "hold" : "close";
}
