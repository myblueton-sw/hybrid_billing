import { ListSummary } from "../../../../shared/list/ListParts";
import { FocusReplay } from "./FocusReplay";
import { FocusHeader } from "./FocusHeader";
import { useState, type ReactNode } from "react";
import { CommandPanel } from "../../../../shared/preservation/CommandPanel";
import { pc } from "../../../../shared/preservation/copy";
import { Mono, PagedNav, ReadState, Stamp, usePaged, useRead } from "../../../../shared/preservation/parts";
import type { Outcome } from "../../../../service/admin";
import { AdminError } from "../../../../service/admin";
import { downloadOriginal, type ArtifactDetail, type ArtifactRow, type Proposal } from "./api";
import { ic } from "./copy";
import { checksOf, fileActions, outcomeCode, validSubject } from "./model";
import { Reasons, UploadPanel } from "./Upload";
import type { IntakeContext } from "./Screen";
import { Button } from "../../../../shared/controls/Button";
import { StatusBadge } from "../../../../shared/controls/StatusBadge";

export const intakeTarget = { artifact: (id: string) => "intake-artifact:" + id, subject: "intake" };

export function describeFor(l: IntakeContext["l"], command: string) {
  return (err: unknown) => {
    if (!(err instanceof AdminError)) return "";
    const code = outcomeCode(command, err);
    return code ? ic.outcome(l, code) : "";
  };
}

export function SubjectCell({ a }: { a: Pick<ArtifactRow, "provider" | "scope" | "period"> }) {
  return <bdi dir="ltr" className="pv-pair-values"><Mono v={a.provider} /> · <Mono v={a.scope} /> · <Mono v={a.period} /></bdi>;
}

export function Checks({ l, a }: { l: IntakeContext["l"]; a: Pick<ArtifactRow, "scan" | "syntax" | "bodies"> }) {
  const names = ic.checkNames(l);
  return (
    <ul className="ik-checks">
      {checksOf(a).map((c, i) => <li key={i} data-check={c}><span>{names[i]}</span>: <span className={c === "passed" ? undefined : "live-strong"}>{ic.check(l, c)}</span></li>)}
    </ul>
  );
}

