import { useState } from "react";
import type { Locale } from "../../../../shared/types";
import { usePages } from "../../../organizations/pages/organizations/use-pages";
import type { Compared, FetchRow, FxReads, Key, ObservationRow, Policy, PolicyRow, Posting, Revision, Snapshot, SnapshotRow, Version } from "./api";
import { f } from "./copy";
import { keyText, money, pair, postingAmounts, rateText } from "./model";
import { Detail, Facts, Ltr, Paged, Table, useDetail, type Col } from "./parts";
import { c } from "./command-copy";
import { NewRate, NewSnapshot, PolicyRecord, RateActions, SnapshotActions, VersionActions } from "./Actions";
import { Button } from "../../../../shared/controls/Button";

type Props = { l: Locale; reads: FxReads; turn: number; onError: (e: unknown) => boolean };

const approversOf = (a: { decisions: { actor: string; verdict: string }[] }) => a.decisions.filter((d) => d.verdict === "approve").map((d) => d.actor);
const approvalText = (l: Locale, r: { approval: { approvers: string[] } | null }) => (r.approval ? f.approvedBy(l, r.approval.approvers.join(", ")) : "");
const openRow = (open: boolean) => (open ? "true" : undefined);
const numL = (label: string, text: string) => <td className="cell-num" data-label={label}><Ltr>{text}</Ltr></td>;

function check(l: Locale, c: Compared | null) {
  if (!c || c.source === "none") return f.checkNone(l);
  const ref = c.key ? `${pair(c.key.base, c.key.quote)} ${c.key.date} r${c.revision}` : c.source;
  return <>{f.checkAgainst(l, ref, c.bps)} <Ltr>{rateText(c.unit, c.key?.base ?? "", c.value, c.key?.quote ?? "")}</Ltr></>;
}

function OpenButton({ l, label, onOpen }: { l: Locale; label: string; onOpen: () => void }) {
  return <Button type="button" onClick={onOpen}>{f.open(l)}<span className="sr-only"> {label}</span></Button>;
}

function RevisionTable({ l, k, rows }: { l: Locale; k: Key; rows: Revision[] }) {
  const cols: Col[] = [{ label: f.colRevisions(l), col: "count" }, { label: f.colRate(l), num: true, col: "amount" }, { label: f.colState(l), col: "state" }, { label: f.colOrigin(l) }, { label: f.colBy(l) }, { label: f.colApproval(l) }, { label: f.colCheck(l) }];
  return (
    <Table cols={cols}>
      {rows.map((r) => (
        <tr key={r.revision}>
          <th scope="row"><Ltr>{`r${r.revision}`}</Ltr></th>
          {numL(f.colRate(l), rateText(r.unit, k.base, r.value, k.quote))}
          <td data-label={f.colState(l)}>{f.state(l, r.state)}{r.voided && <> · <Ltr>{r.voided.reason}</Ltr></>}</td>
          <td data-label={f.colOrigin(l)}><Ltr>{r.origin}</Ltr>{r.evidence && <> · <Ltr>{r.evidence}</Ltr></>}</td>
          <td data-label={f.colBy(l)}><Ltr>{r.recorder || "-"}</Ltr> <span className="cell-secondary"><Ltr>{r.recordedAt}</Ltr></span></td>
          <td data-label={f.colApproval(l)}>{approvalText(l, r) || f.none(l)}</td>
          <td data-label={f.colCheck(l)}>{check(l, r.approvedAgainst ?? r.recordedAgainst)}</td>
        </tr>
      ))}
    </Table>
  );
}

