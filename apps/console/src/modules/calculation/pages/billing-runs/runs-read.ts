import { AdminError } from "../../../../service/admin";
import { Malformed } from "./runs-api";

export type Problem = { kind: "signed-out" } | { kind: "denied"; error: unknown } | { kind: "missing" } | { kind: "failed"; code: string };

export function problemOf(error: unknown): Problem {
  if (error instanceof AdminError) {
    if (error.failure === "unauthenticated") return { kind: "signed-out" };
    if (error.code === "permission_denied" || error.code === "scope_denied" || error.failure === "denied") return { kind: "denied", error };
    if (error.code === "unsupported_command") return { kind: "missing" };
    return { kind: "failed", code: [error.code || error.failure, error.request].filter(Boolean).join(" ") };
  }
  if (error instanceof Malformed) return { kind: "failed", code: error.message };
  return { kind: "failed", code: "unavailable" };
}

export function refusalCode(error: unknown): string {
  if (!(error instanceof AdminError)) return "";
  if (error.code === "prerequisite_failed") return error.fields[0] ?? "";
  return error.code;
}
