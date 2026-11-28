type Marker = { hb: "object"; screen: string; list: string };

const isObject = (s: unknown, screen?: string): s is Marker =>
  !!s && typeof s === "object" && (s as Marker).hb === "object" && (screen === undefined || (s as Marker).screen === screen);

let returning = "";
let pendingList = "";
let last: unknown = typeof history === "undefined" ? null : history.state;

export function hashWith(extra: Record<string, string | null>, hash = location.hash): string {
  const [path, query = ""] = hash.replace(/^#/, "").split("?");
  const q = new URLSearchParams(query);
  for (const [k, v] of Object.entries(extra)) {
    if (v === null) q.delete(k);
    else q.set(k, v);
  }
  return "#" + path + "?" + q.toString();
}

const announce = () => dispatchEvent(new HashChangeEvent("hashchange"));

if (typeof window !== "undefined") {
  addEventListener("popstate", (e) => {
    returning = isObject(last) && !isObject(e.state) && (location.hash === last.list || location.hash === pendingList) ? last.screen : "";
    last = e.state;
    const target = pendingList;
    pendingList = "";
    if (target && !isObject(e.state)) {
      if (location.hash !== target) {
        history.replaceState(null, "", target);
        announce();
      }
    }
  });
}

export function openObject(screen: string, extra: Record<string, string | null>): void {
  const next = hashWith(extra);
  returning = "";
  if (isObject(history.state, screen)) history.replaceState(history.state, "", next);
  else history.pushState({ hb: "object", screen, list: location.hash } satisfies Marker, "", next);
  last = history.state;
  announce();
}

export function closeObject(screen: string, extra: Record<string, string | null>): void {
  if (pendingList) return;
  const target = hashWith(extra);
  returning = screen;
  if (isObject(history.state, screen)) {
    pendingList = target;
    history.back();
    return;
  }
  history.replaceState(null, "", target);
  last = null;
  announce();
}

export function consumeReturn(screen: string): boolean {
  if (returning !== screen) return false;
  returning = "";
  return true;
}
