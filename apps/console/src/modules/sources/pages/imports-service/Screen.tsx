import { useMemo, useState, type FormEvent } from "react";
import type { Locale } from "../../../../shared/types";
import type { Session } from "../../../../service/api";
import type { AdminClient } from "../../../../service/admin";
import { useAdminClient } from "../../../../service/context";
import { NoticeReset, useNotice } from "../../../../shared/preservation/CommandPanel";
import { pc } from "../../../../shared/preservation/copy";
import { intakeReads, type IntakeReads, type Subject } from "./api";
import { ic } from "./copy";
import { PageDenialFrame } from "../../../../shared/preservation/page-denial";
import { titles as screenTitles, local as screenLocal } from "../../../../planning/copy";
import { intakeSectionOf, subjectOf, validSubject } from "./model";
import { Files } from "./Files";
import { Quarantine } from "./Quarantine";
import { Completeness } from "./Completeness";
import { Extractions } from "./Extraction";
import { DataNote } from "../../../../shared/DataNote";
import "../../../../shared/domain-screen-ui/work/screen.css";
import "../../../identity/pages/users/live.css";
import "../../../../shared/list/list-pattern.css";
import "../../../../shared/preservation/preservation.css";
import "./intake.css";
import "../../containers.css";

type Props = { locale: Locale; view: string; params: URLSearchParams; session: Session; onSignOut: () => void; onReceipts: () => void };

export type IntakeContext = {
  l: Locale; api: AdminClient; reads: IntakeReads; session: Session; onSignOut: () => void; onDone: (text: string) => void; generation: number;
  subject: Subject | null; setSubject: (s: Subject | null) => void; revision: () => Promise<string>;
};

export default function IntakeService({ locale: l, view, params, session, onSignOut, onReceipts }: Props) {
  const api = useAdminClient();
  const reads = useMemo(() => intakeReads(api), [api]);
  const [subject, setSubject] = useState<Subject | null>(() => subjectOf(params));
  const [notice, setNotice, clearNotice] = useNotice();
  const [generation, setGeneration] = useState(0);
  const onDone = (text: string) => {
    setNotice(text);
    setGeneration((n) => n + 1);
    requestAnimationFrame(() => document.getElementById("ik-notice")?.focus());
  };
  const revision = async () => (await reads.proposals()).revision;
  const ctx: IntakeContext = { l, api, reads, session, onSignOut, onDone, generation, subject, setSubject, revision };
  const section = intakeSectionOf(view);
  return (
    <NoticeReset.Provider value={clearNotice}>
      <div className="remaining-security pv-live ik-live src-containers" data-layout="containers" data-section={section} dir={l === "ar" ? "rtl" : "ltr"} lang={l}>
        <PageDenialFrame l={l} target={screenLocal(l, screenTitles.S03)} wholePage>
        <div className="live-toolbar"><h2 id="ik-title" tabIndex={-1}>{ic.title(l)}</h2></div>
        <p className="pv-lead">{ic.lead(l)}</p>
        <p className="pv-note">{ic.separate(l)} <a className="ik-link" href={receiptsHref()} onClick={(e) => { e.preventDefault(); onReceipts(); }}>{ic.receipts(l)}</a></p>
        <DataNote className="pv-note">{ic.memory(l)}</DataNote>
        <SubjectForm l={l} subject={subject} onChange={setSubject} />
        {notice && <div id="ik-notice" className="service-status" tabIndex={-1} role="status"><p>{notice}</p></div>}
        {section === "imports" && <Files ctx={ctx} />}
        {section === "quarantine" && <Quarantine ctx={ctx} />}
        {section === "completeness" && <Completeness ctx={ctx} />}
        {section === "extraction" && <Extractions ctx={ctx} />}
        </PageDenialFrame>
      </div>
    </NoticeReset.Provider>
  );
}

function receiptsHref(): string {
  const [path, query = ""] = location.hash.replace(/^#/, "").split("?");
  const q = new URLSearchParams(query);
  q.set("source", "receipts");
  return "#" + path + "?" + q.toString();
}

function SubjectForm({ l, subject, onChange }: { l: Locale; subject: Subject | null; onChange: (s: Subject | null) => void }) {
  const [draft, setDraft] = useState<Subject>(subject ?? { provider: "", scope: "", period: "" });
  const [shown, setShown] = useState<Subject | null>(subject);
  const [error, setError] = useState(false);
  if (shown !== subject) {
    setShown(subject);
    if (subject) setDraft(subject);
  }
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const s = { provider: draft.provider.trim(), scope: draft.scope.trim(), period: draft.period.trim() };
    if (!validSubject(s)) { setError(true); return; }
    setError(false);
    onChange(s);
  };
  const field = (name: keyof Subject, label: string, hint?: string) => (
    <div className="service-field">
      <label htmlFor={"ik-subject-" + name}>{label}</label>
      <input id={"ik-subject-" + name} dir="ltr" autoComplete="off" spellCheck={false} value={draft[name]} aria-invalid={error || undefined}
        aria-describedby={hint ? "ik-subject-" + name + "-hint" : undefined} onChange={(e) => setDraft({ ...draft, [name]: e.target.value })} />
      {hint && <p className="service-hint" id={"ik-subject-" + name + "-hint"}>{hint}</p>}
    </div>
  );
  return (
    <form className="list-filters ik-subject" noValidate onSubmit={submit} aria-labelledby="ik-subject-title">
      <h3 id="ik-subject-title">{ic.subject(l)}</h3>
      {error && <p className="service-field-error" role="alert">{pc.field.invalid(l)} {ic.periodHint(l)}</p>}
      <div className="list-filter-grid">
        {field("provider", ic.provider(l))}
        {field("scope", ic.scope(l))}
        {field("period", ic.period(l), ic.periodHint(l))}
      </div>
      <div className="live-buttons">
        <button type="submit" className="live-secondary">{ic.show(l)}</button>
        {subject && <button type="button" className="service-button-link" onClick={() => { setError(false); setDraft({ provider: "", scope: "", period: "" }); onChange(null); }}>{ic.allSubjects(l)}</button>}
      </div>
    </form>
  );
}
