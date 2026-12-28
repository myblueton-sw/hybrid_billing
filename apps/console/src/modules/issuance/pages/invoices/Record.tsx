import { useEffect, useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { AdminClient } from "../../../../service/admin";
import { Button } from "../../../../shared/controls/Button";
import { CommandPanel, type Fact } from "../../../../shared/preservation/CommandPanel";
import "../../../identity/pages/users/live.css";
import "../../../../shared/preservation/preservation.css";
import { refusalCode } from "../../../calculation/pages/billing-runs/runs-read";
import type { Inspection, Summary } from "./api";
import { customerName, monthHref, recordGate, reviewOf, type RunLink } from "./model";
import { Fill } from "../../../calculation/pages/billing-runs/RunParts";
import { useInvoiceCopy } from "./copy";
import { Amount, Ltr } from "./Parts";

const reloading = new Set(["revision_conflict", "evidence_stale"]);
const finalCodes = new Set(["revision_conflict", "evidence_stale", "invalid_stage", "document_mismatch", "document_not_issued", "limit", "permission_denied"]);

export function RecordIssued({ onRecording, l, api, row, inspection, link, revision, query, onDone, onReload }: {
  onRecording?: (open:boolean)=>void; l: Locale; api: AdminClient; row: Summary; inspection: Inspection; link: RunLink; revision: string; query: URLSearchParams; onDone: (message: string) => void; onReload: () => void;
}) {
  const { t, raw, gateLabel, refusalLabel } = useInvoiceCopy();
  const [open, setOpen] = useState(false);
  useEffect(()=>{
    onRecording?.(open);
    return ()=>onRecording?.(false);
  },[open,onRecording]);
  const gate = recordGate(reviewOf(row), link);
  if (!gate.allowed) return <p className="i01-why i01-text" data-i01-gate={gate.reason}>{gateLabel(l, gate.reason)}</p>;
  if (link.kind !== "item" || !row.contract) return null;
  if (!revision) return <p className="i01-why i01-text">{t(l, "revisionFailed")}</p>;
  const selfIssue = onRecording && !gate.replace && link.row.candidates.length===1 && link.row.candidates[0].id===row.candidate && link.row.candidates[0].selfIssue;
  const action = selfIssue ? (l==="ko"?"청구서 최종 발행":l==="ar"?"إصدار الفاتورة النهائية":"Issue final invoice") : t(l,"record");
  const customer = customerName(row);
  const values = { customer, period: row.period };
  const describe = (err: unknown): ReactNode => {
    const code = refusalCode(err);
    if (!code) return "";
    return (
      <>
        <p>{refusalLabel(l, code)}</p>
        {reloading.has(code) && <Button id="i01-reload" variant="secondary" onClick={onReload}>{t(l, "reload")}</Button>}
      </>
    );
  };
  const facts: Fact[] = [
    [t(l, "factTotal"), <Amount amount={inspection.total} currency={inspection.currency} />],
    [t(l, "factCustomer"), <span dir="auto">{customer}</span>],
    [t(l, "factMonth"), <Ltr v={row.period} />],
    [t(l, "evDocument"), <Ltr v={row.draft} />],
    [t(l, "evContract"), <Ltr v={row.contract} />],
  ];
  return (
    <div className="i01-record">
      {gate.replace && !open && (
        <>
          <p className="i01-text"><Fill text={raw(l, "history")} values={{ link: <a href={monthHref(row.period, query)}>{t(l, "historyLink")}</a> }} /></p>
          <p className="i01-text"><Fill text={raw(l, "recordedReplace")} values={{ link: <button id="i01-record" type="button" className="i01-text-link" onClick={() => setOpen(true)}>{t(l, "replaceLink")}</button> }} /></p>
          <p className="i01-muted i01-text">{t(l, "recordRight")}</p>
        </>
      )}
      {open ? (
        <CommandPanel l={l} api={api} command="bill_run.issue_complete" target={link.cycle} expected={() => Promise.resolve(revision)} proposal={false} action={action} refusalTitle={t(l, "refused")}
          fixed={{ contract: row.contract, document: row.draft, document_digest: inspection.digest }}
          note={<><p>{t(l, "recordNote", values)}</p><p>{t(l, "replaceNote")}</p><p>{t(l, "synthetic")}</p></>}
          facts={facts} describe={describe} final={(err) => finalCodes.has(refusalCode(err))}
          onClose={() => setOpen(false)} onDone={() => { setOpen(false); onDone(t(l, "recordedDone", values)); }} />
      ) : gate.replace ? null : (
        <>
          <Button id="i01-record" variant="primary" onClick={() => setOpen(true)}>{action}</Button>
          <p className="i01-muted i01-text">{t(l, "recordRight")}</p>
        </>
      )}
    </div>
  );
}
