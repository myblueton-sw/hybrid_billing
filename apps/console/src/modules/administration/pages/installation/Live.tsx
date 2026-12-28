import { DiagnosticDetails } from "../../../../service/CommandDiagnostics";
import type { CommandDiagnostic } from "../../../../service/command-diagnostics";
import { currentScope } from "./live-model";
import { diagnosticCopy } from "../../../../service/diagnostic-copy";
import "../../../../service/command-diagnostics.css";
import { CommandDiagnostics, ErrorDiagnostics, useCommandDiagnostics } from "../../../../service/CommandDiagnostics";
import { Denied } from "../../../../shared/state-view/SignedOut";
import { titles as screenTitles, local as screenLocal } from "../../../../planning/copy";
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import type { Locale } from "../../../../shared/types";
import { AdminError } from "../../../../service/admin";
import { useAdminClient } from "../../../../service/context";
import type { InstallationPage } from "../../../../service/installation";
import type { Session } from "../../../../service/api";
import { c as sc, retryPhrase } from "../../../../service/copy";
import { k } from "./live-copy";
import { forget, pruneRefusals, reportPassed, setScope, viewOf } from "./live-model";
import { Code, Known, ltr } from "./live-format";
import { PlanView, now } from "./LivePlan";
import "../../../../shared/domain-screen-ui/work/screen.css";
import "../../../identity/pages/users/live.css";
import "../../console-stack.css";
import "./live.css";
import { Button, RefreshButton } from "../../../../shared/controls/Button";
import { StatusBadge } from "../../../../shared/controls/StatusBadge";

type Props = {
  locale: Locale;
  view: string;
  params: URLSearchParams;
  session: Session;
  onSignOut: () => void;
};

function failureText(l: Locale, e: unknown): { title: string; body: string } {
  if (e instanceof AdminError) {
    if (e.failure === "limited") return { title: diagnosticCopy.load(l, "installation"), body: sc.limited(l, retryPhrase(l, e.retryAfter || 60)) };
    if (e.failure === "busy" || e.failure === "unavailable") return { title: diagnosticCopy.load(l, "installation"), body: diagnosticCopy.unavailable(l) };
  }
  return { title: diagnosticCopy.load(l, "installation"), body: "" };
}

