import rulesFile from "../../../../../../packages/contracts/onboarding/csp-rules.json";
import guidesFile from "../../../../../../packages/contracts/onboarding/csp-guides.json";

export type Reason = { reason: string; alternative: string };
export type Next = { question: string } | { outcome: string };
export type Condition =
  | { answer: string; in: string[] }
  | { fact: string; in: string[] }
  | { all: Condition[] }
  | { any: Condition[] }
  | { not: Condition };
export type Option = {
  id: string;
  copy: string;
  next?: Next;
  when?: Condition;
  disabled?: Reason;
  evidence?: "D" | "I" | "U";
  fallback?: string;
};
export type Question = {
  id: string;
  mode: "ask" | "confirm";
  copy: string;
  fact?: string;
  conflict?: string;
  options: Option[];
};
export type Cloud = { start: string; questions: Question[] };
export type Fact = { id: string; values: string[]; evidence?: "D" | "I" | "U" };
export type Outcome =
  | { not_supported: Reason }
  | { conflict: { fact: string; question: string } }
  | { recipe: { id: string; guides: string[] } };
export type GuideStep = {
  labels: { en: string | null; ko: string | null; ar: string | null };
  checked: string;
  source: string;
  alternative: string;
};
export type Rules = {
  schema: 1;
  facts: Fact[];
  clouds: Record<string, Cloud>;
  outcomes: Record<string, Outcome>;
  guides: Record<string, GuideStep[]>;
};
export type Step = { question: string; answer: string; implicit: boolean };
export type OptionState = {
  id: string;
  enabled: boolean;
  preselected: boolean;
  disabled?: Reason;
};
export type Result = {
  path: Step[];
  current: { question: string; options: OptionState[] } | null;
  next: Next | null;
  invalidated: string[];
  error: null | "unknown_cloud" | "invalid_input" | "no_enabled_option";
};

const idPattern = /^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$/;
const localPattern = /^[a-z][a-z0-9_]*$/;
const datePattern = /^[0-9]{4}-[0-9]{2}-[0-9]{2}$/;
type Raw = Record<string, unknown>;

function fail(message: string): never {
  throw new Error(message);
}

function object(
  v: unknown,
  where: string,
  required: string[],
  optional: string[] = [],
): Raw {
  if (typeof v !== "object" || v === null || Array.isArray(v))
    fail(`${where}: not an object`);
  const m = v as Raw;
  for (const k of required)
    if (!Object.hasOwn(m, k)) fail(`${where}: missing "${k}"`);
  for (const k of Object.keys(m))
    if (!required.includes(k) && !optional.includes(k))
      fail(`${where}: unknown key "${k}"`);
  return m;
}

function array(v: unknown, where: string): unknown[] {
  if (!Array.isArray(v) || v.length === 0)
    fail(`${where}: not a non-empty array`);
  return v;
}

function text(v: unknown, where: string): string {
  if (typeof v !== "string" || v === "")
    fail(`${where}: not a non-empty string`);
  return v;
}

function matching(v: unknown, where: string, pattern: RegExp): string {
  const s = text(v, where);
  if (!pattern.test(s)) fail(`${where}: malformed "${s}"`);
  return s;
}

function schema(v: unknown, where: string): 1 {
  if (v !== 1) fail(`${where}: schema must be 1`);
  return 1;
}

function record(v: unknown, where: string): Raw {
  if (
    typeof v !== "object" ||
    v === null ||
    Array.isArray(v) ||
    Object.keys(v).length === 0
  )
    fail(`${where}: not a non-empty object`);
  return v as Raw;
}

function evidence(m: Raw, where: string): "D" | "I" | "U" | undefined {
  if (!Object.hasOwn(m, "evidence")) return undefined;
  const e = text(m.evidence, `${where}.evidence`);
  if (e !== "D" && e !== "I" && e !== "U")
    fail(`${where}.evidence: "${e}" is not D, I or U`);
  return e;
}

