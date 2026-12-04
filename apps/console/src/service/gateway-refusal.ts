const gatewayFields = ["code", "retry", "next_action", "request_id", "operation_id", "fields", "retry_after_ms"];

export function gatewayRefusalOf(data: unknown): { code: string; requestId: string } | null {
  if (!data || typeof data !== "object" || Array.isArray(data)) return null;
  const body = data as Record<string, unknown>;
  if (!Object.keys(body).every((k) => gatewayFields.includes(k))) return null;
  if (typeof body.retry !== "boolean" || typeof body.next_action !== "string") return null;
  if (typeof body.code !== "string" || !/^[a-z][a-z0-9_]{0,79}$/.test(body.code)) return null;
  const requestId = typeof body.request_id === "string" && /^[A-Za-z0-9._:-]{1,128}$/.test(body.request_id) ? body.request_id : "";
  return { code: body.code, requestId };
}
