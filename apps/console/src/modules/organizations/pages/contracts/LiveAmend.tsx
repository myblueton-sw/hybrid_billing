import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import type { Locale } from "../../../../shared/types";
import { AdminError, attempt, type CommandId } from "../../../../service/admin";
import type { PolicyVersion } from "../../../../service/contracts";
import { Summary, type Problems } from "../../../../service/Service";
import { c as sc, retryPhrase } from "../../../../service/copy";
import { StatusWord } from "../../../../shared/state-view/StatusWord";
import { k } from "./live-copy";
import { keepsAttempt, pendingFor, pendingNow, react, reasonTooLong, revisionText, settle, utf8Bytes } from "./live-model";
import { staleGuard, type Shared } from "./LiveActions";
import { day } from "./live-format";
import { kp } from "./proposal-copy";
import {
  changeBody, changeProblems, cycles, policyBody, policyDefaults, policyMerge, policyProblems, proposeBlocker, remainders, restartsPaging, shownText, suspendedRules,
  viewOnly, withCycle, type ChangeValues, type PolicyList, type PolicyValues, type ProposeKind,
} from "./proposal-model";

export function PolicyVersions(shared: Shared) {
  const { l, detail, api } = shared;
  const contract = detail.contract.id;
  const [list, setList] = useState<PolicyList | null>(null);
  const [state, setState] = useState<"loading" | "ready" | "failed" | "more">("loading");
  const [restarted, setRestarted] = useState(false);
  const load = useCallback(async (from: PolicyList | null, after: string) => {
    setState(after ? "more" : "loading");
    try {
      const page = await api.contractPolicy(contract, after);
      if (page === "missing") { setState("failed"); return; }
      setList(policyMerge(from, page));
      setState("ready");
    } catch (err) {
      if (err instanceof AdminError && after && restartsPaging(err.code, err.fields)) {
        setRestarted(true);
        await load(null, "");
        return;
      }
      if (err instanceof AdminError && err.failure === "unauthenticated") shared.onSignedOut();
      setState("failed");
    }
  }, [api, contract]);
  useEffect(() => { setRestarted(false); void load(null, ""); }, [load, detail.revision]);
  const shown = list ? shownText(list) : null;
  return (
    <section aria-labelledby="o03-h-policy" aria-busy={state === "loading" || undefined}>
      <h3 id="o03-h-policy">{kp.policyTitle(l)}</h3>
      {restarted && <p className="live-note-rule" role="status">{kp.policyRestarted(l)}</p>}
      {state === "loading" && !list && <p className="live-meta" role="status">{kp.policyLoading(l)}</p>}
      {state === "failed" && <p className="live-error" role="alert">{kp.policyFailed(l)} <button type="button" className="service-button-link" onClick={() => void load(null, "")}>{k.tryAgain(l)}</button></p>}
      {list && list.versions.length === 0 && <p className="live-empty">{kp.policyNone(l)}</p>}
      {list && list.versions.length > 0 && (
        <div className="live-table">
          <table className="o03-policy">
            <colgroup><col className="o03-c14" /><col className="o03-c14" /><col className="o03-c12" /><col className="o03-c22" /><col className="o03-c22" /><col className="o03-c16" /></colgroup>
            <thead>
              <tr>
                <th scope="col">{kp.colFrom(l)}</th><th scope="col">{kp.colUntil(l)}</th><th scope="col">{kp.colCycle(l)}</th>
                <th scope="col">{kp.colSuspended(l)}</th><th scope="col">{kp.colRemainder(l)}</th><th scope="col">{kp.colGrace(l)}</th>
              </tr>
            </thead>
            <tbody>
              {list.versions.map((v) => (
                <tr key={v.from || "first"}>
                  <td>{v.from ? day(l, v.from) : kp.fromStart(l)}{v.in_force && <span className="live-sub"><strong>{kp.inForce(l)}</strong></span>}</td>
                  <td data-label={kp.colUntil(l)}>{v.until ? day(l, v.until) : kp.noUntil(l)}</td>
                  <td data-label={kp.colCycle(l)}>{kp.policy(l, v.billing_cycle)}</td>
                  <td data-label={kp.colSuspended(l)}>{kp.policyShort(l, v.suspended)}</td>
                  <td data-label={kp.colRemainder(l)}>{kp.policyShort(l, v.remainder)}</td>
                  <td data-label={kp.colGrace(l)}>{kp.graceDays(l, v.grace_days)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {shown && list && list.versions.length > 0 && <p className="live-meta">{kp.policyShown(l, shown.n, shown.end)} {kp.dayBasis(l)}</p>}
      {list && list.next && (
        <button type="button" className="live-secondary" disabled={state === "more"} onClick={() => void load(list, list.next)}>{state === "more" ? k.loadingMore(l) : kp.policyMore(l)}</button>
      )}
      <Propose kind="policy" current={list?.inForce ?? null} {...shared} />
    </section>
  );
}

export function Propose({ kind, current = null, ...shared }: Shared & { kind: ProposeKind; current?: PolicyVersion | null }) {
  const { l, detail } = shared;
  const [open, setOpen] = useState(false);
  const opener = useRef<HTMLButtonElement>(null);
  const command = "contract." + kind + "_propose";
  const blocker = proposeBlocker(detail, kind);
  if (blocker && viewOnly(detail)) return <p className="o03-blocked-note">{kp.viewOnly(l)}</p>;
  if (blocker) return <p className="o03-blocked-note"><StatusWord l={l} kind="blocked" />{kp.proposeBlocked(l, command, blocker)}</p>;
  return (
    <div className="o03-propose">
      <button ref={opener} type="button" className="live-secondary" aria-expanded={open} {...staleGuard(shared.stale)} onClick={() => setOpen(!open)}>
        {kp.command(l, command)}
      </button>
      {open && <ProposeForm kind={kind} current={current} {...shared} onClose={(done) => { setOpen(false); if (!done) requestAnimationFrame(() => opener.current?.focus()); }} />}
    </div>
  );
}

export function ProposeForm({ kind, current, onClose, ...shared }: Shared & { kind: ProposeKind; current: PolicyVersion | null; onClose: (done?: boolean) => void }) {
  const { l, detail, api, onDone, onReload, onDenied, onSignedOut } = shared;
  const contract = detail.contract.id;
  const command = "contract." + kind + "_propose";
  const revisions = detail.terms.map((t) => t.revision).filter((n): n is number => n !== null);
  const [change, setChange] = useState<ChangeValues>({ from: detail.today, revision: "", term_end: "", rationale: "" });
  const [policy, setPolicy] = useState<PolicyValues>(() => policyDefaults(current, detail.today));
  const [fromTouched, setFromTouched] = useState(false);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [summaryKey, setSummaryKey] = useState(0);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<{ text: string; alert: boolean } | null>(null);
  const messageRef = useRef<HTMLDivElement>(null);
  useEffect(() => { if (message) messageRef.current?.focus(); }, [message]);
  const id = (f: string) => "o03-p-" + kind + "-" + f;
  const values: Record<string, string> = kind === "change" ? change : policy;
  const set = (f: string, v: string) => {
    if (f === "from") setFromTouched(true);
    if (kind === "change") setChange({ ...change, [f]: v });
    else if (f === "billing_cycle") setPolicy(withCycle(policy, v, detail.today, fromTouched));
    else setPolicy({ ...policy, [f]: v });
    setErrors((e) => { const n = { ...e }; delete n[f]; return n; });
    setMessage(null);
  };
  const body = () => (kind === "change" ? changeBody(contract, change) : policyBody(contract, policy));

  const send = async (e: FormEvent) => {
    e.preventDefault();
    if (busy || shared.stale) return;
    const found: Record<string, string> = Object.fromEntries(Object.entries(kind === "change" ? changeProblems(change, detail.today, revisions) : policyProblems(policy, detail.today)).map(([f, c]) => [f, kp.problem(l, c)]));
    if (!values.rationale.trim()) found.rationale = k.form.rationaleMissing(l);
    else if (reasonTooLong(values.rationale)) found.rationale = k.form.rationaleLong(l);
    setErrors(found);
    if (Object.keys(found).length) { setSummaryKey((n) => n + 1); return; }
    setBusy(true);
    setMessage(null);
    const sent = body();
    const tried = pendingFor(command, contract, { ...sent, rationale: values.rationale }, detail.revision, attempt);
    try {
      await api.command(command as CommandId, contract, tried.expected, values.rationale, sent, { request: tried.request, key: tried.key });
      settle(command, contract, "ok");
      onDone(kp.proposed(l, kp.kind(l, kind)));
      onClose(true);
      await onReload();
    } catch (err) {
      const failure = err instanceof AdminError ? err.failure : "failed";
      const fields = err instanceof AdminError ? err.fields : [];
      const reaction = react(failure, fields);
      settle(command, contract, reaction);
      if (reaction === "field") { setErrors({ [fields[0] in values ? fields[0] : "from"]: k.form.checkValue(l) }); setSummaryKey((n) => n + 1); }
      else if (reaction === "reason") { setErrors({ rationale: k.form.rationaleLong(l) }); setSummaryKey((n) => n + 1); }
      else if (reaction === "hint" || reaction === "conflict") { setMessage({ text: k.form.stillBlocked(l), alert: false }); await onReload(); }
      else if (reaction === "denied") onDenied();
      else if (reaction === "signin") onSignedOut();
      else if (reaction === "wait") setMessage({ text: sc.limited(l, retryPhrase(l, err instanceof AdminError ? err.retryAfter || 60 : 60)), alert: true });
      else if (keepsAttempt(reaction)) setMessage({ text: k.form.pending(l, kp.command(l, command)), alert: true });
      else setMessage({ text: sc.failed(l), alert: true });
    } finally {
      setBusy(false);
    }
  };

  const problems: Problems = Object.entries(errors).map(([f, m]) => ({ field: id(f), message: m }));
  const err = (f: string) => (errors[f] ? <p className="service-field-error" id={id(f) + "-error"}><span className="visually-hidden">{sc.errorPrefix(l)} </span>{errors[f]}</p> : null);
  const described = (f: string, hint = "") => [hint, errors[f] ? id(f) + "-error" : ""].filter(Boolean).join(" ") || undefined;
  const choice = (f: string, legend: string, options: string[]) => (
    <fieldset className="live-roles" id={id(f)} tabIndex={-1} aria-describedby={described(f)}>
      <legend>{legend}</legend>
      {err(f)}
      {options.map((o) => <label key={o}><input type="radio" name={id(f)} value={o} checked={values[f] === o} onChange={() => set(f, o)} />{kp.policy(l, o)}</label>)}
    </fieldset>
  );
  return (
    <form className="o03-form live-step" noValidate onSubmit={(e) => void send(e)} aria-busy={busy || undefined}>
      {problems.length > 0 && <Summary locale={l} title={sc.check(l)} problems={problems} focusKey={summaryKey} />}
      {pendingNow(command, contract) && !message && <p className="live-note-rule" role="status">{k.form.pending(l, kp.command(l, command))}</p>}
      {message && <div ref={messageRef} tabIndex={-1} className={message.alert ? "live-error" : "live-note-rule"} role={message.alert ? "alert" : "status"}><p>{message.text}</p></div>}
      <p className="live-impact">{kp.proposeImpact(l)}</p>
      {kind === "change" && <p className="live-note">{kp.inForceToday(l, revisionText(detail.contract.lifecycle_revision) === "unknown" ? k.unknown(l) : revisionText(detail.contract.lifecycle_revision) === "na" ? k.notApplicable(l) : String(detail.contract.lifecycle_revision), detail.term_end ? day(l, detail.term_end) : "")}</p>}
      {kind === "policy" && choice("billing_cycle", kp.colCycle(l), cycles)}
      <div className="service-field">
        <label htmlFor={id("from")}>{kp.from(l)}</label>
        <p className="service-hint" id={id("from") + "-hint"}>{kind === "change" ? kp.changeFromHint(l, day(l, detail.today)) : kp.policyFromHint(l)}</p>
        {err("from")}
        <input id={id("from")} type="date" className="o03-date" value={values.from} aria-invalid={!!errors.from || undefined} aria-describedby={described("from", id("from") + "-hint")}
          onChange={(e) => set("from", e.target.value)} />
      </div>
      {kind === "change" && (
        <>
          <div className="service-field">
            <label htmlFor={id("revision")}>{kp.revision(l)}</label>
            <p className="service-hint" id={id("revision") + "-hint"}>{kp.revisionHint(l)}</p>
            {err("revision")}
            <select id={id("revision")} className="live-select" value={change.revision} aria-invalid={!!errors.revision || undefined} aria-describedby={described("revision", id("revision") + "-hint")}
              onChange={(e) => set("revision", e.target.value)}>
              <option value="">{kp.keepRevision(l)}</option>
              {revisions.map((n) => <option key={n} value={String(n)}>{k.termsRevision(l, String(n))}</option>)}
            </select>
          </div>
          <div className="service-field">
            <label htmlFor={id("term_end")}>{kp.termEnd(l)}</label>
            <p className="service-hint" id={id("term_end") + "-hint"}>{kp.termEndHint(l)}</p>
            {err("term_end")}
            <input id={id("term_end")} type="date" className="o03-date" value={change.term_end} aria-invalid={!!errors.term_end || undefined}
              aria-describedby={described("term_end", id("term_end") + "-hint")} onChange={(e) => set("term_end", e.target.value)} />
          </div>
        </>
      )}
      {kind === "policy" && (
        <>
          {choice("suspended", kp.colSuspended(l), suspendedRules)}
          {choice("remainder", kp.colRemainder(l), remainders)}
          <div className="service-field">
            <label htmlFor={id("grace_days")}>{kp.colGrace(l)}</label>
            <p className="service-hint" id={id("grace_days") + "-hint"}>{kp.graceHint(l)}</p>
            {err("grace_days")}
            <input id={id("grace_days")} inputMode="numeric" className="o03-date" dir="ltr" value={policy.grace_days} aria-invalid={!!errors.grace_days || undefined}
              aria-describedby={described("grace_days", id("grace_days") + "-hint")} onChange={(e) => set("grace_days", e.target.value)} />
          </div>
          <p className="live-note">{kp.dayBasis(l)}</p>
        </>
      )}
      <div className="service-field live-reason">
        <label htmlFor={id("rationale")}>{k.form.rationale(l)}</label>
        <p className="service-hint" id={id("rationale") + "-hint"}>{k.form.rationaleHint(l, utf8Bytes(values.rationale))}</p>
        {err("rationale")}
        <textarea id={id("rationale")} rows={3} value={values.rationale} aria-invalid={!!errors.rationale || undefined}
          aria-describedby={described("rationale", id("rationale") + "-hint")} onChange={(e) => set("rationale", e.target.value)} />
      </div>
      <div className="live-buttons">
        <button type="submit" className="live-primary" disabled={busy} {...staleGuard(shared.stale)}>{busy ? k.form.sending(l) : kp.command(l, command)}</button>
        <button type="button" className="service-button-link" disabled={busy} onClick={() => onClose()}>{k.form.cancel(l)}</button>
      </div>
    </form>
  );
}
