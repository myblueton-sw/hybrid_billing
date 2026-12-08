import { useRef, useState, type ReactNode } from "react";
import { CommandPanel, type FieldSpec } from "../../../../shared/preservation/CommandPanel";
import type { DocumentKey, DocumentRevisions, LiveRun, Profile, Rights } from "./api";
import { basisText, voidReasonText } from "./copy";
import { ac, type ApprovalKey } from "./approval-copy";
import { ApprovalList, FlowLead, approvalCodes, approvalDone, describeApproval, FreshProposal, pendingOf } from "./approval-parts";
import {
  approvalId, baseChoices, boundRevision, correctionOffers, profileDecisionFields, correctionRange, finalRefusal, profileOffers, stepOf, voidOffers, voidReason, type ApprovalKind, type ApprovalOffer,
} from "./approval-model";
import { cc } from "./command-copy";
import { runTarget, reconcileTarget, type CommandContext } from "./command-parts";
import { profileLine } from "./Profile";
import { Code, Joined } from "./parts";

type Wiring = {
  command: ApprovalKind; target: string; expected: () => Promise<string>; fresh: ReactNode; fields?: FieldSpec[]; fixed: Record<string, string>; facts: [string, ReactNode][];
  note: ReactNode; values?: Record<string, string | number>; done: (out: Parameters<typeof approvalDone>[2]) => void;
};

function Panel({ ctx, w, onClose }: { ctx: CommandContext; w: Wiring; onClose: () => void }) {
  const { l, api } = ctx;
  const kind = w.command;
  return (
    <CommandPanel l={l} api={api} command={approvalId(kind)} target={w.target} expected={w.expected} proposal={stepOf(kind) === "propose"} approving={stepOf(kind) === "approve"}
      refusalTitle={cc(l, "refusedTitle")} final={(e) => finalRefusal(e, kind)} action={ac(l, kind)} describe={describeApproval(l, kind, w.fresh, w.values)} fields={w.fields} fixed={w.fixed}
      facts={w.facts} note={w.note} onClose={onClose} onSignedOut={ctx.onSignOut} onDone={w.done} />
  );
}

function Flow({ ctx, offers, wiring, item }: { ctx: CommandContext; offers: ApprovalOffer[]; wiring: (kind: ApprovalKind) => Wiring; item: string }) {
  const [opened, setOpened] = useState<ApprovalKind | null>(null);
  const buttons = useRef<Partial<Record<ApprovalKind, HTMLButtonElement | null>>>({});
  const refs = Object.fromEntries(offers.map((o) => [o.kind, (e: HTMLButtonElement | null) => { buttons.current[o.kind] = e; }]));
  const close = (kind: ApprovalKind) => { setOpened(null); requestAnimationFrame(() => buttons.current[kind]?.focus()); };
  return (
    <div className="rs-flow" data-flow={item}>
      <FlowLead l={ctx.l} offers={offers} />
      <ApprovalList l={ctx.l} offers={offers} opened={opened} buttons={refs} onToggle={(kind) => (opened === kind ? close(kind) : setOpened(kind))}
        panel={(kind) => <Panel ctx={ctx} w={wiring(kind)} onClose={() => close(kind)} />} />
    </div>
  );
}

const note = (l: CommandContext["l"], key: ApprovalKey, values?: Record<string, string | number>, extra?: ReactNode) => <><p>{ac(l, key, values)}</p>{extra}</>;

export function VoidActions({ ctx, d, rights }: { ctx: CommandContext; d: LiveRun; rights: Rights | null }) {
  const { l, reads, me = "" } = ctx;
  const subject: [string, ReactNode][] = [
    [ac(l, "run"), <Code v={d.run} />],
    [ac(l, "document"), <Joined items={[<Code v={d.issuer} />, <Code v={d.account} />, <Code v={d.document} />, <Code v={"r" + d.revision} />]} />],
    [ac(l, "reason"), <>{voidReasonText(l, voidReason)} <Code v={voidReason} /></>],
  ];
  const shown = voidShape(d);
  const changed = () => ctx.onDone(ac(l, "proposalChanged"), d.run);
  const wiring = (kind: ApprovalKind): Wiring => ({
    command: kind, target: runTarget(d.run), fixed: { reason: voidReason },
    expected: boundRevision(() => reads.run(d.run), (r) => (r.kind === "live" ? voidShape(r) : null), (r) => (r.kind === "live" ? r.serverRevision : ""), kind === "voidPropose" ? null : shown, changed),
    fresh: <FreshProposal l={l} load={pendingOf.void(reads, d.run)} name={"void:" + d.run} />,
    facts: d.pendingVoid && kind !== "voidPropose" ? [...subject, [ac(l, "proposer"), <Code v={d.pendingVoid.proposer} />]] : subject,
    note: note(l, kind === "voidPropose" ? "voidProposeNote" : kind === "voidApprove" ? "voidApproveNote" : "voidWithdrawNote"),
    done: (out) => ctx.onDone(approvalDone(l, kind, out, { run: d.run }), d.run, approvalCodes(out, { run: d.run })),
  });
  return <Flow ctx={ctx} offers={voidOffers(d, rights, me)} wiring={wiring} item="void" />;
}

