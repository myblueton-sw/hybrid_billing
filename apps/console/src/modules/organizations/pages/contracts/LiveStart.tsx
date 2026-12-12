import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import type { Locale } from "../../../../shared/types";
import { AdminError, type AdminClient, type OrgParty, type OrgProfile } from "../../../../service/admin";
import type { Session } from "../../../../service/api";
import { c as sc } from "../../../../service/copy";
import { StatusWord } from "../../../../shared/state-view/StatusWord";
import { Button } from "../../../../shared/controls/Button";
import { idProblem } from "./live-model";
import { Proposals } from "./LiveProposals";
import { ks } from "./start-copy";
import { knownTerms, proposalsPath, recalled, startOffer, termsOffer, unstartedDetail, unstartedOf, withNextPage, type Unstarted } from "./start-model";
import { StartForm, TermsForm, type FormShared } from "./StartForms";
import "./start.css";

type Props = {
  l: Locale;
  api: AdminClient;
  session: Session;
  today: string;
  parties: OrgParty[];
  profiles: OrgProfile[];
  pending: string;
  onParams: (extra: Record<string, string | null>) => void;
  onOpen: (contract: string) => void;
  onSignedOut: () => void;
};

type Read = { state: "idle" | "loading" | "ready" | "failed" | "denied"; u: Unstarted | null };