function localList(v: unknown, where: string): string[] {
  const out: string[] = [];
  array(v, where).forEach((item, i) => {
    const s = matching(item, `${where}[${i}]`, localPattern);
    if (out.includes(s)) fail(`${where}: duplicate "${s}"`);
    out.push(s);
  });
  return out;
}

function validDate(s: string): boolean {
  const [y, m, d] = s.split("-").map(Number);
  const date = new Date(Date.UTC(y, m - 1, d));
  return (
    date.getUTCFullYear() === y &&
    date.getUTCMonth() === m - 1 &&
    date.getUTCDate() === d
  );
}

export function parseGuides(v: unknown): Record<string, GuideStep[]> {
  const root = object(v, "guides", ["schema", "guides"]);
  schema(root.schema, "guides");
  const all = record(root.guides, "guides");
  const out: Record<string, GuideStep[]> = {};
  for (const id of Object.keys(all)) {
    if (!idPattern.test(id)) fail(`guides: malformed ID "${id}"`);
    out[id] = array(all[id], id).map((s, i) => {
      const where = `${id}[${i}]`;
      const step = object(s, where, ["labels", "checked", "source", "alternative"]);
      const labels = object(step.labels, `${where}.labels`, ["en", "ko", "ar"]);
      const label = (lang: "en" | "ko" | "ar") =>
        labels[lang] === null ? null : text(labels[lang], `${where}.labels.${lang}`);
      const checked = matching(step.checked, `${where}.checked`, datePattern);
      if (!validDate(checked)) fail(`${where}.checked: not a date`);
      const source = text(step.source, `${where}.source`);
      if (!source.startsWith("https://") || /[ \t\r\n]/.test(source))
        fail(`${where}.source: not an https URL`);
      return {
        labels: { en: label("en"), ko: label("ko"), ar: label("ar") },
        checked,
        source,
        alternative: matching(step.alternative, `${where}.alternative`, idPattern),
      };
    });
  }
  return out;
}

function reason(v: unknown, where: string): Reason {
  const m = object(v, where, ["reason", "alternative"]);
  return {
    reason: matching(m.reason, `${where}.reason`, idPattern),
    alternative: matching(m.alternative, `${where}.alternative`, idPattern),
  };
}

function readOutcome(v: unknown, id: string): Outcome {
  const m = object(v, id, [], ["not_supported", "conflict", "recipe"]);
  if (Object.keys(m).length !== 1)
    fail(`${id}: an outcome is exactly one of not_supported, conflict or recipe`);
  if (m.not_supported != null)
    return { not_supported: reason(m.not_supported, `${id}.not_supported`) };
  if (m.conflict != null) {
    const c = object(m.conflict, `${id}.conflict`, ["fact", "question"]);
    return {
      conflict: {
        fact: matching(c.fact, `${id}.conflict.fact`, idPattern),
        question: matching(c.question, `${id}.conflict.question`, idPattern),
      },
    };
  }
  if (m.recipe != null) {
    const c = object(m.recipe, `${id}.recipe`, ["id", "guides"]);
    return {
      recipe: {
        id: matching(c.id, `${id}.recipe.id`, idPattern),
        guides: array(c.guides, `${id}.recipe.guides`).map((g, i) =>
          matching(g, `${id}.recipe.guides[${i}]`, idPattern),
        ),
      },
    };
  }
  return fail(`${id}: an outcome is exactly one of not_supported, conflict or recipe`);
}

