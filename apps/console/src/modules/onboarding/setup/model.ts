import { operationsQuery } from "../../../shared/scope-query";
import { evaluate, goBack, optionStates, shippedRules, useDetected, type Option, type OptionState, type Outcome, type Question, type Result, type Rules } from "./rules";
import { setupIdPattern, type SetupRow } from "./api";

export const rules: Rules = shippedRules();
export const accountValue = "aws_account_id";
export const handoffBranch = new Set(["aws.payer", "aws.resale"]);
export const screenSteps = ["who", "account", "recipe", "access", "unsupported", "conflict", "error"] as const;
export type ScreenStep = (typeof screenSteps)[number];
export type EntryKind = "question" | ScreenStep;
export type EntryStatus = "done" | "current" | "future";
export type Entry = { key: string; kind: EntryKind; question?: string; answer?: string; implicit?: boolean; status: EntryStatus; screen: boolean };

export function questionOf(cloud: string, id: string): Question | undefined {
  return Object.hasOwn(rules.clouds, cloud) ? rules.clouds[cloud].questions.find((q) => q.id === id) : undefined;
}

export function optionOf(cloud: string, question: string, option: string): Option | undefined {
  return questionOf(cloud, question)?.options.find((o) => o.id === option);
}

export function outcomeOf(id: string | null | undefined): Outcome | undefined {
  return id && Object.hasOwn(rules.outcomes, id) ? rules.outcomes[id] : undefined;
}

export const stepKeyOf = (question: string) => question.split(".").slice(1).join("_");

export function questionOfKey(cloud: string, key: string): string | undefined {
  const id = `${cloud}.${key}`;
  return questionOf(cloud, id) ? id : undefined;
}

export type WizardInput = { cloud: string; evaluation: Result | null; hasAccount: boolean; whoDone: boolean };

export function wizardEntries({ cloud, evaluation, hasAccount, whoDone }: WizardInput): Entry[] {
  if (!evaluation || evaluation.error || !Object.hasOwn(rules.clouds, cloud))
    return [{ key: "error", kind: "error", status: "current", screen: true }];
  const out: (Omit<Entry, "status"> & { open: boolean })[] = [];
  let inserted = false;
  const laterAnswered = evaluation.path.some((s) => !handoffBranch.has(s.question) && !s.implicit);
  const handoff = () => {
    out.push({ key: "who", kind: "who", screen: true, open: !(whoDone || hasAccount || laterAnswered) });
    out.push({ key: "account", kind: "account", screen: true, open: !hasAccount });
    inserted = true;
  };
  for (const step of evaluation.path) {
    if (!inserted && !handoffBranch.has(step.question)) handoff();
    out.push({ key: stepKeyOf(step.question), kind: "question", question: step.question, answer: step.answer, implicit: step.implicit, screen: !step.implicit, open: false });
  }
  const outcome = outcomeOf(evaluation.next && "outcome" in evaluation.next ? evaluation.next.outcome : null);
  if (evaluation.current) {
    const q = evaluation.current.question;
    if (!inserted && !handoffBranch.has(q)) handoff();
    out.push({ key: stepKeyOf(q), kind: "question", question: q, screen: true, open: true });
    if (!inserted) handoff();
    out.push({ key: "recipe", kind: "recipe", screen: true, open: true });
    out.push({ key: "access", kind: "access", screen: true, open: true });
  } else if (outcome && "recipe" in outcome) {
    if (!inserted) handoff();
    out.push({ key: "recipe", kind: "recipe", screen: true, open: true });
    out.push({ key: "access", kind: "access", screen: true, open: true });
  } else if (outcome && "not_supported" in outcome) {
    out.push({ key: "unsupported", kind: "unsupported", screen: true, open: true });
  } else if (outcome && "conflict" in outcome) {
    out.push({ key: "conflict", kind: "conflict", screen: true, open: true });
  } else {
    return [{ key: "error", kind: "error", status: "current", screen: true }];
  }
  let found = false;
  return out.map(({ open, ...e }) => {
    if (!open) return { ...e, status: "done" as const };
    if (found || e.kind === "access") return { ...e, status: "future" as const };
    found = true;
    return { ...e, status: "current" as const };
  });
}

export function currentEntry(entries: Entry[]): Entry {
  return entries.find((e) => e.status === "current") ?? entries[entries.length - 1];
}

export function shownEntry(entries: Entry[], requested: string | null): Entry {
  const asked = entries.find((e) => e.key === requested && e.screen && e.status !== "future");
  return asked ?? currentEntry(entries);
}

export function stepNumber(entries: Entry[], entry: Entry): { n: number; total: number } {
  const screens = entries.filter((e) => e.screen);
  return { n: Math.max(1, screens.indexOf(entry) + 1), total: screens.length };
}

export function previousEntry(entries: Entry[], entry: Entry): Entry | undefined {
  const screens = entries.filter((e) => e.screen && e.status !== "future");
  const at = screens.indexOf(entry);
  return at > 0 ? screens[at - 1] : undefined;
}

export type HubState = "choosing" | "listed" | "unsupported" | "retired" | "conflict" | "unknown";

export function hubStateOf(row: Pick<SetupRow, "state" | "question" | "outcome" | "cloudRemoved">): HubState {
  if (row.state === "retired") return "retired";
  if (row.cloudRemoved || row.state !== "open") return "unknown";
  if (row.question) return "choosing";
  const outcome = outcomeOf(row.outcome);
  if (!outcome) return "unknown";
  if ("recipe" in outcome) return "listed";
  if ("not_supported" in outcome) return "unsupported";
  return "conflict";
}

