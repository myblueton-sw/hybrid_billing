import { useEffect, useMemo, useState } from "react";
import type { Locale } from "../../../../shared/types";
import { useAdminClient, useService } from "../../../../service/context";
import { NoticeReset, useNotice } from "../../../../shared/preservation/CommandPanel";
import "../../../../shared/preservation/preservation.css";
import "../billing-setup/billing-setup.css";
import { Denied } from "../../../../shared/state-view/SignedOut";
import "../../../identity/pages/users/live.css";
import "./fx-records.css";
import { fxReads, type FxReads, type Status } from "./api";
import { f } from "./copy";
import { offsetText, problemOf, quantumOf, views, viewOf, type View } from "./model";
import { Facts, Ltr, ProblemText, useDetail } from "./parts";
import { FetchesView, PoliciesView, PostingsView, RatesView, SnapshotsView } from "./Views";
import { CalendarsView } from "./Calendars";
import { CommandCx, SettingsActions } from "./Actions";
import { ChargesView } from "./Conversions";
import { conversionReads, type ConversionReads } from "./conversion-api";
import { Button } from "../../../../shared/controls/Button";

const items = [...views.map((v) => `B05:records:view:${v}`), "B05:charges:steps", "B05:charges:refusals", "B05:charges:list", "B05:charges:totals", "B05:charges:components", "B05:charges:rate"];

export const mib = (bytes: number) => (Math.round((bytes * 10) / 1048576) / 10).toFixed(1);

export function Overview({ l, status, onView, onChanged }: { l: Locale; status: Status; onView: (v: View) => void; onChanged?: () => void }) {
  const c = status.counts;
  const link = (n: number, v: View) => <Button type="button" variant="ghost" className="fx-link" onClick={() => onView(v)}>{String(n)}<span className="sr-only"> {f.openView(l, f.view(l, v))}</span></Button>;
  return (
    <>
      {status.state !== "ok" && <div role="alert" className="live-error"><p><strong>{f.stoppedLead(l)}</strong></p><p>{f.stoppedNote(l)}</p></div>}
      <Facts rows={[
        [f.journal(l), <>{f.state(l, status.state)} <span className="cell-secondary">{f.usage(l, mib(status.bytes), status.journalMiB, status.reserveMiB)}</span></>],
        [f.provider(l), f.state(l, status.provider)],
        [f.decisions(l), <>{f.state(l, status.decisions)}{status.decisions === "pending" && <span className="cell-secondary"> {f.decisionsPending(l)}</span>}</>],
        [f.offset(l), <Ltr>{offsetText(status.offset)}</Ltr>],
        [f.quanta(l), <span className="fx-inline">{quantumOf(status.quanta).map((q) => <Ltr key={q.currency}>{`${q.currency} ${q.quantum}`}</Ltr>)}</span>],
      ]} />
      <p className="live-meta">{f.booksElsewhere(l)}</p>
      <h3>{f.counts(l)}</h3>
      <Facts rows={[
        [f.countKeys(l), link(c.keys, "rates")], [f.countPolicies(l), link(c.policies, "policies")], [f.countCalendars(l), link(c.calendars, "calendars")],
        [f.countSnapshots(l), link(c.snapshots, "snapshots")], [f.countReleased(l), link(c.released, "snapshots")], [f.countPending(l), link(c.pending, "snapshots")],
      ]} />
      <SettingsActions quantaText={status.quanta.join(",")} offset={status.offset} feed={status.feed} onDone={() => onChanged?.()} />
    </>
  );
}