export default function LiveInstallation({ locale: l, view: rawView, params, session, onSignOut }: Props) {
  const source = useAdminClient();
  const { api, detail } = useCommandDiagnostics(source, JSON.stringify([session.workspace, session.user, session.csrf, rawView]), () => { setNotice(""); setNoticeDetail(null); setTerminalDetail(null); });
  setScope(session.workspace, session.user, session.csrf);
  const view = viewOf(rawView);
  const [page, setPage] = useState<InstallationPage | null>(null);
  const [status, setStatus] = useState<"loading" | "ready" | "error">("loading");
  const [loadError, setLoadError] = useState<unknown>(null);
  const [denied, setDenied] = useState(false);
  const loadDenied = useRef(false);
  const [signedOut, setSignedOut] = useState(false);
  const [notice, setNotice] = useState("");
  const [readComplete, setReadComplete] = useState(false);
  const [noticeDetail, setNoticeDetail] = useState<CommandDiagnostic | null>(null);
  const [terminalDetail, setTerminalDetail] = useState<CommandDiagnostic | null>(null);
  const [busy, setBusy] = useState(false);
  const seq = useRef(0);
  const scrolled = useRef(false);
  const asked = params.get("proposal") ?? "";
  const selected = /^[1-9][0-9]*$/.test(asked) && page?.proposals.some((p) => String(p.number) === asked) ? asked : "";

  const load = useCallback(async (userRefresh = false): Promise<boolean> => {
    const n = ++seq.current;
    setReadComplete(false);
    const generation = currentScope();
    setBusy(true);
    try {
      const got = await api.installation();
      if (n !== seq.current || generation !== currentScope()) return false;
      pruneRefusals(got, session.user);
      setPage(got);
      setStatus("ready");
      setReadComplete(userRefresh);
      setLoadError(null);
      return true;
    } catch (e) {
      if (n !== seq.current || generation !== currentScope()) return false;
      if (e instanceof AdminError && e.failure === "denied") {
        loadDenied.current = true;
        setDenied(true);
      } else if (loadDenied.current) {
        loadDenied.current = false;
        setDenied(false);
      }
      if (e instanceof AdminError && e.failure === "unauthenticated") setSignedOut(true);
      setLoadError(e);
      setStatus("error");
      return false;
    } finally {
      if (n === seq.current && generation === currentScope()) setBusy(false);
    }
  }, [api, session.user]);

  const refresh = (fromError = false) => {
    if (fromError) document.querySelector<HTMLButtonElement>(".p01-reload")?.focus();
    void load(true);
  };

  useLayoutEffect(() => { void load(); return () => { seq.current++; }; }, [load]);
  useEffect(() => {
    if (!selected || scrolled.current) return;
    scrolled.current = true;
    document.getElementById("p01-proposal-" + selected)?.scrollIntoView({ block: "center" });
  }, [selected]);

  const showNotice = (text: string, reference?: CommandDiagnostic) => {
    setNoticeDetail(reference ?? null);
    setNotice(text);
    requestAnimationFrame(() => document.getElementById("p01-notice")?.focus());
  };

  if (denied) {
    return (
      <div className="p01-live" data-layout="containers">
        <Denied l={l} id="p01-denied" target={screenLocal(l, screenTitles.P01)} wholePage error={loadError} onRecheck={() => load(true).then((ok) => { if (!ok) return; loadDenied.current = false; setDenied(false); })} />
      </div>
    );
  }
  if (signedOut) {
    return (
      <div className="p01-live" data-layout="containers">
        <div className="live-error" role="alert">
          <h2>{k.sessionEnded(l)}</h2>
          {loadError != null && <ErrorDiagnostics l={l} error={loadError} />}
          <CommandDiagnostics l={l} detail={terminalDetail ?? detail} />
          <Button type="button" onClick={() => { forget(); onSignOut(); }}>{k.signInAgain(l)}</Button>
        </div>
      </div>
    );
  }

  const configured = page?.state === "configured";
  const shared = page && configured
    ? {
        l, page, api, me: session.user, selected, stale: status === "error",
        onDone: (text: string) => { showNotice(text); void load(); },
        onNotice: showNotice,
        onReload: load,
        onDenied: () => setDenied(true),
        onSignedOut: (reference?: CommandDiagnostic) => { setTerminalDetail(reference ?? null); setSignedOut(true); },
      }
    : null;

  return (
    <div className="p01-live" data-layout="containers" data-live={view} aria-busy={busy || undefined}>
      <p className="visually-hidden p01-read-status" role="status" aria-live="polite">{readComplete ? sc.dataReloaded(l) : ""}</p>
        <CommandDiagnostics l={l} detail={terminalDetail ?? detail} />
      <div className="p01-scope">
        <h2 id="p01-view-title" className="p01-scope-title" tabIndex={-1}>{k.viewTitle(l, view)}</h2>
        <dl className="p01-scope-facts">
          <div>
            <dt>{k.site(l)}</dt>
            <dd>{configured && page ? <><Known l={l} value={page.site.id} /> <span className="live-quiet">{page.site.platform ? ltr(page.site.platform) : k.unknown(l)}</span></> : "—"}</dd>
          </div>
          <div><dt className="visually-hidden">{k.revision(l)}</dt><dd><details className="audit-fold"><summary>{k.revision(l)}</summary>{page ? <Known l={l} value={page.revision} /> : "—"}</details></dd></div>
          <div><dt>{k.now(l)}</dt><dd>{now(l, page)}</dd></div>
        </dl>
        <RefreshButton type="button" className="p01-reload" onClick={() => refresh()}>{k.reload(l)}</RefreshButton>
      </div>
      <details className="task-guide p01-statement">
        <summary>{k.statementLead(l)}</summary>
        <p>{k.statement(l)}</p>
      </details>
      {notice && <div id="p01-notice" className="service-status" tabIndex={-1} role="status"><p>{notice}</p>{noticeDetail && <DiagnosticDetails l={l} detail={noticeDetail} />}</div>}
      {status === "error" && (
        <div className="live-error p01-failure" role="alert">
          <h2>{failureText(l, loadError).title}</h2>
          {failureText(l, loadError).body && <p>{failureText(l, loadError).body}</p>}
          {loadError != null && <ErrorDiagnostics l={l} error={loadError} />}
          <Button type="button" onClick={() => refresh(true)}>{sc.tryAgain(l)}</Button>
        </div>
      )}
      {status === "error" && page && <p id="p01-stale" className="live-note-rule" role="status">{diagnosticCopy.stale(l)}</p>}
      {status === "loading" && !page && <p className="live-meta" role="status">{k.loading(l)}</p>}
      {page && page.state === "not_configured" && (
        <section className="live-note-rule p01-empty-site"><h2>{k.notConfigured(l)}</h2></section>
      )}
      {page && !configured && page.state !== "not_configured" && (
        <section className="live-note-rule p01-empty-site"><p>{k.stateUnknown(l, page.state)}</p></section>
      )}
      {view === "support" || view === "access" ? (
        <Unconnected l={l} view={view} />
      ) : shared && view === "diagnostics" ? (
        <Diagnostics l={l} page={shared.page} />
      ) : shared ? (
        <PlanView {...shared} />
      ) : null}
    </div>
  );
}

