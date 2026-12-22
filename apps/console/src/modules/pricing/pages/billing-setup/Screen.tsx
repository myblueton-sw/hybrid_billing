import { useEffect, useMemo, useState } from "react";
import type { Locale } from "../../../../shared/types";
import { useAdminClient, useService } from "../../../../service/context";
import { Denied } from "../../../../shared/state-view/SignedOut";
import { NoticeReset, useNotice } from "../../../../shared/preservation/CommandPanel";
import "../../../identity/pages/users/live.css";
import "../../../../shared/preservation/preservation.css";
import "../fx-records/fx-records.css";
import "./billing-setup.css";
import { kinds, pricingReads, type Kind } from "./api";
import { b } from "./copy";
import { KindView, type Ctx } from "./Records";
import { Button } from "../../../../shared/controls/Button";

const items = kinds.map((k) => `B04:billing-setup:kind:${k}`);
const deniedRead = (e: unknown) => !!e && typeof e === "object" && "failure" in e && (e as { failure: unknown }).failure === "denied";

export function kindOf(v: string | null): Kind {
  return kinds.includes(v as Kind) ? (v as Kind) : "template";
}

export default function BillingSetup({ locale: l, params, onState, onSignOut }: { locale: Locale; params: URLSearchParams; onState: (state: string, items: string[]) => void; onSignOut: () => void }) {
  const api = useAdminClient();
  const session = useService()?.session;
  const me = session?.user ?? "";
  const workspace = session?.workspace ?? "";
  const reads = useMemo(() => pricingReads(api), [api]);
  const [kind, setKind] = useState<Kind>(kindOf(params.get("record")));
  const selectedKind = kindOf(params.get("record"));
  useEffect(() => setKind(selectedKind), [selectedKind]);
  const [denied, setDenied] = useState(false);
  const [turn, setTurn] = useState(0);
  const [notice, setNotice, clearNotice] = useNotice();
  useEffect(() => onState(JSON.stringify({ phase: "billing-setup", kind, denied }), items), [kind, denied, onState]);
  const revision = async () => String((await api.read("/normalization/runs?limit=1")).revision ?? "");
  const ctx: Ctx = { l, api, reads, me, workspace, revision, onSignOut, onDenied: (e) => { if (deniedRead(e)) { setDenied(true); return true; } return false; } };
  const go = (k: Kind) => {
    setKind(k);
    clearNotice();
    if (typeof location === "undefined") return;
    const [path, query = ""] = location.hash.replace(/^#/, "").split("?");
    const q = new URLSearchParams(query);
    q.set("record", k);
    q.delete("contract");
    q.delete("binding");
    location.hash = path + "?" + q.toString();
  };
  return (
    <NoticeReset.Provider value={clearNotice}>
      <div className="remaining-security fx-screen bs-screen" data-layout="containers" data-screen-id="B04" data-source-state="live" dir={l === "ar" ? "rtl" : "ltr"} lang={l}>
        {denied ? <Denied l={l} id="bs-denied" target={b.title(l)} onRecheck={() => { setDenied(false); setTurn((n) => n + 1); }} /> : (
          <div className="fx-records">
            <div className="fx-intro"><p>{b.lead(l)}</p><p>{b.rights(l)}</p></div>
            <nav aria-label={b.sections(l)} className="fx-nav">
              <ol className="bs-steps">{kinds.map((k) => <li key={k}><Button type="button" aria-current={k === kind ? "page" : undefined} onClick={() => go(k)}>{b.kinds(l, k)}</Button></li>)}</ol>
            </nav>
            <div className="service-status" role="status" aria-live="polite">{notice && <p>{notice}</p>}</div>
            <KindView key={[kind,params.get("contract"),params.get("binding")].join("|")} binding={kind === "binding" && /^[A-Za-z0-9._:-]{1,128}$/.test(params.get("binding") ?? "") ? params.get("binding") ?? "" : ""} contract={kind === "policy" && /^[A-Za-z0-9._:-]{1,128}$/.test(params.get("contract") ?? "") ? params.get("contract") ?? "" : ""} ctx={ctx} kind={kind} turn={turn} onChanged={() => setTurn((n) => n + 1)} onSaid={setNotice} />
          </div>
        )}
      </div>
    </NoticeReset.Provider>
  );
}
