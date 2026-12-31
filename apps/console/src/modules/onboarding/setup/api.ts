import { AdminError, attempt, type Attempt, type CommandId, type Outcome } from "../../../service/admin";
import type { Result } from "./rules";
import { setupIdPattern } from "./route";

export { setupIdPattern };

export const setupsPath = "/onboarding/setups";
export const pageSize = 50;

type Raw = Record<string, unknown>;
const obj = (v: unknown): Raw => (v && typeof v === "object" && !Array.isArray(v) ? (v as Raw) : {});
const str = (v: unknown): string => (typeof v === "string" ? v : "");
const num = (v: unknown): number => (typeof v === "number" && Number.isFinite(v) ? v : 0);
const strings = (v: unknown): string[] => (Array.isArray(v) ? v.filter((x): x is string => typeof x === "string") : []);
const textMap = (v: unknown): Record<string, string> =>
  Object.fromEntries(Object.entries(obj(v)).filter((e): e is [string, string] => typeof e[1] === "string"));
const optional = (v: unknown): string | null => (typeof v === "string" && v ? v : null);

export type SetupRow = {
  id: string;
  cloud: string;
  label: string;
  state: string;
  seq: number;
  createdAt: string;
  question: string | null;
  outcome: string | null;
  cloudRemoved: boolean;
  rulesChanged: boolean;
  scope: string | null | undefined;
  accountLast4: string | undefined;
};

export type SetupPage = { revision: string; rows: SetupRow[]; next: number | null };

export type SetupDetail = SetupRow & {
  revision: string;
  createdBy: string;
  answers: Record<string, string>;
  values: Record<string, string>;
  valuesMasked: boolean;
  facts: Record<string, string>;
  invalidated: string[];
  staleFacts: string[];
  evaluation: Result | null;
};

export function rowOf(v: unknown): SetupRow | null {
  const r = obj(v);
  const id = str(r.id);
  if (!setupIdPattern.test(id)) return null;
  return {
    id,
    cloud: str(r.cloud),
    label: str(r.label),
    state: str(r.state),
    seq: num(r.seq),
    createdAt: str(r.created_at),
    question: optional(r.question),
    outcome: optional(r.outcome),
    cloudRemoved: r.cloud_removed === true,
    rulesChanged: r.rules_changed === true,
    scope: !Object.hasOwn(r, "scope") ? undefined : optional(r.scope),
    accountLast4: typeof r.account_last4 === "string" && r.account_last4 ? r.account_last4 : undefined,
  };
}

function evaluationOf(v: unknown): Result | null {
  const e = obj(v);
  if (!Array.isArray(e.path)) return null;
  const current = e.current ? obj(e.current) : null;
  const next = e.next ? obj(e.next) : null;
  return {
    path: e.path.map((s) => {
      const step = obj(s);
      return { question: str(step.question), answer: str(step.answer), implicit: step.implicit === true };
    }),
    current: current
      ? {
          question: str(current.question),
          options: (Array.isArray(current.options) ? current.options : []).map((o) => {
            const option = obj(o);
            const disabled = option.disabled ? obj(option.disabled) : null;
            return {
              id: str(option.id),
              enabled: option.enabled === true,
              preselected: option.preselected === true,
              ...(disabled ? { disabled: { reason: str(disabled.reason), alternative: str(disabled.alternative) } } : {}),
            };
          }),
        }
      : null,
    next: next ? ("outcome" in next ? { outcome: str(next.outcome) } : { question: str(next.question) }) : null,
    invalidated: strings(e.invalidated),
    error: e.error === null || e.error === undefined ? null : (str(e.error) as Result["error"]) || "invalid_input",
  };
}

export function detailOf(body: Raw): SetupDetail | null {
  const row = rowOf(body);
  if (!row) return null;
  return {
    ...row,
    revision: str(body.revision),
    createdBy: str(body.created_by),
    answers: textMap(body.answers),
    values: textMap(body.values),
    valuesMasked: body.values_masked !== false,
    facts: textMap(body.facts),
    invalidated: strings(body.invalidated),
    staleFacts: strings(body.stale_facts),
    evaluation: body.cloud_removed === true ? null : evaluationOf(body.evaluation),
  };
}

export function pageOf(body: Raw): SetupPage {
  const page = obj(body.page);
  return {
    revision: str(body.revision),
    rows: (Array.isArray(body.setups) ? body.setups : []).map(rowOf).filter((r): r is SetupRow => r !== null),
    next: typeof page.next === "number" && Number.isInteger(page.next) && page.next > 0 ? page.next : null,
  };
}

