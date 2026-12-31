export type Receipt = {
  release_id: string;
  source_revision: string;
  state: string;
  operation_state: string;
  row_count: number;
  version: string;
  file_digest: string;
  manifest_digest: string;
  created_at: string;
};
export type Receipts = {
  releases: Receipt[];
  more_releases: boolean;
  quarantine: {
    receipt_id: string;
    source_revision: string;
    reason: string;
    operation_state: string;
  }[];
  more_quarantine: boolean;
};
export type Profile = {
  profile: string;
  workspace: string;
  connection: string;
  account: string;
  period_start: string;
  period_end: string;
  versions: string[];
  max_bytes: number;
};
export class ServiceError extends Error {
  constructor(
    public code: string,
    public requestId: string,
  ) {
    super(code);
  }
}
function refusalCode(status: number, body: unknown): string {
  const fields = body && typeof body === "object" ? (body as { code?: unknown; error?: unknown }) : {};
  if (signedOut(status, body)) return "unauthenticated";
  if (typeof fields.error === "string" && fields.error) return fields.error;
  if (status === 403 && fields.code === "permission_denied") return "permission_denied";
  return "service_unavailable";
}
function signedOut(status: number, body: unknown): boolean {
  if (status === 401) return true;
  const fields = body && typeof body === "object" ? (body as { code?: unknown; error?: unknown }) : {};
  return fields.code === "unauthenticated" || fields.error === "unauthenticated";
}
export async function request<T>(
  path: string,
  signal: AbortSignal,
  init: RequestInit = {},
  base = "/api/local-imports",
): Promise<T> {
  let response: Response;
  try {
    response = await fetch(base + path, {
      ...init,
      signal,
      cache: "no-store",
      headers: { "X-HB-Local-Client": "1", ...init.headers },
    });
  } catch (e) {
    if (signal.aborted) throw e;
    throw new ServiceError("service_unavailable", "");
  }
  let body;
  try {
    body = await response.json();
  } catch {
    throw new ServiceError(response.status === 401 ? "unauthenticated" : "service_unavailable", "");
  }
  if (response.status === 403 && (base === "/api/owner/months" || base === "/api/owner/connection"))
    throw new ServiceError("permission_denied", "");
  if (!response.ok)
    throw new ServiceError(refusalCode(response.status, body), body?.request_id ?? "");
  if (body && typeof body === "object") delete body.request_id;
  return body as T;
}
