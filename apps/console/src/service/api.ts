export const operatingProfiles = ["msp", "single_enterprise", "group"] as const;
export type OperatingProfile = (typeof operatingProfiles)[number];
export type OperatingMode = { profile: OperatingProfile; known: boolean };
export type OrganizationChoice = { selection_token: string; workspaces: string[] };
export type Session = {
  loginKind?: "private" | "demo";
  user: string;
  workspace: string;
  role: string;
  login: string;
  csrf: string;
  profile?: OperatingProfile | null;
};
export function profileOf(raw: unknown): OperatingProfile | null {
  return (operatingProfiles as readonly unknown[]).includes(raw) ? (raw as OperatingProfile) : null;
}
export function operatingModeOf(session: Session | null | undefined): OperatingMode {
  if (!session) return { profile: "msp", known: true };
  const profile = profileOf(session.profile);
  return profile ? { profile, known: true } : { profile: "msp", known: false };
}
export type LinkInfo =
  | { purpose: "set" | "reset"; login: string }
  | { purpose: "activate" };
export type Failure =
  | "signup_closed"
  | "unauthenticated"
  | "limited"
  | "link"
  | "password"
  | "form"
  | "expired"
  | "unavailable";
export class ServiceError extends Error {
  constructor(
    readonly failure: Failure,
    readonly retryAfter = 0,
  ) {
    super(failure);
  }
}
type Fetch = typeof fetch;
const base = "/api/v1";
function failureOf(status: number, code: string): Failure {
  if (status === 409 && code === "signup_closed") return "signup_closed";
  if (status === 429) return "limited";
  if (code === "link_invalid") return "link";
  if (code === "password_form") return "password";
  if (status === 401) return "unauthenticated";
  if (status === 403 && code === "csrf_refused") return "expired";
  if (status === 422 || status === 400) return "form";
  return "unavailable";
}
async function send(
  f: Fetch,
  path: string,
  init: RequestInit,
  onSignup?: (open: boolean) => void,
): Promise<Response> {
  let r: Response;
  try {
    r = await f(base + path, {
      credentials: "same-origin",
      cache: "no-store",
      ...init,
    });
  } catch {
    throw new ServiceError("unavailable");
  }
  onSignup?.(r.status === 401 && r.headers.get("X-HB-Local-Signup") === "open");
  if (r.ok) return r;
  let code = "";
  try {
    code = String((await r.json()).code ?? "");
  } catch {
    code = "";
  }
  const retry = Number(r.headers.get("Retry-After") ?? "0");
  throw new ServiceError(
    failureOf(r.status, code),
    Number.isFinite(retry) ? retry : 0,
  );
}
const client = { "X-HB-Client": "console" };
export function serviceClient(f: Fetch = fetch.bind(globalThis)) {
  let presession: Promise<string> | null = null;
  function pre(): Promise<string> {
    if (!presession) {
      presession = send(f, "/auth/csrf", { headers: client })
        .then(async (r) => {
          const t = await r.json().catch(() => ({}));
          if (typeof t.csrf_token !== "string" || !t.csrf_token) throw new ServiceError("unavailable");
          return t.csrf_token as string;
        })
        .catch((e) => {
          presession = null;
          throw e;
        });
    }
    return presession;
  }
  async function post(path: string, body: Record<string, string>, retried = false): Promise<Response> {
    const issued = pre();
    const token = await issued;
    try {
      return await send(f, path, {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": token },
        body: JSON.stringify(body),
      });
    } catch (e) {
      if (e instanceof ServiceError && (e.failure === "unavailable" || e.failure === "expired") && presession === issued) presession = null;
      if (e instanceof ServiceError && e.failure === "expired" && !retried) return post(path, body, true);
      throw e;
    }
  }
  const session = (j: Record<string, unknown>): Session => ({
    user: String(j.user),
    workspace: String(j.workspace),
    role: String(j.role),
    login: typeof j.login === "string" ? j.login : "",
    csrf: String(j.csrf_token),
    ...("workspace_profile" in j ? { profile: profileOf(j.workspace_profile) } : {}),
  });
  const withProfile = async (s: Session): Promise<Session> => {
    try {
      const now = session(await (await send(f, "/session", { headers: client })).json());
      return now.user === s.user && now.workspace === s.workspace && "profile" in now ? { ...s, profile: now.profile } : s;
    } catch {
      return s;
    }
  };
  const signedIn = (body: Record<string, unknown>) => {
    if (![body.user, body.workspace, body.role, body.login, body.csrf_token].every(v => typeof v === "string" && v.length > 0)) {
      throw new ServiceError("unavailable");
    }
    return withProfile(session(body));
  };
  return {
    async current(onSignup?: (open: boolean) => void): Promise<Session | null> {
      try {
        const r = await send(f, "/session", { headers: client }, onSignup);
        const current = session(await r.json());
        const kind = r.headers.get("X-HB-Login-Kind");
        if (kind === "private" || kind === "demo") current.loginKind = kind;
        return current;
      } catch (e) {
        if (e instanceof ServiceError && e.failure === "unauthenticated")
          return null;
        throw e;
      }
    },
    async signup(email: string, password: string): Promise<void> {
      await post("/auth/signup", { email, password });
    },
    async login(login: string, password: string): Promise<Session | OrganizationChoice> {
      const body = await (await post("/auth/login", { login, password })).json();
      if ("selection_token" in body || "workspaces" in body) {
        if (typeof body.selection_token !== "string" || !body.selection_token ||
            !Array.isArray(body.workspaces) || body.workspaces.length < 2 ||
            !body.workspaces.every((id: unknown) => typeof id === "string" && id.length > 0) ||
            new Set(body.workspaces).size !== body.workspaces.length) throw new ServiceError("unavailable");
        return { selection_token: body.selection_token, workspaces: body.workspaces };
      }
      return signedIn(body);
    },
    async chooseOrganization(selection_token: string, workspace: string) {
      const body = await (await post("/auth/login", { selection_token, workspace })).json();
      if (body.workspace !== workspace) throw new ServiceError("unavailable");
      return signedIn(body);
    },
    async logout(s: Session) {
      await send(f, "/auth/logout", {
        method: "POST",
        headers: { "X-CSRF-Token": s.csrf },
      });
    },
    async peek(token: string): Promise<LinkInfo> {
      const r = await post("/auth/link", { token });
      const j = await r.json();
      if (j?.purpose === "activate") return { purpose: "activate" };
      if ((j?.purpose === "set" || j?.purpose === "reset") && typeof j.login === "string" && j.login.trim())
        return { purpose: j.purpose, login: j.login };
      throw new ServiceError("link");
    },
    async redeem(
      token: string,
      password: string,
      first?: { login: string; email: string },
    ) {
      await post("/auth/redeem", {
        token,
        password,
        ...(first ? { login: first.login, email: first.email } : {}),
      });
    },
  };
}
export type ServiceClient = ReturnType<typeof serviceClient>;
export function fragmentToken(hash: string): string {
  const t = hash.replace(/^#/, "");
  return /^[A-Za-z0-9_-]{43}$/.test(t) ? t : "";
}