export function RatesView({ l, reads, turn, onError }: Props) {
  const [n, setN] = useState(0);
  const pager = usePages<ObservationRow>(`o|${turn}|${n}`, reads.observations, onError);
  const [open, setOpen] = useState<Key | null>(null);
  const openKey = open ? JSON.stringify(open) : null;
  const [state, retry] = useDetail(openKey, () => reads.observation(open!));
  const cols: Col[] = [{ label: f.colPair(l) }, { label: f.colDate(l), col: "date" }, { label: f.colSource(l) }, { label: f.colRate(l), num: true, col: "amount" }, { label: f.colState(l), col: "state" }, { label: f.colRevisions(l), num: true, col: "count" }, { label: f.details(l) }];
  return (
    <>
      <NewRate onDone={() => setN((x) => x + 1)} />
      <Paged l={l} pager={pager} cols={cols} empty={f.emptyView(l, "rates")} row={(r) => (
        <tr key={r.cursor} aria-current={openRow(openKey === JSON.stringify(r.key))}>
          <th scope="row"><Ltr>{pair(r.key.base, r.key.quote)}</Ltr></th>
          <td data-label={f.colDate(l)}><Ltr>{r.key.date}</Ltr></td>
          <td data-label={f.colSource(l)}><Ltr>{keyText(r.key)}</Ltr></td>
          {numL(f.colRate(l), rateText(r.latest.unit, r.key.base, r.latest.value, r.key.quote))}
          <td data-label={f.colState(l)}>{f.state(l, r.latest.state)}</td>
          {numL(f.colRevisions(l), String(r.revisions))}
          <td data-label={f.details(l)}><OpenButton l={l} label={`${pair(r.key.base, r.key.quote)} ${r.key.date}`} onOpen={() => setOpen(r.key)} /></td>
        </tr>
      )} />
      {open && (
        <Detail l={l} id="fx-rate-detail" title={<Ltr>{`${pair(open.base, open.quote)} · ${open.date} · ${keyText(open)}`}</Ltr>} state={state} onRetry={retry} onClose={() => setOpen(null)}>
          {(v) => (
            <>
              <h4>{f.revisionsTitle(l)}</h4>
              {v.revisions.length ? <RevisionTable l={l} k={open} rows={v.revisions} /> : <p className="live-empty">{f.notRecorded(l)}</p>}
              <RateActions k={open} revisions={v.revisions} onDone={() => { setN((x) => x + 1); retry(); }} />
              <h4>{f.attemptsTitle(l)}</h4>
              {v.attempts.length ? (
                <ul className="fx-plain">{v.attempts.map((a) => <li key={a.attempt}><Ltr>{`#${a.attempt}`}</Ltr> {f.state(l, a.outcome)}{a.failure && <> · <Ltr>{a.failure}</Ltr></>} · <Ltr>{a.recordedAt}</Ltr></li>)}</ul>
              ) : <p className="live-empty">{f.emptyView(l, "fetches")}</p>}
            </>
          )}
        </Detail>
      )}
    </>
  );
}

export function FetchesView({ l, reads, turn, onError }: Props) {
  const pager = usePages<FetchRow>(`f|${turn}`, reads.fetches, onError);
  const cols: Col[] = [{ label: f.colPair(l) }, { label: f.colDate(l), col: "date" }, { label: f.colSource(l) }, { label: f.colOutcome(l), col: "state" }, { label: f.colRate(l), num: true, col: "amount" }, { label: f.colFailure(l), col: "state" }, { label: f.colAttempts(l), num: true, col: "count" }, { label: f.colAt(l), col: "date" }];
  return (
    <Paged l={l} pager={pager} cols={cols} empty={f.emptyView(l, "fetches")} row={(r) => (
      <tr key={r.cursor}>
        <th scope="row"><Ltr>{pair(r.key.base, r.key.quote)}</Ltr></th>
        <td data-label={f.colDate(l)}><Ltr>{r.key.date}</Ltr></td>
        <td data-label={f.colSource(l)}><Ltr>{keyText(r.key)}</Ltr></td>
        <td data-label={f.colOutcome(l)}>{f.state(l, r.latest.outcome)}</td>
        {numL(f.colRate(l), rateText(r.latest.unit, r.key.base, r.latest.value, r.key.quote))}
        <td data-label={f.colFailure(l)}>{r.latest.failure ? <Ltr>{r.latest.failure}</Ltr> : f.none(l)}</td>
        {numL(f.colAttempts(l), String(r.attempts))}
        <td data-label={f.colAt(l)}><Ltr>{r.latest.recordedAt}</Ltr></td>
      </tr>
    )} />
  );
}

const scopeText = (l: Locale, a: PolicyRow["attributes"]) => `${f.state(l, a.level)}${a.key ? " " + a.key : ""}`;

