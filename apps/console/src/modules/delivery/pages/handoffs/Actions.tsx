import { useState, type ReactNode } from "react";
import type { Locale } from "../../../../shared/types";
import type { AdminClient } from "../../../../service/admin";
import { AdminError } from "../../../../service/admin";
import { Button } from "../../../../shared/controls/Button";
import { CommandPanel, type Fact } from "../../../../shared/preservation/CommandPanel";
import "../../../identity/pages/users/live.css";
import "../../../../shared/preservation/preservation.css";
import { refusalCode } from "../../../calculation/pages/billing-runs/runs-read";
import { DownloadMismatch, downloadFile, type ExportRow, type ReadyRow } from "./api";
import { confirmGate, downloadGate, fileRole, generatedOutcome, roleOrder } from "./model";
import { useHandoffCopy } from "./copy";
import { Digest, Ltr, Money } from "./Parts";

const finalCodes = new Set(["document_not_issued", "document_mismatch", "issue_not_recorded", "document_not_current", "document_unavailable", "export_confirmed", "limit", "evidence_stale",
  "self_approval_denied", "permission_denied", "unsupported_capability", "revision_conflict"]);

const safe = (v: string) => v.replace(/[^A-Za-z0-9-]/g, "-");

function useDescribe(l: Locale) {
  const { refusalLabel } = useHandoffCopy();
  return (err: unknown): ReactNode => {
    const code = refusalCode(err);
    return code ? <p>{refusalLabel(l, code)}</p> : "";
  };
}

export function GenerateAction({ l, api, row, revision, customer, onDone }: {
  l: Locale; api: AdminClient; row: ReadyRow; revision: () => Promise<string>; customer: string; onDone: (message: string, id: string) => void;
}) {
  const { t } = useHandoffCopy();
  const describe = useDescribe(l);
  const [open, setOpen] = useState(false);
  const facts: Fact[] = [
    [t(l, "colCustomer"), <span dir="auto">{customer}</span>],
    [t(l, "colDocument"), <Ltr v={row.document} />],
    [t(l, "colTotal"), <Money l={l} amount={row.total} currency={row.currency} />],
  ];
  if (!open) return <Button id={"i03-generate-" + safe(row.document)} variant="primary" size="compact" onClick={() => setOpen(true)}>{t(l, "generate")}</Button>;
  return (
    <CommandPanel l={l} api={api} command="export.generate" target={row.document} expected={revision} proposal={false} action={t(l, "generate")} refusalTitle={t(l, "refused")}
      fixed={{ document_digest: row.document_digest }} note={<p>{t(l, "generateNote")}</p>} facts={facts} describe={describe} final={(err) => finalCodes.has(refusalCode(err))}
      onClose={() => setOpen(false)}
      onDone={(out) => {
        setOpen(false);
        const got = generatedOutcome(out.fields);
        onDone(got.existing ? t(l, "existing") : t(l, "generated", { document: row.document }), got.export);
      }} />
  );
}

