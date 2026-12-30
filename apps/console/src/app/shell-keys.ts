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

export type UtilityPlace = { tools: "header" | "nav" | "account"; language: "header" | "nav" };

export function utilityPlace(mode: NavMode, persistent: boolean, narrow: boolean): UtilityPlace {
  if (mode === "toggle") return { tools: "nav", language: narrow ? "nav" : "header" };
  if (mode === "none" && !persistent) return { tools: "account", language: "header" };
  return { tools: "header", language: "header" };
}

export type AccountActionKey = "tasks" | "jobs" | "assistant" | "guide" | "support" | "security" | "developer" | "signin-preview";

export function accountActionKeys({ developer, toolsInAccount, tasks, assistant, guide }: {
  guide?: boolean;
  developer: boolean;
  toolsInAccount: boolean;
  tasks: boolean;
  assistant: boolean;
}): AccountActionKey[] {
  const keys: AccountActionKey[] = [];
  if (toolsInAccount) {
    if (tasks) keys.push("tasks");
    keys.push("jobs");
    if (assistant) keys.push("assistant");
  }
  if (guide) keys.push("guide");
  if (toolsInAccount) keys.push("support");
  keys.push("security");
  if (developer) keys.push("developer", "signin-preview");
  return keys;
}
