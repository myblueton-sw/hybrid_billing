import type { OrgParty } from "../../../../service/admin";
import { o } from "../organizations/live-copy";
import { k } from "./copy";
import { Choices, DateField, PartySelect, TextField } from "./fields";
import { FormFrame, messages, useFormState, type Shared } from "./form-frame";
import {
  buyerChoices, checkAttribute, checkParty, checkProfile, emptyAttribute, emptyParty, emptyProfile, issuerChoices, legalEntities, partyValues, payerChoices,
  profileValues, suggestId, type AttributeForm, type Outcome, type PartyForm, type ProfileForm, type Suggestion,
} from "./model";

const named = <F extends { name: string; id: string; idEdited: boolean }>(next: F): F => (next.idEdited ? next : { ...next, id: suggestId(next.name) });
const fieldOf = (prefix: string, radios: string[]) => (f: string) => (radios.includes(f) ? `${prefix}-${f}-0` : `${prefix}-${f}`);

function useOutcome<F extends { reason: string }>(s: Shared, state: ReturnType<typeof useFormState<F>>) {
  return (outcome: Outcome) => {
    state.fail(messages(s.l, outcome.errors, state.form.reason), outcome.notice);
    if (outcome.reload) s.onReload();
  };
}

export function PartyFormView({ s, parties }: { s: Shared; parties: OrgParty[] }) {
  const { l } = s;
  const state = useFormState<PartyForm>(emptyParty);
  const { form: f, errors: e, edit } = state;
  const failed = useOutcome(s, state);
  const submit = async () => {
    const found = messages(l, checkParty(f, parties), f.reason);
    if (Object.keys(found).length) { state.fail(found, null); return; }
    const sent = await s.send("party", "organization.party_create", "organizations", f.reason, partyValues(f));
    if (!sent) return;
    if (!sent.ok) { failed(sent.outcome); return; }
    state.reset(emptyParty);
    s.onReload();
    s.onSaid("party", k.addedParty(l, f.name));
  };
  const id = "cust-party";
  return (
    <FormFrame l={l} id={id} title={k.addParty(l)} order={["kind", "parent", "name", "id", "reason"]} fieldId={fieldOf(id, ["kind"])} state={state}
      busy={s.busy === "party"} idle={k.submitParty(l)} working={k.adding(l)} onSubmit={() => void submit()} onSignOut={s.onSignOut}>
      <Choices l={l} id={`${id}-kind`} legend={k.kind(l)} value={f.kind} error={e.kind} onChange={(kind) => edit({ kind, parent: "" })}
        options={[{ value: "legal_entity", label: o.legalEntity(l), hint: k.kindEntityHint(l) }, { value: "internal_unit", label: o.internalUnit(l), hint: k.kindUnitHint(l) }]} />
      {f.kind === "internal_unit" && (
        <PartySelect l={l} id={`${id}-parent`} label={k.parent(l)} hint={k.parentHint(l)} error={e.parent} value={f.parent} options={legalEntities(parties)} onChange={(parent) => edit({ parent })} />
      )}
      <TextField l={l} id={`${id}-name`} label={k.name(l)} hint={k.nameHint(l)} error={e.name} value={f.name} onChange={(name) => edit({ name }, named)} />
      <TextField l={l} id={`${id}-id`} label={k.id(l)} hint={k.idHint(l)} error={e.id} value={f.id} ltr onChange={(v) => edit({ id: v, idEdited: v !== "" })} />
    </FormFrame>
  );
}