export type Reader = { read(path: string): Promise<Raw> };
export type Commander = Reader & {
  command(id: CommandId, target: string, expected: string, rationale: string, values: Record<string, string>, tried: Attempt): Promise<Outcome>;
};

export function listPath(after: number): string {
  const q = new URLSearchParams({ limit: String(pageSize) });
  if (after > 0) q.set("after", String(after));
  return `${setupsPath}?${q}`;
}

export function detailPath(id: string): string {
  if (!setupIdPattern.test(id)) throw new AdminError("invalid", ["id"], 0, "", "invalid_request");
  return `${setupsPath}/${id}`;
}

function targetOf(id: string): string {
  detailPath(id);
  return id;
}

export type Answer = { question: string; option: string } | { values: Record<string, string> } | Record<string, never>;

export type Change =
  | { kind: "start"; cloud: string; label: string }
  | { kind: "answer"; id: string; seq: number; answer: Answer }
  | { kind: "exit"; id: string; seq: number; exit: "use_detected" | "go_back" }
  | { kind: "register"; id: string; seq: number }
  | { kind: "retire"; id: string; seq: number };

export function commandOf(change: Change): { id: CommandId; target: string; fields: Record<string, string> } {
  switch (change.kind) {
    case "start":
      return { id: "onboarding.setup_start", target: "setups", fields: { cloud: change.cloud, label: change.label } };
    case "answer": {
      const fields: Record<string, string> = { expected: String(change.seq) };
      if ("question" in change.answer) Object.assign(fields, { question: change.answer.question, option: change.answer.option });
      if ("values" in change.answer) fields.values = JSON.stringify(change.answer.values);
      return { id: "onboarding.setup_answer", target: targetOf(change.id), fields };
    }
    case "exit":
      return { id: "onboarding.setup_exit", target: targetOf(change.id), fields: { expected: String(change.seq), exit: change.exit } };
    case "register":
      return { id: "onboarding.connection_register", target: targetOf(change.id), fields: { expected: String(change.seq) } };
    case "retire":
      return { id: "onboarding.setup_retire", target: targetOf(change.id), fields: { expected: String(change.seq) } };
  }
}

export function setupClient(api: Commander) {
  const tries = new Map<string, Attempt>();
  return {
    async list(after = 0): Promise<SetupPage> {
      return pageOf(await api.read(listPath(after)));
    },
    async get(id: string): Promise<SetupDetail> {
      const detail = detailOf(await api.read(detailPath(id)));
      if (!detail || detail.id !== id) throw new AdminError("unavailable", [], 0, "", "response_invalid");
      return detail;
    },
    async send(change: Change, revision: string): Promise<Outcome> {
      const { id, target, fields } = commandOf(change);
      const key = JSON.stringify([id, target, revision, fields]);
      const tried = tries.get(key) ?? attempt();
      tries.set(key, tried);
      const outcome = await api.command(id, target, revision, "", fields, tried);
      tries.delete(key);
      return outcome;
    },
  };
}

export type SetupClient = ReturnType<typeof setupClient>;

export type Problem = "overlap" | "signedOut" | "denied" | "busy" | "stale" | "missing" | "reauth" | "invalid" | "stage" | "limit" | "other";

export function problemOf(e: unknown): Problem {
  if (!(e instanceof AdminError)) return "other";
  if (e.fields.some((field) => field.startsWith("overlap_"))) return "overlap";
  if (e.failure === "unauthenticated") return "signedOut";
  if (e.failure === "denied") return "denied";
  if (e.failure === "approval_stale" || e.failure === "conflict") return "stale";
  if (e.code === "unsupported_command" || e.code === "not_found") return "missing";
  if (e.failure === "reauth_cancelled" || e.failure === "reauth") return "reauth";
  if (e.failure === "invalid") return "invalid";
  if (e.failure === "stage") return "stage";
  if (e.failure === "refused") return "limit";
  if (e.failure === "busy" || e.failure === "unavailable" || e.failure === "limited" || e.failure === "trust_unavailable") return "busy";
  return "other";
}

export type StartMemo = { current: { label: string; revision: string } | null };

export async function startRevision(client: Pick<SetupClient, "list">, label: string, memo: StartMemo): Promise<string> {
  if (memo.current && memo.current.label === label) return memo.current.revision;
  const revision = (await client.list(0)).revision;
  memo.current = { label, revision };
  return revision;
}
