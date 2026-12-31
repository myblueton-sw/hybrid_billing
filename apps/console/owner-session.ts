import { createHash } from "node:crypto";
import type { IncomingMessage } from "node:http";

export type LoginKind = "private" | "demo";

function fingerprint(cookie: string) {
  const token = /(?:^|;\s*)hb_session=([^;]+)/.exec(cookie)?.[1];
  return token && createHash("sha256").update(token).digest("hex");
}

export function loginTracker() {
  const sessions = new Map<string, LoginKind>();
  return (kind: LoginKind, res: IncomingMessage, req: IncomingMessage) => {
    const path = req.url?.split("?")[0];
    const key = fingerprint(req.headers.cookie ?? "");
    delete res.headers["x-hb-login-kind"];
    if (path === "/api/v1/session" && req.method === "GET" && res.statusCode === 200) {
      const mode = key && sessions.get(key);
      if (mode) res.headers["x-hb-login-kind"] = mode;
    }
    if (req.method !== "POST" || res.statusCode !== 200) return;
    if (path === "/api/v1/auth/logout" && key) sessions.delete(key);
    if (path !== (kind === "private" ? "/api/owner/v1/auth/login" : "/api/v1/auth/login")) return;
    const fresh = res.headers["set-cookie"]?.find(line=>line.startsWith("hb_session="));
    const next = fresh && fingerprint(fresh);
    if (!next) return;
    if (sessions.size >= 512) sessions.delete(sessions.keys().next().value!);
    sessions.set(next, kind);
  };
}
