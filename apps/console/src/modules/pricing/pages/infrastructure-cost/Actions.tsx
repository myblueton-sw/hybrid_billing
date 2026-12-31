import { useRef, useState, type ChangeEvent, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { AdminClient, CommandId } from "../../../../service/admin";
import { Button, RefreshButton } from "../../../../shared/controls/Button";
import { CommandPanel, type FieldSpec } from "../../../../shared/preservation/CommandPanel";
import "../../../identity/pages/users/live.css";
import "../../../../shared/preservation/preservation.css";
import type { PoolDetail, Registered } from "./api";
import { assetGate, controlsOf, refusalCode, retentionProblem, stamp, type Gate } from "./model";
import { c, gateText, refusalText, withdrawReasonLabel } from "./copy";
import { Id, Ltr, Money, Period } from "./Parts";

type Kind = "approve" | "withdraw" | "asset_approve";
const commandOf = (k: Kind) => `cost_pool.${k}` as CommandId;

export const readRevision = (api: AdminClient) => async () => (await api.retention()).revision;

export const storedRevision = (revision: string) => () => Promise.resolve(revision);

const conflicted = (err: unknown) => refusalCode(err) === "revision_conflict";

const describe = (l: Locale, onReload: () => void) => (err: unknown): ReactNode => {
  const code = refusalCode(err);
  if (code === "revision_conflict") {
    return (
      <>
        <p>{refusalText(l, code)}</p>
        <RefreshButton id="b01-reload" variant="secondary" onClick={onReload}>{c.reload(l)}</RefreshButton>
      </>
    );
  }
  return code ? refusalText(l, code) : "";
};

function Gated({ id, label, gate, variant, onOpen, l }: { id: string; label: string; gate: Gate; variant: "primary" | "secondary"; onOpen: () => void; l: Locale }) {
  return (
    <div className="b01-gated">
      <Button id={id} variant={variant} blocked={!gate.allowed} reasonId={gate.allowed ? undefined : `${id}-why`} onClick={onOpen}>{label}</Button>
      {!gate.allowed && <p id={`${id}-why`} className="b01-why">{gateText(l, gate.reason)}</p>}
    </div>
  );
}

function approveFields(l: Locale, end: string): FieldSpec[] {
  return [
    { name: "reference", label: c.field.reference(l), kind: "id", hint: c.field.referenceHint(l) },
    { name: "artifact", label: c.field.artifact(l), kind: "id", hint: c.field.artifactHint(l) },
    { name: "digest", label: c.field.digest(l), kind: "id", hint: c.field.digestHint(l) },
    { name: "final_days", label: c.field.finalDays(l), kind: "id", width: "short", hint: c.field.finalDaysHint(l) },
    { name: "retain_until", label: c.field.retainUntil(l), kind: "datetime", hint: c.field.retainHint(l, stamp(end)) },
  ];
}

type ActionProps = { l: Locale; api: AdminClient; revision: string; viewer: string; onChanged: (message: string) => void; onReload: () => void };

export function PoolActions({ l, api, detail, revision, viewer, onChanged, onReload }: ActionProps & { detail: PoolDetail }) {
  const [open, setOpen] = useState<"approve" | "withdraw" | null>(null);
  const seen = useRef<Record<string, string>>({});
  const v = detail.version;
  const gates = controlsOf(v, viewer);
  const expected = storedRevision(revision);
  const track = (e: ChangeEvent<HTMLElement>) => {
    const t = e.target as HTMLInputElement;
    const name = /-(final_days|retain_until)$/.exec(t.id ?? "")?.[1];
    if (name) seen.current[name] = t.value;
  };
  const facts: [string, ReactNode][] = [
    [c.poolLabel(l), <Id v={detail.id} />],
    [c.facts.version(l), <><Ltr v={"v" + v.version} /></>],
    [c.facts.period(l), <Period l={l} start={v.start} end={v.end} />],
  ];
  if (v.figures) facts.push([c.total(l), <Money amount={v.figures.total} currency={v.currency} />]);
  const check = (name: string, value: string) => {
    if (name === "final_days" || name === "retain_until") seen.current[name] = value;
    if (name === "digest" && value.trim() && !/^[a-f0-9]{8,128}$/.test(value.trim())) return c.field.digestInvalid(l);
    if (name === "final_days" && value.trim() && !(/^[1-9]\d{0,4}$/.test(value.trim()) && Number(value.trim()) <= 36600)) return c.field.finalDaysInvalid(l);
    if (name === "retain_until" && retentionProblem(value, v.end, (seen.current.final_days ?? "").trim())) return c.field.retainShort(l);
    if (name === "final_days" && retentionProblem(seen.current.retain_until ?? "", v.end, value.trim())) return c.field.retainShort(l);
    return "";
  };
  return (
    <section className="b01-panel b01-actions" aria-labelledby="b01-actions-title" data-b01-section="actions">
      <h3 id="b01-actions-title">{c.actionsTitle(l)}</h3>
      {v.state !== "withdrawn" && <p className="b01-text" data-b01-four-eyes="true"><strong>{c.fourEyes(l, "\u2068" + v.opener + "\u2069", v.writers.length ? v.writers.map((w) => "\u2068" + w + "\u2069").join(", ") : c.none(l))}</strong></p>}
      {v.state === "draft" && viewer && !gates.involved && <p className="b01-text" data-b01-viewer="eligible">{gates.approve?.allowed ? c.youCan(l) : c.youCanLater(l)}</p>}
      {v.state === "withdrawn" && <p className="b01-text">{c.withdrawnState(l)}</p>}
      {v.state === "approval_recorded" && <p className="b01-text">{c.approvedState(l)}</p>}
      {open === "approve" ? (
        <div onChange={track}>
        <CommandPanel l={l} api={api} command={commandOf("approve")} target={detail.id} expected={expected} proposal={false} approving action={c.approve(l)}
          refusalTitle={c.refused(l)} fixed={{ version: String(v.version) }} fields={approveFields(l, v.end)} facts={facts} note={<p>{c.approveNote(l)}</p>} check={check}
          describe={describe(l, onReload)} final={(err) => conflicted(err) || ["self_approval_denied", "invalid_stage"].includes(refusalCode(err))}
          onClose={() => setOpen(null)} onDone={() => { setOpen(null); onChanged(c.approvedDone(l)); }} />
        </div>
      ) : open === "withdraw" ? (
        <CommandPanel l={l} api={api} command={commandOf("withdraw")} target={detail.id} expected={expected} proposal={false} action={c.withdraw(l)}
          refusalTitle={c.refused(l)} fixed={{ version: String(v.version) }} facts={facts} note={<p>{c.withdrawNote(l)}</p>}
          fields={[{ name: "reason", label: c.field.reason(l), kind: "select", options: ["entered_in_error", "operator"].map((value) => ({ value, label: withdrawReasonLabel(l, value) })) }]}
          describe={describe(l, onReload)} final={(err) => conflicted(err) || refusalCode(err) === "invalid_stage"}
          onClose={() => setOpen(null)} onDone={() => { setOpen(null); onChanged(c.withdrawnDone(l)); }} />
      ) : (gates.approve || gates.withdraw) && (
        <div className="b01-gated">
          <div className="b01-buttons">
            {gates.approve && <Button id="b01-approve" variant="primary" blocked={!gates.approve.allowed} reasonId={gates.approve.allowed ? undefined : "b01-approve-why"} onClick={() => setOpen("approve")}>{c.approve(l)}</Button>}
            {gates.withdraw && <Button id="b01-withdraw" variant="secondary" blocked={!gates.withdraw.allowed} reasonId={gates.withdraw.allowed ? undefined : "b01-withdraw-why"} onClick={() => setOpen("withdraw")}>{c.withdraw(l)}</Button>}
          </div>
          {gates.approve && !gates.approve.allowed && <p id="b01-approve-why" className="b01-why">{gateText(l, gates.approve.reason)}</p>}
          {gates.withdraw && !gates.withdraw.allowed && <p id="b01-withdraw-why" className="b01-why">{gateText(l, gates.withdraw.reason)}</p>}
        </div>
      )}
    </section>
  );
}

export function AssetApprove({ l, api, asset, revision, viewer, onChanged, onReload }: ActionProps & { asset: Registered }) {
  const [open, setOpen] = useState(false);
  const gate = assetGate(asset, viewer);
  if (!gate || !asset.pending) return null;
  const pending = asset.pending;
  if (!open) return <Gated id={`b01-asset-${asset.id.replace(/[^A-Za-z0-9-]/g, "")}`} l={l} label={c.approveAsset(l)} gate={gate} variant="secondary" onOpen={() => setOpen(true)} />;
  return (
    <CommandPanel l={l} api={api} command={commandOf("asset_approve")} target={asset.id} expected={storedRevision(revision)} proposal={false} approving action={c.approveAsset(l)}
      refusalTitle={c.refused(l)} fixed={{ revision: String(pending.number) }} note={<p>{c.approveAssetNote(l)}</p>}
      facts={[[c.colAsset(l), <Id v={asset.id} />], [c.colPending(l), c.pendingLine(l, pending.number, pending.author)], [c.cap(l), <Money amount={pending.cap} currency={asset.currency} />]]}
      describe={describe(l, onReload)} final={(err) => conflicted(err) || refusalCode(err) === "self_approval_denied"}
      onClose={() => setOpen(false)} onDone={() => { setOpen(false); onChanged(c.assetDone(l)); }} />
  );
}
