import { useState } from "react";
import type { Locale } from "../../../../shared/types";
import type { AdminClient, CommandId } from "../../../../service/admin";
import { Button } from "../../../../shared/controls/Button";
import { CommandPanel, type Fact } from "../../../../shared/preservation/CommandPanel";
import "../../../identity/pages/users/live.css";
import "../../../../shared/preservation/preservation.css";
import type { Run } from "./runs-api";
import { closeControls, type Gate } from "./runs-model";
import { refusalCode } from "./runs-read";
import { c, refusalText } from "./runs-copy";
import { Fill, Id, Ltr, when } from "./RunParts";


export const revisionOf = (api: AdminClient) => async () => String((await api.read("/normalization/runs?limit=1")).revision ?? "");

export const describeRefusal = (l: Locale) => (err: unknown) => {
  const code = refusalCode(err);
  return code ? refusalText(l, code) : "";
};

type Kind = "propose" | "approve" | "withdraw";
const commandOf: Record<Kind, CommandId> = { propose: "bill_run.close_propose", approve: "bill_run.close_approve", withdraw: "bill_run.close_withdraw" };

export type Blocking = { contract: string; title: string; href: string; held: boolean };

const shownNames = 5;

function Who({ l, list, partial }: { l: Locale; list: readonly Blocking[]; partial: boolean }) {
  const shown = list.slice(0, shownNames);
  return (
    <>
      {shown.map((b, i) => <span key={b.contract}>{i > 0 && ", "}<a href={b.href} dir="auto">{b.title}</a></span>)}
      {list.length > shownNames && <> {c.moreCustomers(l, list.length - shownNames)}</>}
      {partial && <> {c.moreUnloaded(l)}</>}
    </>
  );
}

function Gated({ id, label, gate, l, onOpen, variant, blocking = [], partial = false }: { id: string; label: string; gate: Gate; l: Locale; onOpen: () => void; variant: "primary" | "secondary"; blocking?: readonly Blocking[]; partial?: boolean }) {
  const held = blocking.filter((b) => b.held);
  const named = !gate.allowed && gate.reason === "customer_held" && held.length ? { head: c.heldCustomers(l), list: held }
    : !gate.allowed && gate.reason === "not_ready" && blocking.length ? { head: c.notReadyCustomers(l), list: blocking } : null;
  const reason = gate.allowed ? "" : named && gate.reason === "customer_held" ? c.heldShort(l) : refusalText(l, gate.reason);
  return (
    <div className="b08r-gated">
      <Button id={id} variant={variant} blocked={!gate.allowed} reasonId={`${id}-why`} onClick={onOpen}>{label}</Button>
      {reason && (
        <div id={`${id}-why`} className="b08r-why">
          <p>{reason}</p>
          {named && <p>{named.head} <Who l={l} list={named.list} partial={partial} /></p>}
        </div>
      )}
    </div>
  );
}

function factsOf(l: Locale, run: Run, kind: Kind): Fact[] {
  const facts: Fact[] = [[c.colPeriod(l), <bdi dir="ltr">{run.period}</bdi>]];
  if (run.close && kind !== "propose") facts.push([c.digest(l), <Id v={run.close.digest} />]);
  return facts;
}

export function CloseActions({ l, api, run, viewer, lang, onChanged, blocking = [], partial = false }: { l: Locale; api: AdminClient; run: Run; viewer: string; lang: string; onChanged: (message: string) => void; blocking?: readonly Blocking[]; partial?: boolean }) {
  const [open, setOpen] = useState<Kind | null>(null);
  const gates = closeControls(run, viewer);
  const q = lang ? `?lang=${lang}` : "";
  const close = run.close;
  if (gates.phase === "closed" && close) {
    return (
      <section className="b08r-close" aria-labelledby="b08r-close-title">
        <h2 id="b08r-close-title">{c.closeHead(l)}</h2>
        <p><Fill text={c.closedBy(l)} values={{ when: <Ltr v={when(close.approvedAt)} />, who: <Ltr v={close.proposer} />, approver: <Ltr v={close.approver} />, n: <Ltr v={close.customers} /> }} /></p>
        <p className="b08r-noreopen"><strong>{c.noReopen(l)}</strong> <a href={`#/invoices${q}`}>{c.invoicesLink(l)}</a> · <a href={`#/credits-cases${q}`}>{c.creditsLink(l)}</a></p>
      </section>
    );
  }
  const action = (k: Kind) => (k === "propose" ? c.propose(l) : k === "approve" ? c.approve(l) : c.withdraw(l));
  const note = (k: Kind) => (k === "propose" ? c.proposeNote(l) : k === "approve" ? c.approveNote(l) : c.withdrawNote(l));
  const done = (k: Kind) => (k === "propose" ? c.proposed(l) : k === "approve" ? c.closed(l) : c.withdrawn(l));
  return (
    <section className="b08r-close" aria-labelledby="b08r-close-title">
      <h2 id="b08r-close-title">{c.closeHead(l)}</h2>
      <p className="b08r-foureyes">{c.fourEyes(l)}</p>
      {close && (
        <p>
          <Fill text={c.pendingBy(l)} values={{ who: <Ltr v={close.proposer} />, when: <Ltr v={when(close.proposedAt)} />, n: <Ltr v={close.customers} /> }} />
          {gates.ownProposal && <> <strong>{c.youProposed(l)}</strong></>}
        </p>
      )}
      {open ? (
        <CommandPanel l={l} api={api} command={commandOf[open]} target={run.cycle} expected={revisionOf(api)} proposal={false} action={action(open)} refusalTitle={c.refused(l)}
          approving={open === "approve"} fixed={open === "approve" && close ? { digest: close.digest } : undefined} note={<p>{note(open)}</p>}
          facts={factsOf(l, run, open)}
          describe={describeRefusal(l)} final={(err) => ["evidence_stale", "run_closed"].includes(refusalCode(err))}
          onClose={() => setOpen(null)} onDone={() => { const k = open; setOpen(null); onChanged(done(k)); }} />
      ) : (
        <div className="b08r-actions">
          {gates.phase === "none" && <Gated id="b08r-propose" l={l} label={c.propose(l)} gate={gates.propose} variant="primary" onOpen={() => setOpen("propose")} blocking={blocking} partial={partial} />}
          {gates.phase === "pending" && (
            <>
              <Gated id="b08r-approve" l={l} label={c.approve(l)} gate={gates.approve} variant="primary" onOpen={() => setOpen("approve")} />
              <Gated id="b08r-withdraw" l={l} label={c.withdraw(l)} gate={gates.withdraw} variant="secondary" onOpen={() => setOpen("withdraw")} />
            </>
          )}
        </div>
      )}
    </section>
  );
}

export function RecordApproval({ l, api, cycle, contract, approval, onDone }: { l: Locale; api: AdminClient; cycle: string; contract: string; approval: string; onDone: (message: string) => void }) {
  const [open, setOpen] = useState(false);
  if (!open) return <Button variant="primary" onClick={() => setOpen(true)}>{c.actRecord(l)}</Button>;
  return (
    <CommandPanel l={l} api={api} command="closing.item_complete" target={cycle} expected={revisionOf(api)} proposal={false} action={c.actRecord(l)} refusalTitle={c.refused(l)}
      fixed={{ contract, stage: "approve", approval }} note={<p>{c.actRecordNote(l)}</p>}
      facts={[[c.contract(l), <Id v={contract} />], [c.calcCols(l)[3], <Id v={approval} />]]}
      describe={describeRefusal(l)} onClose={() => setOpen(false)} onDone={() => { setOpen(false); onDone(c.recorded(l)); }} />
  );
}