function readCondition(v: unknown, where: string): Condition {
  if (typeof v !== "object" || v === null || Array.isArray(v))
    fail(`${where}: not an object`);
  const pre = v as Raw;
  if (pre.answer != null) {
    const m = object(v, where, ["answer", "in"]);
    return {
      answer: matching(m.answer, `${where}.answer`, idPattern),
      in: localList(m.in, `${where}.in`),
    };
  }
  if (pre.fact != null) {
    const m = object(v, where, ["fact", "in"]);
    return {
      fact: matching(m.fact, `${where}.fact`, idPattern),
      in: localList(m.in, `${where}.in`),
    };
  }
  if (pre.all != null || pre.any != null) {
    const key = pre.any != null ? "any" : "all";
    const m = object(v, where, [key]);
    const list = array(m[key], `${where}.${key}`).map((item, i) =>
      readCondition(item, `${where}.${key}[${i}]`),
    );
    return key === "all" ? { all: list } : { any: list };
  }
  if (pre.not != null) {
    const m = object(v, where, ["not"]);
    return { not: readCondition(m.not, `${where}.not`) };
  }
  return fail(`${where}: not a condition`);
}

function readOption(v: unknown, where: string): Option {
  const m = object(v, where, ["id", "copy"], ["next", "when", "disabled", "evidence", "fallback"]);
  const o: Option = {
    id: matching(m.id, `${where}.id`, localPattern),
    copy: matching(m.copy, `${where}.copy`, idPattern),
  };
  const ev = evidence(m, where);
  if (ev) o.evidence = ev;
  if (Object.hasOwn(m, "fallback"))
    o.fallback = matching(m.fallback, `${where}.fallback`, idPattern);
  const hasNext = Object.hasOwn(m, "next");
  const hasWhen = Object.hasOwn(m, "when");
  const hasDisabled = Object.hasOwn(m, "disabled");
  if (hasWhen && (!hasDisabled || !hasNext))
    fail(`${where}: an option with when needs disabled and next`);
  if (!hasWhen && hasDisabled && hasNext)
    fail(`${where}: an always disabled option cannot lead anywhere`);
  if (!hasWhen && !hasDisabled && !hasNext) fail(`${where}: an option needs next`);
  if (hasNext) {
    const n = object(m.next, `${where}.next`, [], ["question", "outcome"]);
    const keys = Object.keys(n);
    if (keys.length !== 1)
      fail(`${where}.next: must be exactly one of question or outcome`);
    o.next =
      keys[0] === "question"
        ? { question: matching(n.question, `${where}.next.question`, idPattern) }
        : { outcome: matching(n.outcome, `${where}.next.outcome`, idPattern) };
  }
  if (hasWhen) o.when = readCondition(m.when, `${where}.when`);
  if (hasDisabled) o.disabled = reason(m.disabled, `${where}.disabled`);
  if ((o.evidence === "U") !== (o.fallback !== undefined))
    fail(`${where}: a U option needs a fallback, and only a U option has one`);
  return o;
}

function readQuestion(v: unknown, where: string): Question {
  if (typeof v !== "object" || v === null || Array.isArray(v))
    fail(`${where}: not an object`);
  const mode = (v as Raw).mode;
  if (mode !== "ask" && mode !== "confirm")
    fail(`${where}: mode must be ask or confirm`);
  const m =
    mode === "ask"
      ? object(v, where, ["id", "mode", "copy", "options"])
      : object(v, where, ["id", "mode", "fact", "copy", "conflict", "options"]);
  const q: Question = {
    id: matching(m.id, `${where}.id`, idPattern),
    mode,
    copy: matching(m.copy, `${where}.copy`, idPattern),
    options: [],
  };
  if (mode === "confirm") {
    q.fact = matching(m.fact, `${where}.fact`, idPattern);
    q.conflict = matching(m.conflict, `${where}.conflict`, idPattern);
  }
  array(m.options, `${where}.options`).forEach((raw, i) => {
    const o = readOption(raw, `${where}.options[${i}]`);
    if (q.options.some((p) => p.id === o.id))
      fail(`${where}: duplicate option "${o.id}"`);
    q.options.push(o);
  });
  return q;
}