export function VersionRows({ l, rows }: { l: Locale; rows: Version[] }) {
  const cols: Col[] = [{ label: f.colVersion(l), col: "count" }, { label: f.colEffective(l), col: "date" }, { label: f.colMethod(l) }, { label: f.colSpread(l), num: true, col: "count" }, { label: f.colFee(l), num: true, col: "count" }, { label: f.colQuoteMode(l), col: "state" }, { label: f.colQuantum(l), num: true, col: "count" }, { label: f.colAmountMode(l), col: "state" }, { label: f.colState(l) }, { label: f.colDigest(l), col: "state" }];
  return (
    <Table cols={cols}>
      {rows.map((v) => (
        <tr key={v.version}>
          <th scope="row"><Ltr>{`v${v.version}`}</Ltr></th>
          <td data-label={f.colEffective(l)}><Ltr>{v.effective}</Ltr></td>
          <td data-label={f.colMethod(l)}><Ltr>{[v.method, v.construction, v.rateSource && `${v.rateSource}/${v.series}`, v.value && `${v.unit}:${v.value}`].filter(Boolean).join(" · ")}</Ltr></td>
          {numL(f.colSpread(l), v.spread)}
          {numL(f.colFee(l), v.fee)}
          <td data-label={f.colQuoteMode(l)}><Ltr>{`${v.quoteMode} / ${v.quoteScale}`}</Ltr></td>
          {numL(f.colQuantum(l), v.quantum)}
          <td data-label={f.colAmountMode(l)}><Ltr>{v.amountMode}</Ltr></td>
          <td data-label={f.colState(l)}>{f.state(l, v.state)}{v.approvalRequest ? <> · {c.requestShort(l, v.approvalRequest.state, approversOf(v.approvalRequest))}</> : v.requested && <> · {f.requested(l)}</>}{v.approval && <> · {approvalText(l, v)}</>}{v.withdrawal && <> · {f.withdrawnBy(l, v.withdrawal.withdrawer)}</>}</td>
          <td data-label={f.colDigest(l)}><Ltr>{v.digest.slice(0, 12)}</Ltr></td>
        </tr>
      ))}
    </Table>
  );
}

export function PoliciesView({ l, reads, turn, onError }: Props) {
  const [n, setN] = useState(0);
  const pager = usePages<PolicyRow>(`p|${turn}|${n}`, reads.policies, onError);
  const [open, setOpen] = useState<string | null>(null);
  const [state, retry] = useDetail<Policy>(open, () => reads.policy(open!));
  const cols: Col[] = [{ label: f.colPolicy(l) }, { label: f.colScope(l) }, { label: f.colPurpose(l), col: "state" }, { label: f.colPair(l), col: "state" }, { label: f.colVersions(l), num: true, col: "count" }, { label: f.colLatest(l) }, { label: f.details(l) }];
  return (
    <>
      <PolicyRecord scope="policy-new" onDone={() => setN((x) => x + 1)} />
      <Paged l={l} pager={pager} cols={cols} empty={f.emptyView(l, "policies")} row={(p) => (
        <tr key={p.id} aria-current={openRow(open === p.id)}>
          <th scope="row"><Ltr>{p.id}</Ltr></th>
          <td data-label={f.colScope(l)}>{scopeText(l, p.attributes)}</td>
          <td data-label={f.colPurpose(l)}>{f.state(l, p.attributes.purpose)}</td>
          <td data-label={f.colPair(l)}><Ltr>{pair(p.attributes.source, p.attributes.target)}</Ltr></td>
          {numL(f.colVersions(l), String(p.versions))}
          <td data-label={f.colLatest(l)}><Ltr>{`v${p.latest.version} · ${p.latest.effective}`}</Ltr> {f.state(l, p.latest.state)}{p.latest.withdrawal && <> · {f.state(l, "withdrawn")}</>}</td>
          <td data-label={f.details(l)}><OpenButton l={l} label={p.id} onOpen={() => setOpen(p.id)} /></td>
        </tr>
      )} />
      {open && (
        <Detail l={l} id="fx-policy-detail" title={<Ltr>{open}</Ltr>} state={state} onRetry={retry} onClose={() => setOpen(null)}>
          {(p) => {
            const last = p.versions[p.versions.length - 1];
            const done = () => { setN((x) => x + 1); retry(); };
            return (
              <>
                <VersionRows l={l} rows={p.versions} />
                {last && <><h4>{f.latestVersion(l, last.version)}</h4><VersionActions id={p.id} attributes={p.attributes} v={last} onDone={done} /></>}
                <h4>{c.nextVersion(l)}</h4>
                <PolicyRecord key={last ? `${p.id}-${last.version}` : p.id} scope={`policy-next-${p.id}`} attributes={{ ...p.attributes, policy: p.id }} last={last} onDone={done} />
              </>
            );
          }}
        </Detail>
      )}
    </>
  );
}

