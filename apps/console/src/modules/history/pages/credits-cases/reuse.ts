import type { Detail } from "./adjustments-api";
import type { EntryInput } from "./PreviousEntries";

export function reusable(entry: Detail["entries"][number]): EntryInput | null {
  if (!entry.active) return null;
  const [prefix, subtype] = entry.id.split("-");
  if (prefix==="discount" ? !["general","ri","sp","credit"].includes(subtype) : !["fee","once","target_total"].includes(prefix)) return null;
  const type = prefix === "discount" ? subtype : prefix;
  if (type !== "general" && type !== "ri" && type !== "sp" && type !== "credit" &&
      type !== "fee" && type !== "once" && type !== "target_total") return null;
  if (type === "target_total" ? entry.kind !== "target_total" :
    entry.kind !== "fixed" || (prefix === "discount") !== entry.amount.startsWith("-")) return null;
  const method = entry.input_basis==="base_scope"?"scope":entry.input_basis==="base_line"?"percent":entry.input_basis ?? (type==="sp" || type==="ri" ? "percent" : "fixed");
  return {
    type, method, alias:entry.alias ?? "", note:entry.description ?? "",
    input: method === "fixed" ? (entry.target || entry.amount).replace(/^-/,"") : entry.input_rate ?? "",
  };
}
