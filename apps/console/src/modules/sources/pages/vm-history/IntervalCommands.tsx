import { useEffect, useRef, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import { useAdminClient, useService } from "../../../../service/context";
import { useRead } from "../../../../shared/preservation/parts";
import { CommandPanel, NoticeReset } from "../../../../shared/preservation/CommandPanel";
import type { Pending, Proposals, Records, Rights, VMReads } from "./api";
import { vc } from "./copy";
import { ic } from "./interval-copy";
import { commandOf, doneText, finalRefusal, proposalIdFor, refusalKey, sourceTarget, type Step } from "./interval-model";
import { Awaiting, Fingerprint, Pager, ProposeForm, RecordsForm, RecordsTable, ResultLines } from "./Intervals";
import { Code, Problem } from "./parts";

type Props = { l: Locale; reads: VMReads; source: string; zone: string; rights: Rights; asset: string; onAsset: (asset: string) => void; onChooseSource: () => void; onChanged?: () => void };
type Subject = { proposal: string; asset: string; day: string; digest?: string };

const focusId = (id: string) => { const e = document.getElementById(id); e?.focus(); e?.scrollIntoView({ block: "nearest" }); };

function Busy({ l, text }: { l: Locale; text: "loadingAwaiting" | "loadingRecords" }) {
  return <div className="vm-loading" role="status" aria-busy="true"><p>{ic(l, text)}</p><span className="vm-skeleton" aria-hidden="true" /></div>;
}

function Panel({ l, step, source, reads, subject, facts, onDone, onClose }: {
  l: Locale; step: Step; source: string; reads: VMReads; subject: Subject; facts: [string, ReactNode][]; onDone: (text: string) => void; onClose: () => void;
}) {
  const api = useAdminClient();
  const fixed: Record<string, string> = step === "propose" ? { proposal: subject.proposal, asset: subject.asset, day: subject.day }
    : step === "approve" ? { proposal: subject.proposal, digest: subject.digest ?? "" } : { proposal: subject.proposal };
  const note = step === "propose" ? ic(l, "proposeNote") : step === "approve" ? ic(l, "approveFacts") : ic(l, "withdrawNote");
  return (
    <CommandPanel l={l} api={api} command={commandOf(step)} target={sourceTarget(source)} expected={async () => (await reads.proposals(source, 0)).serverRevision}
      fixed={fixed} proposal={step === "propose"} approving={step === "approve"} refusalTitle={ic(l, "refusedTitle")}
      action={step === "propose" ? ic(l, "propose") : step === "approve" ? ic(l, "review") : ic(l, "withdraw")}
      describe={(err) => { const key = refusalKey(step, err); return key ? ic(l, key) : ""; }} final={(err) => finalRefusal(step, err)}
      facts={facts} note={<p>{note}</p>} onClose={onClose} onDone={(out) => onDone(doneText(l, step, out, subject))} />
  );
}

function decisionFacts(l: Locale, p: Pending, withPrint: boolean): [string, ReactNode][] {
  return [
    [ic(l, "colProposal"), <Code key="p" l={l} v={p.proposal} />], [ic(l, "colAsset"), <Code key="a" l={l} v={p.asset} />], [ic(l, "colDay"), <Code key="d" l={l} v={p.day} />],
    [ic(l, "colProposedBy"), <Code key="b" l={l} v={p.proposer} />], [ic(l, "colResult"), <ResultLines key="r" l={l} r={p.results} />],
    ...(withPrint ? [[ic(l, "fingerprint"), <Fingerprint key="f" l={l} digest={p.digest} />] as [string, ReactNode]] : []),
  ];
}

export function IntervalsTab({ l, reads, source, zone, rights, asset, onAsset, onChooseSource, onChanged }: Props) {
  const me = useService()?.session.user ?? "";
  const [after, setAfter] = useState(0);
  const [recordsAfter, setRecordsAfter] = useState(0);
  const [generation, setGeneration] = useState(0);
  const proposals = useRead<Proposals>(() => reads.proposals(source, after), `proposals:${source}:${after}:${generation}`);
  const records = useRead<Records | null>(() => (asset ? reads.records(source, asset, recordsAfter) : Promise.resolve(null)), `records:${source}:${asset}:${recordsAfter}:${generation}`);
  const known = useRef<Proposals | null>(null);
  if (proposals.read.state === "ready") known.current = proposals.read.data;
  const [opened, setOpened] = useState("");
  const [proposing, setProposing] = useState<Subject | null>(null);
  const [notice, setNotice] = useState("");
  const buttons = useRef<Record<string, HTMLButtonElement | null>>({});
  const moved = useRef<"" | "awaiting" | "records" | "notice">("");

  useEffect(() => { setRecordsAfter(0); }, [asset]);
  useEffect(() => {
    if (moved.current === "notice" && notice) { moved.current = ""; focusId("vm-interval-notice"); }
  }, [notice]);
  useEffect(() => {
    if (moved.current === "awaiting" && proposals.read.state === "ready") { moved.current = ""; focusId("vm-awaiting-count"); }
    if (moved.current === "records" && records.read.state === "ready") { moved.current = ""; focusId("vm-records-count"); }
  }, [proposals.read.state, records.read.state]);

  const done = (text: string) => {
    setOpened("");
    setProposing(null);
    moved.current = "notice";
    setNotice(text);
    setGeneration((n) => n + 1);
    onChanged?.();
  };
  const closeDecision = (proposal: string) => { setOpened(""); requestAnimationFrame(() => buttons.current[proposal]?.focus()); };
  const toggle = (proposal: string) => (opened === proposal ? closeDecision(proposal) : setOpened(proposal));
  const turn = (to: number) => { moved.current = "awaiting"; setOpened(""); setAfter(to); };
  const turnRecords = (to: number) => { moved.current = "records"; setRecordsAfter(to); };
  const page = known.current;

  return (
    <NoticeReset.Provider value={() => setNotice("")}>
      <section className="vm-panel" aria-labelledby="vm-intervals-title" data-panel="intervals" data-item="B02:vm:intervals">
        <h2 id="vm-intervals-title">{vc(l, "intervals")}</h2>
        <p className="vm-lead">{vc(l, "leadIntervals")}</p>
        {notice && <p id="vm-interval-notice" tabIndex={-1} className="live-note-rule vm-notice" role="status">{notice}</p>}
        <section className="vm-block" aria-labelledby="vm-awaiting-title">
          <h3 id="vm-awaiting-title">{ic(l, "awaiting")}</h3>
          {proposals.read.state === "loading" ? <Busy l={l} text="loadingAwaiting" />
            : proposals.read.state === "error" ? <Problem l={l} error={proposals.read.error} thing="thingSource" onRetry={proposals.reload} onChooseSource={onChooseSource} />
            : (
              <Awaiting l={l} zone={zone} data={proposals.read.data} me={me} rights={rights} opened={opened} onToggle={toggle}
                button={(id) => (e) => { buttons.current[id] = e; }}
                panel={(p) => {
                  const step: Step = p.proposer === me ? "withdraw" : "approve";
                  return <Panel key={p.proposal + step} l={l} step={step} source={source} reads={reads} subject={{ proposal: p.proposal, asset: p.asset, day: p.day, digest: p.digest }}
                    facts={decisionFacts(l, p, step === "approve")} onDone={done} onClose={() => closeDecision(p.proposal)} />;
                }} />
            )}
          {page && <Pager l={l} after={page.after} count={page.proposals.length} total={page.total} busy={proposals.read.state === "loading"} onTurn={turn} />}
        </section>
        <section className="vm-block" aria-labelledby="vm-propose-title">
          <h3 id="vm-propose-title" tabIndex={-1}>{ic(l, "propose")}</h3>
          {!rights.approve ? <p className="vm-secondary" data-why="">{ic(l, "proposeNeeds")}</p>
            : proposing ? (
              <div className="vm-command" data-proposing={proposing.proposal}>
                <Panel l={l} step="propose" source={source} reads={reads} subject={proposing} onDone={done}
                  facts={[[ic(l, "proposalId"), <Code key="p" l={l} v={proposing.proposal} />], [ic(l, "asset"), <Code key="a" l={l} v={proposing.asset} />],
                    [ic(l, "day"), <Code key="d" l={l} v={proposing.day} />], [ic(l, "zone"), <Code key="z" l={l} v={zone} />]]}
                  onClose={() => { setProposing(null); requestAnimationFrame(() => focusId("vm-propose-title")); }} />
              </div>
            ) : <ProposeForm l={l} zone={zone} asset={asset} day="" onReview={(a, d) => setProposing({ proposal: proposalIdFor(d), asset: a, day: d })} />}
        </section>
        <section className="vm-block" aria-labelledby="vm-records-title">
          <h3 id="vm-records-title">{ic(l, "records")}</h3>
          <p className="vm-secondary">{ic(l, "recordsLead")}</p>
          <RecordsForm key={asset} l={l} asset={asset} onShow={onAsset} />
          {!asset ? <p className="vm-secondary">{ic(l, "chooseAsset")}</p>
            : records.read.state === "loading" ? <Busy l={l} text="loadingRecords" />
            : records.read.state === "error" ? <Problem l={l} error={records.read.error} thing="thingAsset" onRetry={records.reload} />
            : records.read.data && (
              <>
                <RecordsTable l={l} zone={zone} data={records.read.data} />
                <Pager l={l} after={records.read.data.after} count={records.read.data.records.length} total={records.read.data.total} busy={false} onTurn={turnRecords} />
              </>
            )}
        </section>
      </section>
    </NoticeReset.Provider>
  );
}