function SnapshotBody({ l, s }: { l: Locale; s: Snapshot }) {
  const cols: Col[] = [{ label: f.colNeed(l) }, { label: f.colPair(l), col: "state" }, { label: f.colState(l), col: "state" }, { label: f.colPolicy(l) }, { label: f.colDateUsed(l), col: "date" }, { label: f.colQuoted(l), num: true, col: "amount" }, { label: f.colSales(l), num: true, col: "amount" }, { label: f.colFee(l), num: true, col: "count" }, { label: f.colAmountMode(l), col: "state" }];
  return (
    <>
      <Facts rows={[
        [f.colState(l), f.state(l, s.state)],
        [f.preparedBy(l), <><Ltr>{s.preparer}</Ltr> <Ltr>{s.preparedAt}</Ltr></>],
        [f.releasedBy(l), s.release ? <><Ltr>{s.release.releaser}</Ltr> <Ltr>{s.release.at}</Ltr></> : f.none(l)],
        [f.colDigest(l), <Ltr>{s.digest}</Ltr>],
      ]} />
      {s.withdrawal && <p>{f.withdrawnBy(l, s.withdrawal.withdrawer)} · <Ltr>{s.withdrawal.reason}</Ltr> · <Ltr>{s.withdrawal.at}</Ltr></p>}
      {s.held > 0 && <p>{f.heldCount(l, s.held)}</p>}
      {s.recheck && <p role="status">{s.recheck.hold ? f.recheckStuck(l) : f.recheckRunning(l, s.recheck.job, s.recheck.task)}</p>}
      {s.changed.length > 0 && <p>{f.changedNeeds(l)}: {s.changed.map((c) => <Ltr key={c}>{c}</Ltr>)}</p>}
      <h4>{f.entriesTitle(l)}</h4>
      <Table cols={cols}>
        {s.entries.map((e) => (
          <tr key={e.need.id}>
            <th scope="row">{f.state(l, e.need.purpose)} <Ltr>{[e.need.customer, e.need.contract, e.need.date].filter(Boolean).join(" · ")}</Ltr></th>
            <td data-label={f.colPair(l)}><Ltr>{pair(e.need.source, e.need.target)}</Ltr></td>
            <td data-label={f.colState(l)}>{f.state(l, e.kind)}{e.reason && <> · <Ltr>{e.reason}</Ltr></>}</td>
            <td data-label={f.colPolicy(l)}>{e.policy ? <Ltr>{`${e.policy} v${e.version}`}</Ltr> : f.none(l)}</td>
            <td data-label={f.colDateUsed(l)}><Ltr>{e.dateUsed}</Ltr></td>
            {numL(f.colQuoted(l), rateText(e.unit, e.need.source, e.quotedRate, e.need.target))}
            {numL(f.colSales(l), rateText(e.unit, e.need.source, e.salesRate, e.need.target))}
            {numL(f.colFee(l), e.fee)}
            <td data-label={f.colAmountMode(l)}><Ltr>{e.quantum ? `${e.amountMode} / ${e.quantum}` : e.amountMode}</Ltr></td>
          </tr>
        ))}
      </Table>
      <h4>{f.candidatesTitle(l)}</h4>
      {s.candidates.length ? <ul className="fx-plain">{s.candidates.map((c) => <li key={c.id}><Ltr>{c.id}</Ltr> · {f.state(l, c.state)}</li>)}</ul> : <p className="live-empty">{f.noCandidates(l)}</p>}
    </>
  );
}

