import { useState } from "react";
import { TechnicalRef } from "../../../../shared/state-view/TechnicalRef";
import { CommandPanel } from "../../../../shared/preservation/CommandPanel";
import { pc } from "../../../../shared/preservation/copy";
import { Mono, PagedNav, PagedSummary, ReadState, Stamp, usePaged, useRead } from "../../../../shared/preservation/parts";
import type { Outcome } from "../../../../service/admin";
import type { RunDetail, RunRow } from "./api";
import { nc } from "./copy";
import { countsAddUp, discardReasons, runActions, sumsByModel } from "./model";
import { describeFor, normalizeTarget, runTarget, SplitCounts, SubjectLine, VerdictLine } from "./parts";
import { RowsTable } from "./RowsTable";
import type { NormalizeContext } from "./Screen";

export function Runs({ ctx }: { ctx: NormalizeContext }) {
  const { l, reads, generation, subject } = ctx;
  const [selected, setSelected] = useState("");
  const [selectedState, setSelectedState] = useState("");
  const [opening, setOpening] = useState(false);
  const key = subject ? [subject.provider, subject.scope, subject.period].join("|") : "*";
  const list = usePaged((after, limit) => reads.runs(subject, after, limit), `runs${generation}:${key}`);
  const caps = useRead(() => reads.runs(null, 0, 1), "caps" + generation);
  return (
    <>
      <section className="pv-section" aria-labelledby="nz-run-title">
        <div className="pv-head">
          <h3 id="nz-run-title">{nc.runAction(l)}</h3>
          {subject && <button type="button" className="live-secondary" aria-expanded={opening} onClick={() => setOpening(!opening)}>{nc.runAction(l)}</button>}
        </div>
        {caps.read.state === "ready" && (
          <>
            <p className="pv-note">{nc.target(l)}: {nc.syntheticTarget(l)}</p>
            <TechnicalRef l={l} code={caps.read.data.target} />
            <p className="pv-note nz-caps">{nc.runNote(l, caps.read.data.sync.rows, caps.read.data.sync.mib)}</p>
          </>
        )}
        {!subject && <p className="pv-note">{nc.chooseSubject(l)}</p>}
        {subject && opening && <RunPanel ctx={ctx} onClose={() => setOpening(false)} />}
      </section>
      <div className={selected ? "pv-split pv-split-open" : "pv-split"}>
        <section className="pv-section pv-list" aria-labelledby="nz-runs">
          <h3 id="nz-runs" tabIndex={-1}>{nc.runs(l)}</h3>
          <ReadState l={l} title={nc.runs(l)} read={list.read} onRetry={list.reload}>
            {(data) => {
              const rows = data.rows.filter((r) => !r.evicted);
              return rows.length === 0 ? <p className="pv-empty">{nc.noRuns(l)}</p> : (
                <>
                  <PagedSummary l={l} list={data} summary={list.summary} />
                  <div className="live-table pv-table-wrap">
                    <table className="pv-table ik-table">
                      <caption className="visually-hidden">{nc.runs(l)}</caption>
                      <thead><tr>
                        <th scope="col">{nc.colRun(l)}</th><th scope="col">{nc.colInput(l)}</th><th scope="col">{nc.colState(l)}</th>
                        <th scope="col" className="pv-num">{nc.colCounts(l)}</th><th scope="col">{nc.colOpened(l)}</th>
                      </tr></thead>
                      <tbody>{rows.map((r) => <RunLine key={r.run} ctx={ctx} r={r} current={r.run === selected} onSelect={(id) => { setSelected(id); setSelectedState(r.state); }} />)}</tbody>
                    </table>
                  </div>
                  <PagedNav l={l} title={nc.runs(l)} list={data} go={list.go} />
                </>
              );
            }}
          </ReadState>
        </section>
        {selected && <RunPanelDetail ctx={ctx} id={selected} onClose={() => { setSelected(""); setSelectedState(""); requestAnimationFrame(() => document.getElementById("nz-runs")?.focus()); }} />}
      </div>
      {selected && selectedState === "closed" && <RowsTable ctx={ctx} id={selected} />}
    </>
  );
}

