import { useEffect, useState } from "react";
import type { Locale } from "../../../../shared/types";
import { useAdminClient } from "../../../../service/context";
import "../../../identity/pages/users/live.css";
import "../../../../shared/preservation/preservation.css";
import "../../../sources/pages/reconciliation-service/reconcile.css";
import "../../../pricing/pages/fx-records/fx-records.css";
import "../../../pricing/pages/billing-setup/billing-setup.css";
import "./charge-capture.css";
import { c } from "./copy";
import { Capture } from "./Capture";
import { Candidates, Preview, type Receipt } from "./Candidates";
import { requestParam } from "./model";

const items = ["B08:charges:capture", "B08:charges:candidates", "B08:charges:preview"];

export default function ChargeCapture({ locale: l, params, onState, onSignOut }: { locale: Locale; params: URLSearchParams; onState: (state: string, items: string[]) => void; onSignOut: () => void }) {
  const api = useAdminClient();
  const [turn, setTurn] = useState(0);
  const [receipt, setReceipt] = useState<Receipt | null>(null);
  const linked = requestParam(params);
  const [preview, setPreview] = useState(linked);
  const [draft, setDraft] = useState(linked);
  useEffect(() => { if (linked) { setPreview(linked); setDraft(linked); } }, [linked]);
  const showPreview = (id: string) => {
    setDraft(id);
    setPreview(id);
    requestAnimationFrame(() => document.getElementById("cc-preview-title")?.focus());
  };
  useEffect(() => onState(JSON.stringify({ phase: "charges", preview: !!preview }), items), [preview, onState]);
  const revision = async () => String((await api.read("/normalization/runs?limit=1")).revision ?? "");
  const ctx = { l, api, revision, onSignedOut: onSignOut };
  return (
    <div className="remaining-security fx-screen cc-screen" data-screen-id="B08" data-source-state="live" dir={l === "ar" ? "rtl" : "ltr"} lang={l}>
      <div className="fx-records">
        <div className="fx-intro"><p>{c.lead(l)}</p></div>
        <section className="section-rule" aria-labelledby="cc-capture-title">
          <h2 id="cc-capture-title">{c.capture(l)}</h2>
          <Capture l={l} api={api} revision={revision} onSignedOut={onSignOut} onCaptured={(out) => {
            const f = out.fields;
            setReceipt({ candidate: f.candidate ?? "", binding: f.binding ?? "", version: f.binding_version ?? "", run: f.run ?? "" });
            setTurn((n) => n + 1);
          }} />
          {receipt && <p className="live-note-rule" role="status">{c.captured(l)}</p>}
        </section>
        <section className="section-rule" aria-labelledby="cc-list-title">
          <h2 id="cc-list-title">{c.candidates(l)}</h2>
          <Candidates ctx={ctx} turn={turn} focus={receipt?.candidate ?? ""} receipt={receipt} onPreview={showPreview} />
        </section>
        <section className="section-rule" aria-labelledby="cc-preview-title">
          <h2 id="cc-preview-title" tabIndex={-1}>{c.previewTitle(l)}</h2>
          <form className="bs-inline" onSubmit={(e) => { e.preventDefault(); setPreview(draft.trim()); }}>
            <label htmlFor="cc-preview-id">{c.previewRequest(l)}</label>
            <input id="cc-preview-id" dir="ltr" value={draft} autoComplete="off" spellCheck={false} onChange={(e) => setDraft(e.target.value)} />
            <button type="submit" className="live-secondary">{c.showPreview(l)}</button>
          </form>
          <Preview key={preview} l={l} api={api} request={preview} />
        </section>
      </div>
    </div>
  );
}