export function Files({ ctx, filter, startUpload }: { startUpload: boolean; ctx: IntakeContext; filter: (upload: boolean) => ReactNode }) {
  const { l, reads, generation, subject } = ctx;
  const [selected, setSelected] = useState("");
  const [panel, setPanel] = useState<"filter" | "upload" | "columns" | null>(startUpload && subject ? "upload" : null);
  const [sending, setSending] = useState(false);
  const toggle = (next: typeof panel) => setPanel(panel === next ? null : next);
  const list = usePaged((after, limit) => reads.artifacts(subject, after, limit), `files${generation}:${subject ? [subject.provider, subject.scope, subject.period].join("|") : "*"}`);
  return (
    <>
      <div className="ik-tools">
        <h3 id="ik-files" tabIndex={-1}>{ic.files(l)} {list.read.state === "ready" && <span>{list.read.data.page.total.toLocaleString(l)}</span>}</h3>
        <div className="ik-tool-actions">
          <Button blocked={sending} icon="search" aria-expanded={panel === "filter"} onClick={() => toggle("filter")}>{ic.filter(l)}</Button>
          {list.read.state === "ready" && <Button blocked={sending} aria-expanded={panel === "columns"} onClick={() => toggle("columns")}>{ic.compare(l)}</Button>}
          <Button blocked={sending} variant="primary" aria-expanded={panel === "upload"} onClick={() => toggle("upload")}>{ic.upload(l)}</Button>
        </div>
      </div>
      {subject && <div className="ik-active"><SubjectCell a={subject} /><Button blocked={sending} variant="ghost" icon="close" onClick={() => ctx.setSubject(null)}>{ic.allSubjects(l)}</Button></div>}
      {(panel === "filter" || panel === "upload" && !subject) && <>
        {panel === "upload" && <p className="pv-note">{ic.chooseSubject(l)}</p>}
        {filter(panel === "upload")}
      </>}
      {panel === "upload" && subject && <UploadPanel ctx={ctx} onSending={setSending} mode={{ kind: "upload" }} onClose={() => setPanel(null)} />}
      {list.read.state === "ready" && <div hidden={panel !== "columns"}><FocusHeader key={generation} l={l} /></div>}
      <div className={selected ? "pv-split pv-split-open" : "pv-split"}>
        <section className="pv-section pv-list" aria-labelledby="ik-files">
          <ReadState l={l} title={ic.files(l)} read={list.read} onRetry={list.reload}>
            {(data) => data.page.total === 0 ? <p className="pv-empty">{ic.noFiles(l)}</p> : (
              <>
                <ListSummary l={l} count={String(data.page.total)} exact countInHeading reference={<Stamp l={l} at={data.readAt} />} summaryRef={list.summary} />
                <div className="live-table pv-table-wrap">
                  <table className="pv-table ik-table ik-received data-table">
                    <caption className="visually-hidden">{ic.files(l)}</caption>
                    <thead><tr>
                      <th scope="col">{ic.colDocument(l)}</th><th scope="col">{ic.source(l)}</th><th scope="col">{ic.period(l)}</th><th scope="col">{ic.colState(l)}</th>
                      <th scope="col">{ic.colChecks(l)}</th><th scope="col" className="pv-num">{ic.colRows(l)}</th><th scope="col">{ic.colReceived(l)}</th>
                    </tr></thead>
                    <tbody>{data.rows.map((a) => <FileLine key={a.id} ctx={ctx} a={a} current={a.id === selected} onSelect={(id) => {
                      setSelected(id);
                      requestAnimationFrame(() => document.getElementById("ik-detail")?.focus());
                    }} />)}</tbody>
                  </table>
                </div>
                <PagedNav l={l} title={ic.files(l)} list={data} go={list.go} />
              </>
            )}
          </ReadState>
        </section>
        {selected && <FileDetail ctx={ctx} id={selected} onClose={() => { setSelected(""); requestAnimationFrame(() => document.getElementById("ik-files")?.focus()); }} />}
      </div>
      {list.read.state === "ready" && ctx.session.role === "administrator" && <FocusReplay key={JSON.stringify([ctx.session.workspace,ctx.session.user,generation])} l={l} session={ctx.session} />}
      <Proposals ctx={ctx} />
    </>
  );
}

function FileLine({ ctx, a, current, onSelect }: { ctx: IntakeContext; a: ArtifactRow; current: boolean; onSelect: (id: string) => void }) {
  const { l } = ctx;
  return (
    <tr aria-current={current || undefined} className={current ? "live-selected" : undefined}>
      <td className="pv-first">
        <Button className="pv-open" aria-label={ic.open(l, a.document + " · " + a.id)} onClick={() => onSelect(a.id)}><bdi dir="ltr">{a.document}</bdi></Button>
        {current && <StatusBadge className="list-tag-badge">{pc.selected(l)}</StatusBadge>}
        <span className="ik-meta">{ic.revision(l)} {a.revision} · {a.role === "derived" ? ic.extraction(l) : ic.original(l)}{a.unavailable ? " · " : ""}{a.unavailable && <strong>{ic.notHeld(l)}</strong>}</span>
      </td>
      <td data-label={ic.source(l)}><bdi dir="ltr">{a.provider}</bdi><bdi className="ik-meta" dir="ltr">{a.scope}</bdi></td>
      <td data-label={ic.period(l)}><bdi dir="ltr">{a.period}</bdi></td>
      <td data-label={ic.colState(l)}><StatusBadge tone={a.state === "rejected" || a.state === "inconsistent" ? "danger" : a.state === "sealed" ? "info" : "neutral"}>{ic.state(l, a.state)}</StatusBadge>{a.reasons.length > 0 && <span className="pv-sub">{a.reasons.map((r) => ic.reason(l, r)).join("; ")}</span>}</td>
      <td data-label={ic.colChecks(l)}>{checksOf(a).every(c => c === "passed") ? <StatusBadge tone="success">{ic.checked(l)}</StatusBadge> : <Checks l={l} a={a} />}</td>
      <td data-label={ic.colRows(l)} className="pv-num"><bdi dir="ltr">{a.rows.toLocaleString(l)}</bdi></td>
      <td data-label={ic.colReceived(l)}><Stamp l={l} at={a.registered} /></td>
    </tr>
  );
}