export function extractAccountId(text: string): { digits: string; extracted: boolean } | null {
  const arn = /arn:aws[a-z-]*:[a-z0-9-]*:[a-z0-9-]*:(\d{12}):/i.exec(text);
  if (arn) return { digits: arn[1], extracted: true };
  const compact = text.replace(/[\s-]/g, "");
  if (/^\d{12}$/.test(compact)) return { digits: compact, extracted: false };
  const runs = compact.match(/\d+/g) ?? [];
  const twelve = runs.filter((r) => r.length === 12);
  if (twelve.length === 1) return { digits: twelve[0], extracted: true };
  return null;
}

export const accountProblem = (value: string) => !/^\d{12}$/.test(value);

export type LabelProblem = "" | "length" | "digits";

export function labelProblem(label: string): LabelProblem {
  const trimmed = label.trim();
  if (trimmed.length < 1 || [...label].length > 80) return "length";
  if (/(?:\p{Nd}[\s-]*){11}\p{Nd}/u.test(label)) return "digits";
  return "";
}

export function handoffLink(page: string, id: string, step: string): string {
  if (!setupIdPattern.test(id) || !/^[a-z][a-z_]*$/.test(step)) return "";
  const base = new URL(page);
  return `${base.origin}${base.pathname}?service=api#/connections/cloud/${id}/setup?${new URLSearchParams({ step })}`;
}

export function cloudHref(params: URLSearchParams, path: string, extra: Record<string, string> = {}): string {
  const q = operationsQuery(params);
  for (const key of ["lang", "service"]) {
    const v = params.get(key);
    if (v) q.set(key, v);
  }
  for (const [k, v] of Object.entries(extra)) q.set(k, v);
  return `#${path}${q.size ? "?" + q : ""}`;
}

export const hubPath = "/connections";
export const detailRoute = (id: string) => `/connections/cloud/${id}`;
export const wizardRoute = (id: string) => `/connections/cloud/${id}/setup`;
export const newRoute = "/connections/cloud/new";

export function lastFour(value: string): string {
  const m = /(\d{4})$/.exec(value);
  return m ? m[1] : "";
}

export function accountDisplay(value: string, masked: boolean): { text: string; copyable: boolean } | null {
  if (!value) return null;
  if (masked || !/^\d{12}$/.test(value)) {
    const four = lastFour(value);
    return four ? { text: "••" + four, copyable: false } : null;
  }
  return { text: value, copyable: true };
}

export function answersOnPath(evaluation: Result | null): Record<string, string> {
  const out: Record<string, string> = {};
  for (const s of evaluation?.path ?? []) if (!s.implicit) out[s.question] = s.answer;
  return out;
}

export function optionsAt(cloud: string, evaluation: Result, question: string, facts: Record<string, string>): OptionState[] | null {
  if (evaluation.current?.question === question) return evaluation.current.options;
  const q = questionOf(cloud, question);
  const at = evaluation.path.findIndex((s) => s.question === question);
  if (!q || at < 0) return null;
  const onPath = new Map(evaluation.path.slice(0, at).map((s) => [s.question, s.answer] as const));
  return optionStates(q, onPath, new Map(Object.entries(facts)));
}

export function changePreview(cloud: string, answers: Record<string, string>, facts: Record<string, string>, question: string, option: string): string[] {
  if (answers[question] === option) return [];
  const res = evaluate(rules, cloud, { ...answers, [question]: option }, facts);
  return res.invalidated.filter((q) => q !== question && Object.hasOwn(answers, q));
}

export function exitPreview(cloud: string, outcome: string, answers: Record<string, string>, facts: Record<string, string>, exit: "use_detected" | "go_back"): string[] {
  const next = exit === "use_detected" ? useDetected(rules, outcome, answers, facts) : goBack(rules, outcome, answers);
  const res = evaluate(rules, cloud, next, facts);
  return Object.keys(answers).filter((q) => !Object.hasOwn(next, q) || res.invalidated.includes(q));
}

export type OptionNotes = { unverified: boolean; unsupported: { reason: string; alternative: string } | null };

export function optionNotes(cloud: string, question: string, option: string): OptionNotes {
  const o = optionOf(cloud, question, option);
  const next = o?.next && "outcome" in o.next ? outcomeOf(o.next.outcome) : undefined;
  return { unverified: o?.evidence === "U", unsupported: next && "not_supported" in next ? next.not_supported : null };
}

export type ImplicitKind = "detected" | "only";

export function implicitKind(cloud: string, question: string, facts: Record<string, string>): ImplicitKind {
  const q = questionOf(cloud, question);
  return q?.mode === "confirm" && q.fact && Object.hasOwn(facts, q.fact) ? "detected" : "only";
}

export function detectedValue(cloud: string, question: string, facts: Record<string, string>): string | null {
  const q = questionOf(cloud, question);
  return q?.mode === "confirm" && q.fact && Object.hasOwn(facts, q.fact) ? facts[q.fact] : null;
}

export function unsupportedSource(evaluation: Result | null): string | null {
  const path = evaluation?.path ?? [];
  for (let i = path.length - 1; i >= 0; i--) if (!path[i].implicit) return path[i].question;
  return null;
}

export function conflictOf(evaluation: Result | null): { fact: string; question: string; outcome: string } | null {
  const id = evaluation?.next && "outcome" in evaluation.next ? evaluation.next.outcome : null;
  const o = outcomeOf(id);
  return id && o && "conflict" in o ? { ...o.conflict, outcome: id } : null;
}
