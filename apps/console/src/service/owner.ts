import { serviceClient, type Session } from "./api";

declare const __OWNER_CONSOLE__: boolean;
export const ownerConsole = typeof __OWNER_CONSOLE__ !== "undefined" && __OWNER_CONSOLE__ && location.origin === "http://127.0.0.1:5200";
export function ownerClient() {
  return serviceClient((url, init) => {
    const path = String(url);
    return fetch(path.startsWith("/api/v1/auth/") ? path.replace("/api/", "/api/owner/") : path, init);
  });
}
export function sessionChanged() {
  if (!ownerConsole || typeof BroadcastChannel === "undefined") return;
  const channel = new BroadcastChannel("hb-console-session");
  channel.postMessage("changed");
  channel.close();
}

export function ownerCostPage(hash: string) {
  const [path,query] = hash.split("?");
  const view = new URLSearchParams(query).get("view");
  return (path === "#/source-data" && (!view || view === "overview")) ||
    (path === "#/connections" && (!view || view === "connections"));
}

export async function restoreOwnerCosts(session: Session): Promise<boolean | null> {
  if (session.loginKind === "private") return true;
  if (session.loginKind === "demo") return false;
  try {
    const response = await fetch("/api/owner/connection", {
      cache:"no-store", headers:{"X-HB-Local-Client":"1","X-CSRF-Token":session.csrf},
      signal:AbortSignal.timeout(12000)
    });
    if (response.ok) return true;
  } catch {}
  return null;
}
