import { useMemo, useState } from "react";
import { pc } from "../../../../shared/preservation/copy";
import { Mono, PagedNav, PagedSummary, ReadState, Stamp, usePaged, useRead } from "../../../../shared/preservation/parts";
import { intakeReads, type ArtifactDetail, type ArtifactRow } from "../imports-service/api";
import { ic } from "../imports-service/copy";
import { fileActions } from "../imports-service/model";
import { Checks, DownloadButton, SubjectCell } from "../imports-service/Files";
import type { IntakeContext } from "../imports-service/Screen";
import type { Context } from "./Preservation";
import "../imports-service/intake.css";
import { Button } from "../../../../shared/controls/Button";
import { StatusBadge } from "../../../../shared/controls/StatusBadge";

export function SourceOriginals({ ctx }: { ctx: Context }) {
  const { l, api, session, onSignOut, onDone, generation } = ctx;
  const reads = useMemo(() => intakeReads(api), [api]);
  const intake: IntakeContext = { l, api, reads, session, onSignOut, onDone, generation, subject: null, setSubject: () => undefined, revision: async () => (await reads.proposals()).revision };
  const [selected, setSelected] = useState("");
  const list = usePaged((after, limit) => reads.artifacts(null, after, limit), "originals" + generation);
  return (
    <div className={selected ? "pv-split pv-split-open ik-live" : "pv-split ik-live"}>
      <section className="pv-section pv-list" aria-labelledby="so-files">
        <h3 id="so-files" tabIndex={-1}>{ic.originals(l)}</h3>
        <p className="pv-note">{ic.originalsLead(l)}</p>
        <ReadState l={l} title={ic.originals(l)} read={list.read} onRetry={list.reload}>
          {(data) => data.page.total === 0 ? <p className="pv-empty">{ic.noFiles(l)}</p> : (
            <>
              <PagedSummary l={l} list={data} summary={list.summary} />
              <div className="live-table pv-table-wrap">
                <table className="pv-table ik-table">
                  <caption className="visually-hidden">{ic.originals(l)}</caption>
                  <thead><tr><th scope="col">{ic.colFile(l)}</th><th scope="col">{ic.colDocument(l)}</th><th scope="col">{ic.colState(l)}</th><th scope="col">{ic.colReceived(l)}</th></tr></thead>
                  <tbody>{data.rows.map((a) => <Line key={a.id} l={l} a={a} current={a.id === selected} onSelect={setSelected} />)}</tbody>
                </table>
              </div>
              <PagedNav l={l} title={ic.originals(l)} list={data} go={list.go} />
            </>
          )}
        </ReadState>
        {!selected && <p className="pv-note">{ic.chooseFile(l)}</p>}
      </section>
      {selected && <Detail ctx={intake} id={selected} onClose={() => { setSelected(""); requestAnimationFrame(() => document.getElementById("so-files")?.focus()); }} />}
    </div>
  );
}

function Line({ l, a, current, onSelect }: { l: Context["l"]; a: ArtifactRow; current: boolean; onSelect: (id: string) => void }) {
  return (
    <tr aria-current={current || undefined} className={current ? "live-selected" : undefined}>
      <td className="pv-first">
        <Button className="pv-open" aria-label={ic.open(l, a.id)} onClick={() => onSelect(a.id)}><Mono v={a.id} /></Button>
        {current && <StatusBadge className="list-tag-badge">{pc.selected(l)}</StatusBadge>}
        <span className="pv-sub">{a.role === "derived" ? ic.extraction(l) : ic.original(l)}</span>
        <span className="pv-sub"><SubjectCell a={a} /></span>
      </td>
      <td data-label={ic.colDocument(l)}><Mono v={a.document} /><span className="pv-sub">{ic.revision(l)} <bdi dir="ltr">{a.revision}</bdi></span></td>
      <td data-label={ic.colState(l)}><span className="live-strong">{ic.state(l, a.state)}</span>{a.unavailable && <span className="pv-sub live-strong">{ic.notHeld(l)}</span>}</td>
      <td data-label={ic.colReceived(l)}><Stamp l={l} at={a.registered} /></td>
    </tr>
  );
}

function Detail({ ctx, id, onClose }: { ctx: IntakeContext; id: string; onClose: () => void }) {
  const { l, reads, generation } = ctx;
  const got = useRead(() => reads.artifact(id), `so:${id}:${generation}`);
  return (
    <section className="pv-section pv-detail" aria-labelledby="so-detail">
      <div className="pv-head">
        <h3 id="so-detail" tabIndex={-1}><Mono v={id} /></h3>
        <Button onClick={onClose}>{ic.close(l)}</Button>
      </div>
      <ReadState l={l} title={ic.details(l)} read={got.read} onRetry={got.reload}>
        {(a) => <Items ctx={ctx} a={a} />}
      </ReadState>
    </section>
  );
}

