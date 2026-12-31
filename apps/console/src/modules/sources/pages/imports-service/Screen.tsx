import { useMemo, useState } from "react";
import type { Locale } from "../../../../shared/types";
import type { Session } from "../../../../service/api";
import type { AdminClient } from "../../../../service/admin";
import { useAdminClient } from "../../../../service/context";
import { NoticeReset, useNotice } from "../../../../shared/preservation/CommandPanel";
import { intakeReads, type IntakeReads, type Subject } from "./api";
import { ic } from "./copy";
import { PageDenialFrame } from "../../../../shared/preservation/page-denial";
import { titles as screenTitles, local as screenLocal } from "../../../../planning/copy";
import { intakeSectionOf, subjectOf } from "./model";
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
import { SubjectForm } from "./SubjectForm";

type Props = { locale: Locale; view: string; params: URLSearchParams; session: Session; onSignOut: () => void; onReceipts: () => void };

export type IntakeContext = {
  l: Locale; api: AdminClient; reads: IntakeReads; session: Session; onSignOut: () => void; onDone: (text: string) => void; generation: number;
  subject: Subject | null; setSubject: (s: Subject | null) => void; revision: () => Promise<string>;
};

export default function IntakeService({ locale: l, view, params, session, onSignOut, onReceipts }: Props) {
  const api = useAdminClient();
  const reads = useMemo(() => intakeReads(api), [api]);
  const [subject, setSubject] = useState<Subject | null>(() => subjectOf(params));
  return <IntakeView key={view} {...{l, view, session, api, reads, subject, setSubject, onSignOut, onReceipts}} />;
}

function IntakeView({l, view, session, api, reads, subject, setSubject, onSignOut, onReceipts}: Pick<IntakeContext, "l" | "session" | "api" | "reads" | "subject" | "setSubject" | "onSignOut"> & Pick<Props, "view" | "onReceipts">) {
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
  const [startUpload, setStartUpload] = useState(false);
  const changeScope = (next: Subject | null, upload = false) => {
    setStartUpload(upload);
    setSubject(next);
  };
  const filter = (upload: boolean) => <SubjectForm l={l} subject={subject} onChange={next => changeScope(next, upload)} />;
  return (
    <NoticeReset.Provider value={clearNotice}>
      <div className="remaining-security pv-live ik-live src-containers" data-layout="containers" data-section={section} dir={l === "ar" ? "rtl" : "ltr"} lang={l}>
        <PageDenialFrame l={l} target={screenLocal(l, screenTitles.S03)} wholePage>
        <h2 id="ik-title" tabIndex={-1} className="visually-hidden">{ic.title(l)}</h2>
        <p className="ik-source-note">{ic.excluded(l)} <a className="ik-link" href={receiptsHref()} onClick={(e) => { e.preventDefault(); onReceipts(); }}>{ic.receipts(l)}</a></p>
        <DataNote className="pv-note">{ic.memory(l)}</DataNote>
        {section !== "imports" && filter(false)}
        {notice && <div id="ik-notice" className="service-status" tabIndex={-1} role="status"><p>{notice}</p></div>}
        {section === "imports" && <Files key={JSON.stringify([session.workspace, session.user, session.role, subject])} ctx={{...ctx, setSubject: changeScope}} startUpload={startUpload} filter={filter} />}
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
