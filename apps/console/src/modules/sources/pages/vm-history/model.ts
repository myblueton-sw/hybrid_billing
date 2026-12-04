import { AdminError } from "../../../../service/admin";
import type { Checkpoints, Rights, SourceRow, Uses } from "./api";
import type { Key } from "./copy";

export const tabs = ["collection", "assets", "intervals", "attribution", "statements", "capacity"] as const;
export type Tab = (typeof tabs)[number];
export const tabsFor = (rights: Rights): readonly Tab[] => (rights.approve ? tabs : tabs.filter((t) => t !== "capacity"));
export const shownTab = (tab: Tab, rights: Rights): Tab => (tabsFor(rights).includes(tab) ? tab : "collection");

export function tabOf(params: URLSearchParams): Tab {
  const view = params.get("view") ?? "";
  if (view === "gaps" || view === "meters") return "assets";
  return (tabs as readonly string[]).includes(view) ? (view as Tab) : "collection";
}

const idPattern = /^[A-Za-z0-9._:@/-]{1,256}$/;
export const idParam = (params: URLSearchParams, name: string): string => {
  const v = params.get(name) ?? "";
  return idPattern.test(v) ? v : "";
};

export function hashWith(hash: string, changes: Record<string, string>): string {
  const [path, query = ""] = hash.replace(/^#/, "").split("?");
  const q = new URLSearchParams(query);
  for (const [k, v] of Object.entries(changes)) {
    if (v) q.set(k, v);
    else q.delete(k);
  }
  const text = q.toString();
  return "#" + path + (text ? "?" + text : "");
}

export const currentHash = () => (typeof location === "undefined" ? "#/meters" : location.hash);

export function chosenSource(sources: SourceRow[], wanted: string): SourceRow | null {
  return sources.find((s) => s.name === wanted) ?? sources[0] ?? null;
}

export type Failure = "session" | "permission" | "notFound" | "rejected" | "unavailable";
export function failureOf(e: unknown): Failure {
  if (!(e instanceof AdminError)) return "unavailable";
  if (e.failure === "unauthenticated") return "session";
  if (e.failure === "denied") return "permission";
  if (e.code === "unsupported_command") return "notFound";
  if (e.failure === "invalid" || e.failure === "stage") return "rejected";
  return "unavailable";
}

export type Cell = { kind: "count"; n: number } | { kind: "unknown"; reason: Key; n?: number };
export type Summary = { windows: Cell; proposals: Cell; waiting: Cell; stale: Cell };

export function summaryOf(source: SourceRow, checkpoints: Checkpoints | null, uses: Uses | null): Summary {
  const windows: Cell = checkpoints ? { kind: "count", n: checkpoints.streams.reduce((sum, s) => sum + (s.atRisk?.windows ?? 0), 0) } : { kind: "unknown", reason: "checkpointsUnread" };
  const standing = (name: string): Cell => {
    if (!uses) return { kind: "unknown", reason: "usesUnread" };
    if (uses.total > uses.unreconciled.length) return { kind: "unknown", reason: "usesPartial", n: uses.unreconciled.length };
    return { kind: "count", n: uses.unreconciled.filter((u) => u.source === source.name && u.standing === name).length };
  };
  return { windows, proposals: { kind: "count", n: source.pending }, waiting: standing("use_pending"), stale: standing("energy_stale") };
}

export const itemsOf = (tab: Tab): string[] =>
  ["B02:vm:source", "B02:vm:rights", "B02:vm:summary", "B02:vm:views", `B02:vm:${tab}`, ...(tab === "capacity" ? ["B02:vm:profile", "B02:vm:journal-capacity"] : [])];