export function Records({ l, reads, conversions, view, onView, turn, onDenied, notice = "" }: { l: Locale; reads: FxReads; conversions: ConversionReads; view: View; onView: (v: View) => void; turn: number; onDenied: () => void; notice?: string }) {
  const [n, setN] = useState(0);
  const [status, retry] = useDetail<Status>(`status|${turn}|${n}`, reads.status);
  const onError = (e: unknown) => { if (problemOf(e) === "denied") { onDenied(); return true; } return false; };
  useEffect(() => { if (status.status === "error" && problemOf(status.error) === "denied") onDenied(); }, [status]);
  const props = { l, reads, turn, onError };
  return (
    <div className="fx-records">
      <div className="fx-intro"><details className="audit-fold"><summary>{l==="ko"?"환산 기준과 권한":l==="ar"?"أساس التحويل والصلاحيات":"Conversion basis and permissions"}</summary><p>{f.lead(l)}</p><p>{f.rights(l)}</p></details>
        <nav aria-label={f.sections(l)} className="fx-nav">
          <ul>{views.map((v) => <li key={v}><Button type="button" variant="ghost" aria-current={v === view ? "page" : undefined} onClick={() => onView(v)}>{f.view(l, v)}</Button></li>)}</ul>
        </nav>
      </div>
      <div className="service-status" role="status" aria-live="polite">{notice && <p>{notice}</p>}</div>
      <section className="section-rule fx-section" aria-labelledby="fx-view-title">
        <h2 id="fx-view-title" tabIndex={-1}>{f.view(l, view)}</h2>
        {view === "overview" && (status.status === "ready" ? <Overview l={l} status={status.value} onView={onView} onChanged={() => setN((x) => x + 1)} /> : status.status === "error" ? <ProblemText l={l} error={status.error} onRetry={retry} /> : <p className="live-meta" role="status">{f.loading(l)}</p>)}
        {view === "charges" && <ChargesView l={l} reads={reads} conversions={conversions} turn={turn} onError={onError} onView={onView} />}
        {view === "rates" && <RatesView {...props} />}
        {view === "fetches" && <FetchesView {...props} />}
        {view === "policies" && <PoliciesView {...props} />}
        {view === "snapshots" && <SnapshotsView {...props} />}
        {view === "calendars" && <CalendarsView l={l} reads={reads} turn={turn} />}
        {view === "postings" && <PostingsView {...props} />}
      </section>
    </div>
  );
}

export default function FxRecords({ locale: l, params, onState, onSignOut = () => undefined }: { locale: Locale; params: URLSearchParams; onState: (state: string, items: string[]) => void; onSignOut?: () => void }) {
  const api = useAdminClient();
  const me = useService()?.session?.user ?? "";
  const [notice, setNotice, clearNotice] = useNotice();
  const [active, setActive] = useState("");
  const cx = { l, api, me, revision: async () => String((await api.read("/installation")).revision ?? ""), onSaid: setNotice, onSignedOut: onSignOut, active, setActive };
  const reads = useMemo(() => fxReads(api), [api]);
  const conversions = useMemo(() => conversionReads(api), [api]);
  const [view, setView] = useState<View>(viewOf(params.get("fx")));
  useEffect(() => setView(viewOf(params.get("fx"))), [params]);
  const go = (v: View) => {
    setView(v);
    setActive("");
    clearNotice();
    if (typeof document !== "undefined") requestAnimationFrame(() => document.getElementById("fx-view-title")?.focus());
    if (typeof location === "undefined") return;
    const [path, query = ""] = location.hash.replace(/^#/, "").split("?");
    const q = new URLSearchParams(query);
    q.set("fx", v);
    location.hash = path + "?" + q.toString();
  };
  const [denied, setDenied] = useState(false);
  const [turn, setTurn] = useState(0);
  useEffect(() => onState(JSON.stringify({ phase: "fx-records", view, denied }), items), [view, denied, onState]);
  return (
    <NoticeReset.Provider value={clearNotice}><CommandCx.Provider value={cx}>
    <div className="remaining-security fx-screen" data-layout="containers" data-screen-id="B05" data-source-state="live" dir={l === "ar" ? "rtl" : "ltr"} lang={l}>
      {denied
        ? <Denied l={l} id="fx-denied" target={f.title(l)} onRecheck={() => { setDenied(false); setTurn((n) => n + 1); }} />
        : <Records l={l} reads={reads} conversions={conversions} view={view} onView={go} turn={turn} onDenied={() => setDenied(true)} notice={notice} />}
    </div>
    </CommandCx.Provider></NoticeReset.Provider>
  );
}