function FileDetail({ ctx, id, onClose }: { ctx: IntakeContext; id: string; onClose: () => void }) {
  const { l, reads, generation } = ctx;
  const got = useRead(() => reads.artifact(id), `file:${id}:${generation}`);
  return (
    <section className="pv-section pv-detail" aria-labelledby="ik-detail">
      <div className="pv-head">
        <h3 id="ik-detail" tabIndex={-1}>{ic.details(l)}</h3>
        <Button onClick={onClose}>{ic.close(l)}</Button>
      </div>
      <ReadState l={l} title={ic.details(l)} read={got.read} onRetry={got.reload}>
        {(a) => <FileFacts ctx={ctx} a={a} />}
      </ReadState>
    </section>
  );
}

function FileFacts({ ctx, a }: { ctx: IntakeContext; a: ArtifactDetail }) {
  const { l, api, onDone, onSignOut, revision } = ctx;
  const can = fileActions(a);
  const [open, setOpen] = useState("");
  const toggle = (name: string) => setOpen(open === name ? "" : name);
  const blindTotals = a.role === "derived" && !a.verified;
  const totals = Object.entries(blindTotals ? {} : a.stated_totals);
  return (
    <>
      <dl className="pv-facts ik-facts">
        <div className="pv-span"><dt>{ic.colFile(l)}</dt><dd><Mono v={a.id} /></dd></div>
        <div className="pv-span"><dt>{ic.colSubject(l)}</dt><dd><SubjectCell a={a} /></dd></div>
        <div><dt>{ic.colDocument(l)}</dt><dd><Mono v={a.document} /> · {ic.revision(l)} <bdi dir="ltr">{a.revision}</bdi></dd></div>
        <div><dt>{ic.colState(l)}</dt><dd className="live-strong">{ic.state(l, a.state)}</dd></div>
        <div className="pv-span"><dt>{ic.colDigest(l)}</dt><dd><details className="audit-fold"><summary>{l==="ko"?"파일 식별값 보기":l==="ar"?"عرض بصمة الملف":"Show file fingerprint"}</summary><span className="ik-digest"><Mono v={a.bytes} /></span></details></dd></div>
        <div><dt>{ic.colSize(l)}</dt><dd><bdi dir="ltr">{a.size}</bdi></dd></div>
        <div><dt>{ic.colRows(l)}</dt><dd><bdi dir="ltr">{a.rows}</bdi></dd></div>
        <div className="pv-span"><dt>{ic.colChecks(l)}</dt><dd><Checks l={l} a={a} /></dd></div>
        <div className="pv-span"><dt>{ic.colReasons(l)}</dt><dd><Reasons l={l} codes={a.reasons} /></dd></div>
        {a.role === "original" && <>
          <div><dt>{ic.sender(l)}</dt><dd className="pv-free">{a.sender || "—"}</dd></div>
          <div><dt>{ic.recipient(l)}</dt><dd className="pv-free">{a.recipient || "—"}</dd></div>
          <div><dt>{ic.originalNumber(l)}</dt><dd className="pv-free">{a.original_number || "—"}</dd></div>
          <div><dt>{a.uploader_kind === "connection" ? ic.pushedBy(l) : ic.uploadedBy(l)}</dt><dd><Mono v={a.uploader} /></dd></div>
        </>}
        {a.role === "derived" && <>
          <div><dt>{ic.original(l)}</dt><dd><Mono v={a.original} /></dd></div>
          <div><dt>{ic.extraction(l)}</dt><dd><Mono v={a.method} /> · <Mono v={a.extractor} /></dd></div>
          <div><dt>{a.verified ? ic.verifiedBy(l) : ic.verified(l)}</dt><dd>{a.verification ? <Mono v={a.verification.verifier} /> : ic.notVerified(l)}</dd></div>
        </>}
        <div className="pv-span"><dt>{ic.statedTotals(l)}</dt><dd>{blindTotals ? ic.hiddenTotals(l) : totals.length === 0 ? "—" : totals.map(([c, v]) => <bdi key={c} dir="ltr" className="live-mono ik-total">{c} {v}</bdi>)}</dd></div>
        <div className="pv-span"><dt>{ic.collection(l)}</dt><dd>{a.link ? <><Mono v={a.link.collection} /> · {ic.linkState(l, a.link.effective, a.link.countable, a.link.stale)}</> : a.collection ? <Mono v={a.collection} /> : ic.noCollection(l)}</dd></div>
        <div><dt>{ic.colReceived(l)}</dt><dd><Stamp l={l} at={a.registered} /></dd></div>
      </dl>
      {a.unavailable && <div className="live-error" role="status"><p>{ic.notHeld(l)}. {ic.reattachNote(l)}</p></div>}
      <div className="live-buttons ik-actions">
        {!ctx.subject && !open && validSubject(a) && <Button onClick={() => ctx.setSubject({ provider: a.provider, scope: a.scope, period: a.period })}>{ic.useScope(l)}</Button>}
        {can.download && <DownloadButton ctx={ctx} id={a.id} />}
        {can.reattach && <Button aria-expanded={open === "reattach"} onClick={() => toggle("reattach")}>{ic.reattach(l)}</Button>}
        {can.abandon && <Button aria-expanded={open === "abandon"} onClick={() => toggle("abandon")}>{ic.abandon(l)}</Button>}
        {can.retire && <Button aria-expanded={open === "retire"} onClick={() => toggle("retire")}>{ic.retire(l)}</Button>}
      </div>
      {open === "reattach" && <UploadPanel ctx={ctx} mode={{ kind: "reattach", artifact: a.id }} onClose={() => setOpen("")} />}
      {open === "abandon" && (
        <CommandPanel l={l} api={api} refusalTitle={ic.refusedTitle(l)} command="intake.source_abandon" target={intakeTarget.artifact(a.id)} expected={revision} proposal={false} action={ic.abandon(l)}
          describe={describeFor(l, "intake.source_abandon")} note={<p>{ic.abandonNote(l)}</p>} facts={[[ic.colFile(l), <Mono v={a.id} />]]}
          onClose={() => setOpen("")} onSignedOut={onSignOut} onDone={() => { setOpen(""); onDone(ic.abandoned(l, a.id)); }} />
      )}
      {open === "retire" && (
        <CommandPanel l={l} api={api} refusalTitle={ic.refusedTitle(l)} command="intake.source_retire_propose" target={intakeTarget.artifact(a.id)} expected={revision} proposal action={ic.retire(l)}
          describe={describeFor(l, "intake.source_retire_propose")} facts={[[ic.colFile(l), <Mono v={a.id} />]]}
          fields={[{ name: "reason", label: ic.retireReasonLabel(l), kind: "select", options: ["wrong_source", "reissued", "verification_withdrawn", "operator"].map((r) => ({ value: r, label: ic.retireReason(l, r) })) }]}
          onClose={() => setOpen("")} onSignedOut={onSignOut} onDone={(out: Outcome) => { setOpen(""); onDone(ic.proposed(l, out.fields.proposal ?? "")); }} />
      )}
    </>
  );
}

