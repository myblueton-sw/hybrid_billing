import { useEffect, useRef, useState } from "react";
import type { Locale } from "../../../../shared/types";
import type { Outcome } from "../../../../service/admin";
import { downloadItem, type BundleDetail, type ItemRow } from "../../../../shared/preservation/api";
import { pc } from "../../../../shared/preservation/copy";
import { CommandPanel, type Fact } from "../../../../shared/preservation/CommandPanel";
import { Copies, Mono, Pair, PagedNav, PagedSummary, ReadState, Stamp, Yes, usePaged, useRead } from "../../../../shared/preservation/parts";
import { bundleActions, downloadable, lossReasonOf, purgeReasons, target } from "../../../../shared/preservation/model";
import type { Context } from "./Preservation";
import { Button } from "../../../../shared/controls/Button";

type Action = "hold" | "extend" | "purge" | "shorten" | "reproduce";

export function BundlePanel({ ctx, id, onClose }: { ctx: Context; id: string; onClose: () => void }) {
  const { l, reads, generation } = ctx;
  const got = useRead(() => reads.bundle(id), id + "\u0000" + generation);
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => { heading.current?.focus(); }, [id]);
  return (
    <section className="pv-section pv-detail" aria-labelledby="pv-detail-title">
      <div className="pv-head">
        <h3 id="pv-detail-title" ref={heading} tabIndex={-1}>{pc.bundle(l)} <Mono v={id} /></h3>
        <Button onClick={onClose}>{pc.close(l)}</Button>
      </div>
      <ReadState l={l} title={pc.bundle(l)} read={got.read} onRetry={got.reload}>
        {(b) => <Detail ctx={ctx} b={b} />}
      </ReadState>
    </section>
  );
}

