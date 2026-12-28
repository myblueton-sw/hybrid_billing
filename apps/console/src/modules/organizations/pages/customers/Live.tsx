import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { AdminError, type AdminClient, type OrgParty, type OrgProfile } from "../../../../service/admin";
import { useAdminClient } from "../../../../service/context";
import { Denied } from "../../../../shared/state-view/SignedOut";
import { o } from "../organizations/live-copy";
import { todayUTC } from "../organizations/live-model";
import { usePages, type Pager } from "../organizations/use-pages";
import { normalizeReads } from "../../../sources/pages/normalized-runs/api";
import "../../../identity/pages/users/live.css";
import "./customers.css";
import { k } from "./copy";
import { AttributeFormView, PartyFormView, ProfileFormView } from "./Forms";
import type { Shared } from "./form-frame";
import { PartyList, ProfileList } from "./Lists";
import { accountSuggestions, approvalsHref, canAddProfile, canAttribute, customerReads, planHref, type FormKind, type Suggestion } from "./model";
import { useSend } from "./send";
import { Button } from "../../../../shared/controls/Button";

export type Choices = { status: "loading" | "ready" | "error"; revision: string; parties: OrgParty[] };
export type Suggestions = { status: "loading" | "ready" | "failed"; rows: Suggestion[] };

const deniedRead = (e: unknown) => e instanceof AdminError && e.failure === "denied";

function useChoices(api: AdminClient, onDenied: () => void) {
  const [choices, setChoices] = useState<Choices>({ status: "loading", revision: "", parties: [] });
  const token = useRef(0);
  const load = useCallback(async () => {
    const mine = ++token.current;
    setChoices((c) => ({ ...c, status: c.revision ? c.status : "loading" }));
    try {
      const got = await api.organizations({ kind: "hierarchy", limit: 1 });
      if (mine === token.current) setChoices({ status: "ready", revision: got.revision, parties: got.parties });
    } catch (e) {
      if (mine !== token.current) return;
      if (deniedRead(e)) onDenied();
      setChoices({ status: "error", revision: "", parties: [] });
    }
  }, [api]);
  useEffect(() => { void load(); }, [load]);
  return { choices, load };
}

function useSuggestions(api: AdminClient, parties: OrgParty[], ready: boolean): Suggestions {
  const [runs, setRuns] = useState<{ status: Suggestions["status"]; rows: { scope: string; provider: string; period: string }[] }>({ status: "loading", rows: [] });
  useEffect(() => {
    let live = true;
    normalizeReads(api).runs(null, 0, 50).then(
      (got) => { if (live) setRuns({ status: "ready", rows: got.rows }); },
      () => { if (live) setRuns({ status: "failed", rows: [] }); },
    );
    return () => { live = false; };
  }, [api]);
  return useMemo(() => ({ status: runs.status === "ready" && !ready ? "loading" : runs.status, rows: accountSuggestions(runs.rows, parties) }), [runs, parties, ready]);
}

export type Said = { form: FormKind; text: string; plan: string } | null;

function Section({ id, active, title, lead, list, aside, status }: { active: boolean; id: string; title: string; lead: string; list: ReactNode; aside: ReactNode; status: ReactNode }) {
  return (
    <section id={id + "-panel"} hidden={!active} className="section-rule cust-section" aria-labelledby={id}>
      <h2 className="visually-hidden" id={id}>{title}</h2>
      <p className="cust-lead">{lead}</p>
      <div className="cust-split">
        <div className="cust-aside">
          <div className="service-status cust-said" role="status" aria-live="polite">{status}</div>
          {aside}
        </div>
        <div className="cust-list">{list}</div>
      </div>
    </section>
  );
}