export function DownloadButton({ ctx, id }: { ctx: IntakeContext; id: string }) {
  const { l, session } = ctx;
  const [state, setState] = useState<"idle" | "busy" | "done" | "failed">("idle");
  const save = async () => {
    setState("busy");
    try {
      const blob = await downloadOriginal(session.csrf, id);
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      link.download = id;
      link.click();
      setTimeout(() => URL.revokeObjectURL(url), 0);
      setState("done");
    } catch {
      setState("failed");
    }
  };
  return (
    <span className="ik-download">
      <Button busy={state === "busy"} aria-describedby={"ik-dl-" + id} onClick={() => void save()}>{state === "busy" ? pc.downloading(l) : ic.downloadOriginal(l)}</Button>
      <span className="pv-sub" id={"ik-dl-" + id}>{ic.downloadNote(l)}</span>
      {state === "done" && <span className="pv-sub" role="status">{ic.downloadedFile(l)}</span>}
      {state === "failed" && <span className="pv-sub live-strong" role="alert">{pc.downloadFailed(l)}</span>}
    </span>
  );
}

function Proposals({ ctx }: { ctx: IntakeContext }) {
  const { l, reads, generation } = ctx;
  const got = useRead(reads.proposals, "proposals" + generation);
  const [open, setOpen] = useState("");
  return (
    <section className="pv-section" aria-labelledby="ik-proposals">
      <h3 id="ik-proposals">{ic.proposals(l)}</h3>
      <ReadState l={l} title={ic.proposals(l)} read={got.read} onRetry={got.reload}>
        {(data) => {
          const rows = data.proposals.filter((p) => p.state === "pending");
          return rows.length === 0 ? <p className="pv-empty">{ic.noProposals(l)}</p> : (
            <div className="live-table pv-table-wrap">
              <table className="pv-table">
                <caption className="visually-hidden">{ic.proposals(l)}</caption>
                <thead><tr><th scope="col">{ic.colProposal(l)}</th><th scope="col">{ic.colFile(l)}</th><th scope="col">{ic.colProposer(l)}</th><th scope="col">{ic.colAction(l)}</th></tr></thead>
                <tbody>{rows.map((p) => <ProposalLine key={p.proposal} ctx={ctx} p={p} open={open === p.proposal} onOpen={() => setOpen(open === p.proposal ? "" : p.proposal)} onClose={() => setOpen("")} />)}</tbody>
              </table>
            </div>
          );
        }}
      </ReadState>
    </section>
  );
}

