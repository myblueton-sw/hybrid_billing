import { useMemo, useState, type FormEvent } from "react";
import type { Locale } from "../../../../shared/types";
import type { Session } from "../../../../service/api";
import type { AdminClient } from "../../../../service/admin";
import { useAdminClient } from "../../../../service/context";
import { NoticeReset, useNotice } from "../../../../shared/preservation/CommandPanel";
import { pc } from "../../../../shared/preservation/copy";
import { subjectOf, validSubject } from "../imports-service/model";
import { normalizeReads, type NormalizeReads, type Subject } from "./api";
import { nc } from "./copy";
import { normalizeSectionOf } from "./model";
import { Runs } from "./Runs";
import { Counted } from "./Counted";
import { Mappings } from "./Mappings";
import { History } from "./History";
import { useRead } from "../../../../shared/preservation/parts";
import { AdminError } from "../../../../service/admin";
import { Denied } from "../../../../shared/state-view/SignedOut";
import { titles as screenTitles, local as screenLocal } from "../../../../planning/copy";
import "../../../../shared/domain-screen-ui/work/screen.css";
import "../../../identity/pages/users/live.css";
import "../../../../shared/list/list-pattern.css";
import "../../../../shared/preservation/preservation.css";
import "../imports-service/intake.css";
import "./normalize.css";

type Props = { locale: Locale; view: string; params: URLSearchParams; session: Session; onSignOut: () => void; onCollected: () => void };

export type NormalizeContext = {
  l: Locale; api: AdminClient; reads: NormalizeReads; session: Session; onSignOut: () => void; onDone: (text: string) => void; generation: number;
  subject: Subject | null; revision: () => Promise<string>;
};

export function useNormalizeContext(l: Locale, session: Session, onSignOut: () => void, subject: Subject | null, notice: (text: string) => void): NormalizeContext {
  const api = useAdminClient();
  const reads = useMemo(() => normalizeReads(api), [api]);
  const [generation, setGeneration] = useState(0);
  const onDone = (text: string) => {
    notice(text);
    setGeneration((n) => n + 1);
    requestAnimationFrame(() => document.getElementById("nz-notice")?.focus());
  };
  return { l, api, reads, session, onSignOut, onDone, generation, subject, revision: async () => (await reads.runs(null, 0, 1)).revision };
}

export default function NormalizationService({ locale: l, view, params, session, onSignOut, onCollected }: Props) {
  const [subject, setSubject] = useState<Subject | null>(() => subjectOf(params));
  const [notice, setNotice, clearNotice] = useNotice();
  const ctx = useNormalizeContext(l, session, onSignOut, subject, setNotice);
  const section = normalizeSectionOf(view);
  const gate = useRead(() => ctx.reads.runs(null, 0, 1), "gate" + ctx.generation);
  const denied = gate.read.state === "error" && gate.read.error instanceof AdminError && gate.read.error.failure === "denied" ? gate.read.error : null;
  if (denied) {
    return (
      <div className="remaining-security pv-live ik-live nz-live" dir={l === "ar" ? "rtl" : "ltr"} lang={l}>
        <Denied l={l} target={screenLocal(l, screenTitles.S04)} error={denied} />
      </div>
    );
  }
  return (
    <NoticeReset.Provider value={clearNotice}>
      <div className="remaining-security pv-live ik-live nz-live" data-section={section} dir={l === "ar" ? "rtl" : "ltr"} lang={l}>
        <div className="live-toolbar"><h2 id="nz-title" tabIndex={-1}>{nc.title(l)}</h2></div>
        <p className="pv-lead">{nc.lead(l)}</p>
        <p className="pv-note">{nc.separate(l)} <a className="ik-link" href={collectedHref()} onClick={(e) => { e.preventDefault(); onCollected(); }}>{nc.collected(l)}</a></p>
        <p className="pv-note">{nc.memory(l)}</p>
        <SubjectForm l={l} subject={subject} onChange={setSubject} />
        {notice && <div id="nz-notice" className="service-status" tabIndex={-1} role="status"><p>{notice}</p></div>}
        {section === "rows" && <Runs ctx={ctx} />}
        {section === "fields" && <Mappings ctx={ctx} />}
        {section === "usage" && <Counted ctx={ctx} />}
        {section === "history" && <History ctx={ctx} />}
      </div>
    </NoticeReset.Provider>
  );
}

function collectedHref(): string {
  const [path, query = ""] = location.hash.replace(/^#/, "").split("?");
  const q = new URLSearchParams(query);
  q.set("source", "collected");
  return "#" + path + "?" + q.toString();
}

function SubjectForm({ l, subject, onChange }: { l: Locale; subject: Subject | null; onChange: (s: Subject | null) => void }) {
  const [draft, setDraft] = useState<Subject>(subject ?? { provider: "", scope: "", period: "" });
  const [error, setError] = useState(false);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const s = { provider: draft.provider.trim(), scope: draft.scope.trim(), period: draft.period.trim() };
    if (!validSubject(s)) { setError(true); return; }
    setError(false);
    onChange(s);
  };
  const labels: Record<keyof Subject, string> = { provider: nc.provider(l), scope: nc.scope(l), period: nc.period(l) };
  return (
    <form className="list-filters ik-subject" noValidate onSubmit={submit} aria-labelledby="nz-subject-title">
      <h3 id="nz-subject-title">{nc.subject(l)}</h3>
      {error && <p className="service-field-error" role="alert">{pc.field.invalid(l)}</p>}
      <div className="list-filter-grid">
        {(["provider", "scope", "period"] as const).map((name) => (
          <div className="service-field" key={name}>
            <label htmlFor={"nz-subject-" + name}>{labels[name]}</label>
            <input id={"nz-subject-" + name} dir="ltr" autoComplete="off" spellCheck={false} value={draft[name]} aria-invalid={error || undefined}
              onChange={(e) => setDraft({ ...draft, [name]: e.target.value })} />
          </div>
        ))}
      </div>
      <div className="live-buttons">
        <button type="submit" className="live-secondary">{nc.show(l)}</button>
        {subject && <button type="button" className="service-button-link" onClick={() => { setError(false); setDraft({ provider: "", scope: "", period: "" }); onChange(null); }}>{nc.allSubjects(l)}</button>}
      </div>
    </form>
  );
}