function Detail({ ctx, b }: { ctx: Context; b: BundleDetail }) {
  const { l } = ctx;
  return (
    <>
      <dl className="pv-facts pv-facts-grid">
        <div><dt>{pc.factVerdict(l)}</dt><dd className="live-strong">{pc.verdict(l, b.verdict)}</dd></div>
        <div><dt>{pc.factRerun(l)}</dt><dd>{pc.rerun(l, b.rerun)}</dd></div>
        <div><dt>{pc.factState(l)}</dt><dd>{pc.bundleState(l, b.state)}</dd></div>
        <div><dt>{pc.factRetained(l)}</dt><dd><Stamp l={l} at={b.retained_until} /></dd></div>
        <div><dt>{pc.factConfirmed(l)}</dt><dd><Stamp l={l} at={b.confirmed_at} /></dd></div>
        <div><dt>{pc.factCurrent(l)}</dt><dd><Yes l={l} v={b.current} /></dd></div>
        <div><dt>{pc.factProtected(l)}</dt><dd><Yes l={l} v={b.protected} /></dd></div>
        <div><dt>{pc.factHolds(l)}</dt><dd>{b.hold_ids.length === 0 ? pc.none(l) : b.hold_ids.map((h) => <span key={h} className="pv-chipless"><Mono v={h} /></span>)}</dd></div>
        <div><dt>{pc.factRetentionHold(l)}</dt><dd>{pc.externalHold(l, b.retention_holds)}</dd></div>
        <div><dt>{pc.factLinks(l)}</dt><dd><Yes l={l} v={b.links_verified} /></dd></div>
        <div><dt>{pc.factGapRule(l)}</dt><dd>{pc.gapRule(l, b.open_gap_rule)}</dd></div>
        <div><dt>{pc.colCustomer(l)}</dt><dd><Pair a={b.customer} b={b.period} /></dd></div>
        <div className="pv-span"><dt>{pc.factTarget(l)}</dt><dd><Mono v={b.target} /></dd></div>
        <div className="pv-span"><dt>{pc.factDigest(l)}</dt><dd><details className="audit-fold"><summary>{l==="ko"?"감사 상세":l==="ar"?"تفاصيل التدقيق":"Audit details"}</summary><Mono v={b.digest} /></details></dd></div>
        {b.supersedes && <div><dt>{pc.factSupersedes(l)}</dt><dd><Mono v={b.supersedes} /></dd></div>}
        {b.superseded_by && <div><dt>{pc.factSupersededBy(l)}</dt><dd><Mono v={b.superseded_by} /></dd></div>}
        {(b.correction || b.superseded_reason) && <div><dt>{pc.factCorrection(l)}</dt><dd><Mono v={b.superseded_reason || b.correction} /></dd></div>}
        {b.shortened_at && <div><dt>{pc.factShortened(l)}</dt><dd><Stamp l={l} at={b.shortened_at} /> ← <Stamp l={l} at={b.shortened_from} /></dd></div>}
        {b.purge_reason && <div><dt>{pc.factPurge(l)}</dt><dd>{pc.purgeReason(l, b.purge_reason)}</dd></div>}
      </dl>
      <Actions ctx={ctx} b={b} />
      <div className="pv-pair">
        <Refs l={l} title={pc.broken(l)} total={b.broken_total} rows={b.broken.map((x) => ({ key: x.role + x.artifact, role: x.role, artifact: x.artifact, note: pc.cause(l, x.cause) + (x.loss_reason ? " · " + pc.loss(l, lossReasonOf(x.loss_reason)) : "") }))} />
        <Refs l={l} title={pc.atRisk(l)} lead={pc.atRiskLead(l)} total={b.at_risk_total} rows={b.at_risk.map((x) => ({ key: x.role + x.artifact, role: x.role, artifact: x.artifact, note: "" }))} />
      </div>
      <div className="pv-pair">
        <section aria-labelledby="pv-bound">
          <h4 id="pv-bound">{pc.boundGaps(l)}</h4>
          {b.bound_gaps.length === 0 ? <p className="pv-empty">{pc.noneListed(l)}</p> : (
            <ul className="pv-refs">{b.bound_gaps.map((g) => <li key={g.gap_id}><Mono v={g.gap_id} /> {pc.gapState(l, g.state)}{g.closed_with && <> · <Mono v={g.closed_with} /></>}</li>)}</ul>
          )}
          {b.bound_total > b.bound_gaps.length && <p className="pv-sub">{pc.shownOf(l, b.bound_gaps.length, b.bound_total)}</p>}
        </section>
        <section aria-labelledby="pv-open">
          <h4 id="pv-open">{pc.openGaps(l)}</h4>
          {b.open_gaps.items.length === 0 ? <p className="pv-empty">{pc.noneListed(l)}</p> : <ul className="pv-refs">{b.open_gaps.items.map((g) => <li key={g}><Mono v={g} /></li>)}</ul>}
          {b.open_gaps.total > b.open_gaps.items.length && <p className="pv-sub">{pc.shownOf(l, b.open_gaps.items.length, b.open_gaps.total)}</p>}
        </section>
      </div>
      <Items ctx={ctx} b={b} />
    </>
  );
}

function Refs({ l, title, lead, total, rows }: { l: Locale; title: string; lead?: string; total: number; rows: { key: string; role: string; artifact: string; note: string }[] }) {
  return (
    <section aria-label={title}>
      <h4>{title}: {total}</h4>
      {lead && <p className="pv-sub">{lead}</p>}
      {rows.length === 0 ? <p className="pv-empty">{pc.noneListed(l)}</p> : (
        <ul className="pv-refs">{rows.map((r) => <li key={r.key}>{pc.role(l, r.role)} <Mono v={r.artifact} />{r.note && <span className="pv-sub">{r.note}</span>}</li>)}</ul>
      )}
      {total > rows.length && <p className="pv-sub">{pc.shownOf(l, rows.length, total)}</p>}
    </section>
  );
}