export function NotStarted({ l, api, session, today, parties, profiles, pending, onParams, onOpen, onSignedOut }: Props) {
  const [draft, setDraft] = useState(pending);
  const [draftError, setDraftError] = useState(false);
  const [read, setRead] = useState<Read>({ state: "idle", u: null });
  const [open, setOpen] = useState<"terms" | "start" | null>(null);
  const [notice, setNotice] = useState("");
  const noticeRef = useRef<HTMLDivElement>(null);
  const openers = useRef<Partial<Record<"terms" | "start", HTMLButtonElement | null>>>({});
  const seq = useRef(0);
  const scope = session.workspace + "\u0000" + session.user;
  useEffect(() => setDraft(pending), [pending]);

  const load = useCallback(async () => {
    const n = ++seq.current;
    if (!pending) { setRead({ state: "idle", u: null }); return; }
    setRead((r) => ({ state: "loading", u: r.u }));
    try {
      let u = unstartedOf(await api.read(proposalsPath(pending, "")));
      for (let page = 0; u.state === "open" && u.next && page < 50; page++) {
        u = withNextPage(u, unstartedOf(await api.read(proposalsPath(pending, u.next))));
        if (n !== seq.current) return;
      }
      if (n === seq.current) setRead({ state: "ready", u });
    } catch (err) {
      if (n !== seq.current) return;
      if (err instanceof AdminError && err.failure === "unauthenticated") { onSignedOut(); return; }
      if (err instanceof AdminError && err.failure === "denied") { setRead({ state: "denied", u: null }); return; }
      if (err instanceof AdminError && err.code === "unsupported_command") {
        try {
          const page = await api.contracts({ limit: 1 });
          if (n === seq.current) setRead({ state: "ready", u: { state: "missing", revision: page.revision } });
        } catch {
          if (n === seq.current) setRead({ state: "failed", u: null });
        }
        return;
      }
      setRead({ state: "failed", u: null });
    }
  }, [api, pending]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => { setOpen(null); setNotice(""); void load(); }, [load]);
  useEffect(() => { if (notice) noticeRef.current?.focus(); }, [notice]);

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const id = draft.trim();
    if (idProblem(id)) { setDraftError(true); return; }
    setDraftError(false);
    if (id === pending) void load();
    else onParams({ pending: id });
  };

  const u = read.u;
  const detail = unstartedDetail(pending, today, u ?? { state: "missing", revision: "" });
  const termsAt = termsOffer(u);
  const startAt = startOffer(u);
  const remembered = recalled(scope, pending);
  const close = (which: "terms" | "start") => (done: boolean) => {
    setOpen(null);
    if (!done) requestAnimationFrame(() => openers.current[which]?.focus());
  };
  const forms: Omit<FormShared, "onClose"> = {
    l, api, scope, contract: pending, revision: u?.revision ?? "", today, parties, profiles, onSignedOut,
    onDone: (text) => setNotice(text),
    onReload: load,
  };
  const offerLine = (key: string) => <p className="o03-blocked-note"><StatusWord l={l} kind="note" />{ks.offer(l, key)}</p>;

  return (
    <section className="o03-start" aria-labelledby="o03-h-start">
      <h3 id="o03-h-start">{ks.title(l)}</h3>
      <p className="live-note">{ks.lead(l)}</p>
      <form className="o03-start-open" noValidate onSubmit={submit}>
        <div className="service-field">
          <label htmlFor="o03-n-contract">{ks.contractId(l)}</label>
          <p className="service-hint" id="o03-n-contract-hint">{ks.contractIdHint(l)}</p>
          {draftError && <p className="service-field-error" id="o03-n-contract-error"><span className="visually-hidden">{sc.errorPrefix(l)} </span>{ks.problem(l, "id")}</p>}
          <input id="o03-n-contract" className="o03-id" dir="ltr" autoComplete="off" value={draft} aria-invalid={draftError || undefined}
            aria-describedby={["o03-n-contract-hint", draftError ? "o03-n-contract-error" : ""].filter(Boolean).join(" ")}
            onChange={(e) => { setDraft(e.target.value); setDraftError(false); }} />
        </div>
        <div className="live-buttons">
          <Button type="submit">{ks.open(l)}</Button>
          {pending && <Button type="button" variant="ghost" onClick={() => onParams({ pending: null })}>{ks.close(l)}</Button>}
        </div>
      </form>
      {notice && <div ref={noticeRef} tabIndex={-1} className="service-status" role="status"><p>{notice}</p></div>}
      {pending && read.state === "loading" && !u && <p className="live-meta" role="status">{ks.loading(l)}</p>}
      {pending && read.state === "failed" && (
        <div className="live-error" role="alert"><p>{ks.readFailed(l)}</p><Button type="button" onClick={() => void load()}>{ks.tryAgain(l)}</Button></div>
      )}
      {pending && read.state === "denied" && <p className="live-note-rule" role="status"><StatusWord l={l} kind="blocked" />{ks.rightsMissing(l)}</p>}
      {pending && u?.state === "missing" && <p className="live-note">{ks.missing(l)}</p>}
      {pending && u?.state === "started" && (
        <p className="live-note">{ks.started(l)} <Button type="button" size="compact" onClick={() => onOpen(pending)}>{ks.openInList(l)}</Button></p>
      )}
      {pending && u?.state === "open" && u.proposals.length === 0 && <p className="live-note">{ks.nothingPending(l)}</p>}
      {pending && u?.state === "open" && (
        <Proposals l={l} detail={detail} api={api} session={session} parties={parties} profiles={profiles} target="contracts"
          onDone={(text) => setNotice(text)} onReload={load} onDenied={() => setNotice(ks.refusal(l, "denied"))} onSignedOut={onSignedOut} />
      )}
      {pending && u && u.state !== "started" && read.state === "ready" && (
        <div className="o03-start-actions">
          <div className="live-buttons">
            {termsAt === "offered" && (
              <Button ref={(el) => { openers.current.terms = el; }} type="button" variant={u.state === "missing" ? "primary" : "secondary"} aria-expanded={open === "terms"}
                onClick={() => setOpen(open === "terms" ? null : "terms")}>{ks.proposeTerms(l)}</Button>
            )}
            {startAt === "offered" && (
              <Button ref={(el) => { openers.current.start = el; }} type="button" variant="primary" aria-expanded={open === "start"}
                onClick={() => setOpen(open === "start" ? null : "start")}>{ks.proposeStart(l)}</Button>
            )}
          </div>
          {termsAt === "pending" && offerLine("pending_terms")}
          {termsAt === "no_right" && offerLine("no_right")}
          {startAt === "pending" && offerLine("pending_start")}
          {startAt === "terms_first" && offerLine("terms_first_start")}
        </div>
      )}
      {pending && open === "terms" && <TermsForm key={"t" + pending} {...forms} onClose={close("terms")} />}
      {pending && open === "start" && (
        <StartForm key={"s" + pending} {...forms} known={knownTerms(u, remembered)} preferred={remembered?.profile ?? ""} onClose={close("start")} />
      )}
    </section>
  );
}
