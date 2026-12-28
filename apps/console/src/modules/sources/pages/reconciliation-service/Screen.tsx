import { operationsSuffix } from "../../../../shared/scope-query";
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { useAdminClient, useService } from "../../../../service/context";
import { NoticeReset, useNotice } from "../../../../shared/preservation/CommandPanel";
import { useRead, type Read } from "../../../../shared/preservation/parts";
import { reconcileReads, type DocumentKey, type DocumentRevisions, type RunDetail, type RunList } from "./api";
import { rc, type Key } from "./copy";
import { documentName, documentOfName, hashWithDocument, hashWithRun, itemsFor, readFailureOf, sectionOf, selectedDocument, selectedRun, type Section } from "./model";
import { Code, Loading, Marked, ReadBody, ReadProblem, RightsBlock } from "./parts";
import { profileLine, ProfileProblem, ProfileView } from "./Profile";
import { LiveDetail, TombstoneDetail } from "./RunDetail";
import { RunPager, RunTable } from "./RunList";
import { ClosesTable, LinesTable, PartsTable } from "./RunRecords";
import { OpenRun, RunActions } from "./Commands";
import { CorrectionActions, documentsFocus, ProfileActions, profileFocus, VoidActions } from "./Approvals";
import { DocumentProblem, DocumentQuery, DocumentView } from "./Documents";
import { dc } from "./approval-copy";
import type { CommandContext } from "./command-parts";
import "../../../../shared/domain-screen-ui/work/screen.css";
import "../../../identity/pages/users/live.css";
import "../../../../shared/preservation/preservation.css";
import "./reconcile.css";
import { Button } from "../../../../shared/controls/Button";
import { StatusBadge } from "../../../../shared/controls/StatusBadge";

type Props = { locale: Locale; view: string; params: URLSearchParams; onState?: (state: string, items: string[]) => void; onSignOut?: () => void };

const notConnected: Record<Exclude<Section, "source">, Key> = { sales: "sales", allocation: "allocation", erp: "erp", parallel: "parallel" };

function hashFor(params: Record<string, string>, path = "/reconciliation"): string {
  return "#" + path + "?" + new URLSearchParams(params).toString();
}