function readCloud(v: unknown, id: string): Cloud {
  const m = object(v, id, ["start", "questions"]);
  const c: Cloud = { start: matching(m.start, `${id}.start`, idPattern), questions: [] };
  array(m.questions, `${id}.questions`).forEach((raw, i) => {
    const q = readQuestion(raw, `${id}.questions[${i}]`);
    if (c.questions.some((p) => p.id === q.id))
      fail(`${id}: duplicate question "${q.id}"`);
    c.questions.push(q);
  });
  return c;
}

function questionOf(c: Cloud, id: string): Question | undefined {
  return c.questions.find((q) => q.id === id);
}

function resolveCondition(r: Rules, c: Cloud, cond: Condition, where: string) {
  if ("answer" in cond) {
    const q = questionOf(c, cond.answer);
    if (!q) fail(`${where}: condition on unknown question "${cond.answer}"`);
    for (const v of cond.in)
      if (!q.options.some((o) => o.id === v))
        fail(`${where}: "${v}" is not an option of ${q.id}`);
  } else if ("fact" in cond) {
    const f = r.facts.find((x) => x.id === cond.fact);
    if (!f) fail(`${where}: condition on unknown fact "${cond.fact}"`);
    for (const v of cond.in)
      if (!f.values.includes(v)) fail(`${where}: "${v}" is not a value of ${f.id}`);
  } else if ("not" in cond) resolveCondition(r, c, cond.not, where);
  else
    for (const inner of "all" in cond ? cond.all : cond.any)
      resolveCondition(r, c, inner, where);
}

function resolveCloud(r: Rules, name: string, c: Cloud) {
  if (!questionOf(c, c.start)) fail(`${name}: unknown start "${c.start}"`);
  for (const q of c.questions) {
    if (q.mode === "confirm") {
      const f = r.facts.find((x) => x.id === q.fact);
      if (!f) fail(`${q.id}: unknown fact "${q.fact}"`);
      if (f.values.length !== q.options.length)
        fail(`${q.id}: options must equal the values of ${f.id}`);
      for (const o of q.options)
        if (!f.values.includes(o.id))
          fail(`${q.id}: option "${o.id}" is not a value of ${f.id}`);
      const out = Object.hasOwn(r.outcomes, q.conflict!) ? r.outcomes[q.conflict!] : undefined;
      if (
        !out ||
        !("conflict" in out) ||
        out.conflict.question !== q.id ||
        out.conflict.fact !== q.fact
      )
        fail(`${q.id}: conflict "${q.conflict}" is not its conflict outcome`);
    }
    for (const o of q.options) {
      const where = `${q.id}/${o.id}`;
      if (o.next && "question" in o.next) {
        if (!questionOf(c, o.next.question))
          fail(`${where}: unknown question "${o.next.question}"`);
      } else if (o.next) {
        const out = Object.hasOwn(r.outcomes, o.next.outcome) ? r.outcomes[o.next.outcome] : undefined;
        if (!out) fail(`${where}: unknown outcome "${o.next.outcome}"`);
        if ("conflict" in out)
          fail(`${where}: a conflict outcome is reached only through its confirm question`);
      }
      if (o.fallback !== undefined && !Object.hasOwn(r.guides, o.fallback))
        fail(`${where}: unknown fallback guide "${o.fallback}"`);
      if (o.when) resolveCondition(r, c, o.when, where);
    }
  }
  const state = new Map<string, number>();
  const visit = (id: string) => {
    if (state.get(id) === 1) fail(`${name}: the questions form a cycle at "${id}"`);
    if (state.get(id) === 2) return;
    state.set(id, 1);
    for (const o of questionOf(c, id)!.options)
      if (o.next && "question" in o.next) visit(o.next.question);
    state.set(id, 2);
  };
  for (const q of c.questions) visit(q.id);
}