export function CustomerSetup({ l, choices, parties, profiles, suggestions, shared, today, said, lang, onRetryChoices }: {
  l: Locale; choices: Choices; parties: Pager<OrgParty>; profiles: Pager<OrgProfile>; suggestions: Suggestions; shared: Shared; today: string;
  said: Said; lang: string; onRetryChoices: () => void;
}) {
  const [step, setStep] = useState(said?.form === "attribute" ? 3 : said?.form === "profile" ? 2 : 1);
  const titles = [k.partiesTitle(l), k.profilesTitle(l), k.attributeTitle(l)];
  const known = choices.parties;
  const ready = choices.status === "ready";
  const gated = (possible: boolean, form: ReactNode, needs: string): ReactNode => (!ready ? null : possible ? form : <p className="live-empty cust-needs">{needs}</p>);
  const status = (form: FormKind): ReactNode => said && said.form === form && (
    <>
      <p>{said.text}</p>
      {said.plan && <p><a href={planHref(said.plan, lang)}>{k.openPlan(l)}</a> <bdi dir="ltr" className="cell-id">{said.plan}</bdi></p>}
    </>
  );
  const steps = (
    <div className="panel">
      <h3>{k.stepsTitle(l)}</h3>
      <ol className="cust-steps">{k.steps(l).map((step) => <li key={step}>{step}</li>)}</ol>
    </div>
  );
  return (
    <div className="cust-live" data-layout="containers">
      <div className="cust-intro">
        <h2 className="visually-hidden">{k.title(l)}</h2>
        <p className="visually-hidden">{k.lead(l)}</p>
        <p>{k.rights(l)}</p>
      </div>
      <div className="cust-selector" role="group" aria-label={k.title(l)}>
        {titles.map((title, index) => (
          <Button key={index} variant="ghost" aria-controls={`cust-step-${index + 1}-panel`}
            aria-pressed={step === index + 1} onClick={() => setStep(index + 1)}
            blocked={!!shared.busy} reasonId="cust-pending">{title}</Button>
        ))}
      </div>
      {shared.busy && <p role="status" id="cust-pending">{shared.busy === "attribute" ? k.proposing(l) : k.adding(l)}</p>}
      {choices.status === "loading" && <p className="live-meta cust-choices-state" role="status">{k.loadingChoices(l)}</p>}
      {choices.status === "error" && (
        <div className="live-error cust-choices-state" role="alert">
          <p>{k.choicesFailed(l)}</p>
          <Button type="button" onClick={onRetryChoices}>{o.tryAgain(l)}</Button>
        </div>
      )}
      <Section active={step === 1} id="cust-step-1" title={k.partiesTitle(l)} lead={k.partiesLead(l)} list={<PartyList l={l} pager={parties} parties={known} />} status={status("party")}
        aside={gated(true, <PartyFormView s={shared} parties={known} />, "")} />
      <Section active={step === 2} id="cust-step-2" title={k.profilesTitle(l)} lead={k.profilesLead(l)} list={<ProfileList l={l} pager={profiles} parties={known} />} status={status("profile")}
        aside={gated(canAddProfile(known), <ProfileFormView s={shared} parties={known} />, k.profileNeeds(l))} />
      <Section active={step === 3} id="cust-step-3" title={k.attributeTitle(l)} lead={k.attributeLead(l)} list={steps}
        status={<>{status("attribute")}<p><a href={approvalsHref(lang)}>{k.openApprovals(l)}</a></p></>}
        aside={gated(canAttribute(known), <AttributeFormView s={shared} parties={known} today={today} suggestions={suggestions} />, k.attributeNeeds(l))} />
    </div>
  );
}

export default function LiveCustomers({ locale: l, params, onSignOut }: { locale: Locale; params: URLSearchParams; onSignOut: () => void }) {
  const api = useAdminClient();
  const [denied, setDenied] = useState(false);
  const [turn, setTurn] = useState(0);
  const [said, setSaid] = useState<Said>(null);
  const { choices, load } = useChoices(api, () => setDenied(true));
  const revision = useRef("");
  revision.current = choices.revision;
  const { busy, send } = useSend(api, l, () => revision.current);
  const reads = useMemo(() => customerReads(api), [api]);
  const onError = (e: unknown) => { if (deniedRead(e)) { setDenied(true); return true; } return false; };
  const parties = usePages<OrgParty>(`p|${turn}`, reads.parties, onError);
  const profiles = usePages<OrgProfile>(`f|${turn}`, reads.profiles, onError);
  const suggestions = useSuggestions(api, choices.parties, choices.status === "ready");
  const today = todayUTC(new Date());
  const reload = () => { setTurn((n) => n + 1); void load(); };
  const shared: Shared = { l, busy, send, onReload: reload, onSignOut, onSaid: (form, text, plan = "") => setSaid({ form, text, plan }) };
  if (denied) {
    return <div className="live-users"><Denied l={l} id="cust-denied" target={k.title(l)} wholePage onRecheck={() => { setDenied(false); reload(); }} /></div>;
  }
  return (
    <CustomerSetup l={l} choices={choices} parties={parties} profiles={profiles} suggestions={suggestions} shared={shared} today={today}
      said={said} lang={params.get("lang") ?? ""} onRetryChoices={() => void load()} />
  );
}