export function SnapshotsView({ l, reads, turn, onError }: Props) {
  const [n, setN] = useState(0);
  const pager = usePages<SnapshotRow>(`s|${turn}|${n}`, reads.snapshots, onError);
  const [open, setOpen] = useState<string | null>(null);
  const [state, retry] = useDetail<Snapshot>(open, () => reads.snapshot(open!));
  const cols: Col[] = [{ label: f.colSnapshot(l) }, { label: f.colState(l), col: "state" }, { label: f.colDigest(l), col: "state" }, { label: f.details(l) }];
  return (
    <>
      <NewSnapshot onDone={() => setN((x) => x + 1)} />
      <Paged l={l} pager={pager} cols={cols} empty={f.emptyView(l, "snapshots")} row={(s) => (
        <tr key={s.id} aria-current={openRow(open === s.id)}>
          <th scope="row"><Ltr>{s.id}</Ltr></th>
          <td data-label={f.colState(l)}>{f.state(l, s.state)}</td>
          <td data-label={f.colDigest(l)}><Ltr>{s.digest.slice(0, 12)}</Ltr></td>
          <td data-label={f.details(l)}><OpenButton l={l} label={s.id} onOpen={() => setOpen(s.id)} /></td>
        </tr>
      )} />
      {open && (
        <Detail l={l} id="fx-snapshot-detail" title={<Ltr>{open}</Ltr>} state={state} onRetry={retry} onClose={() => setOpen(null)}>
          {(s) => <><SnapshotBody l={l} s={s} /><SnapshotActions s={s} onDone={() => { setN((x) => x + 1); retry(); }} /></>}
        </Detail>
      )}
    </>
  );
}

export function PostingLines({ l, p }: { l: Locale; p: Posting }) {
  const heads = postingAmounts(p, { source: "", billing: "", accounting: "" }).map((a) => `${f.part(l, a.part)} (${a.currency})`);
  const cols: Col[] = [{ label: f.colLine(l) }, ...heads.map((label): Col => ({ label, num: true, col: "amount" }))];
  return (
    <Table cols={cols}>
      {p.lines.map((line) => (
        <tr key={line.line}>
          <th scope="row"><Ltr>{line.line}</Ltr></th>
          {postingAmounts(p, line).map((a, i) => <td key={a.part} className="cell-num" data-label={heads[i]}><Ltr>{money(a.currency, a.amount)}</Ltr></td>)}
        </tr>
      ))}
    </Table>
  );
}

export function PostingsView({ l, reads, turn, onError }: Props) {
  const pager = usePages<Posting>(`t|${turn}`, reads.postings, onError);
  const [open, setOpen] = useState<string | null>(null);
  const chosen = pager.rows.find((p) => p.document === open);
  const cols: Col[] = [{ label: f.colDocument(l) }, { label: f.colCurrencies(l), col: "state", ltr: true }, { label: f.colBillingTotal(l), num: true, col: "amount" }, { label: f.colBooksTotal(l), num: true, col: "amount" }, { label: f.colDifference(l), num: true, col: "amount" }, { label: f.colSnapshot(l) }, { label: f.colState(l), col: "state" }, { label: f.details(l) }];
  return (
    <>
      <p className="fx-note">{f.postingNote(l)} {f.postingBound(l)}</p>
      <Paged l={l} pager={pager} cols={cols} empty={f.emptyView(l, "postings")} row={(p) => (
        <tr key={p.document} aria-current={openRow(open === p.document)}>
          <th scope="row"><Ltr>{p.document}</Ltr></th>
          <td data-label={f.colCurrencies(l)}><Ltr>{`${p.sourceCurrency} → ${p.billingCurrency} → ${p.booksCurrency}`}</Ltr></td>
          {numL(f.colBillingTotal(l), money(p.billingCurrency, p.billingTotal))}
          {numL(f.colBooksTotal(l), money(p.booksCurrency, p.accountingTotal))}
          {numL(f.colDifference(l), money(p.booksCurrency, p.accountingDifference))}
          <td data-label={f.colSnapshot(l)}><Ltr>{p.snapshot}</Ltr></td>
          <td data-label={f.colState(l)}>{f.state(l, p.state)}</td>
          <td data-label={f.details(l)}><OpenButton l={l} label={p.document} onOpen={() => setOpen(p.document)} /></td>
        </tr>
      )} />
      {chosen && (
        <Detail l={l} id="fx-posting-detail" title={<Ltr>{chosen.document}</Ltr>} state={{ status: "ready", value: chosen }} onRetry={() => undefined} onClose={() => setOpen(null)}>
          {(p) => (
            <>
              <Facts rows={[[f.colCandidate(l), <Ltr>{p.candidate}</Ltr>], [f.colSnapshot(l), <Ltr>{p.snapshot}</Ltr>], [f.colNeed(l), <Ltr>{p.need}</Ltr>]]} />
              <PostingLines l={l} p={p} />
            </>
          )}
        </Detail>
      )}
    </>
  );
}