function resolve(r: Rules) {
  const names = new Map<string, string>();
  const claim = (id: string, kind: string) => {
    const prior = names.get(id);
    if (prior) fail(`ID "${id}" is both a ${prior} and a ${kind}`);
    names.set(id, kind);
  };
  for (const f of r.facts) claim(f.id, "fact");
  for (const id of Object.keys(r.outcomes).sort()) claim(id, "outcome");
  for (const id of Object.keys(r.guides).sort()) claim(id, "guide");
  for (const cloud of Object.keys(r.clouds).sort())
    for (const q of r.clouds[cloud].questions) claim(q.id, "question");
  for (const cloud of Object.keys(r.clouds).sort())
    resolveCloud(r, cloud, r.clouds[cloud]);
  for (const id of Object.keys(r.outcomes).sort()) {
    const o = r.outcomes[id];
    if ("recipe" in o)
      for (const g of o.recipe.guides)
        if (!Object.hasOwn(r.guides, g)) fail(`${id}: unknown guide "${g}"`);
    if ("conflict" in o) {
      const owned = Object.values(r.clouds).some((c) => {
        const q = questionOf(c, o.conflict.question);
        return q?.mode === "confirm" && q.conflict === id && q.fact === o.conflict.fact;
      });
      if (!owned)
        fail(`${id}: no confirm question of fact "${o.conflict.fact}" names this conflict`);
    }
  }
}

export function parseRules(rulesValue: unknown, guidesValue: unknown): Rules {
  const guides = parseGuides(guidesValue);
  const root = object(rulesValue, "rules", ["schema", "facts", "clouds", "outcomes"]);
  const r: Rules = {
    schema: schema(root.schema, "rules"),
    facts: [],
    clouds: {},
    outcomes: {},
    guides,
  };
  array(root.facts, "facts").forEach((raw, i) => {
    const where = `facts[${i}]`;
    const m = object(raw, where, ["id", "values"], ["evidence"]);
    const f: Fact = {
      id: matching(m.id, `${where}.id`, idPattern),
      values: localList(m.values, `${where}.values`),
    };
    const ev = evidence(m, where);
    if (ev) f.evidence = ev;
    if (r.facts.some((x) => x.id === f.id)) fail(`${where}: duplicate fact "${f.id}"`);
    r.facts.push(f);
  });
  const outcomes = record(root.outcomes, "outcomes");
  for (const id of Object.keys(outcomes)) {
    if (!idPattern.test(id)) fail(`outcomes: malformed ID "${id}"`);
    r.outcomes[id] = readOutcome(outcomes[id], id);
  }
  const clouds = record(root.clouds, "clouds");
  for (const id of Object.keys(clouds)) {
    if (!localPattern.test(id)) fail(`clouds: malformed ID "${id}"`);
    r.clouds[id] = readCloud(clouds[id], id);
  }
  resolve(r);
  return r;
}

export function shippedRules(): Rules {
  return parseRules(rulesFile, guidesFile);
}

function holds(c: Condition, onPath: Map<string, string>, facts: Map<string, string>): boolean {
  if ("answer" in c) {
    const v = onPath.get(c.answer);
    return v !== undefined && c.in.includes(v);
  }
  if ("fact" in c) {
    const v = facts.get(c.fact);
    return v !== undefined && c.in.includes(v);
  }
  if ("not" in c) return !holds(c.not, onPath, facts);
  if ("all" in c) return c.all.every((inner) => holds(inner, onPath, facts));
  return c.any.some((inner) => holds(inner, onPath, facts));
}

export function optionStates(
  q: Question,
  onPath: Map<string, string>,
  facts: Map<string, string>,
): OptionState[] {
  const fact = q.mode === "confirm" ? facts.get(q.fact!) : undefined;
  return q.options.map((o) => {
    const enabled = !o.disabled || (o.when !== undefined && holds(o.when, onPath, facts));
    const s: OptionState = { id: o.id, enabled, preselected: fact !== undefined && o.id === fact };
    if (!enabled) s.disabled = o.disabled;
    return s;
  });
}

