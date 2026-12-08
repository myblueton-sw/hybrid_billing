export type MenuMove = { focus: number } | { close: "restore" | "leave" } | null;

export function menuKey(key: string, index: number, count: number): MenuMove {
  if (count <= 0) return key === "Escape" ? { close: "restore" } : null;
  if (key === "ArrowDown") return { focus: (index + 1) % count };
  if (key === "ArrowUp") return { focus: (index - 1 + count) % count };
  if (key === "Home") return { focus: 0 };
  if (key === "End") return { focus: count - 1 };
  if (key === "Escape") return { close: "restore" };
  if (key === "Tab") return { close: "leave" };
  return null;
}

export function openKey(key: string, count: number): number | null {
  if (count <= 0) return null;
  if (key === "Enter" || key === " " || key === "ArrowDown") return 0;
  if (key === "ArrowUp") return count - 1;
  return null;
}

export const persistentNavQuery = "(min-width: 1024px)";
export const narrowHeaderQuery = "(max-width: 767px)";

export type NavMode = "persistent" | "toggle" | "none";

export function navMode(persistent: boolean, hasSidebar: boolean): NavMode {
  if (!hasSidebar) return "none";
  return persistent ? "persistent" : "toggle";
}

export function navHidden(mode: NavMode, open: boolean): boolean {
  return mode === "none" || (mode === "toggle" && !open);
}