const voidShape = (d: LiveRun) => d.pendingVoid && { proposer: d.pendingVoid.proposer, proposed: d.pendingVoid.proposed, reason: d.pendingVoid.reason };

export const documentsFocus = "rs-doc-pending-title";
export const profileFocus = "rs-profile-title";

export function CorrectionActions({ ctx, doc, rights }: { ctx: CommandContext; doc: DocumentRevisions; rights: Rights | null }) {
  const { l, reads, me = "" } = ctx;
  const key: DocumentKey = { issuer: doc.issuer, account: doc.account, document: doc.document };
  const range = correctionRange(doc);
  const pending = doc.pending;
  const named = [ac(l, "document"), <Joined items={[<Code v={doc.issuer} />, <Code v={doc.account} />, <Code v={doc.document} />]} />] as [string, ReactNode];
  const wiring = (kind: ApprovalKind): Wiring => {
    const base = {
      command: kind, target: reconcileTarget,
      expected: boundRevision(() => reads.document(key), (r) => r.pending, (r) => r.serverRevision, kind === "correctionPropose" ? null : pending, () => ctx.onChanged?.(ac(l, "proposalChanged"), documentsFocus)),
      fresh: <FreshProposal l={l} load={pendingOf.correction(reads, key)} name={"correction:" + doc.document} />,
      done: (out: Parameters<typeof approvalDone>[2]) => {
        const s = { document: doc.document, from: pending?.from ?? doc.currentRevision, to: pending?.to };
        ctx.onChanged?.(approvalDone(l, kind, out, s), documentsFocus, approvalCodes(out, s));
      },
    };
    if (kind === "correctionPropose") {
      return {
        ...base, values: { from: range.from }, fixed: { ...key, from: String(range.from) },
        fields: [{ name: "to", label: ac(l, "to"), kind: "select", options: range.to.map((n) => ({ value: String(n), label: "r" + n })), hint: ac(l, "toHint") }],
        facts: [named, [ac(l, "from"), <Code v={"r" + range.from} />]],
        note: note(l, "correctionProposeNote", undefined, range.incomplete ? <p>{ac(l, "incomplete")}</p> : null),
      };
    }
    const p = pending ?? { from: doc.currentRevision, to: 0, proposer: "" };
    return {
      ...base, values: { from: p.from }, fixed: { ...key, from: String(p.from), to: String(p.to) },
      facts: [named, [ac(l, "from"), <Code v={"r" + p.from} />], [ac(l, "toFact"), <Code v={"r" + p.to} />], [ac(l, "proposer"), <Code v={p.proposer} />]],
      note: note(l, kind === "correctionApprove" ? "correctionApproveNote" : "correctionWithdrawNote", { to: p.to }),
    };
  };
  return <Flow ctx={ctx} offers={correctionOffers(doc, rights, me)} wiring={wiring} item="correction" />;
}

export function ProfileActions({ ctx, profile, rights }: { ctx: CommandContext; profile: Profile; rights: Rights | null }) {
  const { l, reads, me = "" } = ctx;
  const active = profile.active, pending = profile.pending;
  const wiring = (kind: ApprovalKind): Wiring => {
    const base = {
      command: kind, target: reconcileTarget,
      expected: boundRevision(() => reads.profile(), (r) => r.pending, (r) => r.serverRevision, kind === "profilePropose" ? null : pending, () => ctx.onChanged?.(ac(l, "proposalChanged"), profileFocus)),
      fresh: <FreshProposal l={l} load={pendingOf.profile(reads)} name="profile" />,
      done: (out: Parameters<typeof approvalDone>[2]) => {
        const s = { version: pending?.version ?? (active ? active.version + 1 : 0) };
        ctx.onChanged?.(approvalDone(l, kind, out, s), profileFocus, approvalCodes(out, s));
      },
    };
    if (kind === "profilePropose") {
      const bases = active?.bases ?? [];
      return {
        ...base, fixed: { base: String(active?.version ?? 0) },
        fields: [{ name: "bases", label: ac(l, "bases"), kind: "select", hint: ac(l, "basesHint"), options: baseChoices(bases).map((set) => ({ value: set.join(","), label: set.map((b) => basisText(l, b)).join(" + ") })) }],
        facts: active ? [[ac(l, "activeVersion"), <>{profileLine(l, active)} <Code v={active.name} /></>]] : [],
        note: note(l, "profileProposeNote"),
      };
    }
    const version = pending?.version ?? 0;
    const proposed = pending?.bases ?? [];
    return {
      ...base, fixed: profileDecisionFields(pending),
      facts: [[ac(l, "pendingVersion"), <Code v={"v" + version} />], [ac(l, "bases"), <>{proposed.map((b) => <span key={b} className="rs-basis">{basisText(l, b) === b ? <Code v={b} /> : basisText(l, b)}</span>)}</>],
        [ac(l, "proposer"), <Code v={pending?.proposer ?? ""} />]],
      note: note(l, kind === "profileApprove" ? "profileApproveNote" : "profileWithdrawNote", { version }),
    };
  };
  return <Flow ctx={ctx} offers={profileOffers(profile, rights, me)} wiring={wiring} item="profile" />;
}