function Actions({ ctx, b }: { ctx: Context; b: BundleDetail }) {
  const { l, api, onDone, onSignOut } = ctx;
  const [open, setOpen] = useState<Action | null>(null);
  const [result, setResult] = useState<Record<string, string> | null>(null);
  const can = bundleActions(b);
  const t = target.bundle(b.bundle_id);
  const facts: Fact[] = [[pc.colBundle(l), <Mono v={b.bundle_id} />], [pc.factRetained(l), <Stamp l={l} at={b.retained_until} />]];
  const finish = (what: string) => (out: Outcome) => {
    setOpen(null);
    if (out.state === "proposed") onDone(pc.proposed(l, out.fields.proposal ?? ""));
    else if (out.fields.hold) onDone(pc.holdPlaced(l, out.fields.hold, out.fields.exposed ?? "0", out.fields.copies ?? "0"));
    else onDone(pc.done(l, what));
  };
  const button = (what: Action, label: string, enabled: boolean) => enabled && (
    <Button aria-expanded={open === what} onClick={() => { setResult(null); setOpen(open === what ? null : what); }}>{label}</Button>
  );
  if (b.state !== "confirmed") return null;
  return (
    <section className="pv-actions" aria-labelledby="pv-actions">
      <h4 id="pv-actions">{pc.actions(l)}</h4>
      <p className="pv-sub">{pc.actionsLead(l)}</p>
      <div className="live-buttons">
        {button("hold", pc.placeHold(l), can.hold)}
        {button("extend", pc.extend(l), can.extend)}
        {button("purge", pc.purge(l), can.purge)}
        {button("shorten", pc.shorten(l), can.shorten)}
        {button("reproduce", pc.reproduce(l), can.reproduce)}
      </div>
      {!can.purge && <p className="pv-sub">{pc.purgeBlocked(l)}</p>}
      {!can.shorten && <p className="pv-sub">{pc.shortenOnly(l)}</p>}
      {open === "hold" && <CommandPanel l={l} api={api} command="preservation.place_hold" target={t} action={pc.placeHold(l)} facts={facts} note={<p>{pc.holdNote(l)}</p>}
        fields={[{ name: "reason", label: pc.field.holdReason(l), kind: "id" }]} onClose={() => setOpen(null)} onSignedOut={onSignOut} onDone={finish(pc.placeHold(l))} />}
      {open === "extend" && <CommandPanel l={l} api={api} command="preservation.extend" target={t} action={pc.extend(l)} facts={facts}
        fields={[{ name: "until", label: pc.field.until(l), kind: "datetime", hint: pc.field.untilHint(l) }]} onClose={() => setOpen(null)} onSignedOut={onSignOut} onDone={finish(pc.extend(l))} />}
      {open === "purge" && <CommandPanel l={l} api={api} command="preservation.purge" target={t} action={pc.purge(l)} facts={facts} note={<p>{pc.irreversible(l)}</p>}
        fields={[{ name: "reason", label: pc.field.purgeReason(l), kind: "select", options: purgeReasons.map((r) => ({ value: r, label: pc.purgeReason(l, r) })) }]}
        onClose={() => setOpen(null)} onSignedOut={onSignOut} onDone={finish(pc.purge(l))} />}
      {open === "shorten" && <CommandPanel l={l} api={api} command="preservation.propose_shorten" target={t} action={pc.shorten(l)} facts={facts} note={<p>{pc.irreversible(l)}</p>}
        onClose={() => setOpen(null)} onSignedOut={onSignOut} onDone={finish(pc.shorten(l))} />}
      {open === "reproduce" && <CommandPanel l={l} api={api} command="preservation.reproduce" target={t} action={pc.reproduce(l)} facts={facts} note={<p>{pc.reproduceNote(l)}</p>}
        fields={[{ name: "within", label: pc.field.within(l), kind: "id", required: false, hint: pc.field.withinHint(l) }]} onClose={() => setOpen(null)} onSignedOut={onSignOut}
        onDone={(out) => { setOpen(null); setResult(out.fields); }} />}
      {result && <Reproduced l={l} r={result} />}
    </section>
  );
}

function Reproduced({ l, r }: { l: Locale; r: Record<string, string> }) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => { ref.current?.focus(); }, [r]);
  return (
    <div className="live-note-rule pv-result" role="status" tabIndex={-1} ref={ref}>
      <h4>{pc.reproduceResult(l)}</h4>
      <dl className="pv-facts">
        <div><dt>{pc.colState(l)}</dt><dd className="live-strong">{pc.outcome(l, r.outcome ?? "")}</dd></div>
        <div><dt>{pc.factRerun(l)}</dt><dd>{pc.reproduceContext(l, r.context ?? "")}{r.within && <> · <Mono v={r.within} /></>}</dd></div>
        {r.reason && <div><dt>{pc.colReason(l)}</dt><dd>{pc.outcomeReason(l, r.reason)}</dd></div>}
        {r.step && <div><dt>{pc.step(l)}</dt><dd><Mono v={r.step} /></dd></div>}
        {r.artifact && <div><dt>{pc.colArtifact(l)}</dt><dd><Mono v={r.artifact} /></dd></div>}
        {r.want && <div className="pv-span"><dt>{pc.expected(l)}</dt><dd><Mono v={r.want} /></dd></div>}
        {r.got && <div className="pv-span"><dt>{pc.got(l)}</dt><dd><Mono v={r.got} /></dd></div>}
      </dl>
    </div>
  );
}

