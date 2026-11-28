export type Side = Readonly<{ label: string; revision: string; readAt: string; scope: string }>;

export type Refusal = "missing-revision" | "same-revision" | "other-scope";

export function refusal(before: Side, after: Side): Refusal | null {
  if (!before.revision.trim() || !after.revision.trim()) return "missing-revision";
  if (before.revision === after.revision) return "same-revision";
  if (before.scope !== after.scope) return "other-scope";
  return null;
}
