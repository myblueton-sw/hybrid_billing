import { useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { AdminError, attempt, type AdminClient, type CommandId, type OrgParty, type OrgProfile } from "../../../../service/admin";
import { Summary, type Problems } from "../../../../service/Service";
import { c as sc } from "../../../../service/copy";
import { StatusWord } from "../../../../shared/state-view/StatusWord";
import { Button } from "../../../../shared/controls/Button";
import { k } from "./live-copy";
import { day, nameOf } from "./live-format";
import { keepsAttempt, pendingFor, pendingNow, react, settle, utf8Bytes } from "./live-model";
import { ks } from "./start-copy";
import {
  chargeableProfiles, componentKinds, continuations, legalEntityParties, partiesCheck, payers, profileOf, refusalOf, rememberTerms, startBody, startCommand,
  startCycles, startDefaults, startProblems, termsBody, termsCommand, termsDefaults, termsProblems, termsRationaleProblem, transactionPaths, withProfile, maxComponents,
  type ComponentRow, type KnownTerms, type Payer, type StartValues, type TermsValues,
} from "./start-model";

export type FormShared = {
  l: Locale;
  api: AdminClient;
  scope: string;
  contract: string;
  revision: string;
  today: string;
  parties: OrgParty[];
  profiles: OrgProfile[];
  onDone: (text: string) => void;
  onClose: (done: boolean) => void;
  onReload: () => Promise<void>;
  onSignedOut: () => void;
};

type Message = { text: string; alert: boolean } | null;

function useSender(shared: FormShared, command: string) {
  const { l, api, contract, revision, onReload, onSignedOut } = shared;
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<Message>(null);
  const messageRef = useRef<HTMLDivElement>(null);
  useEffect(() => { if (message) messageRef.current?.focus(); }, [message]);
  const send = async (body: Record<string, string>, rationale: string, onField: (fields: string[]) => void): Promise<boolean> => {
    setBusy(true);
    setMessage(null);
    const tried = pendingFor(command, contract, { ...body, rationale }, revision, attempt);
    try {
      await api.command(command as CommandId, "contracts", tried.expected, rationale, body, { request: tried.request, key: tried.key });
      settle(command, contract, "ok");
      return true;
    } catch (err) {
      const failure = err instanceof AdminError ? err.failure : "failed";
      const fields = err instanceof AdminError ? err.fields : [];
      settle(command, contract, react(failure, fields));
      const refusal = refusalOf(command, failure, fields);
      if (refusal === "signin") onSignedOut();
      else if (refusal === "field") onField(fields);
      if (refusal === "changed" || refusal === "already" || refusal === "terms_pending") await onReload();
      if (refusal !== "signin") setMessage({ text: ks.refusal(l, refusal), alert: refusal === "failed" || refusal === "retry" || refusal === "limited" });
      return false;
    } finally {
      setBusy(false);
    }
  };
  const banner = (
    <>
      {pendingNow(command, contract) && !message && <p className="live-note-rule" role="status">{ks.refusal(l, "retry")}</p>}
      {message && <div ref={messageRef} tabIndex={-1} className={message.alert ? "live-error" : "live-note-rule"} role={message.alert ? "alert" : "status"}><p>{message.text}</p></div>}
    </>
  );
  return { busy, send, banner, clear: () => setMessage(null) };
}

function fieldKit(l: Locale, prefix: string, errors: Record<string, string>) {
  const id = (f: string) => prefix + f;
  const err = (f: string) => (errors[f] ? <p className="service-field-error" id={id(f) + "-error"}><span className="visually-hidden">{sc.errorPrefix(l)} </span>{errors[f]}</p> : null);
  const described = (f: string, hint = "") => [hint, errors[f] ? id(f) + "-error" : ""].filter(Boolean).join(" ") || undefined;
  const field = (f: string, label: string, hint: string, control: (aria: { id: string; "aria-invalid"?: true; "aria-describedby"?: string }) => ReactNode) => (
    <div className="service-field">
      <label htmlFor={id(f)}>{label}</label>
      {hint && <p className="service-hint" id={id(f) + "-hint"}>{hint}</p>}
      {err(f)}
      {control({ id: id(f), "aria-invalid": errors[f] ? true : undefined, "aria-describedby": described(f, hint ? id(f) + "-hint" : "") })}
    </div>
  );
  return { id, err, described, field };
}

function PartiesLine({ l, check, customer, seller, profile, parties }: { l: Locale; check: string; customer: string; seller: string; profile: OrgProfile | undefined; parties: OrgParty[] }) {
  const named = (id: string) => nameOf(id, parties);
  if (check === "match") return <p className="live-note" role="status">{ks.match(l, named(customer), named(seller))}</p>;
  return <p className="live-note-rule" role="status"><StatusWord l={l} kind="blocked" />{ks.mismatch(l, check, named(profile?.buyer ?? ""), named(profile?.issuer ?? ""))}</p>;
}

function Reason({ l, kit, value, onChange }: { l: Locale; kit: ReturnType<typeof fieldKit>; value: string; onChange: (v: string) => void }) {
  return (
    <div className="service-field live-reason">
      <label htmlFor={kit.id("rationale")}>{ks.reason(l)}</label>
      <p className="service-hint" id={kit.id("rationale") + "-hint"}>{ks.reasonHint(l, utf8Bytes(value))}</p>
      {kit.err("rationale")}
      <textarea id={kit.id("rationale")} rows={3} value={value} aria-invalid={kit.err("rationale") ? true : undefined}
        aria-describedby={kit.described("rationale", kit.id("rationale") + "-hint")} onChange={(e) => onChange(e.target.value)} />
    </div>
  );
}

function ProfileSelect({ l, kit, value, profiles, parties, onChange }: { l: Locale; kit: ReturnType<typeof fieldKit>; value: string; profiles: OrgProfile[]; parties: OrgParty[]; onChange: (id: string) => void }) {
  const usable = chargeableProfiles(profiles);
  if (usable.length === 0) return <p className="live-note-rule"><StatusWord l={l} kind="blocked" />{ks.noProfiles(l)}</p>;
  return kit.field("profile", ks.profile(l), ks.profileHint(l), (aria) => (
    <select {...aria} className="live-select" value={value} onChange={(e) => onChange(e.target.value)}>
      <option value="">{ks.chooseProfile(l)}</option>
      {usable.map((p) => <option key={p.id} value={p.id}>{(p.name || p.id) + " · " + ks.buyerIssuer(l, nameOf(p.buyer, parties), nameOf(p.issuer, parties))}</option>)}
    </select>
  ));
}

export function TermsForm(shared: FormShared) {
  const { l, contract, parties, profiles, onDone, onClose, onReload, scope } = shared;
  const [v, setV] = useState<TermsValues>(() => termsDefaults(undefined));
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [summaryKey, setSummaryKey] = useState(0);
  const sender = useSender(shared, termsCommand);
  const kit = fieldKit(l, "o03-nt-", errors);
  const entities = legalEntityParties(parties);
  const profile = profileOf(profiles, v.profile);
  const check = partiesCheck(profile, v.customer, v.seller);
  const change = (next: TermsValues, ...touched: string[]) => {
    setV(next);
    setErrors((e) => { const n = { ...e }; for (const f of [...touched, "parties"]) delete n[f]; return n; });
    sender.clear();
  };
  const row = (i: number, patch: Partial<ComponentRow>) => change({ ...v, components: v.components.map((r, j) => (j === i ? { ...r, ...patch } : r)) }, "component_" + i, "components");

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (sender.busy) return;
    const found = Object.fromEntries(Object.entries(termsProblems(v, profiles)).map(([f, c]) => [f, f === "parties" ? ks.mismatch(l, c, nameOf(profile?.buyer ?? "", parties), nameOf(profile?.issuer ?? "", parties)) : ks.problem(l, c)]));
    const reason = termsRationaleProblem(v);
    if (reason) found.rationale = ks.problem(l, reason);
    setErrors(found);
    if (Object.keys(found).length) { setSummaryKey((n) => n + 1); return; }
    const ok = await sender.send(termsBody(contract, v), v.rationale, (fields) => {
      setErrors(Object.fromEntries(fields.map((f) => [f === "components" ? "components" : f, ks.problem(l, "fallback")])));
      setSummaryKey((n) => n + 1);
    });
    if (!ok) return;
    rememberTerms(scope, contract, v);
    onDone(ks.termsProposed(l));
    onClose(true);
    await onReload();
  };

  const target = (f: string) => (f.startsWith("component_") ? kit.id(f + "-id") : f === "parties" ? kit.id("customer") : kit.id(f));
  const problems: Problems = Object.entries(errors).map(([f, m]) => ({ field: target(f), message: m }));
  const party = (f: "customer" | "seller", label: string) => kit.field(f, label, "", (aria) => (
    <select {...aria} className="live-select" value={v[f]} onChange={(e) => change({ ...v, [f]: e.target.value }, f)}>
      <option value="">{ks.choose(l)}</option>
      {entities.map((p) => <option key={p.id} value={p.id}>{p.name ? p.name + " (" + p.id + ")" : p.id}</option>)}
    </select>
  ));
  return (
    <form className="o03-form live-step o03-start-form" noValidate onSubmit={(e) => void submit(e)} aria-busy={sender.busy || undefined} aria-labelledby="o03-nt-title">
      <h4 id="o03-nt-title">{ks.proposeTerms(l)}</h4>
      {problems.length > 0 && <Summary locale={l} title={sc.check(l)} problems={problems} focusKey={summaryKey} />}
      {sender.banner}
      <ProfileSelect l={l} kit={kit} value={v.profile} profiles={profiles} parties={parties} onChange={(id) => change(withProfile(v, profileOf(profiles, id)), "profile", "customer", "seller")} />
      <div className="o03-start-pair">
        {party("customer", ks.customer(l))}
        {party("seller", ks.seller(l))}
      </div>
      {v.profile && <PartiesLine l={l} check={check} customer={v.customer} seller={v.seller} profile={profile} parties={parties} />}
      {kit.field("path", ks.path(l), "", (aria) => (
        <select {...aria} className="live-select" value={v.path} onChange={(e) => change({ ...v, path: e.target.value }, "path")}>
          {transactionPaths.map((p) => <option key={p} value={p}>{k.path(l, p)}</option>)}
        </select>
      ))}
      {kit.field("provider_ref", ks.providerRef(l), ks.providerRefHint(l), (aria) => (
        <input {...aria} className="o03-id" dir="ltr" autoComplete="off" value={v.provider_ref} onChange={(e) => change({ ...v, provider_ref: e.target.value }, "provider_ref")} />
      ))}
      <Components l={l} v={v} errors={errors} kit={kit} onRow={row}
        onAdd={() => change({ ...v, components: [...v.components, { id: "", kind: "provider_charge", payer: "seller", billable: true }] }, "components")}
        onRemove={(i) => change({ ...v, components: v.components.filter((_, j) => j !== i) }, "components", "component_" + i)} />
      <Reason l={l} kit={kit} value={v.rationale} onChange={(text) => change({ ...v, rationale: text }, "rationale")} />
      <p className="live-impact">{ks.fourEyes(l)}</p>
      <div className="live-buttons">
        <Button type="submit" variant="primary" blocked={sender.busy}>{sender.busy ? ks.sending(l) : ks.proposeTerms(l)}</Button>
        <Button type="button" blocked={sender.busy} onClick={() => onClose(false)}>{ks.cancel(l)}</Button>
      </div>
    </form>
  );
}

