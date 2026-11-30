export type IntakeCommand =
  | "intake.source_upload" | "intake.source_reattach" | "intake.source_abandon" | "intake.extraction_verify" | "intake.source_publish"
  | "intake.source_retire_propose" | "intake.source_retire_approve" | "intake.source_revision_withdraw_propose" | "intake.source_revision_withdraw_approve";

export type UploadCall = { request: string; key: string; expected: string; rationale: string };

export function uploadQuery(fields: Record<string, string>, call: UploadCall): string {
  const q = new URLSearchParams();
  for (const [name, value] of Object.entries(fields)) if (value !== "") q.set(name, value);
  q.set("request_id", call.request);
  q.set("idempotency_key", call.key);
  q.set("expected_revision", call.expected);
  q.set("rationale", call.rationale);
  return q.toString();
}
