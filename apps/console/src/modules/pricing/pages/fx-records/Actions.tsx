import { createContext, useContext, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { AdminClient, FxCommandId, Outcome } from "../../../../service/admin";
import { CommandPanel, type Fact, type FieldSpec } from "../../../../shared/preservation/CommandPanel";
import { destructive } from "../../../../shared/preservation/model";
import type { ApprovalRequest, Attributes, Calendar, Feed, Key, Revision, Snapshot, Version } from "./api";
import { c, field } from "./command-copy";
import { calendarGates, examples, groupOf, keyFields, methods, modes, nextNumber, policyFieldsOf, quanta, refusalOf, revisionGates, rightOf, ruleProblem, snapshotGates, units, versionGates, type Gate, type Group, type Method, type Rule } from "./command-model";
import { f } from "./copy";
import { keyText, pair, rateText } from "./model";
import { Ltr } from "./parts";

export type Cx = { l: Locale; api: AdminClient; me: string; revision: () => Promise<string>; onSaid: (text: string) => void; onSignedOut: () => void; active: string; setActive: (key: string) => void };
export const CommandCx = createContext<Cx | null>(null);

export type Plan = {
  command: FxCommandId; label?: string; blocked?: string; fields?: FieldSpec[]; fixed?: Record<string, string>; facts?: Fact[]; note?: ReactNode; lead?: ReactNode;
  initial?: Record<string, string>; example?: Record<string, string>; said?: (out: Outcome) => string;
};

const rules: Record<string, Rule> = {
  date: "date", effective: "date", from: "date", to: "date", base: "currency", quote: "currency", target: "currency", pivot: "currency", value: "positive", tolerance: "positive",
  spread: "share", fee: "share", revision: "whole", version: "whole", max_days: "whole", quote_scale: "scale", weekend: "weekend", holidays: "holidays", needs: "needs", pairs: "pairs",
  currency_quanta: "quanta", offset_minutes: "offset",
};
const currencyNames = new Set(["source", "target"]);
const texts = new Set(["weekend", "holidays", "needs", "pairs", "currency_quanta"]);
const short = new Set(["base", "quote", "source", "target", "pivot", "date", "effective", "from", "to", "revision", "version", "value", "spread", "fee", "tolerance", "max_days", "quote_scale", "offset_minutes"]);
const choices: Record<string, string[]> = {
  level: ["contract", "customer", "msp"], construction: ["direct", "inverse", "cross"], rule: ["hold", "previous_business_day"], month: ["same_month", "previous_month"],
  averaging: ["arithmetic_mean_of_business_days"], unit: units, quantum: quanta, quote_mode: modes, amount_mode: modes, origin: ["manual", "file"],
};
const optional = new Set(["key", "pivot", "max_days", "calendar"]);
const technical = new Set(["unit", "quantum", "quote_mode", "amount_mode"]);

function ruleOf(name: string, policy: boolean): Rule | undefined {
  return policy && currencyNames.has(name) ? "currency" : rules[name];
}

export function spec(l: Locale, name: string, opts: { policy?: boolean; required?: boolean; options?: string[] } = {}): FieldSpec {
  const rule = ruleOf(name, !!opts.policy);
  const hint = [field.hint(l, name), rule ? c.problem(l, rule) : ""].filter(Boolean).join(" ") || undefined;
  const required = opts.required ?? !optional.has(name);
  const options = opts.options ?? choices[name];
  const label = field.label(l, name);
  if (options) return { name, label, kind: "select", required, hint, options: options.map((v) => ({ value: v, label: technical.has(name) ? v : f.state(l, v) })), width: technical.has(name) ? "short" : undefined };
  return { name, label, kind: texts.has(name) ? "text" : "id", required, hint, width: short.has(name) ? "short" : undefined, format: rule === "positive" || rule === "share" ? "amount" : undefined };
}

const checker = (l: Locale, policy: boolean) => (name: string, v: string) => {
  const rule = ruleOf(name, policy);
  const p = rule ? ruleProblem(rule, v) : "";
  return p ? c.problem(l, p) : "";
};

export function Actions({ scope, plans, onDone }: { scope: string; plans: Plan[]; onDone: () => void }) {
  const cx = useContext(CommandCx);
  const [filled, setFilled] = useState(0);
  if (!cx || plans.length === 0) return null;
  const { l } = cx;
  const keyOf = (p: Plan) => `${scope}|${p.command}`;
  const chosen = plans.find((p) => keyOf(p) === cx.active);
  const label = (p: Plan) => p.label ?? c.action(l, p.command);
  const reasons = [...new Set(plans.map((p) => p.blocked).filter((b): b is string => !!b))];
  const why = (p: Plan) => (p.blocked ? `fx-why-${scope}-${reasons.indexOf(p.blocked)}` : undefined);
  const groups: { key: string; right: string; plans: Plan[] }[] = [];
  for (const p of plans) {
    const key = rightOf(p.command) + (destructive.has(p.command) ? "|end" : "");
    const found = groups.find((g) => g.key === key);
    if (found) found.plans.push(p); else groups.push({ key, right: c.right(l, rightOf(p.command)), plans: [p] });
  }
  groups.sort((a, b) => Number(a.key.endsWith("|end")) - Number(b.key.endsWith("|end")));
  return (
    <div className="fx-actions">
      <div className="live-buttons">
        {groups.map((g) => (
          <div key={g.key} className="fx-action-group" role="group" aria-label={g.right}>
            <span>{g.right}:</span>
            {g.plans.map((p) => (
              <button key={p.command} type="button" className="live-secondary" aria-disabled={p.blocked ? true : undefined} aria-describedby={why(p)} aria-expanded={!p.blocked ? keyOf(p) === cx.active : undefined}
                onClick={() => { if (p.blocked) return; setFilled(0); cx.setActive(keyOf(p) === cx.active ? "" : keyOf(p)); }}>{label(p)}</button>
            ))}
          </div>
        ))}
      </div>
      {reasons.map((r, i) => <p key={r} className="service-hint" id={`fx-why-${scope}-${i}`}>{r}</p>)}
      {chosen && (
        <div className="fx-command">
          {chosen.lead}
          {chosen.note && <div className="live-note-rule pv-impact">{chosen.note}</div>}
          {chosen.facts && chosen.facts.length > 0 && <dl className="pv-facts fx-subject">{chosen.facts.map(([k, v]) => <div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}</dl>}
          {chosen.example && (
            <div className="bs-example">
              <button type="button" className="live-secondary" onClick={() => setFilled((n) => n + 1)}>{c.insertExample(l)}</button>
              <p className="service-hint">{c.exampleNote(l)}</p>
            </div>
          )}
          <CommandPanel key={`${keyOf(chosen)}|${filled}`} l={l} api={cx.api} command={chosen.command} target="fx" expected={cx.revision} proposal={false} action={label(chosen)}
            refusalTitle={c.refusedTitle(l)} fields={chosen.fields} fixed={chosen.fixed} initial={filled ? { ...chosen.initial, ...chosen.example } : chosen.initial}
            describe={(err) => c.refusal(l, refusalOf(err), groupOf(chosen.command), c.right(l, rightOf(chosen.command)))} final={(err) => refusalOf(err) === "stale"}
            check={checker(l, groupOf(chosen.command) === "policy")} onSignedOut={cx.onSignedOut} onClose={() => cx.setActive("")}
            onDone={(out) => { cx.setActive(""); cx.onSaid(chosen.said?.(out) ?? c.done(l, label(chosen), f.state(l, out.fields.state ?? out.state))); onDone(); }} />
        </div>
      )}
    </div>
  );
}

const blockedText = (l: Locale, g: Gate) => (g.blocked === "self" ? c.blockedSelf(l, groupOf(g.command)) : g.blocked === "unapproved" ? c.unapproved(l, groupOf(g.command))
  : g.blocked === "requested" ? c.requestedByOther(l) : "");

export function approvalFact(l: Locale, a: ApprovalRequest | null, g: Group): Fact[] {
  if (!a) return [];
  const stale = !a.current && a.state !== "not_found" && a.state !== "unavailable";
  const out: Fact[] = [[c.approvalTitle(l), <>{c.requestState(l, a.state, g)}{stale && <> {c.notCurrent(l)}</>}</>]];
  if (a.decisions.length > 0) out.push([c.decisionsTitle(l), <>{a.decisions.map((d, i) => (
    <div key={i}><Ltr>{d.actor}</Ltr> · {c.verdict(l, d.verdict)}{d.reason && <> · {f.state(l, d.reason)}</>} · <Ltr>{d.at}</Ltr></div>
  ))}</>]);
  return out;
}

export function rateFields(l: Locale, withKey: boolean): FieldSpec[] {
  return [...(withKey ? ["source", "series", "base", "quote", "date"] : []), "revision", "unit", "value", "origin", "evidence"].map((n) => spec(l, n));
}

export function NewRate({ onDone }: { onDone: () => void }) {
  const cx = useContext(CommandCx);
  if (!cx) return null;
  const { l } = cx;
  return <Actions scope="rate-new" onDone={onDone} plans={[{ command: "fx.observation_record", label: c.newRate(l), fields: rateFields(l, true), initial: { revision: "1", unit: "1", origin: "manual" }, example: examples.rate, note: <p>{c.recordNote(l)}</p> }]} />;
}

export function RateActions({ k, revisions, onDone }: { k: Key; revisions: Revision[]; onDone: () => void }) {
  const cx = useContext(CommandCx);
  if (!cx) return null;
  const { l } = cx;
  const last = revisions[revisions.length - 1];
  const at = (r: Revision): Fact[] => [[f.colPair(l), <Ltr>{`${pair(k.base, k.quote)} · ${k.date} · ${keyText(k)}`}</Ltr>], [f.colRevisions(l), <Ltr>{`r${r.revision}`}</Ltr>],
    [f.colRate(l), <Ltr>{rateText(r.unit, k.base, r.value, k.quote)}</Ltr>], [f.colOrigin(l), <>{f.state(l, r.origin)} · <Ltr>{r.evidence}</Ltr></>], [f.colBy(l), <Ltr>{r.recorder}</Ltr>],
    ...(r.voided ? [[c.voidedBy(l), <><Ltr>{r.voided.voider}</Ltr> · {f.state(l, r.voided.reason)} · <Ltr>{r.voided.at}</Ltr></>] as Fact] : [])];
  const plans = revisionGates(last, cx.me).map((g): Plan => {
    const fixed = { ...keyFields(k), revision: String(last?.revision ?? 0) };
    const blocked = blockedText(l, g);
    switch (g.command) {
      case "fx.observation_record":
        return { command: g.command, fields: rateFields(l, false), fixed: keyFields(k), initial: { revision: nextNumber(revisions.length), unit: String(last?.unit || 1), origin: "manual" }, note: <p>{c.recordNote(l)}</p> };
      case "fx.observation_void":
        return { command: g.command, fields: [spec(l, "evidence"), spec(l, "reason", { options: ["mistake", "duplicate", "source_withdrew"] })], fixed, facts: at(last!), note: <p>{c.voidNote(l)}</p> };
      default:
        return { command: g.command, blocked, fixed, facts: at(last!), note: <p>{g.command === "fx.void_approve" ? c.approveVoidNote(l) : c.approveRateNote(l)}</p> };
    }
  });
  return <Actions scope={`rate-${k.source}-${k.series}-${k.base}${k.quote}-${k.date}`} plans={plans} onDone={onDone} />;
}

const policyBase = ["policy", "level", "key", "source", "target", "version", "effective"];

const versionValues = (v: Version): Record<string, string> => {
  const out: Record<string, string> = {
    effective: v.effective, unit: v.unit ? String(v.unit) : "", value: v.value, evidence: v.evidence, rate_source: v.rateSource, series: v.series, construction: v.construction, pivot: v.pivot,
    rule: v.rule, max_days: v.maxDays ? String(v.maxDays) : "", month: v.month, averaging: v.averaging, spread: v.spread, fee: v.fee, quote_scale: v.quoteMode ? String(v.quoteScale) : "",
    quote_mode: v.quoteMode, tolerance: v.tolerance, quantum: v.quantum, amount_mode: v.amountMode, calendar: v.calendar,
  };
  return Object.fromEntries(Object.entries(out).filter(([, x]) => x));
};

export function PolicyRecord({ scope, attributes, last, onDone }: { scope: string; attributes?: Attributes & { policy: string }; last?: Version; onDone: () => void }) {
  const cx = useContext(CommandCx);
  const [method, setMethod] = useState<Method>((methods as readonly string[]).includes(last?.method ?? "") ? (last!.method as Method) : "dated");
  const [purpose, setPurpose] = useState(attributes?.purpose || "billing");
  if (!cx) return null;
  const { l } = cx;
  const accounting = purpose === "accounting";
  const base = attributes ? ["version", "effective"] : policyBase;
  const names = [...base, ...policyFieldsOf(method).filter((n) => !(accounting && (n === "spread" || n === "fee")))];
  const fields = names.map((n) => spec(l, n, { policy: true, options: n === "construction" && method === "fixed" ? ["direct", "inverse"] : undefined, required: n === "key" || n === "pivot" || n === "max_days" || n === "calendar" ? false : undefined }));
  const pick = (id: string, label: string, value: string, options: string[], set: (v: string) => void, hint: string) => (
    <div className="service-field">
      <label htmlFor={id}>{label}</label>
      <select id={id} className="live-select" value={value} aria-describedby={hint ? `${id}-hint` : undefined} onChange={(e) => set(e.target.value)}>{options.map((o) => <option key={o} value={o}>{id.endsWith("method") ? c.methods(l, o) : f.state(l, o)}</option>)}</select>
      {hint && <p className="service-hint" id={`${id}-hint`}>{hint}</p>}
    </div>
  );
  const lead = (
    <>
      {attributes && <p className="service-hint">{c.nextVersionNote(l)}</p>}
      <div className="fx-shape">
        {pick(`fx-${scope}-method`, c.method(l), method, [...methods], (v) => setMethod(v as Method), c.methodHint(l))}
        {!attributes && pick(`fx-${scope}-purpose`, field.label(l, "purpose"), purpose, ["billing", "accounting", "display"], setPurpose, accounting ? c.accountingFixed(l) : "")}
      </div>
    </>
  );
  const kept = attributes ? { policy: attributes.policy, level: attributes.level, ...(attributes.key ? { key: attributes.key } : {}), source: attributes.source, target: attributes.target } : {};
  const initial: Record<string, string> = attributes ? { ...(last && last.method === method ? versionValues(last) : {}), version: String((last?.version ?? 0) + 1) } : { version: "1" };
  const fixed: Record<string, string> = { ...kept, method, purpose, ...(accounting && policyFieldsOf(method).length ? { spread: "0", fee: "0" } : {}) };
  const facts: Fact[] = [
    ...(attributes ? [[f.colPolicy(l), <Ltr>{attributes.policy}</Ltr>] as Fact, [f.colScope(l), <>{f.state(l, attributes.level)}{attributes.key && <> <Ltr>{attributes.key}</Ltr></>}</>] as Fact, [f.colPair(l), <Ltr>{pair(attributes.source, attributes.target)}</Ltr>] as Fact] : []),
    [c.method(l), c.methods(l, method)], [field.label(l, "purpose"), f.state(l, purpose)], ...(fixed.spread ? [[field.label(l, "spread"), <Ltr>0</Ltr>] as Fact, [field.label(l, "fee"), <Ltr>0</Ltr>] as Fact] : []),
  ];
  return <Actions scope={scope} onDone={onDone} plans={[{ command: "fx.policy_record", label: attributes ? c.nextVersion(l) : c.newPolicy(l), lead, fields, fixed, facts, initial, example: attributes ? undefined : examples.policy, note: <p>{c.recordNote(l)}</p> }]} />;
}

export function versionFacts(l: Locale, id: string, a: Attributes, v: Version): Fact[] {
  const method = [v.rateSource && `${v.rateSource}/${v.series}`, v.construction, v.pivot, v.rule, v.maxDays ? `${v.maxDays}d` : "", v.month, v.averaging, v.value && `${v.unit}:${v.value}`, v.evidence, v.calendar].filter(Boolean).join(" · ");
  return [
    [f.colPolicy(l), <Ltr>{`${id} v${v.version}`}</Ltr>], [f.colScope(l), <>{f.state(l, a.level)}{a.key && <> <Ltr>{a.key}</Ltr></>}</>], [f.colPurpose(l), f.state(l, a.purpose)],
    [f.colPair(l), <Ltr>{pair(a.source, a.target)}</Ltr>], [f.colEffective(l), <Ltr>{v.effective}</Ltr>], [f.colMethod(l), <><span>{c.methods(l, v.method)}</span>{method && <> <Ltr>{method}</Ltr></>}</>],
    [f.colSpread(l), <Ltr>{v.spread || "-"}</Ltr>], [f.colFee(l), <Ltr>{v.fee || "-"}</Ltr>], [f.colQuoteMode(l), <Ltr>{v.quoteMode ? `${v.quoteMode} / ${v.quoteScale}` : "-"}</Ltr>],
    [field.label(l, "tolerance"), <Ltr>{v.tolerance || "-"}</Ltr>], [f.colQuantum(l), <Ltr>{v.quantum || "-"}</Ltr>], [f.colAmountMode(l), <Ltr>{v.amountMode || "-"}</Ltr>],
    [f.colBy(l), <Ltr>{[v.author, v.requester].filter(Boolean).join(" → ")}</Ltr>], [f.colDigest(l), <Ltr>{v.digest}</Ltr>], ...approvalFact(l, v.approvalRequest, "policy"),
  ];
}

export function VersionActions({ id, attributes, v, onDone }: { id: string; attributes: Attributes; v: Version; onDone: () => void }) {
  const cx = useContext(CommandCx);
  if (!cx) return null;
  const { l } = cx;
  const facts = versionFacts(l, id, attributes, v);
  const fixed = { policy: id, version: String(v.version), digest: v.digest };
  const plans = versionGates(v, cx.me).map((g): Plan => {
    const blocked = blockedText(l, g);
    switch (g.command) {
      case "fx.policy_request_approval": return { command: g.command, blocked, fixed, facts, note: <p>{c.proposerNote(l, "policy")}</p> };
      case "fx.policy_approve": return { command: g.command, blocked, fixed, facts, note: <p>{c.approverNote(l, v.digest.slice(0, 12))}</p> };
      case "fx.policy_reject": return { command: g.command, blocked, fixed, facts, fields: [spec(l, "reason", { options: ["incorrect_amount", "missing_evidence", "policy_violation", "other"] })], note: <p>{c.rejectNote(l)}</p> };
      case "fx.policy_activate": return { command: g.command, blocked, fixed, facts, note: <p>{c.activateNote(l)}</p> };
      default: return { command: g.command, fixed: { policy: id, version: String(v.version) }, facts, fields: [spec(l, "reason", { options: ["mistake", "replaced"] })], note: <p>{c.withdrawNote(l)}</p> };
    }
  });
  return <Actions scope={`policy-${id}-${v.version}`} plans={plans} onDone={onDone} />;
}

export function NewSnapshot({ onDone }: { onDone: () => void }) {
  const cx = useContext(CommandCx);
  if (!cx) return null;
  const { l } = cx;
  return <Actions scope="snapshot-new" onDone={onDone} plans={[{ command: "fx.snapshot_prepare", label: c.newSnapshot(l), fields: [spec(l, "snapshot"), spec(l, "needs")], example: examples.needs, note: <p>{c.recordNote(l)}</p> }]} />;
}

export function SnapshotActions({ s, onDone }: { s: Snapshot; onDone: () => void }) {
  const cx = useContext(CommandCx);
  if (!cx) return null;
  const { l } = cx;
  const facts: Fact[] = [[f.colSnapshot(l), <Ltr>{s.id}</Ltr>], [f.colState(l), f.state(l, s.state)], [f.entriesTitle(l), <Ltr>{String(s.entries.length)}</Ltr>],
    [f.colBy(l), <Ltr>{[s.preparer, s.requester].filter(Boolean).join(" → ")}</Ltr>], [f.colDigest(l), <Ltr>{s.digest}</Ltr>], ...approvalFact(l, s.approvalRequest, "snapshot")];
  const fixed = { snapshot: s.id, digest: s.digest };
  const plans = snapshotGates(s, cx.me).map((g): Plan => {
    const blocked = blockedText(l, g);
    switch (g.command) {
      case "fx.snapshot_check":
        return { command: g.command, fixed: { snapshot: s.id }, note: <p>{c.checkNote(l)}</p>, said: (out) => c.done(l, c.action(l, g.command), out.fields.changed ? `${f.changedNeeds(l)}: ${out.fields.changed}` : f.state(l, "current")) };
      case "fx.snapshot_request_approval": return { command: g.command, blocked, fixed, facts, note: <p>{c.proposerNote(l, "snapshot")}</p> };
      case "fx.snapshot_approve": return { command: g.command, blocked, fixed, facts, note: <p>{c.approverNote(l, s.digest.slice(0, 12))}</p> };
      case "fx.snapshot_reject": return { command: g.command, blocked, fixed, facts, fields: [spec(l, "reason", { options: ["incorrect_amount", "missing_evidence", "policy_violation", "other"] })], note: <p>{c.rejectNote(l)}</p> };
      case "fx.snapshot_release": return { command: g.command, blocked, fixed, facts, note: <p>{c.releaseNote(l)}</p> };
      default: return { command: g.command, fixed: { snapshot: s.id }, facts, fields: [spec(l, "reason", { options: ["mistake", "replaced", "stopped"] })], note: <p>{c.withdrawNote(l)}</p> };
    }
  });
  return <Actions scope={`snapshot-${s.id}`} plans={plans} onDone={onDone} />;
}

export const weekdayText = (l: Locale, days: number[]) => days.map((d) => c.weekdays(l)[d] ?? String(d)).join(", ");

export function CalendarActions({ id, calendar, onDone }: { id: string; calendar: Calendar | null; onDone: () => void }) {
  const cx = useContext(CommandCx);
  if (!cx) return null;
  const { l } = cx;
  const revs = calendar?.revisions ?? [];
  const last = revs[revs.length - 1];
  const plans = calendarGates(calendar, cx.me).map((g): Plan => g.command === "fx.calendar_record"
    ? { command: g.command, fields: ["revision", "from", "to", "weekend", "holidays", "evidence"].map((n) => spec(l, n, { required: n === "weekend" || n === "holidays" ? false : undefined })), fixed: { calendar: id },
      initial: { revision: nextNumber(revs.length), weekend: last ? last.weekend.join(",") : "" }, example: { ...examples.calendar, revision: nextNumber(revs.length) }, note: <p>{c.recordNote(l)}</p> }
    : { command: g.command, blocked: blockedText(l, g), fixed: { calendar: id, revision: String(last!.revision) },
      facts: [[c.period(l), <Ltr>{`${last!.from} – ${last!.to}`}</Ltr>], [c.weekend(l), weekdayText(l, last!.weekend) || "-"], [c.holidays(l), <Ltr>{last!.holidays.join(", ") || "-"}</Ltr>], [f.colBy(l), <Ltr>{last!.author}</Ltr>]],
      note: <p>{c.approveCalendarNote(l)}</p> });
  return <Actions scope={`calendar-${id}`} plans={plans} onDone={onDone} />;
}

export function SettingsActions({ quantaText, offset, feed, onDone }: { quantaText: string; offset: number; feed: Feed | null; onDone: () => void }) {
  const cx = useContext(CommandCx);
  if (!cx) return null;
  const { l } = cx;
  const note = <p>{c.settingsNote(l)}</p>;
  return (
    <>
      <h3>{c.settingsTitle(l)}</h3>
      <Actions scope="settings" onDone={onDone} plans={[
        { command: "fx.quanta_set", fields: [spec(l, "currency_quanta")], initial: { currency_quanta: quantaText }, example: examples.quanta, note },
        { command: "fx.offset_set", fields: [spec(l, "offset_minutes")], initial: { offset_minutes: String(offset) }, example: examples.offset, note },
      ]} />
      <h3>{c.feedTitle(l)}</h3>
      <h4>{c.feedCurrent(l)}</h4>
      {feed ? (
        <dl className="pv-facts fx-subject">
          <div><dt>{c.feedSourceSeries(l)}</dt><dd><Ltr>{`${feed.source} · ${feed.series}`}</Ltr></dd></div>
          <div><dt>{field.label(l, "calendar")}</dt><dd><Ltr>{feed.calendar}</Ltr></dd></div>
          <div><dt>{field.label(l, "pairs")}</dt><dd><Ltr>{feed.pairs.join(", ")}</Ltr></dd></div>
        </dl>
      ) : <p className="live-meta">{c.feedNone(l)}</p>}
      <Actions scope="feed" onDone={onDone} plans={[
        { command: "fx.feed_configure", fields: ["source", "series", "calendar", "pairs"].map((n) => spec(l, n, { required: true })), initial: feed ? { source: feed.source, series: feed.series, calendar: feed.calendar, pairs: feed.pairs.join(",") } : undefined, example: examples.feed, note: <>{feed && <p>{c.feedReplaces(l)}</p>}{note}</> },
        { command: "fx.feed_run", note: <p>{c.feedRunNote(l)}</p> },
      ]} />
    </>
  );
}