function entries(v: Record<string, string> | undefined): Map<string, string> {
  return new Map(Object.entries(v ?? {}));
}

const empty = (error: Result["error"]): Result => ({
  path: [],
  current: null,
  next: null,
  invalidated: [],
  error,
});

export function evaluate(
  r: Rules,
  cloud: string,
  answerInput?: Record<string, string>,
  factInput?: Record<string, string>,
): Result {
  if (!Object.hasOwn(r.clouds, cloud)) return empty("unknown_cloud");
  const c = r.clouds[cloud];
  const answers = entries(answerInput);
  const facts = entries(factInput);
  for (const [q, a] of answers)
    if (!idPattern.test(q) || !localPattern.test(a)) return empty("invalid_input");
  for (const [id, v] of facts) {
    const f = r.facts.find((x) => x.id === id);
    if (!f || !f.values.includes(v)) return empty("invalid_input");
  }
  const res: Result = empty(null);
  const rejected = new Set<string>();
  const onPath = new Map<string, string>();
  let id = c.start;
  for (let depth = 0; depth <= c.questions.length; depth++) {
    const q = questionOf(c, id)!;
    const states = optionStates(q, onPath, facts);
    const enabled = states.filter((s) => s.enabled);
    if (enabled.length === 0) {
      res.current = { question: q.id, options: states };
      res.error = "no_enabled_option";
      break;
    }
    const fact = q.mode === "confirm" ? facts.get(q.fact!) : undefined;
    const isEnabled = (v: string) => states.some((s) => s.id === v && s.enabled);
    let answer = answers.get(q.id);
    if (answer !== undefined && !isEnabled(answer)) {
      rejected.add(q.id);
      answer = undefined;
    }
    let step: Step;
    if (answer !== undefined) step = { question: q.id, answer, implicit: false };
    else if (fact !== undefined && isEnabled(fact))
      step = { question: q.id, answer: fact, implicit: true };
    else if (enabled.length === 1)
      step = { question: q.id, answer: enabled[0].id, implicit: true };
    else {
      res.current = { question: q.id, options: states };
      break;
    }
    res.path.push(step);
    onPath.set(q.id, step.answer);
    if (fact !== undefined && step.answer !== fact) {
      res.next = { outcome: q.conflict! };
      break;
    }
    const next = q.options.find((o) => o.id === step.answer)!.next!;
    if ("outcome" in next) {
      res.next = { outcome: next.outcome };
      break;
    }
    id = next.question;
  }
  for (const q of answers.keys())
    if (!onPath.has(q) || rejected.has(q)) res.invalidated.push(q);
  res.invalidated.sort();
  return res;
}

export function useDetected(
  r: Rules,
  outcome: string,
  answers: Record<string, string>,
  facts: Record<string, string>,
): Record<string, string> {
  const out = { ...answers };
  const o = Object.hasOwn(r.outcomes, outcome) ? r.outcomes[outcome] : undefined;
  if (o && "conflict" in o && Object.hasOwn(facts, o.conflict.fact))
    out[o.conflict.question] = facts[o.conflict.fact];
  return out;
}

export function goBack(
  r: Rules,
  outcome: string,
  answers: Record<string, string>,
): Record<string, string> {
  const out = { ...answers };
  const o = Object.hasOwn(r.outcomes, outcome) ? r.outcomes[outcome] : undefined;
  if (o && "conflict" in o) delete out[o.conflict.question];
  return out;
}

export function canonical(v: unknown): string {
  if (v === null || typeof v === "boolean" || typeof v === "number" || typeof v === "string")
    return JSON.stringify(v);
  if (Array.isArray(v)) return `[${v.map(canonical).join(",")}]`;
  const m = v as Raw;
  const keys = Object.keys(m)
    .filter((k) => m[k] !== undefined)
    .sort();
  return `{${keys.map((k) => `${JSON.stringify(k)}:${canonical(m[k])}`).join(",")}}`;
}