function Items({ ctx, b }: { ctx: Context; b: BundleDetail }) {
  const { l, reads, generation } = ctx;
  const list = usePaged((after, limit) => reads.items(b.bundle_id, after, limit), b.bundle_id + "\u0000" + generation);
  return (
    <section className="pv-items" aria-labelledby="pv-items">
      <h4 id="pv-items">{pc.items(l)}</h4>
      <ReadState l={l} title={pc.items(l)} read={list.read} onRetry={list.reload}>
        {(data) => data.page.total === 0 ? <p className="pv-empty">{pc.noItems(l)}</p> : (
          <>
            <PagedSummary l={l} list={data} summary={list.summary} />
            <div className="live-table pv-table-wrap">
              <table className="pv-table pv-items-table">
                <caption className="visually-hidden">{pc.items(l)}</caption>
                <thead><tr>
                  <th scope="col">{pc.colArtifact(l)}</th><th scope="col">{pc.colDigest(l)}</th><th scope="col" className="pv-num">{pc.colSize(l)}</th>
                  <th scope="col">{pc.colCopies(l)}</th><th scope="col">{pc.colAction(l)}</th>
                </tr></thead>
                <tbody>{data.rows.map((item) => <ItemLine key={item.role + item.artifact} ctx={ctx} bundle={b.bundle_id} item={item} />)}</tbody>
              </table>
            </div>
            <PagedNav l={l} title={pc.items(l)} list={data} go={list.go} />
          </>
        )}
      </ReadState>
    </section>
  );
}

function ItemLine({ ctx, bundle, item }: { ctx: Context; bundle: string; item: ItemRow }) {
  const { l, session } = ctx;
  const [state, setState] = useState<{ kind: "idle" | "busy" | "done" | "failed"; digest?: string }>({ kind: "idle" });
  const can = downloadable(item);
  const save = async () => {
    setState({ kind: "busy" });
    try {
      const got = await downloadItem(session.csrf, bundle, item.role, item.artifact);
      const url = URL.createObjectURL(got.blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = item.artifact;
      a.click();
      setTimeout(() => URL.revokeObjectURL(url), 0);
      setState({ kind: "done", digest: got.digest });
    } catch {
      setState({ kind: "failed" });
    }
  };
  return (
    <tr data-role={item.role}>
      <td className="pv-first">
        <span className="pv-role">{pc.role(l, item.role)}</span>
        <Mono v={item.artifact} />
        <span className="pv-sub">{pc.colVersion(l)}: <Mono v={item.version} /></span>
        {item.restricted && <span className="pv-sub live-strong">{pc.restricted(l)}</span>}
        {item.state === "deleted" && <span className="pv-sub live-strong">{pc.deleted(l)}</span>}
      </td>
      <td data-label={pc.colDigest(l)}><Mono v={item.digest} /></td>
      <td data-label={pc.colSize(l)} className="pv-num"><bdi dir="ltr">{item.size}</bdi></td>
      <td data-label={pc.colCopies(l)}><Copies l={l} instances={item.instances} /></td>
      <td data-label={pc.colAction(l)}>
        {can ? <Button busy={state.kind === "busy"} aria-label={pc.downloadItem(l, item.artifact)} onClick={() => void save()}>{state.kind === "busy" ? pc.downloading(l) : pc.download(l)}</Button>
          : <span className="pv-sub">{pc.notHeld(l)}</span>}
        {state.kind === "done" && <span className="pv-sub" role="status">{pc.downloaded(l, "")}<Mono v={state.digest ?? ""} /></span>}
        {state.kind === "failed" && <span className="pv-sub live-strong" role="alert">{pc.downloadFailed(l)}</span>}
      </td>
    </tr>
  );
}