function RunLine({ ctx, r, current, onSelect }: { ctx: NormalizeContext; r: RunRow; current: boolean; onSelect: (id: string) => void }) {
  const { l } = ctx;
  return (
    <tr aria-current={current || undefined} className={current ? "live-selected" : undefined} data-standing={r.standing}>
      <td className="pv-first">
        <button type="button" className="service-button-link pv-open" aria-label={nc.open(l, r.run)} onClick={() => onSelect(r.run)}><Mono v={r.run} /></button>
        {current && <span className="list-tag">{pc.selected(l)}</span>}
        <span className="pv-sub live-strong">{nc.standing(l, r.standing)}</span>
        <span className="pv-sub">{nc.model(l, r.model)}</span>
      </td>
      <td data-label={nc.colInput(l)}><SubjectLine s={r} /><span className="pv-sub">{nc.manifest(l)} <Mono v={String(r.manifest)} /> · <Mono v={r.source_version} /> · {nc.revision(l)} <Mono v={String(r.revision)} /></span></td>
      <td data-label={nc.colState(l)}><span className="live-strong">{nc.state(l, r.state)}</span><span className="pv-sub">{nc.verdict(l, r.format)}</span><span className="pv-sub">{nc.verdict(l, r.billing)}</span></td>
      <td data-label={nc.colCounts(l)} className="pv-num"><bdi dir="ltr">{r.checked}</bdi><span className="pv-sub"><SplitCounts l={l} normal={r.normal} errors={r.errors} quarantined={r.quarantined} /></span></td>
      <td data-label={nc.colOpened(l)}><Stamp l={l} at={r.opened} /><span className="pv-sub">{nc.openedBy(l)} <Mono v={r.opener} /></span></td>
    </tr>
  );
}

function RunPanel({ ctx, onClose }: { ctx: NormalizeContext; onClose: () => void }) {
  const { l, api, subject, revision, onDone, onSignOut } = ctx;
  if (!subject) return null;
  return (
    <CommandPanel l={l} api={api} command="normalization.normalization_run" target={normalizeTarget} expected={revision} proposal={false} refusalTitle={nc.refusedTitle(l)}
      action={nc.runAction(l)} describe={describeFor(l, "normalization.normalization_run")} fixed={{ provider: subject.provider, scope: subject.scope, period: subject.period }}
      facts={[[nc.subject(l), <SubjectLine s={subject} />]]}
      fields={[
        { name: "run", label: nc.runId(l), kind: "id" },
        { name: "source_version", label: nc.sourceVersion(l), kind: "id" },
        { name: "manifest", label: nc.manifestNumber(l), kind: "id" },
        { name: "cost_field", label: nc.costField(l), kind: "id" },
        { name: "currency_field", label: nc.currencyField(l), kind: "id" },
        { name: "expected", label: nc.expected(l), kind: "text", required: false, hint: nc.expectedHint(l) },
      ]}
      onClose={onClose} onSignedOut={onSignOut}
      onDone={(out: Outcome) => { onClose(); onDone(nc.ran(l, out.fields.run ?? "", nc.state(l, out.fields.state ?? ""), nc.standing(l, out.fields.standing ?? ""))); }} />
  );
}

function RunPanelDetail({ ctx, id, onClose }: { ctx: NormalizeContext; id: string; onClose: () => void }) {
  const { l, reads, generation } = ctx;
  const got = useRead(() => reads.run(id), `run:${id}:${generation}`);
  return (
    <section className="pv-section pv-detail" aria-labelledby="nz-detail">
      <div className="pv-head">
        <h3 id="nz-detail" tabIndex={-1}>{nc.details(l)}</h3>
        <button type="button" className="live-secondary" onClick={onClose}>{nc.close(l)}</button>
      </div>
      <ReadState l={l} title={nc.details(l)} read={got.read} onRetry={got.reload}>
        {(r) => <RunFacts ctx={ctx} r={r} />}
      </ReadState>
    </section>
  );
}

function SumTable({ l, title, rows }: { l: NormalizeContext["l"]; title: string; rows: [string, string, string][] }) {
  return (
    <div className="nz-sums">
      <h4>{title}</h4>
      {rows.length === 0 ? <p className="pv-empty">{nc.noSums(l)}</p> : (
        <table className="pv-table">
          <caption className="visually-hidden">{title}</caption>
          <thead><tr><th scope="col">{nc.colField(l)}</th><th scope="col">{nc.colCurrency(l)}</th><th scope="col" className="pv-num">{nc.colSum(l)}</th></tr></thead>
          <tbody>{rows.map(([f, c, v]) => <tr key={f + c}><td className="pv-first"><Mono v={f} /></td><td data-label={nc.colCurrency(l)}><Mono v={c} /></td><td data-label={nc.colSum(l)} className="pv-num"><Mono v={v} /></td></tr>)}</tbody>
        </table>
      )}
    </div>
  );
}