function ProposalLine({ ctx, p, open, onOpen, onClose }: { ctx: IntakeContext; p: Proposal; open: boolean; onOpen: () => void; onClose: () => void }) {
  const { l, api, onDone, onSignOut, revision } = ctx;
  const subjectOf = p.artifact ? <Mono v={p.artifact} /> : <><Mono v={p.document} /> · {ic.revision(l)} <bdi dir="ltr">{p.revision}</bdi></>;
  const retire = p.kind === "source_retire_approve";
  const command = retire ? "intake.source_retire_approve" : "intake.source_revision_withdraw_approve";
  const action = retire ? ic.approveRetire(l) : ic.approveWithdraw(l);
  return (
    <>
      <tr>
        <td className="pv-first"><Mono v={p.proposal} /><span className="pv-sub">{ic.proposalKind(l, p.kind)} · {ic.proposalState(l, p.state)}</span></td>
        <td data-label={ic.colFile(l)}>{subjectOf}{p.reason && <span className="pv-sub">{ic.retireReason(l, p.reason)}</span>}</td>
        <td data-label={ic.colProposer(l)}><Mono v={p.proposer} /></td>
        <td data-label={ic.colAction(l)}><Button aria-expanded={open} onClick={onOpen}>{action}</Button></td>
      </tr>
      {open && (
        <tr className="pv-follow"><td colSpan={4}>
          <CommandPanel l={l} api={api} refusalTitle={ic.refusedTitle(l)} command={command} target={p.target} expected={revision} proposal={false} approving action={action} describe={describeFor(l, command)}
            note={<p className="live-strong">{ic.proposerCannot(l)}</p>}
            facts={[[ic.colProposal(l), <Mono v={p.proposal} />], [ic.colFile(l), subjectOf], [ic.colProposer(l), <Mono v={p.proposer} />], [ic.approver(l), <Mono v={ctx.session.user} />]]}
            onClose={onClose} onSignedOut={onSignOut} onDone={() => { onClose(); onDone(ic.approved(l, p.proposal)); }} />
        </td></tr>
      )}
    </>
  );
}