function Items({ ctx, a }: { ctx: IntakeContext; a: ArtifactDetail }) {
  const { l } = ctx;
  const can = fileActions(a);
  const blind = a.role === "derived" && !a.verified;
  return (
    <>
      <section className="ik-item" aria-labelledby="so-original">
        <h4 id="so-original">{a.role === "derived" ? ic.extraction(l) : ic.original(l)}</h4>
        <dl className="pv-facts ik-facts">
          <div className="pv-span"><dt>{ic.colSubject(l)}</dt><dd><SubjectCell a={a} /></dd></div>
          <div className="pv-span"><dt>{ic.colDigest(l)}</dt><dd><details className="audit-fold"><summary>{l==="ko"?"감사 상세":l==="ar"?"تفاصيل التدقيق":"Audit details"}</summary><span className="ik-digest"><Mono v={a.bytes} /></span></details></dd></div>
          <div><dt>{ic.colSize(l)}</dt><dd><bdi dir="ltr">{a.size}</bdi></dd></div>
          <div><dt>{ic.colState(l)}</dt><dd className="live-strong">{ic.state(l, a.state)}</dd></div>
          <div className="pv-span"><dt>{ic.colChecks(l)}</dt><dd><Checks l={l} a={a} /></dd></div>
          {a.role === "derived" && <div><dt>{ic.original(l)}</dt><dd><Mono v={a.original} /></dd></div>}
        </dl>
        {can.download ? <DownloadButton ctx={ctx} id={a.id} /> : a.role === "original" ? <p className="pv-note live-strong">{ic.notHeld(l)}</p> : null}
      </section>
      {a.role === "derived" && (
        <section className="ik-item" aria-labelledby="so-verifier">
          <h4 id="so-verifier">{ic.sideBySide(l)}</h4>
          <dl className="pv-facts ik-facts">
            <div><dt>{ic.method(l)}</dt><dd><Mono v={a.method} /> · <Mono v={a.extractor} /></dd></div>
            <div><dt>{ic.verifiedBy(l)}</dt><dd>{a.verification ? <Mono v={a.verification.verifier} /> : ic.notVerified(l)}</dd></div>
            {a.verification && <div><dt>{ic.evidence(l)}</dt><dd><Mono v={a.verification.evidence} /></dd></div>}
            {a.verification && <div><dt>{ic.verified(l)}</dt><dd><Stamp l={l} at={a.verification.at} /></dd></div>}
          </dl>
        </section>
      )}
      <section className="ik-item" aria-labelledby="so-safe">
        <h4 id="so-safe">{ic.safeView(l)}</h4>
        <p className="pv-note">{ic.safeLead(l)}</p>
        {blind ? <p className="pv-empty">{ic.safeRefused(l)}</p> : a.rows === 0 ? <p className="pv-empty">{ic.noRows(l)}</p> : <SafeRows ctx={ctx} id={a.id} />}
      </section>
      <section className="ik-item" aria-labelledby="so-machine">
        <h4 id="so-machine">{ic.machine(l)}</h4>
        <p className="pv-note">{ic.machineLead(l)}</p>
        <dl className="pv-facts ik-facts">
          <div><dt>{ic.colRows(l)}</dt><dd><bdi dir="ltr">{a.rows}</bdi></dd></div>
          <div className="pv-span"><dt>{ic.colDigest(l)}</dt><dd><span className="ik-digest"><Mono v={a.digest} /></span></dd></div>
        </dl>
      </section>
    </>
  );
}

function SafeRows({ ctx, id }: { ctx: IntakeContext; id: string }) {
  const { l, reads } = ctx;
  const list = usePaged(async (after, limit) => {
    const v = await reads.safeView(id, after, limit);
    const next = after + v.rows.length < v.total ? after + v.rows.length : null;
    return { page: { total: v.total, after, limit, next }, rows: v.rows };
  }, "safe:" + id);
  return (
    <ReadState l={l} title={ic.safeView(l)} read={list.read} onRetry={list.reload}>
      {(data) => (
        <>
          <PagedSummary l={l} list={data} summary={list.summary} />
          <div className="live-table pv-table-wrap">
            <table className="pv-table">
              <caption className="visually-hidden">{ic.safeView(l)}</caption>
              <thead><tr><th scope="col">{ic.colLocator(l)}</th><th scope="col">{ic.colKey(l)}</th><th scope="col" className="pv-num">{ic.colAmount(l)}</th><th scope="col">{ic.colCurrency(l)}</th></tr></thead>
              <tbody>
                {data.rows.map((r) => (
                  <tr key={r.locator + r.key}>
                    <td className="pv-first"><Mono v={r.locator} /></td>
                    <td data-label={ic.colKey(l)}><Mono v={r.key} /></td>
                    <td data-label={ic.colAmount(l)} className="pv-num"><Mono v={r.amount} /></td>
                    <td data-label={ic.colCurrency(l)}><Mono v={r.currency} /></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <PagedNav l={l} title={ic.safeView(l)} list={data} go={list.go} />
        </>
      )}
    </ReadState>
  );
}
