import { useRef, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { AdminClient, CommandId } from "../../../../service/admin";
import { Button } from "../../../../shared/controls/Button";
import { CommandPanel, type FieldSpec } from "../../../../shared/preservation/CommandPanel";
import "../../../identity/pages/users/live.css";
import "../../../../shared/preservation/preservation.css";
import type { PoolDetail, Registered } from "./api";
import { assetGate, controlsOf, refusalCode, retentionProblem, stamp, type Gate } from "./model";
import { c, gateText, refusalText, withdrawReasonLabel } from "./copy";
import { Id, Ltr, Money, Period } from "./Parts";

type Kind = "approve" | "withdraw" | "asset_approve";
const commandOf = (k: Kind) => `cost_pool.${k}` as CommandId;

export const expectedRevision = (api: AdminClient) => async () => String((await api.read("/normalization/runs?limit=1")).revision ?? "");

const describe = (l: Locale) => (err: unknown) => {
  const code = refusalCode(err);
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

export function PoolActions({ l, api, detail, viewer, onChanged }: { l: Locale; api: AdminClient; detail: PoolDetail; viewer: string; onChanged: (message: string) => void }) {
  const [open, setOpen] = useState<"approve" | "withdraw" | null>(null);
  const seen = useRef<Record<string, string>>({});
  const v = detail.version;
  const gates = controlsOf(v, viewer);
  const facts: [string, ReactNode][] = [
    [c.poolLabel(l), <Id v={detail.id} />],
    [c.facts.version(l), <><Ltr v={"v" + v.version} /></>],
    [c.facts.period(l), <Period l={l} start={v.start} end={v.end} />],
  ];
  if (v.figures) facts.push([c.total(l), <Money amount={v.figures.total} currency={v.currency} />]);
  const check = (name: string, value: string) => {
    seen.current[name] = value;
    if (name === "digest" && value.trim() && !/^[a-f0-9]{8,128}$/.test(value.trim())) return c.field.digestInvalid(l);
    if (name === "final_days" && value.trim() && !(/^[1-9]\d{0,4}$/.test(value.trim()) && Number(value.trim()) <= 36600)) return c.field.finalDaysInvalid(l);
    if (name === "retain_until" && retentionProblem(value, v.end, (seen.current.final_days ?? "").trim())) return c.field.retainShort(l);
    return "";
  };
  return (
    <section className="b01-panel b01-actions" aria-labelledby="b01-actions-title" data-b01-section="actions">
      <h3 id="b01-actions-title">{c.actionsTitle(l)}</h3>
      <p className="b01-text"><strong>{c.fourEyes(l)}</strong></p>
      {gates.involved && <p className="b01-text">{gates.involved === "opener" ? c.youOpened(l) : c.youWrote(l)}</p>}
      {v.state === "withdrawn" && <p className="b01-text">{c.withdrawnState(l)}</p>}
      {v.state === "approval_recorded" && <p className="b01-text">{c.approvedState(l)}</p>}
      {open === "approve" ? (
        <CommandPanel l={l} api={api} command={commandOf("approve")} target={detail.id} expected={expectedRevision(api)} proposal={false} approving action={c.approve(l)}
          refusalTitle={c.refused(l)} fixed={{ version: String(v.version) }} fields={approveFields(l, v.end)} facts={facts} note={<p>{c.approveNote(l)}</p>} check={check}
          describe={describe(l)} final={(err) => ["self_approval_denied", "invalid_stage"].includes(refusalCode(err))}
          onClose={() => setOpen(null)} onDone={() => { setOpen(null); onChanged(c.approvedDone(l)); }} />
      ) : open === "withdraw" ? (
        <CommandPanel l={l} api={api} command={commandOf("withdraw")} target={detail.id} expected={expectedRevision(api)} proposal={false} action={c.withdraw(l)}
          refusalTitle={c.refused(l)} fixed={{ version: String(v.version) }} facts={facts} note={<p>{c.withdrawNote(l)}</p>}
          fields={[{ name: "reason", label: c.field.reason(l), kind: "select", options: ["entered_in_error", "operator"].map((value) => ({ value, label: withdrawReasonLabel(l, value) })) }]}
          describe={describe(l)} final={(err) => refusalCode(err) === "invalid_stage"}
          onClose={() => setOpen(null)} onDone={() => { setOpen(null); onChanged(c.withdrawnDone(l)); }} />
      ) : (gates.approve || gates.withdraw) && (
        <div className="b01-buttons">
          {gates.approve && <Gated id="b01-approve" l={l} label={c.approve(l)} gate={gates.approve} variant="primary" onOpen={() => setOpen("approve")} />}
          {gates.withdraw && <Gated id="b01-withdraw" l={l} label={c.withdraw(l)} gate={gates.withdraw} variant="secondary" onOpen={() => setOpen("withdraw")} />}
        </div>
      )}
    </section>
  );
}

export function AssetApprove({ l, api, asset, viewer, onChanged }: { l: Locale; api: AdminClient; asset: Registered; viewer: string; onChanged: (message: string) => void }) {
  const [open, setOpen] = useState(false);
  const gate = assetGate(asset, viewer);
  if (!gate || !asset.pending) return null;
  const pending = asset.pending;
  if (!open) return <Gated id={`b01-asset-${asset.id.replace(/[^A-Za-z0-9-]/g, "")}`} l={l} label={c.approveAsset(l)} gate={gate} variant="secondary" onOpen={() => setOpen(true)} />;
  return (
    <CommandPanel l={l} api={api} command={commandOf("asset_approve")} target={asset.id} expected={expectedRevision(api)} proposal={false} approving action={c.approveAsset(l)}
      refusalTitle={c.refused(l)} fixed={{ revision: String(pending.number) }} note={<p>{c.approveAssetNote(l)}</p>}
      facts={[[c.colAsset(l), <Id v={asset.id} />], [c.colPending(l), c.pendingLine(l, pending.number, pending.author)], [c.cap(l), <Money amount={pending.cap} currency={asset.currency} />]]}
      describe={describe(l)} final={(err) => refusalCode(err) === "self_approval_denied"}
      onClose={() => setOpen(false)} onDone={() => { setOpen(false); onChanged(c.assetDone(l)); }} />
  );
}
