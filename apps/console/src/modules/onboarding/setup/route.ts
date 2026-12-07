export const setupIdPattern = /^setup-[1-9][0-9]{0,9}$/;

export type CloudRoute = { kind: "new" } | { kind: "detail"; id: string } | { kind: "wizard"; id: string };

export function cloudRouteOf(parts: string[]): CloudRoute | null {
  if (parts.length === 1 && parts[0] === "new") return { kind: "new" };
  if (parts.length === 1 && setupIdPattern.test(parts[0])) return { kind: "detail", id: parts[0] };
  if (parts.length === 2 && setupIdPattern.test(parts[0]) && parts[1] === "setup") return { kind: "wizard", id: parts[0] };
  return null;
}
