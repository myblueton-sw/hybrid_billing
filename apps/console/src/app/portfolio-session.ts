import type { ServiceClient, Session } from "../service/api";
import { portfolioHeaders } from "./portfolio-model";

export function readPortfolio(query: string, csrf: string, signal: AbortSignal, send = fetch) {
  return send("/api/v1/demo/focus-schedule/query?" + query, {
    headers: portfolioHeaders(csrf),
    cache: "no-store",
    signal,
    redirect: "error",
  });
}

export async function recoverPortfolio(
  response: Response,
  query: string,
  signal: AbortSignal,
  previous: Session,
  current: ServiceClient["current"],
  blocked: boolean,
  send = fetch,
): Promise<Session | null | undefined> {
  if (response.status === 401) return null;
  if (response.status !== 403) return undefined;
  const body = await response.json().catch(() => null);
  if (signal.aborted || body?.code !== "csrf_refused") return undefined;
  if (blocked || previous.loginKind === "private" || previous.role !== "administrator" ||
      previous.workspace !== "sample-workspace" || !previous.login) return null;
  try {
    const next = await current();
    if (signal.aborted) return undefined;
    if (!next || next.user !== previous.user || next.workspace !== previous.workspace ||
        next.login !== previous.login || next.role !== previous.role ||
        next.profile !== previous.profile || next.loginKind === "private" ||
        next.csrf === previous.csrf || !/^[A-Za-z0-9_-]{43}$/.test(next.csrf)) return null;
    const probe = await readPortfolio(query, next.csrf, signal, send);
    void probe.body?.cancel().catch(() => {});
    if (signal.aborted) return undefined;
    return probe.status === 200 ? next : null;
  } catch {
    return signal.aborted ? undefined : null;
  }
}