export function ConfirmAction({ l, api, row, user, revision, onDone }: {
  l: Locale; api: AdminClient; row: ExportRow; user: string; revision: () => Promise<string>; onDone: (message: string) => void;
}) {
  const { t } = useHandoffCopy();
  const describe = useDescribe(l);
  const [open, setOpen] = useState(false);
  const gate = confirmGate(row, user);
  const why = "i03-confirm-why-" + safe(row.export);
  if (!gate.allowed && gate.reason === "confirmed") return <span className="i03-muted">{t(l, "confirmedGate", { who: row.confirmed_by ?? "" })}</span>;
  if (!gate.allowed) {
    const reason = gate.reason === "self" ? t(l, "self") : gate.reason === "not_current" ? t(l, "notCurrentGate") : t(l, "unavailableGate");
    return (
      <span className="i03-gated">
        <Button id={"i03-confirm-" + safe(row.export)} size="compact" blocked reasonId={why}>{t(l, "confirm")}</Button>
        <span id={why} className="i03-why" data-i03-gate={gate.reason}>{reason}</span>
      </span>
    );
  }
  const facts: Fact[] = [
    [t(l, "colDocument"), <Ltr v={row.document} />],
    [t(l, "factNet"), <Money l={l} amount={row.net} currency={row.currency} />],
    [t(l, "factTax"), <Money l={l} amount={row.tax} currency={row.currency} />],
    [t(l, "colTotal"), <Money l={l} amount={row.total} currency={row.currency} />],
    [t(l, "evData"), <code className="i03-digest-full"><Ltr v={row.data_digest} /></code>],
  ];
  if (!open) return <Button id={"i03-confirm-" + safe(row.export)} variant="primary" size="compact" onClick={() => setOpen(true)}>{t(l, "confirm")}</Button>;
  return (
    <CommandPanel l={l} api={api} command="export.confirm" target={row.export} expected={revision} proposal={false} approving action={t(l, "confirm")} refusalTitle={t(l, "refused")}
      fixed={{ data_digest: row.data_digest }} note={<p>{t(l, "confirmNote")}</p>} facts={facts} describe={describe} final={(err) => finalCodes.has(refusalCode(err))}
      onClose={() => setOpen(false)} onDone={() => { setOpen(false); onDone(t(l, "confirmedDone", { export: row.export })); }} />
  );
}

type Saved = { kind: "idle" } | { kind: "busy" } | { kind: "saved"; name: string } | { kind: "failed"; key: "mismatch" | "held" | "downloadFailed" };

export function DownloadMenu({ l, row, csrf, save = saveBlob }: { l: Locale; row: ExportRow; csrf: string; save?: (blob: Blob, name: string) => void }) {
  const { t, roleLabel } = useHandoffCopy();
  const [state, setState] = useState<Saved>({ kind: "idle" });
  const gate = downloadGate(row);
  const why = "i03-download-why-" + safe(row.export);
  if (!gate.allowed) {
    return (
      <span className="i03-gated">
        <Button id={"i03-download-" + safe(row.export)} size="compact" blocked reasonId={why}>{t(l, "download")}</Button>
        <span id={why} className="i03-why">{t(l, "downloadGate")}</span>
      </span>
    );
  }
  const files = roleOrder.map((role) => ({ role, file: row.files.find((f) => fileRole(row.export, f.name) === role) })).filter((x) => x.file);
  const fetchOne = async (name: string) => {
    setState({ kind: "busy" });
    try {
      const got = await downloadFile(csrf, row.export, name);
      save(got.blob, name);
      setState({ kind: "saved", name });
    } catch (err) {
      const held = err instanceof AdminError && err.code === "dependency_unavailable";
      setState({ kind: "failed", key: err instanceof DownloadMismatch ? "mismatch" : held ? "held" : "downloadFailed" });
    }
  };
  return (
    <details className="i03-menu">
      <summary className="button" data-variant="secondary" data-size="compact">{t(l, "download")}</summary>
      <div className="i03-menu-body">
        {gate.replaced && (
          <p className="i03-warning" role="note"><strong>{t(l, "replacedWarning")}</strong> {t(l, "replacedText")}</p>
        )}
        <ul className="i03-menu-list">
          {files.map(({ role, file }) => (
            <li key={role}>
              <Button size="compact" variant="ghost" busy={state.kind === "busy"} onClick={() => fetchOne(file!.name)}>{roleLabel(l, role)}</Button>
              <span className="i03-file-name"><Ltr v={file!.name} /> <Digest v={file!.sha256} /></span>
            </li>
          ))}
        </ul>
        {state.kind === "saved" && <p role="status">{t(l, "saved", { name: state.name })}</p>}
        {state.kind === "failed" && <p role="alert" className="i03-error">{t(l, state.key)}</p>}
      </div>
    </details>
  );
}

function saveBlob(blob: Blob, name: string) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 0);
}