function Unconnected({ l, view }: { l: Locale; view: string }) {
  return (
    <section className="p01-unconnected" aria-labelledby="p01-unconnected-title">
      <h3 id="p01-unconnected-title">{k.unconnected(l)}</h3>
      <p>{k.willHold(l)}</p>
      <ul>{(view === "support" ? k.supportItems(l) : k.accessItems(l)).map((x) => <li key={x}>{x}</li>)}</ul>
    </section>
  );
}

function Diagnostics({ l, page }: { l: Locale; page: InstallationPage }) {
  return (
    <>
      <section className="p01-destinations" aria-labelledby="p01-destinations-title">
        <h3 id="p01-destinations-title">{k.destinations(l)}</h3>
        {page.destinations.length === 0 ? (
          <p className="live-empty">{k.noDestinations(l)}</p>
        ) : (
          <div className="table-wrap">
            <table className="data-table row-list">
              <colgroup><col className="col-id" /><col /><col className="col-count" /><col /></colgroup>
              <thead>
                <tr><th scope="col">{k.colId(l)}</th><th scope="col">{k.colHost(l)}</th><th scope="col" className="cell-num">{k.colPort(l)}</th><th scope="col">{k.colRanges(l)}</th></tr>
              </thead>
              <tbody>
                {page.destinations.map((d, i) => (
                  <tr key={d.id || i}>
                    <th scope="row"><Known l={l} value={d.id} /></th>
                    <td data-label={k.colHost(l)} className="p01-wrap"><Known l={l} value={d.host} mono={false} /></td>
                    <td data-label={k.colPort(l)} className="cell-num">{d.port === null ? k.unknown(l) : <bdi dir="ltr">{d.port}</bdi>}</td>
                    <td data-label={k.colRanges(l)}>{d.ranges.length === 0 ? k.none(l) : d.ranges.map((r) => <span key={r} className="live-sub">{ltr(r)}</span>)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
      <section className="p01-reports" aria-labelledby="p01-reports-title">
        <h3 id="p01-reports-title">{k.reports(l)}</h3>
        {page.reports.length === 0 ? (
          <p className="live-empty">{k.noReports(l)}</p>
        ) : (
          <div className="table-wrap">
            <table className="data-table row-list">
              <colgroup>
                <col className="col-state" /><col className="col-text" /><col className="col-state" /><col className="col-state" /><col /><col />
              </colgroup>
              <thead>
                <tr>
                  <th scope="col">{k.colCheck(l)}</th><th scope="col">{k.colTarget(l)}</th><th scope="col">{k.colStatus(l)}</th>
                  <th scope="col">{k.colRequired(l)}</th><th scope="col">{k.colRoute(l)}</th><th scope="col">{k.colNext(l)}</th>
                </tr>
              </thead>
              <tbody>
                {page.reports.map((r, i) => (
                  <tr key={i}>
                    <th scope="row"><Code l={l} value={r.kind} say={k.check} /></th>
                    <td data-label={k.colTarget(l)}>
                      <Known l={l} value={r.destination} />
                      <span className="live-sub">{r.address ? <bdi dir="ltr">{r.address}</bdi> : k.notResolved(l)}</span>
                    </td>
                    <td data-label={k.colStatus(l)}><StatusBadge className="p01-tag"><Code l={l} value={r.failure} say={k.failure} /></StatusBadge></td>
                    <td data-label={k.colRequired(l)}>{reportPassed(r.failure) ? k.none(l) : k.required(l)}</td>
                    <td data-label={k.colRoute(l)}>{r.via ? <>{k.via(l)} {ltr(r.via)}</> : k.direct(l)}</td>
                    <td data-label={k.colNext(l)} data-row-wide>
                      <Code l={l} value={r.cause} say={k.cause} />
                      {r.steps.length > 0 && <ol className="p01-steps">{r.steps.map((s) => <li key={s}><Code l={l} value={s} say={k.step} /></li>)}</ol>}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
      <section className="p01-unconnected" aria-labelledby="p01-requests-title">
        <h3 id="p01-requests-title">{k.requests(l)}</h3>
        <p>{k.requestsBody(l)}</p>
      </section>
    </>
  );
}
