export type DemoAccount = { login: string; password: string };
export type DemoSignIn = { workspace: string; accounts: DemoAccount[] };

type Fetch = typeof fetch;

let known: DemoSignIn | null = null;

export function parseDemoSignIn(value: unknown): DemoSignIn | null {
  if (!value || typeof value !== "object") return null;
  const v = value as { workspace?: unknown; accounts?: unknown };
  if (typeof v.workspace !== "string" || !v.workspace || !Array.isArray(v.accounts) || v.accounts.length === 0) return null;
  const accounts: DemoAccount[] = [];
  for (const a of v.accounts) {
    if (!a || typeof a !== "object") return null;
    const { login, password } = a as { login?: unknown; password?: unknown };
    if (typeof login !== "string" || !login || typeof password !== "string" || !password) return null;
    accounts.push({ login, password });
  }
  return { workspace: v.workspace, accounts };
}

export async function loadDemoSignIn(f: Fetch = fetch.bind(globalThis)): Promise<DemoSignIn | null> {
  try {
    const r = await f("/api/v1/auth/demo", { credentials: "same-origin", cache: "no-store", headers: { "X-HB-Client": "console" } });
    known = r.ok ? parseDemoSignIn(await r.json()) : null;
  } catch {
    known = null;
  }
  return known;
}

export function demoPasswordFor(workspace: string, login: string): string {
  if (!known || known.workspace !== workspace) return "";
  return known.accounts.find((a) => a.login === login)?.password ?? "";
}

export function forgetDemoSignIn(): void {
  known = null;
}