export function ProfileFormView({ s, parties }: { s: Shared; parties: OrgParty[] }) {
  const { l } = s;
  const state = useFormState<ProfileForm>(emptyProfile);
  const { form: f, errors: e, edit } = state;
  const failed = useOutcome(s, state);
  const external = f.path !== "internal_chargeback";
  const submit = async () => {
    const found = messages(l, checkProfile(f, parties), f.reason);
    if (Object.keys(found).length) { state.fail(found, null); return; }
    const sent = await s.send("profile", "organization.billing_profile_create", "organizations", f.reason, profileValues(f));
    if (!sent) return;
    if (!sent.ok) { failed(sent.outcome); return; }
    state.reset(emptyProfile);
    s.onReload();
    s.onSaid("profile", k.addedProfile(l, f.name));
  };
  const id = "cust-profile";
  const chooseBuyer = (buyer: string) => edit({ buyer, ...(external && !f.payer && buyer ? { payer: buyer } : {}) });
  return (
    <FormFrame l={l} id={id} title={k.addProfile(l)} order={["path", "issuer", "buyer", "payer", "recipient", "currency", "name", "id", "reason"]} fieldId={fieldOf(id, ["path"])} state={state}
      busy={s.busy === "profile"} idle={k.submitProfile(l)} working={k.adding(l)} onSubmit={() => void submit()} onSignOut={s.onSignOut}>
      <Choices l={l} id={`${id}-path`} legend={k.path(l)} value={f.path} error={e.path} onChange={(path) => edit({ path, issuer: "", buyer: "", payer: "", recipient: "" })}
        options={[{ value: "external_invoice", label: o.external(l), hint: k.externalHint(l) }, { value: "internal_chargeback", label: o.chargeback(l), hint: k.chargebackHint(l) }]} />
      {f.path && (
        <>
          <PartySelect l={l} id={`${id}-issuer`} label={o.issuer(l)} hint={k.issuerHint(l)} error={e.issuer} value={f.issuer} options={issuerChoices(f.path, parties)}
            onChange={(issuer) => edit({ issuer, buyer: f.buyer === issuer ? "" : f.buyer, payer: f.payer === issuer ? "" : f.payer, recipient: f.recipient === issuer ? "" : f.recipient })} />
          <PartySelect l={l} id={`${id}-buyer`} label={o.buyer(l)} hint={k.buyerHint(l)} error={e.buyer} value={f.buyer} options={buyerChoices(f.path, f.issuer, parties)} onChange={chooseBuyer} />
          {external && (
            <>
              <PartySelect l={l} id={`${id}-payer`} label={o.payer(l)} hint={k.payerHint(l)} error={e.payer} value={f.payer} options={payerChoices(f.issuer, parties)} onChange={(payer) => edit({ payer })} />
              <PartySelect l={l} id={`${id}-recipient`} label={k.recipientOptional(l)} hint={k.recipientHint(l)} error={e.recipient} value={f.recipient} options={payerChoices(f.issuer, parties)}
                emptyText={k.noRecipient(l)} onChange={(recipient) => edit({ recipient })} />
            </>
          )}
        </>
      )}
      <TextField l={l} id={`${id}-currency`} label={k.currency(l)} hint={k.currencyHint(l)} error={e.currency} value={f.currency} ltr upper onChange={(currency) => edit({ currency })} />
      <TextField l={l} id={`${id}-name`} label={k.name(l)} hint={k.nameHint(l)} error={e.name} value={f.name} onChange={(name) => edit({ name }, named)} />
      <TextField l={l} id={`${id}-id`} label={k.id(l)} hint={k.idHint(l)} error={e.id} value={f.id} ltr onChange={(v) => edit({ id: v, idEdited: v !== "" })} />
    </FormFrame>
  );
}

export function AttributeFormView({ s, parties, today, suggestions }: {
  s: Shared; parties: OrgParty[]; today: string; suggestions: { status: "loading" | "ready" | "failed"; rows: Suggestion[] };
}) {
  const { l } = s;
  const state = useFormState<AttributeForm>(emptyAttribute(today));
  const { form: f, errors: e, edit } = state;
  const failed = useOutcome(s, state);
  const submit = async () => {
    const found = messages(l, checkAttribute(f, parties, today), f.reason);
    if (Object.keys(found).length) { state.fail(found, null); return; }
    const sent = await s.send("attribute", "relationship.attribute_account", "relationships", f.reason, { member: f.member.trim(), target: f.target, from: f.from });
    if (!sent) return;
    if (!sent.ok) { failed(sent.outcome); return; }
    state.reset(emptyAttribute(today));
    const plan = sent.out.fields.plan ?? "";
    s.onSaid("attribute", k.proposed(l, plan), plan);
  };
  const id = "cust-attr";
  return (
    <FormFrame l={l} id={id} title={k.proposeTitle(l)} order={["member", "target", "from", "reason"]} fieldId={fieldOf(id, [])} state={state}
      busy={s.busy === "attribute"} idle={k.submitAttribute(l)} working={k.proposing(l)} onSubmit={() => void submit()} onSignOut={s.onSignOut}>
      <AccountSuggestions s={s} suggestions={suggestions} value={f.member} onPick={(member) => edit({ member })} />
      <TextField l={l} id={`${id}-member`} label={k.account(l)} hint={k.accountHint(l)} error={e.member} value={f.member} ltr onChange={(member) => edit({ member })} />
      <PartySelect l={l} id={`${id}-target`} label={k.customer(l)} hint={k.customerHint(l)} error={e.target} value={f.target} options={legalEntities(parties)} onChange={(target) => edit({ target })} />
      <DateField l={l} id={`${id}-from`} label={k.from(l)} hint={k.fromHint(l)} error={e.from} value={f.from} min={today} onChange={(from) => edit({ from })} />
    </FormFrame>
  );
}

function AccountSuggestions({ s, suggestions, value, onPick }: { s: Shared; suggestions: { status: string; rows: Suggestion[] }; value: string; onPick: (v: string) => void }) {
  const { l } = s;
  if (suggestions.status === "loading") return <p className="live-meta" role="status">{k.loadingChoices(l)}</p>;
  if (suggestions.status === "failed") return <p className="live-note">{k.suggestionsFailed(l)}</p>;
  if (suggestions.rows.length === 0) return <p className="live-note">{k.suggestionsNone(l)}</p>;
  const id = "cust-attr-suggest";
  const picked = suggestions.rows.some((r) => r.scope === value) ? value : "";
  return (
    <div className="service-field">
      <label htmlFor={id}>{k.suggestions(l)}</label>
      <p className="service-hint" id={id + "-hint"}>{k.suggestionsHint(l)}</p>
      <select id={id} className="live-select" dir="ltr" value={picked} aria-describedby={id + "-hint"} onChange={(e) => { if (e.target.value) onPick(e.target.value); }}>
        <option value="">{k.chooseAccount(l)}</option>
        {suggestions.rows.map((r) => <option key={r.scope} value={r.scope}>{`${r.scope} · ${r.provider} · ${r.period}`}</option>)}
      </select>
    </div>
  );
}