export function RunFacts({ ctx, r }: { ctx: NormalizeContext; r: RunDetail }) {
  const { l, api, revision, onDone, onSignOut } = ctx;
  const can = runActions(r);
  const [open, setOpen] = useState("");
  const toggle = (name: string) => setOpen(open === name ? "" : name);
  const sums = sumsByModel(r.model, r.sums);
  const panel = (command: "normalization.normalization_close" | "normalization.normalization_abandon" | "normalization.normalization_discard" | "normalization.normalized_run_replace_propose",
    action: string, extra: Partial<Parameters<typeof CommandPanel>[0]>) => (
    <CommandPanel l={l} api={api} command={command} target={runTarget(r.run)} expected={revision} proposal={command === "normalization.normalized_run_replace_propose"}
      refusalTitle={nc.refusedTitle(l)} action={action} describe={describeFor(l, command)} facts={[[nc.colRun(l), <Mono v={r.run} />]]}
      onClose={() => setOpen("")} onSignedOut={onSignOut}
      onDone={() => { setOpen(""); onDone(command === "normalization.normalized_run_replace_propose" ? nc.proposed(l) : nc.done(l, action)); }} {...extra} />
  );
  return (
    <>
      <dl className="pv-facts nz-facts">
        <div className="pv-span"><dt>{nc.colRun(l)}</dt><dd><Mono v={r.run} /></dd></div>
        <div><dt>{nc.colState(l)}</dt><dd className="live-strong">{nc.state(l, r.state)}</dd></div>
        <div><dt>{nc.standingLabel(l)}</dt><dd className="live-strong">{nc.standing(l, r.standing)}</dd></div>
        <div><dt>{nc.target(l)}</dt><dd><Mono v={r.target} /><span className="pv-sub">{nc.model(l, r.model)}</span></dd></div>
        <div className="pv-span"><dt>{nc.colInput(l)}</dt><dd><SubjectLine s={r} /> · {nc.manifest(l)} <Mono v={String(r.manifest)} /></dd></div>
        <div className="pv-span"><dt>{nc.mapping(l)}</dt><dd><Mono v={r.provider} /> · <Mono v={r.source_version} /> · {nc.revision(l)} <Mono v={String(r.revision)} /></dd></div>
        <div className="pv-span"><dt>{nc.colCounts(l)}</dt><dd>{nc.counts(l, r.checked, r.normal, r.errors, r.quarantined)}{!countsAddUp(r) && <span className="pv-sub live-strong">{nc.countsDiffer(l)}</span>}</dd></div>
        <VerdictLine l={l} label={nc.formatVerdict(l)} v={r.format} />
        <VerdictLine l={l} label={nc.billingVerdict(l)} v={r.billing} />
        <div><dt>{nc.colOpened(l)}</dt><dd><Stamp l={l} at={r.opened} /></dd></div>
      </dl>
      <SumTable l={l} title={nc.costSums(l)} rows={sums.cost} />
      <SumTable l={l} title={nc.saleSums(l)} rows={sums.sale} />
      <div className="live-buttons nz-actions">
        {can.close && <button type="button" className="live-secondary" aria-expanded={open === "close"} onClick={() => toggle("close")}>{nc.closeRun(l)}</button>}
        {can.abandon && <button type="button" className="live-secondary" aria-expanded={open === "abandon"} onClick={() => toggle("abandon")}>{nc.abandonRun(l)}</button>}
        {can.discard && <button type="button" className="live-secondary" aria-expanded={open === "discard"} onClick={() => toggle("discard")}>{nc.discardRun(l)}</button>}
        {can.replace && <button type="button" className="live-secondary" aria-expanded={open === "replace"} onClick={() => toggle("replace")}>{nc.proposeReplace(l)}</button>}
      </div>
      {open === "close" && panel("normalization.normalization_close", nc.closeRun(l), {})}
      {open === "abandon" && panel("normalization.normalization_abandon", nc.abandonRun(l), {})}
      {open === "discard" && panel("normalization.normalization_discard", nc.discardRun(l), {
        note: <p>{nc.discardNote(l)}</p>,
        fields: [{ name: "reason", label: nc.reasonLabel(l), kind: "select", options: discardReasons.map((v) => ({ value: v, label: nc.discardReason(l, v) })) }],
      })}
      {open === "replace" && panel("normalization.normalized_run_replace_propose", nc.proposeReplace(l), { note: <p>{nc.replaceNote(l)}</p> })}
      {r.state !== "closed" && <p className="pv-note">{nc.rowsClosedOnly(l)}</p>}
    </>
  );
}