export default function ReconcileService({ locale: l, view, params, onState, onSignOut }: Props) {
  const api = useAdminClient();
  const reads = useMemo(() => reconcileReads(api), [api]);
  const section = sectionOf(view);
  const run = selectedRun(params);
  const docName = documentName(selectedDocument(params));
  const docKey = useMemo(() => documentOfName(docName), [docName]);
  const me = useService()?.session.user ?? "";
  const [after, setAfter] = useState(0);
  const [generation, setGeneration] = useState(0);
  const list = useRead(() => reads.runs(after), `runs:${after}:${generation}`);
  const profile = useRead(() => reads.profile(), `profile:${generation}`);
  const detail = useRead<RunDetail | null>(() => (run ? reads.run(run) : Promise.resolve(null)), `run:${run}:${generation}`);
  const doc = useRead<DocumentRevisions | null>(() => (docKey ? reads.document(docKey) : Promise.resolve(null)), `doc:${docName}:${generation}`);
  const focusId = useRef("");
  const detailHeading = useRef<HTMLHeadingElement>(null);
  const runsHeading = useRef<HTMLHeadingElement>(null);
  const moved = useRef<"detail" | "list" | null>(null);
  const evicted = detail.read.state === "ready" && detail.read.data?.kind === "tombstone";
  useEffect(() => {
    onState?.(JSON.stringify({ section, run, list: list.read.state, detail: detail.read.state, profile: profile.read.state, document: doc.read.state }), itemsFor(section, run, evicted, !!docName, profile.read.state === "ready"));
  }, [section, run, list.read.state, detail.read.state, profile.read.state, doc.read.state, evicted, onState, docName]);
  useEffect(() => {
    if (!focusId.current || doc.read.state === "loading" || profile.read.state === "loading") return;
    const target = document.getElementById(focusId.current);
    focusId.current = "";
    target?.focus();
    target?.scrollIntoView({ block: "start" });
  }, [doc.read.state, profile.read.state]);
  useEffect(() => {
    if (moved.current === "detail" && detail.read.state !== "loading") { moved.current = null; detailHeading.current?.focus(); detailHeading.current?.scrollIntoView({ block: "start" }); }
    if (moved.current === "list" && !run) { moved.current = null; runsHeading.current?.focus(); }
  }, [detail.read.state, run]);
  const select = (id: string) => { moved.current = id ? "detail" : "list"; location.hash = hashWithRun(location.hash, id); };
  const openDocument = (k: DocumentKey) => { focusId.current = "rs-documents-title"; location.hash = hashWithDocument(location.hash, k); };
  const [notice, setNotice, resetNotice] = useNotice();
  const [outcome, setOutcome] = useState<{ at: string; text: string; codes: string[]; addedLine?: string } | null>(null);
  const clearNotice = () => { resetNotice(); setOutcome(null); };
  const outcomeAt = (at: string) => (outcome?.at === at ? <p className="rs-outcome" data-outcome={at}><Marked text={outcome.text} codes={outcome.codes} /></p> : null);
  const ctx: CommandContext = useMemo(() => ({
    l, api, reads, onSignOut, me,
    onChanged: (text: string, focus: string, codes: string[] = []) => { setNotice(text); setOutcome({ at: focus, text, codes }); focusId.current = focus; setGeneration((n) => n + 1); },
    onDone: (text: string, id: string, codes: string[] = [id], addedLine?: string) => {
      setNotice(text);
      setOutcome(id ? { at: "rs-detail-title", text, codes, addedLine } : null);
      moved.current = id ? "detail" : null;
      if (id) location.hash = hashWithRun(location.hash, id);
      setGeneration((n) => n + 1);
    },
    onClosed: () => { moved.current = "detail"; setGeneration((n) => n + 1); },
  }), [l, api, reads, onSignOut, me]); // eslint-disable-line react-hooks/exhaustive-deps
  const lang = params.get("lang") ?? l;
  if (list.read.state === "error" && ["permission", "session"].includes(readFailureOf(list.read.error))) {
    return <Shell l={l}><ReadProblem l={l} error={list.read.error} /></Shell>;
  }
  const detailOutcome = detail.read.state === "ready" && detail.read.data && outcome?.at === "rs-detail-title" && outcome.codes[0] === detail.read.data.run ? outcome : null;
  const rights = list.read.state === "ready" ? list.read.data.rights : null;
  return (
    <NoticeReset.Provider value={clearNotice}>
    <Shell l={l} intro={<>
      <details className="task-guide">
        <summary>{l==="ko"?"대사 범위와 로컬 검증":l==="ar"?"نطاق المطابقة والتحقق المحلي":"Reconciliation scope and local checks"}</summary>
        <p className="rs-note">{rc(l, "commandsScope")}</p>
        <p className="rs-note" data-review-item="S06:recon:link:separate">
          {rc(l, "separate")} <a href={hashFor({ service: "local", lang }) + operationsSuffix(params)}>{rc(l, "localCheck")}</a> · <a href={"#/reconciliation/sample-input-review?lang=" + encodeURIComponent(lang) + operationsSuffix(params)}>{rc(l, "inputReview")}</a>
        </p>
      </details>
      <p className="rs-profile-line" data-review-item="S06:recon:field:profile">
        {profile.read.state === "ready" ? (profile.read.data.active ? <>{profileLine(l, profile.read.data.active)} <Code v={profile.read.data.active.name} /></> : rc(l, "profileNone"))
          : profile.read.state === "error" && readFailureOf(profile.read.error) === "permission" ? rc(l, "profileOutside") : null}
      </p>
      {list.read.state === "loading" ? <Loading l={l} /> : <RightsBlock l={l} rights={rights} />}
      {section === "source" && (
        <nav className="rs-contents" aria-labelledby="rs-contents-title">
          <span id="rs-contents-title" className="rs-contents-title">{rc(l, "contents")}</span>
          <ul>{([["rs-runs-title", "runs"], ["rs-records-title", "records"], ["rs-documents-title", "documents"], ["rs-profile-title", "profile"]] as [string, Key][]).map(([target, key]) => (
            <li key={target}><button type="button" className="rs-link" onClick={() => { const e = document.getElementById(target); e?.scrollIntoView({ block: "start" }); e?.focus(); }}>{rc(l, key)}</button></li>
          ))}</ul>
        </nav>
      )}
    </>}>
      <div className={section === "source" && (outcome?.at === profileFocus || detailOutcome) && outcome?.text === notice ? "rs-live visually-hidden" : "rs-live"} aria-live="polite" aria-atomic="true" data-review-item="S06:recon:state:async">{notice && <p>{notice}</p>}</div>
      {section !== "source" ? <p className="rs-not-connected" data-review-item={"S06:recon:region:" + section}>{rc(l, notConnected[section])}</p> : (
        <>
          <section className="rs-block" aria-labelledby="rs-runs-title">
            <div className="rs-block-head">
              <h3 id="rs-runs-title" ref={runsHeading} tabIndex={-1}>{rc(l, "runs")}</h3>
              <Button className="rs-button" onClick={() => setGeneration((n) => n + 1)}>{rc(l, "reload")}</Button>
            </div>
            {list.read.state !== "loading" && <OpenRun ctx={ctx} rights={rights} />}
            <div className="rs-split" data-open={run ? "" : undefined}>
              <div className="rs-list">
                <ReadBody l={l} read={list.read} onRetry={list.reload}>{(data: RunList) => <><RunTable l={l} list={data} selected={run} onSelect={select} hint={run ? null : <p className="rs-note">{rc(l, "choose")}</p>} /><RunPager l={l} list={data} onPage={setAfter} /></>}</ReadBody>
              </div>
              {run && (
              <div className="rs-pane">
                  <>
                    <Button className="rs-button rs-back" onClick={() => select("")}>{rc(l, "back")}</Button>
                    <ReadBody l={l} read={detail.read} onRetry={detail.reload}>{(d: RunDetail | null) => {
                      if (!d) return null;
                      const heading = <><h3 id="rs-detail-title" ref={detailHeading} tabIndex={-1}><Code v={d.run} /></h3>{detailOutcome && outcomeAt("rs-detail-title")}</>;
                      return d.kind === "tombstone" ? <TombstoneDetail l={l} d={d} heading={heading} /> : (
                        <LiveDetail l={l} d={d} heading={heading} actions={<RunActions ctx={ctx} d={d} rights={rights} addedLine={detailOutcome?.addedLine} />} voidActions={<VoidActions ctx={ctx} d={d} rights={rights} />}
                          onDocument={() => openDocument({ issuer: d.issuer, account: d.account, document: d.document })} />
                      );
                    }}</ReadBody>
                  </>
              </div>
              )}
            </div>
          </section>
          <section className="rs-block" aria-labelledby="rs-records-title">
            <h3 id="rs-records-title" tabIndex={-1}>{rc(l, "records")}</h3>
            <Records l={l} run={run} detail={detail.read} generation={generation} reads={reads} />
          </section>
          <section className="rs-block" aria-labelledby="rs-documents-title">
            <h3 id="rs-documents-title" tabIndex={-1}>{rc(l, "documents")}</h3>
            <p className="rs-note">{dc(l, "documentsLead")}</p>
            <DocumentQuery key={docName} l={l} value={docKey} onRead={openDocument} />
            {!docKey ? <p className="rs-note">{dc(l, "choose")}</p> : doc.read.state === "loading" ? <Loading l={l} /> : doc.read.state === "error" ? <DocumentProblem l={l} error={doc.read.error} onRetry={doc.reload} /> : doc.read.data && (
              <DocumentView l={l} doc={doc.read.data} onSelectRun={select} outcome={outcomeAt(documentsFocus)} actions={<CorrectionActions ctx={ctx} doc={doc.read.data} rights={rights} />} />
            )}
          </section>
          <section className="rs-block" aria-labelledby="rs-profile-title">
            <h3 id="rs-profile-title" tabIndex={-1}>{rc(l, "profile")}</h3>
            {outcomeAt(profileFocus)}
            {profile.read.state === "loading" ? <Loading l={l} /> : profile.read.state === "error" ? <ProfileProblem l={l} error={profile.read.error} onRetry={profile.reload} /> : <ProfileView l={l} profile={profile.read.data} actions={<ProfileActions ctx={ctx} profile={profile.read.data} rights={rights} />} />}
          </section>
        </>
      )}
    </Shell>
    </NoticeReset.Provider>
  );
}