function Components({ l, v, errors, kit, onRow, onAdd, onRemove }: {
  l: Locale; v: TermsValues; errors: Record<string, string>; kit: ReturnType<typeof fieldKit>; onRow: (i: number, patch: Partial<ComponentRow>) => void; onAdd: () => void; onRemove: (i: number) => void;
}) {
  return (
    <fieldset className="o03-components" id={kit.id("components")} tabIndex={-1} aria-describedby={kit.described("components", kit.id("components") + "-hint")}>
      <legend>{ks.components(l)}</legend>
      <p className="service-hint" id={kit.id("components") + "-hint"}>{ks.componentsHint(l)}</p>
      {kit.err("components")}
      <div className="live-table">
        <table className="o03-fixed">
          <colgroup><col className="o03-c28" /><col className="o03-c24" /><col className="o03-c20" /><col className="o03-c16" /><col className="o03-c12" /></colgroup>
          <thead>
            <tr><th scope="col">{ks.componentId(l)}</th><th scope="col">{ks.componentKind(l)}</th><th scope="col">{ks.payer(l)}</th><th scope="col">{ks.billable(l)}</th><th scope="col"><span className="visually-hidden">{ks.removeComponent(l, "")}</span></th></tr>
          </thead>
          <tbody>
            {v.components.map((r, i) => {
              const f = "component_" + i;
              const service = r.kind === "seller_service";
              return (
                <tr key={i}>
                  <td data-label={ks.componentId(l)}>
                    {errors[f] && <p className="service-field-error" id={kit.id(f) + "-error"}><span className="visually-hidden">{sc.errorPrefix(l)} </span>{errors[f]}</p>}
                    <input id={kit.id(f + "-id")} className="o03-id" dir="ltr" autoComplete="off" aria-label={ks.componentId(l) + " " + (i + 1)} value={r.id}
                      aria-invalid={errors[f] ? true : undefined} aria-describedby={errors[f] ? kit.id(f) + "-error" : undefined} onChange={(e) => onRow(i, { id: e.target.value })} />
                  </td>
                  <td data-label={ks.componentKind(l)}>
                    <select className="live-select" aria-label={ks.componentKind(l) + " " + (i + 1)} value={r.kind} onChange={(e) => onRow(i, { kind: e.target.value })}>
                      {componentKinds.map((kind) => <option key={kind} value={kind}>{k.component(l, kind)}</option>)}
                    </select>
                  </td>
                  <td data-label={ks.payer(l)}>
                    {service ? ks.notApplicable(l) : (
                      <select className="live-select" aria-label={ks.payer(l) + " " + (i + 1)} value={r.payer} onChange={(e) => onRow(i, { payer: e.target.value as Payer })}>
                        {payers.map((p) => <option key={p} value={p}>{ks.payerName(l, p)}</option>)}
                      </select>
                    )}
                  </td>
                  <td data-label={ks.billable(l)}>
                    {service ? k.yes(l) : (
                      <label className="o03-check"><input type="checkbox" checked={r.billable} onChange={(e) => onRow(i, { billable: e.target.checked })} />{ks.billable(l)}</label>
                    )}
                  </td>
                  <td>
                    <Button type="button" size="compact" variant="ghost" aria-label={ks.removeComponent(l, r.id)} blocked={v.components.length === 1} onClick={() => onRemove(i)}>{ks.remove(l)}</Button>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      <Button type="button" size="compact" blocked={v.components.length >= maxComponents} onClick={onAdd}>{ks.addComponent(l)}</Button>
    </fieldset>
  );
}

export function StartForm({ known, ...shared }: FormShared & { known: KnownTerms | null; preferred: string }) {
  const { l, contract, today, parties, profiles, onDone, onClose, onReload } = shared;
  const initial = shared.preferred || (known ? chargeableProfiles(profiles).find((p) => p.buyer === known.customer && p.issuer === known.seller)?.id ?? "" : "");
  const [v, setV] = useState<StartValues>(() => startDefaults(today, initial));
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [summaryKey, setSummaryKey] = useState(0);
  const sender = useSender(shared, startCommand);
  const kit = fieldKit(l, "o03-ns-", errors);
  const profile = profileOf(profiles, v.profile);
  const named = (id: string) => nameOf(id, parties);
  const set = <F extends keyof StartValues>(f: F, value: StartValues[F]) => {
    setV({ ...v, [f]: value, ...(f === "profile" ? { confirmed: false } : {}) });
    setErrors((e) => { const n = { ...e }; delete n[f]; delete n.parties; if (f === "profile") delete n.confirmed; return n; });
    sender.clear();
  };

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (sender.busy) return;
    const raw = startProblems(v, today, profiles, known);
    const found = Object.fromEntries(Object.entries(raw).map(([f, c]) => [f, f === "parties" ? ks.mismatch(l, c, named(profile?.buyer ?? ""), named(profile?.issuer ?? "")) : ks.problem(l, c)]));
    setErrors(found);
    if (Object.keys(found).length) { setSummaryKey((n) => n + 1); return; }
    const ok = await sender.send(startBody(contract, v), v.rationale, (fields) => {
      setErrors(Object.fromEntries(fields.map((f) => [f in v ? f : "name", ks.problem(l, "fallback")])));
      setSummaryKey((n) => n + 1);
    });
    if (!ok) return;
    onDone(ks.startProposed(l));
    onClose(true);
    await onReload();
  };

  const target = (f: string) => (f === "parties" ? kit.id("profile") : kit.id(f));
  const problems: Problems = Object.entries(errors).map(([f, m]) => ({ field: target(f), message: m }));
  const check = known ? partiesCheck(profile, known.customer, known.seller) : partiesCheck(profile, profile?.buyer ?? "", profile?.issuer ?? "");
  return (
    <form className="o03-form live-step o03-start-form" noValidate onSubmit={(e) => void submit(e)} aria-busy={sender.busy || undefined} aria-labelledby="o03-ns-title">
      <h4 id="o03-ns-title">{ks.proposeStart(l)}</h4>
      {problems.length > 0 && <Summary locale={l} title={sc.check(l)} problems={problems} focusKey={summaryKey} />}
      {sender.banner}
      {kit.field("name", ks.name(l), ks.nameHint(l), (aria) => (
        <input {...aria} className="o03-id o03-name" autoComplete="off" value={v.name} onChange={(e) => set("name", e.target.value)} />
      ))}
      <ProfileSelect l={l} kit={kit} value={v.profile} profiles={profiles} parties={parties} onChange={(id) => set("profile", id)} />
      <section className="o03-start-check" aria-labelledby="o03-ns-check">
        <h5 id="o03-ns-check">{ks.checkTitle(l)}</h5>
        {known ? <p className="live-note">{ks.known(l, named(known.customer), named(known.seller), known.source)}</p> : <p className="live-note">{ks.unknownTerms(l)}</p>}
        {v.profile && (known || check !== "match") && <PartiesLine l={l} check={check} customer={known?.customer ?? ""} seller={known?.seller ?? ""} profile={profile} parties={parties} />}
        {v.profile && !known && check === "match" && profile && (
          <div className="service-field">
            {kit.err("confirmed")}
            <label className="o03-check" htmlFor={kit.id("confirmed")}>
              <input id={kit.id("confirmed")} type="checkbox" checked={v.confirmed} aria-invalid={errors.confirmed ? true : undefined} aria-describedby={kit.described("confirmed")}
                onChange={(e) => set("confirmed", e.target.checked)} />
              {ks.confirmParties(l, named(profile.buyer), named(profile.issuer))}
            </label>
          </div>
        )}
      </section>
      <div className="o03-start-pair">
        {kit.field("from", ks.from(l), ks.fromHint(l) + (today ? " · " + day(l, today) : ""), (aria) => (
          <input {...aria} type="date" className="o03-date" min={today || undefined} value={v.from} onChange={(e) => set("from", e.target.value)} />
        ))}
        {kit.field("billing_cycle", ks.cycle(l), "", (aria) => (
          <select {...aria} className="live-select" value={v.billing_cycle} onChange={(e) => set("billing_cycle", e.target.value)}>
            {startCycles.map((c) => <option key={c} value={c}>{ks.cycleName(l, c)}</option>)}
          </select>
        ))}
      </div>
      <div className="o03-start-pair">
        {kit.field("continuation", ks.continuation(l), "", (aria) => (
          <select {...aria} className="live-select" value={v.continuation} onChange={(e) => set("continuation", e.target.value)}>
            {continuations.map((c) => <option key={c} value={c}>{ks.continuationName(l, c)}</option>)}
          </select>
        ))}
        {v.continuation === "fixed_term" && kit.field("term_end", ks.termEnd(l), ks.termEndHint(l), (aria) => (
          <input {...aria} type="date" className="o03-date" min={v.from || undefined} value={v.term_end} onChange={(e) => set("term_end", e.target.value)} />
        ))}
      </div>
      <Reason l={l} kit={kit} value={v.rationale} onChange={(text) => set("rationale", text)} />
      <p className="live-impact">{ks.fourEyes(l)}</p>
      <div className="live-buttons">
        <Button type="submit" variant="primary" blocked={sender.busy}>{sender.busy ? ks.sending(l) : ks.proposeStart(l)}</Button>
        <Button type="button" blocked={sender.busy} onClick={() => onClose(false)}>{ks.cancel(l)}</Button>
      </div>
    </form>
  );
}