function Shell({ l, intro, children }: { l: Locale; intro?: ReactNode; children: ReactNode }) {
  return (
    <div className="rs-service" data-layout="containers" dir={l === "ar" ? "rtl" : "ltr"} lang={l}>
      <section className="rs-intro" aria-labelledby="rs-title">
        <div className="rs-title"><h2 id="rs-title">{rc(l, "title")}</h2><StatusBadge>{rc(l, "synthetic")}</StatusBadge></div>
        <p className="rs-lead" data-review-item="S06:recon:region:header">{rc(l, "lead")}</p>
        {intro}
      </section>
      {children}
    </div>
  );
}

function Records({ l, run, detail, generation, reads }: { l: Locale; run: string; detail: Read<RunDetail | null>; generation: number; reads: ReturnType<typeof reconcileReads> }) {
  const live = detail.state === "ready" && detail.data?.kind === "live" ? detail.data : null;
  const closed = !!live && live.state !== "open";
  const key = `${run}:${generation}:${closed}`;
  const lines = useRead(() => (closed ? reads.lines(run, 0) : Promise.resolve(null)), "lines:" + key);
  const parts = useRead(() => (closed ? reads.parts(run, 0) : Promise.resolve(null)), "parts:" + key);
  const closes = useRead(() => (live ? reads.closes(run) : Promise.resolve(null)), "closes:" + key + ":" + !!live);
  if (!run) return <p className="rs-note">{rc(l, "chooseRecords")}</p>;
  if (detail.state !== "ready" || !detail.data) return null;
  if (detail.data.kind === "tombstone") return <p className="rs-plain">{rc(l, "recordsRemoved")}</p>;
  const history = closes.read.state === "ready" && closes.read.data?.kind === "page" && closes.read.data.page.rows.length > 0;
  if (!closed) {
    return (
      <>
        <p className="rs-plain" role="status" data-review-item="S06:recon:state:not-closed">{rc(l, "notClosed")}</p>
        {history && closes.read.state === "ready" && closes.read.data && <div className="rs-records"><div><h4>{rc(l, "closes")}</h4><ClosesTable l={l} records={closes.read.data} currency={live?.currency ?? ""} /></div></div>}
      </>
    );
  }
  return (
    <div className="rs-records">
      <div><h4>{rc(l, "lines")}</h4><ReadBody l={l} read={lines.read} onRetry={lines.reload}>{(r) => (r ? <LinesTable l={l} records={r} /> : null)}</ReadBody></div>
      <div><h4>{rc(l, "parts")}</h4><ReadBody l={l} read={parts.read} onRetry={parts.reload}>{(r) => (r ? <PartsTable l={l} records={r} /> : null)}</ReadBody></div>
      <div><h4>{rc(l, "closes")}</h4><ReadBody l={l} read={closes.read} onRetry={closes.reload}>{(r) => (r ? <ClosesTable l={l} records={r} currency={live?.currency ?? ""} /> : null)}</ReadBody></div>
    </div>
  );
}
